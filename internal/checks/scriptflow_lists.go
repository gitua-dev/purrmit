package checks

import (
	"regexp"
	"slices"
	"strings"
)

// Command lines put together from lists: cmd = ["pdftoppm", "-png"], then run(cmd + [file]). Which
// word is the program and which one is only given to it decides whether a file that was decoded or
// downloaded is run, so the words are kept apart. A list nobody can read here stands for one word
// of its own: what follows it is an argument.

// wordsOfLists returns the command line of a sum of lists, or of a name that holds one.
func (f *flow) wordsOfLists(st *statement, from, to int) (string, bool) {
	parts := sumOf(st.code, from, to)
	lists := false
	for _, p := range parts {
		code := strings.TrimSpace(st.code[p[0]:p[1]])
		lists = lists || isList(code) && (len(parts) > 1 || strings.Contains(code, "*") || strings.Contains(code, "..."))
		if _, ok := f.listOf(st, code); ok {
			lists = true
		}
	}
	if !lists {
		return "", false
	}
	var words []string
	for _, p := range parts {
		code := st.code[p[0]:p[1]]
		name := strings.TrimSpace(code)
		if text, ok := f.listOf(st, name); ok {
			words = append(words, text)
			continue
		}
		if !isList(name) {
			if text := f.texts[name]; text != "" {
				words = append(words, text)
			} else {
				words = append(words, f.onePart(st, p[0], p[1]))
			}
			continue
		}
		open := p[0] + strings.IndexAny(code, "[(")
		for _, a := range argRanges(st.code, open+1, closing(st.code, open)) {
			item := strings.TrimSpace(st.code[a[0]:a[1]])
			if text, ok := f.listOf(st, strings.TrimLeft(item, "*.")); ok && (item[0] == '*' || item[0] == '.') {
				words = append(words, text)
				continue
			}
			word := f.onePart(st, a[0], a[1])
			if strings.ContainsAny(word, " \t\n;|&<>") || word == "" && item != "" {
				word = quoteWord(word)
			}
			words = append(words, word)
		}
	}
	return strings.TrimSpace(strings.Join(words, " ")), true
}

// isList reports an expression that is a list and nothing else.
func isList(code string) bool {
	return strings.HasPrefix(code, "[") && closing(code, 0) == len(code)-1
}

// sumOf splits an expression at its plus signs outside brackets.
func sumOf(code string, from, to int) [][2]int {
	var out [][2]int
	depth := 0
	start := from
	for i := from; i < to; i++ {
		switch code[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case '+':
			if depth == 0 {
				out = append(out, [2]int{start, i})
				start = i + 1
			}
		}
	}
	return append(out, [2]int{start, to})
}

// listOf returns the command line a name holds as the statement sees it. An argument of a function
// hides a name outside of it.
func (f *flow) listOf(st *statement, name string) (string, bool) {
	if len(f.lists) == 0 || name == "" {
		return "", false
	}
	for scope := st.scope; ; scope = f.scopes[scope].parent {
		if text, ok := f.lists[nameIn{name, scope}]; ok {
			return text, text != ""
		}
		if scope <= 0 || slices.Contains(f.scopes[scope].params, name) {
			return "", false
		}
	}
}

// maxListText bounds the command line kept for a name.
const maxListText = 2000

// keepList keeps the command line a name is set to; one that is no list is forgotten.
func (f *flow) keepList(st *statement, name string, from, to int, add bool) {
	key := nameIn{name, st.scope}
	old, had := f.listOf(st, name)
	text, ok := "", false
	if code := strings.TrimSpace(st.code[from:to]); isList(code) || strings.Contains(code, "[") && strings.Contains(code, "+") {
		if text, ok = f.wordsOfLists(st, from, to); !ok && isList(code) {
			text, ok = f.commandText(st, from, to), true
		}
	}
	switch {
	case add && ok && had:
		text = old + " " + text
	case add || !ok:
		text = ""
	}
	if text == "" && !had {
		return
	}
	f.lists[key] = text[:min(len(text), maxListText)]
}

// growList follows cmd.append(x) and cmd.extend([x, y]); at is behind the bracket of the call.
func (f *flow) growList(st *statement, name string, at int) {
	old, ok := f.listOf(st, name)
	if !ok || len(old) > maxListText {
		return
	}
	for _, a := range argRanges(st.code, at, closing(st.code, at-1)) {
		if text := f.commandText(st, a[0], a[1]); text != "" {
			old += " " + text
		}
	}
	f.lists[nameIn{name, st.scope}] = old
}

var (
	joinCall   = regexp.MustCompile(`^\s*(?:shlex|\x01*["']?\x01*["']?)\.join\s*\(`)
	formatCall = regexp.MustCompile(`^\s*["']\x01*["']\.format\s*\(`)
	formatSlot = regexp.MustCompile(`\{[^{}]*\}`)
)

// composed returns the command line of " ".join([tool, file]) and "{} {}".format(tool, file).
func (f *flow) composed(st *statement, from, to int) (string, bool) {
	code := st.code[from:to]
	if loc := findIf(strings.Contains(code, "join"), joinCall, code); loc != nil {
		if sep := strings.TrimSpace(st.text[from : from+loc[1]]); !strings.HasPrefix(sep, "shlex") && strings.Trim(sep[:max(0, strings.LastIndex(sep, ".join"))], `"'`) != " " {
			return "", false
		}
		return f.commandText(st, from+loc[1], closing(st.code, from+loc[1]-1)), true
	}
	loc := findIf(strings.Contains(code, "format"), formatCall, code)
	if loc == nil {
		return "", false
	}
	line := ""
	for _, lit := range st.lits {
		if lit.start >= from && lit.start < from+loc[1] {
			line = lit.content
			break
		}
	}
	args := argRanges(st.code, from+loc[1], closing(st.code, from+loc[1]-1))
	n := 0
	return formatSlot.ReplaceAllStringFunc(line, func(slot string) string {
		k := n
		n++
		for i, a := range args {
			if key, _, named := strings.Cut(st.code[a[0]:a[1]], "="); named && strings.TrimSpace(key) == strings.Trim(slot, "{}") {
				k = i
			}
		}
		if k >= len(args) {
			return slot
		}
		return f.onePart(st, args[k][0], args[k][1])
	}), true
}

var programFile = regexp.MustCompile(`(?i)\.(?:exe|com|bat|cmd|ps1|vb[se]|jse?|ws[fh]|hta|msi|scr|lnk|cpl|pif|jar|pyw?|sh|command|app)$`)

// isProgram reports a path that ends as the name of a program.
func (f *flow) isProgram(st *statement, from, to int) bool {
	for _, lit := range st.lits {
		if lit.start >= from && lit.end <= to && programFile.MatchString(lit.content) {
			return true
		}
	}
	for _, name := range identOf.FindAllString(st.code[from:to], 6) {
		if programFile.MatchString(f.paths[name]) {
			return true
		}
	}
	return false
}
