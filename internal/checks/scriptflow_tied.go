package checks

import (
	"regexp"
	"strings"
)

// A connection to another computer followed to a shell. Names are sorted by what they hold: the
// connection (or a number, a file, a stream made of it), what was read from it, a running shell.
// A finding needs one of these:
//
//   - the standard input of a shell is the connection: dup2, stdin=, stdio, reopen, <&3
//   - the connection is piped into the input of a running shell
//   - what is read from the connection is written to the input of a running shell
//   - what is read from the connection is run as a command
//
// The output of a program sent to a connection is a log, not a shell. A program that is no shell
// may talk over a connection: that is how language servers and debuggers work.

// part is what a name is in this.
type part uint8

const (
	noPart    part = iota
	partLink       // the connection
	partWords      // what was read from it
	partShell      // a running shell, or its input
)

type tie struct {
	*flow
	parts map[nameIn]part
	// joined is the statement that made the connection the standard input of this program.
	joined  int
	changed bool
}

var (
	// opensLink opens a connection in the languages whose connections have no name of their own
	// in the rules.
	opensLink = regexp.MustCompile(`(?i)\bIO::Socket::(?:INET6?|SSL|IP)\b|\bsockets\.(?:tcp|udp)client\b|\b(?:TCPSocket|OpenSSL::SSL::SSLSocket)\.(?:new|open)\b|\bp?fsockopen\s*\(|\bstream_socket_client\s*\(|\bsocket_create\s*\(`)
	perlOpens = regexp.MustCompile(`\bconnect\s*\(\s*\$?(\w+)\s*,`)
	// keepsLink makes another handle of the same connection.
	keepsLink = regexp.MustCompile(`(?i)\bfileno\b|\bmakefile\b|\bto_i\b|\bto_io\b|\bdup\b|\bgetstream\b|\bstream(?:reader|writer)\b|\bsslstream\b|\bwrap_socket\b|\bfdopen\b`)
	readsLink = regexp.MustCompile(`(?i)\b(?:recv|recvfrom|gets|fgets|fread|read|readline|readlines|readpartial|readtoend|socket_read|sysread|getstring|stream_get_contents|each_line)\b|<\s*\$?\w+\s*>`)
	// fills reads into the name it is given: stream.Read(buffer, …), sysread(S, $buffer, …).
	fills = regexp.MustCompile(`(?i)\.read(?:async)?\s*\(\s*\$?(\w+)|\b(?:sysread|recv|read)\s*\(?\s*\$?\w+\s*,\s*\$(\w+)`)
	// innerSet sets a name inside a condition: while (cmd = c.gets), while ($line = <$c>).
	innerSet = regexp.MustCompile(`\b(?:while|until|if)\b\s*\(*\s*(?:my\s+)?\$?(\w+)\s*=\s*([^=~].*)$`)
	getsData = regexp.MustCompile(`\.on\s*\(\s*["'][\x01\w]*["']|\.each_line\b|\.addListener\s*\(`)
	blockOf  = regexp.MustCompile(`\|\s*(\w+)\s*\|`)

	joinsInput = regexp.MustCompile(`\bdup2\s*\(|\bopen\s*\(?\s*STDIN\b|\bSTDIN->fdopen\b|(?:\$stdin|\bSTDIN)\.reopen\b|\bcmd\.Stdin\s*=`)
	// onlyOutput are the arguments that give a started program a place for what it says.
	onlyOutput = regexp.MustCompile(`(?:\bstd(?:out|err)["']?|:(?:out|err)|\b(?:out|err))\s*(?:=>|=|:)\s*[\w.$]+(?:\([^()]*\))*`)
	intoInput  = regexp.MustCompile(`\.stdin\.(?:write|end|send|print)\s*\(|\.(?:communicate|sendline)\s*\(|\.standardinput\.write\w*\s*\(`)
	pipesTo    = regexp.MustCompile(`\.pipe\s*\(\s*(\w+)\.stdin\b|\.pipe\s*\(\s*(\w+)\s*[,)]`)
	putsInto   = regexp.MustCompile(`\b(?:fwrite|fputs|syswrite)\s*\(\s*\$?(\w+)\s*[\[,]`)
	startsNow  = regexp.MustCompile(`\bproc_open\s*\(|\bspawn\w*\s*\(|\bPopen3?\s*\(|\bpopen2?e?3?\s*\(|\bOpen3\.|(?i:\bstart-process\b|diagnostics\.process)`)
	pipesOf    = regexp.MustCompile(`\bproc_open\s*\(.*[,(]\s*&?\$?(\w+)\s*(?:,[^,]*)*\)\s*;?\s*$`)
	// runsWords runs a text as a command.
	runsWords = regexp.MustCompile(`(?i:\biex\b|\binvoke-expression\b|\[scriptblock\]::create\s*\(|\.invokescript\s*\()|\b(?:shell_exec|exec|system|passthru|popen|proc_open|qx)\b\s*\(?|\bIO\.popen\s*\(?|\bOpen3\.\w+\s*\(?`)
	asArgs    = regexp.MustCompile(`\btarget\s*=\s*([\w.]+)\s*,\s*args\s*=\s*[\[(]`)
	shellFlag = regexp.MustCompile(`^["'\x60\s(\[]*(?:/\w+)*/?(?:(?:ba|z|da|k)?sh|cmd(?:\.exe)?|powershell(?:\.exe)?)["'\s,]+[-/](?:l?c|command)["'\s,]+$`)
)

// tiedShells looks for a shell of a program tied to a connection.
func (f *flow) tiedShells() {
	server := f.lang == langPython && f.listens()
	if !f.outgoing && !server && !f.opensLinks() {
		return
	}
	t := &tie{flow: f, parts: map[nameIn]part{}, joined: -1}
	for range 3 {
		t.changed = false
		for i := range f.stmts {
			if *f.steps++; *f.steps > maxFlowSteps {
				return
			}
			st := &f.stmts[i]
			if st.doc {
				continue
			}
			f.at = i
			if t.tied(st, i) {
				f.report(hit{id: FileRemoteShell}, st)
				return
			}
			t.follow(st)
		}
		if !t.changed {
			return
		}
	}
}

// opensLinks reports a connection to another computer in a script of Ruby, PHP, Perl or
// PowerShell.
func (f *flow) opensLinks() bool {
	if f.lang == langPython || f.lang == langJS {
		return false
	}
	for i := range f.stmts {
		st := &f.stmts[i]
		if st.words&wordShell != 0 && !st.doc && (opensLink.MatchString(st.code) || perlOpens.MatchString(st.code)) && !f.connectsHome(st) {
			return true
		}
	}
	return false
}

// connectsHome reports a connection to this computer.
func (f *flow) connectsHome(st *statement) bool {
	return staysLocal(st.text+" "+f.known(st, 0, len(st.code))) || unixSocket.MatchString(st.text)
}

func (t *tie) set(st *statement, name string, p part) {
	if name == "" || p == noPart || t.home[name] {
		return
	}
	key := nameIn{name, t.scopeOf(st, name)}
	if t.lang == langPerl || t.lang == langPHP || t.lang == langPowerShell {
		key.scope = 0
	}
	t.setIn(key, p)
}

func (t *tie) setIn(key nameIn, p part) {
	if t.parts[key] == noPart {
		t.parts[key] = p
		t.changed = true
	}
}

func (t *tie) partOf(st *statement, name string) part {
	if p := t.parts[nameIn{name, 0}]; p != noPart && (shared(name) || st.scope == 0) {
		return p
	}
	for scope := st.scope; scope > 0; scope = t.scopes[scope].parent {
		if p := t.parts[nameIn{name, scope}]; p != noPart {
			return p
		}
	}
	return t.parts[nameIn{name, 0}]
}

// holds tells what a part of a statement holds: the first name of this in it.
func (t *tie) holds(st *statement, from, to int) (p part, at int) {
	code := st.code
	for i := from; i < to; {
		if !isNameByte(code[i]) {
			i++
			continue
		}
		j := i
		for j < to && isNameByte(code[j]) {
			j++
		}
		name := code[i:j]
		if (name == "socket" || name == "net") && strings.HasPrefix(code[j:to], ".conn") && (j+5 >= len(code) || !isNameByte(code[j+5])) {
			return partLink, i
		}
		if i == 0 || code[i-1] != '.' {
			if t.server == 2 && strings.HasPrefix(code[j:], ".") && t.acceptedFrom(st, name) {
				return partLink, i
			}
			if p := t.partOf(st, name); p != noPart {
				return p, i
			}
		}
		i = j
	}
	return noPart, -1
}

// value tells what an expression gives.
func (t *tie) value(st *statement, from, to int) part {
	code := st.code[from:to]
	if (t.lang != langPython && t.lang != langJS) && opensLink.MatchString(code) && !t.connectsHome(st) {
		return partLink
	}
	if startsNow.MatchString(code) && t.namesShell(st) {
		return partShell
	}
	p, at := t.holds(st, from, to)
	if p == partLink && picksOne.MatchString(code) {
		return noPart
	}
	switch p {
	case partLink:
		switch rest := st.code[at:to]; {
		case readsLink.MatchString(code) && !keepsLink.MatchString(rest):
			return partWords
		case keepsLink.MatchString(code), strings.Trim(rest, " ;)") == strings.Trim(rest[:min(len(rest), nameEnd(rest))], " ;)"):
			return partLink
		case readsLink.MatchString(code):
			return partWords
		}
		return noPart
	case partWords:
		// An answer that is taken apart is data, not a command.
		if picksOne.MatchString(code) || commandCall.MatchString(code) || runsWords.MatchString(code) {
			return noPart
		}
	}
	return p
}

// nameEnd is the length of the dotted name a code starts with.
func nameEnd(code string) int {
	i := 0
	for i < len(code) && (isNameByte(code[i]) || code[i] == '.') {
		i++
	}
	return i
}

// namesShell reports a statement that names a shell as the program, itself or by a name.
func (t *tie) namesShell(st *statement) bool {
	if shellProgram.MatchString(st.text) || shellInList(st) {
		return true
	}
	for _, name := range identOf.FindAllString(st.code, 12) {
		if text := t.texts[name]; text != "" && len(text) < 200 && shellProgram.MatchString(text) {
			return true
		}
	}
	return false
}

// follow keeps what a statement gives to names.
func (t *tie) follow(st *statement) {
	code := st.code
	if m := fills.FindStringSubmatchIndex(code); m != nil {
		if p, _ := t.holds(st, 0, m[0]+1); p == partLink || m[4] >= 0 {
			if m[2] >= 0 {
				t.set(st, code[m[2]:m[3]], partWords)
			} else if p, _ := t.holds(st, m[0], m[4]); p == partLink {
				t.set(st, code[m[4]:m[5]], partWords)
			}
		}
	}
	if m := perlOpens.FindStringSubmatch(code); m != nil && t.lang == langPerl && !t.connectsHome(st) {
		t.set(st, m[1], partLink)
	}
	if m := pipesOf.FindStringSubmatch(code); m != nil && t.namesShell(st) {
		t.set(st, m[1], partShell)
	}
	if m := innerSet.FindStringSubmatchIndex(code); m != nil {
		t.set(st, code[m[2]:m[3]], t.value(st, m[4], m[5]))
	} else if m := withAsOf.FindStringSubmatchIndex(code); m != nil && t.lang == langPython {
		if as := asName.FindStringSubmatchIndex(code[m[2]:]); as != nil {
			t.set(st, code[m[2]+as[2]:m[2]+as[3]], t.value(st, m[2], m[2]+as[0]))
		}
	} else if i := setsAt(code, 0); i > 0 && st.opens < 0 {
		if m := lastName.FindStringSubmatch(code[:i]); m != nil {
			t.set(st, m[1], t.value(st, i+1, len(code)))
		}
	}
	if m := blockOf.FindStringSubmatchIndex(code); m != nil && t.lang == langRuby {
		if p, _ := t.holds(st, 0, m[0]); p == partLink && getsData.MatchString(code[:m[0]]) {
			t.set(st, code[m[2]:m[3]], partWords)
		}
	}
	if st.opens >= 0 && getsData.MatchString(code) {
		// c.on('data', (d) => …)
		if p, _ := t.holds(st, 0, strings.LastIndex(code, "(")); p == partLink {
			for _, param := range t.scopes[st.opens].params {
				t.setIn(nameIn{param, st.opens}, partWords)
			}
		}
	}
	t.handOver(st)
}

// handOver gives the arguments of a call, or of a thread, to the parameters of a function of the
// script.
func (t *tie) handOver(st *statement) {
	if len(t.funcs) == 0 || st.opens >= 0 {
		return
	}
	give := func(name string, from int) {
		scope, ok := t.funcs[bareName(name)]
		if !ok {
			return
		}
		params := t.scopes[scope].params
		if len(params) > 0 && (params[0] == "self" || params[0] == "cls") {
			params = params[1:]
		}
		for k, r := range argRanges(st.code, from, len(st.code)) {
			if k >= len(params) {
				break
			}
			if p := t.value(st, r[0], r[1]); p != noPart {
				t.setIn(nameIn{params[k], scope}, p)
			}
		}
	}
	for _, m := range callOf.FindAllStringSubmatchIndex(st.code, 8) {
		give(st.code[m[2]:m[3]], m[1])
	}
	if m := asArgs.FindStringSubmatchIndex(st.code); m != nil {
		give(st.code[m[2]:m[3]], m[1])
	}
}

// tied reports the statement that ties a shell to the connection.
func (t *tie) tied(st *statement, at int) bool {
	code := st.code
	if st.words&(wordRun|wordShell|wordNet|wordWrite) == 0 {
		return false
	}
	if p, _ := t.holds(st, 0, len(code)); p == noPart && t.joined < 0 && !hasAny(st.text, "<&", "STDIN", "stdin", "dup2") {
		return false
	}
	inTicks := false
	for _, lit := range st.lits {
		inTicks = inTicks || lit.command
	}
	starts := inTicks || commandCall.MatchString(code) || bareSystem.MatchString(code) || startsNow.MatchString(code) || runsWords.MatchString(code)
	if t.joined >= 0 && at-t.joined <= shellWindow && starts && (t.namesShell(st) || runsVariable.MatchString(code)) {
		return true
	}
	if m := joinsInput.FindStringIndex(code); m != nil {
		if p, _ := t.holds(st, m[1], len(code)); p == partLink || t.namesHandle(st, m[1]) {
			t.joined = at
			return starts && t.namesShell(st) // python -c writes it all on one line
		}
	}
	if starts {
		if shellOnFD.MatchString(st.text) {
			return true
		}
		if t.namesShell(st) {
			i := strings.IndexByte(code, '(') + 1
			rest := *st
			rest.code = onlyOutput.ReplaceAllStringFunc(code, func(m string) string { return strings.Repeat(" ", len(m)) })
			if p, _ := t.holds(&rest, i, len(rest.code)); p == partLink {
				return true
			}
		}
		if t.runsWhatItReads(st) {
			return true
		}
	}
	if m := pipesTo.FindStringSubmatchIndex(code); m != nil {
		name := m[2:4]
		if name[0] < 0 {
			name = m[4:6]
		}
		from, _ := t.holds(st, 0, m[0])
		if from == partLink && t.partOf(st, code[name[0]:name[1]]) == partShell {
			return true
		}
	}
	if m := intoInput.FindStringIndex(code); m != nil {
		from := calledOn(code, m[0])
		if p, _ := t.holds(st, from, m[0]); p == partShell && t.fromLink(st, m[1]) {
			return true
		}
	}
	if m := putsInto.FindStringSubmatchIndex(code); m != nil && t.partOf(st, code[m[2]:m[3]]) == partShell && t.fromLink(st, m[3]) {
		return true
	}
	return false
}

const shellWindow = 40 // statements between joining the streams and starting the shell

// runsVariable runs a value that has no text of its own.
var runsVariable = regexp.MustCompile(`\b(?:system|exec)\s*\(?\s*\$`)

// namesHandle reports the name of a connection in a string: open(STDIN, ">&S").
func (t *tie) namesHandle(st *statement, from int) bool {
	for _, lit := range st.lits {
		if lit.start < from {
			continue
		}
		for _, name := range identOf.FindAllString(lit.content, 2) {
			if t.partOf(st, name) == partLink {
				return true
			}
		}
	}
	return false
}

// fromLink reports a part of a statement that is what the connection said.
func (t *tie) fromLink(st *statement, from int) bool {
	p, at := t.holds(st, from, len(st.code))
	return p == partWords || p == partLink && readsLink.MatchString(st.code[at:])
}

// runsWhatItReads reports a command that is what the connection said: it is the first thing the
// call is given, alone or after "sh -c".
func (t *tie) runsWhatItReads(st *statement) bool {
	for _, lit := range st.lits {
		if p, at := t.holds(st, lit.start, lit.end); lit.command && p == partWords && strings.Trim(st.code[lit.start:at], " #{$") == "" {
			return true // `#{line}`
		}
	}
	for _, re := range []*regexp.Regexp{runsWords, commandCall} {
		for _, loc := range re.FindAllStringIndex(st.code, 4) {
			p, at := t.holds(st, loc[1], len(st.code))
			if p != partWords && (p != partLink || !readsLink.MatchString(st.code[at:])) || at-loc[1] > 60 {
				continue
			}
			before := strings.Trim(st.code[loc[1]:at], " ([{\"'$#@&\x60")
			if before == "" || shellFlag.MatchString(st.text[loc[1]:at]+" ") || leadsData.MatchString(before) {
				return true
			}
		}
	}
	return false
}

// leadsData are the calls around a value that leave it the same command.
var leadsData = regexp.MustCompile(`^(?:(?:str|String|trim|rtrim|chop|bytes|shlex\.split)\s*\(\s*\$?)+$`)
