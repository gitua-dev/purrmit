package i18n

// "What it can do" says what was seen, not what cannot happen.
var (
	// A skill is text the agent follows; what the files hold is said, what they lack is not
	// a promise.
	CanSkill        = M("Це скіл: текстова інструкція для агента.", "This is a skill: text instructions for the agent.")
	CanSkillScripts = P(
		Forms{
			One:  "Це скіл: текстова інструкція для агента і {n} скрипт ({names}), який агент може запустити.",
			Few:  "Це скіл: текстова інструкція для агента і {n} скрипти ({names}), які агент може запустити.",
			Many: "Це скіл: текстова інструкція для агента і {n} скриптів ({names}), які агент може запустити.",
		},
		Forms{
			One:   "This is a skill: text instructions for the agent and {n} script ({names}) the agent can run.",
			Other: "This is a skill: text instructions for the agent and {n} scripts ({names}) the agent can run.",
		})
	CanSkillNothing = M(
		"Скриптів, команд і посилань у ньому немає: це лише текст для агента.",
		"It has no scripts, commands or links: it is only text for the agent.")
	// CanSkillText closes the lines of every skill: the text itself is not judged.
	CanSkillText = M(
		"Чи чесний сам текст, purrmit не оцінює: агент робить те, що в ньому написано.",
		"purrmit does not judge whether the text itself is honest: the agent does what it says.")
	// CanSkillCommands: the text holds command lines (a shell block), not scripts of its own.
	CanSkillCommands = M("У тексті є команди, які агент може виконати.", "The text holds commands the agent can run.")
	CanSkillNoLinks  = M(
		"Посилань в інтернет не знайдено, але скрипт може виходити в мережу й без них.",
		"No internet links found, but a script can go online without them.")
	CanSkillMentions = M("Згадує місця, де лежать ключі: {detail}.", "It mentions places where keys are kept: {detail}.")
	CanSecretsAllEnv = M(
		"Отримує всі налаштування системи (змінні середовища) разом із ключами в них.",
		"It gets all system settings (environment variables), keys in them included.")
	// A server elsewhere: the app sends it what the agent asks.
	CanSends         = M("{app} надсилає запити агента на {host}.", "{app} sends the agent's requests to {host}.")
	CanRemoteNoFiles = M(
		"Сам файлів на комп'ютері не відкриває, але отримує все, що передасть йому агент.",
		"It opens no files on your computer by itself, but it gets everything the agent sends it.")
	CanReferenceCalmer = M(
		"Файли цього сервера роблять більше, ніж сказано в довіднику purrmit: дивись знахідки вище.",
		"The server's files do more than purrmit's reference says: see the findings above.")
	CardRemoteSends = M("Надсилає", "Sends")
	CardArchived    = M("Цей сервер більше не розвивають.", "The server is no longer maintained.")
)
