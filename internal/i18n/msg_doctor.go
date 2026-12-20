package i18n

// `purrmit doctor`: which paths were looked at and what was there.
var (
	DoctorTitle     = M("purrmit doctor", "purrmit doctor")
	DoctorSystem    = M("Версія: {version} · Система: {os}/{arch}", "Version: {version} · System: {os}/{arch}")
	DoctorSystemWSL = M("Версія: {version} · Система: {os}/{arch} · WSL", "Version: {version} · System: {os}/{arch} · WSL")
	DoctorVars      = M("Змінні: {vars}", "Variables: {vars}")
	DoctorVarSet    = M("{name} задано", "{name} set")
	DoctorVarUnset  = M("{name} не задано", "{name} not set")

	// The status of one looked-at path.
	DoctorFound = M("знайдено", "found")
	// DoctorOnPath: one of the app's programs is on PATH.
	DoctorOnPath     = M("на PATH: {program}", "on PATH: {program}")
	DoctorMissing    = M("немає", "missing")
	DoctorUnreadable = M("не читається", "unreadable")
	DoctorBroken     = M("зіпсований", "broken")
	// The numbers stand after a colon so that no word has to agree with them.
	DoctorOtherProjects = M(
		"(інших проєктів у списку застосунку: {projects}, шляхів без файлів: {paths})",
		"(other projects listed by the app: {projects}, paths with no files: {paths})")
	DoctorBrokenAt = M("{path}, рядок {line}", "{path}, line {line}")
)

// One line about the system under the header of `purrmit list` (running inside WSL
// and on Windows).
var (
	ListNoteWSL = M(
		"У WSL застосунки Windows видно через /mnt/c.",
		"In WSL, Windows apps are visible through /mnt/c.")
	ListNoteWindows = M(
		"Застосунки всередині WSL звідси не видно. Запусти purrmit і там.",
		"Apps inside WSL are not visible from here. Run purrmit there too.")
)
