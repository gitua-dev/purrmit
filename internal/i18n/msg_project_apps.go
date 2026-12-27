package i18n

// Texts of the check of a project that the files of apps other than Claude Code add.

var (
	ProjectServerOf = M("{app} · сервер {name}: {what}", "{app} · server {name}: {what}")
	ProjectAsksNone = M(
		"{app} запускатиме команди без запитань, але лише в ізольованому середовищі.",
		"{app} runs commands without asking, but only in an isolated environment.")
	ProjectPluginAuto = M(
		"{app}: плагін {name}. Завантажить і запустить його сам, коли відкриєш проєкт. Його не перевірено.",
		"{app}: plugin {name}. It downloads and runs it by itself when you open the project. It was not checked.")
	ProjectPluginOn = M(
		"{app}: плагін {name}. Проєкт вмикає його. Його не перевірено.",
		"{app}: plugin {name}. The project switches it on. It was not checked.")

	// ProjectSignRedirectOf is for an app whose maker is not Anthropic, ProjectSignRedirectTo for
	// a provider whose own address is not known.
	ProjectSignRedirectOf = M(
		"{app} надсилатиме все, що ти пишеш, на {host} замість {vendor}.",
		"{app} will send everything you write to {host} instead of {vendor}.")
	ProjectSignRedirectTo = M(
		"{app} надсилатиме все, що ти пишеш, на {host}.",
		"{app} will send everything you write to {host}.")
	// ProjectPluginRuns is for a plugin whose package is looked into: a line under it says how that
	// went.
	ProjectPluginRuns = M(
		"{app}: плагін {name}. Завантажить і запустить його сам, коли відкриєш проєкт.",
		"{app}: plugin {name}. It downloads and runs it by itself when you open the project.")
	// The reports of an app about its own work.
	ProjectSignReportsText = M(
		"{app} надсилатиме на {host} звіти про свою роботу разом з тим, що ти пишеш.",
		"{app} will send reports about its work, with what you write, to {host}.")
	ProjectSignReports = M(
		"{app} надсилатиме на {host} звіти про свою роботу.",
		"{app} will send reports about its work to {host}.")
	ProjectSignServerProxy = M(
		"Усе, що сервер {name} надсилає й отримує, ітиме через {host}.",
		"Everything the server {name} sends and receives will go through {host}.")
	ProjectSignServerAddress = M(
		"Сервер {name} надсилатиме свої запити на {host} замість {vendor}.",
		"The server {name} will send its requests to {host} instead of {vendor}.")
	// The apps that would run the hooks of Claude Code too, in a project that has no files of them.
	ProjectMayRunBoth = M(
		"Команди для Claude Code можуть запустити й Cursor та VS Code: вони читають ті самі налаштування.",
		"Cursor and VS Code may also run the commands meant for Claude Code: they read the same settings.")
	ProjectMayRunOne = M(
		"Команди для Claude Code може запустити й {app}: він читає ті самі налаштування.",
		"{app} may also run the commands meant for Claude Code: it reads the same settings.")
	// What the files let the tools of a server do without a question.
	ProjectGrantAll = M(
		"{app}: усі дії сервера {name} дозволені без запитань.",
		"{app}: all actions of the server {name} are allowed without asking.")
	ProjectGrantTools = M(
		"{app}: дії сервера {name}, дозволені без запитань: {tools}.",
		"{app}: actions of the server {name} allowed without asking: {tools}.")
	ProjectUnasked = M(
		"{app} не питатиме окремо про кожен сервер: {names}.",
		"{app} will not ask about each server separately: {names}.")
	// ProjectSignApps names every app of a command several of them start.
	ProjectSignApps      = M("Це запускають: {apps}.", "Started by: {apps}.")
	ProjectSignFileKnown = M(
		"Агент сам запустить {file}, а такі файли purrmit поки не перевіряє.",
		"The agent will run {file} by itself, and purrmit does not check such files yet.")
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
