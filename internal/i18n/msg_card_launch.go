package i18n

// The command lines an answer on a card accepts.
var (
	// CardLaunchNew and CardLaunchNewMany stand above the command lines the person has not answered
	// about yet, CardLaunchSame and CardLaunchSameMany above the ones accepted before, next to them.
	CardLaunchNew      = M("Нова команда запуску:", "New launch command:")
	CardLaunchNewMany  = M("Нові команди запуску:", "New launch commands:")
	CardLaunchSame     = M("Команда запуску, як і була:", "Launch command, as it was:")
	CardLaunchSameMany = M("Команди запуску, як і були:", "Launch commands, as they were:")
	// CardLaunchRead is said when an answer is held back until the command lines it covers have
	// been on screen.
	CardLaunchRead = M(
		"Спершу прочитай усі команди, про які йдеться. Потім натисни ще раз.",
		"Read all the commands this is about first, then press again.")
)
