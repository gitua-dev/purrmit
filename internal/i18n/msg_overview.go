package i18n

// Strings of the states Overview and a card name: settings that could not be read, a thing that
// is off, reasons the user already answered, a package nobody looked up.

// Settings that could not be read. What they hold is not known, so no count and no sentence says
// "none" for them.
var (
	// ExtensionsUnknown is the count of extensions when the settings that would list them could
	// not be read and nothing else was found.
	ExtensionsUnknown = M("розширення невідомі", "extensions unknown")
	// ExtensionsPart is a count that lacks what could not be read.
	ExtensionsPart = M("{extensions}, список неповний", "{extensions}, list incomplete")
	// HomeListPart opens the verdict line of the computer when not all could be read;
	// HomeReadCalm follows it when nothing bad was found in the rest.
	HomeListPart = M(
		"Не все вдалося прочитати, тож список неповний.",
		"Not everything could be read, so the list is incomplete.")
	HomeReadCalm = M("У прочитаному поганого не знайдено.", "Nothing bad in what was read.")
	// GreetUnread greets when nothing was found because the settings of the one app there is could
	// not be read; GreetUnreadApps does it for several apps, {apps} names the ones whose settings
	// they are.
	GreetUnread = M(
		"Знайдено 1 застосунок, але його налаштування прочитати не вдалося.",
		"Found 1 app, but its settings could not be read.")
	GreetUnreadApps = M(
		"Знайдено {found}, але налаштування {apps} прочитати не вдалося.",
		"Found {found}, but the settings of {apps} could not be read.")
	// GreetFoundPart is GreetFound for a list that lacks what could not be read.
	GreetFoundPart = M("Знайдено {extensions} {apps}, список неповний.", "Found {extensions} {apps}, list incomplete.")
)

// A thing that is off.
var (
	StatusOff = M("Вимкнено", "Off")
	// HomeOffBad counts the things that are off and have a bad finding.
	HomeOffBad = M(
		"Серед вимкнених є погане: {n}. Перш ніж вмикати, глянь у картку.",
		"Bad ones among the turned off: {n}. See the card before turning one on.")
	// The Home...On sentences stand for HomeCalm, HomeLook and the ones of the lookups when
	// something bad is among the turned off: "nothing bad" is then true only of what is on.
	HomeCalmOn = M(
		"Серед увімкнених поганого не знайдено, нового з минулого разу немає.",
		"Nothing bad among the turned on, nothing new since last time.")
	HomeFirstOn = M("Серед увімкнених поганого не знайдено.", "Nothing bad among the turned on.")
	HomeLookOn  = P(
		Forms{
			One:  "Серед увімкнених поганого не знайдено. Є {n} річ, на яку варто глянути.",
			Few:  "Серед увімкнених поганого не знайдено. Є {n} речі, на які варто глянути.",
			Many: "Серед увімкнених поганого не знайдено. Є {n} речей, на які варто глянути.",
		},
		Forms{
			One:   "Nothing bad among the turned on. There is {n} thing worth a look.",
			Other: "Nothing bad among the turned on. There are {n} things worth a look.",
		})
	HomeCalmPendingOn = M(
		"Триває онлайн-перевірка пакетів. Поки що серед увімкнених поганого не знайдено.",
		"Package lookups are in progress. Nothing bad among the turned on so far.")
	HomeCalmIncompleteOn = M(
		"Не всі пакети вдалося перевірити онлайн. Поки що серед увімкнених поганого не знайдено.",
		"Some package lookups could not finish. Nothing bad among the turned on so far.")
	HomeReadCalmOn = M(
		"У прочитаному серед увімкнених поганого не знайдено.",
		"Nothing bad among the turned on in what was read.")
	// HomeRestOff is HomeRest when something is off, so that the counts add up to the header.
	HomeRestOff = M("Решта {n} у порядку, вимкнено {off}.", "Also fine: {n}. Off: {off}.")
	// VerdictOKButOff is VerdictOK of an app with something bad among what is off in it.
	VerdictOKButOff = M("у порядку, крім вимкненого", "fine, except what is off")
	// StateOffBad is the end of the row of a thing that is off and has a bad finding. The finding
	// goes first: a narrow row is cut at its end.
	StateOffBad = M("є погане, {state}", "something bad in it, {state}")
	HelpOff     = M("зараз не працює; що в ньому знайдено, видно в картці", "not working now; its card shows what was found in it")
	// AppWithState marks one app of several where the thing is off.
	AppWithState = M("{app} ({state})", "{app} ({state})")
)

// CardConfirmedKnown stands over the reasons the user answered with "it is mine".
var CardConfirmedKnown = M("Підтверджено {date}. Про це вже відомо:", "Confirmed {date}. Already known:")

// The notes of a package the online check does not ask about, whether it is on or off.
var (
	NoteNoExactVersion = M(
		"Пакет не звірено з базами шкідливих пакетів: у команді запуску немає точної версії.",
		"The package was not checked against malware databases: the launch command names no exact version.")
	NoteOtherRegistry = M(
		"Пакет не звірено з базами шкідливих пакетів: він не з публічного реєстру.",
		"The package was not checked against malware databases: it is not from the public registry.")
	// NoteLaunchNotRead: the launch has a part purrmit does not read, so which package it starts
	// is not certain even when it names a version.
	NoteLaunchNotRead = M(
		"Пакет не звірено з базами шкідливих пакетів: не вдалося розібрати команду запуску.",
		"The package was not checked against malware databases: the launch command could not be read.")
)
