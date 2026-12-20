package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/i18n"
)

// notice says what a change did when the record it was made on is gone from the scan (removed):
// the name, the app, the lines of the result; «Назад» and «Історія змін», where it can be put back.

type notice struct {
	n         nav
	name, app string
	lines     []Words
}

func newNotice(name, app string, lines []Words) screen {
	return &notice{name: name, app: app, lines: lines}
}

func (s *notice) nav() *nav                                   { return &s.n }
func (s *notice) key(*Model, tea.KeyPressMsg) (bool, tea.Cmd) { return false, nil }
func (s *notice) crumb(m *Model) string                       { return s.name }

func (s *notice) activate(m *Model, i int) tea.Cmd {
	switch i {
	case 0:
		m.pop()
	case 1:
		m.pop()
		m.open(ScreenHistory, nil)
	}
	return nil
}

func (s *notice) render(m *Model) page {
	loc, th := m.loc, m.th
	tw := min(m.contentWidth(), textWidthMax)
	pg := page{keys: []hint{{keyArrows, i18n.KeySelect}, {keyEnter, i18n.KeyRun}, {keyEsc, i18n.KeyBack}}}
	pg.add(wrap(th.paint(stBold, s.name), tw)...)
	pg.add(th.paint(stDim, s.app), "")
	for i, l := range s.lines {
		text := l(loc)
		if i == 0 {
			text = th.paint(stOK, text)
		}
		pg.add(wrap(text, tw)...)
	}
	pg.add("")
	pg.item(m.button(loc.T(i18n.AnswerBack), s.n.cursor == 0))
	if _, ok := registry[ScreenHistory]; ok {
		pg.item(m.button(loc.T(i18n.SettingsHistory), s.n.cursor == 1))
	}
	return pg
}
