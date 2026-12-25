package i18n

// Shared vocabulary. One entry each; every screen and every plain
// output takes these words from here.

// The five access lines.
var (
	LineFiles    = M("Файли", "Files")
	LineCommands = M("Команди", "Commands")
	LineInternet = M("Інтернет", "Internet")
	LineAccounts = M("Акаунти", "Accounts")
	LineSecrets  = M("Секрети", "Secrets")
)

// The four access levels.
var (
	LevelWide    = M("широко", "wide")
	LevelLimited = M("обмежено", "limited")
	LevelNone    = M("немає", "none")
	LevelUnknown = M("невідомо", "unknown")
)

// The three outcomes of a check.
var (
	OutcomeBad     = M("є погане", "found something bad")
	OutcomeLook    = M("варто глянути", "worth a look")
	OutcomeNothing = M("поганого не знайдено", "nothing bad found")
)

// The four sources of an access line.
var (
	SourceConfig    = M("з налаштувань", "from settings")
	SourceReference = M("з довідника", "from the reference")
	SourceAuthor    = M("зі слів автора", "per the author")
	SourceFiles     = M("з файлів", "from files")
)

// Kinds of extensions.
var (
	KindServer           = M("MCP-сервер", "MCP server")
	KindSkill            = M("скіл", "skill")
	KindPlugin           = M("плагін", "plugin")
	KindHook             = M("хук", "hook")
	KindDesktopExtension = M("розширення Claude Desktop", "Claude Desktop extension")
)

// States of an installed extension.
var (
	StateEnabled        = M("увімкнено", "on")
	StateDisabled       = M("вимкнено", "off")
	StateDisabledByUs   = M("вимкнено через purrmit", "turned off by purrmit")
	StateNotApproved    = M("чекає на твій дозвіл", "awaiting your approval")
	BadgeNotWorking     = M("не працює", "not working")
	SummaryNoAccess     = M("доступів немає", "no access")
	SummaryAllLimited   = M("усе обмежено", "all limited")
	SummaryViewOnly     = M("лише перегляд", "view only")
	SummaryWideCount    = M("широко: {n}", "wide: {n}")
	SummaryUnknownCount = M("невідомо: {n}", "unknown: {n}")
	SummaryMore         = M("ще {n}", "{n} more")
	AlsoIn              = M("також у: {apps}", "also in: {apps}")
	CopyIn              = M("ще одна копія: {folders}", "another copy: {folders}")
	// OnInProjects and OffInProjects: projects whose own settings switch a plugin the other way
	// (model.Extension.ProjectSwitches).
	OnInProjects       = M("увімкнений у: {projects}", "on in: {projects}")
	OffInProjects      = M("вимкнений у: {projects}", "off in: {projects}")
	CouldNotReadConfig = M("налаштування не читаються", "settings could not be read")
)

// Counts.
var (
	CountExtensions = P(
		Forms{One: "{n} розширення", Few: "{n} розширення", Many: "{n} розширень"},
		Forms{One: "{n} extension", Other: "{n} extensions"})
	// CountRows says how many rows the search lists when one extension has a row in each app
	// that loads it ("5 розширень" over seven rows would be wrong).
	CountRows = P(
		Forms{One: "{n} рядок", Few: "{n} рядки", Many: "{n} рядків"},
		Forms{One: "{n} row", Other: "{n} rows"})
	CountPluginParts = P(
		Forms{One: "{n} частина плагіна", Few: "{n} частини плагінів", Many: "{n} частин плагінів"},
		Forms{One: "{n} part of a plugin", Other: "{n} parts of plugins"})
	CountApps = P(
		Forms{One: "{n} застосунок", Few: "{n} застосунки", Many: "{n} застосунків"},
		Forms{One: "{n} app", Other: "{n} apps"})
	CountSkills = P(
		Forms{One: "{n} скіл", Few: "{n} скіли", Many: "{n} скілів"},
		Forms{One: "{n} skill", Other: "{n} skills"})
	CountServers = P(
		Forms{One: "{n} MCP-сервер", Few: "{n} MCP-сервери", Many: "{n} MCP-серверів"},
		Forms{One: "{n} MCP server", Other: "{n} MCP servers"})
	CountHooks = P(
		Forms{One: "{n} хук", Few: "{n} хуки", Many: "{n} хуків"},
		Forms{One: "{n} hook", Other: "{n} hooks"})
	CountKeys = P(
		Forms{One: "{n} ключ: {names}", Few: "{n} ключі: {names}", Many: "{n} ключів: {names}"},
		Forms{One: "{n} key: {names}", Other: "{n} keys: {names}"})
)

// Details next to an access level. The plural ones take the count as {n}.
var (
	DetailHome  = M("уся домашня папка", "the whole home folder")
	DetailShell = M("запускається через термінал", "runs through a shell")
	// DetailInProcess: a hooks module. The docs: "A mod is code that runs with
	// your permissions" (code.claude.com/docs/en/plugins/mods/overview, read 2026-12-07).
	DetailInProcess = M("код у застосунку з твоїми правами", "code in the app with your permissions")
	DetailAccount   = M("твій акаунт {service}", "your {service} account")
	// DetailAgentData: an HTTP hook gets what the agent reads and writes.
	DetailAgentData = M("те, що бачить агент", "what the agent sees")
	// DetailSomewhere follows LevelGoes: a script or the launch goes online, and what was read does
	// not say where to.
	DetailSomewhere = M("куди саме, невідомо", "where to is unknown")
	LevelGoes       = M("ходить", "goes online")
	DetailAccounts  = M("твої акаунти: {services}", "your accounts: {services}")
	DetailScripts   = P(
		Forms{One: "{n} скрипт: {names}", Few: "{n} скрипти: {names}", Many: "{n} скриптів: {names}"},
		Forms{One: "{n} script: {names}", Other: "{n} scripts: {names}"})
)

// Dates and times (one formatter).
var (
	DateToday     = M("сьогодні {time}", "today {time}")
	DateYesterday = M("вчора о {time}", "yesterday at {time}")
	// The day alone, where the time of day says nothing ("ти підтвердив вчора").
	DateTodayOnly     = M("сьогодні", "today")
	DateYesterdayOnly = M("вчора", "yesterday")
	DateDay           = M("{day} {month}", "{month} {day}")
	DateDayYear       = M("{day} {month} {year}", "{month} {day}, {year}")
	DateDayTime       = M("{date} о {time}", "{date} at {time}")
)

// Months in the form used after a day number ("12 жовтня", "October 12").
var Months = [12]*Msg{
	M("січня", "January"), M("лютого", "February"), M("березня", "March"),
	M("квітня", "April"), M("травня", "May"), M("червня", "June"),
	M("липня", "July"), M("серпня", "August"), M("вересня", "September"),
	M("жовтня", "October"), M("листопада", "November"), M("грудня", "December"),
}
