package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// Test hooks for the external test package (which may import internal/demo).

// Names lists the names of the records of an app, one per line.
func (m *Model) Names(app string) string {
	var out []string
	for i := range m.inv.Apps {
		if m.inv.Apps[i].Spec.Name != app {
			continue
		}
		for _, e := range m.inv.Apps[i].Extensions {
			out = append(out, e.Name)
		}
	}
	return strings.Join(out, "\n")
}

// Judgement is the judgement of the record named "app/extension".
func (m *Model) Judgement(name string) (model.Judgement, bool) {
	for i := range m.inv.Apps {
		app := &m.inv.Apps[i]
		for _, e := range app.Extensions {
			if app.Spec.Name+"/"+e.Name == name {
				return e.Judgement, true
			}
		}
	}
	return model.Judgement{}, false
}

// LoadNow runs discovery on the test's goroutine and lands on home, as a fast scan does.
func (m *Model) LoadNow() { m.LoadNowCmd() }

// LoadNowCmd is LoadNow returning what the end of the scan asks to run (the lookups).
func (m *Model) LoadNowCmd() tea.Cmd {
	var inv = m.in.Load(nil)
	_, cmd := m.Update(scanDoneMsg{inv: inv})
	return cmd
}

// ScanApp reports one app of a scan that is still running.
func (m *Model) ScanApp(app clients.AppResult) { m.Update(scanAppMsg{app: app}) }

// ScanSlow fires the timer after which the scan screen shows.
func (m *Model) ScanSlow() { m.Update(scanSlowMsg{}) }

// Loaded reports whether discovery finished.
func (m *Model) Loaded() bool { return m.loaded }

// Asking reports whether the lookups question is open.
func (m *Model) Asking() bool { return m.ask }

// Frame is the raw screen content.
func (m *Model) Frame() string { return m.View().Content }

// Screen names the screen on top: its type and, for lists and cards, what it shows.
func (m *Model) Screen() string {
	switch s := m.top().(type) {
	case *home:
		return "home"
	case *appScreen:
		app := m.inv.Apps[s.ref.app]
		if s.ref.parent != "" {
			return "app:" + app.Spec.Name + ":" + findExt(&app, s.ref.parent).Name
		}
		return "app:" + app.Spec.Name
	case *card:
		_, ext := s.target(m)
		return "card:" + string(ext.Client) + ":" + ext.Name
	case *search:
		return "search"
	case *settingsScreen:
		return "settings"
	case *helpScreen:
		return "help"
	case *aboutScreen:
		return "about"
	case *appsSection:
		if s.focusRight {
			return "apps:" + m.inv.Apps[s.right.ref.app].Spec.Name
		}
		return "apps"
	case *linkScreen:
		return "link"
	case *checkScreen:
		return "check:" + [...]string{"running", "result", "failed", "several"}[s.phase]
	case *findingsScreen:
		return "check:all"
	case *projectWhole:
		return "check:whole"
	case *folderField:
		return "install:folder"
	case *whereScreen:
		return "install:where"
	case *keysScreen:
		return "install:keys"
	case *doneScreen:
		return "install:done"
	case *skillScreen:
		return "skill"
	case nil:
		return ""
	}
	return fmt.Sprintf("%T", m.top())
}

// Depth is the number of open screens.
func (m *Model) Depth() int { return len(m.stack) }

// Field is the text of the link field of the section "Перевірка".
func (m *Model) Field() string {
	if l, ok := m.roots[secCheck].(*linkScreen); ok {
		return l.field.text
	}
	return ""
}

// Section is the number of the active section, 1 to 5.
func (m *Model) Section() int { return m.section + 1 }

// Cursor and Scroll are the cursor and the scroll offset of the screen on top.
func (m *Model) Cursor() int { return m.top().nav().cursor }
func (m *Model) Scroll() int { return m.top().nav().scroll }

// SetDepth draws with another colour depth from now on (Input.Color must be on for colours).
func (m *Model) SetDepth(d Depth) { m.setDepth(d) }

// MenuRow is the window row of a section in the sidebar.
func MenuRow(section int) int { return menuRow(section - 1) }

// MenuX is the window column of a section in the top menu.
func (m *Model) MenuX(section int) int { return m.menuItems()[section-1].x0 + 1 }

// Open opens a screen by name: "app" with the app's name, "card" with "app/extension",
// "plugin" with "app/plugin", or any other registered screen.
func (m *Model) Open(id ScreenID, arg string) error {
	switch id {
	case ScreenApp:
		for i := range m.inv.Apps {
			if m.inv.Apps[i].Spec.Name == arg {
				m.open(ScreenApp, appRef{app: i})
				return nil
			}
		}
	case ScreenCard, "plugin":
		for i := range m.inv.Apps {
			app := &m.inv.Apps[i]
			for j := range app.Extensions {
				if app.Spec.Name+"/"+app.Extensions[j].Name != arg {
					continue
				}
				if id == "plugin" {
					m.open(ScreenApp, appRef{app: i, parent: app.Extensions[j].ID})
				} else {
					m.open(ScreenCard, extRef{app: i, ext: j})
				}
				return nil
			}
		}
	default:
		m.open(id, nil)
		return nil
	}
	return fmt.Errorf("nothing named %q", arg)
}

// Send passes a message through Update.
func (m *Model) Send(msg tea.Msg) tea.Cmd {
	_, cmd := m.Update(msg)
	return cmd
}

// EachCard opens the card of every record of every app in turn and calls look on it.
func (m *Model) EachCard(look func(name string)) {
	for i := range m.inv.Apps {
		for j := range m.inv.Apps[i].Extensions {
			depth := len(m.stack)
			m.open(ScreenCard, extRef{app: i, ext: j})
			look(m.inv.Apps[i].Spec.Name + "/" + m.inv.Apps[i].Extensions[j].Name)
			m.stack = m.stack[:depth]
		}
	}
}

// EachApp opens the screen of every app in turn and calls look on it.
func (m *Model) EachApp(look func(name string)) {
	for i := range m.inv.Apps {
		depth := len(m.stack)
		m.open(ScreenApp, appRef{app: i})
		look(m.inv.Apps[i].Spec.Name)
		m.stack = m.stack[:depth]
	}
}

// FineCounts are the rows of the group "У порядку" and the count its header shows.
func (m *Model) FineCounts() (rows, count int) {
	return len(verdict.FineThings(m.inv.Apps)), verdict.Machine(m.inv.Apps).Fine
}

// MenuFocused reports whether the arrows move along the menu.
func (m *Model) MenuFocused() bool { return m.menuFocus }

// Groups is the state of the groups as the model keeps it.
func (m *Model) Groups() store.View { return m.view }

// CardTab is the tab of the card on top: 0 "Суть", 1 "Джерело"; -1 when no card is on top.
func (m *Model) CardTab() int {
	if c, ok := m.top().(*card); ok {
		return c.tab
	}
	return -1
}

// Typing reports whether keys go into the field of "Перевірка".
func (m *Model) Typing() bool {
	if s, ok := m.top().(*linkScreen); ok {
		return s.focus
	}
	return false
}

// SearchText is the query of the search on top; "" when the search is not on top.
func (m *Model) SearchText() string {
	if s, ok := m.top().(*search); ok {
		return s.field.text
	}
	return ""
}

// GroupKeys are the keys of every group the screens can save for an app: Overview's and the
// app's kinds.
func GroupKeys(app string) []string {
	out := []string{groupBad, groupLook, groupFine, groupOff, groupApps}
	for _, id := range kindIDs {
		out = append(out, "app/"+app+"/"+id)
	}
	return out
}

// CloseGroup closes an open group of Overview as a toggle elsewhere would, without moving
// Overview's cursor.
func (m *Model) CloseGroup(key string) {
	h, ok := m.roots[secOverview].(*home)
	if !ok {
		return
	}
	for _, g := range h.groups(m) {
		if g.head.key == key && g.head.open {
			m.toggleGroup(g.head)
		}
	}
}

// ItemKeyRuns is how many lists of keys the screens have made.
func ItemKeyRuns() int { return itemKeyRuns }

// KeepAndRecordSequences makes every frame keep all its escape sequences; the returned function
// puts the filter back and gives how many sequences the frames carried and those of them the
// theme does not own.
func KeepAndRecordSequences() (restore func() (total int, foreign []string)) {
	old := keepInFrame
	n := 0
	var other []string
	keepInFrame = func(seq string) bool {
		n++
		if !ownSequence(seq) {
			other = append(other, seq)
		}
		return true
	}
	return func() (int, []string) {
		keepInFrame = old
		return n, other
	}
}
