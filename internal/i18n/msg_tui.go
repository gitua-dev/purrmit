package i18n

// Strings of the TUI shell.

// Common chrome.
var (
	TUITagline = M("дозволи для AI-розширень", "permissions for AI extensions")
	// TUIOffline is the sidebar status while lookups are off or not answered yet.
	TUIOffline  = M("онлайн: вимкнено", "lookups off")
	TUITooSmall = M(
		"Вікно термінала замале. Розтягни його хоча б до 60×16.",
		"The terminal window is too small. Make it at least 60×16.")
)

// Footer words, shown after their key ("↑↓ вибір").
var (
	KeySelect   = M("вибір", "select")
	KeyOpen     = M("відкрити", "open")
	KeySearch   = M("пошук", "search")
	KeySettings = M("налаштування", "settings")
	KeyHelp     = M("довідка", "help")
	KeyQuit     = M("вийти", "quit")
	KeyBack     = M("назад", "back")
	KeyRun      = M("виконати", "run")
	KeyActions  = M("дії", "actions")
	KeyChange   = M("змінити", "change")
	KeyCheck    = M("перевірити", "check")
	KeyConfirm  = M("підтвердити", "confirm")
	KeyTick     = M("позначити", "tick")
	KeySpace    = M("Пробіл", "Space")
)

// First run: scan and greeting.
var (
	ScanLooking  = M("Пошук AI-застосунків на твоєму комп'ютері.", "Looking for AI apps on your computer.")
	ScanReadOnly = M(
		"purrmit нічого не запускає і не змінює, лише читає налаштування.",
		"purrmit runs nothing and changes nothing, it only reads the settings.")
	ScanFound     = M("знайдено", "found")
	ScanSearching = M("пошук…", "looking…")
	// ScanNotFound: the app was looked for and is not there.
	ScanNotFound = M("не знайдено", "not found")

	GreetFound = M("Знайдено {extensions} {apps}.", "Found {extensions} {apps}.")
)

// One-time question about lookups.
var (
	LookupsTitle = M("Перевіряти пакети онлайн?", "Check packages online?")
	LookupsWhy   = M(
		"Частину розширень ставлять з npm або PyPI. Шкідливий пакет на вигляд нічим не відрізняється від звичайного: його видно лише в базах відомих загроз.",
		"Some extensions are installed from npm or PyPI. A malicious package looks just like an ordinary one: only databases of known threats tell them apart.")
	LookupsWhat = M(
		"Краще ввімкнути. У npm, PyPI та OSV піде тільки назва й версія пакета, твої файли й ключі нікуди не йдуть.",
		"It is better to turn it on. Only the package name and version go to npm, PyPI and OSV; your files and keys go nowhere.")
	LookupsYes = M("Так, перевіряти онлайн", "Yes, check online")
	// LookupsNo names what the choice stops, not the network: a link check still goes online.

	LookupsNo    = M("Ні, тільки на комп'ютері", "No, only on this computer")
	LookupsLater = M("Змінити можна в налаштуваннях.", "You can change this in settings.")
)

// Home, with the verdict first.
var (
	HomeLinkTitle = M("Перевір, перш ніж ставити чи відкривати", "Check before you install or open")
	// HomeLinkEmpty: Enter in the empty field.
	HomeLinkEmpty = M("Встав посилання або шлях до папки.", "Paste a link or a path to a folder.")
	HomeLinkHint  = M("встав посилання на скіл, MCP-сервер, плагін чи проєкт", "paste a link to a skill, MCP server, plugin or project")
	HomeApps      = M("Твої застосунки", "Your apps")
	// HomeNoExtensions stands in an app row for a count of zero.
	HomeNoExtensions = M("розширень немає", "no extensions")
)

// The screen of one app.
var (
	AppGroupEmpty = M("Тут немає жодного.", "None here.")
)

// Extension card.
var (
	CardBlockNotWorking = M("Не працює", "Not working")

	CardLaunch = M("Запуск", "Launch")
	CardFile   = M("Файл", "File")
	// CardFolder and CardAddress: the folder or address a card shows.
	CardFolder  = M("Папка", "Folder")
	CardAddress = M("Адреса", "Address")

	CardCannotNarrow = M(
		"Звузити доступ тут неможливо: у цієї програми немає такого налаштування.",
		"Access cannot be narrowed here: this program has no such setting.")
	CardReadOnly = M("Змінити це можна лише в самому застосунку {app}.", "This can be changed only in {app} itself.")
	CardManaged  = M("Розширення задано для всього комп'ютера, тому purrmit його не змінює.", "It is set for the whole computer, so purrmit does not change it.")
	CardPartOf   = M("Частина плагіна {plugin}.", "Part of the plugin {plugin}.")
	// CardOnInProjects and CardOffInProjects: a project's own
	// settings decide a plugin there.
	CardOnInProjects = M(
		"Увімкнено в налаштуваннях цих проєктів: {projects}.",
		"Enabled in the settings of these projects: {projects}.")
	CardOffInProjects = M(
		"Вимкнено в налаштуваннях цих проєктів: {projects}.",
		"Disabled in the settings of these projects: {projects}.")

	ActionNarrow  = M("Звузити до папки", "Narrow to a folder")
	ActionTurnOff = M("Вимкнути", "Turn off")
	ActionTurnOn  = M("Увімкнути", "Turn on")
	ActionRemove  = M("Прибрати", "Remove")
)

// The card with the verdict first.
var (
	// CardOff stands over the reasons of a thing that is off.
	CardOff = M(
		"Зараз вимкнене. Перш ніж увімкнути, зваж на це:",
		"It is off now. Before you turn it on, note this:")

	CardWhat   = M("Що це", "What it is")
	CardCan    = M("Що може", "What it can do")
	CardMeans  = M("Що це означає", "What it means")
	CardHowOff = M("Як вимкнути", "How to turn it off")
	// How to turn off a hook of an app purrmit only shows.
	HowOffHookFile = M(
		"Прибери цей хук із файла {file}. Окремого вимикача для хуків {app} не описує.",
		"Remove this hook from the file {file}. {app} describes no switch for a single hook.")
	HowOffHookCommand = M(
		"У {app} набери /hooks disable {name}. Це вимкне хук лише в папці, де ти запустив {app}.",
		"In {app}, type /hooks disable {name}. This turns the hook off only in the folder where you started {app}.")
	HowOffHookEverywhere = M(
		"Щоб вимкнути всюди, додай {name} до списку hooksConfig.disabled у файлі {file}.",
		"To turn it off everywhere, add {name} to the list hooksConfig.disabled in {file}.")
	HowOffHookNoName = M(
		"Хук не має назви, тож додай його команду до списку hooksConfig.disabled у файлі {file}.",
		"The hook has no name, so add its command to the list hooksConfig.disabled in {file}.")
	CardFiles = M("Файли", "Files")

	KeyShowAll   = M("показати всі", "show all")
	KeyShowFewer = M("згорнути", "show fewer")
)

// Answers on a card.
var (
	AnswerConfirm = M("Підтвердити", "Confirm")
	AnswerKeep    = M("Лишити попри це", "Keep it anyway")
	AnswerBack    = M("Назад", "Back")
	ConfirmKeep   = M("Лишити попри це? Знайдено погане: {short}.", "Keep it anyway? Found something bad: {short}.")
	ConfirmNo     = M("Ні", "No")
	ConfirmYes    = M("Так, лишити", "Yes, keep it")
	Remembered    = M("Підтверджено.", "Confirmed.")
	// RememberedKept: something bad is kept, which confirms nothing.
	RememberedKept = M("Лишено.", "Kept.")
	RememberFailed = M(
		"Не вдалося це записати: діятиме лише до виходу.",
		"Could not save this: it holds only until you quit.")
	// HomeNotSaved and HomeNotSavedCheck: nothing answered or set in this launch will be kept.
	HomeNotSaved = M(
		"Не вдалося записати дані в {dir}. Коли закриєш purrmit, твої відповіді й налаштування не збережуться.",
		"Could not save data in {dir}. When you close purrmit, your answers and settings will not be kept.")
	HomeNotSavedCheck = M(
		"Перевір, чи можна писати в цю папку.",
		"Check that this folder can be written to.")
)

// Search.
var (
	SearchTitle   = M("Пошук", "Search")
	SearchHint    = M("назва розширення", "extension name")
	SearchNothing = M("Нічого не знайдено.", "Nothing found.")
)

// Settings.
var (
	SettingsTitle      = M("Налаштування", "Settings")
	SettingsLanguage   = M("Мова", "Language")
	SettingsLangSystem = M("як у системі", "as in the system")
	SettingsLangUK     = M("Українська", "Українська")
	SettingsLangEN     = M("English", "English")
	SettingsLookups    = M("Онлайн-перевірка пакетів", "Online check of packages")
	// SettingsLookupsLaterShort is the value of that row in a build without the lookups, and
	// SettingsLookupsLater the line Enter on it shows.
	SettingsLookupsLaterShort = M("у демо вимкнена", "off in the demo")
	// The lookups vocabulary, not "the internet".
	SettingsLookupsLater = M("У демо онлайн-перевірка вимкнена.", "The online check is off in the demo.")
	SettingsYes          = M("так", "yes")
	SettingsNo           = M("ні", "no")
	SettingsSkill        = M("Скіл для агентів", "Skill for agents")
	SettingsHistory      = M("Історія змін", "History of changes")
	SettingsAbout        = M("Про purrmit", "About purrmit")
	SettingsSaveFailed   = M("Не вдалося зберегти налаштування.", "Could not save settings.")
)

// About.
var (
	AboutVersion = M("purrmit {version}", "purrmit {version}")
	AboutWhat    = M(
		"Показує, до чого мають доступ розширення твоїх AI-застосунків, і перевіряє нове за посиланням, перш ніж ти його поставиш.",
		"Shows what the extensions of your AI apps can reach, and checks a new one by its link before you install it.")
	AboutLicence = M("Ліцензія Apache-2.0", "Licence Apache-2.0")
	AboutRepo    = M("github.com/gitua-dev/purrmit", "github.com/gitua-dev/purrmit")
	AboutChannel = M("Від каналу GitUA: t.me/git_ua", "From the GitUA channel: t.me/git_ua")
)

// Help.
var (
	HelpTitle        = M("Довідка", "Help")
	HelpLevels       = M("Рівні доступу на картці", "Access levels on a card")
	HelpLevelWide    = M("без обмежень: уся домашня папка, будь-які команди", "no limits: the whole home folder, any command")
	HelpLevelLimited = M("лише назване: одна папка, один сервіс, кілька ключів", "only what is named: one folder, one service, a few keys")
	HelpLevelNone    = M("доступу немає", "no access")
	HelpLevelsNote   = M(
		"Рівень лише описує, що розширення може. Сам по собі він не робить його поганим.",
		"A level only describes what an extension can do. On its own it does not make it bad.")
	// The three verdicts.
	HelpVerdicts   = M("Що означають позначки", "What the marks mean")
	HelpVerdictBad = M("є ознаки шкоди; краще вимкнути, подробиці в картці", "signs of harm; better turned off, details on the card")
	// HelpVerdictLook, GroupAboutFine and GroupAboutLook: no past tense of a verb addressed to the
	// user.
	HelpVerdictLook = M("є причина придивитися, переглянь її в картці", "there is a reason to take a closer look; review it on the card")
	HelpVerdictOK   = M("поганого не знайдено, підтверджувати не треба", "nothing bad found, nothing to confirm")
	// HelpUpdated follows the mark of an ordinary update (↑) and its word in the legend of marks.
	HelpUpdated   = M("змінились файли чи версія, підозрілого не знайдено", "its files or version changed, nothing suspicious found")
	HelpNoVerdict = M(
		"Жодна позначка не доводить, що розширення нешкідливе.",
		"No mark proves that an extension is harmless.")
	HelpNotSeen      = M("Чого не видно", "What purrmit cannot see")
	HelpNotSeenCloud = M(
		"конектори, додані в акаунті claude.ai чи ChatGPT",
		"connectors added in a claude.ai or ChatGPT account")
	HelpNotSeenRun = M(
		"що програма насправді робить, коли вже запущена",
		"what a program really does once it runs")
	HelpNotSeenWSL = M(
		"застосунки у WSL, коли purrmit запущено у Windows",
		"apps inside WSL when purrmit runs on Windows")
	HelpKeys   = M("Клавіші", "Keys")
	HelpTick   = M("поставити чи зняти галочку", "tick or untick")
	HelpOrJK   = M("або j k", "or j k")
	HelpMouse  = M("мишка теж працює: клік і коліщатко", "the mouse works too: click and wheel")
	HelpTyping = M("на головній можна одразу вставити посилання", "on the home screen you can paste a link right away")
)

// The shell of the interface: the
// sidebar, the five sections, section titles, the card's tabs and the trail. The English texts
// mirror the Ukrainian ones.
var (
	SidebarProject = M("GitUA", "GitUA")
	SidebarDemo    = M("демо-режим", "demo mode")

	MenuOverview = M("Огляд", "Overview")
	MenuApps     = M("Застосунки", "Apps")
	MenuCheck    = M("Перевірка", "Check")
	MenuSettings = M("Налаштування", "Settings")
	MenuHelp     = M("Довідка", "Help")

	KeySection = M("розділ", "section")
	KeyTab     = M("вкладка", "tab")
	// KeyScroll: PgUp / PgDn scroll the text of a card above its answers.
	KeyScroll   = M("гортати", "scroll")
	KeyOtherTab = M("інша вкладка", "other tab")

	// HomeCallHint follows the call to the check at the bottom of home; {key} is the digit.
	HomeCallHint = M("Натисни {key} і встав посилання.", "Press {key} and paste a link.")
	PaneOpenCard = M("відкрити картку з діями", "open the card with actions")
	// CheckNote stands on the right of the header of the section "Перевірка".
	CheckNote = M("purrmit нічого не запускає, лише читає", "purrmit runs nothing, it only reads")

	TabEssence    = M("Суть", "Summary")
	TabSource     = M("Джерело", "Source")
	CardWhyLook   = M("Чому варто глянути", "Why it is worth a look")
	CardPurrprint = M("✦ Purrprint", "✦ Purrprint")
	CardCanNote   = M("що може", "what it can do")
	CardHowISaw   = M("Звідки це відомо", "How this is known")
	// CardCopyKept and CardCopyWhere: the step of the right column of a record purrmit took out of
	// its file.
	CardCopyKept  = M("Збережена копія", "Saved copy")
	CardCopyWhere = M("Повернути можна через Налаштування › Історія змін.", "To restore it, open Settings › History of changes.")
	CardWhatToDo  = M("Що зробити", "Actions")
)

// The menu
// as a focus stop, collapsible groups, the bottom of the sidebar.
var (
	// Footer words of the focused place.
	KeyMenu          = M("меню", "menu")
	KeyToContent     = M("до вмісту", "to the content")
	KeyBackToContent = M("назад до вмісту", "back to the content")
	KeyToApps        = M("до застосунків", "to the apps")
	KeyOpenFold      = M("відкрити / згорнути", "open / collapse")
	// KeyClear: Esc in the link field while it holds text.
	KeyClear = M("очистити", "clear")

	// NetOnline: lookups are on. Off or not answered yet is TUIOffline. Every status of the
	// sidebar slot leaves a cell of gap in it (sideW-4 cells).
	NetOnline = M("онлайн: увімкнено", "lookups on")
	// NetLookupsRunning: a round of lookups of what is installed runs.
	NetLookupsRunning = M("онлайн: перевірка…", "looking up…")
	// NetLookupsIncomplete: the round finished, some package without an answer.
	NetLookupsIncomplete = M("онлайн: не все", "partial lookups")

	// The preview of a group header.
	GroupFolded      = M("згорнуто", "collapsed")
	GroupUnfolded    = M("розгорнуто", "expanded")
	PaneExpand       = M("розгорнути", "expand")
	PaneCollapse     = M("згорнути", "collapse")
	GroupStaysFolded = M("Згорнуте лишається згорнутим і наступного разу.", "A collapsed group stays collapsed next time too.")
	// GroupAboutFine:
	GroupAboutFine = M(
		"Тут те, де поганого не знайдено або що вже підтверджено.",
		"Things with nothing bad found or already confirmed.")
	GroupAboutOff = M(
		"Тут те, що зараз вимкнене. Де знайдено погане, про це сказано в рядку й у картці.",
		"Things turned off now. Where something bad was found, the row and the card say so.")
	GroupAboutBad = M(
		"Є ознаки шкоди. У картках є подробиці й можливі дії.",
		"Signs of harm found. See the cards for details and actions.")
	// GroupAboutLook:
	GroupAboutLook = M(
		"Переглянь причину в картці. Якщо все як треба, можеш це підтвердити.",
		"Review the reason on the card. If it is as it should be, you can confirm it.")
	GroupChecked      = M("Нове, перевірене", "New, checked")
	GroupAboutChecked = M(
		"Ці розширення перевірено через purrmit перед встановленням. Підтверджувати їх не треба, група з'являється один раз.",
		"These extensions were checked with purrmit before install. No need to confirm them; the group appears once.")
	GroupAboutApps = M(
		"Знайдені AI-застосунки та їхні вердикти.",
		"AI apps found and their verdicts.")
)

// The block «Варто знати» of a card: facts with nothing to do about them, never counted.
var (
	CardWorthKnowing = M("Варто знати", "Worth knowing")
	// NoteUnpinnedInstall follows the note of an unpinned version: how to get a pinned one.
	NoteUnpinnedInstall = M("Якщо ставити з розділу «Перевірка», purrmit зафіксує точну версію.", "Installed through «Check», purrmit pins the exact version.")
	// NoteSyncedCount follows the note of a synced plugin: how many services it connects.
	NoteSyncedCount = P(
		Forms{
			One:  "Під'єднує {n} сервіс в інтернеті.",
			Few:  "Під'єднує {n} сервіси в інтернеті.",
			Many: "Під'єднує {n} сервісів в інтернеті.",
		},
		Forms{
			One:   "It connects {n} service on the internet.",
			Other: "It connects {n} services on the internet.",
		})
	// NoteLookupsOff is the note of a package while the online check is off.
	NoteLookupsOff = M("Пакет не звірено з базами шкідливих пакетів: онлайн-перевірка вимкнена.",
		"The package was not checked against databases of malicious packages: the online check is off.")
	// LookupsOffPackages is the line of Overview and of the plain list while the online check is
	// off and packages are installed.
	LookupsOffPackages = P(
		Forms{
			One:  "{n} пакет не звірено з базами шкідливих пакетів: онлайн-перевірка вимкнена. Увімкнути: {where}.",
			Few:  "{n} пакети не звірено з базами шкідливих пакетів: онлайн-перевірка вимкнена. Увімкнути: {where}.",
			Many: "{n} пакетів не звірено з базами шкідливих пакетів: онлайн-перевірка вимкнена. Увімкнути: {where}.",
		},
		Forms{
			One:   "{n} package was not checked against databases of malicious packages: the online check is off. To turn it on: {where}.",
			Other: "{n} packages were not checked against databases of malicious packages: the online check is off. To turn it on: {where}.",
		})
	// LookupsOffWhereTUI and LookupsOffWhereCLI say where the online check is turned on: the
	// section of the interface, or the interface itself for the plain list. No "›": on Overview
	// it would read as the selection mark.
	LookupsOffWhereTUI = M("4 Налаштування", "4 Settings")
	LookupsOffWhereCLI = M("Налаштування в інтерфейсі purrmit", "Settings in the purrmit interface")
)
