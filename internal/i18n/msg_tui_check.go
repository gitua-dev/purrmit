package i18n

// Words only the screens of a link check need: the progress, the
// choices of a result, the list of several skills, the view of
// every finding, the demo's made-up links and the line of help. The verdict, the checklist, the
// missing facts, "what it will be able to do", the closing line and every failure are worded by
// internal/present (msg_check.go); nothing here words them again.

// The progress.
var (
	CheckChecking     = M("Перевірка {link}", "Checking {link}")
	CheckStepDownload = M("Завантаження файлів", "Downloading the files")
	CheckStepRead     = M("Читання без запуску", "Reading, running nothing")
	CheckStepFacts    = M("Онлайн-перевірка в реєстрах і базах загроз", "Checking online in registries and threat databases")
	CheckStepDone     = M("готово", "done")
	CheckStepRunning  = M("…", "…")
	// CheckStepListsOff: the third step while lookups are off.
	CheckStepListsOff = M("вимкнено", "off")
	KeyCancel         = M("скасувати", "cancel")
)

// The choices of a result and of a check that could not finish.
var (
	CheckToHome  = M("На головну", "Home")
	CheckShowAll = M("Показати всі знахідки", "Show all findings")
	CheckRetry   = M("Спробувати ще", "Try again")
	// CheckOtherLink goes back to the empty link field.
	CheckOtherLink = M("Перевірити інше посилання", "Check another link")
	// CheckInstallLater stands above the choices until installing exists.
	CheckInstallLater = M(
		"Звідси це поки не поставити.",
		"This cannot be installed from here yet.")
	// KeyToHome is Esc on a result in the footer.
	KeyToHome = M("на головну", "home")
)

// CheckFilterHint is the empty filter of the list of several things.
var CheckFilterHint = M("назва", "name")

// The view of every finding ("Показати все, що знайшов"); its crumb.
var CheckAllFound = M("Усі знахідки", "All findings")

// CheckDemoLinks heads the made-up links under the link field, in the demo only.
var CheckDemoLinks = M("Посилання для демо:", "Demo links:")

// HelpCheckTitle heads the paragraph on the check of a link in help.
var HelpCheckTitle = M("Перевірка перед встановленням чи відкриттям", "Check before you install or open")

// HelpCheck is that paragraph.
var HelpCheck = M(
	"Встав посилання на скіл, пакет чи проєкт і натисни Enter. purrmit прочитає файли без запуску й покаже результат.",
	"Paste a link to a skill, package or project and press Enter. purrmit reads the files without running them and shows the result.")
