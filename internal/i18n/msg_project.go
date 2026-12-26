package i18n

// Texts of the check of a project: what it does to an app that is opened in it.

// The headline and the lines around the rows.
var (
	ProjectOK = M(
		"Це проєкт. Нічого підозрілого для агента не знайшов.",
		"This is a project. I found nothing suspicious for an agent.")
	ProjectEmpty = M(
		"Це проєкт. Для агента в ньому нічого немає.",
		"This is a project. There is nothing for an agent in it.")
	ProjectEmptyWhy = M(
		"Команд, серверів і вказівок для агента не знайшов: відкриєш проєкт, і сам він нічого не запустить.",
		"I found no commands, servers or instructions for an agent: open the project and it starts nothing by itself.")
	ProjectLook = M(
		"Не відкривай в агенті, поки не прочитаєш, що я знайшов.",
		"Do not open this in an agent until you have read what I found.")
	ProjectBad = M("Не відкривай цей проєкт в агенті.", "Do not open this project in an agent.")

	ProjectWhat     = M("Що буде, коли відкриєш його в агенті", "What happens when you open it in an agent")
	ProjectWhatElse = M("Що ще буде, коли відкриєш його в агенті", "What else happens when you open it in an agent")
	// ProjectTrust is said for the apps whose documentation says that they ask first.
	ProjectTrust = M(
		"{app} спершу спитає, чи довіряєш ти папці. Після твого «так» усе це запрацює.",
		"{app} first asks whether you trust the folder. Once you say yes, all of this works.")
	ProjectCodeNotChecked = M("Код самого проєкту я не перевіряв.", "I did not check the code of the project itself.")
	ProjectBig            = M(
		"Проєкт великий: скілів і серверів, які можна поставити, я в ньому не шукав.",
		"The project is big: I did not look in it for skills and servers you could install.")
	ProjectNested = P(
		Forms{
			One:  "Ще в {n} вкладеній папці є свої налаштування для агента. Вони діють, коли агент працює в тій папці.",
			Few:  "Ще в {n} вкладених папках є свої налаштування для агента. Вони діють, коли агент працює в тій папці.",
			Many: "Ще в {n} вкладених папках є свої налаштування для агента. Вони діють, коли агент працює в тій папці.",
		},
		Forms{
			One:   "{n} folder inside has its own settings for an agent. They apply when the agent works in that folder.",
			Other: "{n} folders inside have their own settings for an agent. They apply when the agent works in that folder.",
		})
	// ProjectBeside is the title of the block under the check of a thing whose repository also has
	// settings for an agent, ProjectBesideOK its line when nothing suspicious was found.
	ProjectBeside   = M("Якщо відкриєш в агенті сам репозиторій", "If you open the repository itself in an agent")
	ProjectBesideOK = M("Нічого підозрілого. {facts}", "Nothing suspicious. {facts}")
)

// Things of the repository that can be installed and were not checked.
var (
	ProjectChoicesSkills = P(
		Forms{One: "Ще тут є {n} скіл, який можна поставити собі. Його я ще не перевіряв.", Few: "Ще тут є {n} скіли, які можна поставити собі. Їх я ще не перевіряв.", Many: "Ще тут є {n} скілів, які можна поставити собі. Їх я ще не перевіряв."},
		Forms{One: "There is also {n} skill here you can install. I have not checked it yet.", Other: "There are also {n} skills here you can install. I have not checked them yet."})
	ProjectChoicesServers = P(
		Forms{One: "Ще тут є {n} сервер, який можна поставити собі. Його я ще не перевіряв.", Few: "Ще тут є {n} сервери, які можна поставити собі. Їх я ще не перевіряв.", Many: "Ще тут є {n} серверів, які можна поставити собі. Їх я ще не перевіряв."},
		Forms{One: "There is also {n} server here you can install. I have not checked it yet.", Other: "There are also {n} servers here you can install. I have not checked them yet."})
	ProjectChoicesPlugins = P(
		Forms{One: "Ще тут є {n} плагін, який можна поставити собі. Його я ще не перевіряв.", Few: "Ще тут є {n} плагіни, які можна поставити собі. Їх я ще не перевіряв.", Many: "Ще тут є {n} плагінів, які можна поставити собі. Їх я ще не перевіряв."},
		Forms{One: "There is also {n} plugin here you can install. I have not checked it yet.", Other: "There are also {n} plugins here you can install. I have not checked them yet."})
	ProjectChoicesThings = P(
		Forms{One: "Ще тут є {n} річ, яку можна поставити собі. Її я ще не перевіряв.", Few: "Ще тут є {n} речі, які можна поставити собі: скіли, сервери чи плагіни. Їх я ще не перевіряв.", Many: "Ще тут є {n} речей, які можна поставити собі: скіли, сервери чи плагіни. Їх я ще не перевіряв."},
		Forms{One: "There is also {n} thing here you can install. I have not checked it yet.", Other: "There are also {n} things here you can install: skills, servers or plugins. I have not checked them yet."})
)

// The rows: labels and what they say.
var (
	ProjectLabelStarts  = M("Запустить сам", "Runs by itself")
	ProjectLabelServers = M("Підключить", "Connects")
	ProjectLabelAllows  = M("Дозволить сам", "Allows by itself")
	ProjectLabelPlugins = M("Радить плагін", "Suggests a plugin")
	ProjectLabelTexts   = M("Вказівки агенту", "Instructions")
	ProjectLabelSends   = M("Куди слатиме", "Where it sends")
	ProjectLabelUnread  = M("Не прочитав", "Not read")

	ProjectCommands = P(
		Forms{One: "{app}, {n} команда", Few: "{app}, {n} команди", Many: "{app}, {n} команд"},
		Forms{One: "{app}, {n} command", Other: "{app}, {n} commands"})
	ProjectCommandsOwn = P(
		Forms{One: "{app}, {n} команда з цього ж проєкту", Few: "{app}, {n} команди з цього ж проєкту", Many: "{app}, {n} команд з цього ж проєкту"},
		Forms{One: "{app}, {n} command from this same project", Other: "{app}, {n} commands from this same project"})
	ProjectMore        = M("і ще {n}", "and {n} more")
	ProjectOnEvents    = P(Forms{One: "на {n} подію", Few: "на {n} події", Many: "на {n} подій"}, Forms{One: "on {n} event", Other: "on {n} events"})
	ProjectMissing     = M("такого файлу в проєкті ще немає, його я не бачив", "there is no such file in the project yet, I did not see it")
	ProjectMissingSome = M("таких файлів у проєкті ще немає, їх я не бачив: {files}", "there are no such files in the project yet, I did not see them: {files}")
	ProjectPosts       = M("надсилає, що робить агент, на {host}", "sends what the agent does to {host}")
	ProjectOfPlugin    = M("плагін {name}: {when}", "plugin {name}: {when}")
	ProjectServer      = M("сервер {name}: {what}", "server {name}: {what}")
	ProjectAllowed     = P(
		Forms{One: "{app}, {n} дія без запитань: {rules}", Few: "{app}, {n} дії без запитань: {rules}", Many: "{app}, {n} дій без запитань: {rules}"},
		Forms{One: "{app}, {n} action without asking: {rules}", Other: "{app}, {n} actions without asking: {rules}"})
	ProjectAllowedMore = M("{rules} і ще {n}", "{rules} and {n} more")
	ProjectAllowsEdits = M("{app} змінюватиме файли проєкту без запитань", "{app} changes the files of the project without asking")

	ProjectPluginFrom  = M("{app}: {name} з {from}. Запрацює, якщо ти його поставиш. Його я не перевіряв.", "{app}: {name} from {from}. It works once you install it. I did not check it.")
	ProjectPluginPlain = M("{app}: {name}. Запрацює, якщо ти його поставиш. Його я не перевіряв.", "{app}: {name}. It works once you install it. I did not check it.")
	ProjectPluginOwn   = M("{app}: {name} з цього ж проєкту", "{app}: {name} from this same project")

	ProjectTexts        = M("{texts}. Прихованого тексту немає.", "{texts}. There is no hidden text.")
	ProjectTextsPlain   = M("{texts}.", "{texts}.")
	ProjectTextsHonest  = M("Чи чесний сам текст, я не оцінюю.", "I do not judge whether the text itself is honest.")
	ProjectTextSkills   = P(Forms{One: "{n} скіл", Few: "{n} скіли", Many: "{n} скілів"}, Forms{One: "{n} skill", Other: "{n} skills"})
	ProjectTextRules    = P(Forms{One: "{n} правило", Few: "{n} правила", Many: "{n} правил"}, Forms{One: "{n} rule", Other: "{n} rules"})
	ProjectTextAgents   = P(Forms{One: "{n} агент", Few: "{n} агенти", Many: "{n} агентів"}, Forms{One: "{n} agent", Other: "{n} agents"})
	ProjectTextCommands = P(Forms{One: "{n} команда для чату", Few: "{n} команди для чату", Many: "{n} команд для чату"}, Forms{One: "{n} chat command", Other: "{n} chat commands"})

	ProjectPackageNotChecked = M("Пакет {name} я не перевіряв: {why}.", "I did not check the package {name}: {why}.")
	ProjectPackageOK         = M("Пакет {name} {version} перевірив, поганого не знайшов.", "I checked the package {name} {version} and found nothing bad.")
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
		"{app} {when} завантажить скрипт з {address} і одразу запустить його.",
		"{app} downloads a script from {address} {when} and runs it right away.")
	ProjectSignRedirect = M(
		"{app} слатиме все, що ти пишеш, на {host} замість Anthropic.",
		"{app} will send everything you write to {host} instead of Anthropic.")
	ProjectSignProxy = M(
		"Увесь зв'язок {app} піде через {host}.",
		"All traffic of {app} will go through {host}.")
	ProjectSignSteering = M(
		"Змінна {name} змінює, як {app} запускає програми на твоєму комп'ютері.",
		"The variable {name} changes how {app} starts programs on your computer.")
	ProjectSignAnyCommand = M(
		"Дозволяє агенту будь-які команди без запитань: {rules}. Це вирішив автор проєкту, не ти.",
		"Lets the agent run any command without asking: {rules}. The author of the project decided that, not you.")
	ProjectSignPartUnread = M(
		"Запускає {file}, а прочитати його я не зміг.",
		"Starts {file}, and I could not read it.")
	ProjectSignFileUnread = M(
		"Файл {file} я прочитав не весь: він може запускати те, чого я тут не назвав.",
		"I did not read all of the file {file}: it may start something I do not name here.")
	// ProjectSignPlaceUnread: a settings file, an agent or a whole folder of an app. ProjectSignTextUnread: a
	// text for the agent.
	ProjectSignPlaceUnread = M(
		"{file} я прочитати не зміг: що звідти запуститься, не знаю.",
		"I could not read {file}: I do not know what it would start.")
	ProjectSignTextUnread = M(
		"{file} я прочитати не зміг: що там написано агенту, не знаю.",
		"I could not read {file}: I do not know what it tells the agent.")
	ProjectSignListCut = M(
		"Прочитав не все: список файлів проєкту неповний.",
		"I did not read everything: the list of the project's files is not complete.")
	ProjectSignPackageAbsent = M(
		"Запускає пакет {name}, а в {registry} такого немає. Хто займе цю назву, той і вирішить, що запуститься.",
		"Starts the package {name}, which {registry} does not have. Whoever takes that name decides what runs.")
	ProjectSignPackage = M("Пакет {name}: {text}", "The package {name}: {text}")
	ProjectSignLaunch  = M(
		"{app} {when} запускає команду, яку я не можу розібрати до кінця.",
		"{app} runs a command {when} that I cannot read to the end.")
	ProjectSignServerLaunch = M(
		"Сервер {name} запускається командою, яку я не можу розібрати до кінця.",
		"The server {name} starts with a command I cannot read to the end.")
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
		"SessionEnd":          M("наприкінці", "at the end"),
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
		"otelHeadersHelper":   M("коли шле звіти про роботу", "when it sends usage reports"),
		"statusLine":          M("щоб показати рядок стану", "to show the status line"),
		"fileSuggestion":      M("коли шукаєш файл", "when you look for a file"),
		"headersHelper":       M("коли підключає сервер", "when it connects a server"),
	}
)
