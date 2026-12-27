package i18n

// What an install is doing while the user waits: a scan of a computer with a lot of skills takes
// seconds.
var (
	// InstallReading: the computer is scanned before step 2 opens and before the first write.
	InstallReading = M("Повторне читання налаштувань застосунків…", "Reading the apps' settings again…")
	// InstallWritingTo: the plans are being written; {app} is one app or several.
	InstallWritingTo = M("Запис у {app}…", "Writing to {app}…")
	// InstallChecking: the scan after the writes.
	InstallChecking = M("Записано. Перевірка результату…", "Written. Checking the result…")
)
