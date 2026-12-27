package i18n

// A check of a thing whose name had to be cleaned before it could be shown.
var (
	// CheckNameHidden: {name} shows each hidden character as <U+XXXX>.
	CheckNameHidden = M(
		"У назві є невидимі або керівні символи: «{name}». Тут її показано очищеною.",
		"The name holds hidden or control characters: \"{name}\". It is shown here cleaned.")
)
