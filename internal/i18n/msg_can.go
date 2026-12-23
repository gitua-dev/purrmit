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
	CanSkillNothing = M("Скриптів, команд і посилань у ньому не знайшов.", "I found no scripts, commands or links in it.")
	CanSkillStill   = M(
		"Але агент зробить те, що написано в тексті: може читати файли, запускати команди й ходити в інтернет. Дозволи в нього свої.",
		"But the agent does what the text says: it can read files, run commands and go online, with its own permissions.")
	// CanSkillDoes is CanSkillStill where no "found nothing" stands before it.
	CanSkillDoes = M(
		"Агент зробить те, що написано в тексті: може читати файли, запускати команди й ходити в інтернет. Дозволи в нього свої.",
		"The agent does what the text says: it can read files, run commands and go online, with its own permissions.")
	// CanSkillCommands: the text holds command lines (a shell block), not scripts of its own.
	CanSkillCommands = M("У тексті є команди, які агент може виконати.", "The text holds commands the agent can run.")
	CanSkillNoLinks  = M(
		"Посилань в інтернет не знайшов, але скрипт може виходити в мережу й без них.",
		"I found no internet links, but a script can go online without them.")
	CanSkillMentions = M("Згадує місця, де лежать ключі: {detail}.", "It mentions places where keys are kept: {detail}.")
	CanSecretsAllEnv = M(
		"Отримує всі змінні середовища, разом із ключами в них.",
		"It gets all environment variables, keys in them included.")
	// A server elsewhere: the app sends it what the agent asks.
	CanSends         = M("{app} надсилає запити агента на {host}.", "{app} sends the agent's requests to {host}.")
	CanRemoteNoFiles = M(
		"Сам файлів на комп'ютері не відкриває, але отримує все, що передасть йому агент.",
		"It opens no files on your computer by itself, but it gets everything the agent sends it.")
	CanReferenceCalmer = M(
		"У довіднику purrmit цей сервер спокійніший, ніж його файли: дивись знахідки вище.",
		"purrmit's reference describes a calmer server than these files: see the findings above.")
	CardRemoteSends = M("Надсилає", "Sends")
	CardArchived    = M("Цей сервер більше не розвивають.", "The server is no longer maintained.")
)
