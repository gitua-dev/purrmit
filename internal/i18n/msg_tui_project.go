package i18n

// Words only the screens of a project need; what a project does is worded in msg_project.go.
var (
	// ProjectPick opens the list of the things a project offers to install.
	ProjectPick = M("Вибрати, що перевірити", "Choose what to check")
	// ProjectShowWhole opens every command of a project in full; ProjectWhole is the crumb there.
	ProjectShowWhole = M("Показати все", "Show everything")
	ProjectWhole     = M("Повний список", "Full list")
	// CheckStepBig takes the place of the reading in the progress of a project over the limits.
	CheckStepBig = M("Проєкт великий: лише файли для агента", "The project is big: only the files for an agent")
)
