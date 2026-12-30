package i18n

// Texts of the verdict-first screens.

// The three verdicts, as words next to their symbol.
var (
	VerdictOK   = M("у порядку", "fine")
	VerdictLook = M("варто глянути", "worth a look")
	VerdictBad  = M("погане", "bad")

	// Counted forms for an app row and a block header.
	VerdictLookCount = M("варто глянути: {n}", "worth a look: {n}")
	VerdictBadCount  = M("погане: {n}", "bad: {n}")
	VerdictKeptCount = M("погане, лишено: {n}", "bad, kept: {n}")
	VerdictKept      = M("погане, лишено", "bad, kept")
	VerdictConfirmed = M("підтверджено {date}", "confirmed {date}")
)

// The verdict line of the whole computer (home, top of the plain list). A check never says
// "safe": the calm line says what was not found.
var (
	HomeCalm = M(
		"Поганого не знайдено, нового з минулого разу немає.",
		"Nothing bad found, nothing new since last time.")
	// HomeFirst stands for HomeCalm when nothing was remembered before: there was no last time.
	HomeFirst = M("Поганого не знайдено.", "Nothing bad found.")
	HomeLook  = P(
		Forms{
			One:  "Поганого не знайдено. Є {n} річ, на яку варто глянути.",
			Few:  "Поганого не знайдено. Є {n} речі, на які варто глянути.",
			Many: "Поганого не знайдено. Є {n} речей, на які варто глянути.",
		},
		Forms{
			One:   "Nothing bad found. There is {n} thing worth a look.",
			Other: "Nothing bad found. There are {n} things worth a look.",
		})
	// HomeCalmPending and HomeLookPending stand for HomeCalm and HomeLook while the lookups of
	// this start still run: nothing is final yet.
	HomeCalmPending = M(
		"Триває онлайн-перевірка пакетів. Поки що поганого не знайдено.",
		"Package lookups are in progress. Nothing bad found so far.")
	HomeLookPending = P(
		Forms{
			One:  "Триває онлайн-перевірка пакетів. Поки що є {n} річ, на яку варто глянути.",
			Few:  "Триває онлайн-перевірка пакетів. Поки що є {n} речі, на які варто глянути.",
			Many: "Триває онлайн-перевірка пакетів. Поки що є {n} речей, на які варто глянути.",
		},
		Forms{
			One:   "Package lookups are in progress. So far there is {n} thing worth a look.",
			Other: "Package lookups are in progress. So far there are {n} things worth a look.",
		})
	// HomeCalmIncomplete and HomeLookIncomplete stand for HomeCalm and HomeLook after a round of
	// lookups that lacked some answers: the lists were not asked about every package.
	HomeCalmIncomplete = M(
		"Не всі пакети вдалося перевірити онлайн. Поки що поганого не знайдено.",
		"Some package lookups could not finish. Nothing bad found so far.")
	HomeLookIncomplete = P(
		Forms{
			One:  "Не всі пакети вдалося перевірити онлайн. Поки що є {n} річ, на яку варто глянути.",
			Few:  "Не всі пакети вдалося перевірити онлайн. Поки що є {n} речі, на які варто глянути.",
			Many: "Не всі пакети вдалося перевірити онлайн. Поки що є {n} речей, на які варто глянути.",
		},
		Forms{
			One:   "Some package lookups could not finish. So far there is {n} thing worth a look.",
			Other: "Some package lookups could not finish. So far there are {n} things worth a look.",
		})
	HomeBad     = M("Є погане: {n}.", "Found something bad: {n}.")
	HomeBadKept = M("Лишено попри погане: {n}.", "Kept despite a finding: {n}.")
	HomeAndLook = P(
		Forms{
			One:  "І ще {n} річ, на яку варто глянути.",
			Few:  "І ще {n} речі, на які варто глянути.",
			Many: "І ще {n} речей, на які варто глянути.",
		},
		Forms{
			One:   "And {n} more thing worth a look.",
			Other: "And {n} more things worth a look.",
		})
	HomeRest       = M("Решта {n} у порядку.", "Also fine: {n}.")
	HomeLastLooked = M("Останнє підтвердження: {name}, {date}.", "Last confirmed: {name}, {date}.")
)

// More kinds.
var (
	KindAllowRule = M("дозвіл", "permission")
	KindSetting   = M("налаштування", "setting")
)

// What a row says, by kind. Levels are never part of a row.
var (
	RowSkillText    = M("лише текст", "text only")
	RowSkillScripts = P(
		Forms{One: "текст і {n} скрипт", Few: "текст і {n} скрипти", Many: "текст і {n} скриптів"},
		Forms{One: "text and {n} script", Other: "text and {n} scripts"})
	RowHookEvents = P(
		Forms{One: "{n} подія: {events}", Few: "{n} події: {events}", Many: "{n} подій: {events}"},
		Forms{One: "{n} event: {events}", Other: "{n} events: {events}"})
	RowHookEventsOnly = P(
		Forms{One: "{n} подія", Few: "{n} події", Many: "{n} подій"},
		Forms{One: "{n} event", Other: "{n} events"})
	RowEventsMore    = M("{events} та ще {n}", "{events} and {n} more")
	RowPluginNoParts = M("частин не знайдено", "no parts found")
	RowPluginCode    = M("скрипт, який застосунок запускає сам", "a script the app runs itself")
	RowHookModule    = M("код усередині застосунку", "code inside the app")
	// The detail of a hook that starts no program.
	RowHookWithEvents = M("{action} · {events}", "{action} · {events}")
	RowHookHTTP       = M("надсилає події на {host}", "sends its events to {host}")
	RowHookTool       = M("викликає {tool} сервера {server}", "calls {tool} of the server {server}")
	RowHookPrompt     = M("питає модель", "asks the model")
	RowHookAgent      = M("запускає агента-перевірку", "starts a checking agent")
	RowHookUnread     = M("невідомо, що він робить", "unknown what it does")
	RowAllowRule      = M("усі дії сервера {server} дозволені без запитань", "every action of the server {server} is allowed without asking")
	// The mode is called by the name the app shows for it.
	SettingBypassTitle = M("Режим «Bypass permissions»", "\"Bypass permissions\" mode")
	// The switch allows the mode, it does not put every session into it (code.claude.com/docs/en/
	// desktop, "Allow bypass permissions mode", read 2026-12-04): the sentence says exactly that.
	SettingBypassFact = M(
		"У {app} дозволено режим «Bypass permissions». У сесії з цим режимом агент виконує дії, не питаючи тебе.",
		"{app} allows the \"Bypass permissions\" mode. In a session set to it the agent acts without asking you.")
	RowSetting = M("налаштування застосунку", "app setting")
	RowRuns    = M("запускає {command}", "runs {command}")
	RowPartOf  = M("частина плагіна {plugin}", "part of the plugin {plugin}")
)

// Hook events in words. An event without a word here is shown by its own name.
var HookEvents = map[string]*Msg{
	"SessionStart":       M("початок сесії", "session start"),
	"SessionEnd":         M("кінець сесії", "session end"),
	"UserPromptSubmit":   M("твоє повідомлення", "your message"),
	"PreToolUse":         M("перед дією агента", "before an action of the agent"),
	"PostToolUse":        M("після дії агента", "after an action of the agent"),
	"PostToolUseFailure": M("дія агента не вдалася", "an action of the agent failed"),
	"PostToolBatch":      M("після кількох дій агента", "after a batch of actions"),
	"PermissionRequest":  M("запит дозволу", "a permission request"),
	"Notification":       M("агент чекає на тебе", "the agent waits for you"),
	"Stop":               M("агент закінчив", "the agent finished"),
	"StopFailure":        M("агент зупинився з помилкою", "the agent stopped with an error"),
	"SubagentStart":      M("початок роботи підагента", "a subagent starts"),
	"SubagentStop":       M("підагент закінчив", "a subagent finished"),
	"TeammateIdle":       M("напарник агента чекає", "a teammate of the agent is idle"),
	"PreCompact":         M("перед стисненням розмови", "before the conversation is compacted"),
	"PostCompact":        M("після стиснення розмови", "after the conversation is compacted"),
	"Elicitation":        M("сервер просить щось у тебе", "a server asks you for something"),
	"ElicitationResult":  M("твоя відповідь серверу", "your answer to a server"),
	"PreInvocation":      M("перед відповіддю агента", "before the agent answers"),
	"PostInvocation":     M("після відповіді агента", "after the agent answers"),
	"Interrupt":          M("переривання роботи агента", "the agent is interrupted"),
	// Cursor's own.
	"beforeShellExecution": M("перед командою в терміналі", "before a terminal command"),
	"afterShellExecution":  M("після команди в терміналі", "after a terminal command"),
	"beforeMCPExecution":   M("перед дією MCP-сервера", "before an action of an MCP server"),
	"afterMCPExecution":    M("після дії MCP-сервера", "after an action of an MCP server"),
	"beforeReadFile":       M("перед читанням файла", "before a file is read"),
	"afterFileEdit":        M("після зміни файла", "after a file is changed"),
	"afterAgentResponse":   M("після відповіді агента", "after the agent answers"),
	"afterAgentThought":    M("після роздумів агента", "after the agent thinks"),
	"beforeTabFileRead":    M("перед читанням файла для автодоповнення", "before autocomplete reads a file"),
	"afterTabFileEdit":     M("після автодоповнення у файлі", "after autocomplete changes a file"),
	"workspaceOpen":        M("відкриття проєкту", "a project is opened"),
	// Gemini CLI's own.
	"BeforeModel":         M("перед запитом до моделі", "before a request to the model"),
	"AfterModel":          M("після відповіді моделі", "after the model answers"),
	"BeforeToolSelection": M("перед вибором інструмента", "before a tool is chosen"),
	// Codex "notify": the program started after every turn of the agent.
	"Notify": M("після кожної відповіді агента", "after every answer of the agent"),
}

// HookEventEvery are the words for a tool event that fires for every tool (no matcher).
var HookEventEvery = map[string]*Msg{
	"PreToolUse":  M("перед кожною дією агента", "before every action of the agent"),
	"PostToolUse": M("після кожної дії агента", "after every action of the agent"),
}

// The same moments under the names of Cursor (docs.grok.com/build/agents-window/hooks) and Gemini
// CLI (docs/hooks/reference.md), both read 2026-12-30.
func init() {
	for name, same := range map[string]string{
		"sessionStart": "SessionStart", "sessionEnd": "SessionEnd", "beforeSubmitPrompt": "UserPromptSubmit",
		"preToolUse": "PreToolUse", "postToolUse": "PostToolUse", "postToolUseFailure": "PostToolUseFailure",
		"subagentStart": "SubagentStart", "subagentStop": "SubagentStop", "preCompact": "PreCompact", "stop": "Stop",
		"BeforeTool": "PreToolUse", "AfterTool": "PostToolUse", "BeforeAgent": "UserPromptSubmit",
		"AfterAgent": "Stop", "PreCompress": "PreCompact",
	} {
		HookEvents[name] = HookEvents[same]
		if every := HookEventEvery[same]; every != nil {
			HookEventEvery[name] = every
		}
	}
}

// The short form of a reason: a phrase that follows the name in a list row and on home
// ("agent-hub: запускається при кожній дії агента").
var (
	ShortHiddenTags          = M("є прихований текст", "has text hidden from view")
	ShortHiddenInstruction   = M("є прихований текст із вказівками для агента", "has hidden text with instructions for the agent")
	ShortKnownMalicious      = M("є у відкритому списку шкідливих", "is on a public list of malicious packages")
	ShortSuspiciousPath      = M("запускається з тимчасової папки або із завантажень", "starts from a temp or download folder")
	ShortHiddenPath          = M("запускається з прихованої папки", "starts from a hidden folder")
	ShortEncodedFile         = M("у файлі схований код", "a file holds hidden code")
	ShortEncodedCommand      = M("команда запуску закодована", "the launch command is encoded")
	ShortRemoteShell         = M("дає комусь ззовні запускати команди на твоєму комп'ютері", "lets someone outside run commands on your computer")
	ShortHiddenChars         = M("є невидимі символи, якими можна ховати текст", "has invisible characters that can hide text")
	ShortInstructionLike     = M("опис схожий на вказівки для агента", "the description reads like instructions for the agent")
	ShortInstructionLikeText = M("у тексті є місце, схоже на приховані вказівки агенту", "a passage reads like covert instructions for the agent")
	ShortDownloadAndRun      = M("просить завантажити і запустити щось з інтернету", "asks to download and run something from the internet")
	ShortSecretPlaintext     = M("ключ записано відкритим текстом", "a key is written in plain text")
	ShortSecretLooksLike     = M("у налаштуваннях є щось схоже на ключ", "the settings hold something that looks like a key")
	ShortUnpinned            = M("версія не зафіксована", "the version is not pinned")
	ShortFreshRelease        = M("версія щойно вийшла", "the version was released just now")
	ShortDeprecated          = M("автор більше не підтримує цей пакет", "the author no longer maintains this package")
	ShortKnownVulnerable     = M("у цій версії є відомі вразливості", "this version has known vulnerabilities")
	ShortWideFolderHome      = M("має доступ до всієї домашньої папки", "has access to the whole home folder")
	ShortWideFolderRoot      = M("має доступ далеко за межі домашньої папки", "has access far beyond the home folder")
	ShortPlainHTTP           = M("з'єднання не зашифроване", "the connection is not encrypted")
	ShortConfigReadable      = M("файл із ключами можуть читати інші користувачі", "other users can read the file with the keys")
	ShortAutoApprove         = M("його дії виконуються без запитань", "its actions run without asking")
	ShortRunsOnEveryAction   = M("запускається на кожну дію агента", "runs on every action of the agent")
	ShortAllowWithoutServer  = M("сервера вже немає, а дозвіл без запитань лишився", "the server is gone, the permission without asking stayed")
	ShortSyncedRemote        = P(
		Forms{
			One:  "прийшов із твого акаунта, під'єднує {n} сервіс в інтернеті",
			Few:  "прийшов із твого акаунта, під'єднує {n} сервіси в інтернеті",
			Many: "прийшов із твого акаунта, під'єднує {n} сервісів в інтернеті",
		},
		Forms{
			One:   "came from your account, connects {n} service on the internet",
			Other: "came from your account, connects {n} services on the internet",
		})
	ShortHooksNotRead    = M("має хуки, яких не прочитано", "has hooks that could not be read")
	ShortHookSendsOnline = M("надсилає дії агента в інтернет", "sends agent actions online")
	ShortHookNotRead     = M("хук не прочитано", "hook could not be read")
	ShortLaunchNotRead   = M("не вдалося розібрати команду запуску", "the launch command could not be read")
	ShortSyncedRemoteAny = M("прийшов із твого акаунта, під'єднує сервіси в інтернеті", "came from your account, connects services on the internet")
	ShortNew             = M("з'явився {date}, ставив не purrmit", "appeared {date}, not installed by purrmit")
	// ShortCheckedNew follows a thing checked before it was installed: it is new, and
	// there is nothing to answer.
	ShortCheckedNew   = M("нове", "new")
	ShortConfigBroken = M("налаштування не читаються", "settings could not be read")
	// ShortPluginBroken: the broken file is a plugin's, not the app's settings.
	ShortPluginBroken = M("не вдалося прочитати файл плагіна {plugin}", "could not read the {plugin} plugin file")
)

// The sentence of a reason that is not one of the findings, and
// what to do about a reason.
var (
	FindRunsOnEveryAction = M(
		"Запускається на кожну дію агента, тож бачить усе, що він робить.",
		"It runs on every action of the agent, so it sees everything the agent does.")
	FindAllowWithoutServer = M(
		"{server} ніде не налаштований, а його дії досі дозволені без запитань.",
		"{server} is configured nowhere, and its actions are still allowed without asking.")
	FindSyncedRemote = M(
		"Плагін прийшов із твого акаунта, його не ставили на цьому комп'ютері.",
		"The plugin came from your account; it was not installed on this computer.")
	// FindHooksNotRead: a hook file behind a link out of the plugin.
	FindHooksNotRead = M(
		"Хуки плагіна не прочитано: файл веде за межі плагіна, пошкоджений або має невідомий формат. Що вони роблять, невідомо, а спрацьовувати вони можуть на кожну дію агента.",
		"Plugin hooks could not be read: the file points outside the plugin, is damaged or uses an unrecognized format. What they do is unknown, and they can fire on every agent action.")
	// FindHookNotRead: a handler of the app's own settings purrmit could not read.
	FindHookNotRead = M(
		"Хук не прочитано: тип не підтримується або бракує обов'язкового поля. Що він робить, невідомо, а спрацьовувати він може на кожну дію агента.",
		"Could not read the hook: the type is unsupported or a required field is missing. What it does is unknown, and it can fire on every agent action.")
	// FindLaunchNotRead: a launch outside the shapes purrmit reads to the end.
	FindLaunchNotRead = M(
		"Цю команду запуску не вдалося розібрати до кінця, тож не видно, що саме вона запускає.",
		"This launch command could not be read to the end, so it is not clear what exactly it starts.")
	// FindHookSendsOnline: an HTTP hook to an address that is not the user's own.
	FindHookSendsOnline = M(
		"На кожну подію цього хука застосунок надсилає на {host}, що робить агент: інструмент і що йому дали, тобто команди, шляхи й вміст файлів.",
		"On each of its events the app sends to {host} what the agent does: the tool and its input, that is commands, file paths and file contents.")
	ReasonNew = M(
		"Яка програма його додала, дізнатися неможливо.",
		"There is no way to tell which program added it.")
	ReasonChanged = M(
		"Змінилось: {what}.",
		"Changed: {what}.")
	// ReasonUpdateNotRead says why an update is a question and not told calmly: files of it could
	// not be read to the end.
	ReasonUpdateNotRead = M(
		"Частину нових файлів не вдалося прочитати, тому рішення за тобою.",
		"Some of the new files could not be read, so the decision is yours.")
	// CheckedBefore is the line of a thing checked with purrmit before it was installed,
	// in the launch that found it.
	CheckedBefore = M("Перевірено перед встановленням {date}.", "Checked before install {date}.")
	NextLook      = M(
		"Якщо знаєш, що це, і воно тобі потрібне, підтвердь: purrmit більше не питатиме, поки воно не зміниться. Якщо ні, вимкни.",
		"If you know what this is and you need it, confirm it: purrmit will not ask again until it changes. If not, turn it off.")
	// NextLookInApp is NextLook for a thing purrmit has no way to turn off.
	NextLookInApp = M(
		"Якщо знаєш, що це, і воно тобі потрібне, підтвердь: purrmit більше не питатиме, поки воно не зміниться. Якщо ні, вимкни це в самому застосунку.",
		"If you know what this is and you need it, confirm it: purrmit will not ask again until it changes. If not, turn it off in the app itself.")
	// NextLookBelow is NextLook for a thing whose card says how to turn it off by hand.
	NextLookBelow = M(
		"Якщо знаєш, що це, і воно тобі потрібне, підтвердь: purrmit більше не питатиме, поки воно не зміниться. Якщо ні, вимкни його: як саме, написано нижче.",
		"If you know what this is and you need it, confirm it: purrmit will not ask again until it changes. If not, turn it off: how is written below.")
	NextBad = M("Краще вимкнути.", "Better to turn it off.")
)

// What changed among the files: the short text names up to three, the reason
// line up to five per kind of change.
var (
	ShortFilesChanged = P(
		Forms{One: "змінився файл {names}", Few: "змінились файли {names}", Many: "змінились файли {names}"},
		Forms{One: "changed file {names}", Other: "changed files {names}"})
	ShortFilesRemoved = P(
		Forms{One: "прибрано {n} файл", Few: "прибрано {n} файли", Many: "прибрано {n} файлів"},
		Forms{One: "{n} file removed", Other: "{n} files removed"})
	ReasonFilesOnly  = M("Зміни у файлах: {parts}.", "File changes: {parts}.")
	ReasonFilesAlso  = M("У файлах: {parts}.", "In its files: {parts}.")
	FilesPartChanged = M("змінено {names}", "changed {names}")
	FilesPartAdded   = M("додано {names}", "added {names}")
	FilesPartRemoved = P(
		Forms{One: "прибрано {n} файл", Few: "прибрано {n} файли", Many: "прибрано {n} файлів"},
		Forms{One: "removed {n} file", Other: "removed {n} files"})
	NamesAndMore = M("{names} і ще {n}", "{names} and {n} more")
)

// An ordinary update: the files or the version of an extension changed, nothing else did, and
// the checks found nothing. It is told calmly and never counted as worth a look.
var (
	// HomeUpdated stands under the verdict line of the computer (home, top of the plain list).
	HomeUpdated  = M("Оновилось: {n}. Підозрілого в оновленнях не знайдено.", "Updated: {n}. Nothing suspicious found in the updates.")
	GroupUpdated = M("Оновилось", "Updated")
	// UpdatedAllGood is the answer for every updated thing at once, UpdatedAllGoodHint what it does.
	UpdatedAllGood     = M("Усе гаразд", "All good")
	UpdatedAllGoodHint = M("запам'ятати всі {n}, вони перейдуть в «У порядку»", "remember all {n}; they move to \"Fine\"")
	UpdatedRemembered  = P(
		Forms{One: "Запам'ятано {n} оновлення.", Few: "Запам'ятано {n} оновлення.", Many: "Запам'ятано {n} оновлень."},
		Forms{One: "Remembered {n} update.", Other: "Remembered {n} updates."})
	// AnswerUpdateOK is the answer on the card of one updated thing.
	AnswerUpdateOK = M("Гаразд", "OK")
	// The parts of what an update changed, joined by commas in a row ("нова версія, змінено a.md").
	UpdateNewVersion   = M("нова версія", "new version")
	UpdateFilesUnnamed = M("змінились файли", "files changed")
	// ShortUpdated follows the name in a row of the plain list.
	ShortUpdated = M("оновилось: {what}", "updated: {what}")
	// The sentences of the card.
	UpdateVersionLine      = M("Нова версія.", "New version.")
	UpdateFilesUnnamedLine = M("Змінились файли.", "Its files changed.")
	UpdateNothingFound     = M("Підозрілого після оновлення не знайдено.", "Nothing suspicious found after the update.")
	// UpdateAlso is the line of a thing that is worth a look or bad and was updated too.
	UpdateAlso  = M("Також оновилось: {what}.", "It also updated: {what}.")
	NextUpdated = M(
		"Нічого не треба: розширення час від часу оновлюються, це звично.",
		"Nothing to do: extensions update from time to time, that is normal.")
	NextUpdatedAnswer = M(
		"Натиснеш «Гаразд», і purrmit порівнюватиме вже з цією версією.",
		"Choose \"OK\" and purrmit will compare with this version from now on.")
)

// What changed, by fingerprint field.
var ChangedFields = map[string]*Msg{
	"command": M("команда запуску", "the launch command"),
	"events":  M("події", "the events"),
	"address": M("адреса", "the address"),
	"keys":    M("набір ключів, які дає йому застосунок", "the set of keys the app gives it"),
	"files":   M("файли", "the files"),
	"version": M("версія", "the version"),
}

// ShortChangedFields says the same after the name of the thing, joined by commas.
var ShortChangedFields = map[string]*Msg{
	"command": M("інша команда запуску", "different launch command"),
	"events":  M("інші події", "different events"),
	"address": M("інша адреса", "different address"),
	"keys":    M("інші ключі", "different keys"),
	"files":   M("інші файли", "different files"),
	"version": M("нова версія", "new version"),
}

// Plain list in the new shape.
var (
	ListAppVerdict = M("{app} · {extensions} · {verdict}", "{app} · {extensions} · {verdict}")
	ListItemHead   = M("{name}: {short}", "{name}: {short}")
	ListItemWhere  = M("{kind} · {apps}", "{kind} · {apps}")
)
