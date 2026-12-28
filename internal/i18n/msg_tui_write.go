package i18n

// Strings of the actions of a card.

// Questions before a change.
var (
	// AskNoSwitch and AskTakeOut are the row "no switch in the file".
	AskNoSwitch = M("У {app} немає вимикача.", "{app} has no switch for it.")
	// AskNoSwitchServer: Claude Code's own switch of a server acts in one project.
	AskNoSwitchServer = M(
		"У Claude Code вимикач сервера діє лише в одному проєкті.",
		"Claude Code's switch of a server acts in one project only.")
	// AskNoSwitchHook: Claude Code turns all hooks off or none.
	AskNoSwitchHook = M(
		"Claude Code не вміє вимикати один хук, тому purrmit прибере {name} з його налаштувань і збереже копію. Якщо передумаєш, повернеш його в «Історії змін».",
		"Claude Code cannot turn off a single hook, so purrmit will take {name} out of its settings and keep a copy. If you change your mind, put it back from \"History of changes\".")
	// AskTakeOut follows AskNoSwitch or AskNoSwitchServer.
	AskTakeOut = M(
		"purrmit прибере {name} з налаштувань {app} і збереже копію. Якщо передумаєш, повернеш його в «Історії змін».",
		"purrmit will take {name} out of the settings of {app} and keep a copy. If you change your mind, put it back from \"History of changes\".")
	// AskMove: a skill is moved into purrmit's store.
	AskMove = M(
		"{app} не вміє вимикати скіли, тому purrmit перенесе папку {name} у своє сховище. Якщо передумаєш, повернеш її в «Історії змін».",
		"{app} cannot turn skills off, so purrmit will move the folder {name} to its own storage. If you change your mind, put it back from \"History of changes\".")
	AskRemove     = M("Прибрати {name} з {app}?", "Remove {name} from {app}?")
	AskRemoveKeep = M("Копія зберігатиметься 30 днів.", "A copy will be kept for 30 days.")
	// AskTeam: a file in a project's folder.
	AskTeam = M(
		"Цей файл лежить у папці проєкту: якщо він у git, зміну побачить уся команда.",
		"This file lies in the project's folder: if it is in git, the whole team will see the change.")

	// AskStaysOn, AskStaysOff and AskChangeThere: the switch in
	// the user's settings does not reach a project that decides about the plugin itself.
	AskStaysOn = M(
		"У цих проєктах розширення лишиться увімкненим за їхніми налаштуваннями: {projects}.",
		"The extension stays on in projects that enable it in their settings: {projects}.")
	AskStaysOff = M(
		"У цих проєктах розширення лишиться вимкненим за їхніми налаштуваннями: {projects}.",
		"The extension stays off in projects that disable it in their settings: {projects}.")
	AskChangeThere = M(
		"Щоб змінити його там, запусти purrmit у папці проєкту.",
		"To change it there, start purrmit in that project's folder.")

	// AskTurnOnBad is asked before something bad that is off is turned on; {short} is its first bad
	// reason. GoTurnOnBad is its yes.
	AskTurnOnBad = M("Увімкнути попри це? Знайдено погане: {short}.", "Turn it on anyway? Found something bad: {short}.")
	GoTurnOnBad  = M("Увімкнути", "Turn on")

	GoTurnOff = M("Так, вимкнути", "Yes, turn it off")
	GoRemove  = M("Прибрати", "Remove")
	GoRetry   = M("Спробувати ще", "Try again")
	GoCancel  = M("Скасувати", "Cancel")
)

// What happened.
var (
	DoneOff = M("Вимкнено.", "Turned off.")
	// DoneOffHere is the result of a switch.
	DoneOffHere = M("Вимкнено. Увімкнути можна тут же.", "Turned off. You can turn it on right here.")
	DoneOn      = M("Увімкнено.", "Turned on.")
	DoneRemoved = M("Прибрано. Повернути можна в «Історії змін».", "Removed. You can put it back from \"History of changes\".")
	DoneNarrow  = M("{name} тепер налаштовано лише на {folder}.", "{name} is now set to {folder} only.")
	// DoneDemo: the demo writes nothing.
	DoneDemo = M("Це демо: насправді нічого не змінено.", "This is the demo: nothing was really changed.")

	// The restart lines.
	RestartDesktop = M("Перезапусти Claude Desktop, щоб він побачив зміну.", "Restart Claude Desktop for it to see the change.")
	RestartClaude  = M(
		"Якщо Claude Code зараз відкритий, перезапусти його: інакше він може перезаписати цю зміну старими налаштуваннями.",
		"If Claude Code is open now, restart it: otherwise it may write its old settings over the change.")
	// RestartSee: a change of folders only (a skill), which the app cannot write over.
	RestartSee = M("Перезапусти {app}, щоб він побачив зміну.", "Restart {app} for it to see the change.")
	// RestartApp: the other apps.
	RestartApp = M("Якщо {app} зараз відкритий, перезапусти його, щоб він побачив зміну.", "If {app} is open now, restart it for it to see the change.")
)

// The write states.
var (
	FailChanged = M("Файл налаштувань змінився після читання. Нічого не записано.", "The settings file changed after reading. Nothing was written.")
	// FailHeld: a file another program holds is not read-only.
	FailHeld = M(
		"Файл відкрито в іншій програмі або бракує прав на запис. Нічого не записано.",
		"Another program has the file open, or you lack write permission. Nothing was written.")
	FailBusy      = M("Інше вікно purrmit зараз записує зміну. Нічого не записано.", "Another purrmit window is writing a change. Nothing was written.")
	FailProtected = M("Файл захищено від запису. Нічого не записано.", "The file is write-protected. Nothing was written.")
	FailLink      = M("Файл налаштувань або папка на шляху до нього є посиланням на інше місце. purrmit через нього не пише.", "The settings file, or a folder on the way to it, is a link to another place. purrmit does not write through it.")
	FailUnsafe    = M(
		"Зміна цього файла зачепила б інші дані. Нічого не записано.",
		"Changing this file would affect other data. Nothing was written.")
	FailGone = M(
		"Налаштування змінилися, запису {name} на попередньому місці вже немає. Список оновлено.",
		"Settings changed and the {name} entry is no longer in its previous location. The list was updated.")
	FailNoFile = M(
		"Файла налаштувань, куди це повертається, вже немає. Новий purrmit не створює.",
		"The settings file needed to restore the entry is gone. purrmit does not create a new one.")
	// FailJail: the run is jailed to a test folder and the file is outside it.
	FailJail  = M("Файл поза тестовою папкою, якою обмежено цей запуск. Файл не змінено.", "The file is outside the test folder for this run. It was left unchanged.")
	FailOther = M("Не вдалося записати: {error}. Нічого не записано.", "Could not write: {error}. Nothing was written.")
)

// Narrowing to a folder.
var (
	NarrowAsk = M("До якої папки звузити {name}?", "Which folder should {name} be narrowed to?")
	NarrowNow = M("Зараз: {folders}.", "Now: {folders}.")
	// NarrowHome is "уся домашня папка".
	NarrowHome = M("уся домашня папка", "the whole home folder")
	NarrowHint = M("шлях до папки, наприклад ~/Notes", "a folder path, for example ~/Notes")
	// NarrowEmpty: Enter in the empty field.
	NarrowEmpty    = M("Впиши шлях до папки, наприклад ~/Notes.", "Type a path to a folder, for example ~/Notes.")
	NarrowNoFolder = M("Папки {folder} не існує.", "The folder {folder} does not exist.")
	NarrowWider    = M("Це ширше, ніж зараз.", "This is wider than now.")
	// NarrowNotInside: a narrowing to a folder that is not inside the current ones and does not
	// hold them either (a sibling).
	NarrowNotInside  = M("Ця папка поза межами поточного доступу.", "This folder is outside the current access scope.")
	NarrowWiderAgain = M("Натисни Enter ще раз, щоб підтвердити цю папку.", "Press Enter again to confirm this folder.")
	NarrowSame       = M("{name} уже має доступ лише до цієї папки. Нічого не записано.", "{name} already has access only to this folder. Nothing was written.")
	NarrowOffered    = M("Можна взяти одну з теперішніх:", "Or take one of the current ones:")
	KeyNarrow        = M("звузити", "narrow")
	KeyPick          = M("взяти", "take")
)

// Why a card lacks an action.
var (
	NoteTeamServer = M(
		"Запис сервера в .mcp.json спільний для всієї команди. Вимкнути сервер можна лише для себе.",
		"The server entry in .mcp.json is shared by the team. You can turn it off only for yourself.")
	NoteSharedFolder = M(
		"Папку читають також {apps}. Тут її не вимкнути: це зачепить їх.",
		"These apps also read the folder: {apps}. Turning it off here would affect them.")
	NoteSynced = M(
		"Це прийшло з твого акаунта: вимкнути можна в налаштуваннях Claude.",
		"This came from your account: it can be turned off in the Claude settings.")
	NotePluginRemove = M(
		"Прибрати плагін можна в самому застосунку: /plugin у Claude Code.",
		"A plugin is removed in the app itself: /plugin in Claude Code.")
	NotePluginRemoveCodex = M(
		"Прибрати плагін можна лише в самому Codex.",
		"A plugin is removed only in Codex itself.")
	NoteReview = M(
		"Codex ще чекає, що ти переглянеш цей хук. Переглянути можна лише в самому Codex.",
		"Codex is still waiting for you to review this hook. Reviewing is done in Codex itself.")
)

// NoteSharedFolderRemove: a Codex skill folder other apps read is turned off by a rule
// but not removed.
var NoteSharedFolderRemove = M(
	"Папку читають також {apps}. Для Codex скіл можна вимкнути, але не прибрати: це зачепить інші застосунки.",
	"These apps also read the folder: {apps}. You can turn the skill off for Codex, but removing it would affect the other apps.")

// ActionIn is an action of a thing several apps have, named with its app.
var ActionIn = M("{action} в {app}", "{action} in {app}")

// Failures of «Увімкнути» on a card (it puts a copy back).
var (
	CardFailConflict = M(
		"Там уже є новий запис з цією назвою. Повернути копію можна в історії змін.",
		"A new entry with this name is there now. The copy can be put back from the history of changes.")
	CardFailUndone  = M("Цю зміну вже повернуто.", "This change was already undone.")
	CardFailSame    = M("Так уже є. Нічого не записано.", "Already so. Nothing was written.")
	CardFailHistory = M("Не вдалося прочитати історію змін. Файл не змінено.", "Could not read the history of changes. The file was left unchanged.")
)
