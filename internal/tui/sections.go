package tui

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
)

// The sections "2 Застосунки" and "3 Перевірка".

// appsListW is the width of the list of apps next to the app's page.
const appsListW = 30

// appsSection lists the apps. In the wide layout the page of the selected app stands next to the
// list as a list of its own: →, Enter or Tab put the focus there, ← or Esc bring it back.
// In one column Enter opens the app's page.
type appsSection struct {
	n    nav
	apps []int
	// right is the page of the selected app; focusRight is true while the arrows move in it.
	right      *appScreen
	focusRight bool
}

func newAppsSection(m *Model) screen { return &appsSection{apps: newHome(m).apps} }

// nav is the cursor of the list that has the focus.
func (s *appsSection) nav() *nav {
	if s.focusRight && s.right != nil {
		return &s.right.n
	}
	return &s.n
}

func (s *appsSection) crumb(m *Model) string {
	if s.focusRight && s.right != nil && m.top() != screen(s) {
		// A card opened from the app's page: "ЗАСТОСУНКИ › CODEX › MCP-СЕРВЕР".
		return m.loc.T(i18n.MenuApps) + " › " + m.inv.Apps[s.right.ref.app].Spec.Name
	}
	return m.loc.T(i18n.MenuApps)
}

// sync keeps the right pane on the selected app; another app starts at its own first thing.
// keep keeps the selection of the right pane (the list of apps itself does not change).
func (s *appsSection) keep(m *Model) {
	if s.right != nil {
		s.right.keep(m)
	}
}

func (s *appsSection) sync(m *Model) {
	if len(s.apps) == 0 {
		s.right, s.focusRight = nil, false
		return
	}
	a := s.apps[clamp(s.n.cursor, 0, len(s.apps)-1)]
	if s.right == nil || s.right.ref.app != a {
		s.right = &appScreen{ref: appRef{app: a}}
		s.right.n.cursor = s.right.firstThing(m)
	}
}

func (s *appsSection) key(m *Model, k tea.KeyPressMsg) (bool, tea.Cmd) {
	if !m.wide() || len(s.apps) == 0 {
		return false, nil
	}
	if s.focusRight {
		switch k.String() {
		case "left", "h", "esc", "backspace", "tab", "shift+tab":
			s.focusRight = false
			return true, nil
		case "right", "l":
			return s.right.key(m, k)
		}
		return false, nil
	}
	switch k.String() {
	case "right", "l", "tab":
		s.sync(m)
		s.focusRight = true
		return true, nil
	}
	return false, nil
}

func (s *appsSection) activate(m *Model, i int) tea.Cmd {
	if s.focusRight && s.right != nil {
		return s.right.activate(m, i)
	}
	if i < 0 || i >= len(s.apps) {
		return nil
	}
	if m.wide() {
		s.n.to(i)
		s.sync(m)
		s.focusRight = true
		return nil
	}
	m.open(ScreenApp, appRef{app: s.apps[i]})
	return nil
}

// paneClick is a click on the other list: it takes the focus and acts as Enter there.
func (s *appsSection) paneClick(m *Model, y int) tea.Cmd {
	if s.focusRight {
		left := s.left(m)
		for i, it := range left.items {
			if line := s.n.scroll + y; line >= it.start && line < it.end {
				s.focusRight = false
				s.n.to(i)
				return s.activate(m, i)
			}
		}
		return nil
	}
	s.sync(m)
	right := s.rightPage(m)
	for i, it := range right.items {
		if line := s.right.n.scroll + y; line >= it.start && line < it.end {
			s.focusRight = true
			s.right.n.to(i)
			s.right.keep(m)
			return s.right.activate(m, i)
		}
	}
	return nil
}

func (s *appsSection) render(m *Model) page {
	th := m.th
	if len(s.apps) == 0 {
		pg := page{keys: []hint{{"/", i18n.KeySearch}, {keySection, i18n.KeySection}, {"q", i18n.KeyQuit}}}
		pg.add((&home{}).noApps(m)...)
		return pg
	}
	right := th.paint(stDim, m.counts(s.apps, m.contentWidth()-present.Width(s.crumb(m))-2))
	if !m.wide() {
		s.focusRight = false
		pg := s.left(m)
		pg.right = right
		return pg
	}
	s.sync(m)
	cw := m.contentWidth()
	paneW := cw - appsListW - 4
	var pg page
	if s.focusRight {
		// The app's page has the arrows; the list of apps stands on the left without them.
		restore := m.blurred()
		left := s.left(m)
		restore()
		pg = s.rightPage(m)
		pg.pane = &pane{from: 0, to: -1, listW: paneW, width: appsListW, lines: scrolled(left.body, left.bgs, s.n.scroll), flat: true, left: true}
	} else {
		pg = s.left(m)
		restore := m.blurred()
		rp := s.rightPage(m)
		restore()
		pg.pane = &pane{from: 0, to: -1, listW: appsListW, width: paneW, lines: scrolled(rp.body, rp.bgs, s.right.n.scroll), flat: true}
	}
	pg.right = right
	return pg
}

// scrolled are the lines of a list from its scroll offset on, each with its background mark.
func scrolled(body []string, bgs map[int]lineBG, from int) []string {
	var out []string
	for j := max(from, 0); j < len(body); j++ {
		line := body[j]
		if bg := bgs[j]; bg != lineBase {
			line = bgMark + string(rune('0'+bg)) + line
		}
		out = append(out, line)
	}
	return out
}

// left is the list of apps: two lines each, the selected one with the bar.
func (s *appsSection) left(m *Model) page {
	loc, th := m.loc, m.th
	pg := page{keys: []hint{
		{keyArrows, i18n.KeySelect}, {keyEnter, i18n.KeyOpen}, {"←", i18n.KeyMenu}, {keySection, i18n.KeySection}, {"/", i18n.KeySearch}, {"q", i18n.KeyQuit},
	}}
	listW := m.contentWidth()
	if m.wide() {
		listW = appsListW
	}
	defer m.column(listW)()
	if !m.wide() {
		// In one column the header above already says "ЗАСТОСУНКИ".
		pg.add("")
	}
	for k, i := range s.apps {
		if k > 0 {
			pg.add("")
		}
		app := &m.inv.Apps[i]
		count := present.AppRowCount(loc, app)
		if !app.Spec.Writable {
			count += present.Sep + loc.T(i18n.SummaryViewOnly)
		}
		mark := ""
		if v, n, ok := present.AppMark(app); ok {
			mark = present.Mark(v, th.ascii)
			if n > 0 {
				mark += " " + strconv.Itoa(n)
			}
			mark = th.paint(verdictStyle(v), mark)
		}
		name := th.truncate(app.Spec.Name, listW-3-present.Width(mark)-2)
		second := th.paint(stDim, th.truncate(count, listW-2))
		if k == s.n.cursor {
			edge := " "
			if th.rich {
				edge = th.markerPainted()
			}
			first := th.selected(th.marker()+" ", model.VerdictNone, name)
			pg.item(m.spreadSel(first, mark), th.onLine(th.selBG(), edge+" "+second))
			continue
		}
		pg.item(m.spread("  "+th.paint(stBold, name), mark), "  "+second)
	}
	return pg
}

// rightPage is the page of the selected app as the right list: its name and count over
// a rule, then its groups.
func (s *appsSection) rightPage(m *Model) page {
	th := m.th
	paneW := m.contentWidth() - appsListW - 4
	defer m.column(paneW)()
	sub := s.right.render(m)
	pg := page{keys: []hint{
		{keyArrows, i18n.KeySelect}, {keyEnter, i18n.KeyOpenFold}, {"←", i18n.KeyToApps}, {keySection, i18n.KeySection}, {"/", i18n.KeySearch}, {"q", i18n.KeyQuit},
	}}
	pg.add(m.spread(th.paint(stBold, m.inv.Apps[s.right.ref.app].Spec.Name), sub.right), th.rule(paneW), "")
	off := len(pg.body)
	for j, l := range sub.body {
		if bg := sub.bgs[j]; bg != lineBase {
			l = bgMark + string(rune('0'+bg)) + l
		}
		pg.add(l)
	}
	for _, it := range sub.items {
		pg.items = append(pg.items, span{it.start + off, it.end + off})
	}
	return pg
}

// spreadSel is spread for a selected line: the background mark stays at its start.
func (m *Model) spreadSel(left, right string) string {
	bg, text := splitBG(left)
	return m.th.onLine(bg, m.spread(text, right))
}

// linkScreen is the section "Перевірка": the call and the link field moved from home. Enter
// checks the link (check.go).
type linkScreen struct {
	n     nav
	field field
	// focus is true while keys go into the field, digits included. The section opens without it
	// (a digit, a click); a letter, a paste or Enter gives it, Esc on an empty field takes it
	// back (Esc with text in the field clears it first).
	focus bool
	// empty is true after Enter in the empty field, until something is typed or the focus goes.
	empty bool
}

func newLink() screen { return &linkScreen{} }

func (s *linkScreen) nav() *nav                    { return &s.n }
func (s *linkScreen) crumb(m *Model) string        { return m.loc.T(i18n.MenuCheck) }
func (s *linkScreen) activate(*Model, int) tea.Cmd { return nil }

func (s *linkScreen) paste(_ *Model, text string) {
	s.focus, s.empty = true, false
	s.field.insert(text)
}

func (s *linkScreen) key(m *Model, k tea.KeyPressMsg) (bool, tea.Cmd) {
	if !s.focus {
		switch {
		case k.String() == "enter":
			s.focus = true
			if strings.TrimSpace(s.field.text) != "" {
				return s.key(m, k)
			}
			return true, nil
		case printable(k) && !strings.Contains("12345q/,?", k.String()) && k.String() != "space":
			// h and l are typed too: a link usually starts with "h".
			s.focus = true
			s.field.end()
			s.field.typeText(k.Text)
			return true, nil
		}
		// ← and Esc go to the menu (the shared keys).
		return false, nil
	}
	switch k.String() {
	case "enter":
		if strings.TrimSpace(s.field.text) == "" {
			s.empty = true
			return true, nil
		}
		// The interface goes online only here, when the user asks. An input without the
		// check (a demo of an older input) leaves the link in the field.
		return true, m.openCheck(s.field.text)
	case "esc":
		s.empty = false
		if s.field.text != "" {
			s.field.clear()
		} else {
			s.focus = false
		}
		return true, nil
	case "space":
		s.empty = false
		s.field.typeText(" ")
		return true, nil
	}
	if s.field.move(k) {
		return true, nil
	}
	if s.field.edit(k) {
		s.empty = false
		return true, nil
	}
	return false, nil
}

func (s *linkScreen) render(m *Model) page {
	loc, th := m.loc, m.th
	pg := page{right: th.paint(stDim, loc.T(i18n.CheckNote)), keepEnter: true, keys: []hint{
		{keyEnter, i18n.KeyCheck}, {"←", i18n.KeyMenu}, {keySection, i18n.KeySection}, {"q", i18n.KeyQuit},
	}}
	switch {
	case s.focus && s.field.text != "":
		// In the field q and the digits are typed: Esc is the way out, clearing first.
		pg.keys = []hint{{keyEnter, i18n.KeyCheck}, {keyEsc, i18n.KeyClear}}
	case s.focus:
		pg.keys = []hint{{keyEnter, i18n.KeyCheck}, {keyEsc, i18n.KeyBack}}
	}
	fw := min(m.contentWidth(), fieldWidth)
	if !th.rich {
		// The mark of the field stands left of its box.
		fw = min(m.contentWidth()-2, fieldWidth)
	}
	pg.add(th.paint(stBold, loc.T(i18n.HomeLinkTitle)), "")
	hintText := loc.T(i18n.HomeLinkHint)
	line := s.field.render(th, hintText, fw-4)
	switch {
	case !s.focus && s.field.text == "":
		line = th.paint(stDim, th.truncate(hintText, fw-4))
	case !s.focus && s.field.sel:
		line = s.field.selected(th, fw-4)
	case !s.focus:
		// Without the focus the field shows its text and no cursor.
		line = th.truncate(s.field.text, fw-4)
	}
	if th.rich {
		// The field is the one place of this section: its bar is blue whenever the focus is in the
		// section, typing or not (the cursor shows typing), and grey while the menu has it, so the
		// screen keeps exactly one blue bar.
		bar := stBarGrey
		if !th.blur {
			bar = stBar
		}
		pg.add(m.callout(lineSurf, bar, "", []string{line})...)
	} else {
		// In the plain modes the field carries the mark of a selection: "›" (">" in ASCII) while
		// the focus is in the section, "·" ("-") while the menu has it.
		mt := th
		for i, l := range th.box([]string{line}, fw, stFrame) {
			prefix := "  "
			if i == 1 {
				prefix = mt.markerPainted() + " "
			}
			pg.add(prefix + l)
		}
	}
	if s.empty {
		pg.add(indent("  ", wrap(th.paint(stLook, loc.T(i18n.HomeLinkEmpty)), m.contentWidth()-2))...)
	}
	pg.add("", "  "+th.paint(stKey, keyEnter)+" "+th.paint(stDim, loc.T(i18n.KeyCheck)))
	if len(m.in.CheckExamples) > 0 {
		// The demo's made-up links, to type or paste: one per line, never broken.
		pg.add("", "  "+th.paint(stDim, loc.T(i18n.CheckDemoLinks)))
		for _, l := range m.in.CheckExamples {
			pg.add("    " + th.truncate(l, m.contentWidth()-4))
		}
	}
	return pg
}
