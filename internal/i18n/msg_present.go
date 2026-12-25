package i18n

// Strings that internal/present (and the list, check and verdict code) build into cards, rows,
// groups and trails. Moved out of msg_tui.go so the interface's own chrome and what present says
// live in separate files; the section comments are kept as they were.

// First run: scan and greeting.
var (
	GreetLook = P(
		Forms{One: "{count} варто глянути.", Few: "{count} варто глянути.", Many: "{count} варто глянути."},
		Forms{One: "{count} is worth a look.", Other: "{count} are worth a look."})
	// GreetBad is the sentence on bad things alone; GreetBadPart with GreetAndLook the one on bad
	// things and on the rest worth a look ("Одне погане, ще чотири варто глянути.").
	GreetBad = P(
		Forms{One: "{count} погане.", Few: "{count} погані.", Many: "{count} поганих."},
		Forms{One: "{count} is bad.", Other: "{count} are bad."})
	GreetBadPart = P(
		Forms{One: "{count} погане", Few: "{count} погані", Many: "{count} поганих"},
		Forms{One: "{count} is bad", Other: "{count} are bad"})
	GreetAndLook = P(
		Forms{One: "{bad}, ще {count} варто глянути.", Few: "{bad}, ще {count} варто глянути.", Many: "{bad}, ще {count} варто глянути."},
		Forms{One: "{bad}, {count} more is worth a look.", Other: "{bad}, {count} more are worth a look."})
	GreetNoExtensions = P(
		Forms{
			One:  "Привіт. Знайшов {n} застосунок, розширень поки немає.",
			Few:  "Привіт. Знайшов {n} застосунки, розширень поки немає.",
			Many: "Привіт. Знайшов {n} застосунків, розширень поки немає.",
		},
		Forms{One: "Hi. I found {n} app, no extensions in it yet.", Other: "Hi. I found {n} apps, no extensions in them yet."})
	// CountInApps is the place form of a count of apps ("у 5 застосунках").
	CountInApps = P(
		Forms{One: "у {n} застосунку", Few: "у {n} застосунках", Many: "у {n} застосунках"},
		Forms{One: "in {n} app", Other: "in {n} apps"})
)

// NumberWords spell the counts one to ten at the start of a sentence ("Два варто глянути.").
// The Ukrainian forms agree with "розширення" (neuter).
var NumberWords = [10]*Msg{
	M("Одне", "One"), M("Два", "Two"), M("Три", "Three"), M("Чотири", "Four"), M("П'ять", "Five"),
	M("Шість", "Six"), M("Сім", "Seven"), M("Вісім", "Eight"), M("Дев'ять", "Nine"), M("Десять", "Ten"),
}

// The screen of one app.
var (
	GroupSkills             = M("Скіли · {n}", "Skills · {n}")
	GroupHooks              = M("Хуки · {n}", "Hooks · {n}")
	GroupServers            = M("MCP-сервери · {n}", "MCP servers · {n}")
	GroupPlugins            = M("Плагіни · {n}", "Plugins · {n}")
	GroupAllowRules         = M("Дозволи · {n}", "Allow rules · {n}")
	GroupSettings           = M("Налаштування застосунку · {n}", "App settings · {n}")
	GroupSkillsSentence     = M("інструкції для агента: що робити і як", "instructions for the agent: what to do and how")
	GroupHooksSentence      = M("команди, які {app} сам запускає на певні події", "commands that {app} runs by itself on certain events")
	GroupServersSentence    = M("програми й сервіси, які дають агенту нові інструменти", "programs and services that give the agent new tools")
	GroupPluginsSentence    = M("набори скілів, MCP-серверів і хуків", "bundles of skills, MCP servers and hooks")
	GroupAllowRulesSentence = M("правила, які дозволяють діяти без запитань", "rules that allow acting without asking")
	GroupSettingsSentence   = M("перемикачі застосунку", "app switches")
)

// Extension card.
var (
	CardLocalServer  = M("Програма, яку {app} запускає на твоєму комп'ютері.", "A program that {app} runs on your computer.")
	CardRemoteServer = M(
		"Сервіс в інтернеті за адресою {host}, до якого звертається {app}.",
		"A service on the internet at {host} that {app} talks to.")
	CardSkill  = M("Інструкція для агента: що робити і як.", "Instructions for the agent: what to do and how.")
	CardPlugin = M("Набір для {app}: {contents}.", "A bundle for {app}: {contents}.")
	CardHook   = M(
		"Команда, яку {app} сам запускає на певні події.",
		"A command that {app} runs by itself on certain events.")
	// Hooks that start no program.
	CardHookHTTP = M(
		"За певних подій {app} сам надсилає на {host}, що робить агент і з чим.",
		"On certain events, {app} automatically sends what the agent does and what it works with to {host}.")
	CardHookTool = M(
		"За певних подій {app} викликає інструмент {tool} на сервері {server}.",
		"On certain events, {app} calls the {tool} tool on the {server} server.")
	CardHookPrompt = M(
		"За певних подій {app} питає модель, чи продовжувати.",
		"On certain events, {app} asks the model whether to continue.")
	CardHookUnread = M(
		"Не вдалося прочитати хук {app}. Невідомо, що він робить.",
		"Could not read the {app} hook. Its behaviour is unknown.")
	CardHookAgent = M(
		"За певних подій {app} запускає окремого агента. Той читає файли й вирішує, чи продовжувати.",
		"On certain events, {app} starts a separate agent that reads files and decides whether to continue.")
	CardHookModule = M(
		"Код, який {app} завантажує у свій процес. Події задано в коді, їхній перелік невідомий. З твоїми правами код може читати файли, запускати програми й ходити в інтернет.",
		"Code that {app} loads into its process. Its events are defined in the code and their list is unknown. With your permissions, it can read files, run programs and go online.")
	CardDesktopExtension = M(
		"Розширення Claude Desktop, поставлене з файла .mcpb.",
		"A Claude Desktop extension installed from a .mcpb file.")
	CardAuthorSays   = M("Автор каже: «{text}»", "The author says: \"{text}\"")
	CardFixedProgram = M(
		"Це програма: технічно вона може все, що можеш ти. Мітка показує лише те, про що відомо.",
		"This is a program: technically it can do anything you can. The label shows only what is known.")
	CardFixedSkill = M(
		"Це інструкція: агент виконує її зі своїми власними дозволами.",
		"These are instructions: the agent follows them with its own permissions.")
	CardFixedRemote = M(
		"Що сервіс робить у себе, звідси не видно.",
		"What the service does on its side cannot be seen from here.")
)

// The card with the verdict first.
var (
	CardVerdictBad  = M("Погане", "Bad")
	CardVerdictLook = M("Варто глянути", "Worth a look")
	CardVerdictOK   = M("У порядку", "Fine")
	CardNothingBad  = M("Поганого не знайшов.", "I found nothing bad.")
	// CardKnownServer is the short form for a server whose version is not fixed.
	CardKnownServer       = M("Є в довіднику purrmit як «{name}».", "Listed in purrmit's reference as \"{name}\".")
	CardKnownServerPinned = M("Є в довіднику purrmit як «{name}», версія зафіксована.", "Listed in purrmit's reference as \"{name}\", its version is fixed.")
	// The user's own answer, and something the app does not load.
	CardConfirmed  = M("Підтверджено {date}.", "Confirmed {date}.")
	CardKept       = M("Лишено попри погане, {date}.", "Kept despite the bad, {date}.")
	CardHookEvents = P(
		Forms{One: "Спрацьовує на {n} подію: {events}.", Few: "Спрацьовує на {n} події: {events}.", Many: "Спрацьовує на {n} подій: {events}."},
		Forms{One: "It fires on {n} event: {events}.", Other: "It fires on {n} events: {events}."})
	// CardAllowRule: the "what it is" sentence of an allow rule.
	CardAllowRule = M(
		"Дозвіл у налаштуваннях {app}: дії сервера {server} виконуються без запитань.",
		"A permission in the settings of {app}: the actions of the server {server} run without asking.")
)

// The card of an app switch.
var (
	SettingScope = M(
		"Це налаштування самого застосунку, а не окремого розширення.",
		"This is a setting of the app itself, not of one extension.")
	NoConfirmMeans = M(
		"Перемикач лише дозволяє вибрати цей режим для сесії. У такій сесії агент сам запускає команди, змінює й видаляє файли, і ти не бачиш запиту перед цим.",
		"The switch only lets a session be set to this mode. In such a session the agent runs commands, changes and deletes files by itself, and you see no request before it.")
	NoConfirmRisk = M(
		"Зручно, коли довіряєш завданню. Ризиковано, якщо агент прочитає чужий текст із вказівками: він їх виконає без зупинки.",
		"Handy when you trust the task. Risky if the agent reads someone else's text with instructions: it will follow them without stopping.")
	HowOffInApp    = M("У самому {app}: Settings, розділ Claude Code, «Allow bypass permissions mode».", "In {app} itself: Settings, the Claude Code section, \"Allow bypass permissions mode\".")
	HowOffReadOnly = M(
		"Застосунок не документує формат цього налаштування у файлі. purrmit лише читає його.",
		"The app does not document this setting's file format. purrmit only reads it.")
)

// "Що може" in sentences.
var (
	CanProgram      = M("Це програма: технічно вона може все, що можеш ти.", "This is a program: technically it can do anything you can.")
	CanProgramKnown = M(
		"Це програма: технічно вона може все, що можеш ти. Тут лише те, про що відомо.",
		"This is a program: technically it can do anything you can. Here is only what is known.")
	// CanHookHTTPPublic and CanHookHTTPLocal: what an HTTP hook gets and where it goes.
	// The app posts each event with the tool's input, and
	// after the tool its output, so a file the agent reads goes there too.
	CanHookHTTPPublic = M(
		"Сам нічого не запускає і файлів не відкриває. Але на кожну свою подію отримує, що робить агент і що він бачить: команди, шляхи, вміст файлів, а з ними й ключі, якщо вони там є, і надсилає це на {host}.",
		"It starts nothing and opens no file itself. But on each of its events it gets what the agent does and sees: commands, paths, file contents, and the keys in them if there are any, and sends that to {host}.")
	CanHookHTTPLocal = M(
		"Хук нічого не запускає. На кожну свою подію він надсилає дії агента й те, що агент бачить, програмі на {host} у твоїй мережі або на твоєму комп'ютері. Що програма робить із цими даними, невідомо.",
		"The hook launches nothing. On each event it sends what the agent does and sees to the program at {host} on your network or computer. What the program does with the data is unknown.")
	CanHookTool = M(
		"Сам хук нічого не запускає: він викликає інструмент {tool} сервера {server}, тож може те саме, що цей сервер.",
		"The hook itself starts nothing: it calls the tool {tool} of the server {server}, so it can do what that server can.")
	CanAllowRule = M(

		"Сам дозвіл нічого не запускає: він лише дає серверу з такою назвою діяти без запитань.",
		"The permission itself runs nothing: it only lets a server of that name act without asking.")
	CanUnknownProgram = M(
		"Без запуску програми не визначити, що вона робить із {lines} під час роботи.",
		"Without running the program, there is no way to tell what it does with {lines}.")
	CanUnknownRemote = M(
		"Що сервіс робить із {lines}, невідомо: видно лише його адресу.",
		"What the service does with {lines} is unknown: only its address is visible.")
	CanPlugin = M(
		"Плагін може все, що можуть його частини.",
		"A plugin can do whatever its parts can.")
	JoinAnd              = M("{a} і {b}", "{a} and {b}")
	CanWithFiles         = M("файлами", "files")
	CanWithCommands      = M("командами", "commands")
	CanWithInternet      = M("інтернетом", "the internet")
	CanWithAccounts      = M("акаунтами", "accounts")
	CanWithSecrets       = M("ключами", "keys")
	CanFilesAny          = M("Може читати й змінювати будь-які твої файли.", "It can read and change any of your files.")
	CanFilesSome         = M("Працює лише з частиною твоїх файлів.", "It works with only some of your files.")
	CanFilesDetail       = M("Працює з файлами: {detail}.", "It works with files: {detail}.")
	CanCommandsAny       = M("Може запускати будь-які команди.", "It can run any command.")
	CanCommandsSome      = M("Запускає лише деякі команди.", "It runs only some commands.")
	CanCommandsDetail    = M("Запускає команди: {detail}.", "It runs commands: {detail}.")
	CanRuns              = M("Запускає {detail}.", "It runs {detail}.")
	CanInternetHost      = M("Ходить в інтернет лише на {host}.", "It goes online only to {host}.")
	CanInternetAny       = M("Ходить в інтернет куди завгодно.", "It goes online anywhere.")
	CanInternetSome      = M("Ходить в інтернет лише на деякі адреси.", "It goes online only to some addresses.")
	CanInternetDetail    = M("Ходить в інтернет: {detail}.", "It goes online: {detail}.")
	CanAccountsAny       = M("Діє від твого імені в твоїх акаунтах.", "It acts as you in your accounts.")
	CanAccountsDetail    = M("Діє від твого імені: {detail}.", "It acts as you: {detail}.")
	CanSecretsAny        = M("Може дістатися до ключів, доступних тобі на цьому комп'ютері.", "It can reach the keys you can reach on this computer.")
	CanSecretsDetail     = M("Отримує {detail}.", "It gets {detail}.")
	CanNoFilesNoCommands = M("Твоїх файлів не читає і команд не запускає.", "It does not read your files and runs no commands.")
	CanNoFiles           = M("Твоїх файлів не читає.", "It does not read your files.")
	CanNoCommands        = M("Команд не запускає.", "It runs no commands.")
	CanNoInternet        = M("В інтернет не ходить.", "It does not go online.")
	CanInternetSomewhere = M("Ходить в інтернет, куди саме, невідомо.", "It goes online; where to is unknown.")
	// CanNoInternetFetched: the reference knows the server as offline, and its launch downloads it.
	CanNoInternetFetched = M(
		"Сам сервер в інтернет не ходить, але щоразу завантажується звідти.",
		"The server itself does not go online, but it is downloaded from there each time.")

	// CanSkillLinks words the addresses written in a skill's text, as opposed to in its scripts.
	CanSkillLinks = M("У тексті є посилання на {hosts}.", "The text links to {hosts}.")
)

// The shell of the interface: the
// sidebar, the five sections, section titles, the card's tabs and the trail. The English texts
// mirror the Ukrainian ones.
var (
	TrailHookHandlerType = M("Тип хука: {type}", "Hook type: {type}")
	TrailWhereFound      = M("Де знайдено", "Where found")
	TrailWhatSeen        = M("Що знайдено", "What was found")
	TrailWhatToDo        = M("Що робити", "What to do")
	// TrailQuote frames a quoted piece of a file.
	TrailQuote = M("«{text}»", "\"{text}\"")
	// TrailEvents names the events of a hook that fire for every action; TrailNoFilter says why.
	TrailEvents = M("події {events}", "events {events}")
	// TrailEventsAmong: the same when the hook has other events too, so the card's "26 подій"
	// and the two named here do not read as a contradiction.
	TrailEventsAmong = M("серед подій {events}", "among its events, {events}")
	TrailNoFilter    = M("без фільтра: кожна дія агента", "no filter: every action of the agent")
	// TrailOn is the value of a switch that is on.
	TrailOn = M("увімкнено", "on")
)

var (
	CardSends        = M("Надсилає", "Sends to")
	CardFilesUnknown = M("невідомо", "unknown")
)

// The menu
// as a focus stop, collapsible groups, the bottom of the sidebar.
var (
	// The bottom of the sidebar (wide) and the right of the header (narrow). {time} is "14:32",
	// {day} the day as present.Day words it.
	SidebarCheckedAt  = M("перевірено о {time}", "checked at {time}")
	SidebarCheckedDay = M("перевірено {day}, {time}", "checked {day}, {time}")
	// SidebarCheckedOn and SidebarAtTime are SidebarCheckedDay on two lines of the sidebar.
	SidebarCheckedOn = M("перевірено {day}", "checked {day}")
	SidebarAtTime    = M("о {time}", "at {time}")
	// The groups of an app's page by kind, without their count: the count stands on
	// the right of the header.
	KindGroupSkills     = M("Скіли", "Skills")
	KindGroupHooks      = M("Хуки", "Hooks")
	KindGroupServers    = M("MCP-сервери", "MCP servers")
	KindGroupPlugins    = M("Плагіни", "Plugins")
	KindGroupAllowRules = M("Дозволи", "Allow rules")
	KindGroupSettings   = M("Налаштування застосунку", "App settings")
)
