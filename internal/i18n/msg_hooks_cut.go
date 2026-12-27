package i18n

// A hooks file that holds more hooks than purrmit lists.
var (
	HooksCut = P(
		Forms{
			One:  "{app}: у файлі хуків понад {n} хук, прочитано лише перші {n}. Решту не перевірено.",
			Few:  "{app}: у файлі хуків понад {n} хуки, прочитано лише перші {n}. Решту не перевірено.",
			Many: "{app}: у файлі хуків понад {n} хуків, прочитано лише перші {n}. Решту не перевірено.",
		},
		Forms{
			One:   "{app}: the hooks file holds more than {n} hook; only the first {n} were read. The rest were not checked.",
			Other: "{app}: the hooks file holds more than {n} hooks; only the first {n} were read. The rest were not checked.",
		})
	ShortHooksCut = M("хуки прочитано не всі", "not all hooks were read")
)
