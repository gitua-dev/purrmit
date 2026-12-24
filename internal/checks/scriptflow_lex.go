package checks

import (
	"path"
	"regexp"
	"strings"
)

// The reading of a script as statements. It is no parser of a language: it knows quotes, comments,
// brackets and blocks well enough to tell code from text inside strings, to join a statement that
// is spread over lines, and to say which function a statement belongs to. Everything is one pass
// over the bytes; a statement and a string have a longest length, past which the rest is dropped.

// scriptLang is the family of languages a script is read as.
type scriptLang int

// maxWrittenLine is the longest line of JavaScript taken as written by hand.
const maxWrittenLine = 1000

const (
	langShell scriptLang = iota
	langPython
	langJS // JavaScript, TypeScript and the languages with the same quotes, comments and braces
	langPowerShell
	langRuby
	langPHP
	langPerl
)

const (
	// strByte stands for each byte of a string in the code of a statement.
	strByte = 0x01
	// refByte stands on both sides of a name put into a command line in place of a value.
	refByte = 0x02
	// maxStatement and maxStatementLines bound one statement, maxLiteral the bytes of one string
	// kept in it (a string that is run as a script is read whole all the same).
	maxStatement      = 16 << 10
	maxStatementLines = 80
	maxLiteral        = 2 << 10
	// maxStatements bounds the statements of one script.
	maxStatements = 400_000
)

// literal is a string of a statement: where its content stands in the text of the statement, and
// its whole content.
type literal struct {
	start, end int
	content    string
	// live: names inside it are replaced by their values (f"…{x}…", `…${x}…`, "…$x…").
	live bool
	// command: a string that is itself run by a shell (backticks in Ruby, PHP and Perl).
	command bool
	// heredoc: a here-document given to the command.
	heredoc bool
}

// statement is one statement of a script.
type statement struct {
	text string // without comments, on one line
	// code is the text with the content of strings replaced by strByte, position by position;
	// what a string takes from names stays.
	code  string
	line  int
	scope int // the function it stands in
	opens int // the function it is the header of, or -1
	lits  []literal
	words wordSet
	// source tells whether the statement can matter on its own: 0 not looked at, 1 no, 2 yes.
	source byte
	// doc: a string that stands alone, a description of the code after it.
	doc bool
	// packed: a part of a very long line, as tools write them; short names mean nothing there.
	packed bool
	// kept are the places of costly expressions: a statement is looked at in every reading of a script.
	kept [keptKinds]keptPlaces
}

// keptPlaces are the places of an expression in a code; a statement with another code (a part of it, one with
// names replaced) finds its own.
type keptPlaces struct {
	code  string
	found [][]int
}

// The expressions whose places a statement keeps.
const (
	keptNet = iota
	keptSet
	keptWrites
	keptCopies
	keptPicks
	keptCalls
	keptKinds
)

// places returns the first places of an expression in the code of a statement, most at the most,
// with what its brackets hold.
func (s *statement) places(kind int, re *regexp.Regexp, most int) [][]int {
	k := &s.kept[kind]
	if k.code != s.code {
		k.code, k.found = s.code, re.FindAllStringSubmatchIndex(s.code, most)
	}
	return k.found
}

// place is the first of places.
func (s *statement) place(kind int, re *regexp.Regexp) []int {
	if found := s.places(kind, re, 1); len(found) > 0 {
		return found[0]
	}
	return nil
}

// scriptScope is a function of a script, or the script itself (0).
type scriptScope struct {
	parent int
	name   string
	params []string
}

type script struct {
	lang   scriptLang
	stmts  []statement
	scopes []scriptScope
}

// scriptLangs tells what languages a file is read as: by its extension, else by its first line,
// else as a shell script. A shell script with lines of another language in it is read as that
// language too, since a file can be started by any program whatever its name says.
func scriptLangs(file, text string) []scriptLang {
	switch strings.ToLower(path.Ext(file)) {
	case ".py", ".pyw":
		return []scriptLang{langPython}
	case ".js", ".mjs", ".cjs", ".ts", ".tsx", ".jsx", ".mts", ".cts", ".go", ".java", ".rs", ".swift", ".jse":
		return []scriptLang{langJS}
	case ".ps1", ".psm1":
		return []scriptLang{langPowerShell}
	case ".rb":
		return []scriptLang{langRuby}
	case ".php":
		return []scriptLang{langPHP}
	case ".pl":
		return []scriptLang{langPerl}
	}
	first, _, _ := strings.Cut(text[:min(len(text), 200)], "\n")
	if strings.HasPrefix(first, "#!") {
		for _, x := range []struct {
			word string
			lang scriptLang
		}{{"python", langPython}, {"node", langJS}, {"deno", langJS}, {"bun", langJS}, {"pwsh", langPowerShell}, {"ruby", langRuby}, {"php", langPHP}, {"perl", langPerl}} {
			if strings.Contains(first, x.word) {
				return []scriptLang{x.lang}
			}
		}
	}
	out := []scriptLang{langShell}
	python, js := 0, 0
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimLeft(line, " \t")
		switch {
		case strings.HasPrefix(line, "import ") || strings.HasPrefix(line, "from ") && strings.Contains(line, " import ") ||
			strings.HasPrefix(line, "def ") || strings.HasPrefix(line, "print("):
			python++
			if strings.HasSuffix(strings.TrimRight(line, " \r"), ";") {
				js++
			}
		case strings.HasPrefix(line, "const ") || strings.HasPrefix(line, "let ") || strings.HasPrefix(line, "require("):
			js++
		}
	}
	if python > 0 {
		out = append(out, langPython)
	}
	if js > 0 {
		out = append(out, langJS)
	}
	return out
}

// frame is an open bracket: '(' '[' '{' inside a statement, 'B' a block of statements, 'T' a
// template string, 'E' an expression in it.
type frame struct {
	ch    byte
	scope int // the function to return to when a block ends
}

type lexer struct {
	script
	src   string
	i     int
	line  int
	stack []frame
	text  []byte
	code  []byte
	lits  []literal
	start int // the line the statement started on
	inden int
	cur   int // the current function
	// blocks are the functions open by indentation (Python, Ruby).
	blocks []indentBlock
	// lineEnd is where the current line ends, packed whether it is a very long one.
	lineStart, lineEnd int
	packed             bool
	bundle             bool // the whole text is the work of a tool that packs code
	// wasted counts the bytes read in vain for the end of a string or a document; past
	// maxWasted the ends are not looked for any more, so the cost stays linear in the text.
	wasted      int
	openComment bool // a comment that never closes was met
	// heredocs wait for the end of the line.
	heredocs []heredoc
	// comments, when set, is told of each comment that starts its line.
	comments func(start, end int)
}

type indentBlock struct{ indent, scope, parent int }

type heredoc struct {
	end    string
	live   bool
	indent bool
}

// readScript splits a text into statements.
func readScript(text string, lang scriptLang) *script {
	l := newLexer(text, lang)
	l.run()
	return &l.script
}

func newLexer(text string, lang scriptLang) *lexer {
	l := &lexer{src: text, line: 1, start: 1}
	l.lang = lang
	l.scopes = []scriptScope{{parent: -1}}
	l.bundle = lang == langJS && packedText(text)
	l.measureLine()
	return l
}

// packedText reports a text with several very long lines: its shorter lines are packed code too.
func packedText(text string) bool {
	long := 0
	for len(text) > maxWrittenLine {
		n := strings.IndexByte(text, '\n')
		if n < 0 {
			n = len(text)
		}
		if n > maxWrittenLine {
			if long++; long >= 5 {
				return true
			}
		}
		text = text[min(len(text), n+1):]
	}
	return false
}

func (l *lexer) measureLine() {
	n := strings.IndexByte(l.src[l.i:], '\n')
	if n < 0 {
		n = len(l.src) - l.i
	}
	l.lineStart, l.lineEnd = l.i, l.i+n
	l.packed = l.bundle || n > maxRuleLine || n > maxWrittenLine && l.lang == langJS
}

func (l *lexer) top() byte {
	if len(l.stack) == 0 {
		return 'B'
	}
	return l.stack[len(l.stack)-1].ch
}

func (l *lexer) put(c byte) {
	if len(l.text) == 0 {
		if c == ' ' {
			return
		}
		l.start = l.line
		l.inden = l.i - l.lineStart
	}
	if c == ' ' && l.code[len(l.code)-1] == ' ' {
		return
	}
	l.text, l.code = append(l.text, c), append(l.code, c)
}

// lastCode returns the last byte of the statement that is no blank, 0 when there is none.
func (l *lexer) lastCode() byte {
	for i := len(l.code) - 1; i >= 0; i-- {
		if l.code[i] != ' ' {
			return l.code[i]
		}
	}
	return 0
}

func (l *lexer) lastWord() string {
	end := len(l.code)
	for end > 0 && l.code[end-1] == ' ' {
		end--
	}
	i := end
	for i > 0 && isNameByte(l.code[i-1]) {
		i--
	}
	return string(l.code[i:end])
}

func (l *lexer) run() {
	for l.i < len(l.src) && len(l.stmts) < maxStatements {
		if l.top() == 'T' {
			l.template()
			continue
		}
		c := l.src[l.i]
		if len(l.text) >= maxStatement || l.line-l.start >= maxStatementLines && len(l.text) > 0 {
			// A bracket that never closes must not swallow the rest of the script.
			for l.top() != 'B' {
				l.stack = l.stack[:len(l.stack)-1]
			}
			l.end(-1)
			continue
		}
		switch {
		case c == '\n':
			l.newline()
		case c == ' ' || c < ' ' && c != refByte:
			l.put(' ')
			l.i++
		case l.comment(c):
		case l.quoted(c):
		case c == '\\' && l.lang != langPowerShell:
			l.escape()
		case c == '`' && l.lang == langPowerShell:
			l.escape()
		case c == ';':
			l.i++
			if l.top() == 'B' {
				l.end(-1)
			} else {
				l.put(';')
			}
		case c == '(' || c == '[':
			l.stack = append(l.stack, frame{ch: c})
			l.put(c)
			l.i++
		case c == '{':
			l.openBrace()
		case c == ')' || c == ']' || c == '}':
			l.closeBracket(c)
		case c == '/' && l.lang == langJS && l.regexp():
		case c == '<' && (l.lang == langShell || l.lang == langRuby || l.lang == langPHP || l.lang == langPerl) && l.heredocStart():
		default:
			l.put(c)
			l.i++
		}
	}
	l.end(-1)
}

// escape keeps a backslash and what it escapes; one at the end of a line joins the next line.
func (l *lexer) escape() {
	rest := l.src[l.i+1:]
	if n := len(rest) - len(strings.TrimLeft(rest, " \t\r")); n < len(rest) && rest[n] == '\n' {
		l.put(' ')
		l.i += n + 2
		l.line++
		l.measureLine()
		return
	}
	l.put(l.src[l.i])
	l.i++
	if l.i < len(l.src) && l.src[l.i] >= ' ' && l.lang != langPython {
		// Escaped, it is no quote and no bracket.
		l.text, l.code = append(l.text, l.src[l.i]), append(l.code, l.src[l.i])
		l.i++
	}
}

// newline ends the statement unless a bracket is open or the line says it goes on.
func (l *lexer) newline() {
	next := l.i + 1
	defer func() {
		l.line++
		l.measureLine()
	}()
	if len(l.heredocs) > 0 {
		l.i = next
		l.readHeredocs()
		l.end(-1)
		return
	}
	l.i = next
	if l.lang == langPython && l.top() != 'B' && pythonStart.MatchString(l.src[next:min(len(l.src), next+200)]) {
		// No bracket goes on over a line like this one: the text before was no Python.
		l.stack = l.stack[:0]
	}
	if l.top() != 'B' {
		l.put(' ')
		return
	}
	last := l.lastCode()
	if last == '|' || last == '&' && len(l.code) > 1 && strings.HasSuffix(strings.TrimRight(string(l.code[max(0, len(l.code)-4):]), " "), "&&") ||
		(l.lang == langJS || l.lang == langPHP) && (last == '=' || last == '+' || last == ',' || last == '?') {
		l.put(' ')
		return
	}
	// A chain of calls goes on in the next line.
	if len(l.text) > 0 && l.lang != langShell && l.lang != langPython {
		rest := strings.TrimLeft(l.src[l.i:min(len(l.src), l.i+200)], " \t\r\n")
		if len(rest) > 1 && (rest[0] == '.' && rest[1] != '.' || rest[0] == '?' && rest[1] == '.' || strings.HasPrefix(rest, "->") || strings.HasPrefix(rest, "|>")) {
			l.put(' ')
			return
		}
	}
	l.end(-1)
}

// pythonStart is a line that only starts a statement.
var pythonStart = regexp.MustCompile(`^[ \t]*(?:(?:async +)?def +\w+ *\(|class +\w+ *[(:]|import +\w|from +[\w.]+ +import )`)

// comment skips a comment that starts here.
func (l *lexer) comment(c byte) bool {
	blankBefore := l.i == 0 || strings.IndexByte(" \t\n\r;(){}", l.src[l.i-1]) >= 0
	skipLine := func() bool {
		if l.comments != nil && len(l.text) == 0 {
			l.comments(l.i, l.lineEnd)
		}
		l.i = l.lineEnd
		return true
	}
	block := func(end string) bool {
		n := -1
		if !l.openComment && l.i+2 <= len(l.src) {
			n = strings.Index(l.src[l.i+2:], end)
		}
		if n < 0 {
			// Not closed: no comment, or the script does not run at all.
			l.openComment = true
			return false
		}
		to := l.i + 2 + n + len(end)
		if l.comments != nil && len(l.text) == 0 {
			l.comments(l.i, to)
		}
		l.line += strings.Count(l.src[l.i:to], "\n")
		l.i = to
		if to > l.lineEnd {
			l.measureLine()
		}
		l.put(' ')
		return true
	}
	next := byte(0)
	if l.i+1 < len(l.src) {
		next = l.src[l.i+1]
	}
	switch l.lang {
	case langJS:
		if c == '#' && next == '!' && l.i == 0 {
			return skipLine()
		}
		return c == '/' && (next == '/' && skipLine() || next == '*' && block("*/"))
	case langPHP:
		return c == '/' && (next == '/' && skipLine() || next == '*' && block("*/")) || c == '#' && next != '[' && skipLine()
	case langPowerShell:
		return c == '<' && next == '#' && block("#>") || c == '#' && blankBefore && skipLine()
	case langPython:
		return c == '#' && skipLine()
	default:
		return c == '#' && blankBefore && skipLine()
	}
}

// quoted reads a string that starts here.
func (l *lexer) quoted(c byte) bool {
	if c != '"' && c != '\'' && c != '`' {
		return false
	}
	if c == '`' {
		switch l.lang {
		case langJS:
			l.put('`')
			l.i++
			l.stack = append(l.stack, frame{ch: 'T', scope: len(l.text)})
			return true
		case langPowerShell, langPython:
			return false // an escape in the first, nothing in the second
		case langShell:
			// A command substitution: it stays in the code as it is.
			end := strings.IndexByte(l.src[l.i+1:min(len(l.src), l.i+maxStatement)], '`')
			if end < 0 {
				return false
			}
			l.raw(l.src[l.i : l.i+end+2])
			return true
		}
	}
	live, triple := false, false
	switch l.lang {
	case langPython:
		prefix := strings.ToLower(l.lastWordHere())
		live = len(prefix) <= 2 && strings.Contains(prefix, "f")
		triple = strings.HasPrefix(l.src[l.i:], strings.Repeat(string(c), 3))
	case langJS:
	default:
		live = c != '\''
	}
	q := string(c)
	if triple {
		q = strings.Repeat(q, 3)
	}
	from := l.i + len(q)
	limit := l.lineEnd
	if triple || l.lang != langPython && l.lang != langJS {
		limit = len(l.src)
	}
	end := l.stringEnd(from, limit, q)
	if end < 0 {
		return false
	}
	alone := len(l.text) == 0 || l.lang == langPython && len(l.text) <= 2 && len(l.lastWordHere()) == len(l.text)
	for k := range q {
		l.put(q[k])
	}
	l.literal(l.src[from:end], live, c == '`')
	for range q {
		l.text, l.code = append(l.text, c), append(l.code, c)
	}
	nl := strings.Count(l.src[from:end], "\n")
	l.line += nl
	l.i = end + len(q)
	if nl > 0 {
		l.measureLine()
	}
	if alone && l.lang == langPython && l.top() == 'B' {
		rest := strings.TrimLeft(l.src[l.i:l.lineEnd], " \t\r;")
		if rest == "" || rest[0] == '#' {
			l.end(-1)
			if n := len(l.stmts); n > 0 {
				l.stmts[n-1].doc = true
			}
		}
	}
	return true
}

// lastWordHere is the word that ends right before the current byte, without a blank between.
func (l *lexer) lastWordHere() string {
	if len(l.code) > 0 && l.code[len(l.code)-1] == ' ' {
		return ""
	}
	return l.lastWord()
}

// stringEnd returns where the closing quote q of a string stands, -1 when it does not close.
func (l *lexer) stringEnd(from, limit int, q string) int {
	escape := byte('\\')
	if l.lang == langPowerShell {
		escape = '`'
	}
	noEscape := q == "'" && (l.lang == langShell || l.lang == langPowerShell)
	depth := 0
	// A quote left open in prose must not run on for pages.
	if len(q) == 1 && limit-from > maxOpenString {
		limit = max(l.lineEnd, from+maxOpenString)
	}
	limit = min(limit, len(l.src))
	if l.wasted > maxWasted {
		return -1
	}
	for i := from; i < limit; i++ {
		c := l.src[i]
		switch {
		case c == escape && !noEscape:
			i++
		case c == '$' && q == `"` && l.lang == langShell && i+1 < limit && l.src[i+1] == '(':
			depth++
			i++
		case depth > 0 && c == '(':
			depth++
		case depth > 0 && c == ')':
			depth--
		case depth > 0 && c == '\'':
			if n := strings.IndexByte(l.src[i+1:limit], '\''); n >= 0 {
				i += n + 1
			}
		case depth > 0 && c == '"':
			// A string inside a substitution.
			if n := strings.IndexByte(l.src[i+1:limit], '"'); n >= 0 {
				i += n + 1
			}
		case c == q[0] && strings.HasPrefix(l.src[i:], q):
			return i
		}
	}
	l.wasted += max(0, limit-from)
	return -1
}

const (
	// maxOpenString is how far the end of a string is looked for.
	maxOpenString = 64 << 10
	maxWasted     = 8 << 20
)

// literal appends the content of a string.
func (l *lexer) literal(content string, live, command bool) {
	start := len(l.text)
	kept := content
	if len(kept) > maxLiteral {
		kept = kept[:maxLiteral]
	}
	l.text = append(l.text, kept...)
	if live {
		l.code = appendLive(l.code, kept, l.lang)
	} else {
		l.code = appendHidden(l.code, kept)
	}
	for i := start; i < len(l.text); i++ {
		if l.text[i] == '\n' || l.text[i] == '\r' || l.text[i] == '\t' {
			l.text[i] = ' '
		}
	}
	l.lits = append(l.lits, literal{start: start, end: len(l.text), content: content, live: live, command: command})
}

// appendHidden appends strByte for each byte, but for a name put between two refBytes.
func appendHidden(code []byte, s string) []byte {
	if strings.IndexByte(s, refByte) < 0 {
		for range len(s) {
			code = append(code, strByte)
		}
		return code
	}
	ref := false
	for i := range len(s) {
		if s[i] == refByte {
			ref = !ref
			code = append(code, refByte)
		} else if ref {
			code = append(code, s[i])
		} else {
			code = append(code, strByte)
		}
	}
	return code
}

// appendLive appends a string whose names are replaced by their values: the names stay.
func appendLive(code []byte, s string, lang scriptLang) []byte {
	for i := 0; i < len(s); {
		n := 0
		switch lang {
		case langPython:
			if s[i] == '{' {
				if i+1 < len(s) && s[i+1] == '{' {
					code = append(code, strByte, strByte)
					i += 2
					continue
				}
				n = bracketEnd(s, i)
			}
		case langRuby:
			if s[i] == '#' && i+1 < len(s) && s[i+1] == '{' {
				n = 1 + bracketEnd(s, i+1)
			}
		default:
			switch {
			case s[i] == '\\':
				code = append(code, strByte)
				if i+1 < len(s) {
					code = append(code, strByte)
				}
				i += 2
				continue
			case s[i] == '$' && i+1 < len(s) && (s[i+1] == '(' || s[i+1] == '{'):
				n = 1 + bracketEnd(s, i+1)
			case (s[i] == '$' || s[i] == '@' && lang == langPerl) && i+1 < len(s) && isNameByte(s[i+1]):
				n = 2
				for i+n < len(s) && (isNameByte(s[i+n]) || s[i+n] == ':' && lang == langPowerShell) {
					n++
				}
			case s[i] == '`' && lang == langShell:
				if e := strings.IndexByte(s[i+1:], '`'); e >= 0 {
					n = e + 2
				}
			case s[i] == refByte:
				if e := strings.IndexByte(s[i+1:], refByte); e >= 0 {
					n = e + 2
				}
			}
		}
		if n <= 0 {
			code = append(code, strByte)
			i++
			continue
		}
		n = min(n, len(s)-i)
		code = append(code, s[i:i+n]...)
		i += n
	}
	return code
}

// bracketEnd returns the length of the bracketed text that starts at i, quotes inside respected;
// the bracket alone when it does not close.
func bracketEnd(s string, i int) int {
	open, closing := s[i], byte(')')
	switch open {
	case '{':
		closing = '}'
	case '[':
		closing = ']'
	}
	depth := 0
	for k := i; k < min(len(s), i+maxLiveName); k++ {
		switch s[k] {
		case '\\':
			k++
		case '\'', '"':
			if n := strings.IndexByte(s[k+1:], s[k]); n >= 0 {
				k += n + 1
			}
		case open:
			depth++
		case closing:
			depth--
			if depth == 0 {
				return k - i + 1
			}
		}
	}
	return 1
}

// maxLiveName bounds an expression inside a string.
const maxLiveName = 1024

// raw appends text as code.
func (l *lexer) raw(s string) {
	for k := range len(s) {
		if s[k] == '\n' {
			l.put(' ')
			l.line++
		} else {
			l.put(s[k])
		}
		l.i++
	}
	if l.i > l.lineEnd {
		l.measureLine()
	}
}

// template reads the text of a template string up to an expression or its end.
func (l *lexer) template() {
	from := l.i
	for l.i < len(l.src) {
		switch c := l.src[l.i]; {
		case c == '\\':
			l.i = min(len(l.src), l.i+2)
			continue
		case c == '`':
			start := l.stack[len(l.stack)-1].scope
			l.templateText(from, l.i)
			l.lits = append(l.lits, literal{start: min(start, len(l.text)), end: len(l.text), live: true, content: string(l.text[min(start, len(l.text)):])})
			l.text, l.code = append(l.text, '`'), append(l.code, '`')
			l.stack = l.stack[:len(l.stack)-1]
			l.i++
			return
		case c == '$' && l.i+1 < len(l.src) && l.src[l.i+1] == '{':
			l.templateText(from, l.i)
			l.text, l.code = append(l.text, "${"...), append(l.code, "${"...)
			l.stack = append(l.stack, frame{ch: 'E'})
			l.i += 2
			return
		}
		l.i++
	}
	l.templateText(from, l.i)
}

func (l *lexer) templateText(from, to int) {
	s := l.src[from:to]
	if n := strings.Count(s, "\n"); n > 0 {
		l.line += n
		// A long template (a page, a style sheet) is no statement that goes on for its lines.
		l.start = max(l.start, l.line-maxStatementLines/2)
		i := l.i
		l.measureLine()
		l.i = i
	}
	room := max(0, maxStatement-len(l.text))
	s = s[:min(len(s), room)]
	at := len(l.text)
	l.text = append(l.text, s...)
	for i := at; i < len(l.text); i++ {
		if l.text[i] < ' ' && l.text[i] != refByte {
			l.text[i] = ' '
		}
	}
	l.code = appendHidden(l.code, s)
}

// regexp skips a regular expression of JavaScript: its quotes and brackets are no code.
func (l *lexer) regexp() bool {
	last := l.lastCode()
	if last != 0 && strings.IndexByte("(,=:[!&|?{};+>~", last) < 0 {
		switch l.lastWord() {
		case "return", "typeof", "case", "in", "of":
		default:
			return false
		}
	}
	class := false
	for i := l.i + 1; i < l.lineEnd && i < l.i+4096; i++ {
		switch c := l.src[i]; {
		case c == '\\':
			i++
		case c == '[':
			class = true
		case c == ']':
			class = false
		case c == '/' && !class:
			l.put('/')
			l.literal(l.src[l.i+1:i], false, false)
			l.text, l.code = append(l.text, '/'), append(l.code, '/')
			l.i = i + 1
			return true
		}
	}
	return false
}

// heredocStart reads the opening of a here-document: <<EOF, <<-'EOF', <<~EOF, <<<EOF of PHP.
func (l *lexer) heredocStart() bool {
	s := l.src[l.i:l.lineEnd]
	if !strings.HasPrefix(s, "<<") || strings.HasPrefix(s, "<<=") {
		return false
	}
	rest := s[2:]
	if strings.HasPrefix(rest, "<") {
		if l.lang != langPHP {
			l.raw("<<<")
			return true
		}
		rest = rest[1:]
	} else if l.lang == langPHP {
		return false
	}
	h := heredoc{live: true}
	if rest != "" && (rest[0] == '-' || rest[0] == '~') {
		h.indent = true
		rest = rest[1:]
	}
	if l.lang == langShell || l.lang == langPHP {
		rest = strings.TrimLeft(rest, " \t")
	}
	if rest != "" && (rest[0] == '\'' || rest[0] == '"' || rest[0] == '\\') {
		h.live = rest[0] == '"'
		rest = rest[1:]
	}
	n := 0
	for n < len(rest) && isNameByte(rest[n]) {
		n++
	}
	if n == 0 || rest[0] >= '0' && rest[0] <= '9' {
		return false
	}
	h.end = rest[:n]
	rest = rest[n:]
	if rest != "" && (rest[0] == '\'' || rest[0] == '"') {
		rest = rest[1:]
	}
	l.heredocs = append(l.heredocs, h)
	l.put(' ')
	l.i = l.lineEnd - len(rest)
	return true
}

// readHeredocs reads the documents opened on the line that just ended.
func (l *lexer) readHeredocs() {
	for _, h := range l.heredocs {
		from, to := l.i, -1
		if l.wasted > maxWasted {
			break
		}
		for at := l.i; at < len(l.src); {
			nl := strings.IndexByte(l.src[at:], '\n')
			end := len(l.src)
			if nl >= 0 {
				end = at + nl
			}
			line := strings.TrimRight(l.src[at:end], "\r;")
			if h.indent || l.lang == langPHP {
				line = strings.TrimLeft(line, " \t")
			}
			if line == h.end {
				to = at
				l.line += strings.Count(l.src[l.i:min(len(l.src), end+1)], "\n")
				l.i = min(len(l.src), end+1)
				break
			}
			if nl < 0 {
				break
			}
			at = end + 1
		}
		if to < 0 {
			l.wasted += len(l.src) - from
			continue // no end: no here-document
		}
		l.put(' ')
		if len(l.text) == 0 {
			continue
		}
		l.literal(l.src[from:to], h.live, false)
		l.lits[len(l.lits)-1].heredoc = true
	}
	l.heredocs = nil
	// newline counts one more line.
	l.line--
}

// blockWords start a statement whose brace opens a block.
var blockWords = map[string]bool{
	"function": true, "async": true, "class": true, "interface": true, "if": true, "for": true, "foreach": true, "while": true,
	"switch": true, "namespace": true, "module": true, "enum": true, "struct": true, "func": true, "fn": true, "impl": true,
	"sub": true, "try": true, "else": true, "elseif": true, "do": true, "finally": true, "catch": true, "unless": true,
	"public": true, "private": true, "protected": true, "static": true, "filter": true, "process": true, "begin": true, "end": true,
	"get": true, "set": true, "constructor": true, "abstract": true, "override": true, "declare": true, "param": false,
}

func (l *lexer) openBrace() {
	last := l.lastCode()
	n := len(l.code)
	arrow := n >= 2 && last == '>' && strings.HasSuffix(strings.TrimRight(string(l.code[max(0, n-4):]), " "), "=>")
	block := false
	switch {
	case l.lang == langPython:
	case last == '$' && l.lang != langJS && n > 0 && l.code[n-1] == '$', l.lang == langShell && last != 0 && n > 0 && l.code[n-1] != ' ' && l.code[n-1] != ')':
		// ${name}, a{b,c}
	case last == 0 || last == ')' && l.lang != langPowerShell || arrow:
		block = true
	case last == ')':
		block = l.top() == 'B'
	case l.top() == 'B' || last != '(' && last != ',' && last != '=' && last != ':' && last != '[' && last != '?':
		word := firstWord(l.code)
		if word == "export" || word == "default" {
			word = firstWord([]byte(strings.TrimPrefix(strings.TrimPrefix(string(l.code), "export "), "default ")))
		}
		block = blockWords[word] && last != '=' || typedHeader(l.code) || blockWords[l.lastWord()]
	}
	if !block {
		l.stack = append(l.stack, frame{ch: '{'})
		l.put('{')
		l.i++
		return
	}
	outer := l.cur
	opens := -1
	name, params, fn := "", []string(nil), false
	if last != 0 {
		name, params, fn = functionHeader(string(l.code), l.lang)
	}
	if fn {
		l.scopes = append(l.scopes, scriptScope{parent: outer, name: name, params: params})
		opens = len(l.scopes) - 1
	}
	l.end(opens)
	if fn {
		l.cur = opens
	}
	l.stack = append(l.stack, frame{ch: 'B', scope: outer})
	l.i++
}

// typedHeader reports a function header that ends in the type of its result: f(a: T): R {
func typedHeader(code []byte) bool {
	s := string(code[max(0, len(code)-300):])
	i := strings.LastIndex(s, ")")
	if i < 0 {
		return false
	}
	rest := strings.TrimSpace(s[i+1:])
	return strings.HasPrefix(rest, ":") && !strings.ContainsAny(rest, "=(\x01") || strings.HasPrefix(rest, "->")
}

func firstWord(code []byte) string {
	i := 0
	for i < len(code) && code[i] == ' ' {
		i++
	}
	j := i
	for j < len(code) && isNameByte(code[j]) {
		j++
	}
	return strings.ToLower(string(code[i:j]))
}

func (l *lexer) closeBracket(c byte) {
	top := l.top()
	if c == '}' && (top == 'E' || top == 'T') {
		l.text, l.code = append(l.text, '}'), append(l.code, '}')
		l.stack = l.stack[:len(l.stack)-1]
		l.i++
		return
	}
	if c == '}' {
		// The nearest brace: brackets left open before it were none.
		k := len(l.stack) - 1
		for k >= 0 && l.stack[k].ch != 'B' && l.stack[k].ch != '{' && l.stack[k].ch != 'E' {
			k--
		}
		if k >= 0 && l.stack[k].ch == 'B' {
			l.end(-1)
			l.cur = l.stack[k].scope
			l.stack = l.stack[:k]
			l.i++
			return
		}
		if k >= 0 {
			l.stack = l.stack[:k]
		}
	} else if top == '(' && c == ')' || top == '[' && c == ']' {
		l.stack = l.stack[:len(l.stack)-1]
	}
	l.put(c)
	l.i++
}

// end finishes the statement; opens is the function it is the header of, or -1.
func (l *lexer) end(opens int) {
	for len(l.text) > 0 && l.text[len(l.text)-1] == ' ' && l.code[len(l.code)-1] == ' ' {
		l.text, l.code = l.text[:len(l.text)-1], l.code[:len(l.code)-1]
	}
	if len(l.text) == 0 {
		l.lits = nil
		l.text, l.code = l.text[:0], l.code[:0]
		return
	}
	for i := range l.lits {
		l.lits[i].start, l.lits[i].end = min(l.lits[i].start, len(l.text)), min(l.lits[i].end, len(l.text))
	}
	joinSelf(l.text, l.code)
	st := statement{text: string(l.text), code: string(l.code), line: l.start, scope: l.cur, opens: opens, lits: l.lits, packed: l.packed}
	st.words = wordsOf(st.text)
	indent := l.inden
	l.text, l.code, l.lits = l.text[:0], l.code[:0], nil
	if l.lang != langPython && l.lang != langRuby {
		if l.lang == langJS && strings.IndexByte(st.code, ',') >= 0 {
			// let a = x, b = y are two statements.
			parts := argRanges(st.code, 0, len(st.code))
			parts = wholeTypes(st.code, parts)
			for _, r := range parts[:len(parts)-1] {
				if r[1] > r[0] {
					l.stmts = append(l.stmts, st.slice(r[0], r[1]))
				}
			}
			if last := parts[len(parts)-1]; last[0] > 0 && last[1] == len(st.code) && last[1] > last[0] {
				opens := st.opens
				st = st.slice(last[0], last[1])
				st.opens = opens
			}
		}
		l.stmts = append(l.stmts, st)
		return
	}
	for n := len(l.blocks); n > 0 && indent <= l.blocks[n-1].indent; n-- {
		l.cur = l.blocks[n-1].parent
		l.blocks = l.blocks[:n-1]
	}
	st.scope = l.cur
	head, body := st, statement{}
	if l.lang == langPython {
		head, body = splitCompound(st)
	}
	if name, params, fn := functionHeader(head.code, l.lang); fn {
		l.scopes = append(l.scopes, scriptScope{parent: l.cur, name: name, params: params})
		head.opens = len(l.scopes) - 1
		l.blocks = append(l.blocks, indentBlock{indent: indent, scope: head.opens, parent: l.cur})
		l.cur = head.opens
	}
	l.stmts = append(l.stmts, head)
	if body.text != "" {
		body.scope = l.cur
		l.stmts = append(l.stmts, body)
	}
}

// typedName is a declaration cut inside the brackets of its type: const x: Record<string
var typedName = regexp.MustCompile(`^\s*(?:export\s+)?(?:const|let|var)\s+[\w$]+\s*:[^=<]*<[^=>]*$`)

// wholeTypes joins the parts of a statement that a comma inside a type has cut.
func wholeTypes(code string, parts [][2]int) [][2]int {
	if !typedName.MatchString(code[parts[0][0]:parts[0][1]]) {
		return parts
	}
	out := parts[:1]
	for k, r := range parts[1:] {
		open := &out[len(out)-1]
		if k < 6 && strings.IndexByte(code[open[0]:open[1]], '=') < 0 && strings.Count(code[open[0]:open[1]], "<") > strings.Count(code[open[0]:open[1]], ">") {
			open[1] = r[1]
			continue
		}
		out = append(out, r)
	}
	return out
}

// joinSelf writes the fields of an object as names of their own: self.key is the name self_key.
func joinSelf(text, code []byte) {
	for i := 0; i+4 < len(code); i++ {
		if code[i] != 's' && code[i] != 'c' && code[i] != 't' || i > 0 && (isNameByte(code[i-1]) || code[i-1] == '.') {
			continue
		}
		for _, w := range [...]string{"self.", "this.", "cls."} {
			if len(code)-i > len(w) && string(code[i:i+len(w)]) == w && isNameByte(code[i+len(w)]) {
				text[i+len(w)-1], code[i+len(w)-1] = '_', '_'
			}
		}
	}
}

// compoundWords start a statement of Python that may hold its body on the same line.
var compoundWords = map[string]bool{
	"if": true, "for": true, "while": true, "with": true, "else": true, "elif": true, "try": true, "except": true,
	"finally": true, "def": true, "async": true, "class": true,
}

// splitCompound splits "if x: y" into its header and its body.
func splitCompound(st statement) (head, body statement) {
	if !compoundWords[firstWord([]byte(st.code))] {
		return st, body
	}
	depth := 0
	for i := range len(st.code) {
		switch st.code[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ':':
			if depth > 0 {
				continue
			}
			if strings.TrimSpace(st.code[i+1:]) == "" {
				return st, body
			}
			return st.slice(0, i+1), st.slice(i+1, len(st.code))
		}
	}
	return st, body
}

// slice is a part of a statement as a statement of its own.
func (s *statement) slice(from, to int) statement {
	for from < to && s.code[from] == ' ' {
		from++
	}
	out := *s
	out.text, out.code, out.opens, out.lits = s.text[from:to], s.code[from:to], -1, nil
	for _, lit := range s.lits {
		if lit.start >= from && lit.end <= to {
			lit.start, lit.end = lit.start-from, lit.end-from
			out.lits = append(out.lits, lit)
		}
	}
	out.words = wordsOf(out.text)
	return out
}
