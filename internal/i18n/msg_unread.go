package i18n

// What purrmit did not read: the findings, the line that names it on a check and a card, and
// the row of a skill whose files were not all read.

// The findings.
var (
	// FindProgramNotRead: {file} names up to three of them; a folder ends in "/" and holds one.
	FindProgramNotRead = M(
		"Скрипти або програми, яких я не прочитав: {file}. Що вони роблять, невідомо, а агент може їх запустити.",
		"Scripts or programs I did not read: {file}. What they do is unknown, and the agent can run them.")
	ShortProgramNotRead = M("має скрипти, яких не прочитано", "has scripts that were not read")
	// FindHiddenName: {name} shows each hidden character as <U+XXXX>.
	FindHiddenName = M(
		"Назва файлу має невидимі або керівні символи: «{name}». Так назву роблять, щоб щось сховати, тож цей файл я не читав.",
		"A file name has invisible or control characters: \"{name}\". Names are made like that to hide something, so I did not read this file.")
	ShortHiddenName = M("назва файлу ховає символи", "a file name hides characters")
	// FindReadCut: {file} names up to three files read only to a limit or left past it.
	FindReadCut = M(
		"Я дочитав лише до ліміту: {file}. Що далі, невідомо, тож перевірка неповна.",
		"I stopped reading at a limit: {file}. What lies past it is unknown, so the check is not complete.")
	// FindReadCutNoFile: the reading stopped at a limit with no file to name.
	FindReadCutNoFile = M(
		"Я дочитав лише до ліміту. Що далі, невідомо, тож перевірка неповна.",
		"I stopped reading at a limit. What lies past it is unknown, so the check is not complete.")
	ShortReadCut = M("прочитано лише до ліміту", "read only up to a limit")
	// FindInstructionsNotRead: {file} names up to three Markdown files of a skill.
	FindInstructionsNotRead = M(
		"Інструкції, яких я не прочитав: {file}. Агент їх читає, а що в них написано, невідомо.",
		"Instructions I did not read: {file}. The agent reads them, and what they say is unknown.")
	ShortInstructionsNotRead = M("має інструкції, яких не прочитано", "has instructions that were not read")
	// FindFileNotRead: {file} names up to three files or folders.
	FindFileNotRead = M(
		"Файли, яких я не прочитав: {file}. Що в них, невідомо, а агент може їх відкрити.",
		"Files I did not read: {file}. What they hold is unknown, and the agent can open them.")
	ShortFileNotRead = M("має файли, яких не прочитано", "has files that were not read")
)

// The row of a check whose reading was incomplete and found nothing in what it read.
var CheckInsideCleanRead = M(
	"у прочитаному прихованого тексту й дивних команд немає",
	"no hidden text, no strange commands in what I read")

// The line that names what was not read, on a check and a card. {names} are up to three.
var (
	NotRead = P(
		Forms{One: "Не прочитав: {n} файл ({names}).", Few: "Не прочитав: {n} файли ({names}).", Many: "Не прочитав: {n} файлів ({names})."},
		Forms{One: "Not read: {n} file ({names}).", Other: "Not read: {n} files ({names})."})
	// NotReadMore: counting stopped, or the reading stopped before it could see the rest.
	NotReadMore = P(
		Forms{One: "Не прочитав: понад {n} файл ({names}).", Few: "Не прочитав: понад {n} файли ({names}).", Many: "Не прочитав: понад {n} файлів ({names})."},
		Forms{One: "Not read: more than {n} file ({names}).", Other: "Not read: more than {n} files ({names})."})
	// NotReadNamesMore follows the three names shown when there are more.
	NotReadNamesMore = M("{names}, …", "{names}, …")
)

// The row of a skill whose files were not all read: never "лише текст".
var (
	RowSkillUnread = P(
		Forms{
			One:  "текст і {n} файл, якого я не прочитав",
			Few:  "текст і {n} файли, яких я не прочитав",
			Many: "текст і {n} файлів, яких я не прочитав",
		},
		Forms{One: "text and {n} file I did not read", Other: "text and {n} files I did not read"})
	RowSkillUnreadMore = M("текст і файли, яких я не прочитав", "text and files I did not read")
	// RowSkillNotAllRead follows the words of a skill with scripts.
	RowSkillNotAllRead = M("{text}, прочитано не все", "{text}, not all read")
)
