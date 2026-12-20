package tui

// SetLanguage switches the language of the interface as the command line would (tests that walk
// by Ukrainian labels and then draw in English).
func (m *Model) SetLanguage(lang string) {
	m.in.Language = lang
	m.loc = m.language()
}
