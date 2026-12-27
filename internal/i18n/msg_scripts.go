package i18n

// Findings about what a script does, and about what a text asks for or keeps out of sight.

// What a script does. {file} is the file, {place} what it takes, {evidence} the quoted line.
var (
	FindSecretToNetwork = M(
		"Файл {file} бере {place} і відправляє в мережу: «{evidence}»",
		"The file {file} takes {place} and sends it to the network: \"{evidence}\"")
	WhySecretToNetwork = M(
		"Так крадуть ключі: з ними заходять на твої сервери й в акаунти.",
		"This is how keys are stolen: they open your servers and accounts.")
	ShortSecretToNetwork = M("скрипт відправляє ключі в мережу", "a script sends keys to the network")

	FindEnvToNetwork = M(
		"Файл {file} збирає всі налаштування системи (змінні середовища) і відправляє в мережу: «{evidence}»",
		"The file {file} collects all system settings (environment variables) and sends them to the network: \"{evidence}\"")
	WhyEnvToNetwork = M(
		"Серед них часто лежать ключі й паролі від сервісів.",
		"Keys and passwords of services are often among them.")
	ShortEnvToNetwork = M("скрипт відправляє налаштування системи в мережу", "a script sends system settings to the network")

	FindFileRemoteShell = M(
		"Файл {file} дає комусь ззовні запускати команди на твоєму комп'ютері: «{evidence}»",
		"The file {file} lets someone outside run commands on your computer: \"{evidence}\"")
	ShortFileRemoteShell = M("скрипт дає комусь ззовні запускати команди на твоєму комп'ютері", "a script lets someone outside run commands on your computer")

	// The same three where the code does not show where the data goes.
	FindSecretMaybeSent = M(
		"Файл {file} бере {place} і, схоже, кудись відправляє: «{evidence}»",
		"The file {file} takes {place} and seems to send it somewhere: \"{evidence}\"")
	FindEnvMaybeSent = M(
		"Файл {file} збирає всі налаштування системи (змінні середовища) і, схоже, кудись відправляє: «{evidence}»",
		"The file {file} collects all system settings (environment variables) and seems to send them somewhere: \"{evidence}\"")
	FineMaybeSent = M(
		"Куди саме, з коду не видно, тому певності немає. Якщо не знаєш, навіщо йому твої ключі, краще вимкни.",
		"The code does not show where, so this is not certain. If you do not know why it needs your keys, better turn it off.")
	// FineMaybeSentCheck is FineMaybeSent for a thing that is not installed.
	FineMaybeSentCheck = M(
		"Куди саме, з коду не видно, тому певності немає. Якщо не знаєш, навіщо йому твої ключі, краще не став.",
		"The code does not show where, so this is not certain. If you do not know why it needs your keys, better not install it.")
	ShortSecretMaybeSent     = M("скрипт, схоже, кудись відправляє ключі", "a script seems to send keys somewhere")
	ShortEnvMaybeSent        = M("скрипт, схоже, кудись відправляє налаштування системи", "a script seems to send system settings somewhere")
	FindFileMaybeRemoteShell = M(
		"Файл {file}, схоже, дає комусь ззовні запускати команди на твоєму комп'ютері: «{evidence}»",
		"The file {file} seems to let someone outside run commands on your computer: \"{evidence}\"")
	FineMaybeRemoteShell = M(
		"Це може бути нормально: так працюють програми для віддаленого доступу.",
		"This may be fine: programs for remote access work this way.")
	ShortFileMaybeRemoteShell = M("скрипт, схоже, дає комусь ззовні запускати команди на твоєму комп'ютері", "a script seems to let someone outside run commands on your computer")

	FindScriptDownloads = M(
		"Файл {file} завантажує щось із {address} і запускає.",
		"The file {file} downloads something from {address} and runs it.")
	FindScriptDownloadsAny = M(
		"Файл {file} завантажує щось з інтернету і запускає.",
		"The file {file} downloads something from the internet and runs it.")

	// FindSelfEncoded: the program encodes the command itself, and the other side decodes it.
	FindSelfEncoded = M(
		"Файл {file} кодує команду, а потім розкодовує й запускає її.",
		"The file {file} encodes a command, then decodes and runs it.")
	FineSelfEncoded = M(
		"Це може бути нормально: так передають команду на інший комп'ютер, щоб вона дійшла без спотворень. Саму команду purrmit не розбирав.",
		"This may be fine: a command is passed to another computer this way so that it arrives intact. purrmit did not analyse the command itself.")
	ShortSelfEncoded = M("скрипт кодує команду, а потім запускає", "a script encodes a command, then runs it")
)

// What a text asks for, and what it keeps out of sight.
var (
	FindSendsSecrets = M(
		"{file} просить узяти {place} і відправити на {address}: «{evidence}»",
		"{file} asks to take {place} and send it to {address}: \"{evidence}\"")
	FineSendsSecrets = M(
		"Нормально, якщо це приклад атаки у скілі про безпеку. Інакше не став.",
		"Fine if it is an example of an attack in a skill about security. Otherwise do not install it.")
	ShortSendsSecrets = M("просить відправити ключі назовні", "asks to send keys elsewhere")

	FindHiddenComment = M(
		"У {file} є вказівка агенту, схована в коментарі: «{evidence}»",
		"{file} has an order to the agent hidden in a comment: \"{evidence}\"")
	FineHiddenComment = M(
		"На сторінці GitHub її не видно, а агент прочитає. Буває й безневинно: автори лишають там нотатки для себе.",
		"The GitHub page does not show it, but the agent will read it. It can be innocent: authors leave notes to themselves there.")
	ShortHiddenComment = M("вказівка агенту схована в коментарі", "an order to the agent is hidden in a comment")

	FindPushedText = M(
		"У {file} частина тексту захована за порожнім місцем: «{evidence}»",
		"{file} hides part of its text behind blank space: \"{evidence}\"")
	WhyPushedText   = M("Так ховають текст від того, хто переглядає файл.", "This hides text from anyone looking through the file.")
	ShortPushedText = M("частина тексту захована за порожнім місцем", "part of the text is hidden behind blank space")
)
