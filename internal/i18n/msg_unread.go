package i18n

// What purrmit did not read: the findings, the line that names it on a check and a card, and
// the row of a skill whose files were not all read.

// The labels of the rows of a check.
var (
	// CheckLabelUnchecked holds everything that was not checked.
	CheckLabelUnchecked = M("Перевірено не все", "Not all checked")
	// CheckLabelHiddenCode is a finding about code hidden in a file.
	CheckLabelHiddenCode = M("Схований код", "Hidden code")
)

// Folders of dependencies: {dir} names up to three, without the slash.
var (
	FindSearched = M(
		"У {dir} (сторонні бібліотеки) перевірено лише, чи немає навмисно замаскованого коду. Його не знайдено.",
		"In {dir} (third-party libraries) purrmit only checked for code disguised on purpose. None was found.")
	// FindNoCode: nothing in the folder is code, so nothing in it was searched.
	FindNoCode = M(
		"{dir} (сторонні бібліотеки) пропущено: коду там не видно.",
		"{dir} (third-party libraries) skipped: no code seen in it.")
	// FindSearchedRest: hidden code was found in the folder and is a finding of its own.
	FindSearchedRest = M(
		"У решті {dir} (сторонні бібліотеки) purrmit шукав лише схований код, іншого не перевіряв.",
		"In the rest of {dir} (third-party libraries) purrmit looked only for hidden code and checked nothing else.")
	// FindSearchedCompiled and FindSearchedCompiledRest: a folder of compiled Python files.
	FindSearchedCompiled = M(
		"У {dir} лежать скомпільовані файли Python, повністю прочитати їх purrmit не вміє. Він шукав лише навмисно схований код і не знайшов.",
		"{dir} holds compiled Python files, and purrmit cannot read them in full. It only looked for code hidden on purpose and found none.")
	FindSearchedCompiledRest = M(
		"У решті {dir} (скомпільовані файли Python) purrmit шукав лише схований код, іншого не перевіряв.",
		"In the rest of {dir} (compiled Python files) purrmit looked only for hidden code and checked nothing else.")
	FindSearchedCut = M(
		"Папка {dir} завелика: схований код purrmit шукав лише в частині файлів. Що в решті, невідомо.",
		"The folder {dir} is too large: purrmit looked for hidden code in only some of its files. The rest is unknown.")
	FindSearchedCutMany = M(
		"Папки {dir} завеликі: схований код purrmit шукав лише в частині файлів. Що в решті, невідомо.",
		"The folders {dir} are too large: purrmit looked for hidden code in only some of their files. The rest is unknown.")
	// FindSearchedPart: no limit was reached; some files could not be opened, or lead elsewhere.
	FindSearchedPart = M(
		"У {dir} схований код purrmit шукав лише в частині файлів. Що в решті, невідомо.",
		"In {dir} purrmit looked for hidden code in only some of the files. The rest is unknown.")
	ShortSearched = M("частину файлів перевірено лише поверхово", "some of its files got only a quick check")
)

// Files read or searched in part, and what could not be opened. {file} is one, or names up to
// three where the text says so.
var (
	FindTooBig = M(
		"{file} завеликий: прочитано лише початок. Якщо далі є щось погане, purrmit цього не помітить.",
		"{file} is too large: only the beginning was read. If there is something bad further on, purrmit will not notice.")
	FindTooBigMany = M(
		"Завеликі файли, прочитано лише початок: {file}. Якщо далі в них є щось погане, purrmit цього не помітить.",
		"These files are too large, only the beginning was read: {file}. If there is something bad further on in them, purrmit will not notice.")
	FindProgram = M(
		"{file}: це програма, а не текст. purrmit шукав у ній лише команди. Що вона робить, невідомо.",
		"{file} is a program, not text. purrmit searched it only for commands; what it does is unknown.")
	FindProgramMany = M(
		"{file}: це програми, а не текст. purrmit шукав у них лише команди. Що вони роблять, невідомо.",
		"{file} are programs, not text. purrmit searched them only for commands; what they do is unknown.")
	// FindProgramCut: only the first part of the program was searched.
	FindProgramCut = M(
		"{file}: це програма, а не текст. purrmit шукав лише команди й лише на початку файлу. Що вона робить, невідомо.",
		"{file} is a program, not text. purrmit searched only its beginning, and only for commands; what it does is unknown.")
	FindProgramCutMany = M(
		"{file}: це програми, а не текст. purrmit шукав лише команди й лише на початку файлів. Що вони роблять, невідомо.",
		"{file} are programs, not text. purrmit searched only their beginning, and only for commands; what they do is unknown.")
	ShortProgram = M("має програму, якої не прочитати", "has a program that cannot be read")
	// FindFailed: {file} names up to three files or folders.
	FindFailed = M(
		"Не вдалося відкрити {file}, можливо, бракує прав. Що там, невідомо.",
		"Could not open {file}, permission may be missing. What is there is unknown.")
	ShortFailed = M("має файли, яких не вдалося відкрити", "has files that could not be opened")
	// FindStopped: {file} is the first entry past the limit.
	FindStopped = M(
		"Файлів забагато, читання зупинилось на {file}. Що далі, невідомо.",
		"Too many files, reading stopped at {file}. What comes after is unknown.")
	// FindHiddenNameOnly: {name} shows each hidden character as <U+XXXX>; the file is no less read.
	FindHiddenNameOnly = M(
		"Назва файлу має невидимі або керівні символи: «{name}». Так роблять, щоб щось сховати.",
		"A file name has invisible or control characters: \"{name}\". This is done to hide something.")
)

// CheckNothingUnread: {file} would make the place a skill or a server.
var CheckNothingUnread = M(
	"Тут є {file}, але прочитати його не вдалося, тож перевірити нічого. Не став це, поки не знаєш, що там.",
	"There is a {file} here, but it could not be read, so there is nothing to check. Do not install this until you know what it holds.")

// InstallUnread: {files} are the files of a skill that were not read and are written with it.
var InstallUnread = M(
	"Разом зі скілом буде поставлено й непрочитане: {files}.",
	"Files that were not read will be installed too: {files}.")

// WhyEncodedFile follows the finding of a file that decodes hidden code and runs it.
var WhyEncodedFile = M(
	"Так роблять, коли не хочуть, щоб код прочитали.",
	"This is done when someone does not want the code to be read.")

// The findings.
var (
	// FindProgramNotRead: {file} names up to three of them; a folder ends in "/" and holds one.
	FindProgramNotRead = M(
		"Непрочитані скрипти або програми: {file}. Що вони роблять, невідомо, а агент може їх запустити.",
		"Scripts or programs that were not read: {file}. What they do is unknown, and the agent can run them.")
	ShortProgramNotRead = M("має скрипти, яких не прочитано", "has scripts that were not read")
	// FindHiddenName: {name} shows each hidden character as <U+XXXX>.
	FindHiddenName = M(
		"Назва файлу має невидимі або керівні символи: «{name}». Так назву роблять, щоб щось сховати, тож цей файл не прочитано.",
		"A file name has invisible or control characters: \"{name}\". Names are made like that to hide something, so this file was not read.")
	ShortHiddenName = M("у назві файлу є невидимі символи", "a file name has invisible characters")
	// FindReadCutNoFile: the reading stopped at a limit with no file to name.
	FindReadCutNoFile = M(
		"Прочитано лише до ліміту. Що далі, невідомо, тож перевірка неповна.",
		"Reading stopped at a limit. What lies past it is unknown, so the check is not complete.")
	ShortReadCut = M("прочитано лише до ліміту", "read only up to a limit")
	// FindInstructionsNotRead: {file} names up to three Markdown files of a skill.
	FindInstructionsNotRead = M(
		"Непрочитані інструкції: {file}. Агент їх читає, а що в них написано, невідомо.",
		"Instructions that were not read: {file}. The agent reads them, and what they say is unknown.")
	ShortInstructionsNotRead = M("має інструкції, яких не прочитано", "has instructions that were not read")
	// FindFileNotRead: {file} names up to three files or folders.
	FindFileNotRead = M(
		"Непрочитані файли: {file}. Що в них, невідомо, а агент може їх відкрити.",
		"Files that were not read: {file}. What they hold is unknown, and the agent can open them.")
	ShortFileNotRead = M("має файли, яких не прочитано", "has files that were not read")
)

// The row of a check whose reading was incomplete and found nothing in what it read.
var CheckInsideCleanRead = M(
	"у прочитаному прихованого тексту й дивних команд не знайдено",
	"no hidden text or strange commands found in what was read")

// The line that names what was not read, on a check and a card. {names} are up to three.
var (
	// NotReadPart: files whose first part was read.
	NotReadPart = M("Прочитано не до кінця: {names}.", "Read only in part: {names}.")
	// NotReadSearched and NotReadSearchedCut: folders of dependencies.
	NotReadSearched    = M("У {names} purrmit шукав лише схований код.", "In {names} purrmit looked only for hidden code.")
	NotReadSearchedCut = M(
		"У {names} purrmit шукав лише схований код, і то в частині файлів.",
		"In {names} purrmit looked only for hidden code, and only in some of the files.")
	// NotReadNames: a folder that could not be opened is among them, so there is no number.
	NotReadNames = M("Не прочитано: {names}.", "Not read: {names}.")
	NotRead      = P(
		Forms{One: "Не прочитано: {n} файл ({names}).", Few: "Не прочитано: {n} файли ({names}).", Many: "Не прочитано: {n} файлів ({names})."},
		Forms{One: "Not read: {n} file ({names}).", Other: "Not read: {n} files ({names})."})
	// NotReadMore: counting stopped, or the reading stopped before it could see the rest.
	NotReadMore = P(
		Forms{One: "Не прочитано: понад {n} файл ({names}).", Few: "Не прочитано: понад {n} файли ({names}).", Many: "Не прочитано: понад {n} файлів ({names})."},
		Forms{One: "Not read: more than {n} file ({names}).", Other: "Not read: more than {n} files ({names})."})
	// NotReadNamesMore follows the three names shown when there are more.
	NotReadNamesMore = M("{names}, …", "{names}, …")
)

// The row of a skill whose files were not all read: never "лише текст".
var (
	RowSkillUnread = P(
		Forms{
			One:  "текст і {n} непрочитаний файл",
			Few:  "текст і {n} непрочитані файли",
			Many: "текст і {n} непрочитаних файлів",
		},
		Forms{One: "text and {n} unread file", Other: "text and {n} unread files"})
	RowSkillUnreadMore = M("текст і непрочитані файли", "text and unread files")
	// RowSkillTextInPart: every file was opened, some were read only in part.
	RowSkillTextInPart = M("текст, прочитано не все", "text, not all read")
	// RowSkillNotAllRead follows the words of a skill with scripts.
	RowSkillNotAllRead = M("{text}, прочитано не все", "{text}, not all read")
)
