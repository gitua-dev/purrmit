package i18n

// The verdict line of a check, and the packages a plugin starts.
var (
	CheckVerdictBadHiddenCode = M(
		"Не раджу це ставити: всередині схований код.",
		"I would not install this: there is hidden code inside.")
	CheckVerdictUnchecked = M(
		"Поганого не знайшов, але перевірив не все.",
		"I found nothing bad, but I did not check everything.")
	CheckPluginBothApps  = M("{app} і {other}", "{app} and {other}")
	CheckPluginPartOnly  = M("(лише в {app})", "(only in {app})")
	CheckLabelPackages   = M("Пакети", "Packages")
	CheckPluginFilesRead = P(
		Forms{
			One:  "Прочитав {n} файл плагіна і {packages}.",
			Few:  "Прочитав {n} файли плагіна і {packages}.",
			Many: "Прочитав {n} файлів плагіна і {packages}.",
		},
		Forms{One: "Read {n} file of the plugin and {packages}.", Other: "Read {n} files of the plugin and {packages}."})
	CheckFilesOfPackage = P(
		Forms{One: "{n} файл пакета", Few: "{n} файли пакета", Many: "{n} файлів пакета"},
		Forms{One: "{n} file of its package", Other: "{n} files of its package"})
	CheckFilesOfPackages = P(
		Forms{One: "{n} файл {packages} пакетів", Few: "{n} файли {packages} пакетів", Many: "{n} файлів {packages} пакетів"},
		Forms{One: "{n} file of its {packages} packages", Other: "{n} files of its {packages} packages"})
	CheckPartClean = M(
		"{name} з {registry}: прочитав, поганого не знайшов.",
		"{name} from {registry}: read, nothing bad found.")
	CheckPartListsClean = M(
		"У базах шкідливих і вразливих його немає.",
		"It is not in the malware or vulnerability databases.")
	CheckPartListsOff = M(
		"З базами шкідливих не звіряв: онлайн-перевірка вимкнена.",
		"Not compared with the malware databases: the online check is off.")
	CheckPartListsDown = M(
		"З базами шкідливих не звірив: вони не відповіли.",
		"Not compared with the malware databases: they did not answer.")
	CheckPartAbsent = M(
		"{name}: на {registry} такого пакета немає, тож перевірити нічого. Під цією назвою будь-хто може викласти свій код.",
		"{name}: {registry} has no such package, so there is nothing to check. Anyone could publish their own code under this name.")
	CheckPartNoAnswer = M(
		"{name}: {registry} не відповів, тож пакет не перевірено.",
		"{name}: {registry} did not answer, so the package was not checked.")
	CheckPartNoRelease = M(
		"{name}: у команді немає точної версії, тож невідомо, що саме запуститься. Пакет не перевірено.",
		"{name}: the command names no exact version, so what will start is unknown. The package was not checked.")
	CheckPartOtherSource = M(
		"{name}: пакет не з публічного реєстру, тож його не перевірено.",
		"{name}: the package is not from the public registry, so it was not checked.")
	CheckPartLookupsOff = M(
		"{name}: пакет не перевірено, бо онлайн-перевірка вимкнена.",
		"{name}: the package was not checked because the online check is off.")
	CheckPartPastLimit = M(
		"{name}: пакет не перевірено, бо плагін запускає їх забагато.",
		"{name}: the package was not checked because the plugin starts too many of them.")
	CheckDependencies = M(
		"Разом із ним поставляться інші пакети ({n}). Їх я не перевіряв.",
		"It brings other packages with it ({n}). I did not check them.")
)
