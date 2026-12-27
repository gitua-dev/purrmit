package i18n

// What purrmit did not reach of a plugin, a folder or a list of skills: never "none".

// The finding of a plugin whose parts were not all read.
var (
	FindPartsNotRead = M(
		"Не всі частини плагіна вдалося прочитати: скіли, команди, агентів, хуки й сервери. Що він приносить, невідомо.",
		"Not all parts of the plugin could be read: skills, commands, agents, hooks and servers. What it brings is unknown.")
	ShortPartsNotRead = M("частини плагіна прочитано не всі", "not all plugin parts were read")
)

// CheckSearchCut follows the words of a folder whose search stopped at the limit of a check.
var CheckSearchCut = P(
	Forms{
		One:  "purrmit шукав лише до ліміту в {n} файл, тож у папці може бути ще щось.",
		Few:  "purrmit шукав лише до ліміту в {n} файли, тож у папці може бути ще щось.",
		Many: "purrmit шукав лише до ліміту в {n} файлів, тож у папці може бути ще щось.",
	},
	Forms{
		One:   "purrmit searched only up to a limit of {n} file, so the folder may hold more.",
		Other: "purrmit searched only up to a limit of {n} files, so the folder may hold more.",
	})

// A folder of skills that holds more skills than purrmit lists.
var (
	SkillsCut = P(
		Forms{
			One:  "{app}: у папці скілів понад {n} скіл, прочитано лише перші {n}. Решту не перевірено.",
			Few:  "{app}: у папці скілів понад {n} скіли, прочитано лише перші {n}. Решту не перевірено.",
			Many: "{app}: у папці скілів понад {n} скілів, прочитано лише перші {n}. Решту не перевірено.",
		},
		Forms{
			One:   "{app}: the skills folder holds more than {n} skill; only the first {n} were read. The rest were not checked.",
			Other: "{app}: the skills folder holds more than {n} skills; only the first {n} were read. The rest were not checked.",
		})
	ShortSkillsCut = M("скіли прочитано не всі", "not all skills were read")
)
