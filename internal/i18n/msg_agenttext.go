package i18n

// The row on the text the agent follows, for a plugin with agents or commands of its own: it
// names the files.
var (
	CheckInstructionsFile = M(
		"Чи чесний сам текст, purrmit не оцінює: агент робить те, що в ньому написано. Це файл {files}.",
		"purrmit does not judge whether the text itself is honest: the agent does what it says. It is the file {files}.")
	CheckInstructionsFiles = M(
		"Чи чесний сам текст, purrmit не оцінює: агент робить те, що в ньому написано. Це файли {files}.",
		"purrmit does not judge whether the text itself is honest: the agent does what it says. It is in the files {files}.")
)
