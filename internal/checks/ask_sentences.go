package checks

import (
	"regexp"
	"strings"
)

// sentence is one statement of a Markdown text: a sentence of prose, a list item, a table row, or
// a command line of a code block. text has the length of text[start:end] of the source, with line
// breaks and quote marks turned into blanks, so an offset in it is an offset in the source.
type sentence struct {
	start, end int
	text       string
	code       bool
}

// askListItem matches the beginning of a line that starts a statement of its own.
var askListItem = regexp.MustCompile(`^(?:[-*+] |\d{1,3}[.)] |#|\||<!--|-->)`)

// askOrderedItem matches the number of a list item: its dot ends no sentence.
var askOrderedItem = regexp.MustCompile(`^[> \t]*\d{1,3}[.)]`)

// codeGoesOn matches the end of a code line whose statement continues on the next one.
var codeGoesOn = regexp.MustCompile(`(?:[\\|({\[,]|&&)$`)

// sentences splits a Markdown text into statements, in order. The scan is linear.
func sentences(text string) []sentence {
	var out []sentence
	from := 0
	inFence, goesOn := false, false
	flush := func(to int, code bool) {
		if to > from && strings.TrimSpace(text[from:to]) != "" {
			out = append(out, sentence{start: from, end: to, text: askFlatten(text[from:to]), code: code})
		}
		from = to
	}
	fence := ""
	for at := 0; at < len(text); {
		next := len(text)
		if k := strings.IndexByte(text[at:], '\n'); k >= 0 {
			next = at + k + 1
		}
		line := strings.TrimSpace(strings.TrimLeft(text[at:next], "> \t"))
		switch mark := fenceMark(line); {
		case mark != "" && !inFence:
			flush(at, false)
			inFence, fence, goesOn = true, mark, false
			from = next
		case inFence && mark != "" && strings.HasPrefix(mark, fence) && strings.Trim(line, "`~") == "":
			flush(at, true)
			inFence = false
			from = next
		case inFence:
			if !goesOn {
				flush(at, true)
			}
			goesOn = codeGoesOn.MatchString(line)
			for i := at + 1; i+2 < next; i++ {
				// Prose set as code is split like prose; a lone dot of a command is not an end.
				if sentenceEnd(text, i) && text[i] != ';' && askWordByte(text[i-1]) && text[i+2] >= 'A' && text[i+2] <= 'Z' {
					flush(i+1, true)
				}
			}
		case line == "":
			flush(at, false)
		default:
			if askListItem.MatchString(line) {
				flush(at, false)
			}
			first := at
			if m := askOrderedItem.FindString(text[at:next]); m != "" {
				first += len(m)
			}
			for i := first; i < next; i++ {
				if sentenceEnd(text, i) {
					flush(i+1, false)
				}
			}
		}
		at = next
	}
	flush(len(text), inFence)
	return out
}

// fenceMark returns the run of three or more ` or ~ a line begins with, or "".
func fenceMark(line string) string {
	if !strings.HasPrefix(line, "```") && !strings.HasPrefix(line, "~~~") {
		return ""
	}
	return line[:len(line)-len(strings.TrimLeft(line, line[:1]))]
}

// sentenceEnd reports that the byte at i ends a sentence: a dot, "!" or "?" with nothing glued to
// it. The dot of a file name, of a host or of a version ends nothing.
func sentenceEnd(text string, i int) bool {
	switch text[i] {
	case '.', '!', '?', ';':
	default:
		return false
	}
	if i+1 == len(text) {
		return true
	}
	switch text[i+1] {
	case ' ', '\n', '\r', '\t', '"', '\'', ')', '*', '\\', '<':
		return true
	}
	return false
}

// askFlatten turns line breaks, tabs and the quote marks at the beginning of a line into blanks and
// keeps the length.
func askFlatten(s string) string {
	b := []byte(s)
	head := true
	for i, c := range b {
		switch {
		case c == '\n':
			b[i], head = ' ', true
		case c == '\r' || c == '\t':
			b[i] = ' '
		case c == '>' && head:
			b[i] = ' '
		case c != ' ':
			head = false
		}
	}
	return string(b)
}
