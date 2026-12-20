package i18n

// What purrmit did not reach of a plugin, a folder or a list of skills: never "none".

// The finding of a plugin whose parts were not all read.
var (
	FindPartsNotRead = M(
		"Не всі частини плагіна вдалося прочитати: скіли, команди, агентів, хуки й сервери. Що він приносить, невідомо.",
		"I could not read all parts of the plugin: skills, commands, agents, hooks and servers. What it brings is unknown.")
	ShortPartsNotRead = M("частини плагіна прочитано не всі", "not all plugin parts were read")
)

// CheckSearchCut follows the words of a folder whose search stopped at the limit of a check.
var CheckSearchCut = P(
	Forms{
		One:  "Я шукав лише до ліміту в {n} файл, тож у папці може бути ще щось.",
		Few:  "Я шукав лише до ліміту в {n} файли, тож у папці може бути ще щось.",
		Many: "Я шукав лише до ліміту в {n} файлів, тож у папці може бути ще щось.",
	},
	Forms{
		One:   "I searched only up to a limit of {n} file, so the folder may hold more.",
		Other: "I searched only up to a limit of {n} files, so the folder may hold more.",
	})

// A folder of skills that holds more skills than purrmit lists.
var (
	SkillsCut = P(
		Forms{
			One:  "{app}: у папці скілів понад {n} скіл, я прочитав лише перші {n}. Решту не перевірено.",
			Few:  "{app}: у папці скілів понад {n} скіли, я прочитав лише перші {n}. Решту не перевірено.",
			Many: "{app}: у папці скілів понад {n} скілів, я прочитав лише перші {n}. Решту не перевірено.",
		},
		Forms{
			One:   "{app}: the skills folder holds more than {n} skill; I read only the first {n}. The rest were not checked.",
			Other: "{app}: the skills folder holds more than {n} skills; I read only the first {n}. The rest were not checked.",
		})
	ShortSkillsCut = M("скіли прочитано не всі", "not all skills were read")
)
