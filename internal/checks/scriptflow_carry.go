package checks

import (
	"regexp"
	"strings"
)

// What an expression holds: the sources written in it and the marked names it reads.

var (
	// wholeEnvirons is the environment as a whole, not one variable of it, in each language.
	wholeEnvirons = map[scriptLang]*regexp.Regexp{
		langPython:     regexp.MustCompile(`\bos\.environb?\b(?:\.(?:items|copy|values)\(\)|\s*[,)}\]]|\s*$|\s+if\b|\s+for\b)|\*\*\s*os\.environ\b`),
		langJS:         regexp.MustCompile(`\bprocess\.env\b(?:\s*[,)}\]]|\s*$)|\.\.\.\s*process\.env\b`),
		langRuby:       regexp.MustCompile(`\bENV\.(?:to_h|to_a|map|each|inspect|to_s|to_json)\b|\bENV\s*[,)]`),
		langPHP:        regexp.MustCompile(`\$_ENV\s*[,)]|\bgetenv\(\s*\)|\$_SERVER\s*[,)]`),
		langPerl:       regexp.MustCompile(`%ENV\b`),
		langPowerShell: regexp.MustCompile(`(?i)\b(?:get-childitem|gci|dir|ls)\s+(?:-path\s+)?env:\s*(?:$|[|)\x01*\\])|\[(?:system\.)?environment\]::getenvironmentvariables`),
	}
	environFile = regexp.MustCompile(`/proc/(?:self|\d+|\$\$)/environ\b`)
	// oneOfEnviron follows a name that holds the environment when one variable is read from it.
	oneOfEnviron = regexp.MustCompile(`^\s*(?:\?\.)?(?:\[|\.\s*([A-Za-z_]\w*))`)

	decodes = regexp.MustCompile(`(?i:b64decode|b32decode|b85decode|a85decode|b16decode|\bdecodebytes|\bdecodestring|\batob\s*\(|\bbuffer\.from\s*\(|frombase64string|base64_decode|decode64|\bhex2bin\s*\(|\bstr_rot13\s*\(|\bgzinflate\s*\(|\bgzuncompress\s*\()` +
		`|\bfromhex\s*\(|\bunhexlify\s*\(|\ba2b_(?:hex|base64)\s*\(|\bcodecs\.decode\s*\(|\b(?:zlib|gzip|bz2|lzma)\.decompress\s*\(|\bmarshal\.loads\s*\(` +
		`|\b(?:inflate|inflateRaw|gunzip|unzip|brotliDecompress)Sync\s*\(` +
		`|\bjoin\s*\(\s*(?:map\s*\(\s*(?:chr\b|lambda\b[^)]*\bchr\b)|\[?\s*chr\s*\()|\bString\.from(?:CharCode|CodePoint)\b|\bchr\s*\(\s*(?:pow\s*\(|\w+\s*[\^+-]|int\s*\(|ord\s*\()` +
		`|\bbytes(?:array)?\s*\(\s*(?:\[|\(?\s*\w+(?:\[[^\]]*\])?\s*\^|map\s*\()|\^\s*ord\s*\(|\bcharCodeAt\s*\([^)]*\)\s*\^|(?i:-bxor\b|\[char\[?\]?\])` +
		`|\[\s*::\s*-1\s*\]|\.reverse\(\)\s*\.join\b|\.(?:unpack1?|pack)\s*\(\s*["']|\b(?:pack|unpack)\s*\(\s*["']|\.translate\s*\(`)
	bytesOfName = regexp.MustCompile(`\bbytes(?:array)?\s*\(\s*(\w+)\s*\)`)
	bufferText  = regexp.MustCompile(`(?i)buffer\.from\s*\(`)
	bufferCode  = regexp.MustCompile(`(?i)["'](?:base64|base64url|hex|latin1|binary)["']|buffer\.from\s*\(\s*\[`)
	// encodesBuffer is the call on a buffer that puts it into base64 or hex.
	encodesBuffer = regexp.MustCompile(`(?i)^\s*\.tostring\s*\(\s*["'](?:base64|base64url|hex)["']\s*\)`)
	rotText       = regexp.MustCompile(`(?i)["'](?:rot_?13|hex|base64|hex_codec|base64_codec|zlib|unicode_escape|punycode)["']`)

	fetches = regexp.MustCompile(`\burlopen\s*\(|\b(?:requests|httpx|aiohttp|axios|got|undici|urllib3\.PoolManager\(\))\.(?:get|post|request|send)\s*\(|\b(?:fetch|axios|got)\s*\(|\bhttps?\.get\s*\(|\bhttps?\.request\s*\(` +
		`|\bNet::HTTP\.(?:get|start|get_response)\b|\bURI\.(?:open|parse\([^)]*\)\.(?:open|read))\b|\bHTTParty\.get\b|\bfile_get_contents\s*\(|\bcurl_exec\s*\(|\bLWP::Simple|\bhttp\.Get\s*\(` +
		`|(?i:\b(?:iwr|irm|invoke-webrequest|invoke-restmethod|wget|curl)\s+[-\x01"'$(h]|\.download(?:string|data)\s*\()|\bhttp\.client\.conn\.getresponse\s*\(`)
	receives = regexp.MustCompile(`\bsocket\.conn\.(?:recv|recvfrom|gets|read|readline|makefile)\b|\bnet\.conn\.on\s*\(|\bf(?:gets|read)\s*\(\s*\$?socket\.conn\b|\bsocket_read\s*\(`)
	picksOne = regexp.MustCompile(`\.json\s*\(|\bjson\.loads?\s*\(|\bJSON\.parse\s*\(|\byaml\.\w*load\w*\s*\(|(?i:\bconvertfrom-json\b|\binvoke-restmethod\b)`)

	readsFile = regexp.MustCompile(`(?i)\b(?:open|read\w*|load\w*|slurp|cat|copy\w*|add|write\w*|createreadstream|file_get_contents|file|get-content|gc|b64encode|upload\w*|put|storbinary|sendfile|make_archive|encode_file|type)\b\s*\(?|\bcreateReadStream\b|::Read`)
	// pathCalls are the calls that turn paths into paths.
	pathCalls = regexp.MustCompile(`(?i)\b(?:join|expanduser|expandvars|path|home|homedir|glob|iterdir|listdir|readdirsync|readdir|rglob|walk|resolve|str|string|abspath|realpath|list|sorted|set|tuple|map|filter|format|fspath|concat|test-path|join-path|dirname|scandir|purepath|windowspath|posixpath|getenv|get|environ|normpath|absolute|exp|globsync|children|entries|items|values|keys|dict|w|dir\.\w+)\s*$`)
	anyCall   = regexp.MustCompile(`([A-Za-z_][\w.]*)\s*\(`)
	// wholeCalls keep the whole of what they are given.
	wholeCalls = regexp.MustCompile(`(?i)(?:^|\.)(?:dict|array|str|repr|dumps?|stringify|entries|assign|fromentries|sorted|list|tuple|join|b64encode|urlsafe_b64encode|encodebytes|standard_b64encode|hexlify|btoa|from|encode|decode|bytes|bytearray|pformat|urlencode|quote|quote_plus|map|filter|ordereddict|deepcopy|copy|compress|gzipsync|deflatesync|tostring|tojson|to_json|encodeuricomponent|items|read|read_text|read_bytes|readfilesync|readfile|open|path|expanduser|createreadstream|format|strip|trim|file_get_contents|homedir|home|resolve|string|print|hex|json_encode|base64_encode|convertto-json|blob|append|update|post|request|put|urlopen|fetch|send|write|sendall|get|end|patch|formdata|urlsearchparams|encrypt|new|values|cwd)$`)
	onlyAsks   = regexp.MustCompile(`(?i)^\W*(?:not\s+|await\s+)*[\w.]*\b(?:exists|existssync|isfile|is_file|isdir|is_dir|lexists|len|stat|statsync|getsize|access|accesssync|test-path|bool|any|all|which|makedirs|mkdir|mkdirsync|chmod|chmodsync|sha256|md5|sha1)\s*\(`)
)

// carry returns what the part [from,to) of a statement holds.
func (f *flow) carry(st *statement, from, to int) marks {
	var out marks
	if to <= from {
		return out
	}
	code, text := st.code[from:to], st.text[from:to]
	if st.words&wordRun != 0 && f.lang != langShell {
		if calls := f.commandCalls(code, 4); len(calls) > 0 && code[calls[0][1]-1] == '(' {
			loc := calls[0]
			// A program started: what it gives out, and what stands around the call.
			end := min(closing(st.code, from+loc[1]-1), to)
			out = f.outputOf(st, from+loc[1], end)
			out.merge(f.carry(st, from, from+loc[0]))
			out.merge(f.carry(st, end, to))
			return out
		}
	}
	if st.words&wordSecret != 0 {
		clean := text
		if asLogin.MatchString(text) {
			clean = asLogin.ReplaceAllString(text, " ")
		}
		if place, weak, ok := f.placeOf(clean); ok && f.inString(code, text, place) {
			m := &mark{place: place, weak: weak, content: readsFile.MatchString(code)}
			if (!weak || m.content && wholeOnly(code)) && (m.content || pathOnly(code)) {
				out[fromSecret] = m
			}
		}
	}
	if st.words&wordEnviron != 0 {
		if loc := f.findEnviron(code); loc != nil && !f.partOfEnviron(st.code, from+loc[0], from+loc[1]) && wholeAround(code, loc[0]) {
			out[fromEnviron] = &mark{content: true}
		} else if environFile.MatchString(text) && readsFile.MatchString(code) {
			out[fromEnviron] = &mark{content: true}
		}
	}
	if st.words&wordDecode != 0 {
		if m := bytesOfName.FindStringSubmatch(code); m != nil && f.numbers[m[1]] {
			out[fromDecoding] = &mark{content: true, source: text}
		}
		if loc := decodes.FindStringIndex(code); loc != nil && realDecoding(code, text, loc) {
			out[fromDecoding] = &mark{content: true, source: f.payload(code[loc[0]:], text[loc[0]:])}
		}
	}
	if st.words&wordFetch != 0 {
		if loc := findIf(mayFetch(code), fetches, code); loc != nil {
			address, local := f.address(st, from+loc[0], to)
			if !local {
				out[fromNetwork] = &mark{content: true, address: address, parsed: f.picks(code)}
			}
		}
		if mayReceive(code) && receives.MatchString(code) || strings.Contains(code, ".recv") && f.fromAccepted(st, code) {
			out[fromSocket] = &mark{content: true, parsed: f.picks(code)}
		}
	}
	if len(f.marked) > 0 || len(f.results) > 0 {
		f.readNames(st, from, to, &out)
	}
	if out.any() && onlyAsks.MatchString(code) {
		return marks{}
	}
	return out
}

// hasAny is a cheap test before an expression is tried.
func hasAny(s string, words ...string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

var recvOf = regexp.MustCompile(`\b(\w+)\.recv(?:from)?\s*\(`)

// fromAccepted reports what another computer said over a connection it opened to this one.
func (f *flow) fromAccepted(st *statement, code string) bool {
	m := recvOf.FindStringSubmatch(code)
	return m != nil && f.acceptedFrom(st, m[1])
}

// acceptedFrom reports the name of a connection opened by another computer. A server that
// listens for programs of this computer only has none.
func (f *flow) acceptedFrom(st *statement, name string) bool {
	if n, _ := f.bindings().resolve(name, st, f.at, 0); n.as != accepted {
		return false
	}
	return f.listens()
}

// listens reports a server open to other computers.
func (f *flow) listens() bool {
	if f.server == 0 {
		f.server = 1
		for i := range f.stmts {
			st := &f.stmts[i]
			if st.doc || !strings.Contains(st.code, ".bind") {
				continue
			}
			if where := st.text + " " + f.known(st, 0, len(st.code)); homeOnly.MatchString(where) || unixSocket.MatchString(where) {
				f.server = 1
				break
			}
			f.server = 2
		}
	}
	return f.server == 2
}

var homeOnly = regexp.MustCompile(`(?i)\blocalhost\b|\b127\.\d|::1`)

// mayStart is the cheap test of commandCall.
func mayStart(code string) bool {
	return hasAny(code, "os.", "subprocess", "spawn", "exec", "popen", "Popen", "system", "shell", "proc_open", "runInTerminal", "passthru", "Open3", "Command", "$`", "child_process")
}

// mayFetch is the cheap test of fetches.
func mayFetch(code string) bool {
	return hasAny(code, "urlopen", "requests", "http", "axios", "got", "undici", "urllib3", "fetch", "Net::", "URI", "HTTParty", "file_get_contents", "curl_exec", "LWP") ||
		containsFold(code, "iwr", "irm", "invoke-", "wget", "curl", ".download")
}

func mayReceive(code string) bool { return hasAny(code, ".conn", "socket_read") }

// picks reports an expression that takes an answer apart.
func (f *flow) picks(code string) bool {
	return (f.lang == langPowerShell || hasAny(code, "json", "JSON", "yaml")) && picksOne.MatchString(code)
}

// findEnviron finds the whole environment in a piece of code.
func (f *flow) findEnviron(code string) []int {
	if re := wholeEnvirons[f.lang]; re != nil {
		return re.FindStringIndex(code)
	}
	return nil
}

// inString reports that a place is written in a string of the statement, or bare in PowerShell.
func (f *flow) inString(code, text, place string) bool {
	if f.lang == langPowerShell {
		return true
	}
	i := strings.Index(text, place)
	if i < 0 {
		return true // put together from several strings
	}
	for k := i; k < i+len(place); k++ {
		if code[k] == strByte {
			return true
		}
	}
	return false
}

// pathOnly reports an expression that only builds a path.
func pathOnly(code string) bool {
	for _, m := range anyCall.FindAllStringSubmatch(code, 30) {
		if !pathCalls.MatchString(m[1]) {
			return false
		}
	}
	return true
}

// wholeOnly reports an expression that keeps the whole of a value: no part is cut out, and no
// function the rules do not know takes it.
func wholeOnly(code string) bool {
	for _, m := range anyCall.FindAllStringSubmatch(code, 30) {
		if !wholeCalls.MatchString(m[1]) {
			return false
		}
	}
	return true
}

// wholeAround is wholeOnly for the calls around a position.
func wholeAround(code string, at int) bool {
	depth := 0
	for i := at - 1; i >= 0; i-- {
		switch code[i] {
		case ')', ']', '}':
			depth++
		case '(', '[', '{':
			depth--
			if depth >= 0 {
				continue
			}
			depth = 0
			if code[i] != '(' {
				continue
			}
			j := i
			for j > 0 && (isNameByte(code[j-1]) || code[j-1] == '.' || code[j-1] == '-' && j > 1 && isNameByte(code[j-2])) {
				j--
			}
			if name := code[j:i]; name != "" && !wholeCalls.MatchString(name) {
				return false
			}
		}
	}
	return true
}

var (
	// asksEnviron asks for a name in the environment, or replaces it in a test.
	asksEnviron  = regexp.MustCompile(`(?:\bin\s+|\bpatch\.dict\(\s*|\bpatch\.object\(\s*)$`)
	environWords = regexp.MustCompile(`\bif\s+(?:not\s+)?.*`)
)

// partOfEnviron reports the environment used for something else than its values: asked for a name, or filtered to variables of one kind.
func (f *flow) partOfEnviron(code string, from, to int) bool {
	head := code[max(0, from-80):from]
	found := code[from:to]
	if asksEnviron.MatchString(head) && !strings.Contains(found, ".items") && !strings.Contains(found, ".values") {
		return true
	}
	if m := environWords.FindString(code[to:]); m != "" && picksSome.MatchString(m) {
		return true
	}
	return false
}

// realDecoding sorts out the decoders that also do ordinary work: Buffer.from of plain text,
// codecs.decode of a character set.
func realDecoding(code, text string, loc []int) bool {
	found := code[loc[0]:loc[1]]
	rest := text[loc[0]:]
	switch {
	case bufferText.MatchString(found):
		// Buffer.from(…).toString("base64") puts a text into base64: what comes out is no secret of the
		// script, and what went in is looked at where it stands.
		if end := closing(code, loc[1]-1); end < len(code) {
			if m := encodesBuffer.FindStringIndex(text[end+1:]); m != nil {
				rest = text[loc[0]:end+1] + " " + text[end+1+m[1]:]
			}
		}
		return bufferCode.MatchString(rest)
	case strings.HasPrefix(found, "codecs.decode"):
		return rotText.MatchString(rest)
	}
	return true
}

// payload is the text of a decoding with the strings its names hold.
func (f *flow) payload(code, text string) string {
	for _, name := range identOf.FindAllString(code, 6) {
		if t := f.texts[name]; t != "" && len(text)+len(t) < maxDecodedBytes {
			text += " " + t
		}
	}
	return text
}

// address returns the address a call names, itself or through a constant, and whether it is this
// computer.
func (f *flow) address(st *statement, from, to int) (address string, local bool) {
	text := st.text[from:to]
	if u := urlInText.FindString(text); u != "" {
		return strings.TrimRight(u, "\x01\x02'\"`,;)"), staysHome(text, "")
	}
	known := f.known(st, from, to)
	if u := urlInText.FindString(known); u != "" {
		return u, staysHome(known, "")
	}
	return "", staysHome(text+" "+known, "")
}

// known returns the addresses held by the names a piece of code reads.
func (f *flow) known(st *statement, from, to int) string {
	if len(f.urls) == 0 {
		return ""
	}
	var out []string
	for _, name := range identOf.FindAllString(st.code[from:to], 60) {
		u := f.urls[name]
		if u == "" {
			u = f.urls[bareName(name)]
		}
		if u != "" {
			out = append(out, u)
		}
	}
	return strings.Join(out, " ")
}

// readNames adds what the marked names of a piece of code hold.
func (f *flow) readNames(st *statement, from, to int, out *marks) {
	code := st.code
	reads, readsKnown := false, false
	refs := f.lang == langShell || f.lang == langPowerShell || f.lang == langPHP || f.lang == langPerl
	for i := from; i < to; {
		if !isNameByte(code[i]) {
			i++
			continue
		}
		j := i
		for j < len(code) && isNameByte(code[j]) {
			j++
		}
		name := code[i:j]
		start, end := i, j
		i = j
		called := end < len(code) && code[end] == '('
		if called {
			if m, ok := f.results[bareName(name)]; ok && (start == 0 || code[start-1] != '.' || bareName(name) != name) {
				f.addMarks(m, &reads, &readsKnown, st, from, to, end, out)
			}
			continue
		}
		if !f.isMarked(name) || refs && !variable(code, start) || !refs && !reading(code, start, end) {
			continue
		}
		f.addMarks(f.lookup(st, name), &reads, &readsKnown, st, from, to, end, out)
	}
}

// addMarks adds the marks of a name that ends at end.
func (f *flow) addMarks(m marks, reads, readsKnown *bool, st *statement, from, to, end int, out *marks) {
	if !m.any() {
		return
	}
	if e := m[fromEnviron]; e != nil {
		if one := oneOfEnviron.FindStringSubmatch(st.code[end:to]); one != nil && !wholeCalls.MatchString(one[1]) || one != nil && one[1] == "get" ||
			asksEnviron.MatchString(st.code[max(0, end-80):end-len(lastIdent(st.code[:end]))]) || !wholeAround(st.code[from:end], end-from) {
			m[fromEnviron] = nil
		}
	}
	if s := m[fromSecret]; s != nil {
		if !*readsKnown {
			*reads, *readsKnown = readsFile.MatchString(st.code[from:to]), true
		}
		text := st.text[from:to]
		switch {
		case onlyAsks.MatchString(st.code[from:to]), openParts.MatchString(text) && !privateKey.MatchString(text), loginArgument(st, end):
			m[fromSecret] = nil
		case !s.content && *reads:
			next := *s
			next.content = true
			m[fromSecret] = &next
			if s.weak && !wholeOnly(st.code[from:to]) {
				m[fromSecret] = nil
			}
		case !s.content && !pathOnly(st.code[from:to]):
			m[fromSecret] = nil
		case s.weak && (oneOfEnviron.MatchString(st.code[end:to]) && !wholeCall(st.code[end:to]) || !wholeOnly(st.code[from:to])):
			m[fromSecret] = nil
		}
	}
	if f.picks(st.code[from:to]) {
		for _, k := range [...]flowKind{fromDecoding, fromNetwork, fromSocket} {
			if m[k] != nil && !m[k].parsed {
				next := *m[k]
				next.parsed = true
				m[k] = &next
			}
		}
	}
	out.merge(m)
}

func wholeCall(rest string) bool {
	m := oneOfEnviron.FindStringSubmatch(rest)
	return m != nil && m[1] != "" && wholeCalls.MatchString(m[1])
}

func lastIdent(code string) string {
	i := len(code)
	for i > 0 && isNameByte(code[i-1]) {
		i--
	}
	return code[i:]
}

var loginBefore = regexp.MustCompile(`(?i)(?:-i|-K|--netrc-file|--key|--cert|--cacert|--kubeconfig|--key-file|--private-key|--identity-file)["'\x01\x02]*\s*[,=+]?\s*[fF]?["'\x01\x02$({]*(?:str\(|String\()?$|\b(?:key_filename|identity_file|private_key_file|pkey|IdentityFile\x01*|cert)\s*=\s*(?:str\()?[{$]*$`)

// loginArgument reports a name used as the key to log in with.
func loginArgument(st *statement, end int) bool {
	start := end - len(lastIdent(st.code[:end]))
	head := st.text[max(0, start-60):start]
	return loginBefore.MatchString(head)
}

// variable reports a name read as a variable in a language that marks them.
func variable(code string, i int) bool {
	if i == 0 {
		return false
	}
	switch code[i-1] {
	case '$', '@', '%', refByte:
		return true
	case '{':
		return i > 1 && code[i-2] == '$'
	case ':':
		return true // $script:name
	}
	return false
}

// reading reports a name of a code that is read: no attribute, no name of an argument, no key.
func reading(code string, i, j int) bool {
	if i > 0 && code[i-1] == '.' && (i < 2 || code[i-2] != '.') && !constantName(code[i:j]) {
		return false
	}
	k := j
	for k < len(code) && code[k] == ' ' {
		k++
	}
	if k >= len(code) {
		return true
	}
	if code[k] == '=' && (k+1 >= len(code) || code[k+1] != '=') {
		return false
	}
	if code[k] == ':' && k+1 < len(code) && code[k+1] != ':' {
		// {name: value} is a key; {x[a:b]} and a ? b : c are not.
		p := i - 1
		for p >= 0 && code[p] == ' ' {
			p--
		}
		if p >= 0 && (code[p] == '{' || code[p] == ',') {
			return p > 0 && code[p] == '{' && code[p-1] == '$'
		}
	}
	return true
}

// constantName reports a name that is a constant or a private field by its spelling: read through
// its class it is still the same name.
func constantName(name string) bool {
	return len(name) > 2 && (name[0] == '_' || name == strings.ToUpper(name))
}
