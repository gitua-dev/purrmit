package i18n

// Words of an action that name what it really does.

// The question of an undo whose target changed since, by what the recorded change was. A change
// with no question of its own asks HistoryConflict.
var (
	// UndoAddedServer: the undo deletes the entry, so nothing keeps what was changed in it.
	UndoAddedServer = M(
		"{name} змінився після встановлення. Прибрати його разом зі змінами? Копії не буде.",
		"{name} has changed since the install. Remove it with the changes? No copy will be kept.")
	// UndoAddedSkill: the folder is moved aside, not deleted.
	UndoAddedSkill = M(
		"{name} змінився після встановлення. Прибрати його разом зі змінами?",
		"{name} has changed since the install. Remove it with the changes?")
	UndoUpdated = M(
		"{name} змінився після оновлення. Повернути попередню версію все одно?",
		"{name} has changed since the update. Put the previous version back anyway?")
	UndoLeaveAsIs = M("Ні, лишити як є", "No, leave it")
	UndoPutBack   = M("Так, повернути", "Yes, put it back")
	// UndoBad is asked before an undo brings back something bad; {short} is its first bad reason.
	UndoBad = M(
		"Повернути попри це? У ньому знайдено погане: {short}.",
		"Put it back anyway? Something bad was found in it: {short}.")
	// UndoneAdd: the result of an undo that took away what an install added.
	UndoneAdd = M("Прибрано.", "Removed.")
)

// AskRemoveKeys is the keep line of a removal of an entry that holds keys.
var AskRemoveKeys = M(
	"Копія налаштувань разом із ключами зберігатиметься 30 днів. Якщо ключ міг витекти, заміни його в сервісі.",
	"A copy of the settings, keys included, will be kept for 30 days. If the key may have leaked, replace it at the service.")

// The restart lines after something was turned off or taken away: an app that is running may
// still have it loaded.
var (
	RestartStops = M(
		"Якщо {app} зараз відкритий, перезапусти його: до того розширення може ще працювати.",
		"If {app} is open now, restart it: until then the extension may still be running.")
	// RestartStopsClaudeCode: Claude Code may also write its old settings over the change.
	RestartStopsClaudeCode = M(
		"Якщо Claude Code зараз відкритий, перезапусти його: до того розширення може ще працювати, а Claude Code може перезаписати цю зміну старими налаштуваннями.",
		"If Claude Code is open now, restart it: until then the extension may still be running, and Claude Code may write its old settings over the change.")
)
