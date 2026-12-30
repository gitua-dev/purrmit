package i18n

// Plain output of `purrmit list` and of `purrmit` without a terminal. The rows reuse the texts
// of the home screen and the list of one app; only the layout is specific to plain output.
var (
	ListHeader    = M("purrmit · {extensions} · {apps}", "purrmit · {extensions} · {apps}")
	ListAppHeader = M("{app} · {extensions}", "{app} · {extensions}")
	ListAppEmpty  = M("У {app} немає розширень.", "{app} has no extensions.")
	ListNoApps    = M("На твоєму комп'ютері не знайдено AI-застосунків.", "No AI apps found on your computer.")
	ListLookedFor = M("purrmit шукав: {apps}.", "purrmit looked for: {apps}.")
	ListRunDoctor = M(
		"Якщо встановленого застосунку немає в списку, виконай purrmit doctor і надішли результат.",
		"If an installed app is missing from the list, run purrmit doctor and send the result.")
	ListReadOnlyApp = M(
		"purrmit поки лише показує налаштування {app}.",
		"purrmit only shows the settings of {app} for now.")
	// Cursor runs the hooks of Claude Code's settings as well, unless its own setting says no.
	ListClaudeHooksToo = M(
		"{app} запускає й хуки Claude Code ({n}), якщо це не вимкнено в його налаштуваннях.",
		"{app} also runs the hooks of Claude Code ({n}), unless that is turned off in its settings.")
	ConfigBroken = M(
		"Не вдалося прочитати налаштування {app}: помилка в рядку {line}.",
		"Could not read the settings of {app}: error on line {line}.")
	ConfigUnreadable = M(
		"Не вдалося прочитати налаштування {app}.",
		"Could not read the {app} settings file.")
	// An app found by its settings only, its program not on PATH.
	AppNoProgram = M(
		"Знайдено налаштування. Команди {program} немає в PATH.",
		"Settings found. The {program} command is not on PATH.")
	// The broken file belongs to a plugin of the app, not to the app's settings.
	PluginConfigBroken = M(
		"{app}: у файлі плагіна {plugin} помилка в рядку {line}.",
		"{app}: a file of the plugin {plugin} has an error on line {line}.")
	PluginConfigUnreadable = M(
		"{app}: не вдалося прочитати файл плагіна {plugin}.",
		"{app}: could not read a file for the {plugin} plugin.")
)

// Command-line errors and help.
var (
	CLIUnknownCommand = M(
		"purrmit: невідома команда «{arg}». Спробуй purrmit --help.",
		"purrmit: unknown command \"{arg}\". Try purrmit --help.")
	CLIUnknownFlag = M(
		"purrmit: невідомий прапорець «{arg}». Спробуй purrmit --help.",
		"purrmit: unknown flag \"{arg}\". Try purrmit --help.")
	CLIFlagsClash = M(
		"purrmit: {flag} несумісний із {other}. Спробуй purrmit --help.",
		"purrmit: {flag} is incompatible with {other}. Try purrmit --help.")
	CLIDemoNeedsTerminal = M(
		"purrmit: для --demo потрібен термінал.",
		"purrmit: --demo requires a terminal.")
	CLIFlagNotFor = M(
		"purrmit: команда {command} не приймає {flag}. Спробуй purrmit --help.",
		"purrmit: {command} does not accept {flag}. Try purrmit --help.")
	CLIInterfaceFailed = M(
		"purrmit: не вдалося відкрити інтерфейс у цьому терміналі ({error}). Список простим текстом: purrmit list.",
		"purrmit: could not open the interface in this terminal ({error}). The list as plain text: purrmit list.")
	CLIBadFlag = M("purrmit: {error}", "purrmit: {error}")
	CLIBadLang = M(
		"purrmit: мова має бути uk або en, а не «{arg}».",
		"purrmit: the language must be uk or en, not \"{arg}\".")
	CLIHelp = M(`purrmit: дозволи для AI-розширень

  purrmit                 розширення та їхні доступи (без термінала друкує список)
  purrmit --demo          те саме на вигаданих даних: нічого не читає і не змінює
  purrmit list [--json]   список простим текстом або як JSON
  purrmit check <посилання або шлях> [--json]
                          перевірити, нічого не запускаючи: скіл чи репозиторій
                          на GitHub, пакет npm або PyPI, папку на диску
  purrmit <посилання або шлях>
                          те саме, що check
  purrmit doctor          діагностика пошуку: перевірені шляхи та результати
  purrmit --version       версія

  --lang uk|en            мова виводу

purrmit читає файли, нічого не запускаючи. Це не антивірус і не пісочниця: код,
навмисно написаний так, щоб обійти саме purrmit, він може не помітити.
`, `purrmit: permissions for AI extensions

  purrmit                 extensions and access (prints a list without a terminal)
  purrmit --demo          the same on made-up data: reads and changes nothing
  purrmit list [--json]   the list as plain text or as JSON
  purrmit check <link or path> [--json]
                          check without running anything: a skill or repository on
                          GitHub, an npm or PyPI package, a folder on disk
  purrmit <link or path>  the same as check
  purrmit doctor          discovery diagnostics: paths checked and results
  purrmit --version       version

  --lang uk|en            output language

purrmit reads files and runs nothing. It is no antivirus and no sandbox: code written
on purpose to slip past purrmit itself can go unnoticed.
`)
)

// ListLookupsWaiting goes to stderr when the lookups of the plain list take a few seconds.

var ListLookupsWaiting = M(
	"Онлайн-перевірка пакетів, до {seconds} с…",
	"Checking packages against public lists, up to {seconds} s…")

// ListLookupsMissing follows the verdict of the list when some packages lacked an answer of the
// registry or the open lists: their verdict was judged without those facts.
var ListLookupsMissing = P(
	Forms{
		One:  "Не вдалося перевірити онлайн {n} пакет: не було відповіді. Вердикт не враховує цих даних.",
		Few:  "Не вдалося перевірити онлайн {n} пакети: не було відповіді. Вердикт не враховує цих даних.",
		Many: "Не вдалося перевірити онлайн {n} пакетів: не було відповіді. Вердикт не враховує цих даних.",
	},
	Forms{
		One:   "Could not look up {n} package in public lists: no answer. The verdict omits this result.",
		Other: "Could not look up {n} packages in public lists: no answer. The verdicts omit these results.",
	})

// LookupsUnresolved is the line of Overview and of the plain list on the packages whose launch does
// not say which public release it starts (a range, a tag, another registry or index): the online
// check does not ask about them, on or off.
var LookupsUnresolved = P(
	Forms{
		One:  "{n} пакет не звірено з базами шкідливих пакетів: у команді запуску немає точної версії з публічного реєстру.",
		Few:  "{n} пакети не звірено з базами шкідливих пакетів: у команді запуску немає точної версії з публічного реєстру.",
		Many: "{n} пакетів не звірено з базами шкідливих пакетів: у команді запуску немає точної версії з публічного реєстру.",
	},
	Forms{
		One:   "{n} package was not checked against databases of malicious packages: the launch command does not identify an exact public release.",
		Other: "{n} packages were not checked against databases of malicious packages: the launch commands do not identify exact public releases.",
	})
