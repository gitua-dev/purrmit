package checks

import (
	"regexp"
	"strings"
)

// Names of a script: which words a statement holds (a cheap test before any expression is tried),
// what a function header names, and which name stands for a function of a module. A script may
// call exec as `e`, os.system as getattr(os, "system") and requests as `r`: the statements are
// rewritten to the plain names first, so that every rule knows one spelling.

// wordSet tells what kinds of words a statement holds.
type wordSet uint32

const (
	wordSecret wordSet = 1 << iota // a place with keys
	wordEnviron
	wordNet
	wordDecode
	wordFetch
	wordRun
	wordWrite
	wordShell  // a connection
	wordTool   // a program a shell starts
	wordUnpack // a program that decodes
	wordAlias  // an import, or another way to name a function
	wordReturn
	wordCond
)

func bitsOf(set wordSet, words string, into map[string]wordSet) {
	for w := range strings.FieldsSeq(words) {
		into[w] |= set
	}
}

// flowWords are the words of the rules in lower case, as runs of letters, digits and "_".
var flowWords = func() map[string]wordSet {
	m := map[string]wordSet{}
	bitsOf(wordSecret, `ssh id_rsa id_ed25519 id_ecdsa id_dsa aws credentials gnupg netrc pypirc kube docker gcloud
		application_default_credentials azure gh shadow claude codex bash_history zsh_history login cookies key4 wallet
		password keychain solana electrum npmrc env pem pgpass vault s3cfg rclone tdata logins exodus`, m)
	bitsOf(wordEnviron, `environ env printenv childitem gci _env getenv environment export environb`, m)
	bitsOf(wordNet, `post put patch get request send sendall sendto urlopen urlretrieve axios fetch got write end
		gethostbyname getaddrinfo lookup resolve resolve4 resolvetxt storbinary http https restclient faraday httparty curl uploadstring
		uploadfile uploaddata upload_file upload_fileobj webrequest restmethod iwr irm wget nc ncat netcat scp sftp dig nslookup
		host telnet ping openssl tcp udp rsync s3 s3api gsutil rclone ftp tftp lftp socat mail sendmail send_message sendbeacon
		curl_exec curl_setopt file_get_contents fwrite ssh mutt put_object putobject mailmessage downloadstring curl_init xh
		gethostbyname_ex postform delete head stream websocket superagent needle ky puts print send_text send_bytes query uri excon newrequest`, m)
	bitsOf(wordDecode, `b64decode b32decode b85decode a85decode b16decode decodebytes decodestring atob buffer decode64
		urlsafe_b64decode standard_b64decode base64_decode frombase64string fromhex unhexlify a2b_hex a2b_base64 codecs decompress
		marshal chr fromcharcode fromcodepoint charcodeat ord bytes bytearray inflatesync inflaterawsync gunzipsync unzipsync brotlidecompresssync
		gzinflate gzuncompress str_rot13 hex2bin unpack unpack1 pack reverse char bxor translate`, m)
	bitsOf(wordFetch, `urlopen urlretrieve requests httpx aiohttp undici urllib3 fetch axios got net uri httparty file_get_contents curl_exec lwp
		iwr irm webrequest restmethod downloadstring downloadfile downloaddata download_file download curl wget recv recvfrom gets fgets fread
		socket_read getresponse https http makefile readline`, m)
	bitsOf(wordRun, `exec eval execfile function system popen execv execve execvp execvpe execl execlp execle spawn spawnl spawnv spawnlp startfile
		subprocess check_output check_call getoutput getstatusoutput spawnsync execsync execfilesync child_process
		create_subprocess_shell create_subprocess_exec iex expression scriptblock instance_eval class_eval module_eval functiontype runsource
		shell_exec passthru proc_open popen3 capture2 capture2e capture3 execa command runinthiscontext runinnewcontext runincontext
		compilefunction script _compile cdll loadlibrary run_path exec_module spec_from_file_location require import dlopen
		process fork assert runinterminal import_module getattr invokescript load`, m)
	bitsOf(wordWrite, `write write_bytes write_text writefile writefilesync appendfile appendfilesync writelines open copyfileobj createwritestream
		file_put_contents pipe copy copy2 copyfile copyfilesync tarfile zipfile make_archive outfile content add writeallbytes writealltext`, m)
	bitsOf(wordShell, `dup2 connect tcpclient fsockopen tcpsocket socket net createconnection tcp udp dial
		stdin stdout inet connect_ex getstream open_connection`, m)
	bitsOf(wordTool, `nc ncat netcat socat telnet mkfifo mknod st curl wget scp sftp rsync crontab bash sh zsh dash ksh ash powershell pwsh python python3 node
		perl ruby php base64 xxd openssl tr rev source at tee cp mv tar zip gpg dd cat echo cron ssh awk printenv`, m)
	bitsOf(wordUnpack, `base64 base32 xxd openssl tr rev gunzip zcat uudecode gpg uudeview basenc`, m)
	bitsOf(wordAlias, `import require getattr __import__ __builtins__ builtins __dict__ vars globals globalthis window session client asyncclient clientsession
		httpsconnection httpconnection socket websocket xmlhttprequest popen system exec eval smtp smtp_ssl ftp create request connect createconnection
		b64decode atob fetch urlopen function wrap_socket tcpsocket fsockopen create_connection check_output subprocess child_process`, m)
	bitsOf(wordReturn, `return yield resolve echo cat print`, m)
	bitsOf(wordCond, `if unless`, m)
	return m
}()

// wordsOf returns the kinds of words of a text. It looks at each word once.
func wordsOf(text string) wordSet {
	var set wordSet
	var buf [32]byte
	n := 0
	for i := 0; i <= len(text); i++ {
		if i < len(text) && isNameByte(text[i]) {
			if n < len(buf) {
				c := text[i]
				if c >= 'A' && c <= 'Z' {
					c += 'a' - 'A'
				}
				buf[n] = c
			}
			n++
			continue
		}
		if n > 1 && n <= len(buf) {
			set |= flowWords[string(buf[:n])]
		}
		n = 0
	}
	return set
}

var (
	pythonDef = regexp.MustCompile(`^\s*(?:async\s+)?def\s+(\w+)\s*[!?]?\s*(?:\(|$)`)
	jsDef     = regexp.MustCompile(`(?:^|[^\w$.])(?:function|func|fn|sub|filter)\b\s*\*?\s*(?:\([^()]*\)\s*)?([\w$-]*)\s*[<(]?`)
	arrowDef  = regexp.MustCompile(`(?:(?:^|\s)(?:const|let|var|this\.|)\s*([\w$]+)\s*(?::[^=]*)?=\s*)?(?:async\s*)?(\([^()]*(?:\([^()]*\)[^()]*)*\)|[\w$]+)\s*(?::[^=()]*)?=>\s*$`)
	methodDef = regexp.MustCompile(`^\s*(?:(?:public|private|protected|static|async|get|set|override|export|default)\s+)*[*#]?([\w$]+)\s*\(`)
	shellDef  = regexp.MustCompile(`^\s*(?:function\s+)?([\w-]+)\s*(?:\(\s*\))?\s*$`)
)

// functionHeader reads the header of a function: its name, "" for one without, and the names of
// its parameters.
func functionHeader(code string, lang scriptLang) (name string, params []string, ok bool) {
	switch lang {
	case langPython, langRuby:
		m := pythonDef.FindStringSubmatch(code)
		if m == nil {
			return "", nil, false
		}
		if i := strings.IndexByte(code, '('); i >= 0 {
			params = paramNames(code[i:])
		}
		return m[1], params, true
	case langShell:
		m := shellDef.FindStringSubmatch(code)
		if m == nil || blockWords[strings.ToLower(m[1])] {
			return "", nil, false
		}
		return m[1], nil, true
	}
	tail := code
	if len(tail) > 1000 {
		tail = tail[len(tail)-1000:]
	}
	if strings.HasSuffix(strings.TrimRight(tail, " "), "=>") {
		if m := arrowDef.FindStringSubmatch(tail); m != nil {
			return m[1], paramNames(m[2]), true
		}
		return "", nil, true
	}
	if strings.Contains(tail, "func") || strings.Contains(tail, "fn ") || strings.Contains(tail, "sub") || strings.Contains(tail, "filter") {
		if all := jsDef.FindAllStringSubmatchIndex(tail, -1); all != nil {
			m := all[len(all)-1]
			name = tail[m[2]:m[3]]
			if name == "" {
				if a := assignTarget.FindStringSubmatch(tail); a != nil {
					name = a[1]
				}
			}
			if i := strings.LastIndexByte(tail[:max(m[1], 0)], '('); i >= 0 {
				params = paramNames(tail[i:])
			}
			return name, params, true
		}
	}
	if strings.IndexByte(tail, '.') >= 0 || strings.IndexByte(tail, '(') < 0 {
		return "", nil, false
	}
	if m := methodDef.FindStringSubmatch(tail); m != nil && !blockWords[strings.ToLower(m[1])] {
		return m[1], paramNames(tail[strings.IndexByte(tail, '('):]), true
	}
	return "", nil, false
}

var assignTarget = regexp.MustCompile(`([\w$]+)\s*[:=]\s*(?:async\s+)?function`)

// paramNames returns the names of a list of parameters: the first word of each, or the names of
// a destructured one.
func paramNames(list string) []string {
	list = strings.TrimPrefix(strings.TrimSpace(list), "(")
	var out []string
	for _, p := range splitArgs(list) {
		p = strings.TrimLeft(p, " *&$@{[.")
		n := 0
		for n < len(p) && isNameByte(p[n]) {
			n++
		}
		if n > 0 && len(out) < 30 {
			out = append(out, p[:n])
		}
	}
	return out
}

// splitArgs splits code at the commas outside brackets, up to the bracket that closes it.
func splitArgs(code string) []string {
	var out []string
	for _, r := range argRanges(code, 0, len(code)) {
		out = append(out, code[r[0]:r[1]])
	}
	return out
}

// argRanges is splitArgs as positions, for the part [from,to) of a code.
func argRanges(code string, from, to int) [][2]int {
	var out [][2]int
	depth, start := 0, from
	for i := from; i < to; i++ {
		switch code[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
			if depth < 0 {
				return append(out, [2]int{start, i})
			}
		case ',':
			if depth == 0 {
				out = append(out, [2]int{start, i})
				start = i + 1
			}
		}
	}
	return append(out, [2]int{start, to})
}

// closing returns where the bracket opened at i closes, or the end of the code.
func closing(code string, i int) int {
	depth := 0
	for k := i; k < len(code); k++ {
		switch code[k] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
			if depth <= 0 {
				return k
			}
		}
	}
	return len(code)
}

// flowModules are the modules whose functions the rules know.
var flowModules = map[string]string{
	"os": "os", "subprocess": "subprocess", "requests": "requests", "httpx": "httpx", "aiohttp": "aiohttp", "urllib": "urllib",
	"urllib.request": "urllib.request", "urllib3": "urllib3", "base64": "base64", "binascii": "binascii", "codecs": "codecs", "zlib": "zlib",
	"gzip": "gzip", "bz2": "bz2", "lzma": "lzma", "marshal": "marshal", "socket": "socket", "pty": "pty", "builtins": "builtins",
	"importlib": "importlib", "importlib.util": "importlib.util", "http.client": "http.client", "smtplib": "smtplib", "ftplib": "ftplib", "shutil": "shutil", "runpy": "runpy",
	"code": "code", "types": "types", "ctypes": "ctypes", "asyncio": "asyncio", "json": "json", "pathlib": "pathlib",
	"child_process": "child_process", "https": "https", "http": "http", "net": "net", "tls": "net", "vm": "vm", "fs": "fs", "fs/promises": "fs",
	"axios": "axios", "node-fetch": "fetch", "dns": "dns", "dns/promises": "dns", "ws": "WebSocket", "undici": "undici", "got": "got", "module": "module", "execa": "execa",
	"tarfile": "tarfile", "zipfile": "zipfile", "websocket": "websocket", "paramiko": "paramiko",
}

// flowClasses are what a name assigned from a call of one of them stands for.
var flowClasses = []struct {
	re *regexp.Regexp
	as string
}{
	{regexp.MustCompile(`^(?:await\s+)?requests\.[sS]ession\s*\(`), "requests"},
	{regexp.MustCompile(`^(?:await\s+)?httpx\.(?:Async)?Client\s*\(`), "httpx"},
	{regexp.MustCompile(`^aiohttp\.ClientSession\s*\(`), "aiohttp"},
	{regexp.MustCompile(`^axios\.create\s*\(`), "axios"},
	{regexp.MustCompile(`^http\.client\.HTTPS?Connection\s*\(`), "http.client.conn"},
	{regexp.MustCompile(`^smtplib\.SMTP(?:_SSL)?\s*\(`), "smtplib.conn"},
	{regexp.MustCompile(`^ftplib\.FTP(?:_TLS)?\s*\(`), "ftplib.conn"},
	{regexp.MustCompile(`^socket\.(?:socket|create_connection)\s*\(`), "socket.conn"},
	{regexp.MustCompile(`^(?:new\s+)?net\.(?:Socket|connect|createConnection)\s*\(`), "net.conn"},
	{regexp.MustCompile(`^https?\.request\s*\(`), "https.req"},
	{regexp.MustCompile(`^(?:new\s+)?WebSocket\s*\(`), "WebSocket.conn"},
	{regexp.MustCompile(`^(?:new\s+)?XMLHttpRequest\s*(?:\(|;|$)`), "XMLHttpRequest.conn"},
	{regexp.MustCompile(`^[\w.()]*\bwrap_socket\s*\(`), "socket.conn"},
	{regexp.MustCompile(`^websockets?\.(?:connect|create_connection|client\.connect)\s*\(`), "WebSocket.conn"},
	{regexp.MustCompile(`^urllib3\.PoolManager\s*\(`), "urllib3"},
	{regexp.MustCompile(`^(?:TCPSocket\.(?:new|open)|fsockopen|pfsockopen)\s*\(`), "socket.conn"},
}

var (
	importAs   = regexp.MustCompile(`^\s*import\s+([\w., ]+?)\s*$`)
	fromImport = regexp.MustCompile(`^\s*from\s+([\w.]+)\s+import\s+\(?\s*([\w., *]+?)\s*,?\s*\)?\s*$`)
	jsImport   = regexp.MustCompile(`^\s*import\s+(?:\*\s+as\s+([\w$]+)|([\w$]+)?\s*,?\s*(?:\{([^}]*)\})?)\s*from\b`)
	jsRequire  = regexp.MustCompile(`(?:\b(?:const|let|var)\s+|,\s*|^\s*)(?:([\w$]+)|\{([^}]*)\})\s*=\s*(?:await\s+)?(?:require|import)\s*\(\s*["'` + "`" + `]`)
	dottedOnly = regexp.MustCompile(`^\s*(?:(?:const|let|var|my|local)\s+)?\$?([A-Za-z_][\w$]*)\s*=\s*([A-Za-z_][\w.]*)\s*$`)
	classFrom  = regexp.MustCompile(`^\s*(?:(?:const|let|var|my|local)\s+)?\$?([A-Za-z_][\w$]*)\s*=\s*`)
	withClass  = regexp.MustCompile(`^\s*(?:async\s+)?with\s+(.*)\s+as\s+\(?(\w+)`)
	reflect    = regexp.MustCompile(`\b(?:getattr|vars|__import__|__builtins__|__dict__|import_module|globals|globalThis|window|require|builtins)\b|\(\s*0\s*,\s*eval\s*\)`)

	joinNames   = regexp.MustCompile(`(["'])([\w.]*)["']\s*\+\s*["']([\w.]*)["']`)
	callModule  = regexp.MustCompile(`(?:\b__import__|\b(?:importlib\.)?import_module|\brequire)\s*\(\s*["'](?:node:)?([\w./]+)["']\s*\)`)
	attrGet     = regexp.MustCompile(`\bgetattr\s*\(\s*([\w.]+)\s*,\s*["'](\w+)["']\s*(?:,[^()]*)?\)`)
	attrVars    = regexp.MustCompile(`\bvars\s*\(\s*([\w.]+)\s*\)\s*\[\s*["'](\w+)["']\s*\]|\b([\w.]+?)\.__dict__\s*\[\s*["'](\w+)["']\s*\]`)
	attrIndex   = regexp.MustCompile(`\b(__builtins__|globalThis|window|global|child_process|os|subprocess|builtins|Buffer)(?:\?\.)?\[\s*["'](\w+)["']\s*\]`)
	builtinName = regexp.MustCompile(`\b(?:__builtins__|builtins|globalThis|window|global)\s*\.\s*(\w)`)
	indirectRun = regexp.MustCompile(`\(\s*0\s*,\s*(eval|[\w$]+\.\w+)\s*\)`)
)

// plainFunctions are the bare functions another name may stand for.
var plainFunctions = map[string]bool{"exec": true, "eval": true, "fetch": true, "atob": true, "Function": true, "urlopen": true, "compile": true, "__import__": true, "getattr": true, "require": true}

// reflected rewrites the ways to name a function by a string: getattr(os, "system"),
// __import__("os").system, vars(builtins)["exec"].
func reflected(text string) string {
	for strings.Contains(text, "+") {
		next := joinNames.ReplaceAllString(text, "$1$2$3$1")
		if next == text || len(next) >= len(text) {
			break
		}
		text = next
	}
	text = callModule.ReplaceAllStringFunc(text, func(m string) string {
		name := callModule.FindStringSubmatch(m)[1]
		if known, ok := flowModules[name]; ok {
			return known
		}
		return m
	})
	text = attrGet.ReplaceAllString(text, "$1.$2")
	text = attrVars.ReplaceAllString(text, "$1$3.$2$4")
	text = attrIndex.ReplaceAllString(text, "$1.$2")
	text = builtinName.ReplaceAllString(text, "$1")
	return indirectRun.ReplaceAllString(text, "$1")
}

// aliases maps the names of a script to what they stand for.
type aliases map[string]string

func (a aliases) set(name, target string) {
	name = strings.TrimSpace(name)
	if name == "" || name == target || len(a) > 2000 {
		return
	}
	a[name] = target
}

// importList reads "a as b, c" (or "a: b, c") of a module.
func (a aliases) importList(module, list string) {
	for item := range strings.SplitSeq(list, ",") {
		item = strings.TrimSpace(strings.Replace(item, ":", " as ", 1))
		name, as, found := strings.Cut(item, " as ")
		name = strings.TrimSpace(name)
		if name == "" || name == "*" {
			continue
		}
		if !found {
			as = name
		}
		target := module + "." + name
		switch {
		case module == "builtins", module == "urllib.request" && name == "urlopen", name == "default":
			target = name
			if name == "default" {
				target = module
			}
		case flowModules[target] != "":
			target = flowModules[target]
		}
		a.set(as, target)
	}
}

// collectAliases reads the imports of a script and the names given to functions the rules know,
// and rewrites the names given by strings.
func (s *script) collectAliases() (a aliases, classes map[string]string) {
	a, classes = aliases{}, map[string]string{}
	for i := range s.stmts {
		st := &s.stmts[i]
		if st.words&wordAlias == 0 || st.doc || s.lang == langShell || len(st.text) > maxRuleLine {
			continue
		}
		if s.lang != langPowerShell && s.lang != langJS {
			st.reflected(s.lang)
		}
		if s.lang == langPython {
			if m := fromImport.FindStringSubmatch(st.code); m != nil {
				if module, ok := flowModules[m[1]]; ok {
					a.importList(module, m[2])
				}
				continue
			}
			if m := importAs.FindStringSubmatch(st.code); m != nil {
				for item := range strings.SplitSeq(m[1], ",") {
					name, as, found := strings.Cut(strings.TrimSpace(item), " as ")
					if module, ok := flowModules[strings.TrimSpace(name)]; ok && found {
						a.set(as, module)
					}
				}
				continue
			}
		} else {
			if m := jsImport.FindStringSubmatch(st.code); m != nil {
				if module, ok := flowModules[strings.TrimPrefix(lastLiteral(st), "node:")]; ok {
					a.set(m[1]+m[2], module)
					a.importList(module, m[3])
				}
				continue
			}
			if hasAny(st.code, "require", "import") {
				for _, m := range jsRequire.FindAllStringSubmatchIndex(st.code, 8) {
					rest := st.text[m[1]:]
					end := strings.IndexAny(rest, "\"'`")
					if end < 0 || !wholeModule.MatchString(rest[end+1:]) {
						continue // require('https').request(…) is no module
					}
					if module, ok := flowModules[strings.TrimPrefix(rest[:end], "node:")]; ok {
						if m[2] >= 0 {
							a.set(st.code[m[2]:m[3]], module)
						} else {
							a.importList(module, st.code[m[4]:m[5]])
						}
					}
				}
			}
			if s.lang == langJS {
				st.reflected(s.lang)
			}
			if m := destructured.FindStringSubmatch(st.code); m != nil {
				a.importList(m[2], m[1])
			}
		}
	}
	for i := range s.stmts {
		st := &s.stmts[i]
		if st.words&wordAlias == 0 || st.doc || s.lang == langShell || len(st.text) > maxRuleLine {
			continue
		}
		code := a.rewritten(st.code)
		if m := dottedOnly.FindStringSubmatch(code); m != nil {
			root, _, dotted := strings.Cut(m[2], ".")
			if plainFunctions[m[2]] || dotted && flowModules[root] != "" {
				if !st.packed || len(m[1]) > 2 {
					a.set(m[1], m[2])
				}
			}
			continue
		}
		name, value := "", ""
		if m := classFrom.FindStringSubmatchIndex(code); m != nil {
			name, value = code[m[2]:m[3]], code[m[1]:]
		} else if m := withClass.FindStringSubmatch(code); m != nil {
			name, value = m[2], m[1]
		}
		if name == "" || st.packed && len(name) <= 2 {
			continue
		}
		for _, c := range flowClasses {
			if c.re.MatchString(value) {
				classes[name] = c.as
				break
			}
		}
	}
	return a, classes
}

// wholeModule ends the import of a module that is not used in the same expression.
var wholeModule = regexp.MustCompile(`^\s*\)(?:\.default)?\s*(?:$|[;,)]|as\b)`)

var destructured = regexp.MustCompile(`^\s*(?:const|let|var)\s*\{([^}]*)\}\s*=\s*(child_process|fs|vm|http|https|net|axios)\s*$`)

func lastLiteral(st *statement) string {
	if len(st.lits) == 0 {
		return ""
	}
	return st.lits[len(st.lits)-1].content
}

// reflected rewrites the names a statement gives by strings.
func (s *statement) reflected(lang scriptLang) {
	if hasAny(s.code, "getattr", "vars", "__", "import", "global", "window", "require", "builtins", "eval") && reflect.MatchString(s.code) {
		if text := reflected(s.text); text != s.text {
			s.reread(text, lang)
		}
	}
}

// reread replaces the text of a statement and reads its strings again.
func (s *statement) reread(text string, lang scriptLang) {
	again := readScript(text, lang)
	if len(again.stmts) != 1 {
		return
	}
	s.text, s.code, s.lits = again.stmts[0].text, again.stmts[0].code, again.stmts[0].lits
	s.words |= wordsOf(s.text)
}

// rewritten returns a code with the names replaced by what they stand for.
func (a aliases) rewritten(code string) string {
	st := statement{text: code, code: code}
	a.apply(&st)
	return st.code
}

// apply replaces the names of a statement by what they stand for: a name in the code, not one
// after a dot, not one being set and not the name of an argument.
func (a aliases) apply(s *statement) {
	if len(a) > 0 {
		s.rename(func(name string) string { return a[name] })
	}
}

// applyClasses replaces the names of clients and connections by the names the rules know, where
// a name holds one: the same name may be a socket in one function and a file in another.
func (a aliases) applyClasses(s *statement, b *binder, classes map[string]string, at int) {
	s.rename(func(name string) string {
		if classes[name] == "" {
			return ""
		}
		if n, _ := b.resolve(name, s, at, 0); n.thing == isNetwork {
			return n.as
		}
		return ""
	})
}

func (s *statement) rename(to func(string) string) {
	var text, code strings.Builder
	last := 0
	shift := 0
	var moves [][2]int // position in the old text, shift after it
	for i := 0; i < len(s.code); {
		if !isNameByte(s.code[i]) {
			i++
			continue
		}
		j := i
		for j < len(s.code) && isNameByte(s.code[j]) {
			j++
		}
		target := to(s.code[i:j])
		if target == "" || !freeName(s.code, i, j) || strings.HasPrefix(s.code[i:], target+".") || strings.HasPrefix(s.code[i:], target+"(") {
			i = j
			continue
		}
		if target == "builtins" && j < len(s.code) && s.code[j] == '.' {
			// b.exec is exec.
			target = ""
			j++
		}
		text.WriteString(s.text[last:i])
		code.WriteString(s.code[last:i])
		text.WriteString(target)
		code.WriteString(target)
		shift += len(target) - (j - i)
		moves = append(moves, [2]int{j, shift})
		last = j
		i = j
	}
	if last == 0 {
		return
	}
	text.WriteString(s.text[last:])
	code.WriteString(s.code[last:])
	s.text, s.code = text.String(), code.String()
	if len(s.lits) > 0 {
		lits := make([]literal, len(s.lits))
		copy(lits, s.lits)
		at := func(p int) int {
			d := 0
			for _, m := range moves {
				if p >= m[0] {
					d = m[1]
				}
			}
			return p + d
		}
		for k := range lits {
			lits[k].start, lits[k].end = at(lits[k].start), at(lits[k].end)
		}
		s.lits = lits
	}
	s.words |= wordsOf(s.code)
}

// freeName reports a word of a code that reads a name: no attribute, no target of an assignment,
// no name of an argument, no key of an object.
func freeName(code string, i, j int) bool {
	if i > 0 && code[i-1] == '.' && (i < 2 || code[i-2] != '.') {
		return false
	}
	k := j
	for k < len(code) && code[k] == ' ' {
		k++
	}
	if k < len(code) && code[k] == '=' && (k+1 >= len(code) || code[k+1] != '=' && code[k+1] != '>') {
		return false
	}
	return true
}
