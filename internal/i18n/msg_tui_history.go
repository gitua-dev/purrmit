package i18n

// History of changes.
var (
	HistoryOff      = M("вимкнено {name} у {app}", "turned off {name} in {app}")
	HistoryOn       = M("увімкнено {name} у {app}", "turned on {name} in {app}")
	HistoryRemoved  = M("прибрано {name} з {app}", "removed {name} from {app}")
	HistoryNarrowed = M("звужено {name} у {app}", "narrowed {name} in {app}")
	// HistoryNarrowedTo names the folder too, so several narrowings differ.
	HistoryNarrowedTo = M("{name}: доступ у {app} звужено до {folder}", "{name}: access in {app} narrowed to {folder}")
	HistoryRestore    = M("Повернути", "Restore")
	HistoryUndone     = M("повернуто {when}", "restored {when}")
	HistoryCopies     = M(
		"Копія вимкненого зберігається, поки воно вимкнене. Інші копії purrmit тримає 30 днів. У копіях можуть бути ключі.",
		"A copy of what is turned off is kept while it is off. purrmit keeps other copies for 30 days. Copies may hold keys.")
	HistoryEmpty     = M("Змін ще не було.", "No changes yet.")
	HistoryReadError = M("Не вдалося прочитати історію змін. Файл не змінено.", "Could not read the history of changes. The file was left unchanged.")
	HistoryRestored  = M("Повернуто.", "Restored.")
	// HistoryAlreadyGone and HistoryAlreadyBack: «Повернути» found nothing to change, what the
	// change did is gone already; the row is marked undone.
	HistoryAlreadyGone = M("Вже прибрано.", "Already removed.")
	HistoryAlreadyBack = M("Зараз усе як до зміни.", "It is already as it was before the change.")
	HistoryConflict    = M("{name} з того часу змінився. Замінити його збереженою копією?", "{name} has changed since then. Replace it with the saved copy?")
	HistoryReplace     = M("Замінити", "Replace")
	// HistoryOwnChange and HistoryPutBack: the undo of a switch or of a narrowing whose entry
	// changed since writes back only what purrmit had written.
	HistoryOwnChange = M("{name} з того часу змінився. Повернути лише те, що змінив purrmit?", "{name} has changed since then. Put back only what purrmit changed?")
	HistoryPutBack   = M("Повернути", "Put back")
	HistoryBlocked   = M("Уже є новий {name}. Прибери його, щоб повернути попередній.", "A new {name} already exists. Remove it to restore the previous one.")
	HistoryAlready   = M("Цю зміну вже повернуто.", "This change has already been undone.")
	HistoryGone      = M("копії немає", "no copy")
	HistoryNoCopy    = M("Копії цієї зміни вже немає, тому повернути її не вийде.", "The copy of this change is gone, so it cannot be put back.")
)
