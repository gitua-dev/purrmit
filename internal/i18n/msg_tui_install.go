package i18n

// Words of the screens of an install from a checked link (the steps after the check and its states
// table). The verdict, the rows, the findings and
// the failures of the check stay internal/present's; the write states and the restart
// lines are the card's (msg_tui_write.go).

// Step 1, "Allow?".
var (
	InstallStep1 = M("крок 1 з 2", "step 1 of 2")
	InstallStep2 = M("крок 2 з 2", "step 2 of 2")

	InstallGo           = M("Поставити", "Install")
	InstallDont         = M("Не ставити", "Do not install")
	InstallOneFolder    = M("Дозволити тільки одну папку", "Allow only one folder")
	InstallOnlyFolder   = M("Дозволити тільки папку {folder}", "Allow only the folder {folder}")
	InstallHome         = M("Дозволити всю домашню папку", "Allow the whole home folder")
	InstallChooseFolder = M("Вибрати папку", "Choose a folder")
	InstallPrevious     = M("Поставити попередню, {version} від {date}", "Install the previous one, {version} of {date}")
	// InstallPreviousBare: the registry gave no date of the release before.
	InstallPreviousBare = M("Поставити попередню, {version}", "Install the previous one, {version}")
	InstallAnyway       = M("Поставити попри це", "Install anyway")
	// InstallSure: {reason} is the short reason as present words it, a predicate
	// without its subject («є прихований текст…», "has hidden text…"): Ukrainian sets it off
	// after a colon, English gives it its subject.
	InstallSure    = M("Точно поставити? Що не так: {reason}.", "Really install it? It {reason}.")
	InstallSureNo  = M("Ні, не ставити", "No, do not install")
	InstallSureYes = M("Так, поставити", "Yes, install")

	// InstallBinary names non-text files that were skipped during the check.
	InstallBinary = P(
		Forms{
			One:  "Ще {n} файл не прочитано: це не текст (картинка, шрифт тощо).\nТакі файли теж буде поставлено.",
			Few:  "Ще {n} файли не прочитано: це не текст (картинки, шрифти тощо).\nТакі файли теж буде поставлено.",
			Many: "Ще {n} файлів не прочитано: це не текст (картинки, шрифти тощо).\nТакі файли теж буде поставлено.",
		},
		Forms{
			One:   "{n} more file was not read: it is not text (an image, a font, etc.).\nIt will also be installed.",
			Other: "{n} more files were not read: they are not text (images, fonts, etc.).\nThey will also be installed.",
		})
)

// Why nothing is installed (check.NotInstallable).
var (
	InstallNotServer     = M("Немає ознак MCP-сервера, тож purrmit його не ставить.", "There is no sign of an MCP server, so purrmit does not install it.")
	InstallNotIncomplete = M("Скіл прочитано частково, тож purrmit його не ставить.", "The skill was only partly read, so purrmit does not install it.")
	// InstallNotSourceOnly: a PyPI release with only a source archive.
	InstallNotSourceOnly = M(
		"Пакет збирається на твоєму комп'ютері під час встановлення. Перевірено лише вихідні файли, тож purrmit його не ставить.",
		"The package is built on your computer during install. Only its source files were checked, so purrmit does not install it.")
	InstallNotPlatform   = M("Пакет має збірки для різних систем. Перевірено лише одну, тож purrmit його не ставить.", "The package has builds for different systems. Only one was checked, so purrmit does not install it.")
	InstallNotSkillPaths = M("У скілі є імена файлів, які збігаються або недопустимі на окремих системах, тож purrmit його не ставить.", "The skill has file names that clash or are invalid on certain systems, so purrmit does not install it.")
	InstallNotMalicious  = M("Відкриті списки називають цю версію шкідливою. Таке purrmit не ставить.", "Public lists name this version malicious. purrmit does not install that.")
	// InstallNotRemoved: the registry took the package down and the lists name it.
	InstallNotRemoved = M(
		"Реєстр прибрав пакет, а відкриті списки називають його шкідливим, тож purrmit його не ставить.",
		"The registry took the package down and public lists name it malicious, so purrmit does not install it.")
	InstallNotLaunch      = M("Схоже на MCP-сервер. Команду запуску не визначено.", "Looks like an MCP server. Could not determine the launch command.")
	InstallNotLaunchFiles = M("Файли я перевірив: поганого не знайдено.", "I checked the files: nothing bad found.")
	// InstallNoCommand: the package's commands could not be told apart.
	InstallNoCommand = M("Не вдалося визначити команду запуску пакета.", "Could not determine the package's launch command.")
	// InstallNotLocal: a server in a folder on this computer.
	InstallNotLocal = M("Сервери з папок на твоєму комп'ютері purrmit поки не ставить.", "purrmit does not install servers from folders on your computer yet.")
)

// The folder field. The hint and the missing-folder line are narrowing's.
var (
	InstallFolderCrumb = M("Папка", "Folder")
	InstallFolderAsk   = M("Яку папку дозволити {name}?", "Which folder may {name} use?")
	KeyGoOn            = M("далі", "next")
)

// Step 2, "where".
var (
	InstallWhereTitle = M("Куди поставити?", "Where to install?")
	InstallOnlyShort  = M("тільки папка {folder}", "only the folder {folder}")
	InstallVersion    = M("версія {version}", "version {version}")
	InstallCommit     = M("коміт {commit}", "commit {commit}")

	InstallReplaces         = M("замінить версію {version}", "replaces version {version}")
	InstallReplacesUnpinned = M("замінить незафіксовану версію", "replaces a version that is not pinned")
	InstallTaken            = M("під назвою {name}: {wanted} уже зайнята", "using {name} because {wanted} is taken")
	InstallRestartHint      = M("потім перезапусти його", "restart it afterwards")
	InstallSame             = M("уже стоїть, та сама версія", "already there, the same version")
	InstallSameSkill        = M("уже стоїть", "already there")
	InstallOccupied         = M("тут уже є скіл {name} з іншими файлами: спершу прибери його", "a skill {name} with other files is here: remove it first")
	InstallNoSkills         = M("скіли сюди purrmit не ставить", "purrmit does not install skills here")
	InstallReadOnly         = M("сюди purrmit ще не ставить", "purrmit cannot install here yet")
	InstallTickOne          = M("Познач хоча б один застосунок.", "Tick at least one app.")

	// The short reasons of an app whose file cannot take the install (3.7 states).
	InstallRowProtected = M("файл налаштувань захищений від запису", "the settings file is write-protected")
	InstallRowLink      = M("файл налаштувань є посиланням на інше місце", "the settings file is a link to another place")
	InstallRowHeld      = M("файл тримає інша програма, або в тебе немає на нього прав", "another program holds the file, or you have no rights to it")
	InstallRowBusy      = M("інше вікно purrmit саме записує зміну", "another purrmit window is writing a change")
	InstallRowChanged   = M("файл змінився після читання", "file changed after reading")
	InstallRowUnsafe    = M("запис зачепив би інші дані", "adding the entry would affect other data")
	InstallRowOther     = M("не вдалося підготувати запис", "could not prepare the write")
	InstallRowLinkSkill = M("папка скілів є посиланням на інше місце", "the skills folder is a link to another place")
	InstallRowCmdChars  = M("у шляху є символи, які Windows прочитає інакше", "the path has characters Windows would read differently")
	InstallOtherSource  = M("запис бере пакет з іншого джерела", "entry uses a package from another source")
	InstallOddForm      = M("purrmit не змінює версію в такому записі", "purrmit cannot change the version in this entry")
	InstallSameOff      = M("уже стоїть, та сама версія, вимкнений", "already there, the same version, turned off")
	InstallSameSkillOff = M("уже стоїть, вимкнений", "already there, turned off")
	InstallFoldersKept  = M("папки лишаться як були", "its folders stay as they were")
	InstallFailCmdChars = M("Windows прочитає деякі символи в шляху інакше. Нічого не записано.", "Windows would read some characters in the path differently. Nothing was written.")
	InstallMoved        = M("Налаштування змінилися. Нічого не записано. Почни встановлення заново.", "Settings changed. Nothing was written. Start the install again.")

	InstallAlready      = M("{name} уже стоїть у {apps}, та сама версія.", "{name} is already installed in {apps}, the same version.")
	InstallAlreadySkill = M("{name} уже стоїть у {apps}.", "{name} is already installed in {apps}.")
	InstallOpenCard     = M("Відкрити його картку", "Open its card")
	// InstallNowhere and InstallNoApps: no app here can take it.
	InstallNowhere = M("Жоден застосунок на твоєму комп'ютері зараз не прийме це розширення.", "No app on your computer can accept this extension right now.")
	InstallNoApps  = M("На твоєму комп'ютері немає застосунків, у які purrmit може поставити розширення.", "There are no apps on your computer that purrmit can install into.")
)

// The key step.
var (
	InstallKeyTitle = M("Ключ для {name}", "Key for {name}")
	InstallKeyNeed  = M("Без ключа {key} він не працюватиме.", "Without the key {key} it will not work.")
	// InstallVarNeed: a required variable that is not a key.
	InstallVarNeed   = M("Без {key} він не працюватиме.", "Without {key} it will not work.")
	InstallKeyLabel  = M("Ключ", "Key")
	InstallKeyWhere  = M("Ключ буде записано лише в налаштування застосунку.", "The key will be written only to the app's settings.")
	InstallKeyPlain  = M("{app} зберігає ключі відкритим текстом у своєму файлі, іншого способу в нього немає.", "{app} keeps keys as plain text in its file, it has no other way.")
	InstallKeyVSCode = M("VS Code спитає ключ сам при першому запуску і збереже його захищено.", "VS Code will ask for the key itself at the first start and keep it protected.")
	InstallNext      = M("Далі", "Next")
	InstallNoKey     = M("Поставити без ключа", "Install without the key")
	// InstallVarTitle, InstallNoVar, InstallNoVars and InstallVarUnset: the same for plain
	// variables, no key among them.
	InstallVarTitle = M("Значення для {name}", "Values for {name}")
	InstallNoVar    = M("Поставити без нього", "Install without it")
	InstallNoVars   = M("Поставити без них", "Install without them")
	InstallVarUnset = M("Змінну {key} не задано. Без неї {name} не працюватиме.", "The {key} variable is not set. {name} will not work without it.")
	InstallKeyEmpty = M("Встав ключ або вибери «Поставити без ключа».", "Paste the key or choose \"Install without the key\".")
	InstallKeyChars = M("Ключ містить недопустимі символи.", "The key contains invalid characters.")
)

// The writes and Done.
var (
	// InstallWriting: the plans are being written.
	InstallWriting = M("Ставлю…", "Installing…")
	// InstallCrumb: the crumb of Done.
	InstallCrumb = M("Встановлення", "Install")
	InstallDone  = M("Готово.", "Done.")
	// InstallDoneNone: no app took it.
	InstallDoneNone     = M("Поставити не вийшло.", "Could not install.")
	InstallIn           = M("{name} стоїть у {apps}.", "{name} is installed in {apps}.")
	InstallNamedIn      = M("У {app} він зветься {name}.", "In {app} it is called {name}.")
	InstallAccessFolder = M("Доступ: тільки папка {folder}.", "Access: only the folder {folder}.")
	InstallAccessHome   = M("Доступ: уся домашня папка.", "Access: the whole home folder.")
	// InstallAccessFolderIn, InstallAccessHomeIn and InstallAccessKept: a replace
	// keeps the folders of its entry, so the line names the apps that got the chosen one.
	InstallAccessFolderIn = M("Доступ у {apps}: тільки папка {folder}.", "Access in {apps}: only the folder {folder}.")
	InstallAccessHomeIn   = M("Доступ у {apps}: уся домашня папка.", "Access in {apps}: the whole home folder.")
	InstallAccessKept     = M("У {apps} доступ як був.", "In {apps} the access is as it was.")
	InstallPinned         = M("Версія {version}, сама не оновиться.", "Version {version}, it will not update itself.")
	InstallCommitDone     = M("Коміт {commit}.", "Commit {commit}.")
	InstallKeyUnset       = M("Ключ {key} не задано, без нього {name} не працюватиме.", "The key {key} is not set, {name} will not work without it.")
	InstallFailedIn       = M("У {app} не вдалося:", "Failed in {app}:")
	InstallUndo           = M("Скасувати встановлення", "Undo the install")
	InstallRetryFor       = M("Спробувати ще для {app}", "Try again for {app}")
	// InstallFailExists: a folder of the skill's name came there since step 2.
	InstallFailExists = M(
		"Там уже є папка скіла з цією назвою. Спершу прибери її.",
		"A skill folder of this name is there already. Remove it first.")
)

// «Скасувати встановлення».
var (
	InstallUndoing = M("Прибираю…", "Removing…")
	InstallUndoAsk = M("{name} з того часу змінився. Прибрати все одно?", "{name} has changed since then. Remove it anyway?")
	InstallUndoNo  = M("Ні, лишити", "No, keep it")
	InstallUndoYes = M("Так, прибрати", "Yes, remove it")
	InstallUndone  = M("Скасовано. Нічого не лишилось.", "Undone. Nothing is left.")
	// InstallUndoneShort, InstallUndoneVersion and InstallUndoneEntry: the undo of an install
	// that replaced another release puts it back.
	InstallUndoneShort   = M("Скасовано.", "Undone.")
	InstallUndoneVersion = M("Повернув версію {version} у {app}.", "Put version {version} back in {app}.")
	InstallUndoneEntry   = M("Повернув попередній запис у {app}.", "Put the previous entry back in {app}.")
	// InstallUndoKept and InstallUndoKeptAnswer: an app that kept the install.
	InstallUndoKept = M("У {app} лишилось:", "Kept in {app}:")
	// InstallUndoKeptAnswer: no past tense of a verb addressed to the user.
	InstallUndoKeptAnswer = M("«Ні, лишити»: після встановлення були зміни.", "\"No, keep it\": it changed after the install.")
)

// HistoryInstalled is a row of the history of changes.
var HistoryInstalled = M("поставлено {name} у {app}", "installed {name} in {app}")
