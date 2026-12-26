package i18n

// Texts of the check of a project that the files of apps other than Claude Code add.

var (
	ProjectServerOf = M("{app}, сервер {name}: {what}", "{app}, server {name}: {what}")
	ProjectAsksNone = M(
		"{app} запускатиме команди без запитань, але лише у своїй пісочниці",
		"{app} runs commands without asking, inside its sandbox only")
	ProjectPluginAuto = M(
		"{app}: {name}. Завантажить і запустить його сам, коли відкриєш проєкт. Його я не перевіряв.",
		"{app}: {name}. It downloads and runs it by itself when you open the project. I did not check it.")
	ProjectPluginOn = M(
		"{app}: {name}. Проєкт вмикає його. Його я не перевіряв.",
		"{app}: {name}. The project switches it on. I did not check it.")

	// ProjectSignRedirectOf is for an app whose maker is not Anthropic, ProjectSignRedirectTo for
	// a provider whose own address is not known.
	ProjectSignRedirectOf = M(
		"{app} слатиме все, що ти пишеш, на {host} замість {vendor}.",
		"{app} will send everything you write to {host} instead of {vendor}.")
	ProjectSignRedirectTo = M(
		"{app} слатиме все, що ти пишеш, на {host}.",
		"{app} will send everything you write to {host}.")
	// ProjectPluginRuns is for a plugin whose package is looked into: a line under it says how that
	// went.
	ProjectPluginRuns = M(
		"{app}: {name}. Завантажить і запустить його сам, коли відкриєш проєкт.",
		"{app}: {name}. It downloads and runs it by itself when you open the project.")
	// The reports of an app about its own work.
	ProjectSignReportsText = M(
		"{app} слатиме на {host} звіти про свою роботу разом з тим, що ти пишеш.",
		"{app} will send reports about its work, with what you write, to {host}.")
	ProjectSignReports = M(
		"{app} слатиме на {host} звіти про свою роботу.",
		"{app} will send reports about its work to {host}.")
	ProjectSignServerProxy = M(
		"Увесь зв'язок сервера {name} піде через {host}.",
		"All traffic of the server {name} will go through {host}.")
	ProjectSignServerAddress = M(
		"Сервер {name} слатиме свої запити на {host} замість {vendor}.",
		"The server {name} will send its requests to {host} instead of {vendor}.")
	// The apps that would run the hooks of Claude Code too, in a project that has no files of them.
	ProjectMayRunBoth = M(
		"Ці команди можуть запустити й Cursor та VS Code: вони читають налаштування Claude Code.",
		"Cursor and VS Code may run these commands too: they read the settings of Claude Code.")
	ProjectMayRunOne = M(
		"Ці команди може запустити й {app}: він читає налаштування Claude Code.",
		"{app} may run these commands too: it reads the settings of Claude Code.")
	// What the files let the tools of a server do without a question.
	ProjectGrantAll = M(
		"{app}: усі інструменти сервера {name} працюють без запиту.",
		"{app}: all tools of the server {name} run without a question.")
	ProjectGrantTools = M(
		"{app}: без запиту працюють інструменти сервера {name}: {tools}.",
		"{app}: these tools of the server {name} run without a question: {tools}.")
	ProjectUnasked = M(
		"{app}: ці сервери підключаться без запиту про кожен: {names}.",
		"{app}: these servers connect without a question about each: {names}.")
	// ProjectSignApps names every app of a command several of them start.
	ProjectSignApps      = M("Це запускає: {apps}.", "Started by: {apps}.")
	ProjectSignFileKnown = M(
		"Є {file}: агент запустить його сам, а я такого ще не читаю.",
		"There is {file}: the agent will run it by itself, and I do not read such files yet.")
)

// The events of the other apps say the same as the ones above where they are the same moment, so
// that one command on both is told once.
func init() {
	same := func(as string, names ...string) {
		for _, name := range names {
			ProjectWhen[name] = ProjectWhen[as]
			if ProjectWhenEvery[as] != nil {
				ProjectWhenEvery[name], ProjectWhenTools[name] = ProjectWhenEvery[as], ProjectWhenTools[as]
				ProjectWhen[name] = ProjectWhenEvery[as]
			}
		}
	}
	same("PreToolUse", "preToolUse", "BeforeTool")
	same("PostToolUse", "postToolUse", "AfterTool")
	same("SessionStart", "sessionStart")
	same("SessionEnd", "sessionEnd")
	same("UserPromptSubmit", "beforeSubmitPrompt", "userPromptSubmitted", "userPromptTransformed", "BeforeAgent")
	same("Stop", "stop", "agentStop", "AfterAgent", "afterAgentResponse")
	same("SubagentStart", "subagentStart")
	same("SubagentStop", "subagentStop")
	same("PreCompact", "preCompact", "PreCompress")
	same("PermissionRequest", "permissionRequest")
	same("Notification", "notification")
	same("PostToolUseFailure", "postToolUseFailure")

	for name, m := range map[string]*Msg{
		"beforeShellExecution": M("перед командою в терміналі", "before a shell command"),
		"afterShellExecution":  M("після команди в терміналі", "after a shell command"),
		"beforeMCPExecution":   M("перед дією сервера", "before a server's action"),
		"afterMCPExecution":    M("після дії сервера", "after a server's action"),
		"beforeReadFile":       M("перед читанням файлу", "before a file is read"),
		"afterFileEdit":        M("після зміни файлу", "after a file is edited"),
		"beforeTabFileRead":    M("перед читанням файлу", "before a file is read"),
		"afterTabFileEdit":     M("після зміни файлу", "after a file is edited"),
		"afterAgentThought":    M("поки агент думає", "while the agent thinks"),
		"BeforeModel":          M("перед кожним запитом до моделі", "before every request to the model"),
		"AfterModel":           M("після кожної відповіді моделі", "after every answer of the model"),
		"BeforeToolSelection":  M("перед вибором інструмента", "before a tool is chosen"),
		"PreInvocation":        M("перед кожним запитом до моделі", "before every request to the model"),
		"PostInvocation":       M("після кожної відповіді моделі", "after every answer of the model"),
		"errorOccurred":        M("коли сталася помилка", "when an error happens"),
		"workspaceOpen":        M("коли відкриває проєкт", "when it opens the project"),
		"discoveryCommand":     M("щоб дізнатися, які є інструменти", "to find out what tools there are"),
		"callCommand":          M("щоб запустити інструмент", "to run a tool"),
		"formatter":            M("після зміни файлу", "after a file is edited"),
		"lsp":                  M("коли читає код", "when it reads code"),
		"shell":                M("на кожну команду", "on every command"),
	} {
		ProjectWhen[name] = m
	}
	ProjectWhen["ErrorOccurred"] = ProjectWhen["errorOccurred"]
}
