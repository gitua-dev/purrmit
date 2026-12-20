package tui

// ScreenID names a screen that can be opened by name: from home, from settings. A screen is added
// in its own file and one line in registry.
type ScreenID string

// The names of the screens.
const (
	ScreenHome     ScreenID = "home"
	ScreenApp      ScreenID = "app"
	ScreenCard     ScreenID = "card"
	ScreenSearch   ScreenID = "search"
	ScreenSettings ScreenID = "settings"
	ScreenHelp     ScreenID = "help"
	ScreenAbout    ScreenID = "about"
	// ScreenApps and ScreenLink are the sections "2 Застосунки" and "3 Перевірка" (the link
	// field); like home, settings and help they are roots of the stack.
	ScreenApps ScreenID = "apps"
	ScreenLink ScreenID = "link"

	// ScreenCheck is the link check flow; its argument is the text of the link field.
	ScreenCheck ScreenID = "check"
	// ScreenSkill is the agent skill offer.
	ScreenSkill ScreenID = "skill"
	// ScreenHistory is the history of changes.
	ScreenHistory ScreenID = "history"
)

// registry maps a name to the constructor of its screen. An ID that is not here opens nothing.
// It is filled in init because screens open other screens through it.
var registry map[ScreenID]func(m *Model, arg any) screen

func init() {
	registry = map[ScreenID]func(m *Model, arg any) screen{
		ScreenHome:     func(m *Model, _ any) screen { return newHome(m) },
		ScreenApp:      func(m *Model, arg any) screen { return newAppScreen(m, arg) },
		ScreenCard:     func(m *Model, arg any) screen { return newCard(m, arg) },
		ScreenSearch:   func(m *Model, _ any) screen { return newSearch(m) },
		ScreenSettings: func(m *Model, _ any) screen { return newSettings(m) },
		ScreenHelp:     func(m *Model, _ any) screen { return newHelp(m) },
		ScreenAbout:    func(m *Model, _ any) screen { return newAbout(m) },
		ScreenApps:     func(m *Model, _ any) screen { return newAppsSection(m) },
		ScreenLink:     func(*Model, any) screen { return newLink() },
		ScreenCheck:    newCheck,
		ScreenHistory:  func(m *Model, _ any) screen { return newHistory(m) },
		ScreenSkill: func(m *Model, _ any) screen {
			if m.skillWriter() == nil {
				return nil
			}
			return newSkill(m)
		},
	}
}
