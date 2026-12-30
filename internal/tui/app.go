package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// The screen of one app: one
// group per kind, in the order of present.Groups, each counting every thing of its kind; what is
// bad and what is worth a look come first in it, each row with its reason. A group that holds
// such a thing is open by default, the others closed. A plugin row opens the list of its parts on
// the same screen type. In the wide layout the same list is the right pane of "2 Застосунки".

// appRef points at an app of the inventory, and at a plugin inside it when parent is set.
type appRef struct {
	app    int
	parent string
}

// extRef points at one extension of the inventory.
type extRef struct{ app, ext int }

// nameColumnMax is the widest the name column of a list gets; longer names are cut with "…".
const nameColumnMax = 28

type appScreen struct {
	n   nav
	sel selection
	ref appRef
}

func newAppScreen(m *Model, arg any) screen {
	ref, ok := arg.(appRef)
	if !ok || ref.app < 0 || ref.app >= len(m.inv.Apps) {
		return nil
	}
	s := &appScreen{ref: ref}
	s.n.cursor = s.firstThing(m)
	return s
}

func (s *appScreen) nav() *nav { return &s.n }

func (s *appScreen) key(m *Model, k tea.KeyPressMsg) (bool, tea.Cmd) {
	if k.String() != "right" && k.String() != "l" {
		return false, nil
	}
	// → on a closed group opens it, on an open one moves into it; on a thing it opens it.
	entries := s.entries(m)
	if s.n.cursor < 0 || s.n.cursor >= len(entries) {
		return true, nil
	}
	if e := entries[s.n.cursor]; e.head && e.group.open {
		if s.n.cursor+1 < len(entries) && !entries[s.n.cursor+1].head {
			s.n.to(s.n.cursor + 1)
		}
		return true, nil
	}
	return true, m.activateCursor()
}

// appGroup is one group of the page: its header and its rows, flagged first.
type appGroup struct {
	head groupHead
	kind present.Group
	rows []int
}

// groups are the groups of the page: every kind that has something, and the three every user
// meets even when empty (present.Group.Always), closed with 0.
func (s *appScreen) groups(m *Model) []appGroup {
	app := &m.inv.Apps[s.ref.app]
	byKind := map[present.Group][]int{}
	flagged := map[present.Group][]verdict.Item{}
	for _, v := range []model.Verdict{model.VerdictBad, model.VerdictLook} {
		for _, i := range present.TopLevel(app) {
			if app.Extensions[i].Judgement.Verdict == v {
				g := present.GroupOf(app.Extensions[i].Kind)
				byKind[g] = append(byKind[g], i)
				flagged[g] = append(flagged[g], verdict.Item{Refs: []verdict.Ref{{App: s.ref.app, Ext: i}}})
			}
		}
	}
	for _, i := range present.TopLevel(app) {
		if app.Extensions[i].Judgement.Verdict <= model.VerdictOK {
			g := present.GroupOf(app.Extensions[i].Kind)
			byKind[g] = append(byKind[g], i)
		}
	}
	var out []appGroup
	for _, g := range present.Groups {
		rows := byKind[g]
		// An empty kind says "0": it was looked for and none is there. Where a settings file could
		// not be read that is not known, so an empty kind is left out.
		if len(rows) == 0 && (!g.Always() || len(app.Problems) > 0) {
			continue
		}
		head := groupHead{key: appGroupKey(app, g), title: present.GroupName(m.loc, g), count: len(rows)}
		keys := func() []string { return m.itemKeys(flagged[g]) }
		// An empty kind is always shut: there is nothing to open.
		// The switches of the app are facts to read, so their group starts open too.
		head.open = len(rows) > 0 && m.groupOpen(head.key, len(flagged[g]) > 0 || g == present.GroupSettings, keys)
		head.flagged = keys
		out = append(out, appGroup{head: head, kind: g, rows: rows})
	}
	return out
}

// appEntry is one selectable entry of the page: a group header, or a record of an open group.
type appEntry struct {
	head  bool
	group groupHead
	ext   int
}

// entries are the selectable entries in cursor order.
func (s *appScreen) entries(m *Model) []appEntry {
	if s.ref.parent != "" {
		var out []appEntry
		for _, i := range s.parts(m) {
			out = append(out, appEntry{ext: i})
		}
		return out
	}
	var out []appEntry
	for _, g := range s.groups(m) {
		out = append(out, appEntry{head: true, group: g.head})
		if g.head.open {
			for _, i := range g.rows {
				out = append(out, appEntry{group: g.head, ext: i})
			}
		}
	}
	return out
}

// keep puts the cursor back on its entry when the groups changed under it: a group of the same
// app opened or closed on another copy of the page, an answer.
func (s *appScreen) keep(m *Model) {
	app := &m.inv.Apps[s.ref.app]
	entries := s.entries(m)
	ids := make([]string, len(entries))
	for i, e := range entries {
		ids[i] = e.group.key + "|"
		if !e.head {
			ids[i] += app.Extensions[e.ext].ID
		}
	}
	s.sel.keep(&s.n, ids)
}

// firstThing is where the cursor starts: on the first record of the first open group,
// else on the first header.
func (s *appScreen) firstThing(m *Model) int {
	for i, e := range s.entries(m) {
		if !e.head {
			return i
		}
	}
	return 0
}

// parts are the records of the plugin the screen shows.
func (s *appScreen) parts(m *Model) []int {
	app := &m.inv.Apps[s.ref.app]
	var out []int
	for i := range app.Extensions {
		if app.Extensions[i].Parent == s.ref.parent {
			out = append(out, i)
		}
	}
	return out
}

func (s *appScreen) activate(m *Model, i int) tea.Cmd {
	entries := s.entries(m)
	if i < 0 || i >= len(entries) {
		return nil
	}
	e := entries[i]
	if e.head {
		// A header with 0 does not open, and nothing is saved for it.
		if e.group.count > 0 {
			m.toggleGroup(e.group)
		}
		return nil
	}
	app := &m.inv.Apps[s.ref.app]
	ext := &app.Extensions[e.ext]
	if ext.Kind == model.KindPlugin && s.ref.parent == "" && len(present.Children(app, ext.ID)) > 0 {
		m.open(ScreenApp, appRef{app: s.ref.app, parent: ext.ID})
		return nil
	}
	m.open(ScreenCard, extRef{app: s.ref.app, ext: e.ext})
	return nil
}

func (s *appScreen) crumb(m *Model) string {
	app := &m.inv.Apps[s.ref.app]
	if s.ref.parent != "" {
		if plugin := findExt(app, s.ref.parent); plugin != nil {
			return plugin.Name
		}
	}
	return app.Spec.Name
}

func (s *appScreen) render(m *Model) page {
	loc, th := m.loc, m.th
	app := &m.inv.Apps[s.ref.app]
	pg := page{keys: []hint{{keyArrows, i18n.KeySelect}, {keyEnter, i18n.KeyOpenFold}, {keyEsc, i18n.KeyBack}}}
	if s.ref.parent != "" {
		pg.keys[1].word = i18n.KeyOpen
		if plugin := findExt(app, s.ref.parent); plugin != nil {
			pg.title = plugin.Name
		}
		pg.right = th.paint(stDim, present.Kind(loc, model.KindPlugin)+present.Sep+app.Spec.Name)
		s.renderParts(m, &pg, app)
		return pg
	}
	pg.title = app.Spec.Name
	pg.right = th.paint(stDim, present.AppCount(loc, app))
	if !app.Spec.Writable {
		pg.add(wrap(loc.T(i18n.ListReadOnlyApp, i18n.Args{"app": app.Spec.Name}), m.contentWidth())...)
		if text := present.ClaudeHooksToo(loc, m.in.Env, m.inv.Apps, app); text != "" {
			pg.add(wrap(text, m.contentWidth())...)
		}
		pg.add("")
	}
	if line := present.AppNoProgram(loc, app); line != "" {
		pg.add(wrap(line, m.contentWidth())...)
		pg.add("")
	}
	for _, p := range app.Problems {
		pg.add(wrap(present.ProblemLine(loc, app.Spec.Name, p), m.contentWidth())...)
		pg.add(th.paint(stDim, m.in.Env.ShowPath(p.File)), "")
	}
	top := present.TopLevel(app)
	nameW := 0
	for _, i := range top {
		nameW = max(nameW, present.Width(present.Name(m.loc, &app.Extensions[i])))
	}
	c := columns{mark: true}
	c.nameW = min(nameW, m.nameCap(c))
	entry := 0
	sel := func() bool {
		entry++
		return s.n.cursor == entry-1
	}
	groups := s.groups(m)
	for gi, g := range groups {
		if gi > 0 && groups[gi-1].head.open {
			pg.add("")
		}
		pg.item(m.groupHeader(g.head, g.head.title, sel())...)
		if !g.head.open {
			continue
		}
		if len(g.rows) == 0 {
			pg.add("  " + th.paint(stDim, loc.T(i18n.AppGroupEmpty)))
		}
		for _, i := range g.rows {
			r := m.extRow(app, &app.Extensions[i], false)
			if r.fact {
				pg.item(m.drawFact(r, c, sel())...)
				continue
			}
			// Every row of a group carries its mark: ✓ for what is fine.
			r.v = max(r.v, model.VerdictOK)
			pg.item(m.drawExt(r, c, sel())...)
		}
	}
	if len(top) == 0 && len(app.Problems) == 0 {
		// The kinds above, all with 0, show what was looked for; one line says why.
		pg.add("", loc.T(i18n.ListAppEmpty, i18n.Args{"app": app.Spec.Name}))
	}
	return pg
}

// renderParts lists the parts of a plugin: one row each, the symbol of its verdict when it is not
// fine.
func (s *appScreen) renderParts(m *Model, pg *page, app *clients.AppResult) {
	parts := s.parts(m)
	rows := make([]row, len(parts))
	for k, i := range parts {
		rows[k] = m.extRow(app, &app.Extensions[i], true)
	}
	c := m.fitColumns(rows)
	for k, r := range rows {
		pg.item(m.drawExt(r, c, s.n.cursor == k)...)
	}
}

// extRow is the row of one record: its reason when it is not fine, else what it is,
// and on the right the other apps, a state that is not "on" and the user's answer. withKind adds
// the kind column (the groups are already by kind).
func (m *Model) extRow(app *clients.AppResult, ext *model.Extension, withKind bool) row {
	loc := m.loc
	r := row{name: present.Name(loc, ext), text: present.RowText(loc, m.in.Env, app, ext), tail: present.RowTail(loc, m.in.Env, ext)}
	if a, e := m.indexOf(app, ext); a >= 0 {
		// The folder of a twin leads the text, which is cut last.
		r.text = m.withTwin(a, e, r.text)
	}
	if withKind {
		r.kind = present.Kind(loc, ext.Kind)
	}
	switch v := ext.Judgement.Verdict; {
	case ext.Kind == model.KindSetting:
		r.fact = true
	case v > model.VerdictOK:
		r.v = v
	case ext.Judgement.Updated():
		r.update = true
	default:
		r.dim, r.off = true, ext.Judgement.Off
	}
	if m.in.Hints != nil && len(m.in.Hints(ext)) > 0 && (ext.Kind != model.KindPlugin || len(present.Children(app, ext.ID)) == 0) {
		tail := loc.T(i18n.BadgeNotWorking)
		if r.tail != "" {
			tail += present.Sep + r.tail
		}
		r.tail = tail
	}
	return r
}

func findExt(app *clients.AppResult, id string) *model.Extension {
	for i := range app.Extensions {
		if app.Extensions[i].ID == id {
			return &app.Extensions[i]
		}
	}
	return nil
}
