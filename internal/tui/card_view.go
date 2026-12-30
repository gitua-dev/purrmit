package tui

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// How a card is drawn: the header crumbs with the badge on
// the right, the name and kind, the tabs, the tab's content, and the choices under "Що зробити".

// trailCut is how many lines a step of the trail keeps on a card; the full quote is on "Джерело".
const trailCut = 3

func (c *card) crumb(m *Model) string {
	_, ext := c.target(m)
	return present.Kind(m.loc, ext.Kind)
}

func (c *card) render(m *Model) page {
	loc, th := m.loc, m.th
	app, ext := c.target(m)
	cw := m.contentWidth()
	tw := min(cw, textWidthMax)
	refs := c.refs(m)
	_, judged := c.judged(m)
	badge := th.statusBadge(loc, present.StatusOf(judged.Judgement))
	if judged.Kind == model.KindSetting {
		// A fact has no verdict to badge.
		badge = ""
	}
	if update, _ := c.update(m); update != nil {
		badge = th.updateBadge(loc)
	}
	pg := page{right: badge, keys: []hint{
		{keyArrows, i18n.KeySelect}, {keyEnter, i18n.KeyRun}, {"Tab", i18n.KeyTab}, {keyEsc, i18n.KeyBack}, {"?", i18n.KeyHelp},
	}}
	if c.n.cursor < 0 {
		// Nothing chosen yet: Enter would do nothing, so it is not offered,
		// and the footer says how to reach the answers.
		pg.keys = slices.DeleteFunc(pg.keys, func(h hint) bool { return h.key == keyEnter })
		if len(c.choices(m)) > 0 {
			pg.keys[0] = hint{"↓", i18n.KeyActions}
		}
	}
	pg.add(c.top(m, ext, refs, cw)...)
	if c.tab == tabSource {
		c.source(m, &pg, ext, refs, tw)
	} else {
		c.essence(m, &pg, app, ext, refs, cw)
	}
	c.launchBlock(m, &pg, tw)
	c.choicesBlock(m, &pg, ext, tw)
	return pg
}

// top is what stands over the text of both tabs: the name in full, however long, what it is and
// where, and the tabs.
func (c *card) top(m *Model, ext *model.Extension, refs []verdict.Ref, cw int) []string {
	tw := min(cw, textWidthMax)
	out := wrap(m.th.paint(stBold, present.Name(m.loc, ext)), tw)
	out = append(out, wrap(m.th.paint(stDim, m.kindLine(ext, strings.Join(c.appNames(m, refs), ", "))), tw)...)
	if !m.low() {
		out = append(out, "")
	}
	out = append(out, c.tabs(m, cw)...)
	return append(out, "")
}

// appNames are the apps that have the thing, in the order of the scan, then any other app that
// loads the same file.
func (c *card) appNames(m *Model, refs []verdict.Ref) []string {
	names := m.refNames(refs)
	_, ext := c.target(m)
	for _, id := range ext.AlsoIn {
		n := present.AppName(id)
		if !slices.ContainsFunc(refs, func(r verdict.Ref) bool { return m.inv.Apps[r.App].Spec.ID == id }) && !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	return names
}

// tabs is the line of the two tabs, the active one underlined, and the rule under them.
func (c *card) tabs(m *Model, cw int) []string {
	loc, th := m.loc, m.th
	var left, under string
	used := 0
	for i, msg := range []*i18n.Msg{i18n.TabEssence, i18n.TabSource} {
		name := loc.T(msg)
		w := present.Width(name)
		if i > 0 {
			left += "    "
			under += th.rule(4)
			used += 4
		}
		if i == c.tab {
			left += th.paint(stBold, name)
			under += th.paint(stBar, strings.Repeat("━", w))
		} else {
			left += th.paint(stDim, name)
			under += th.rule(w)
		}
		used += w
	}
	if cw > used {
		under += th.rule(cw - used)
	}
	right := th.paint(stKey, "Tab") + " " + th.paint(stDim, loc.T(i18n.KeyOtherTab))
	return []string{m.spread(left, right), under}
}

// essence is the tab "Суть": the callout of the verdict, what it is and what it can do, the
// trail, then what purrmit cannot change here.
// call is the coloured block a card begins with: the verdict or the update, why, and what to do.
// With it come the steps of how purrmit saw it and the style of their last one.
func (c *card) call(m *Model, refs []verdict.Ref, tw int) (block []string, trail []cardStep, lastStep lipgloss.Style) {
	loc, th := m.loc, m.th
	japp, judged := c.judged(m)
	status := present.StatusOf(judged.Judgement)
	if update, _ := c.update(m); update != nil {
		_, files := m.reasonRecord(japp, judged, refs, *update)
		return m.callout(lineSurf, stUpdate, th.updateHead(loc), m.updateLines(update, tw-2)), m.updateSteps(files), stUpdate
	}
	steps := m.reasonTrail(japp, judged, refs)
	lines := c.verdictLines(m, tw-2, m.nextAfter(steps, refs))
	if also := m.alsoUpdated(judged, refs); also != "" {
		lines = append(lines, wrap(also, tw-2)...)
	}
	tint, style, head := statusTint(status), statusStyle(status), statusHead(loc, status, th.ascii)
	if judged.Kind == model.KindSetting {
		// A fact stands on a neutral ground with no verdict at its head.
		tint, style, head = lineSurf, stOff, present.CheckMark(model.VerdictNone, th.ascii)+" "+strings.ToUpper(present.Kind(loc, judged.Kind))
	}
	block = m.callout(tint, style, head, lines)
	if m.low() {
		// The empty row over the head: what to do stands under it and has to be on screen.
		block = block[1:]
	}
	return block, m.trailSteps(steps), verdictStyle(status.Verdict)
}

func (c *card) essence(m *Model, pg *page, app *clients.AppResult, ext *model.Extension, refs []verdict.Ref, cw int) {
	loc, th := m.loc, m.th
	tw := min(cw, textWidthMax)
	block, trail, lastStep := c.call(m, refs, tw)
	pg.add(block...)
	pg.add("")
	if notes := present.Notes(loc, ext, app.Spec.Name, m.online()); len(notes) > 0 {
		// Facts worth knowing, with nothing to do about them: under the verdict, never in it.
		for i, l := range m.titled(i18n.CardWorthKnowing, "", tw) {
			if i == 0 {
				pg.head(l)
				continue
			}
			pg.add(l)
		}
		for _, n := range notes {
			pg.add(hanging("- ", 2, n, tw)...)
		}
		pg.add("")
	}

	if trail == nil && ext.TakenOut != "" {
		// Turned off by a take-out: nothing to trace, but where it was and where its copy is
		// kept stand where the trail stands, so the card keeps its layout.
		trail = c.keptSteps(m, ext)
	}
	_, table := c.can(m, ext, cw)
	if m.wide() {
		switch {
		case trail != nil:
			// What it is and what it can do on the left, how purrmit saw it on the right.
			rw := clamp(cw*2/5, 30, 48)
			lw := cw - rw - 4
			left := append(c.what(m, app, ext, lw), "")
			left = append(left, c.purrprint(m, ext, lw)...)
			right := m.titled(i18n.CardHowISaw, "", rw)
			at := len(right)
			steps, heads := m.drawStepsHeads(trail, lastStep, rw, trailCut)
			right = append(right, steps...)
			// A row whose right half is the label of a step is a title of the rows below it:
			// never alone at the bottom (entries 1, 6).
			for i, l := range m.sideBySide(left, lw+4, right) {
				if heads[i-at] {
					pg.head(l)
					continue
				}
				pg.add(l)
			}
		case len(table) > 0:
			// Nothing to trace: the table of levels gets the right column.
			rw := min(cw-34, 64)
			lw := cw - rw - 4
			left := c.what(m, app, ext, lw)
			if sentences, _ := c.can(m, ext, lw); len(sentences) > 0 {
				left = append(append(left, ""), sentences...)
			}
			_, table = c.can(m, ext, rw)
			right := append(m.titled(i18n.CardPurrprint, loc.T(i18n.CardCanNote), rw), table...)
			pg.add(m.sideBySide(left, lw+4, right)...)
		default:
			pg.add(c.what(m, app, ext, tw)...)
			pg.add("")
			pg.add(c.purrprint(m, ext, tw)...)
		}
	} else {
		pg.add(c.what(m, app, ext, tw)...)
		if p := c.purrprint(m, ext, tw); len(p) > 0 {
			pg.add("")
			pg.add(p...)
		}
		if trail != nil {
			pg.add("")
			pg.add(m.titled(i18n.CardHowISaw, "", tw)...)
			// The label of a step is a title of its lines: never alone at the bottom (entries 1, 6).
			lines, heads := m.drawStepsHeads(trail, lastStep, tw, trailCut)
			for i, l := range lines {
				if heads[i] {
					pg.head(l)
					continue
				}
				pg.add(l)
			}
		}
	}
	pg.add("")
	if m.in.Hints != nil {
		if hints := m.in.Hints(ext); len(hints) > 0 {
			pg.head(th.paint(stHeading, loc.T(i18n.CardBlockNotWorking)))
			for _, h := range hints {
				pg.add(indent("  ", wrap(h(loc), tw-2))...)
			}
			pg.add("")
		}
	}
	c.notes(m, pg, app, ext, tw)
}

// judged is the record whose judgement the card shows, and its app (Model.shown).
func (c *card) judged(m *Model) (*clients.AppResult, *model.Extension) {
	return m.shown(verdict.Ref{App: c.ref.app, Ext: c.ref.ext})
}

// statusHead is the head of the callout: why something is worth a look, or the status itself.
func statusHead(loc i18n.Loc, s present.Status, ascii bool) string {
	word := present.StatusWord(loc, s)
	if s.Verdict == model.VerdictLook {
		word = loc.T(i18n.CardWhyLook)
	}
	return present.StatusMark(s, ascii) + " " + strings.ToUpper(word)
}

// verdictTint is the background of a verdict's callout.
func verdictTint(v model.Verdict) lineBG {
	switch v {
	case model.VerdictBad:
		return lineBad
	case model.VerdictLook:
		return lineLook
	}
	return lineFine
}

// callout is a block with a bar on its left, the bar and the head in the style st, on the
// background bg in the rich mode: a verdict on its tint (the card), or blue on the surface (the
// call to the check on home). Lines are already wrapped.
func (m *Model) callout(bg lineBG, st lipgloss.Style, head string, lines []string) []string {
	th := m.th
	bar := th.paint(st, th.bar())
	out := []string{th.onLine(bg, bar)}
	if head != "" {
		out = append(out, th.onLine(bg, bar+" "+th.paint(st, head)))
	}
	for _, l := range lines {
		out = append(out, th.onLine(bg, bar+" "+l))
	}
	return append(out, th.onLine(bg, bar))
}

// verdictLines are the sentences of the callout, wrapped to w cells (present.VerdictLines). next
// is the next step, NextNone where the trail says it.
func (c *card) verdictLines(m *Model, w int, next present.NextStep) []string {
	app, ext := c.judged(m)
	var out []string
	for _, line := range present.VerdictLines(m.loc, app, ext, m.in.Env.Now(), next) {
		out = append(out, m.th.verdictLine(line, w)...)
	}
	return out
}

// verdictLine draws one sentence under a badge in lines of at most w cells: one with a mark hangs
// under its own first letter.
func (t theme) verdictLine(line present.VerdictLine, w int) []string {
	if line.Mark != model.VerdictNone {
		return t.marked(line.Mark, wrap(line.Text, max(w-t.markWidth()-1, 1)))
	}
	out := wrap(line.Text, w)
	if line.Quiet {
		out = dimLines(t, out)
	}
	return out
}

// marked puts the symbol of a verdict before the first of the lines and the rest under its text.
func (t theme) marked(v model.Verdict, lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		lead := spaces(t.markWidth())
		if i == 0 {
			lead = t.mark(v)
		}
		out[i] = lead + " " + l
	}
	return out
}

// badAsk draws a question about something bad: its mark, the question itself in the colour of
// the verdict, and what was found in bold.
func (t theme) badAsk(text string, w int) []string {
	lines := wrap(text, max(w-t.markWidth()-1, 1))
	asked := false
	for i, l := range lines {
		head, rest := l, ""
		if asked {
			head, rest = "", l
		} else if q := strings.Index(l, "?"); q >= 0 {
			head, rest, asked = l[:q+1], l[q+1:], true
		}
		lines[i] = ""
		if head != "" {
			lines[i] = t.paint(stBad, head)
		}
		if rest != "" {
			lines[i] += t.paint(stBold, rest)
		}
	}
	return t.marked(model.VerdictBad, lines)
}

// low reports a window with few rows (80x24), where a card gives up empty rows for its text.
func (m *Model) low() bool { return m.h < lowRows }

// lowRows is the least height with room for the empty rows of a card.
const lowRows = 28

// titled is a section title over w cells.
func (m *Model) titled(title *i18n.Msg, note string, w int) []string {
	defer m.column(w)()
	return m.sectionTitle(m.loc.T(title), note)
}

// what is "Що це": the sentence of the kind, the reference's or the author's own, and for a hook
// its first events in words; for a switch of an app what it means and how to turn it off.
func (c *card) what(m *Model, app *clients.AppResult, ext *model.Extension, w int) []string {
	loc, th := m.loc, m.th
	if ext.Kind == model.KindSetting {
		t, ok := present.Setting(loc, ext, app.Spec.Name)
		if !ok {
			return nil
		}
		out := m.titled(i18n.CardMeans, "", w)
		for _, s := range t.Means {
			out = append(out, wrap(s, w)...)
		}
		out = append(out, "")
		out = append(out, m.titled(i18n.CardHowOff, "", w)...)
		out = append(out, wrap(t.HowOff, w)...)
		for _, l := range wrap(t.HowOffNote, w) {
			out = append(out, th.paint(stDim, l))
		}
		return out
	}
	out := m.titled(i18n.CardWhat, "", w)
	var paras []string
	if s := present.KindSentence(loc, ext, app.Spec.Name, present.Children(app, ext.ID)); s != "" {
		paras = append(paras, s)
	}
	second := present.ReferenceSentence(loc, ext)
	if second == "" {
		second = present.AuthorSays(loc, ext.Description)
	}
	if second != "" {
		paras = append(paras, second)
	}
	if text, _ := present.HookEventsLine(loc, ext.Events, false); text != "" {
		paras = append(paras, text)
	}
	for _, p := range paras {
		out = append(out, wrap(p, w)...)
	}
	if how := c.howOffHook(m, app, ext); len(how) > 0 {
		out = append(append(out, ""), m.titled(i18n.CardHowOff, "", w)...)
		for _, s := range how {
			out = append(out, wrap(s, w)...)
		}
	}
	return out
}

// howOffHook is how to turn a hook off by hand, in every app that starts it when the card is about
// several: what is done in one of them leaves it on in the other.
func (c *card) howOffHook(m *Model, app *clients.AppResult, ext *model.Extension) []string {
	out := present.HowOffHook(m.loc, m.in.Env, app, ext)
	if out == nil {
		return nil
	}
	for _, r := range c.refs(m) {
		other := &m.inv.Apps[r.App]
		for _, s := range present.HowOffHook(m.loc, m.in.Env, other, &other.Extensions[r.Ext]) {
			out = appendNew(out, s)
		}
	}
	return out
}

// detailBeside is the most lines a detail of the table takes in its own column; detailMax is the
// widest it gets.
const (
	detailBeside = 3
	detailMax    = 40
)

// can is "Що може" in sentences and the table of the lines whose level is known, w cells wide.
// Levels are white, plain or dim, never a warning colour.
func (c *card) can(m *Model, ext *model.Extension, w int) (sentences, table []string) {
	loc, th := m.loc, m.th
	for _, l := range present.Can(loc, ext) {
		for _, s := range wrap(l.Text, w) {
			if l.Quiet {
				s = th.paint(stDim, s)
			}
			sentences = append(sentences, s)
		}
	}
	if ext.Bundle != nil {
		// What was not read stands with what it can: it is why a line is not known.
		if line := present.NotRead(loc, c.unnamed(m, ext)); line != "" {
			sentences = append(sentences, wrap(line, w)...)
		}
	}
	known := present.KnownLines(ext)
	if len(known) == 0 || ext.Kind == model.KindAllowRule {
		return sentences, nil
	}
	nameW, levelW, sourceW := 0, 0, 0
	// The words of a line and of its level depend on the record: an HTTP hook to the user's own
	// network "Надсилає", its files "не знаю".
	for _, l := range known {
		a := ext.Access[l]
		nameW = max(nameW, present.Width(present.CardLineName(loc, ext, l)))
		levelW = max(levelW, present.Width(th.levelSymbol(a.Level)+" "+present.CardLineLevel(loc, ext, l)))
		sourceW = max(sourceW, present.Width(present.Source(loc, a.Source)))
	}
	detailW := min(max(w-nameW-3-levelW-3-sourceW-3, 8), detailMax)
	for _, l := range known {
		a := ext.Access[l]
		words := present.CardLineLevel(loc, ext, l)
		plain := th.levelSymbol(a.Level) + " " + words
		level := th.levelWords(a.Level, words) + strings.Repeat(" ", levelW-present.Width(plain))
		name := th.pad(present.CardLineName(loc, ext, l), nameW)
		// What a detail has no room for goes on below, under itself; a long one (the names of many
		// scripts) stands below as a whole, from the column of the level, where names have room.
		text, under := present.Detail(loc, a.Detail), nameW+3+levelW+3
		// An address is broken between its names.
		details := th.titleLinesAt(text, detailW, "./")
		if room := w - nameW - 3; len(details) > detailBeside && room > detailW {
			under = nameW + 3
			details = append([]string{""}, th.titleLinesAt(text, min(room, detailMax), "./")...)
		}
		detail := th.pad(details[0], detailW)
		source := present.Source(loc, a.Source)
		var line string
		if a.Level == model.LevelNone {
			line = th.paint(stDim, name+"   "+plain+strings.Repeat(" ", levelW-present.Width(plain))+"   "+detail+"   "+source)
		} else {
			line = name + "   " + level + "   " + detail + "   " + th.paint(stDim, source)
		}
		table = append(table, strings.TrimRight(line, " "))
		for _, more := range details[1:] {
			if a.Level == model.LevelNone {
				more = th.paint(stDim, more)
			}
			table = append(table, spaces(under)+more)
		}
	}
	return sentences, table
}

// unnamed are the entries of what was not read that no reason on the card names: a folder or a
// file is said once. A reason about a part of a plugin names paths of the part, not of the
// plugin, and hides nothing here.
func (c *card) unnamed(m *Model, ext *model.Extension) []model.UnreadEntry {
	app, judged := c.judged(m)
	// The reasons the callout words: the open ones, and the settled ones where nothing is open.
	reasons, settled := verdict.Behind(app, judged)
	if judged.Judgement.Verdict <= model.VerdictOK {
		reasons = append(reasons, settled...)
	}
	var findings []*model.Finding
	for _, r := range reasons {
		if r.ExtID == "" || r.ExtID == judged.ID {
			findings = append(findings, r.Finding)
		}
	}
	return present.Unnamed(ext.Bundle.Unread, findings)
}

// purrprint is the section "✦ PURRPRINT": the sentences, then the table; nothing when neither.
func (c *card) purrprint(m *Model, ext *model.Extension, w int) []string {
	sentences, table := c.can(m, ext, w)
	if len(sentences) == 0 && len(table) == 0 {
		return nil
	}
	out := append(m.titled(i18n.CardPurrprint, m.loc.T(i18n.CardCanNote), w), sentences...)
	if len(table) > 0 {
		if len(sentences) > 0 {
			out = append(out, "")
		}
		out = append(out, table...)
	}
	return out
}

// reasonTrail is the trail of the first open reason of a record; nil for something fine. What to do
// is not in it: it stands right under the reason, where no window hides it. Only the block of a
// kept thing says that it was kept instead, so there the trail has it.
func (m *Model) reasonTrail(app *clients.AppResult, ext *model.Extension, refs []verdict.Ref) []present.TrailStep {
	j := ext.Judgement
	if j.Verdict <= model.VerdictOK || len(j.Reasons) == 0 {
		return nil
	}
	rec, files := m.reasonRecord(app, ext, refs, j.Reasons[0])
	steps := present.Trail(m.loc, m.in.Env, rec, files, j.Reasons[0], j.Verdict, m.nextStep(refs))
	if j.Kept {
		return steps
	}
	return slices.DeleteFunc(steps, func(s present.TrailStep) bool { return s.Kind == present.TrailDo })
}

// nextStep is where a thing is turned off: here when purrmit has a way for one of its records (for
// a part of a plugin the plugin's), by hand as its card says, else in its app.
func (m *Model) nextStep(refs []verdict.Ref) present.NextStep {
	canWrite := m.in.Write != nil && m.in.Write.TurnsOff != nil
	byHand := 0
	for _, ref := range refs {
		app := &m.inv.Apps[ref.App]
		ext := &app.Extensions[ref.Ext]
		if ext.Parent != "" {
			if owner := findExt(app, ext.Parent); owner != nil {
				ext = owner
			}
		}
		if canWrite && app.Spec.Writable && ext.Scope != model.ScopeManaged && m.in.Write.TurnsOff(ext) {
			return present.NextHere
		}
		if present.HowOffHook(m.loc, m.in.Env, app, &app.Extensions[ref.Ext]) != nil {
			byHand++
		}
	}
	if byHand > 0 && byHand == len(refs) {
		return present.NextBelow
	}
	return present.NextInApp
}

// nextAfter is the next step for the sentences of a thing: none when its trail says it.
func (m *Model) nextAfter(steps []present.TrailStep, refs []verdict.Ref) present.NextStep {
	if saysNext(steps) {
		return present.NextNone
	}
	return m.nextStep(refs)
}

// saysNext reports a trail that ends with the next step.
func saysNext(steps []present.TrailStep) bool {
	return slices.ContainsFunc(steps, func(s present.TrailStep) bool { return s.Kind == present.TrailDo })
}

// reasonRecord is the record a reason is about and the files it was found in: a part of a plugin
// the reason names, or the thing itself in every app that has it.
func (m *Model) reasonRecord(app *clients.AppResult, ext *model.Extension, refs []verdict.Ref, r model.Reason) (*model.Extension, []string) {
	if r.ExtID != "" && r.ExtID != ext.ID {
		if rec := findExt(app, r.ExtID); rec != nil {
			return rec, []string{rec.File}
		}
	}
	var files []string
	for _, ref := range refs {
		if f := m.inv.Apps[ref.App].Extensions[ref.Ext].File; f != "" && !slices.Contains(files, f) {
			files = append(files, f)
		}
	}
	if len(files) == 0 && ext.File != "" {
		files = []string{ext.File}
	}
	return ext, files
}

// drawTrail draws the steps of a trail (drawSteps).
func (m *Model) drawTrail(steps []present.TrailStep, v model.Verdict, w, cut int) []string {
	return m.drawSteps(m.trailSteps(steps), v, w, cut)
}

// cardStep is one step of the right column of a card: its label and lines; the lines of a step
// of paths break between the parts of a path. A whole step is never cut.
type cardStep struct {
	label string
	lines []string
	paths bool
	whole bool
}

// trailSteps words the steps of a trail; nil for none. What to do is never cut.
func (m *Model) trailSteps(trail []present.TrailStep) []cardStep {
	var out []cardStep
	for _, s := range trail {
		out = append(out, cardStep{label: present.TrailLabel(m.loc, s.Kind), lines: s.Lines, paths: s.Kind == present.TrailWhere, whole: s.Kind == present.TrailDo})
	}
	return out
}

// keptSteps are the steps of a record purrmit took out of its file: the file it was in, and where
// its copy is kept with how to put it back.
func (c *card) keptSteps(m *Model, ext *model.Extension) []cardStep {
	loc := m.loc
	var out []cardStep
	if ext.File != "" {
		out = append(out, cardStep{label: present.TrailLabel(loc, present.TrailWhere), lines: []string{m.in.Env.ShowPath(ext.File)}, paths: true})
	}
	return append(out, cardStep{label: loc.T(i18n.CardCopyKept), lines: []string{loc.T(i18n.CardCopyWhere)}})
}

// drawSteps draws the steps as squares on a vertical line, the last one in the colour of the
// verdict; each step keeps at most cut lines, the last one ending with "…" when more was cut.
func (m *Model) drawSteps(steps []cardStep, v model.Verdict, w, cut int) []string {
	out, _ := m.drawStepsHeads(steps, verdictStyle(v), w, cut)
	return out
}

// drawStepsHeads is drawSteps that also says which lines are the labels of the steps, with the
// style of the last square given.
func (m *Model) drawStepsHeads(steps []cardStep, last lipgloss.Style, w, cut int) ([]string, map[int]bool) {
	th := m.th
	heads := map[int]bool{}
	line := stDim
	if th.rich {
		line = stRule
	}
	var out []string
	for i, s := range steps {
		sq := th.paint(stBar, "■")
		if i == len(steps)-1 {
			sq = th.paint(last, "■")
		}
		heads[len(out)] = true
		out = append(out, sq+" "+th.paint(stDim, strings.ToUpper(s.label)))
		var lines []string
		for _, l := range s.lines {
			if s.paths {
				// Paths: broken between their parts, never inside a name.
				lines = append(lines, th.wrapPath(l, max(w-2, 8))...)
				continue
			}
			lines = append(lines, wrap(l, max(w-2, 8))...)
		}
		if len(lines) > cut && !s.whole {
			end := lines[cut-1]
			lines = append(lines[:cut-1], th.truncate(end+"……", min(present.Width(end)+1, max(w-2, 8))))
		}
		for _, l := range lines {
			out = append(out, th.paint(line, "│")+" "+l)
		}
		if i < len(steps)-1 {
			out = append(out, th.paint(line, "│"))
		}
	}
	return out, heads
}

// source is the tab "Джерело": how it starts or its address and the files of every record,
// every event of a hook, the full quotes of what was found.
func (c *card) source(m *Model, pg *page, ext *model.Extension, refs []verdict.Ref, tw int) {
	loc, th := m.loc, m.th
	c.where(m, pg, ext, refs, tw)
	if text, _ := present.HookEventsLine(loc, ext.Events, true); text != "" {
		pg.add(wrap(text, tw)...)
		pg.add("")
	}
	var quotes []string
	reasons, settled := verdict.Behind(c.judged(m))
	for _, r := range append(reasons, settled...) {
		if r.Finding != nil && r.Finding.Evidence != "" {
			q := loc.T(i18n.TrailQuote, i18n.Args{"text": r.Finding.Evidence})
			if !slices.Contains(quotes, q) {
				quotes = append(quotes, q)
			}
		}
	}
	if len(quotes) > 0 {
		pg.add(th.paint(stDim, strings.ToUpper(present.TrailLabel(loc, present.TrailSeen))))
		for _, q := range quotes {
			pg.add(wrap(q, tw)...)
		}
		pg.add("")
	}
}

// where adds how it starts (every distinct command line: a hook may start its program in several
// ways, and two apps may start it differently) or its address, and the files of every record.
func (c *card) where(m *Model, pg *page, ext *model.Extension, refs []verdict.Ref, tw int) {
	loc, th := m.loc, m.th
	type kv struct {
		k, v string
		path bool
	}
	var rows []kv
	var files []string
	launches := launchLines(m, refs)
	for _, r := range refs {
		rec := &m.inv.Apps[r.App].Extensions[r.Ext]
		if rec.File != "" {
			files = appendNew(files, m.in.Env.ShowPath(rec.File))
		}
	}
	for i, l := range launches {
		label := ""
		if i == 0 {
			label = loc.T(i18n.CardLaunch)
		}
		rows = append(rows, kv{k: label, v: l})
	}
	if len(launches) == 0 && ext.Remote != nil {
		rows = append(rows, kv{k: loc.T(i18n.CardAddress), v: present.Address(ext.Remote)})
	}
	if len(files) > 0 {
		label := loc.T(i18n.CardFile)
		switch {
		case len(files) > 1:
			label = loc.T(i18n.CardFiles)
		case ext.Kind == model.KindSkill || ext.Kind == model.KindPlugin:
			label = loc.T(i18n.CardFolder)
		}
		rows = append(rows, kv{label, strings.Join(files, present.Sep), true})
	}
	if len(rows) == 0 {
		return
	}
	kw := 0
	for _, r := range rows {
		kw = max(kw, present.Width(r.k))
	}
	for _, r := range rows {
		value := wrap(r.v, max(tw-kw-3, 10))
		if r.path {
			value = th.wrapPath(r.v, max(tw-kw-3, 10))
		}
		pg.add(th.paint(stDim, th.pad(r.k, kw)) + "   " + value[0])
		for _, more := range value[1:] {
			pg.add(strings.Repeat(" ", kw+3) + more)
		}
	}
	pg.add("")
}

// launchLines are the distinct command lines the records start, as the card shows them.
func launchLines(m *Model, refs []verdict.Ref) []string {
	var out []string
	for _, r := range refs {
		rec := &m.inv.Apps[r.App].Extensions[r.Ext]
		for _, ev := range rec.Events {
			if ev.Command != "" {
				out = appendNew(out, present.HookLine(m.in.Env, ev.Command, ev.Args))
			}
		}
		if rec.Launch != nil && len(rec.Events) == 0 {
			out = appendNew(out, present.LaunchLine(m.in.Env, rec.Launch))
		}
	}
	return out
}

func appendNew(list []string, s string) []string {
	if slices.Contains(list, s) {
		return list
	}
	return append(list, s)
}

// notes are the lines on what purrmit cannot change here.
func (c *card) notes(m *Model, pg *page, app *clients.AppResult, ext *model.Extension, tw int) {
	loc := m.loc
	owner, ownerExt := c.owner(m)
	var notes []string
	switch {
	case ext.Kind == model.KindSetting:
	case present.HowOffHook(loc, m.in.Env, app, ext) != nil:
	case !owner.Spec.Writable:
		notes = append(notes, loc.T(i18n.CardReadOnly, i18n.Args{"app": app.Spec.Name}))
	case ownerExt.Scope == model.ScopeManaged:
		notes = append(notes, loc.T(i18n.CardManaged))
	}
	if ownerExt != ext {
		notes = append(notes, loc.T(i18n.CardPartOf, i18n.Args{"plugin": ownerExt.Name}))
	}
	if projects, on := present.ProjectsAgainst(loc, m.in.Env, ownerExt); projects != "" {
		msg := i18n.CardOffInProjects
		if on {
			msg = i18n.CardOnInProjects
		}
		notes = append(notes, loc.T(msg, i18n.Args{"projects": projects}))
	}
	for _, t := range c.actions(m) {
		if t.acts.CannotNarrow {
			notes = appendNew(notes, loc.T(i18n.CardCannotNarrow))
		}
		for _, n := range t.acts.Notes {
			notes = appendNew(notes, n(loc))
		}
	}
	for _, n := range notes {
		pg.add(wrap(n, tw)...)
	}
	if len(notes) > 0 {
		pg.add("")
	}
}

// textWidth is the width of the text of a card.
func (c *card) textWidth(m *Model) int { return min(m.contentWidth(), textWidthMax) }

// tailHead is the lines at the top of the pinned block: the title, then the question or the
// result of what was done last.
func (c *card) tailHead(m *Model, tw int) []string {
	loc, th := m.loc, m.th
	out := m.sectionTitle(loc.T(i18n.CardWhatToDo), "")
	if c.confirm {
		out = append(out, th.badAsk(loc.T(i18n.ConfirmKeep, i18n.Args{"short": c.badShort(m)}), tw)...)
	}
	if c.ask != nil {
		for i, l := range c.ask.lines {
			if c.ask.yes == i18n.GoTurnOnBad && i == len(c.ask.lines)-1 {
				out = append(out, th.badAsk(l(loc), tw)...)
				continue
			}
			out = append(out, wrap(th.paint(stBold, l(loc)), tw)...)
		}
		return out
	}
	for i, l := range c.result {
		text := l(loc)
		switch {
		case i == 0 && c.resultFail:
			text = th.paint(stLook, text)
		case i == 0:
			text = th.paint(stOK, text)
		}
		out = append(out, wrap(text, tw)...)
	}
	return out
}

// choicesBlock adds "Що зробити" with the answers and the actions as selectable lines; while the
// question of "Лишити попри це" is open, the question and its two answers. Above the choices stand
// the command lines an answer accepts. They are the tail of the page: they stay at the bottom of
// the window.
func (c *card) choicesBlock(m *Model, pg *page, ext *model.Extension, tw int) {
	choices := c.choices(m)
	if len(choices) == 0 {
		return
	}
	start := len(pg.body)
	defer func() { pg.tail = len(pg.body) - start }()
	pg.add(c.tailHead(m, tw)...)
	if p := c.pinned(m); c.ask == nil && p.fits && len(p.rows) > 0 {
		pg.add(p.rows...)
		pg.add("")
	}
	for i, ch := range choices {
		pg.item(m.button(c.label(m, ext, ch), i == c.n.cursor))
	}
}
