package launch

// ProgramAt is the index of the program in the words of one simple command: past the NAME=value
// words and the wrappers with their options (`env MODE=1 sudo -u x prog`). It is len(words) when
// the words end before a program, or when the program is not one of the words as written (a
// wrapper that splits a word of its own into a command, `env -S "prog -p x"`).
func ProgramAt(words []string) int {
	inner := dropWrappers(words)
	at := len(words) - len(inner)
	if at < 0 {
		return len(words)
	}
	for i, w := range inner {
		if words[at+i] != w {
			return len(words)
		}
	}
	return at
}
