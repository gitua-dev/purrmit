package i18n

// The words of what a project starts without an agent: in an editor, while its dependencies are
// installed, around its dev container.
var (
	ProjectInstalling = M("Встановлення залежностей", "Installing dependencies")

	ProjectCommandsHost = P(
		Forms{One: "{app} · {n} команда на твоєму комп'ютері", Few: "{app} · {n} команди на твоєму комп'ютері", Many: "{app} · {n} команд на твоєму комп'ютері"},
		Forms{One: "{app} · {n} command on your computer", Other: "{app} · {n} commands on your computer"})
	ProjectCommandsInside = P(
		Forms{One: "{app} · {n} команда всередині контейнера", Few: "{app} · {n} команди всередині контейнера", Many: "{app} · {n} команд всередині контейнера"},
		Forms{One: "{app} · {n} command inside the container", Other: "{app} · {n} commands inside the container"})

	// ProjectWhenOutside says when, by the key of the file; an install script goes by its own name.
	ProjectWhenOutside = map[string]*Msg{
		"folderOpen":           M("коли відкриєш папку", "when you open the folder"),
		"worktreeCreated":      M("коли агент створить копію проєкту", "when an agent makes a copy of the project"),
		"installing":           M("під час встановлення", "during the installation"),
		"initializeCommand":    M("перед запуском контейнера", "before the container starts"),
		"onCreateCommand":      M("під час створення", "while it is created"),
		"updateContentCommand": M("після оновлення файлів", "after the files are updated"),
		"postCreateCommand":    M("після створення", "once it is created"),
		"postStartCommand":     M("при кожному запуску", "on every start"),
		"postAttachCommand":    M("коли редактор під'єднається", "when the editor attaches"),
	}
	ProjectWhenOpenFile = M("коли відкриєш {file}", "when you open {file}")

	ProjectReachPaths  = M("Контейнер бачитиме з твого комп'ютера: {paths}.", "The container will see from your computer: {paths}.")
	ProjectReachDocker = M(
		"Контейнер керуватиме Docker на твоєму комп'ютері, а через нього може дістатися до всього іншого.",
		"The container will control Docker on your computer, and through it may reach everything else.")
	ProjectReachOpen    = M("Контейнер працюватиме майже без ізоляції від твого комп'ютера.", "The container will run almost without isolation from your computer.")
	ProjectReachNotRead = M("Образ контейнера й додатки до нього purrmit не читає.", "purrmit does not read the image of the container and what is added to it.")

	ProjectYarn         = M("Yarn запуститься з файла проєкту {file}. Його purrmit не читав.", "Yarn will start from a file of the project, {file}. purrmit did not read it.")
	ProjectMorePackages = P(
		Forms{One: "У проєкті є ще {n} вкладений пакет. Його скриптів встановлення purrmit не читав.", Few: "У проєкті є ще {n} вкладені пакети. Їхніх скриптів встановлення purrmit не читав.", Many: "У проєкті є ще {n} вкладених пакетів. Їхніх скриптів встановлення purrmit не читав."},
		Forms{One: "The project has {n} more package inside. purrmit did not read its install scripts.", Other: "The project has {n} more packages inside. purrmit did not read their install scripts."})

	ProjectEditorAsks = M(
		"VS Code спершу спитає, чи довіряєш ти папці і чи дозволити автозапуск. Дозволиш раз, і він більше не питатиме в жодній папці, якій ти довіряєш. У Cursor перевірка довіри типово вимкнена, тож там команда може запуститися одразу.",
		"VS Code first asks whether you trust the folder and whether to allow automatic tasks. Allow them once, and it no longer asks in any folder you trust. In Cursor the trust check is off by default, so the command may run right away.")
	ProjectInstallAsksNot = M(
		"Скрипти встановлення запускаються без запитань. Скриптів самих залежностей purrmit тут не перевіряє.",
		"Install scripts run without asking. purrmit does not check the scripts of the dependencies here.")

	ProjectSignDownloadInstall = M(
		"Коли встановиш залежності, завантажиться скрипт з {address} і одразу запуститься.",
		"When you install the dependencies, a script from {address} is downloaded and run right away.")
	ProjectSignDownloadFolder = M(
		"Коли відкриєш папку у VS Code чи Cursor, завантажиться скрипт з {address} і одразу запуститься.",
		"When you open the folder in VS Code or Cursor, a script from {address} is downloaded and run right away.")
	ProjectSignDownloadHost = M(
		"Перед запуском контейнера на твоєму комп'ютері завантажиться скрипт з {address} і одразу запуститься.",
		"Before the container starts, a script from {address} is downloaded and run right away on your computer.")

	// ProjectBlanks stands in a command in place of a long run of blanks.
	ProjectBlanks = P(Forms{One: "[{n} пробіл]", Few: "[{n} пробіли]", Many: "[{n} пробілів]"}, Forms{One: "[{n} blank]", Other: "[{n} blanks]"})
)

// A program that passes itself off as something else, and a command with its rest out of sight.
var (
	FindDisguisedProgram = M(
		"Запускає як програму файл, який видає себе за {as}: {file}.",
		"Runs as a program a file that passes itself off as {as}: {file}.")
	WhyDisguisedProgram   = M("Чесні проєкти так не роблять.", "Honest projects do not do this.")
	ShortDisguisedProgram = M("запускає файл, який видає себе за інший", "runs a file that passes itself off as another kind")
	DisguisedAs           = map[string]*Msg{
		"font": M("шрифт", "a font"), "picture": M("картинку", "a picture"), "sound": M("звук", "a sound"),
		"video": M("відео", "a video"), "document": M("документ", "a document"),
	}
	FindPaddedCommand = M(
		"У команді довгий ряд пробілів, а за ним продовження, якого не видно в редакторі.",
		"The command holds a long run of blanks, and after it a part that an editor does not show.")
	ShortPaddedCommand = M("частину команди сховано за пробілами", "a part of the command is hidden behind blanks")
)
