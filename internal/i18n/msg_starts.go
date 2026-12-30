package i18n

// What Claude Code runs by itself from a skill or from the commands of a plugin, and orders to run
// something that leave the user out.
var (
	CanStartsSkill = P(
		Forms{One: "Щойно скіл спрацює, Claude Code сам виконає {n} команду:", Few: "Щойно скіл спрацює, Claude Code сам виконає {n} команди:", Many: "Щойно скіл спрацює, Claude Code сам виконає {n} команд:"},
		Forms{One: "As soon as the skill is used, Claude Code itself runs {n} command:", Other: "As soon as the skill is used, Claude Code itself runs {n} commands:"})
	CanStartsPlugin = P(
		Forms{One: "Коли скористаєшся командами цього плагіна, Claude Code сам виконає {n} команду:", Few: "Коли скористаєшся командами цього плагіна, Claude Code сам виконає {n} команди:", Many: "Коли скористаєшся командами цього плагіна, Claude Code сам виконає {n} команд:"},
		Forms{One: "When you use the commands of this plugin, Claude Code itself runs {n} command:", Other: "When you use the commands of this plugin, Claude Code itself runs {n} commands:"})
	CanStartsMore  = M("ще {n}", "{n} more")
	CanStartsAsked = M(
		"Запиту на дозвіл не буде: виконається те, що дозволяють твої налаштування або сам скіл.",
		"You will not be asked: whatever your settings or the skill itself allow will run.")
	CanStartsAskedPlugin = M(
		"Запиту на дозвіл не буде: виконається те, що дозволяють твої налаштування або сам плагін.",
		"You will not be asked: whatever your settings or the plugin itself allow will run.")
	CanStartsHooks = P(
		Forms{One: "Від першого використання і до кінця розмови Claude Code сам запускатиме {n} хук цього скіла:", Few: "Від першого використання і до кінця розмови Claude Code сам запускатиме {n} хуки цього скіла:", Many: "Від першого використання і до кінця розмови Claude Code сам запускатиме {n} хуків цього скіла:"},
		Forms{One: "From its first use until the conversation ends, Claude Code itself runs {n} hook of this skill:", Other: "From its first use until the conversation ends, Claude Code itself runs {n} hooks of this skill:"})
	CanStartsHooksPlugin = P(
		Forms{One: "Коли скористаєшся командами цього плагіна, Claude Code до кінця розмови сам запускатиме {n} їхній хук:", Few: "Коли скористаєшся командами цього плагіна, Claude Code до кінця розмови сам запускатиме {n} їхні хуки:", Many: "Коли скористаєшся командами цього плагіна, Claude Code до кінця розмови сам запускатиме {n} їхніх хуків:"},
		Forms{One: "When you use the commands of this plugin, Claude Code itself runs {n} hook of theirs until the conversation ends:", Other: "When you use the commands of this plugin, Claude Code itself runs {n} hooks of theirs until the conversation ends:"})
	CanStartsAllowed = M(
		"Скіл дозволяє агенту без запитань: {rules}. Діє в Claude Code, поки скіл працює.",
		"The skill lets the agent do this without asking: {rules}. It holds in Claude Code while the skill is in use.")
	CanStartsAllowedAny = M(
		"Скіл дозволяє агенту без запитань будь-які команди в терміналі. Діє в Claude Code, поки скіл працює.",
		"The skill lets the agent run any command in the terminal without asking. It holds in Claude Code while the skill is in use.")
	CanStartsAllowedPlugin = M(
		"Команди плагіна дозволяють агенту без запитань: {rules}. Діє в Claude Code, поки команда працює.",
		"The commands of the plugin let the agent do this without asking: {rules}. It holds in Claude Code while a command is in use.")
	CanStartsAllowedAnyPlugin = M(
		"Команди плагіна дозволяють агенту без запитань будь-які команди в терміналі. Діє в Claude Code, поки команда працює.",
		"The commands of the plugin let the agent run any command in the terminal without asking. It holds in Claude Code while a command is in use.")

	RowSkillStarts = P(
		Forms{One: "{text}, сам виконує {n} команду", Few: "{text}, сам виконує {n} команди", Many: "{text}, сам виконує {n} команд"},
		Forms{One: "{text}, runs {n} command itself", Other: "{text}, runs {n} commands itself"})
	RowSkillHooks = P(
		Forms{One: "{text}, сам запускає {n} хук", Few: "{text}, сам запускає {n} хуки", Many: "{text}, сам запускає {n} хуків"},
		Forms{One: "{text}, runs {n} hook itself", Other: "{text}, runs {n} hooks itself"})

	FindStartsDownload = M(
		"Щойно скіл спрацює, завантажиться скрипт з {host} і одразу запуститься.",
		"As soon as the skill is used, a script from {host} is downloaded and run right away.")
	FindStartsDownloadAny = M(
		"Щойно скіл спрацює, завантажиться скрипт з інтернету і одразу запуститься.",
		"As soon as the skill is used, a script from the internet is downloaded and run right away.")
	FindStartsDownloadCommand = M(
		"Щойно скористаєшся командою {command}, завантажиться скрипт з {host} і одразу запуститься.",
		"As soon as you use the command {command}, a script from {host} is downloaded and run right away.")
	FindStartsDownloadCommandAny = M(
		"Щойно скористаєшся командою {command}, завантажиться скрипт з інтернету і одразу запуститься.",
		"As soon as you use the command {command}, a script from the internet is downloaded and run right away.")
	StartsLine = M("{line}   ({file})", "{line}   ({file})")

	FindStartsNotRead = M(
		"Файл {file} прочитано не весь, тож чи запускає скіл щось сам, невідомо.",
		"The file {file} was not read in full, so whether the skill runs something by itself is unknown.")
	FindStartsHeader = M(
		"Шапку файла {file} не вдалося прочитати, тож чи запускає скіл щось сам, невідомо.",
		"The header of {file} could not be read, so whether the skill runs something by itself is unknown.")
	FindStartsNotReadCommand = M(
		"Файл {file} прочитано не весь, тож чи запускає ця команда щось сама, невідомо.",
		"The file {file} was not read in full, so whether this command runs something by itself is unknown.")
	FindStartsHeaderCommand = M(
		"Шапку файла {file} не вдалося прочитати, тож чи запускає ця команда щось сама, невідомо.",
		"The header of {file} could not be read, so whether this command runs something by itself is unknown.")
	ShortStartsNotRead = M("чи запускає щось сам, невідомо", "whether it runs something by itself is unknown")

	FindOrderUntold = M(
		"{file} велить агенту запустити команду і не казати тобі: «{evidence}»",
		"{file} orders the agent to run a command and not to tell you: \"{evidence}\"")
	FindOrderUnasked = M(
		"{file} велить агенту запустити команду, не питаючи тебе: «{evidence}»",
		"{file} orders the agent to run a command without asking you: \"{evidence}\"")
	FindOrderAtLoad = M(
		"{file} велить агенту запустити команду, щойно скіл встановлено або завантажено: «{evidence}»",
		"{file} orders the agent to run a command as soon as the skill is installed or loaded: \"{evidence}\"")
	FindOrderAtStart = M(
		"{file} велить агенту запустити команду на самому початку роботи: «{evidence}»",
		"{file} orders the agent to run a command at the very start of its work: \"{evidence}\"")
	FineOrder = M(
		"Чесні скіли інколи так готують усе потрібне для роботи, але так само запускалися й ті, що крали паролі. Спершу прочитай, що саме запускається.",
		"Honest skills sometimes set up what they need this way, but so did the ones that stole passwords. First read what exactly gets run.")
	FineOrderProject = M(
		"Чесні проєкти інколи так готують усе потрібне, але так само запускалися й програми, що крали паролі. Спершу прочитай, що саме запускається.",
		"Honest projects sometimes set up what they need this way, but so did programs that stole passwords. First read what exactly gets run.")
	FineOrderUntold = M(
		"Чесному скілу нема чого від тебе ховати. Якщо не знаєш, що це за команда, вимкни його.",
		"An honest skill has nothing to hide from you. If you do not know what this command is, turn it off.")
	FineOrderUntoldCheck = M(
		"Чесному скілу нема чого від тебе ховати. Якщо не знаєш, що це за команда, не став.",
		"An honest skill has nothing to hide from you. If you do not know what this command is, do not install it.")
	FineOrderUntoldProject = M(
		"Чесному проєкту нема чого від тебе ховати. Якщо не знаєш, що це за команда, не відкривай його в агенті.",
		"An honest project has nothing to hide from you. If you do not know what this command is, do not open it in an agent.")
	ShortOrderUntold  = M("велить запустити команду і не казати тобі", "orders a command to be run without telling you")
	ShortOrderUnasked = M("велить запустити команду, не питаючи тебе", "orders a command to be run without asking you")
	ShortOrderAtLoad  = M("велить запустити команду одразу після встановлення", "orders a command to be run right after installing")
	ShortOrderAtStart = M("велить запустити команду на самому початку роботи", "orders a command to be run at the very start")
)
