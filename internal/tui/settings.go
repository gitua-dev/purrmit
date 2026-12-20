package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/store"
)

// Settings (","): language and lookups work and are saved; the agent skill (with where
// it is added) and the history of changes open their screens; about.

type settingsRow uint8

const (
	rowLanguage settingsRow = iota
	rowLookups
	rowSkill
	rowHistory
	rowAbout
)

var settingsRows = []settingsRow{rowLanguage, rowLookups, rowSkill, rowHistory, rowAbout}

var languages = []string{store.LanguageSystem, store.LanguageUK, store.LanguageEN}

type settingsScreen struct{ n nav }

func newSettings(*Model) screen { return &settingsScreen{} }

func (s *settingsScreen) nav() *nav { return &s.n }

func (s *settingsScreen) key(m *Model, k tea.KeyPressMsg) (bool, tea.Cmd) {
	row := settingsRows[clamp(s.n.cursor, 0, len(settingsRows)-1)]
	if row != rowLanguage && (row != rowLookups || !m.in.Lookups) {
		return false, nil
	}
	switch k.String() {
	case "left", "h":
		s.change(m, row, -1)
		return true, nil
	case "right", "l":
		s.change(m, row, 1)
		return true, nil
	}
	return false, nil
}

func (s *settingsScreen) activate(m *Model, i int) tea.Cmd {
	switch row := settingsRows[i]; row {
	case rowLanguage:
		s.change(m, row, 1)
	case rowLookups:
		if !m.in.Lookups {
			m.flash = Text(i18n.SettingsLookupsLater)
			return nil
		}
		s.change(m, row, 1)
	case rowSkill:
		return m.openSkill()
	case rowHistory:
		m.open(ScreenHistory, nil)
	case rowAbout:
		m.open(ScreenAbout, nil)
	}
	return nil
}

// change moves a setting to its next (or previous) value, saves it and redraws in the new
// language at once.
func (s *settingsScreen) change(m *Model, row settingsRow, dir int) {
	switch row {
	case rowLanguage:
		i := indexOf(languages, m.settings.Language)
		m.settings.Language = languages[(i+dir+len(languages))%len(languages)]
		// A language chosen here takes over from the one asked for on the command line.
		m.in.Language = ""
	case rowLookups:
		if m.settings.Lookups == store.LookupsYes {
			m.settings.Lookups = store.LookupsNo
		} else {
			m.settings.Lookups = store.LookupsYes
		}
	default:
		return
	}
	m.saveSettings()
}

func indexOf(list []string, v string) int {
	for i, x := range list {
		if x == v {
			return i
		}
	}
	return 0
}

func (s *settingsScreen) crumb(m *Model) string { return m.loc.T(i18n.MenuSettings) }

func (s *settingsScreen) render(m *Model) page {
	loc, th := m.loc, m.th
	pg := page{keys: []hint{
		{keyArrows, i18n.KeySelect}, {keyEnter, i18n.KeyChange}, {keyEsc, i18n.KeyMenu}, {keySection, i18n.KeySection}, {"q", i18n.KeyQuit},
	}}
	labels := map[settingsRow]string{
		rowLanguage: loc.T(i18n.SettingsLanguage),
		rowLookups:  loc.T(i18n.SettingsLookups),
		rowSkill:    loc.T(i18n.SettingsSkill),
		rowHistory:  loc.T(i18n.SettingsHistory),
		rowAbout:    loc.T(i18n.SettingsAbout),
	}
	labelW := 0
	for _, l := range labels {
		labelW = max(labelW, present.Width(l))
	}
	for i, row := range settingsRows {
		label := th.pad(labels[row], labelW+2)
		marker := "  "
		selected := i == s.n.cursor
		if selected {
			label = th.paint(stBold, label)
			marker = th.markerPainted() + " "
		}
		value := ""
		switch {
		case row == rowLanguage:
			value = s.options(m, []string{
				loc.T(i18n.SettingsLangSystem), loc.T(i18n.SettingsLangUK), loc.T(i18n.SettingsLangEN),
			}, indexOf(languages, m.settings.Language))
		case row == rowSkill:
			value = th.paint(stDim, m.skillStateIn())
		case row == rowLookups && !m.in.Lookups:
			value = th.paint(stDim, loc.T(i18n.SettingsLookupsLaterShort))
		case row == rowLookups:
			on := 1
			if m.settings.Lookups == store.LookupsYes {
				on = 0
			}
			value = s.options(m, []string{loc.T(i18n.SettingsYes), loc.T(i18n.SettingsNo)}, on)
		}
		line := marker + label + value
		if selected {
			line = th.onLine(th.selBG(), line)
		}
		pg.item(line)
	}
	if m.saveFailed {
		pg.add("", loc.T(i18n.SettingsSaveFailed))
	}
	return pg
}

// options draws the values of a setting as radio buttons, so the current one reads without
// colour.
func (s *settingsScreen) options(m *Model, opts []string, current int) string {
	on, off := "◉", "○"
	if m.th.ascii {
		on, off = "(*)", "( )"
	}
	parts := make([]string, len(opts))
	for i, o := range opts {
		if i == current {
			parts[i] = m.th.paint(stMarker, on) + " " + m.th.paint(stBold, o)
		} else {
			parts[i] = m.th.paint(stDim, off+" "+o)
		}
	}
	return strings.Join(parts, "  ")
}
