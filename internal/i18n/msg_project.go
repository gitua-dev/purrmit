package i18n

// Texts of the check of a project: what it does to an app that is opened in it.

// The headline and the lines around the rows.
var (
	ProjectOK = M(
		"Це проєкт. У його командах і вказівках агенту нічого підозрілого не знайдено.",
		"This is a project. Nothing suspicious found in its commands and its instructions for an agent.")
	ProjectEmpty = M(
		"Це проєкт. Нічого, що запускалося б саме, і жодних вказівок для агента в ньому не знайдено.",
		"This is a project. Nothing that runs by itself and no instructions for an agent found in it.")
	ProjectEmptyWhy = M(
		"purrmit шукав команди, сервери й вказівки для агента, автозапуск у редакторі, dev container і скрипти встановлення.",
		"purrmit looked for commands, servers and instructions for an agent, automatic tasks of the editor, a dev container and install scripts.")
	ProjectLook = M(
		"Не відкривай і не встановлюй, поки не прочитаєш знахідки.",
		"Do not open or install this until you have read the findings.")
	ProjectBad = M("Не відкривай і не встановлюй цей проєкт.", "Do not open or install this project.")

	ProjectWhat     = M("Що буде, коли відкриєш або встановиш його", "What happens when you open or install it")
	ProjectWhatElse = M("Що ще буде, коли відкриєш або встановиш його", "What else happens when you open or install it")
	// ProjectTrust is said for the apps whose documentation says that they ask first.
	ProjectTrust = M(
		"{app} спершу спитає, чи довіряєш ти папці. Після твого «так» ці налаштування почнуть у ньому діяти.",
		"{app} first asks whether you trust the folder. Once you say yes, these settings take effect in it.")
	ProjectCodeNotChecked = M("Код самого проєкту purrmit не перевіряє.", "purrmit does not check the code of the project itself.")
	ProjectBig            = M(
		"Проєкт великий, тому purrmit не шукав, що з нього можна поставити окремо.",
		"The project is big, so purrmit did not look for things in it to install separately.")
	ProjectNested = P(
		Forms{
			One:  "Ще в {n} вкладеній папці є свої налаштування для агента. purrmit їх не читав. Вони діють, коли агент працює в такій папці.",
			Few:  "Ще в {n} вкладених папках є свої налаштування для агента. purrmit їх не читав. Вони діють, коли агент працює в такій папці.",
			Many: "Ще в {n} вкладених папках є свої налаштування для агента. purrmit їх не читав. Вони діють, коли агент працює в такій папці.",
		},
		Forms{
			One:   "{n} folder inside has its own settings for an agent. purrmit did not read them. They apply when the agent works in such a folder.",
			Other: "{n} folders inside have their own settings for an agent. purrmit did not read them. They apply when the agent works in such a folder.",
		})
	// ProjectBeside is the title of the block under the check of a thing whose repository also has
	// settings for an agent, ProjectBesideOK its line when nothing suspicious was found.
	ProjectBeside   = M("Якщо відкриєш або встановиш сам репозиторій", "If you open or install the repository itself")
	ProjectBesideOK = M("Підозрілого не знайдено. {facts}", "Nothing suspicious found. {facts}")
)

// Things of the repository that can be installed and were not checked.
var (
	ProjectChoicesSkills = P(
		Forms{One: "Ще тут є {n} скіл, який можна поставити собі. Його ще не перевірено.", Few: "Ще тут є {n} скіли, які можна поставити собі. Їх ще не перевірено.", Many: "Ще тут є {n} скілів, які можна поставити собі. Їх ще не перевірено."},
		Forms{One: "There is also {n} skill here you can install. It has not been checked yet.", Other: "There are also {n} skills here you can install. They have not been checked yet."})
	ProjectChoicesServers = P(
		Forms{One: "Ще тут є {n} сервер, який можна поставити собі. Його ще не перевірено.", Few: "Ще тут є {n} сервери, які можна поставити собі. Їх ще не перевірено.", Many: "Ще тут є {n} серверів, які можна поставити собі. Їх ще не перевірено."},
		Forms{One: "There is also {n} server here you can install. It has not been checked yet.", Other: "There are also {n} servers here you can install. They have not been checked yet."})
	ProjectChoicesPlugins = P(
		Forms{One: "Ще тут є {n} плагін, який можна поставити собі. Його ще не перевірено.", Few: "Ще тут є {n} плагіни, які можна поставити собі. Їх ще не перевірено.", Many: "Ще тут є {n} плагінів, які можна поставити собі. Їх ще не перевірено."},
		Forms{One: "There is also {n} plugin here you can install. It has not been checked yet.", Other: "There are also {n} plugins here you can install. They have not been checked yet."})
	ProjectChoicesThings = P(
		Forms{One: "Ще тут є {n} річ, яку можна поставити собі. Її ще не перевірено.", Few: "Ще тут є {n} речі, які можна поставити собі: скіли, сервери чи плагіни. Їх ще не перевірено.", Many: "Ще тут є {n} речей, які можна поставити собі: скіли, сервери чи плагіни. Їх ще не перевірено."},
		Forms{One: "There is also {n} thing here you can install. It has not been checked yet.", Other: "There are also {n} things here you can install: skills, servers or plugins. They have not been checked yet."})
)

// The rows: labels and what they say.
var (
	ProjectLabelStarts  = M("Запустить сам", "Runs by itself")
	ProjectLabelServers = M("Підключить", "Connects")
	ProjectLabelAllows  = M("Що дозволено", "What is allowed")
	ProjectLabelPlugins = M("Радить плагін", "Suggests a plugin")
	ProjectLabelTexts   = M("Вказівки агенту", "Instructions")
	ProjectLabelSends   = M("Куди йдуть дані", "Where data goes")
	ProjectLabelUnread  = M("Не прочитано", "Not read")

	ProjectCommands = P(
		Forms{One: "{app} · {n} команда", Few: "{app} · {n} команди", Many: "{app} · {n} команд"},
		Forms{One: "{app} · {n} command", Other: "{app} · {n} commands"})
	ProjectCommandsOwn = P(
		Forms{One: "{app} · {n} команда з цього ж проєкту", Few: "{app} · {n} команди з цього ж проєкту", Many: "{app} · {n} команд з цього ж проєкту"},
		Forms{One: "{app} · {n} command from this same project", Other: "{app} · {n} commands from this same project"})
	ProjectMore        = M("і ще {n}", "and {n} more")
	ProjectOnEvents    = P(Forms{One: "на {n} подію", Few: "на {n} події", Many: "на {n} подій"}, Forms{One: "on {n} event", Other: "on {n} events"})
	ProjectMissing     = M("такого файлу в проєкті ще немає, тож його не перевірено", "there is no such file in the project yet, so it was not checked")
	ProjectMissingSome = M("таких файлів у проєкті ще немає, тож їх не перевірено: {files}", "there are no such files in the project yet, so they were not checked: {files}")
	ProjectPosts       = M("надсилає дані про дії агента на {host}", "sends data about the agent's actions to {host}")
	ProjectOfPlugin    = M("плагін {name}: {when}", "plugin {name}: {when}")
	ProjectServer      = M("сервер {name}: {what}", "server {name}: {what}")
	ProjectAllowed     = P(
		Forms{One: "{app} · {n} дія без запитань: {rules}", Few: "{app} · {n} дії без запитань: {rules}", Many: "{app} · {n} дій без запитань: {rules}"},
		Forms{One: "{app} · {n} action without asking: {rules}", Other: "{app} · {n} actions without asking: {rules}"})
	ProjectAllowedMore = M("{rules} і ще {n}", "{rules} and {n} more")
	ProjectAllowsEdits = M("{app} змінюватиме файли проєкту без запитань.", "{app} changes the files of the project without asking.")

	ProjectPluginFrom  = M("{app}: {name} з {from}. Запрацює, якщо ти його поставиш. Його не перевірено.", "{app}: {name} from {from}. It works once you install it. It was not checked.")
	ProjectPluginPlain = M("{app}: {name}. Запрацює, якщо ти його поставиш. Його не перевірено.", "{app}: {name}. It works once you install it. It was not checked.")
	ProjectPluginOwn   = M("{app}: {name} з цього ж проєкту", "{app}: {name} from this same project")

	ProjectTexts        = M("{texts}. Прихованого тексту не знайдено.", "{texts}. No hidden text found.")
	ProjectTextsPlain   = M("{texts}.", "{texts}.")
	ProjectTextsHonest  = M("Чи чесний сам текст, purrmit не оцінює.", "purrmit does not judge whether the text itself is honest.")
	ProjectTextSkills   = P(Forms{One: "{n} скіл", Few: "{n} скіли", Many: "{n} скілів"}, Forms{One: "{n} skill", Other: "{n} skills"})
	ProjectTextRules    = P(Forms{One: "{n} правило", Few: "{n} правила", Many: "{n} правил"}, Forms{One: "{n} rule", Other: "{n} rules"})
	ProjectTextAgents   = P(Forms{One: "{n} агент", Few: "{n} агенти", Many: "{n} агентів"}, Forms{One: "{n} agent", Other: "{n} agents"})
	ProjectTextCommands = P(Forms{One: "{n} команда для чату", Few: "{n} команди для чату", Many: "{n} команд для чату"}, Forms{One: "{n} chat command", Other: "{n} chat commands"})

	ProjectPackageNotChecked = M("Пакет {name} не перевірено: {why}.", "The package {name} was not checked: {why}.")
	ProjectPackageOK         = M("Пакет {name} {version} перевірено, поганого не знайдено.", "The package {name} {version} was checked, nothing bad found.")
	ProjectPackageVulnerable = M("У пакеті {name} є відомі вразливості.", "The package {name} has known vulnerabilities.")
	ProjectWhyLookupsOff     = M("перевірку пакетів вимкнено в налаштуваннях", "package lookups are off in the settings")
	ProjectWhyNoAnswer       = M("{registry} не відповів", "{registry} did not answer")
	ProjectWhyNoRelease      = M("яка саме версія запуститься, наперед не видно", "which version will start cannot be told in advance")
	ProjectWhyOtherSource    = M("він не з {registry}", "it is not from {registry}")
	ProjectWhyPastLimit      = M("у проєкті їх забагато", "the project has too many of them")
	ProjectPackageUnnamed    = M("сервера {part}", "of the server {part}")
)

// What a sign says.
var (
	ProjectSignDownload = M(
		"{app} завантажить скрипт з {address} і одразу його запустить ({when}).",
		"{app} downloads a script from {address} and runs it right away ({when}).")
	// ProjectSignDownloadOpen is the same for a command that runs when a session starts.
	ProjectSignDownloadOpen = M(
		"Коли відкриєш проєкт у {app}, він завантажить скрипт з {address} і одразу його запустить.",
		"When you open the project in {app}, it downloads a script from {address} and runs it right away.")
	ProjectSignRedirect = M(
		"{app} надсилатиме все, що ти пишеш, на {host} замість Anthropic.",
		"{app} will send everything you write to {host} instead of Anthropic.")
	ProjectSignProxy = M(
		"Усе, що {app} надсилає й отримує, ітиме через {host}.",
		"Everything {app} sends and receives will go through {host}.")
	ProjectSignSteering = M(
		"Змінна {name} змінює, як {app} запускає програми на твоєму комп'ютері.",
		"The variable {name} changes how {app} starts programs on your computer.")
	ProjectSignAnyCommand = M(
		"Агент виконуватиме будь-які команди без запитань: {rules}. Так налаштував автор проєкту.",
		"The agent will run any command without asking: {rules}. The author of the project set it up this way.")
	ProjectSignPartUnread = M(
		"Запускає {file}, а прочитати його не вдалося.",
		"Starts {file}, which could not be read.")
	ProjectSignFileUnread = M(
		"Файл {file} прочитано не весь: він може запускати те, чого тут не названо.",
		"The file {file} was not read in full: it may start something not named here.")
	// ProjectSignPlaceUnread: a settings file, an agent or a whole folder of an app. ProjectSignTextUnread: a
	// text for the agent.
	ProjectSignPlaceUnread = M(
		"Не вдалося прочитати {file}, тому невідомо, що звідти запуститься.",
		"{file} could not be read, so what it would start is unknown.")
	ProjectSignTextUnread = M(
		"Не вдалося прочитати {file}, тому невідомо, що там написано агенту.",
		"{file} could not be read, so what it tells the agent is unknown.")
	ProjectSignListCut = M(
		"Прочитано не все: список файлів проєкту неповний.",
		"Not everything was read: the list of the project's files is not complete.")
	ProjectSignPackageAbsent = M(
		"Запускає пакет {name}, а в {registry} такого немає. Хто займе цю назву, той і вирішить, що запуститься.",
		"Starts the package {name}, which {registry} does not have. Whoever takes that name decides what runs.")
	ProjectSignPackage = M("Пакет {name}: {text}", "The package {name}: {text}")
	ProjectSignLaunch  = M(
		"{app} запускає команду, яку не вдалося розібрати до кінця ({when}).",
		"{app} runs a command that could not be read to the end ({when}).")
	ProjectSignServerLaunch = M(
		"Сервер {name} запускається командою, яку не вдалося розібрати до кінця.",
		"The server {name} starts with a command that could not be read to the end.")
)

// ProjectWhen says when a command of a project runs, by the event or the key of the settings.
// {tools} are the tools the author narrowed it to.
var (
	ProjectWhenEvery = map[string]*Msg{
		"PreToolUse":  M("перед кожною дією", "before every action"),
		"PostToolUse": M("після кожної дії", "after every action"),
	}
	ProjectWhenTools = map[string]*Msg{
		"PreToolUse":  M("перед дією {tools}", "before {tools}"),
		"PostToolUse": M("після дії {tools}", "after {tools}"),
	}
	ProjectWhen = map[string]*Msg{
		"SessionStart":        M("при старті", "at start"),
		"SkillUsed":           M("щойно скіл спрацює", "as soon as the skill is used"),
		"CommandUsed":         M("щойно скористаєшся командою", "as soon as you use the command"),
		"SessionEnd":          M("при завершенні", "at the end"),
		"UserPromptSubmit":    M("на кожне твоє повідомлення", "on each message of yours"),
		"Stop":                M("після відповіді агента", "after an answer of the agent"),
		"SubagentStop":        M("коли підагент закінчив", "when a subagent finishes"),
		"SubagentStart":       M("коли починає підагент", "when a subagent starts"),
		"Notification":        M("коли агент чекає на тебе", "when the agent waits for you"),
		"PreCompact":          M("перед стисненням розмови", "before the conversation is compacted"),
		"PostCompact":         M("після стиснення розмови", "after the conversation is compacted"),
		"PermissionRequest":   M("коли просить дозволу", "when it asks for permission"),
		"WorktreeCreate":      M("коли створює копію проєкту", "when it makes a copy of the project"),
		"WorktreeRemove":      M("коли прибирає копію проєкту", "when it removes a copy of the project"),
		"Setup":               M("при підготовці проєкту", "when the project is set up"),
		"InstructionsLoaded":  M("коли читає вказівки", "when it loads instructions"),
		"ConfigChange":        M("коли змінились налаштування", "when settings change"),
		"CwdChanged":          M("коли переходить в іншу папку", "when it moves to another folder"),
		"FileChanged":         M("коли змінився файл", "when a file changes"),
		"TaskCreated":         M("коли з'являється завдання", "when a task is created"),
		"TaskCompleted":       M("коли завдання виконано", "when a task is done"),
		"PostToolUseFailure":  M("коли дія не вдалася", "when an action fails"),
		"PostToolBatch":       M("після кількох дій", "after a batch of actions"),
		"apiKeyHelper":        M("щоб узяти ключ", "to get a key"),
		"awsAuthRefresh":      M("щоб увійти в AWS", "to sign in to AWS"),
		"awsCredentialExport": M("щоб узяти ключі AWS", "to get AWS keys"),
		"gcpAuthRefresh":      M("щоб увійти в Google Cloud", "to sign in to Google Cloud"),
		"otelHeadersHelper":   M("коли надсилає звіти про роботу", "when it sends usage reports"),
		"statusLine":          M("щоб показати рядок стану", "to show the status line"),
		"fileSuggestion":      M("коли шукаєш файл", "when you look for a file"),
		"headersHelper":       M("коли підключає сервер", "when it connects a server"),
	}
)
