package checks

import (
	"regexp"
	"slices"
	"strings"
)

// The flow of a value through a script: what a name holds after each statement, and what reaches
// the network or something that runs code. A value is marked where it comes from (a place with
// keys, the environment, a decoding, the network), the mark follows assignments, loops, results
// and arguments of functions of the same script, and a new value clears it. Files are followed
// like names, by the path a script writes. Nothing is computed and nothing is run.

type flowKind int

const (
	fromSecret flowKind = iota
	fromEnviron
	fromDecoding
	fromNetwork
	fromSocket
	flowKinds
)

// mark is where a value comes from.
type mark struct {
	place string // the place with keys, as written
	// content: the keys themselves; without it the value is only the path to them.
	content bool
	// weak: a file of the project's own keys, which counts only as a whole.
	weak bool
	// parsed: a field of the value, not the value.
	parsed bool
	// passed: a part that went through a function the rules do not know.
	passed  bool
	source  string // the statement or the string it comes from
	address string
}

type marks [flowKinds]*mark

func (m *marks) any() bool {
	for _, x := range m {
		if x != nil {
			return true
		}
	}
	return false
}

func (m *marks) merge(o marks) {
	for k, x := range o {
		if x != nil && (m[k] == nil || x.content && !m[k].content || m[k].weak && !x.weak) {
			m[k] = x
		}
	}
}

type bound struct {
	marks marks
	at    int
}

type nameIn struct {
	name  string
	scope int
}

// hit is something a script does that is reported.
type hit struct {
	id      string
	line    int
	shown   string // the statement that does it
	place   string
	address string
	source  string // what is decoded
	single  bool   // source and sink in one statement
	unsure  bool   // nobody can tell from the script whether the receiver is the network
}

type flow struct {
	*script
	names     map[nameIn]bound
	marked    map[string]bool // names marked in any function: a cheap test
	results   map[string]marks
	pins      map[nameIn]marks
	funcs     map[string]int  // the functions of the script by name
	declared  map[nameIn]int  // where a name set in a function belongs
	wraps     map[string]bool // the shell functions that run their arguments as a command
	texts     map[string]string
	lists     map[nameIn]string // the command lines held by names of lists
	paths     map[string]string // the last string a name of a path was put together from
	numbers   map[string]bool   // the names of lists of numbers
	scripts   map[string]bool   // the names whose text is worth reading as a script
	urls      map[string]string
	files     map[string]string // an open file by the name it is written through
	written   []string          // the names of files that got a marked value
	folder    map[string]string // the folder a path was joined from, by the name of the path
	home      map[string]bool   // connections to this computer
	hits      []hit
	devices   bool                  // a name holds a network device of the shell
	places    map[string]foundPlace // what placeOf said of a text
	leaks     bool                  // a name holds keys or the environment
	keeps     bool                  // the script names keys or the whole environment
	at        int
	changed   bool
	depth     int
	quiet     bool // looking at what a command gives out, not at what it does
	steps     *int
	binder    *binder
	clients   map[string]thing // what the methods of the script make of their objects
	test      uint8            // 0 not looked at; 1 looked at, 2 code of a test, 4 the network is replaced
	server    uint8            // 0 not looked at, 1 none, 2 open to other computers
	outgoing  bool             // the script connects to another computer
	runners   map[string]bool  // the names the modules that start programs gave the script
	redefined map[string]bool  // the names of the language the script gave to functions of its own
}

const (
	// maxFlowPasses bounds how often a script is read again when a function got a new argument
	// or a new result.
	maxFlowPasses = 4
	// maxFullStatements is the size past which a script is read again only once.
	maxFullStatements = 20_000
	// maxPackedDistance bounds how far a name of a very long line, or one of one or two
	// letters, is followed (statements): such names are used again for other things.
	maxPackedDistance = 40
	// maxFlowDepth bounds scripts inside strings of scripts.
	maxFlowDepth = 4
	// maxFlowSteps bounds the statements looked at for one file, all readings together.
	maxFlowSteps = 3_000_000
	maxHits      = 40
	// maxWritten bounds the files followed.
	maxWritten = 64
)

// flowOf follows a script and returns what it does.
func flowOf(text string, lang scriptLang, depth int, steps *int) []hit {
	return flowOfScript(readScript(text, lang), text, depth, steps)
}

func flowOfScript(s *script, text string, depth int, steps *int) []hit {
	f := &flow{script: s, depth: depth, steps: steps,
		names: map[nameIn]bound{}, marked: map[string]bool{}, results: map[string]marks{}, pins: map[nameIn]marks{},
		funcs: map[string]int{}, texts: map[string]string{}, lists: map[nameIn]string{}, paths: map[string]string{}, wraps: map[string]bool{}, places: map[string]foundPlace{}, declared: map[nameIn]int{}, scripts: map[string]bool{}, numbers: map[string]bool{}, urls: map[string]string{}, files: map[string]string{}, folder: map[string]string{}, home: map[string]bool{}}
	if s.lang == langPython && strings.Contains(text, "def e") {
		f.redefined = map[string]bool{}
		for _, m := range pythonOwn.FindAllStringSubmatch(text, 4) {
			f.redefined[m[1]] = true
		}
	}
	f.prepare()
	passes := maxFlowPasses
	if len(s.stmts) > maxFullStatements {
		passes = 2
	}
	for range passes {
		f.changed = false
		f.hits = f.hits[:0]
		for i := range s.stmts {
			if *steps++; *steps > maxFlowSteps || len(f.hits) >= maxHits {
				return f.hits
			}
			f.at = i
			f.statement(&s.stmts[i])
		}
		if !f.changed {
			break
		}
	}
	f.remoteShells()
	return f.hits
}

// prepare rewrites the names of modules and collects the constants and the functions.
func (f *flow) prepare() {
	f.collectRunners()
	names, classes := f.collectAliases()
	if len(classes) > 0 {
		f.connections(names, classes)
	}
	for i := range f.stmts {
		st := &f.stmts[i]
		if st.doc {
			continue
		}
		f.keeps = f.keeps || st.words&(wordSecret|wordEnviron) != 0
		if f.lang != langShell {
			names.apply(st)
			if len(classes) > 0 {
				f.at = i
				names.applyClasses(st, f.binder, classes, i)
			}
		}
		if st.opens >= 0 {
			if n := f.scopes[st.opens].name; n != "" && (!st.packed || len(n) > 2) {
				f.funcs[n] = st.opens
			}
		}
		f.constant(st)
		f.declare(st)
	}
}

var (
	connectCall = regexp.MustCompile(`\b(?:connect|connect_ex|create_connection|createConnection|bind|fsockopen|open|new|Socket)\s*\(`)
	numberList  = regexp.MustCompile(`^\s*(\w+)\s*=\s*[\[(]\s*(?:(?:0x[0-9a-fA-F]+|\d+)\s*,\s*){3}`)
	constantOf  = regexp.MustCompile(`^\s*(?:(?:export|const|let|var|local|readonly|my|our|static|final|public|private)\s+)*\$?([A-Za-z_]\w*)\s*(?::[^=]{0,40})?=\s*`)
)

// connections reads what the clients and connections of a script are given, and sorts out the
// connections to this computer: they keep their names, and nothing of them is a sink.
func (f *flow) connections(names aliases, classes map[string]string) {
	funcs := map[string]int{}
	for i := range f.stmts {
		st := &f.stmts[i]
		if st.opens >= 0 && f.scopes[st.opens].name != "" {
			funcs[f.scopes[st.opens].name] = st.opens
		}
		f.constant(st)
	}
	f.binder = newBinder(f.script, names, funcs)
	for i := range f.stmts {
		st := &f.stmts[i]
		if st.words&wordShell == 0 || !connectCall.MatchString(st.code) {
			continue
		}
		home := unixSocket.MatchString(st.text)
		for _, name := range identOf.FindAllString(st.code, 12) {
			if as := classes[name]; !strings.HasSuffix(as, ".conn") || as == "WebSocket.conn" {
				continue
			}
			if home || staysLocal(st.text+" "+f.known(st, 0, len(st.code))) {
				f.home[name] = true
			}
		}
	}
	for name := range f.home {
		delete(classes, name)
	}
	for _, as := range classes {
		f.outgoing = f.outgoing || as == "socket.conn" || as == "net.conn"
	}
}

// unixSocket is a connection to a program of the same computer by a path.
var unixSocket = regexp.MustCompile(`\bAF_UNIX\b|\bUNIXSocket\b|\b(?:connect|createConnection)\s*\(\s*["'\x60]/|\bpath\s*:`)

func staysLocal(text string) bool { return localWord.MatchString(text) && !otherIP(text) }

func otherIP(text string) bool {
	for _, ip := range bareIP.FindAllString(text, 4) {
		if !strings.HasPrefix(ip, "127.") && ip != "0.0.0.0" {
			return true
		}
	}
	return false
}

// mayBeAddress is the cheap test of localWord and bareIP.
func mayBeAddress(text string) bool {
	for i := 1; i+1 < len(text); i++ {
		if text[i] == '.' && text[i-1] >= '0' && text[i-1] <= '9' && text[i+1] >= '0' && text[i+1] <= '9' {
			return true
		}
	}
	return strings.Contains(text, "::1") || containsFold(text, "localhost", "host.docker")
}

// constant keeps a name set to a string: its text, which may be a script run later, and the
// addresses in it.
func (f *flow) constant(st *statement) {
	if len(st.lits) == 0 && f.lang == langPython && st.opens < 0 {
		if m := numberList.FindStringSubmatch(st.code); m != nil {
			f.numbers[m[1]] = true
		}
	}
	if len(st.lits) == 0 && f.lang != langShell || st.opens >= 0 || len(f.texts) > 5000 {
		return
	}
	m := findSubIf(strings.IndexByte(st.code, '=') > 0, constantOf, st.code)
	if m == nil {
		return
	}
	name := st.code[m[2]:m[3]]
	value := st.text[m[1]:]
	if strings.Contains(value, "://") || mayBeAddress(value) && (localWord.MatchString(value) || bareIP.MatchString(value)) {
		if len(value) > 400 {
			value = value[:400]
		}
		f.urls[name] = value
	}
	if f.lang == langShell && strings.HasPrefix(strings.TrimLeft(value, `"'`), "/dev/") {
		f.texts[name] = strings.Trim(value, `"'`)
		f.devices = true
	}
	if len(st.lits) == 1 && st.lits[0].start >= m[1] {
		lit := st.lits[0]
		around := strings.TrimSpace(st.code[m[1]:lit.start]) + strings.TrimSpace(st.code[lit.end:])
		if len(around) <= 9 && !strings.ContainsAny(around, "([{") {
			f.texts[name] = lit.content
			f.scripts[name] = len(lit.content) > 15 && scriptAsks(wordsOf(lit.content))
		}
	}
}

// lookup returns the marks of a name as the statement at f.at sees it.
func (f *flow) lookup(st *statement, name string) marks {
	if !f.isMarked(name) {
		return marks{}
	}
	if f.lang == langShell && (name == "@" || name == "*" || len(name) == 1 && name[0] >= '1' && name[0] <= '9') {
		return f.pins[nameIn{name, st.scope}]
	}
	if f.lang == langShell || shared(name) {
		if b, ok := f.names[nameIn{name, 0}]; ok {
			return b.marks
		}
		// A field set in the body of the class.
		return f.names[nameIn{bareName(name), 0}].marks
	}
	for scope := st.scope; scope >= 0; scope = f.scopes[scope].parent {
		if b, ok := f.names[nameIn{name, scope}]; ok {
			if (st.packed || len(name) <= 2) && f.at-b.at > maxPackedDistance || st.packed && len(name) <= 2 && scope != st.scope {
				return marks{}
			}
			return b.marks
		}
		if scope == 0 {
			break
		}
		for _, p := range f.scopes[scope].params {
			if p == name {
				return f.pins[nameIn{name, scope}]
			}
		}
	}
	return marks{}
}

func (f *flow) isMarked(name string) bool {
	return f.marked[name] || shared(name) && f.marked[bareName(name)]
}

// shared reports a field of an object: every method sees it.
func shared(name string) bool {
	return strings.HasPrefix(name, "self_") || strings.HasPrefix(name, "this_") || strings.HasPrefix(name, "cls_")
}

// set gives a name a new value; add keeps what it held.
func (f *flow) set(st *statement, name string, m marks, add bool) {
	if name == "" || name == "_" {
		return
	}
	if !m.any() {
		if !add && f.marked[name] {
			f.names[nameIn{name, f.scopeOf(st, name)}] = bound{at: f.at}
		}
		return
	}
	f.noteKeys(m)
	scope := f.scopeOf(st, name)
	if add {
		m.merge(f.lookup(st, name))
		// A value collected in a callback lands in the name of the function around it.
		for s := st.scope; s > 0; s = f.scopes[s].parent {
			if _, ok := f.names[nameIn{name, s}]; ok {
				scope = s
				break
			}
			if !st.packed && s == st.scope && f.lang == langJS && !slices.Contains(f.scopes[s].params, name) {
				scope = f.scopes[s].parent
			}
		}
	}
	f.marked[name] = true
	f.names[nameIn{name, scope}] = bound{marks: m, at: f.at}
	if home, ok := f.declaredIn(st, name); ok && home != scope {
		f.names[nameIn{name, home}] = bound{marks: m, at: f.at}
	}
}

var (
	declaresOnly = regexp.MustCompile(`^\s*(?:let|var)\s+([\w$]+)\s*(?::[^=]*)?$`)
	globalOnly   = regexp.MustCompile(`^\s*global\s+([\w, ]+)$`)
	declares     = regexp.MustCompile(`^\s*(?:const|let|var|for)\b`)
)

// declare keeps the names declared in one place to be set in another: "let code" outside a
// function, "global code" inside one.
func (f *flow) declare(st *statement) {
	switch f.lang {
	case langJS:
		if m := declaresOnly.FindStringSubmatch(st.code); m != nil && (!st.packed || len(m[1]) > 2) {
			f.declared[nameIn{m[1], st.scope}] = st.scope
		}
	case langPython:
		if m := globalOnly.FindStringSubmatch(st.code); m != nil {
			for _, name := range identOf.FindAllString(m[1], 20) {
				f.declared[nameIn{name, st.scope}] = 0
			}
		}
	}
}

// declaredIn returns the function a name set by a statement belongs to, when another one
// declares it.
func (f *flow) declaredIn(st *statement, name string) (int, bool) {
	if len(f.declared) == 0 || declares.MatchString(st.code) {
		return 0, false
	}
	for s := st.scope; ; s = f.scopes[s].parent {
		if home, ok := f.declared[nameIn{name, s}]; ok {
			return home, true
		}
		if s <= 0 || slices.Contains(f.scopes[s].params, name) || f.lang == langPython {
			return 0, false
		}
	}
}

type foundPlace struct {
	place    string
	weak, ok bool
}

// placeOf is the function of this name with a memory: the same texts are looked at several times.
func (f *flow) placeOf(text string) (place string, weak, ok bool) {
	if p, known := f.places[text]; known {
		return p.place, p.weak, p.ok
	}
	place, weak, ok = placeOf(text)
	if len(f.places) < 4096 && len(text) < 1024 {
		f.places[text] = foundPlace{place, weak, ok}
	}
	return place, weak, ok
}

// keepFile marks a file by its key.
func (f *flow) keepFile(key string, m marks) {
	if !f.marked[key] && len(f.written) < maxWritten {
		f.written = append(f.written, key[1:])
	}
	f.noteKeys(m)
	f.marked[key] = true
	f.names[nameIn{key, 0}] = bound{marks: m, at: f.at}
}

func (f *flow) noteKeys(m marks) { f.leaks = f.leaks || m[fromSecret] != nil || m[fromEnviron] != nil }

func (f *flow) scopeOf(st *statement, name string) int {
	if f.lang == langShell || shared(name) {
		return 0
	}
	return st.scope
}

func (f *flow) report(h hit, st *statement) {
	if len(f.hits) >= maxHits {
		return
	}
	h.line = st.line
	h.shown = st.text
	f.hits = append(f.hits, h)
}

var (
	assignmentOf = regexp.MustCompile(`^\s*(?:(?:export|const|let|var|local|readonly|declare|my|our|global|private|static|public|final|auto)\s+)*(\$?[A-Za-z_][\w$]*|[\[{(][^=]{0,200}[\]})]|[A-Za-z_]\w*(?:\s*,\s*\w+)+)((?:\[[^\]]*\]|(?:\.|->)\w+)*)\s*(?::\s*[\w\[\], .|<>]+?)?\s*(\+|\||\?\?|\|\||\.|:)?=\s*([^=~>\s].*)$`)
	loopOf       = regexp.MustCompile(`^\s*(?:async\s+)?for(?:each)?\s*(?:await\s*)?\(?\s*(?:const\s+|let\s+|var\s+|my\s+)?(.*?)\s+(?:in|of|as)\s+(.*)$`)
	withAsOf     = regexp.MustCompile(`^\s*(?:async\s+)?with\s+(.*)$`)
	asName       = regexp.MustCompile(`\s+as\s+\(?(\w+)`)
	growsName    = regexp.MustCompile(`(?:^|[^\w.])\$?([A-Za-z_]\w*)(?:\.\w+)?\.(?:append|update|extend|push|add|insert|set|setdefault|add_header|setHeader|set_header|putheader|concat|unshift|writestr|attach|set_payload)\s*\(`)
	returnOf     = regexp.MustCompile(`^\s*(?:return|yield)\b(.*)$|^\s*(?:resolve|callback|cb|done)\s*\((.*)$`)
	callOf       = regexp.MustCompile(`(?:^|[^\w.$])((?:self_|this_|cls_)?[A-Za-z_]\w*)\s*\(`)
	identOf      = regexp.MustCompile(`[A-Za-z_]\w*`)
	condOf       = regexp.MustCompile(`^\s*(?:if|unless)\b`)
)

// statement follows one statement of a program.
func (f *flow) statement(st *statement) {
	if st.doc {
		return
	}
	if f.lang == langShell {
		f.shellStatement(st)
		return
	}
	if !f.live(st) {
		return
	}
	if st.opens >= 0 {
		f.header(st)
		return
	}
	f.sinks(st)
	f.wholeScripts(st)
	f.assign(st, st)
	if strings.Contains(st.code, "=>") {
		f.arrows(st)
	}
}

// wholeScripts follows the scripts a program holds as strings with a first line of their own
// (#!/bin/sh): they are there to be written out and run.
func (f *flow) wholeScripts(st *statement) {
	for _, lit := range st.lits {
		text := strings.TrimLeft(lit.content, " \r\n\\")
		if len(text) < 40 || !strings.HasPrefix(text, "#!") || !scriptAsks(wordsOf(text)) {
			continue
		}
		lang := scriptLangs("", text)[0]
		if lang == langShell {
			f.command(st, text, nil)
		} else {
			f.inside(st, text, lang)
		}
	}
}

// live reports a statement that can matter: one with a source of its own, one that reads or sets
// a marked name, one that holds a script or a command. Every other one is skipped unread, which
// is what keeps large files cheap.
func (f *flow) live(st *statement) bool {
	if st.source == 0 {
		st.source = 1
		if f.hasSource(st) || holdsScript(st) || f.lang != langShell && startsList(st) {
			st.source = 2
		}
	}
	return st.source == 2 || f.touches(st)
}

// startsList reports a name set to a list with a program that runs what it is given: ["bash"].
func startsList(st *statement) bool {
	return (st.words&wordTool != 0 || hasAny(st.code, "executable", "execPath")) && hasAny(st.code, "= [", "=[") && len(st.text) < maxListText
}

func (f *flow) hasSource(st *statement) bool {
	if st.words&wordSecret != 0 {
		if _, _, ok := f.placeOf(st.text); ok {
			return true
		}
	}
	return st.words&wordEnviron != 0 && (f.findEnviron(st.code) != nil || environFile.MatchString(st.text)) ||
		st.words&wordDecode != 0 && (decodes.MatchString(st.code) || len(f.numbers) > 0 && bytesOfName.MatchString(st.code)) ||
		st.words&wordFetch != 0 && (mayFetch(st.code) && fetches.MatchString(st.code) || mayReceive(st.code) && receives.MatchString(st.code) || strings.Contains(st.code, ".recv") && f.fromAccepted(st, st.code) || maySave(st.code) && saves.MatchString(st.code)) ||
		st.words&wordWrite != 0 && hasAny(st.code, "open", "createWriteStream", "tarfile", "ipfile", "ipFile") && opensFile.MatchString(st.code) ||
		f.keeps && (strings.Contains(st.code, "path.join(") || strings.Contains(st.code, ` / "`) || strings.Contains(st.code, ` / '`) || strings.Contains(st.code, ` / f"`))
}

// holdsScript reports a statement with a command or a script in its strings.
func holdsScript(st *statement) bool {
	if st.words&wordRun != 0 && st.words&wordTool != 0 && len(st.lits) > 0 {
		return true
	}
	for _, lit := range st.lits {
		if lit.command || len(lit.content) > 15 && strings.IndexByte(lit.content, ' ') >= 0 && (st.words&wordRun != 0 || strings.Contains(lit.content, "#!")) && scriptAsks(wordsOf(lit.content)) {
			return true
		}
	}
	return false
}

// touches reports a statement that reads or sets a marked name, or a name of a script.
func (f *flow) touches(st *statement) bool {
	if len(f.marked) == 0 && len(f.scripts) == 0 && len(f.results) == 0 {
		return false
	}
	for _, file := range f.written {
		if strings.Contains(st.text, file) {
			return true
		}
	}
	for i := 0; i < len(st.code); {
		if !isNameByte(st.code[i]) {
			i++
			continue
		}
		j := i
		for j < len(st.code) && isNameByte(st.code[j]) {
			j++
		}
		name := st.code[i:j]
		if f.scripts[name] || len(f.results) > 0 && f.results[bareName(name)] != (marks{}) {
			return true
		}
		if f.isMarked(name) {
			if m := f.lookup(st, name); m.any() || f.lang == langShell || !st.packed {
				return true
			}
		}
		i = j
	}
	return false
}

// holds reports a statement with a name, a result or a file in it that carries one of the marks: a
// cheap test before what it holds is worked out.
func (f *flow) holds(st *statement, kinds ...flowKind) bool {
	has := func(m marks) bool {
		for _, k := range kinds {
			if m[k] != nil {
				return true
			}
		}
		return false
	}
	for _, file := range f.written {
		if strings.Contains(st.text, file) {
			return true
		}
	}
	for i := 0; i < len(st.code); {
		if !isNameByte(st.code[i]) {
			i++
			continue
		}
		j := i
		for j < len(st.code) && isNameByte(st.code[j]) {
			j++
		}
		name := st.code[i:j]
		if len(f.results) > 0 && has(f.results[bareName(name)]) || f.isMarked(name) && has(f.lookup(st, name)) {
			return true
		}
		i = j
	}
	return f.lang == langShell || f.lang == langPowerShell
}

// header follows the header of a function: a callback gets what the call around it holds.
func (f *flow) header(st *statement) {
	f.sinks(st)
	scope := f.scopes[st.opens]
	if len(scope.params) == 0 {
		return
	}
	before := st.code
	if i := strings.LastIndex(before, "("+scope.params[0]); i > 0 {
		before = before[:i]
	} else if i := strings.LastIndex(before, "=>"); i > 0 {
		before = strings.TrimRight(before[:i], " ")
		before = strings.TrimSuffix(before, scope.params[0])
	}
	if !strings.Contains(before, "(") {
		return
	}
	m := f.carry(st, 0, len(before))
	if !m.any() {
		return
	}
	for _, p := range scope.params {
		if st.packed && len(p) <= 2 && !strings.Contains(before, ".then") && !strings.Contains(before, ".on") {
			continue
		}
		f.pin(p, st.opens, m)
	}
}

// pin marks a parameter of a function.
func (f *flow) pin(param string, scope int, m marks) {
	key := nameIn{param, scope}
	old := f.pins[key]
	next := old
	next.merge(m)
	if next != old {
		f.noteKeys(m)
		f.pins[key] = next
		f.marked[param] = true
		f.changed = true
	}
}

// arrows follows the bodies of functions written as expressions: x => use(x).
func (f *flow) arrows(st *statement) {
	from := 0
	for range 16 {
		i := strings.Index(st.code[from:], "=>")
		if i < 0 {
			return
		}
		i += from
		from = i + 2
		_, params, ok := functionHeader(st.code[:i+2], langJS)
		if !ok || len(params) == 0 {
			continue
		}
		head := strings.TrimRight(st.code[:i], " ")
		if k := strings.LastIndex(head, params[0]); k > 0 {
			head = head[:k]
		}
		m := f.carry(st, 0, len(head))
		if !m.any() {
			continue
		}
		// The names live in the body only.
		saved := make([]bound, len(params))
		had := make([]bool, len(params))
		for k, p := range params {
			saved[k], had[k] = f.names[nameIn{p, st.scope}]
			f.marked[p] = true
			f.noteKeys(m)
			f.names[nameIn{p, st.scope}] = bound{marks: m, at: f.at}
		}
		end := i + 2
		depth := 0
	body:
		for ; end < len(st.code); end++ {
			switch st.code[end] {
			case '(', '[', '{':
				depth++
			case ')', ']', '}':
				if depth--; depth < 0 {
					break body
				}
			case ',':
				if depth == 0 {
					break body
				}
			}
		}
		body := st.slice(i+2, end)
		f.sinks(&body)
		f.assign(&body, st)
		for k, p := range params {
			if had[k] {
				f.names[nameIn{p, st.scope}] = saved[k]
			} else {
				delete(f.names, nameIn{p, st.scope})
			}
		}
	}
}

// assign follows what a statement sets.
func (f *flow) assign(st, whole *statement) {
	if m := findSubIf(strings.Contains(st.code, "for"), loopOf, st.code); m != nil {
		if got := partOnly(f.carry(st, m[4], m[5]), marks{}); got.any() {
			for _, name := range identOf.FindAllString(st.code[m[2]:m[3]], 6) {
				f.set(st, name, got, false)
			}
		}
		return
	}
	if m := findSubIf(f.lang == langPython && strings.Contains(st.code, "with"), withAsOf, st.code); m != nil {
		from := m[2]
		for _, as := range asName.FindAllStringSubmatchIndex(st.code[m[2]:], 4) {
			name := st.code[m[2]+as[2] : m[2]+as[3]]
			f.opened(st, name, from, m[2]+as[0])
			f.set(st, name, f.carry(st, from, m[2]+as[0]), false)
			from = m[2] + as[1]
		}
		return
	}
	if condOf.MatchString(st.code) {
		f.narrow(st)
		return
	}
	f.writes(st)
	var m []int
	if strings.IndexByte(st.code, '=') > 0 {
		m = st.place(keptSet, assignmentOf)
	}
	if m != nil && !strings.HasPrefix(strings.TrimSpace(st.code), "if") {
		target := st.code[m[2]:m[3]]
		got := f.value(st, m[8], m[9])
		single := isNameByte(target[len(target)-1]) && !strings.Contains(target, ",")
		if !single && got[fromEnviron] != nil {
			// const {A, B} = process.env takes single variables.
			got[fromEnviron] = nil
		}
		add := m[5] > m[4] || m[6] >= 0
		if add && strings.HasPrefix(strings.TrimLeft(st.code[m[8]:m[9]], " "), "[") {
			// cmd += [file]: the list is not the file.
			got = partOnly(got, marks{})
		}
		if single && f.lang != langShell {
			f.keepList(st, strings.TrimPrefix(target, "$"), m[8], m[9], add)
			if n := len(st.lits); n > 0 {
				f.paths[strings.TrimPrefix(target, "$")] = st.lits[n-1].content
			}
		}
		for _, name := range identOf.FindAllString(target, 12) {
			f.set(st, name, got, add)
		}
		if single && !add && len(st.lits) > 0 && len(st.text) < maxRuleLine {
			if text := f.commandText(st, m[8], m[9]); strings.IndexByte(text, refByte) >= 0 && strings.Contains(text, " ") {
				f.texts[strings.TrimPrefix(target, "$")] = text
			}
		}
		if single {
			if m := joinsPath.FindStringSubmatch(st.code[m[8]:m[9]]); m != nil && m[1]+m[2] != target {
				f.folder[target] = m[1] + m[2]
			}
			f.opened(st, strings.TrimPrefix(target, "$"), m[8], m[9])
		}
	} else if m := findSubIf(mayGrow(st.code), growsName, st.code); m != nil {
		f.growList(st, st.code[m[2]:m[3]], m[1])
		if got := partOnly(f.carry(st, m[1], len(st.code)), marks{}); got.any() {
			f.set(st, st.code[m[2]:m[3]], got, true)
		}
	}
	if m := findSubIf(mayReturn(st.code), returnOf, st.code); m != nil {
		from, to := m[2], m[3]
		if from < 0 {
			from, to = m[4], m[5]
		}
		f.result(st, f.value(st, from, to))
	} else if f.lang == langRuby || f.lang == langPowerShell {
		// The last value of a function is its result.
		if last := f.at + 1; last < len(f.stmts) && f.stmts[last].scope != st.scope && st.scope > 0 {
			f.result(st, f.carry(st, 0, len(st.code)))
		}
	}
	f.calls(st)
}

// mayGrow and mayReturn are the cheap tests of growsName and returnOf.
func mayGrow(code string) bool {
	return hasAny(code, ".append", ".update", ".extend", ".push", ".add", ".insert", ".set", ".put", ".concat", ".unshift", ".write", ".attach")
}

func mayReturn(code string) bool {
	return hasAny(strings.TrimLeft(code, " \t")[:min(8, len(strings.TrimLeft(code, " \t")))], "return", "yield", "resolve", "callback", "cb", "done")
}

// value is what an expression gives to a name, an argument or a result: what it holds, and
// whether it is that value or only made of it.
func (f *flow) value(st *statement, from, to int) marks {
	got := f.carry(st, from, to)
	if got[fromDecoding] == nil && got[fromNetwork] == nil && got[fromSocket] == nil {
		return got
	}
	// A list or a text the value is put into is not the value.
	got = partOnly(got, f.leading(st, from, to))
	if (parsed(got[fromDecoding]) || parsed(got[fromNetwork]) || parsed(got[fromSocket])) && !wholeOnly(st.code[from:to]) {
		got = f.unknownCall(got, st.code[from:to])
	}
	return got
}

func parsed(m *mark) bool { return m != nil && m.parsed }

// unknownCall drops the parts of a value given to a function that gives something else back.
func (f *flow) unknownCall(m marks, code string) marks {
	if parsesText.MatchString(code) {
		return m
	}
	for _, k := range [...]flowKind{fromDecoding, fromNetwork, fromSocket} {
		if m[k] != nil && m[k].parsed && m[k].passed {
			m[k] = nil
		} else if m[k] != nil && m[k].parsed {
			next := *m[k]
			next.passed = true
			m[k] = &next
		}
	}
	return m
}

var parsesText = regexp.MustCompile(`(?i)\b(?:json\.loads?|JSON\.parse|json|text|decode|decompress|b64decode|atob|chr|eval|compile)\s*\(`)

// partOnly marks as parsed what a value holds without being it.
func partOnly(all, itself marks) marks {
	for _, k := range [...]flowKind{fromDecoding, fromNetwork, fromSocket} {
		if all[k] != nil && itself[k] == nil && !all[k].parsed {
			next := *all[k]
			next.parsed = true
			all[k] = &next
		}
	}
	return all
}

// result keeps what the function around a statement returns.
func (f *flow) result(st *statement, m marks) {
	if !m.any() {
		return
	}
	for scope := st.scope; scope > 0; scope = f.scopes[scope].parent {
		name := f.scopes[scope].name
		if name == "" || st.packed && len(name) <= 2 {
			continue
		}
		old := f.results[name]
		next := old
		next.merge(m)
		if next != old {
			f.noteKeys(m)
			f.results[name] = next
			f.changed = true
		}
		return
	}
}

// calls gives the arguments of the calls of the script's own functions to their parameters.
func (f *flow) calls(st *statement) {
	if len(f.funcs) == 0 {
		return
	}
	if !f.callsOwn(st.code) {
		return
	}
	for _, m := range st.places(keptCalls, callOf, 12) {
		name := bareName(st.code[m[2]:m[3]])
		scope, ok := f.funcs[name]
		if !ok || scope == st.scope {
			continue
		}
		params := f.scopes[scope].params
		if len(params) > 0 && (params[0] == "self" || params[0] == "cls") {
			params = params[1:]
		}
		for k, r := range argRanges(st.code, m[1], len(st.code)) {
			if k >= len(params) {
				break
			}
			param := params[k]
			if a := strings.TrimSpace(st.code[r[0]:r[1]]); strings.Contains(a, "=") {
				key, _, _ := strings.Cut(a, "=")
				for _, p := range params {
					if p == strings.TrimSpace(key) {
						param = p
					}
				}
			}
			if got := f.value(st, r[0], r[1]); got.any() {
				f.pin(param, scope, got)
			}
			if text := f.textOf(st, r[0], r[1]); text != "" && f.texts[param] == "" {
				f.texts[param] = text
			}
		}
	}
}

// callsOwn is the cheap test of calls: a function of the script by name, before a bracket.
func (f *flow) callsOwn(code string) bool {
	for i := 0; i < len(code); i++ {
		if code[i] != '(' {
			continue
		}
		j := i
		for j > 0 && code[j-1] == ' ' {
			j--
		}
		if name := lastIdent(code[:j]); name != "" {
			if _, ok := f.funcs[bareName(name)]; ok {
				return true
			}
		}
	}
	return false
}

// bareName is the name of a function without the object of the same script it is called on.
func bareName(name string) string {
	for _, p := range [...]string{"self_", "this_", "cls_"} {
		name = strings.TrimPrefix(name, p)
	}
	return name
}

// textOf returns the string an argument is, "" when it is none.
func (f *flow) textOf(st *statement, from, to int) string {
	for _, lit := range st.lits {
		if lit.start > from && lit.end < to && len(strings.TrimSpace(st.code[from:lit.start]))+len(strings.TrimSpace(st.code[lit.end:to])) <= 8 {
			return lit.content
		}
	}
	return ""
}

var picksSome = regexp.MustCompile(`\.(?:startswith|startsWith|start_with\?)\s*\(\s*["'\x01]|\b\w+\s*(?:==|===)\s*["']|\b\w+\s+in\s+[\[({A-Z]|\.(?:has|includes)\s*\(\s*\w+\s*\)`)

// narrow follows a condition: variables of the environment picked by name are not all of it.
func (f *flow) narrow(st *statement) {
	if st.words&wordCond == 0 || st.place(keptPicks, picksSome) == nil {
		return
	}
	for _, name := range identOf.FindAllString(st.code, 20) {
		m := f.lookup(st, name)
		if m[fromEnviron] == nil {
			continue
		}
		at := m[fromEnviron]
		for key, b := range f.names {
			if key.scope == f.scopeOf(st, name) && b.marks[fromEnviron] == at && f.at-b.at < 6 {
				b.marks[fromEnviron] = nil
				f.names[key] = b
			}
		}
	}
}
