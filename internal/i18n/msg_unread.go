package i18n

// What purrmit did not read: the findings, the line that names it on a check and a card, and
// the row of a skill whose files were not all read.

// The labels of the rows of a check.
var (
	// CheckLabelUnchecked holds everything that was not checked.
	CheckLabelUnchecked = M("Перевірив не все", "Not all checked")
	// CheckLabelHiddenCode is a finding about code hidden in a file.
	CheckLabelHiddenCode = M("Схований код", "Hidden code")
)

// Folders of dependencies: {dir} names up to three, without the slash.
var (
	FindSearched = M(
		"У {dir} (сторонні бібліотеки) перевірив лише, чи немає навмисно замаскованого коду. Не знайшов.",
		"In {dir} (third-party libraries) I only checked for code disguised on purpose. I found none.")
	// FindNoCode: nothing in the folder is code, so nothing in it was searched.
	FindNoCode = M(
		"{dir} (сторонні бібліотеки) пропустив: коду там не побачив.",
		"I skipped {dir} (third-party libraries): I saw no code in it.")
	// FindSearchedRest: hidden code was found in the folder and is a finding of its own.
	FindSearchedRest = M(
		"У решті {dir} (сторонні бібліотеки) шукав лише схований код, іншого не перевіряв.",
		"In the rest of {dir} (third-party libraries) I looked only for hidden code and checked nothing else.")
	// FindSearchedCompiled and FindSearchedCompiledRest: a folder of compiled Python files.
	FindSearchedCompiled = M(
		"У {dir} лежать скомпільовані файли Python, повністю прочитати їх я не вмію. Шукав лише навмисно схований код і не знайшов.",
		"{dir} holds compiled Python files, and I cannot read them in full. I only looked for code hidden on purpose and found none.")
	FindSearchedCompiledRest = M(
		"У решті {dir} (скомпільовані файли Python) шукав лише схований код, іншого не перевіряв.",
		"In the rest of {dir} (compiled Python files) I looked only for hidden code and checked nothing else.")
	FindSearchedCut = M(
		"Папка {dir} завелика: схований код шукав лише в частині файлів. Що в решті, невідомо.",
		"The folder {dir} is too large: I looked for hidden code in only some of its files. The rest is unknown.")
	FindSearchedCutMany = M(
		"Папки {dir} завеликі: схований код шукав лише в частині файлів. Що в решті, невідомо.",
		"The folders {dir} are too large: I looked for hidden code in only some of their files. The rest is unknown.")
	// FindSearchedPart: no limit was reached; some files could not be opened, or lead elsewhere.
	FindSearchedPart = M(
		"У {dir} схований код шукав лише в частині файлів. Що в решті, невідомо.",
		"In {dir} I looked for hidden code in only some of the files. The rest is unknown.")
	ShortSearched = M("частину файлів перевірив лише поверхово", "some of its files got only a quick check")
)

// Files read or searched in part, and what could not be opened. {file} is one, or names up to
// three where the text says so.
var (
	FindTooBig = M(
		"{file} завеликий: прочитав лише початок, а решту не бачив. Якщо там є щось погане, я цього не помічу.",
		"{file} is too large: I read only the beginning and did not see the rest. If there is something bad in it, I will not notice.")
	FindTooBigMany = M(
		"Завеликі файли, прочитав лише початок, а решту не бачив: {file}. Якщо там є щось погане, я цього не помічу.",
		"Files that are too large, I read only the beginning and did not see the rest: {file}. If there is something bad in them, I will not notice.")
	FindProgram = M(
		"{file}: це програма, а не текст. Шукав у ній лише команди, що вона робить, невідомо.",
		"{file} is a program, not text. I searched it only for commands; what it does is unknown.")
	FindProgramMany = M(
		"{file}: це програми, а не текст. Шукав у них лише команди, що вони роблять, невідомо.",
		"{file} are programs, not text. I searched them only for commands; what they do is unknown.")
	// FindProgramCut: only the first part of the program was searched.
	FindProgramCut = M(
		"{file}: це програма, а не текст. Шукав лише команди й лише на початку файлу, що вона робить, невідомо.",
		"{file} is a program, not text. I searched only its beginning, and only for commands; what it does is unknown.")
	FindProgramCutMany = M(
		"{file}: це програми, а не текст. Шукав лише команди й лише на початку файлів, що вони роблять, невідомо.",
		"{file} are programs, not text. I searched only their beginning, and only for commands; what they do is unknown.")
	ShortProgram = M("має програму, якої не прочитати", "has a program that cannot be read")
	// FindFailed: {file} names up to three files or folders.
	FindFailed = M(
		"Не зміг відкрити {file}, можливо, бракує прав. Що там, невідомо.",
		"I could not open {file}, permission may be missing. What is there is unknown.")
	ShortFailed = M("має файли, яких не вдалося відкрити", "has files that could not be opened")
	// FindStopped: {file} is the first entry past the limit.
	FindStopped = M(
		"Файлів забагато, зупинився на {file}. Що далі, невідомо.",
		"Too many files, I stopped at {file}. What comes after is unknown.")
	// FindHiddenNameOnly: {name} shows each hidden character as <U+XXXX>; the file is no less read.
	FindHiddenNameOnly = M(
		"Назва файлу має невидимі або керівні символи: «{name}». Так роблять, щоб щось сховати.",
		"A file name has invisible or control characters: \"{name}\". This is done to hide something.")
)

// CheckNothingUnread: {file} would make the place a skill or a server.
var CheckNothingUnread = M(
	"Тут є {file}, але прочитати його не вдалося, тож перевірити нічого. Не став це, поки не знаєш, що там.",
	"There is a {file} here, but I could not read it, so there is nothing to check. Do not install this until you know what it holds.")

// InstallUnread: {files} are the files of a skill that were not read and are written with it.
var InstallUnread = M(
	"Разом зі скілом буде поставлено й непрочитане: {files}.",
	"Files I did not read will be installed too: {files}.")

// WhyEncodedFile follows the finding of a file that decodes hidden code and runs it.
var WhyEncodedFile = M(
	"Так роблять, коли не хочуть, щоб код прочитали.",
	"This is done when someone does not want the code to be read.")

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
	// NotReadPart: files whose first part was read.
	NotReadPart = M("Прочитав не до кінця: {names}.", "Read only in part: {names}.")
	// NotReadSearched and NotReadSearchedCut: folders of dependencies.
	NotReadSearched    = M("У {names} шукав лише схований код.", "In {names} I looked only for hidden code.")
	NotReadSearchedCut = M(
		"У {names} шукав лише схований код, і то в частині файлів.",
		"In {names} I looked only for hidden code, and only in some of the files.")
	// NotReadNames: a folder that could not be opened is among them, so there is no number.
	NotReadNames = M("Не прочитав: {names}.", "Not read: {names}.")
	NotRead      = P(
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
	// RowSkillTextInPart: every file was opened, some were read only in part.
	RowSkillTextInPart = M("текст, прочитано не все", "text, not all read")
	// RowSkillNotAllRead follows the words of a skill with scripts.
	RowSkillNotAllRead = M("{text}, прочитано не все", "{text}, not all read")
)
