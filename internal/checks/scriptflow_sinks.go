package checks

import (
	"regexp"
	"slices"
	"strings"
)

// What sends a value to the network, and what runs it as code or as a command.

var (
	// netCall is a call that sends its arguments, up to its opening bracket.
	netCall = regexp.MustCompile(`(?:^|[^\w$])(?:` +
		`(?:requests|httpx|aiohttp|axios|got|superagent|needle|ky|undici|urllib3|http|\$http|[hH]ttp[cC]lient|session|sess|client|api)(?:\.PoolManager\(\))?\.(?:post|put|patch|get|delete|head|request|stream|send|Post|PostForm|NewRequest\w*|Get)\s*\(` +
		`|[\w$.\])]*\.(?:post|patch|sendBeacon|sendMail|sendmail|send_message|storbinary|storlines|upload_file|upload_fileobj|put_object|putObject|send_photo|send_document|[uU]pload(?:String|File|Data|Values)(?:Async)?)\s*\(` +
		`|(?:urllib\.request\.)?(?:urlopen|urlretrieve|Request)\s*\(|(?:axios|fetch|got|needle|request|execa\.http)\s*\(|navigator\.sendBeacon\s*\(` +
		`|(?:socket\.conn|WebSocket\.conn|net\.conn|https\.req|XMLHttpRequest\.conn|sock|socket|conn|connection|ws|s)\.(?:send|sendall|sendto|write|end|send_text|send_bytes|puts|print|request)\s*\(` +
		`|http\.client\.conn\.(?:request|send|endheaders)\s*\(|smtplib\.conn\.\w+\s*\(|ftplib\.conn\.(?:stor\w+)\s*\(|req(?:uest)?\.(?:write|end|send)\s*\(|https?\.(?:get|request)\s*\(|websocket\.create_connection\(\)\.send\s*\(` +
		`|(?:socket\.)?(?:gethostbyname(?:_ex)?|getaddrinfo)\s*\(|dns\.(?:lookup|resolve\w*)\s*\(|dns\.resolver\.\w+\s*\(|\w*[rR]esolver?\.(?:resolve\w*|query)\s*\(|sftp\.put\s*\(` +
		`|Net::HTTP\.(?:post|post_form|get|get_response|start|new)\s*\(|Net::HTTP::\w+\.new\s*\(|http\.request\s*\(|(?:RestClient|HTTParty|Faraday|Excon|HTTP)\.\w+\s*\(?|URI\.open\s*\(|URI\s*\(` +
		`|curl_(?:exec|setopt|setopt_array|init)\s*\(|file_get_contents\s*\(|fopen\s*\(|mail\s*\(|fwrite\s*\(|fputs\s*\(|LWP::\w+|HTTP::(?:Tiny|Request)\S*\s*\(?)`)
	// netCommand is a command of PowerShell that sends; it has no brackets.
	netCommand = regexp.MustCompile(`(?i)(?:^|[^\w$-])(?:invoke-webrequest|invoke-restmethod|iwr|irm|send-mailmessage|curl(?:\.exe)?|wget|start-bitstransfer|resolve-dnsname|test-connection|nslookup|scp)\s`)

	// codeCall runs its argument as code.
	codeCall = regexp.MustCompile(`(?:^|[^.\w$>:-])(?:exec|eval|execfile)\s*\(|\bnew\s+Function\s*\(|(?:^|[^.\w$])Function\s*\(|\bvm\.(?:run\w+|Script|compileFunction)\s*\(|\brunIn(?:This|New)?Context\s*\(` +
		`|\b_compile\s*\(|\b(?:instance_eval|class_eval|module_eval)\b\s*\(?|\btypes\.FunctionType\s*\(|\bcode\.Interactive\w+\s*\([^()]*\)\.(?:runsource|runcode|push)\s*\(|\bcreate_function\s*\(|(?:^|[^.\w$])assert\s*\(\s*\$|\bbinding\.eval\b`)
	namedCall = regexp.MustCompile(`\bgetattr\s*\(`)
	// codeCommand is codeCall for PowerShell, and for eval written without brackets.
	codeCommand = regexp.MustCompile(`(?i)(?:^|[^\w$-])(?:iex|invoke-expression)\b|\[scriptblock\]::create\s*\(|\.invokescript\s*\(`)
	pipedCode   = regexp.MustCompile(`(?i)\|\s*(?:iex|invoke-expression)\b`)
	bareEval    = regexp.MustCompile(`(?:^|[^.\w$>-])eval\s+[^\s(=]`)

	// commandCall gives its first argument to a shell or starts it as a program.
	commandCall = regexp.MustCompile(`\bos\.(?:system|popen|exec[vl]p?e?|spawn\w+|startfile|posix_spawn)\s*\(|\bsubprocess\.(?:run|call|Popen|check_output|check_call|getoutput|getstatusoutput)\s*\(|\bpty\.spawn\s*\(` +
		`|\bchild_process\.(?:exec|execSync|spawn|spawnSync|execFile|execFileSync|fork)\s*\(|\basyncio\.create_subprocess_(?:shell|exec)\s*\(|(?:^|[^.\w$])(?:execSync|spawnSync|execFileSync|execFile|execa|spawn|execAsync|execPromise|runInTerminal)\s*\(|(?:^|[^.\w$])\$` + "`" +
		`|\b(?:Deno\.Command|Bun\.spawn(?:Sync)?|exec\.Command|IO\.popen|Open3\.\w+|Runtime\.getRuntime\(\)\.exec)\s*\(|(?:^|[^.\w$>])(?:system|popen|shell_exec|passthru|proc_open|pcntl_exec)\s*\(`)
	// bareSystem is a command call of Ruby and Perl without brackets.
	bareSystem = regexp.MustCompile(`(?:^|[^.\w$>:])(?:system|exec|spawn)\s+["'$\x01]`)
	startsFrom = regexp.MustCompile(`(?i)(?:^|[^\w$-])(?:start-process|saps|start)\s+|(?:^|[;|]\s*)[&.]\s*[$("']`)

	// loadsFile runs a file it is given.
	loadsFile = regexp.MustCompile(`\b(?:runpy\.)?run_path\s*\(|\bspec_from_file_location\s*\(|\b(?:ctypes\.)?(?:CDLL|cdll\.LoadLibrary|PyDLL)\s*\(|(?:^|[^.\w$])(?:require|import)\s*\(|\bprocess\.dlopen\s*\(|\bSourceFileLoader\s*\(`)
	// includesFile does so in Ruby, PHP and Perl; elsewhere these are names of a program's own functions.
	includesFile = regexp.MustCompile(`(?:^|[^.\w$])(?:load|require_once|include|include_once|dofile)\s*\(`)
	inputOf      = regexp.MustCompile(`\binput\s*=\s*`)

	// conversions are the calls around a value that leave it the value.
	conversions = regexp.MustCompile(`^(?:await\b|new\b|str\s*\(|String\s*\(|bytes\s*\(|bytearray\s*\(|shlex\.split\s*\(|list\s*\(|b(?:"|')|f(?:"|')|[\s(\["'` + "`" + `$@&{])`)
)

// sinks looks for what sends or runs in a statement.
func (f *flow) sinks(st *statement) {
	if st.words&wordNet != 0 {
		f.sends(st)
	}
	if st.words&wordRun != 0 || st.words&wordFetch != 0 && f.lang == langPowerShell || hasCommandString(st) {
		f.runsCode(st)
		f.runsCommands(st)
	}
}

func hasCommandString(st *statement) bool {
	for _, lit := range st.lits {
		if lit.command {
			return true
		}
	}
	return false
}

// sends reports a secret or the environment in the arguments of a call that sends.
func (f *flow) sends(st *statement) {
	if st.words&(wordSecret|wordEnviron) == 0 && (!f.leaks || !f.holds(st, fromSecret, fromEnviron)) {
		return
	}
	if f.lang == langPowerShell {
		for _, loc := range netCommand.FindAllStringIndex(st.code, 4) {
			// What is piped into the command is its body.
			f.sent(st, 0, len(st.code), loc[0], isNetwork)
		}
	}
	calls := st.places(keptNet, netCall, 12)
	for _, loc := range calls {
		end := len(st.code)
		if st.code[loc[1]-1] == '(' {
			end = closing(st.code, loc[1]-1)
			// request(…).end(body), post(…).set(…).send(body)
			for from, k := end+1, 0; from < len(st.code) && k < 8; k++ {
				more := calledNext.FindStringSubmatchIndex(st.code[from:])
				if more == nil {
					break
				}
				close := closing(st.code, from+more[1]-1)
				if m := st.code[from+more[2] : from+more[3]]; m == "end" || m == "write" || m == "send" {
					end = close
				}
				from = close + 1
			}
		}
		f.sent(st, loc[1], end, loc[0], nobodyKnows)
	}
	// request.body = secret, before the request goes out.
	if f.lang == langRuby && len(calls) == 0 && bodySet.MatchString(st.code) {
		f.sent(st, 0, len(st.code), 0, isNetwork)
	}
}

var calledNext = regexp.MustCompile(`^\s*\.(\w+)\s*\(`)

// takesFile is a call that sends the file it is given by path.
var takesFile = regexp.MustCompile(`(?i)(?:upload_?file|send_?file|put_?file|fput_object|sftp\.put|attach_file)\w*\s*\($`)

var bodySet = regexp.MustCompile(`^\s*req\w*\.(?:body|set_form\w*|form_data)\b`)

func (f *flow) sent(st *statement, from, to, at int, kind thing) {
	m := f.carry(st, from, to)
	for _, k := range [...]flowKind{fromSecret, fromEnviron} {
		x := m[k]
		if x == nil || !x.content && !takesFile.MatchString(st.code[min(at, from):from]) {
			continue
		}
		where := st.text[from:to] + " " + f.known(st, from, to)
		if staysHome(where, x.place) {
			continue
		}
		if len(hostsIn(where)) == 0 && loginWords.MatchString(where) {
			continue // a login to an address the script does not name
		}
		unsure := false
		if kind != isNetwork {
			sends := false
			if sends, unsure = f.surely(st, at, from, where); !sends {
				return
			}
		}
		if k == fromSecret {
			f.report(hit{id: SecretToNetwork, place: x.place, unsure: unsure, single: strings.Contains(st.text[from:to], x.place)}, st)
		} else {
			f.report(hit{id: EnvToNetwork, unsure: unsure, single: f.findEnviron(st.code) != nil}, st)
		}
	}
}

func hostsIn(text string) []string { return urlInText.FindAllString(text, 4) }

// runsCode reports decoded or fetched text run as code, and follows a script in a string that
// is run.
func (f *flow) runsCode(st *statement) {
	// getattr(module, name)(…) and __import__(name) with a name that was decoded.
	if loc := findIf(strings.Contains(st.code, "getattr"), namedCall, st.code); loc != nil {
		if m := f.carry(st, loc[1], closing(st.code, loc[1]-1)); m[fromDecoding] != nil && strings.HasPrefix(strings.TrimLeft(st.code[min(len(st.code), closing(st.code, loc[1]-1)+1):], " "), "(") {
			f.ran(st, marks{fromDecoding: m[fromDecoding]}, true, false)
		}
	}
	var calls [][]int
	if hasAny(st.code, "exec", "eval", "Function", "vm.", "runIn", "_compile", "code.", "assert", "create_function") {
		calls = codeCall.FindAllStringIndex(st.code, 8)
	}
	if f.lang == langPowerShell {
		if loc := pipedCode.FindStringIndex(st.code); loc != nil {
			f.runCode(st, 0, loc[0])
		}
		for _, loc := range codeCommand.FindAllStringIndex(st.code, 4) {
			f.runCode(st, loc[1], len(st.code))
		}
	} else if f.lang != langPython && f.lang != langJS {
		if loc := bareEval.FindStringIndex(st.code); loc != nil {
			f.runCode(st, loc[1]-1, len(st.code))
		}
	}
	for _, loc := range calls {
		if !f.starts(st.code[loc[0]:loc[1]]) {
			continue
		}
		end := len(st.code)
		if st.code[loc[1]-1] == '(' {
			end = closing(st.code, loc[1]-1)
		}
		if f.lang == langJS || f.lang == langRuby || f.lang == langPHP || f.lang == langPerl {
			// exec starts a program in these languages.
			if name := strings.TrimLeft(st.code[loc[0]:loc[1]], " ;=({"); strings.HasPrefix(name, "exec") {
				f.runCommand(st, loc[1], end)
				continue
			}
		}
		f.runCode(st, loc[1], end)
	}
	loc := findIf(hasAny(st.code, "run_path", "spec_from", "DLL", "LoadLibrary", "require", "import", "dlopen", "SourceFileLoader"), loadsFile, st.code)
	if loc == nil && (f.lang == langRuby || f.lang == langPHP || f.lang == langPerl) {
		loc = includesFile.FindStringIndex(st.code)
	}
	if loc != nil {
		m := f.carry(st, loc[1], closing(st.code, loc[1]-1))
		m.merge(f.fileMarks(st, loc[1], closing(st.code, loc[1]-1)))
		f.ran(st, m, false, true)
	}
}

func (f *flow) runCode(st *statement, from, to int) {
	m := f.carry(st, from, to)
	if readsFile.MatchString(st.code[from:to]) {
		m.merge(f.fileMarks(st, from, to))
	}
	f.ran(st, m, true, false)
	if text := f.scriptText(st, from, to); text != "" {
		f.inside(st, text, f.lang)
	}
}

// ran reports what is run by where it comes from. code tells that any part of the value is run
// as code; a command must be the value itself.
func (f *flow) ran(st *statement, m marks, code, file bool) {
	if x := m[fromDecoding]; x != nil && (code || !x.parsed) {
		f.report(hit{id: EncodedCommand, source: x.source}, st)
	}
	if x := m[fromNetwork]; x != nil && (code || file || !x.parsed) {
		f.report(hit{id: DownloadAndRunID, address: x.address}, st)
	}
	if x := m[fromSocket]; x != nil && !code {
		// A field of a message may be anything: nobody can say it is a command of a stranger.
		f.report(hit{id: FileRemoteShell, unsure: x.parsed}, st)
	}
}

// scriptText returns the script given as a string or as a name that holds one.
func (f *flow) scriptText(st *statement, from, to int) string {
	for _, lit := range st.lits {
		if lit.start >= from && lit.end <= to && strings.IndexByte(st.code[from:lit.start], '(') < 0 {
			return lit.content
		}
	}
	for _, name := range identOf.FindAllString(st.code[from:to], 6) {
		if text := f.texts[name]; text != "" {
			return text
		}
	}
	return ""
}

// inside follows a script held in a string that is run.
func (f *flow) inside(st *statement, text string, lang scriptLang) {
	if f.depth >= maxFlowDepth || len(text) < 8 {
		return
	}
	for _, h := range flowOf(text, lang, f.depth+1, f.steps) {
		h.line = st.line
		if len(st.text) < 400 {
			h.shown = st.text
		}
		f.hits = append(f.hits, h)
	}
}

// runsCommands looks at the commands a program starts.
func (f *flow) runsCommands(st *statement) {
	for _, loc := range f.commandCalls(st.code, 8) {
		if st.code[loc[1]-1] == '`' {
			f.command(st, st.text[loc[1]:], nil)
			continue
		}
		if strings.Contains(st.code[loc[0]:loc[1]], "startfile") && !f.isProgram(st, loc[1], closing(st.code, loc[1]-1)) {
			continue // a document opened with the program for it
		}
		f.runCommand(st, loc[1], closing(st.code, loc[1]-1))
	}
	switch f.lang {
	case langRuby, langPerl:
		if loc := bareSystem.FindStringIndex(st.code); loc != nil {
			f.runCommand(st, loc[1]-1, len(st.code))
		}
	case langPowerShell:
		if loc := startsFrom.FindStringIndex(st.code); loc != nil {
			m := f.fileMarks(st, loc[0], len(st.code))
			m.merge(f.leading(st, loc[1]-1, len(st.code)))
			f.ran(st, m, false, true)
		}
	}
	for _, lit := range st.lits {
		if lit.command {
			f.command(st, commandOf(st.code[lit.start:lit.end], st.text[lit.start:lit.end]), nil)
		}
	}
}

// outputOf returns what the program started with the arguments [from,to) gives out.
func (f *flow) outputOf(st *statement, from, to int) marks {
	if f.quiet {
		return marks{}
	}
	hits := len(f.hits)
	f.quiet = true
	out := f.command(st, f.commandLine(st, argRanges(st.code, from, to)), nil)
	f.quiet = false
	f.hits = f.hits[:hits]
	return out
}

// runCommand looks at the command given in the arguments [from,to) of a call.
func (f *flow) runCommand(st *statement, from, to int) {
	args := argRanges(st.code, from, to)
	f.ran(st, f.leading(st, args[0][0], args[0][1]), false, false)
	var input *marks
	if loc := inputOf.FindStringIndex(st.code[from:to]); loc != nil {
		m := f.carry(st, from+loc[1], to)
		input = &m
	}
	f.command(st, f.commandLine(st, args), input)
}

// commandLine puts the arguments of a call that starts a program together as one command line.
func (f *flow) commandLine(st *statement, args [][2]int) string {
	first := args[0]
	text := f.commandText(st, first[0], first[1])
	if len(args) > 1 && !strings.ContainsAny(text, " ") {
		// spawn("sh", ["-c", …]), execv(path, [...]): the words are in the next arguments.
		for _, a := range ownArguments(st.code, args)[1:] {
			code := strings.TrimSpace(st.code[a[0]:a[1]])
			if code == "" || strings.HasPrefix(code, "{") || strings.Contains(strings.SplitN(code, "(", 2)[0], "=") {
				break
			}
			text += " " + f.commandText(st, a[0], a[1])
		}
	}
	return text
}

// withEnviron are the calls that take the environment of the new program as their last argument.
var withEnviron = regexp.MustCompile(`(?:exec|spawn)(?:le|lpe|ve|vpe)\s*\(?$|posix_spawnp?\s*\(?$`)

// ownArguments leaves out the arguments that set up the new program and never reach it as words:
// its environment, its options.
func ownArguments(code string, args [][2]int) [][2]int {
	head := code[:args[0][0]]
	switch {
	case withEnviron.MatchString(head):
		return args[:max(1, len(args)-1)]
	case jsSpawn.MatchString(head) && len(args) > 2:
		return args[:2]
	}
	return args
}

var jsSpawn = regexp.MustCompile(`(?:child_process\.\w+|(?:^|[^.\w$])(?:execSync|spawnSync|execFileSync|execFile|execa|spawn))\s*\(?$`)

// leading returns the marks of a value that is itself the command: the first thing an argument
// reads, not a part put into a longer text.
func (f *flow) leading(st *statement, from, to int) marks {
	for from < to {
		loc := conversions.FindStringIndex(st.code[from:to])
		if loc == nil {
			break
		}
		from += loc[1]
	}
	rest := st.code[from:to]
	end := 0
	for end < len(rest) && (isNameByte(rest[end]) || rest[end] == '.') {
		end++
	}
	if end == 0 {
		return marks{}
	}
	if rest[:end] == "shlex.join" {
		return marks{} // a command line of several words
	}
	if end < len(rest) && rest[end] == '(' {
		end = closing(rest, end) + 1
		// What is called on the result still is the value: x().decode().
		for end < len(rest) && rest[end] == '.' {
			k := end + 1
			for k < len(rest) && isNameByte(rest[k]) {
				k++
			}
			if k >= len(rest) || rest[k] != '(' {
				break
			}
			end = closing(rest, k) + 1
		}
	}
	end = min(end, len(rest))
	m := f.carry(st, from, from+end)
	m[fromSecret], m[fromEnviron] = nil, nil
	return m
}

// commandText puts the command line of an argument together: its strings as they are, a list
// as words, and each value as a name between refBytes.
func (f *flow) commandText(st *statement, from, to int) string {
	code := st.code[from:to]
	trimmed := strings.TrimLeft(code, " &")
	if name := strings.TrimSpace(trimmed); name != "" && strings.IndexFunc(name, func(r rune) bool { return r > 127 || !isNameByte(byte(r)) }) < 0 {
		if text := f.texts[name]; text != "" {
			return text
		}
	}
	if text, ok := f.wordsOfLists(st, from, to); ok {
		return text
	}
	if text, ok := f.composed(st, from, to); ok {
		return text
	}
	list := strings.HasPrefix(trimmed, "[") || strings.HasPrefix(trimmed, "(")
	var b strings.Builder
	parts := [][2]int{{from, to}}
	if list {
		open := from + strings.IndexAny(code, "[(")
		parts = argRanges(st.code, open+1, min(to, closing(st.code, open)))
	}
	for k, p := range parts {
		if k > 0 {
			b.WriteByte(' ')
		}
		word := f.onePart(st, p[0], p[1])
		if list && (strings.ContainsAny(word, " \t\n;|&<>") || word == "") {
			b.WriteString(quoteWord(word))
		} else {
			b.WriteString(word)
		}
	}
	return b.String()
}

func quoteWord(w string) string { return "'" + strings.ReplaceAll(w, "'", `'\''`) + "'" }

func (f *flow) onePart(st *statement, from, to int) string {
	var b strings.Builder
	for i := from; i < to; {
		k := slices.IndexFunc(st.lits, func(l literal) bool { return l.start == i && l.end > l.start })
		if k >= 0 {
			lit := st.lits[k]
			if lit.end-lit.start >= maxLiteral {
				b.WriteString(lit.content)
			} else {
				b.WriteString(commandOf(st.code[lit.start:lit.end], st.text[lit.start:lit.end]))
			}
			i = lit.end
			continue
		}
		if !isNameByte(st.code[i]) {
			i++
			continue
		}
		j := i
		for j < to && (isNameByte(st.code[j])) {
			j++
		}
		attribute := j < to && (st.code[j] == '.' || st.code[j] == '(')
		quote := j < to && (st.code[j] == '"' || st.code[j] == '\'')
		number := st.code[i] >= '0' && st.code[i] <= '9'
		if !attribute && !quote && !number || attribute && f.marked[st.code[i:j]] {
			b.WriteByte(refByte)
			b.WriteString(st.code[i:j])
			b.WriteByte(refByte)
		}
		i = j
	}
	return b.String()
}

// commandOf writes the names inside a live string between refBytes: {x}, ${x}, #{x}, $x.
func commandOf(code, text string) string {
	if strings.IndexFunc(code, func(r rune) bool { return r != strByte }) < 0 {
		return text
	}
	var b strings.Builder
	for i := 0; i < len(code); {
		if code[i] == strByte || code[i] == refByte {
			b.WriteByte(text[i])
			i++
			if code[i-1] == refByte {
				for i < len(code) && code[i] != refByte {
					b.WriteByte(text[i])
					i++
				}
			}
			continue
		}
		j := i
		for j < len(code) && code[j] != strByte && code[j] != refByte {
			j++
		}
		names := identOf.FindAllString(code[i:j], 8)
		if len(names) == 0 {
			b.WriteString(text[i:j])
		}
		for _, n := range names {
			b.WriteByte(refByte)
			b.WriteString(n)
			b.WriteByte(refByte)
		}
		i = j
	}
	return b.String()
}

// unescaped takes the escapes of a string of the program out of the quotes in it.
var unescaped = strings.NewReplacer(`\\`, `\`, `\"`, `"`, `\'`, `'`)

// command follows a command line a program runs and returns what it gives out. The names in it
// are those of the program.
func (f *flow) command(st *statement, text string, input *marks) (out marks) {
	if len(text) < 2 || f.depth >= maxFlowDepth {
		return out
	}
	if f.lang != langShell && strings.IndexByte(text, '\\') >= 0 {
		text = unescaped.Replace(text)
	}
	s := readScript(text, langShell)
	sub := *f
	sub.script = s
	sub.depth++
	sub.funcs = nil
	sub.binder, sub.clients, sub.test, sub.server = nil, nil, 0, 0
	sub.hits = nil
	sub.names = map[nameIn]bound{}
	for name := range f.marked {
		if strings.HasPrefix(name, "/") {
			sub.names[nameIn{name, 0}] = f.names[nameIn{name, 0}]
		} else if strings.Contains(text, name) {
			sub.names[nameIn{name, 0}] = bound{marks: f.lookup(st, name)}
		}
	}
	for i := range s.stmts {
		if *f.steps++; *f.steps > maxFlowSteps {
			break
		}
		sub.at = i
		out.merge(sub.shellRun(&s.stmts[i], input))
	}
	sub.remoteShells()
	for _, h := range sub.hits {
		h.line, h.shown = st.line, st.text
		f.hits = append(f.hits, h)
	}
	f.leaks = f.leaks || sub.leaks
	// Files the command wrote are files of the program too.
	for key, b := range sub.names {
		if !b.marks.any() {
			continue
		}
		if strings.HasPrefix(key.name, "/") {
			f.names[key] = b
		} else if strings.Contains(text, "\x02"+key.name+"\x02") {
			f.set(st, key.name, b.marks, true)
		}
	}
	return out
}

var (
	openForWrite = regexp.MustCompile(`(?:^|[^\w.$])(?:open|fopen|File\.open|File\.new)\s*\(`)
	writeMode    = regexp.MustCompile(`["'][rwab+x]*[wax][rwab+]*["']`)
	writeStream  = regexp.MustCompile(`\bcreateWriteStream\s*\(`)
	writesTo     = regexp.MustCompile(`\b(?:writeFile|writeFileSync|appendFile|appendFileSync|file_put_contents|File\.write|File\.binwrite|ioutil\.WriteFile|os\.WriteFile|WriteAll(?:Bytes|Text|Lines))\s*\(`)
	pathWrites   = regexp.MustCompile(`\.write_(?:bytes|text)\s*\(`)
	handleWrites = regexp.MustCompile(`\b([A-Za-z_]\w*)\.(?:write|writelines|puts|print|end|write_all)\s*\(`)
	copiesTo     = regexp.MustCompile(`\b(?:shutil\.(?:copy\w*|move)|copyFile(?:Sync)?|os\.rename|os\.replace|FileUtils\.\w+)\s*\(`)
	saves        = regexp.MustCompile(`\b(?:urlretrieve|download_file|wget\.download|DownloadFile\w*|downloadFile\w*)\s*\(`)
	// opensFile is any of the ways to open a file or an archive by name.
	opensFile = regexp.MustCompile(`(?:^|[^\w$])open\s*\(|\bcreateWriteStream\b|\btarfile\b|[zZ]ip[fF]ile|\bfopen\b`)
	joinsPath = regexp.MustCompile(`^\s*(?:(?:os\.)?path\.join\s*\(\s*([A-Za-z_]\w*)\s*,|(?:Path\s*\(\s*)?([A-Za-z_]\w*)\)?\s*/\s*["'fr])`)
	outFile   = regexp.MustCompile(`(?i)\s-(?:outfile|o|destination|filepath|path)\s+`)
	pipesInto = regexp.MustCompile(`\.pipe\s*\(`)
	addsTo    = regexp.MustCompile(`\b([A-Za-z_]\w*)\.(?:add|write|addfile|addLocalFile|addLocalFolder|directory|file)\s*\(`)
)

// opened keeps the file a name is opened for writing to.
func (f *flow) opened(st *statement, name string, from, to int) {
	code := st.code[from:to]
	at := openForWrite.FindStringIndex(code)
	if at == nil {
		at = writeStream.FindStringIndex(code)
	} else if !writeMode.MatchString(st.text[from:to]) {
		at = nil
	}
	if at == nil && strings.Contains(code, ".open") && writeMode.MatchString(st.text[from:to]) {
		if key := f.fileKey(st, from, to); key != "" {
			f.files[name] = key
		}
		return
	}
	if at == nil {
		if (strings.Contains(code, "tarfile") || strings.Contains(code, "ipFile") || strings.Contains(code, "ipfile")) && strings.Contains(code, "(") {
			f.files[name] = f.fileKey(st, from+strings.IndexByte(code, '(')+1, to)
		}
		return
	}
	args := argRanges(st.code, from+at[1], to)
	if key := f.fileKey(st, args[0][0], args[0][1]); key != "" {
		f.files[name] = key
	}
}

// fileKey is the name a file goes by: the variable that holds its path, or the path itself.
func (f *flow) fileKey(st *statement, from, to int) string {
	for _, lit := range st.lits {
		if lit.start > from && lit.end < to && len(strings.TrimSpace(st.code[from:lit.start])) <= 6 {
			return pathKey(lit.content)
		}
	}
	for _, loc := range identOf.FindAllStringIndex(st.code[from:to], 8) {
		i, j := from+loc[0], from+loc[1]
		if reading(st.code, i, j) && (j >= len(st.code) || st.code[j] != '(') && (j >= to || st.code[j] != '.' || strings.HasPrefix(st.code[j:], ".name") || strings.HasPrefix(st.code[j:], ".open")) {
			return st.code[i:j]
		}
	}
	return ""
}

// pathKey is the key of a file given by its path; a word without a slash or a dot is no path.
func pathKey(p string) string {
	p = strings.Trim(p, `"' `)
	if p == "" || len(p) > 300 || strings.ContainsAny(p, "\n|;") {
		return ""
	}
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		p = p[i+1:]
	}
	if p == "" {
		return ""
	}
	return "/" + p
}

// fileMarks returns the marks of the files named by path in a piece of code.
func (f *flow) fileMarks(st *statement, from, to int) marks {
	var out marks
	for _, lit := range st.lits {
		if lit.start >= from && lit.end <= to {
			if key := pathKey(lit.content); key != "" && f.marked[key] {
				out.merge(f.names[nameIn{key, 0}].marks)
			}
		}
	}
	return out
}

// writes follows what is written to a file.
func (f *flow) writes(st *statement) {
	if st.words&(wordWrite|wordFetch) == 0 {
		return
	}
	code := st.code
	keep := func(key string, m marks) {
		if key == "" || !m.any() {
			return
		}
		if m[fromSecret] != nil && !m[fromSecret].content {
			next := *m[fromSecret]
			next.content = true
			m[fromSecret] = &next
		}
		if strings.HasPrefix(key, "/") {
			f.keepFile(key, m)
			return
		}
		f.set(st, key, m, true)
		// What lies in a folder goes where the folder goes.
		if m[fromSecret] != nil || m[fromEnviron] != nil {
			for range 4 {
				if key = f.folder[key]; key == "" {
					break
				}
				f.set(st, key, marks{fromSecret: m[fromSecret], fromEnviron: m[fromEnviron]}, true)
			}
		}
	}
	if loc := findIf(maySave(code), saves, code); loc != nil {
		args := argRanges(code, loc[1], len(code))
		if len(args) > 1 {
			address, local := f.address(st, args[0][0], args[0][1])
			if !local {
				keep(f.fileKey(st, args[1][0], args[1][1]), marks{fromNetwork: {content: true, address: address}})
			}
		}
	}
	for k, re := range [...]*regexp.Regexp{writesTo, copiesTo} {
		if st.words&wordWrite == 0 {
			break
		}
		if loc := st.place(keptWrites+k, re); loc != nil {
			args := argRanges(code, loc[1], len(code))
			if len(args) > 1 && re == writesTo {
				keep(f.fileKey(st, args[0][0], args[0][1]), f.carry(st, args[1][0], args[1][1]))
			} else if len(args) > 1 {
				m := f.carry(st, args[0][0], args[0][1])
				m.merge(f.fileMarks(st, args[0][0], args[0][1]))
				keep(f.fileKey(st, args[1][0], args[1][1]), m)
			}
		}
	}
	if loc := findIf(strings.Contains(code, ".write_"), pathWrites, code); loc != nil {
		keep(f.fileKey(st, 0, loc[0]+1), f.carry(st, loc[1], closing(code, loc[1]-1)))
	}
	if loc := findIf(strings.Contains(code, "pipe"), pipesInto, code); loc != nil {
		if to := writeStream.FindStringIndex(code); to != nil {
			keep(f.fileKey(st, to[1], len(code)), f.carry(st, 0, loc[0]))
		} else if name := identOf.FindString(code[loc[1]:]); f.files[name] != "" {
			keep(f.files[name], f.carry(st, 0, loc[0]))
		}
	}
	if len(f.files) > 0 {
		if strings.Contains(code, "copyfileobj") || strings.Contains(code, "fwrite") || strings.Contains(code, "fputs") {
			i := strings.IndexByte(code, '(')
			m := f.carry(st, i+1, len(code))
			for _, name := range identOf.FindAllString(code[i+1:], 6) {
				keep(f.files[name], m)
			}
		}
		for _, re := range []*regexp.Regexp{handleWrites, addsTo} {
			for _, m := range re.FindAllStringSubmatchIndex(code, 4) {
				if key := f.files[code[m[2]:m[3]]]; key != "" {
					keep(key, f.carry(st, m[1], closing(code, m[1]-1)))
				}
			}
		}
	}
	// open(path, "wb").write(data)
	if loc := findIf(st.words&wordWrite != 0, openForWrite, code); loc != nil && writeMode.MatchString(st.text) {
		end := closing(code, loc[1]-1)
		if rest := code[min(end+1, len(code)):]; strings.HasPrefix(rest, ".write") {
			keep(f.fileKey(st, loc[1], end), f.carry(st, end+1, len(code)))
		}
	}
	if f.lang == langPowerShell {
		if loc := outFile.FindStringIndex(code); loc != nil && fetches.MatchString(code) {
			address, local := f.address(st, 0, len(code))
			if !local {
				keep(f.wordKey(st, loc[1]), marks{fromNetwork: {content: true, address: address}})
			}
		}
	}
}

func findIf(may bool, re *regexp.Regexp, code string) []int {
	if !may {
		return nil
	}
	return re.FindStringIndex(code)
}

func findSubIf(may bool, re *regexp.Regexp, code string) []int {
	if !may {
		return nil
	}
	return re.FindStringSubmatchIndex(code)
}

func maySave(code string) bool { return hasAny(code, "urlretrieve", "download", "Download") }

// wordKey is fileKey for a word of a command.
func (f *flow) wordKey(st *statement, from int) string {
	rest := st.text[from:]
	if rest == "" {
		return ""
	}
	end := strings.IndexAny(rest, " ;|)")
	if q := rest[0]; q == '"' || q == '\'' {
		if n := strings.IndexByte(rest[1:], q); n >= 0 {
			end = n + 2
		}
	}
	if end < 0 {
		end = len(rest)
	}
	word := strings.Trim(rest[:end], `"'`)
	if strings.HasPrefix(word, "$") && !strings.ContainsAny(word, `/\`) {
		return strings.Trim(word[1:], "{}")
	}
	return pathKey(word)
}
