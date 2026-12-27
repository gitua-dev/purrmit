package i18n

// Texts of a link check.

// The header of the plain check and the verdict line.
var (
	CheckHeader    = M("purrmit check · {address}", "purrmit check · {address}")
	CheckFilesRead = P(
		Forms{One: "Прочитано {n} файл.", Few: "Прочитано {n} файли.", Many: "Прочитано {n} файлів."},
		Forms{One: "Read {n} file.", Other: "Read {n} files."})
	CheckPackageFilesRead = P(
		Forms{One: "Прочитано {n} файл пакета.", Few: "Прочитано {n} файли пакета.", Many: "Прочитано {n} файлів пакета."},
		Forms{One: "Read {n} file from the package.", Other: "Read {n} files from the package."})
	CheckVerdictOK   = M("Поганого не знайдено.", "Nothing bad found.")
	CheckVerdictLook = M(
		"Поганого не знайдено, але є на що глянути.",
		"Nothing bad found, but there is something worth a look.")
	CheckVerdictBad = M("Не став це: знайдено погане.", "Do not install this: something bad was found.")
	// CheckVerdictNoCommands and CheckVerdictNoCommandsRead: the headline of a skill, or of a
	// plugin with a skill, promises only what was looked for; its text is for the user to judge.
	CheckVerdictNoCommands = M(
		"Небезпечних команд і прихованого тексту не знайдено.",
		"No dangerous commands and no hidden text found.")
	CheckVerdictNoCommandsRead = M(
		"У прочитаному небезпечних команд і прихованого тексту не знайдено.",
		"No dangerous commands and no hidden text found in what was read.")
	// CheckVerdictReadFirst: something was found in the text the agent will follow.
	CheckVerdictReadFirst = M(
		"Не став, поки не прочитаєш знахідки.",
		"Do not install this until you have read the findings.")
)

// The checklist: labels and what a fact that was obtained says.
var (
	CheckLabelPublisher = M("Хто виклав", "Published by")
	CheckLabelVersion   = M("Версія", "Version")
	CheckLabelLists     = M("Бази загроз", "Threat databases")
	CheckLabelInside    = M("Що всередині", "Inside")
	// CheckLabelInstructions is the text the agent follows; CheckLabelNotRead the files of a
	// server, a package or a plugin that were not read.
	CheckLabelInstructions = M("Текст для агента", "Text for the agent")
	CheckLabelNotRead      = M("Не прочитано", "Not read")

	CheckInstructionsSkill = M(
		"Чи чесний сам текст, purrmit не оцінює: агент робить те, що в ньому написано. Це файл SKILL.md.",
		"purrmit does not judge whether the text itself is honest: the agent does what it says. It is the file SKILL.md.")
	CheckInstructionsPlugin = M(
		"Чи чесний сам текст, purrmit не оцінює: агент робить те, що в ньому написано. Це файли SKILL.md його скілів.",
		"purrmit does not judge whether the text itself is honest: the agent does what it says. It is in the SKILL.md files of its skills.")

	CheckRepoAge      = M("{owner} · репозиторію {age}", "{owner} · repository {age} old")
	CheckRepoNoAge    = M("{owner}", "{owner}")
	CheckRepoArchived = M("{text} · автор заархівував", "{text} · archived by the author")
	CheckCommit       = M("коміт {commit}", "commit {commit}")
	CheckListsNone    = M("для скілів таких баз немає", "there are none for skills")
	CheckInsideClean  = M("прихованого тексту й дивних команд не знайдено", "no hidden text or strange commands found")
)

// A package of npm or PyPI: who published it, its version, the lists.
var (
	CheckPackageAge = M("пакету {age}", "package {age} old")
	CheckDownloads  = P(
		Forms{
			One:  "{n} завантаження за тиждень",
			Few:  "{n} завантаження за тиждень",
			Many: "{n} завантажень за тиждень",
		},
		Forms{One: "{n} download a week", Other: "{n} downloads a week"})
	CheckDownloadsK      = M("{n} тис. завантажень за тиждень", "{n}k downloads a week")
	CheckDownloadsM      = M("{n} млн завантажень за тиждень", "{n}M downloads a week")
	CheckViaCI           = M("викладено через {ci}", "published through {ci}")
	CheckVersionOn       = M("{version} від {date}", "{version} of {date}")
	CheckPreviousOn      = M("Попередня версія: {version} від {date}.", "Previous version: {version} of {date}.")
	CheckPrevious        = M("Попередня версія: {version}.", "Previous version: {version}.")
	CheckListsClean      = M("серед шкідливих і вразливих пакетів не знайдено", "not among the known malicious or vulnerable packages")
	CheckListsOff        = M("онлайн-перевірка вимкнена", "the online check is off")
	CheckEnableLookups   = M("Щоб увімкнути онлайн-перевірку, відкрий {settings} › {lookups}.", "To turn the online check on, open {settings} › {lookups}.")
	CheckRemovedListsOff = M(
		"Онлайн-перевірка вимкнена. Увімкни її й повтори перевірку, щоб з'ясувати, чи цей пакет є в базах шкідливих.",
		"List lookups are off. Turn them on and run the check again to see whether public lists name this package as malicious.")
	CheckRemovedFiles = M(
		"{registry} уже прибрав цей пакет, тож файлів для перевірки немає. Якщо він у тебе стоїть, прибери його.",
		"{registry} has already taken this package down, so there are no files to check. If you have it installed, remove it.")
	CheckWhatServer = M(
		"{name} · MCP-сервер: програма, яку застосунок запускатиме на твоєму комп'ютері.",
		"{name} · MCP server: a program the app will run on your computer.")
	// The launch of a server found in a repository or a folder: the package an app
	// would start, or why purrmit did not reach it.
	CheckFromPackage = M(
		"Перевірено пакет {name} з {registry}, який запускатиме застосунок.",
		"Checked the package {name} from {registry} that the app would run.")
	CheckLaunchUnknown = M(
		"Не вдалося з'ясувати, як його запускати: {why}",
		"Could not work out how to start it: {why}")
	CheckLaunchNoPackage = M(
		"{manifest} не називає пакета, який можна поставити.",
		"{manifest} names no package that can be installed.")
	CheckLaunchUnpublished = M(
		"пакета {name} на {registry} немає.",
		"there is no package {name} on {registry}.")
	CheckLaunchOtherRepo = M(
		"Тут указано назву {name}, але пакет із цією назвою на {registry} походить з іншого репозиторію: {repo}. Якщо поставити за назвою, запуститься інший код.",
		"The name given here is {name}, but the package with that name on {registry} comes from another repository: {repo}. Install it by name and different code will run.")
	CheckLaunchNoRepo = M(
		"{registry} не вказує, з якого репозиторію зібрано пакет {name}. Зв'язок із цими файлами не підтверджено.",
		"{registry} does not identify the repository for {name}. The link to these files could not be confirmed.")
	CheckLaunchLocal = M(
		"це папка на твоєму комп'ютері, а в локальних папках purrmit команди запуску не шукає.",
		"this is a folder on your computer, and purrmit does not look for the launch command in local folders.")
	CheckLaunchRegistryDown = M(
		"Перевірено лише файли репозиторію. Пакет {name} на {registry} не перевірено.",
		"Only the repository files were checked. The package {name} on {registry} was not checked.")
	CheckListsNoPackage = M(
		"такі бази охоплюють лише пакети",
		"they cover packages only")
	// A plugin (the row "a plugin").
	CheckWhatPlugin = M(
		"{name} · плагін {app}: {contents}.",
		"{name} · {app} plugin: {contents}.")
	CheckWhatPluginEmpty = M(
		"{name} · плагін {app}: скілів, хуків і MCP-серверів не знайдено.",
		"{name} · {app} plugin: no skills, hooks or MCP servers found.")
	CheckWhatPluginHooks = M(
		"{name} · плагін {app}: набір розширень, які ставляться разом.",
		"{name} · {app} plugin: a set of extensions installed together.")
	CheckPluginPart    = M("{name} · {what}", "{name} · {what}")
	CheckPluginInstall = M(
		"Щоб поставити плагін у Claude Code: /plugin marketplace add {source}, потім /plugin install {entry}@{marketplace}",
		"To install the plugin in Claude Code: /plugin marketplace add {source}, then /plugin install {entry}@{marketplace}")
	CheckPluginCodexInstall = M(
		"Codex сам ставить свої плагіни. Додай каталог: codex plugin marketplace add {source}",
		"Codex installs its own plugins. Add the catalog: codex plugin marketplace add {source}")
	CheckPluginNoCatalog = M(
		"{app} сам ставить свої плагіни. Команда встановлення невідома: тут немає marketplace.json із цим плагіном.",
		"{app} installs its own plugins. The install command is unknown: there is no marketplace.json listing this plugin here.")
	// CheckPartRow is a line of the checklist about one part of a plugin.
	CheckPartRow        = M("{part}: {text}", "{part}: {text}")
	CheckSeveralPlugins = P(
		Forms{
			One:  "{place} {n} плагін. Перевір один із них:",
			Few:  "{place} {n} плагіни. Перевір один із них:",
			Many: "{place} {n} плагінів. Перевір один із них:",
		},
		Forms{One: "{place} {n} plugin. Check one of them:", Other: "{place} {n} plugins. Check one of them:"})
	CheckWhatPackage = M(
		"{name} · пакет {registry}: програма, яку застосунок запускатиме на твоєму комп'ютері. Ознак MCP-сервера не знайдено.",
		"{name} · {registry} package: a program the app will run on your computer. No sign of an MCP server was found.")
	CheckNotFoundPackage = M(
		"Не вдалося відкрити це посилання. Такого пакета на {registry} немає.",
		"Could not open this link. {registry} has no such package.")
	CheckNotFoundVersion = M(
		"Не вдалося відкрити це посилання. На {registry} немає такого пакета або його версії {version}.",
		"Could not open this link. {registry} has no such package, or no version {version} of it.")
	CheckRemoved = M(
		"Пакет прибрали з {registry}. Файлів для перевірки немає.",
		"The package was taken down from {registry}. No files to check.")
	CheckRemovedPlaceholder = M(
		"npm прибрав цей пакет і поставив на його місце заглушку: так npm робить зі шкідливими пакетами. Якщо він у тебе стоїть, прибери його.",
		"npm took this package down and put a placeholder in its place: npm does that to malicious packages. If you have it installed, remove it.")
	CheckMissingDownloads = M("скільки його завантажують", "how often it is downloaded")
	CheckWhyIncomplete    = M("відповідь від {service} перевищила ліміт читання", "the response from {service} exceeded the read limit")
)

// Ages, for "репозиторію 3 дні".
var (
	AgeHours = P(
		Forms{One: "{n} година", Few: "{n} години", Many: "{n} годин"},
		Forms{One: "{n} hour", Other: "{n} hours"})
	AgeUnderHour = M("менше години", "under an hour")
	AgeDays      = P(
		Forms{One: "{n} день", Few: "{n} дні", Many: "{n} днів"},
		Forms{One: "{n} day", Other: "{n} days"})
	AgeMonths = P(
		Forms{One: "{n} місяць", Few: "{n} місяці", Many: "{n} місяців"},
		Forms{One: "{n} month", Other: "{n} months"})
	AgeYears = P(
		Forms{One: "{n} рік", Few: "{n} роки", Many: "{n} років"},
		Forms{One: "{n} year", Other: "{n} years"})
)

// A fact that was asked for and not obtained (rule: never a "✓" for something not checked).
var (
	CheckMissing          = M("Не вдалося дізнатися: {facts}.", "Could not find out: {facts}.")
	CheckMissingPublisher = M("хто виклав", "who published it")
	CheckMissingVersion   = M("яка це версія", "which version this is")
	CheckMissingLists     = M("чи є воно у відкритих списках", "whether it is on the public lists")
	CheckMissingWhy       = M("{fact} ({why})", "{fact} ({why})")
	CheckWhyNoAnswer      = M("{service} не відповів", "{service} did not answer")
	CheckWhyNoConnection  = M("немає з'єднання з {service}", "no connection to {service}")
	CheckWhyLimited       = M("{service} тимчасово обмежив запити", "{service} is temporarily limiting requests")
	CheckWhyLimitedUntil  = M("{service} обмежив запити до {time}", "{service} is limiting requests until {time}")
)

// What it will be able to do, and the closing line (a check never says "safe").
var (
	CheckWhatTitle        = M("Що воно зможе, якщо поставиш", "What it will be able to do if you install it")
	CheckSkillTitleFolder = M("{name} (папка {folder})", "{name} (folder {folder})")
	CheckClosing          = M(
		"purrmit нічого не запускав, лише читав. «Поганого не знайдено» не означає «нешкідливе».",
		"purrmit ran nothing, it only read. \"Nothing bad found\" does not mean \"harmless\".")
	// CheckClosingRead closes a check of a skill, whose headline already says what was looked for.
	CheckClosingRead = M("purrmit нічого не запускав, лише читав.", "purrmit ran nothing, it only read.")
)

// The states in which a check cannot finish.
var (
	CheckNotALink = M(
		"Це не схоже на посилання. Встав адресу з GitHub, npm або PyPI.",
		"This does not look like a link. Paste an address from GitHub, npm or PyPI.")
	CheckUnsupported = M(
		"Підтримувані посилання: GitHub, skills.sh, npm та PyPI.",
		"Supported links: GitHub, skills.sh, npm and PyPI.")
	// Links of skills.sh and the `npx skills add` line.
	CheckFromGitHub      = M("з GitHub: {address}", "from GitHub: {address}")
	CheckSkillSourceOnly = M("purrmit поки перевіряє лише скіли з GitHub.", "purrmit only checks skills from GitHub for now.")
	CheckSkillNotFound   = M(
		"У репозиторії {repo} немає скіла {skill}. Можливо, автор його перейменував або прибрав.",
		"The repository {repo} has no skill {skill}. The author may have renamed or removed it.")
	CheckSameName = M(
		"У репозиторії {repo} кілька скілів з назвою {skill}. Перевір один із них:",
		"The repository {repo} holds several skills named {skill}. Check one of them:")
	CheckNotASkillPage = M(
		"Відкрий сторінку потрібного скіла на skills.sh і встав її адресу.",
		"Open the skill page on skills.sh and paste its address.")
	// CheckKindNotYet: a kind of link the check of this build does not take yet (removed when
	// support for them is added).
	CheckKindNotYet = M(
		"purrmit ще не перевіряє такі посилання. Зараз можна перевірити скіли з GitHub і пакети npm та PyPI.",
		"purrmit does not check this kind of link yet. You can check GitHub skills and npm or PyPI packages.")
	CheckNotFound = M(
		"Не вдалося відкрити це посилання. Такого репозиторію немає або він закритий.",
		"Could not open this link. The repository does not exist or is private.")
	// CheckDemoOnly and CheckDemoOwn: a link or a folder of the user in the demo.
	CheckDemoOnly = M(
		"Це демо: тут працюють лише посилання зі списку.",
		"This is the demo: only the links on the list work here.")
	CheckDemoOwn = M(
		"Щоб перевірити своє, запусти purrmit без --demo.",
		"To check your own, start purrmit without --demo.")
	CheckNoConnection = M(
		"Немає з'єднання з {host}. Перевір інтернет і спробуй ще раз.",
		"No connection to {host}. Check the internet and try again.")
	CheckRateLimited = M(
		"GitHub тимчасово обмежив запити з твоєї адреси. Спробуй після {time}.",
		"GitHub temporarily limited requests from your address. Retry after {time}.")
	CheckRateLimitedLater = M(
		"GitHub тимчасово обмежив запити з твоєї адреси. Спробуй трохи згодом.",
		"GitHub has temporarily limited requests from your address. Try again later.")
	CheckTooLargeBytes = M("Це завелике для перевірки: понад {n} МБ.", "This is too large to check: over {n} MB.")
	CheckTooLargeFiles = M("Це завелике для перевірки: понад {n} файлів.", "This is too large to check: over {n} files.")
	CheckNothing       = M(
		"За цим посиланням не знайдено ні скіла, ні MCP-сервера, ні плагіна.",
		"No skill, MCP server or plugin found behind this link.")
	CheckNothingFolder = M(
		"У папці {path} не знайдено ні скіла, ні MCP-сервера, ні плагіна.",
		"No skill, MCP server or plugin found in the folder {path}.")
	CheckNotFoundFolder = M("Такої папки немає: {path}.", "There is no such folder: {path}.")
	// CheckPlaceRepo and CheckPlaceFolder open the lines of several things: where they are.
	CheckPlaceRepo   = M("У цьому репозиторії", "This repository holds")
	CheckPlaceFolder = M("У цій папці", "This folder holds")
	CheckSeveral     = P(
		Forms{
			One:  "{place} {n} скіл. Перевір один із них:",
			Few:  "{place} {n} скіли. Перевір один із них:",
			Many: "{place} {n} скілів. Перевір один із них:",
		},
		Forms{One: "{place} {n} skill. Check one of them:", Other: "{place} {n} skills. Check one of them:"})
	CheckSeveralServers = P(
		Forms{
			One:  "{place} {n} MCP-сервер. Перевір один із них:",
			Few:  "{place} {n} MCP-сервери. Перевір один із них:",
			Many: "{place} {n} MCP-серверів. Перевір один із них:",
		},
		Forms{One: "{place} {n} MCP server. Check one of them:", Other: "{place} {n} MCP servers. Check one of them:"})
	CheckSeveralThings = P(
		Forms{
			One:  "{place} {n} розширення. Перевір одне з них:",
			Few:  "{place} {n} розширення. Перевір одне з них:",
			Many: "{place} {n} розширень. Перевір одне з них:",
		},
		Forms{One: "{place} {n} extension. Check one of them:", Other: "{place} {n} extensions. Check one of them:"})
	CheckSeveralChoice = M("purrmit check {link}", "purrmit check {link}")
	CheckBroken        = M(
		"Не вдалося прочитати те, що віддав {host}. Спробуй ще раз трохи згодом.",
		"Could not read what {host} sent back. Try again a bit later.")
	CheckCancelled = M("Перевірку скасовано.", "Check cancelled.")
	CheckNeedsLink = M(
		"Вкажи посилання: purrmit check <посилання>",
		"Provide a link: purrmit check <link>")
)
