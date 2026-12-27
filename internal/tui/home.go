package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// Home, the section "1 Огляд":
// one verdict line for the whole computer, the line of ordinary updates and "Решта N у
// порядку", then groups that open and close: what is bad, what is worth a look, what was
// updated, what is fine, what is off, the apps with their own verdict; and a call to the check of
// a link. In the wide layout a pane next to the list previews the selected entry. Everything is
// worded from the judged scan at every draw, so an answer shows at once.

// fieldWidth is the widest a text field gets.
const fieldWidth = 96

// shortcuts are the keys that act as commands on home; any other typing opens the section
// "Перевірка" with what was typed in its field. h and l are typed: a link usually starts with
// "h", and the arrows do what they would.
var shortcuts = []string{"j", "k", "q", "/", ",", "?", "space", "1", "2", "3", "4", "5"}

type home struct {
	n    nav
	sel  selection
	apps []int // indexes into m.inv.Apps
}

func newHome(m *Model) *home {
	h := &home{}
	for i := range m.inv.Apps {
		if m.inv.Apps[i].Present {
			h.apps = append(h.apps, i)
		}
	}
	// The cursor starts on the first thing of an open first group, else on its header. It never
	// starts on the answer for all updates: an Enter pressed once too often must not accept.
	if entries := h.entries(m); len(entries) > 1 && entries[0].kind == entHead && entries[1].kind != entHead {
		h.n.cursor = 1
		if entries[1].kind == entAccept && len(entries) > 2 {
			h.n.cursor = 2
		}
	}
	return h
}

func (h *home) nav() *nav { return &h.n }

func (h *home) crumb(m *Model) string { return m.loc.T(i18n.MenuOverview) }

// The kinds of entries of home.
const (
	entHead = iota
	entItem
	entFine
	entApp
	// entSkill is the row of the group `ПОРАДА`: the agent skill.
	entSkill
	// entAccept is the answer for every updated thing, the first row of their group.
	entAccept
	// entUpdated is a thing with an ordinary update.
	entUpdated
)

// homeEntry is one selectable entry of home: a group header, or a thing, a thing that is fine, off
// or updated, the answer for all updates, or an app of an open group.
type homeEntry struct {
	kind  int
	grp   int
	item  verdict.Item
	thing verdict.Thing
	app   int
}

// homeGroup is one group of home as it is now.
type homeGroup struct {
	head  groupHead
	about *i18n.Msg
	items []verdict.Item
	fine  []verdict.Thing
	// updated are the things with an ordinary update; accept is set when their group offers one
	// answer for all.
	updated []verdict.Thing
	accept  bool
	apps    []int
	// skill: the group `ПОРАДА` with its one row.
	skill bool
}

// groups are home's groups that hold something, in the order of the screen. The counts
// are the ones of the verdict line (verdict.Machine): one number, one source.
func (h *home) groups(m *Model) []homeGroup {
	loc := m.loc
	sum := verdict.Machine(m.inv.Apps)
	var bad, look, checked []verdict.Item
	for _, it := range verdict.Items(m.inv.Apps) {
		switch {
		case it.Verdict == model.VerdictBad:
			bad = append(bad, it)
		case it.Verdict == model.VerdictLook:
			look = append(look, it)
		case !m.opened[m.itemID(it)]:
			// Fine and checked before it was installed: said until its card is opened.
			checked = append(checked, it)
		}
	}
	// One group per thing: while it is in "Нове, перевірене" it is not listed again under
	// "У порядку" or "Вимкнено"; the verdict line still counts it as fine.
	fine, off, fineCount := verdict.FineThings(m.inv.Apps), verdict.OffThings(m.inv.Apps), sum.Fine
	if len(checked) > 0 {
		shown := map[verdict.Ref]bool{}
		for _, it := range checked {
			for _, r := range it.Refs {
				shown[r] = true
			}
		}
		listed := func(th verdict.Thing) bool {
			return slices.ContainsFunc(th.Refs, func(r verdict.Ref) bool { return shown[r] })
		}
		fine, off = slices.DeleteFunc(fine, listed), slices.DeleteFunc(off, listed)
		fineCount = len(fine)
	}
	var offBad []verdict.Item
	for _, th := range off {
		if th.OffBad {
			offBad = append(offBad, verdict.Item{Refs: th.Refs})
		}
	}
	var out []homeGroup
	add := func(key string, v model.Verdict, title string, count int, def bool, g homeGroup, flagged []verdict.Item) {
		if count == 0 && len(g.items)+len(g.fine)+len(g.apps) == 0 {
			return
		}
		g.head = groupHead{key: key, v: v, off: key == groupOff, updated: key == groupUpdated, title: title, count: count}
		keys := func() []string { return m.itemKeys(flagged) }
		g.head.open = m.groupOpen(key, def, keys)
		// For a close; computed only then.
		g.head.flagged = keys
		out = append(out, g)
	}
	add(groupBad, model.VerdictBad, present.CardVerdict(loc, model.VerdictBad), sum.Bad+sum.Kept, true,
		homeGroup{about: i18n.GroupAboutBad, items: bad}, bad)
	add(groupLook, model.VerdictLook, present.CardVerdict(loc, model.VerdictLook), sum.Look, true,
		homeGroup{about: i18n.GroupAboutLook, items: look}, look)
	// Closed until the user opens it, and never opened by itself.
	add(groupUpdated, model.VerdictNone, loc.T(i18n.GroupUpdated), sum.Updated, false,
		homeGroup{about: i18n.UpdateNothingFound, updated: verdict.UpdatedThings(m.inv.Apps), accept: m.in.AcceptUpdates != nil}, nil)
	add(groupChecked, model.VerdictOK, loc.T(i18n.GroupChecked), len(checked), true,
		homeGroup{about: i18n.GroupAboutChecked, items: checked}, nil)
	add(groupFine, model.VerdictOK, present.CardVerdict(loc, model.VerdictOK), fineCount, false,
		homeGroup{about: i18n.GroupAboutFine, fine: fine}, nil)
	// Open by default when something bad is in it: the line above sends the user to its card.
	add(groupOff, model.VerdictNone, loc.T(i18n.StatusOff), len(off), len(offBad) > 0,
		homeGroup{about: i18n.GroupAboutOff, fine: off}, offBad)
	add(groupApps, model.VerdictNone, loc.T(i18n.HomeApps), len(h.apps), true,
		homeGroup{about: i18n.GroupAboutApps, apps: h.apps}, nil)
	if m.skillOffer() {
		// The last group, while the offer of the agent skill is open. It is not a finding:
		// the verdict line and the counts leave it out.
		add(groupSkill, model.VerdictNone, loc.T(i18n.SkillGroup), 1, true,
			homeGroup{about: i18n.SkillGroupAbout, skill: true}, nil)
	}
	return out
}

// entries are the selectable entries in cursor order.
func (h *home) entries(m *Model) []homeEntry { return entriesOf(h.groups(m)) }

// keep puts the cursor back on its entry when the groups changed under it.
func (h *home) keep(m *Model) {
	groups := h.groups(m)
	entries := entriesOf(groups)
	ids := make([]string, len(entries))
	for i, e := range entries {
		id := groups[e.grp].head.key + "|"
		switch e.kind {
		case entItem:
			id += "i:" + m.itemID(e.item)
		case entFine:
			id += "f:" + m.refID(e.thing.Refs[0])
		case entUpdated:
			id += "u:" + m.refID(e.thing.Refs[0])
		case entAccept:
			id += "all"
		case entApp:
			id += "a:" + string(m.inv.Apps[e.app].Spec.ID)
		case entSkill:
			id += "skill"
		}
		ids[i] = id
	}
	h.sel.keep(&h.n, ids)
}

// entriesOf are the selectable entries of the groups in cursor order.
func entriesOf(groups []homeGroup) []homeEntry {
	var out []homeEntry
	for gi, g := range groups {
		out = append(out, homeEntry{kind: entHead, grp: gi})
		if !g.head.open {
			continue
		}
		for _, it := range g.items {
			out = append(out, homeEntry{kind: entItem, grp: gi, item: it})
		}
		if g.accept {
			out = append(out, homeEntry{kind: entAccept, grp: gi})
		}
		for _, u := range g.updated {
			out = append(out, homeEntry{kind: entUpdated, grp: gi, thing: u})
		}
		for _, f := range g.fine {
			out = append(out, homeEntry{kind: entFine, grp: gi, thing: f})
		}
		for _, a := range g.apps {
			out = append(out, homeEntry{kind: entApp, grp: gi, app: a})
		}
		if g.skill {
			out = append(out, homeEntry{kind: entSkill, grp: gi})
		}
	}
	return out
}

func (h *home) key(m *Model, k tea.KeyPressMsg) (bool, tea.Cmd) {
	if k.String() == "right" {
		return true, h.right(m)
	}
	if printable(k) && !slices.Contains(shortcuts, k.String()) {
		m.openLink(k.Text)
		return true, nil
	}
	return false, nil
}

// right is → on home: a closed group opens, an open one is entered, a thing opens.
func (h *home) right(m *Model) tea.Cmd {
	entries := h.entries(m)
	if h.n.cursor < 0 || h.n.cursor >= len(entries) {
		return nil
	}
	e := entries[h.n.cursor]
	if e.kind == entAccept {
		// → moves in and opens, it never answers.
		return nil
	}
	if e.kind == entHead && h.groups(m)[e.grp].head.open {
		if h.n.cursor+1 < len(entries) && entries[h.n.cursor+1].kind != entHead {
			h.n.to(h.n.cursor + 1)
		}
		return nil
	}
	return m.activateCursor()
}

// paste of a link on home opens the check with it.
func (h *home) paste(m *Model, s string) { m.openLink(s) }

func (h *home) activate(m *Model, i int) tea.Cmd {
	entries := h.entries(m)
	if i < 0 || i >= len(entries) {
		return nil
	}
	switch e := entries[i]; e.kind {
	case entHead:
		m.toggleGroup(h.groups(m)[e.grp].head)
	case entItem:
		m.openItem(e.item)
	case entFine, entUpdated:
		m.open(ScreenCard, extRef{app: e.thing.Refs[0].App, ext: e.thing.Refs[0].Ext})
	case entAccept:
		h.acceptAll(m, i, h.groups(m)[e.grp].updated)
	case entApp:
		m.open(ScreenApp, appRef{app: e.app})
	case entSkill:
		return m.openSkill()
	}
	return nil
}

// acceptAll answers for every updated thing, from the row i of the answer.
func (h *home) acceptAll(m *Model, i int, things []verdict.Thing) {
	var refs []verdict.Ref
	for _, th := range things {
		refs = append(refs, th.Refs...)
	}
	n := len(things)
	// The group goes with the answer: the header that follows it takes the row of its header.
	h.n.to(i - 1)
	m.acceptUpdates(refs, func(loc i18n.Loc) string { return loc.N(i18n.UpdatedRemembered, n) })
}

func (h *home) render(m *Model) page {
	loc, th := m.loc, m.th
	cw := m.contentWidth()
	pg := page{keys: []hint{
		{keyArrows, i18n.KeySelect}, {keyEnter, i18n.KeyOpenFold}, {"←", i18n.KeyMenu}, {keySection, i18n.KeySection},
		{"/", i18n.KeySearch}, {"?", i18n.KeyHelp}, {"q", i18n.KeyQuit},
	}}
	if len(h.apps) > 0 {
		pg.right = th.paint(stDim, m.counts(h.apps, cw-present.Width(h.crumb(m))-2))
	}
	if m.greet && len(h.apps) > 0 {
		pg.add(wrap(m.greeting(), min(cw, 80))...)
		pg.add("")
	}
	if len(h.apps) == 0 {
		pg.add(h.noApps(m)...)
		return pg
	}

	sum := verdict.Machine(m.inv.Apps)
	sum.Pending = m.lookupPhase == lookupsRunning
	sum.Incomplete = m.lookupPhase == lookupsIncomplete
	sum.First = m.in.FirstScan != nil && m.in.FirstScan()
	for i, l := range wrap(present.HomeLine(loc, sum), cw-th.markWidth()-1) {
		lead := th.mark(sum.Verdict) + " "
		if i > 0 {
			lead = strings.Repeat(" ", th.markWidth()+1)
		}
		pg.add(lead + th.paint(stBold, l))
	}
	calm := sum.Verdict == model.VerdictOK && !sum.Pending && !sum.Incomplete
	if calm {
		if last := present.HomeLast(loc, sum, m.in.Env.Now()); last != "" {
			pg.add(strings.Repeat(" ", th.markWidth()+1) + th.paint(stDim, last))
		}
	}
	if updated := present.HomeUpdated(loc, sum); updated != "" {
		for i, l := range wrap(updated, cw-th.markWidth()-1) {
			lead := th.updateMark() + " "
			if i > 0 {
				lead = strings.Repeat(" ", th.markWidth()+1)
			}
			pg.add(lead + th.paint(stDim, l))
		}
	}
	if !calm {
		if rest := present.HomeRest(loc, sum); rest != "" {
			pg.add(th.mark(model.VerdictOK) + " " + th.paint(stDim, rest))
		}
	}
	if line := present.OffBadLine(loc, m.inv.Apps); line != "" {
		pg.add(wrap(line, cw)...)
	}
	pg.add(m.notSavedLines(cw)...)
	for _, note := range m.in.Notes {
		pg.add(th.paint(stDim, note(loc)))
	}
	for _, line := range present.NotAskedLines(loc, m.inv.Apps, m.online(), i18n.LookupsOffWhereTUI) {
		for _, l := range wrap(line, cw) {
			pg.add(th.paint(stDim, l))
		}
	}
	pg.add("")

	groups := h.groups(m)
	listW, paneW := cw, 0
	if m.wide() {
		listW, paneW = m.split()
	}
	paneFrom := len(pg.body)
	restore := m.column(listW)
	entry := 0
	sel := func() bool {
		entry++
		return h.n.cursor == entry-1
	}
	for gi, g := range groups {
		if gi > 0 && groups[gi-1].head.open {
			pg.add("")
		}
		pg.item(m.groupHeader(g.head, strings.ToUpper(g.head.title), sel())...)
		if !g.head.open {
			continue
		}
		if len(g.items) > 0 {
			m.addItems(&pg, g.items, h.n.cursor-entry, m.wide())
			entry += len(g.items)
		}
		if len(g.updated) > 0 {
			m.addUpdates(&pg, g, sel)
		}
		if len(g.fine) > 0 {
			rows := make([]row, len(g.fine))
			for k, f := range g.fine {
				rows[k] = m.fineRow(f)
			}
			c := m.fitColumns(rows)
			for _, r := range rows {
				pg.item(m.drawRowWhole(r, c, sel())...)
			}
		}
		if len(g.apps) > 0 {
			rows := make([]row, 0, len(g.apps))
			for _, i := range g.apps {
				rows = append(rows, appRow(m, &m.inv.Apps[i]))
			}
			c := m.fitColumns(rows)
			two := false
			for _, r := range rows {
				two = two || !m.textFits(r, c)
			}
			for _, r := range rows {
				if two {
					pg.item(m.drawRowTwo(r, c, sel())...)
					continue
				}
				pg.item(m.drawRow(r, c, sel()))
			}
		}
		if g.skill {
			r := m.skillRow()
			pg.item(m.drawRow(r, m.fitColumns([]row{r}), sel()))
		}
	}
	restore()
	paneTo := len(pg.body)

	// The call to the check of a link: "3" opens it, and so does typing or pasting.
	hint := strings.Replace(loc.T(i18n.HomeCallHint, i18n.Args{"key": "\x00"}), "\x00", th.paint(stKey, "3"), 1)
	call := []string{th.paint(stBold, loc.T(i18n.HomeLinkTitle))}
	if present.Width(call[0])+3+present.Width(hint) <= cw-2 {
		call[0] += "   " + th.paint(stDim, hint)
	} else {
		call = append(call, th.paint(stDim, hint))
	}
	callout := m.callout(lineSurf, stBar, "", call)

	if paneW > 0 {
		lines := h.preview(m, groups, paneW-4)
		// The pane stands next to the list. A short list would cut it (one changed skill showed its
		// name and badge only), so the list's rows are made as tall as the pane needs, as far as the
		// window has room above the callout.
		need, have := len(lines)+1, paneTo-paneFrom
		room := m.bodyHeightOf(pg) - (len(pg.body) + 1 + len(callout))
		// When that is not enough, the tip about links gives its rows to the pane: the pane says
		// what the selected thing is, the tip only repeats the sidebar's "3"
		// (at 112×30 the pane lost the end of its last sentence under a full tip).
		if need-have > room && room+1+len(callout) > 0 {
			// Only while the list itself fits: a list that scrolls keeps the tip at its end.
			callout = nil
			room = m.bodyHeightOf(pg) - len(pg.body)
		}
		for range min(need-have, room) {
			pg.add("")
		}
		paneTo = len(pg.body)
		pg.pane = &pane{from: paneFrom, to: paneTo, listW: listW, width: paneW, lines: lines}
	}
	if len(callout) > 0 {
		pg.add("")
		pg.add(callout...)
	}
	return pg
}

// preview is the pane of the selected entry: a group with what it is, a thing with its reason and
// trail, an app with the first lines of its screen.
func (h *home) preview(m *Model, groups []homeGroup, w int) []string {
	entries := h.entries(m)
	if h.n.cursor < 0 || h.n.cursor >= len(entries) {
		return nil
	}
	switch e := entries[h.n.cursor]; e.kind {
	case entHead:
		return m.groupPreview(groups[e.grp].head, groups[e.grp].about, w)
	case entItem:
		return m.itemPreview(e.item, w)
	case entFine:
		return m.itemPreview(verdict.Item{Refs: e.thing.Refs, Verdict: model.VerdictOK}, w)
	case entUpdated:
		return m.updatePreview(e.thing, w)
	case entAccept:
		return m.acceptPreview(len(groups[e.grp].updated), w)
	case entApp:
		return m.appPreview(e.app, w)
	case entSkill:
		return m.skillPreview(w)
	}
	return nil
}

// paneHead is the head of the pane of a thing: its name, then its kind and the apps that have it,
// both whole.
func (m *Model) paneHead(ref verdict.Ref, refs []verdict.Ref, w int) []string {
	th := m.th
	ext := &m.inv.Apps[ref.App].Extensions[ref.Ext]
	var out []string
	for _, l := range th.titleLines(present.Name(m.loc, ext), w) {
		out = append(out, th.paint(stBold, l))
	}
	for _, l := range th.titleLines(m.kindLine(ext, m.withTwin(ref.App, ref.Ext, strings.Join(m.refNames(refs), ", "))), w) {
		out = append(out, th.paint(stDim, l))
	}
	return out
}

// itemPreview is the pane of an item: name, kind and apps, the badge and the sentences under it
// (the ones of its card), the trail, and how to act on it.
func (m *Model) itemPreview(it verdict.Item, w int) []string {
	loc, th := m.loc, m.th
	if it.Problem != nil {
		app := &m.inv.Apps[it.ProblemApp]
		msg := present.ProblemLine(loc, app.Spec.Name, *it.Problem)
		out := []string{th.paint(stBold, th.truncate(app.Spec.Name, w)), "", th.badge(loc, it.Verdict), ""}
		out = append(out, wrap(msg, w)...)
		return append(out, wrap(th.paint(stDim, m.in.Env.ShowPath(it.Problem.File)), w)...)
	}
	ref := it.Refs[0]
	refs := m.thingRefs(ref)
	app, judged := m.shown(ref)
	status := present.StatusOf(judged.Judgement)
	out := append(m.paneHead(ref, refs, w), "", th.statusBadge(loc, status), "")
	steps := m.reasonTrail(app, judged, refs)
	for _, l := range present.VerdictLines(loc, app, judged, m.in.Env.Now(), m.nextAfter(steps, refs)) {
		for _, s := range wrap(l.Text, w) {
			if l.Quiet {
				s = th.paint(stDim, s)
			}
			out = append(out, s)
		}
	}
	if also := m.alsoUpdated(judged, refs); also != "" {
		out = append(out, wrap(also, w)...)
	}
	if steps != nil {
		out = append(out, "")
		out = append(out, m.drawTrail(steps, status.Verdict, w, 2)...)
	}
	return append(out, "", th.paint(stKey, keyEnter)+" "+th.paint(stDim, loc.T(i18n.PaneOpenCard)))
}

// appPreview is the pane of an app: the first lines of its own screen, w cells wide.
func (m *Model) appPreview(app, w int) []string {
	s := &appScreen{ref: appRef{app: app}, n: nav{cursor: -1}}
	defer m.column(w)()
	pg := s.render(m)
	out := []string{m.spread(m.th.paint(stBold, m.inv.Apps[app].Spec.Name), pg.right), m.th.rule(w)}
	return append(out, pg.body...)
}

// appRow is an app on home: name, count of extensions, its own verdict, and "лише перегляд" for
// an app purrmit only reads.
func appRow(m *Model, app *clients.AppResult) row {
	loc := m.loc
	r := row{name: app.Spec.Name, kind: present.AppRowCount(loc, app)}
	if text, v, ok := present.AppVerdict(loc, app); ok {
		r.text = present.Mark(v, m.th.ascii) + " " + text
		st := verdictStyle(v)
		r.style = &st
	}
	if !app.Spec.Writable {
		r.tail = loc.T(i18n.SummaryViewOnly)
	}
	return r
}

// noApps is the state "no AI app found": the lines say so and name what was looked for.
func (h *home) noApps(m *Model) []string {
	loc := m.loc
	names := m.in.AppNames
	if len(names) == 0 {
		names = clients.Names()
	}
	width := min(m.contentWidth(), 72)
	text := []string{loc.T(i18n.ListNoApps), ""}
	text = append(text, wrap(loc.T(i18n.ListLookedFor, i18n.Args{"apps": strings.Join(names, ", ")}), width)...)
	return append(text, wrap(loc.T(i18n.ListRunDoctor), width)...)
}

// openLink opens the section "Перевірка" with text in its field (typing or pasting on home).
func (m *Model) openLink(text string) {
	m.enter(secCheck)
	if l, ok := m.top().(*linkScreen); ok {
		l.focus = true
		l.field.insert(text)
	}
}
