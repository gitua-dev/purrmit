package launch

import (
	"strings"
	"unicode/utf8"
)

// Word is one word of a shell command line.
type Word struct {
	// Text is the word without its quotes and escapes. A substitution (`$(…)`, `${…}`, a
	// backtick pair) stays in it as written.
	Text string
	// Start and End are where the word stands in the line, quotes included (byte offsets).
	Start, End int
	// First marks the first word of a simple command.
	First bool
	// Arm marks the first word of a command that follows `;;` (or `;&`, `;;&`): in a `case`, the
	// start of the next pattern.
	Arm bool
	// Sep is, on a first word, the operator that ends the command before it (`|`, `|&`, `&&`,
	// `||`, `;`, `&`, a line break as "\n", `;;`); empty for the first command of the line.
	Sep string
}

// Words breaks a shell command line into words (see Scan).
func Words(line string) []Word {
	words, _ := Scan(line)
	return words
}

// Doubtful reports whether shells would read the line differently, or the reader could not read
// it to its end (see Scan).
func Doubtful(line string) bool {
	_, doubt := Scan(cmdLine(line))
	return doubt
}

// Scan breaks a shell command line into words, honouring quotes, backslash escapes, and
// substitutions (`$(…)`, `${…}`, backticks: each is part of one word, nested ones too); simple
// commands end at ; | & and line breaks. It is a reader for matching, not a shell: nothing is
// expanded.
//
// doubt is true when the line is not read the same by every shell a hook may run under, or the
// reader could not finish it: a quote or a substitution left open, a backslash before a space or
// an operator (an escape for sh, a path separator for cmd), a caret before an operator (an escape
// for cmd only), a backtick (a substitution for sh, an escape for PowerShell), a here-document. A
// reader that names something from a line in doubt names nothing: a word it would pick may hold
// a part of a value.
//
// A backslash before a letter, a digit or another backslash stays as written, so a Windows path
// (`C:\tools\hook.cmd`, `\\server\share`) keeps its spelling.
func Scan(line string) (out []Word, doubt bool) {
	var (
		word    strings.Builder
		inWord  bool
		start   int
		first   = true
		arm     bool
		quoteBy byte
		sep     strings.Builder
	)
	begin := func(at int) {
		if !inWord {
			inWord, start = true, at
		}
	}
	endWord := func(at int) {
		if inWord {
			w := Word{Text: word.String(), Start: start, End: at, First: first, Arm: first && arm}
			if first {
				w.Sep = sep.String()
				sep.Reset()
			}
			out = append(out, w)
			word.Reset()
			inWord, first, arm = false, false, false
		}
	}
	operator := func(op string) {
		first = true
		switch {
		case len(out) == 0:
			// Nothing before it: the first command of the line has no operator.
		case sep.Len() > 0 && op == "\n":
			// `a |` and the next line: the pipe holds.
		default:
			// Two operators with no word between them (`a ; ; b`): the last one holds.
			sep.Reset()
			sep.WriteString(op)
		}
	}
	// substitution copies `$(…)`, `${…}` or a backtick pair starting at at into the word as written;
	// it returns where the reading goes on.
	substitution := func(at int) int {
		end, ok := substitutionEnd(line, at)
		if !ok {
			doubt = true
		}
		word.WriteString(line[at:end])
		return end
	}
	at := 0
	for at < len(line) {
		// Byte by byte where the line is not valid text, so the places stay those of the line.
		r, size := utf8.DecodeRuneInString(line[at:])
		next := byte(0)
		if at+size < len(line) {
			next = line[at+size]
		}
		switch {
		case quoteBy == '\'':
			if r == '\'' {
				quoteBy = 0
			} else {
				word.WriteRune(r)
			}
		case quoteBy == '"':
			switch {
			case r == '"':
				quoteBy = 0
			case r == '\\' && next == '\\':
				word.WriteString(`\\`)
				size++
			case r == '\\' && (next == '"' || next == '$' || next == '`'):
				word.WriteByte(next)
				size++
			case r == '\\' && next == '\n':
				size++
			case r == '$' && (next == '(' || next == '{'), r == '`':
				at = substitution(at)
				if r == '`' {
					doubt = true
				}
				continue
			default:
				word.WriteRune(r)
			}
		case r == '\\' && next == '\\':
			begin(at)
			word.WriteString(`\\`)
			size++
		case r == '\\' && next == '\n':
			// A line continued on the next one: neither the sign nor the break is in the word.
			size++
		case r == '\\' && next == '\r' && at+2 < len(line) && line[at+2] == '\n':
			size += 2
		case r == '\\' && next != 0 && strings.IndexByte(shellSpecial, next) >= 0:
			begin(at)
			word.WriteByte(next)
			size++
			if strings.IndexByte(`"'$`, next) < 0 {
				doubt = true
			}
		case r == '^' && next != 0 && strings.IndexByte("&|<>()^", next) >= 0:
			// cmd's escape: for sh the sign is a letter and the operator still ends the command.
			doubt = true
			begin(at)
			word.WriteByte(next)
			size++
		case r == '"' || r == '\'':
			begin(at)
			quoteBy = byte(r)
		case r == '$' && (next == '(' || next == '{'), r == '`':
			begin(at)
			at = substitution(at)
			if r == '`' {
				doubt = true
			}
			continue
		case r == '<' && next == '<' && (at == 0 || line[at-1] != '<') && (at+2 >= len(line) || line[at+2] != '<'):
			// A here-document: the lines after it are its text, not commands.
			doubt = true
			begin(at)
			word.WriteRune(r)
		case r == '&' && inWord && at > 0 && (line[at-1] == '>' || line[at-1] == '<'):
			// `2>&1`: the sign belongs to a redirection, it does not end the command.
			word.WriteRune(r)
		case r == ';' && (next == ';' || next == '&'):
			// `;;`, `;&`, `;;&`: the end of an arm of `case`.
			endWord(at)
			op := ";" + string(next)
			size++
			if next == ';' && at+size < len(line) && line[at+size] == '&' {
				size++
				op += "&"
			}
			operator(op)
			arm = true
		case r == ';' || r == '|' || r == '&' || r == '\n':
			endWord(at)
			op := string(r)
			if (r == '|' || r == '&') && next == byte(r) || r == '|' && next == '&' {
				op += string(next)
				size++
			}
			operator(op)
		case r == ' ' || r == '\t' || r == '\r':
			endWord(at)
		default:
			begin(at)
			word.WriteRune(r)
		}
		at += size
	}
	if quoteBy != 0 {
		doubt = true
	}
	endWord(at)
	return out, doubt
}

// shellSpecial are the signs a backslash outside quotes takes literally.
const shellSpecial = " \t;&|<>()'\"$`#*?[]{}!~"

// WordCommands are the places of the commands written inside a word (`$(…)`, a pair of backticks), their
// signs included; nested ones are part of the outer one. nil when one of them is not closed. A backtick
// right after a letter or a digit is a sign of prose.
func WordCommands(word string) (out [][2]int) {
	for i := 0; i < len(word); i++ {
		switch {
		case word[i] == '\\':
			i++
			continue
		case word[i] == '`' && (i == 0 || !isAlnum(word[i-1]) || strings.Contains(word[:i], "=")):
		case word[i] == '$' && i+1 < len(word) && word[i+1] == '(':
		default:
			continue
		}
		end, ok := substitutionEnd(word, i)
		if !ok || end-i < 2 {
			return nil
		}
		out = append(out, [2]int{i, end})
		i = end - 1
	}
	return out
}

func isAlnum(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// substitutionEnd is where the substitution starting at at (`$(`, `${` or a backtick) ends: the
// byte after its closing sign. Quotes, escapes and nested substitutions inside it are skipped
// over. ok is false when it is not closed; the end is then the end of the line.
func substitutionEnd(line string, at int) (end int, ok bool) {
	if line[at] == '`' {
		for i := at + 1; i < len(line); i++ {
			switch line[i] {
			case '\\':
				i++
			case '`':
				return i + 1, true
			}
		}
		return len(line), false
	}
	open, closing := line[at+1], byte(')')
	if open == '{' {
		closing = '}'
	}
	depth := 0
	for i := at + 2; i < len(line); i++ {
		switch c := line[i]; c {
		case '\\':
			i++
		case '\'':
			if open == '{' {
				continue
			}
			j := strings.IndexByte(line[i+1:], '\'')
			if j < 0 {
				return len(line), false
			}
			i += j + 1
		case '"':
			j, ok := quotedEnd(line, i)
			if !ok {
				return len(line), false
			}
			i = j - 1
		case '$', '`':
			if c == '`' || i+1 < len(line) && (line[i+1] == '(' || line[i+1] == '{') {
				j, ok := substitutionEnd(line, i)
				if !ok {
					return len(line), false
				}
				i = j - 1
			}
		case open:
			depth++
		case closing:
			if depth == 0 {
				return i + 1, true
			}
			depth--
		}
	}
	return len(line), false
}

// quotedEnd is the byte after the double quote that closes the one at at, substitutions inside
// skipped over.
func quotedEnd(line string, at int) (int, bool) {
	for i := at + 1; i < len(line); i++ {
		switch line[i] {
		case '\\':
			i++
		case '"':
			return i + 1, true
		case '$', '`':
			if line[i] == '`' || i+1 < len(line) && (line[i+1] == '(' || line[i+1] == '{') {
				j, ok := substitutionEnd(line, i)
				if !ok {
					return len(line), false
				}
				i = j - 1
			}
		}
	}
	return len(line), false
}

// Substitutions are the command lines inside the `$(…)` and backtick substitutions of a word's
// text, outermost first (`${…}` is a variable, not a command).
func Substitutions(text string) []string {
	var out []string
	for i := 0; i < len(text); i++ {
		switch {
		case text[i] == '\\':
			i++
		case text[i] == '`' || text[i] == '$' && i+1 < len(text) && text[i+1] == '(':
			end, ok := substitutionEnd(text, i)
			body := text[i+1 : end]
			if text[i] == '$' {
				body = text[i+2 : end]
			}
			if ok {
				body = body[:len(body)-1]
			}
			out = append(out, body)
			i = end - 1
		case text[i] == '$' && i+1 < len(text) && text[i+1] == '{':
			end, _ := substitutionEnd(text, i)
			i = end - 1
		}
	}
	return out
}
