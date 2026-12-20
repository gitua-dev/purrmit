package i18n

// The command lines an answer on a card accepts.
var (
	// CardLaunchNew marks the command line of a record the person has not answered about yet.
	CardLaunchNew = M("нове", "new")
	// CardLaunchRead is said when an answer is held back until the command lines it covers have
	// been on screen.
	CardLaunchRead = M(
		"Спершу прочитай команди, які охоплює ця відповідь. Потім відповідай ще раз.",
		"Read the commands this answer covers first, then answer again.")
)
