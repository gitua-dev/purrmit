package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/i18n"
)

// About purrmit (settings): version, licence, repository, the channel.

type aboutScreen struct{ n nav }

func newAbout(*Model) screen { return &aboutScreen{} }

func (s *aboutScreen) nav() *nav                                   { return &s.n }
func (s *aboutScreen) key(*Model, tea.KeyPressMsg) (bool, tea.Cmd) { return false, nil }
func (s *aboutScreen) activate(*Model, int) tea.Cmd                { return nil }

func (s *aboutScreen) render(m *Model) page {
	loc, th := m.loc, m.th
	pg := page{title: loc.T(i18n.SettingsAbout), keys: []hint{{keyEsc, i18n.KeyBack}}}
	version := m.in.Version
	if version == "" {
		version = "dev"
	}
	pg.add(th.paint(stBold, loc.T(i18n.AboutVersion, i18n.Args{"version": version})))
	pg.add(wrap(loc.T(i18n.AboutWhat), min(m.contentWidth(), textWidthMax))...)
	pg.add("", loc.T(i18n.AboutLicence), th.paint(stAccent, loc.T(i18n.AboutRepo)), loc.T(i18n.AboutChannel))
	return pg
}
