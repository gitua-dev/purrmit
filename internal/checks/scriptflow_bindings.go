package checks

import (
	"regexp"
	"slices"
	"sort"
	"strings"
)

// What a receiver is. A method called post, send or write belongs to clients of the network, and
// to files, streams, queues and doubles of a test as well: its name proves nothing. What proves it
// is what the name before the dot was given: a client or a connection of a module of the network.
// A parameter or a value of another file stays unknown.

type thing uint8

const (
	nobodyKnows thing = iota
	noNetwork         // a file, a stream, a store, a double
	isNetwork
	isNothing // None, null: the name gets its value elsewhere
)

// nature is what the rules know of a value.
type nature struct {
	thing
	double bool   // stands for a client in a test
	as     string // what a client or a connection is called in the rules (flowClasses)
}

type binding struct {
	nature
	at         int
	code, text string // the value as written, "" when nothing can be said of it
	known      bool   // nature is found already
}

// accepted is a connection another computer opened to this one.
const accepted = "accepted"

// binder knows what the names of a script are given.
type binder struct {
	s     *script
	names aliases
	in    map[nameIn][]*binding // in the order of the statements
	every map[string][]*binding
	funcs map[string]int
	gives map[int][]int // the statements a function gives its result with
}

const (
	// maxBindings bounds the values of one name looked at when it is not clear which one counts.
	maxBindings = 60
	// maxBindingDepth bounds names given from names.
	maxBindingDepth = 6
	// maxValueText bounds the part of a value that is looked at.
	maxValueText = 400
)

var (
	classOf = regexp.MustCompile(`^\s*class\s+(\w+)\s*(?:\(\s*|extends\s+)([\w.]+)`)
	catches = regexp.MustCompile(`^\s*(?:except\b.*\bas|catch\s*\()\s*(\w+)`)

	// netModules are the modules whose functions and objects talk to other computers, by the name
	// they are imported under.
	netModules = wordsIn(`requests httpx aiohttp urllib urllib2 urllib3 socket ssl http.client smtplib ftplib telnetlib websocket websockets boto3 botocore
		paramiko pysftp socketio httplib2 pycurl grpc axios got superagent needle ky undici node-fetch cross-fetch isomorphic-fetch unfetch ws net tls dgram
		http https http2 dns request request-promise request-promise-native socket.io-client nodemailer telegram telebot aiogram telethon pyrogram slack_sdk discord sendgrid twilio minio node-telegram-bot-api telegraf ftp basic-ftp ssh2 ssh2-sftp-client bent phin`)
	// netRoots are the names that mean the network when a script does not say where they are from.
	netRoots = wordsIn(`telegram telebot requests httpx aiohttp axios got superagent needle ky undici urllib3 urllib https fetch navigator urlopen urlretrieve Request smtplib ftplib
		RestClient HTTParty Faraday Excon HTTP WebSocket XMLHttpRequest boto3 dns nodemailer sftp`)

	// clientOf makes a client or a connection, beside flowClasses.
	clientOf = regexp.MustCompile(`^(?:\w+\.)*(?:websockets?\.(?:connect|create_connection|WebSocketApp|WebSocket)|boto3\.(?:client|resource|Session|session)|nodemailer\.createTransport|urllib3\.\w+|[Hh]ttp(?:lib2)?\.Http` +
		`|socketio\.\w*Client|telnetlib\.Telnet|open_sftp|SFTPClient\.\w+|pysftp\.Connection|storage\.Client|S3Client|S3Resource|BlobServiceClient|WebClient|Net\.WebClient|HttpClient|Net::HTTP\.(?:new|start)|Net::HTTP::\w+\.new|Faraday\.new|HTTPClient\.new` +
		`|open_connection|XMLHttpRequest|EventSource|ClientSession|AsyncClient)\s*(?:\(|$)`)
	newObject = regexp.MustCompile(`(?i)^new-object\s+(?:-typename\s+)?["'\x01]*([\w.]+)`)
	netObject = regexp.MustCompile(`(?i)\bnet\.(?:webclient|http\.httpclient|sockets\.\w+)$|\bhttpclient$|\bwebclient$`)

	// doubleOf makes something that only stands for a client: a mock, an application called in
	// this very process.
	doubleOf = regexp.MustCompile(`^(?:\w+\.)*(?:\w*(?:Mock|Fake|Stub|Dummy|Spy)\w*|create_autospec|mock_open|TestClient|TestServer|APIClient|RequestFactory|APIRequestFactory)\s*\(|^(?:jest|vi|sinon|mocker|mock)\.\w+`)
	// doubleInside is a double among the fields of an object.
	doubleInside = regexp.MustCompile(`\b(?:jest|vi|sinon)\.\w+|Mock\s*\(`)
	// inProcess is a client that calls an application of the same process.
	inProcess     = regexp.MustCompile(`\btest_client\s*\(|\b(?:ASGI|WSGI|Mock)Transport\b|[(,]\s*app\s*=`)
	doubleModules = wordsIn(`supertest nock sinon jest-mock vitest msw axios-mock-adapter light-my-request chai-http unittest.mock mock responses respx django.test
		fastapi.testclient starlette.testclient flask.testing rest_framework.test pytest_httpx requests_mock testdouble fetch-mock`)
	// mocksNetwork is a file in which the network itself is replaced for a test.
	mocksNetwork = regexp.MustCompile(`(?:^|[^\w])(?:nock\s*\(|(?:jest|vi)\.mock\s*\(|responses\.(?:activate|add|RequestsMock|post)\b|respx\.(?:mock|post|get)\b|requests_mock\b|httpretty\.|setupServer\s*\(|fetchMock\.|new\s+MockAdapter\b|(?:patch|patch\.object|setattr)\s*\(\s*["']?(?:requests|httpx|urllib|aiohttp|socket)\b)`)

	// localOf makes something that stays on this computer.
	localOf = regexp.MustCompile(`^(?:\w+\.)*(?:open|fdopen|StringIO|BytesIO|TextIOWrapper|\w*Path|joinpath|\w*TemporaryFile|SpooledTemporaryFile|mkstemp|getLogger|createLogger|Logger|pino|Console|ConfigParser|Queue|SimpleQueue|Pipe|socketpair` +
		`|Popen|fork|spawn|exec\w*|createWriteStream|createReadStream|PassThrough|Transform|Writable|Readable|Duplex|Map|Set|WeakMap|MessageChannel|Worker|EventEmitter|dict|list|set|str|deque|defaultdict|OrderedDict|namedtuple|SimpleNamespace` +
		`|express|Flask|FastAPI|Fastify|Router|Blueprint|argparse|ArgumentParser|StringBuilder|StringWriter|StreamWriter|File|Buffer)(?:\.\w+)*\s*\(`)
	// localModules are modules that hold nothing of the network (a store may lie on another
	// computer, but nobody sends keys there with post or send).
	localModules = wordsIn(`io os sys logging csv zipfile tarfile gzip bz2 lzma json yaml toml pickle shutil tempfile pathlib subprocess multiprocessing queue asyncio.subprocess configparser
		sqlite3 psycopg2 psycopg pymysql MySQLdb asyncpg aiosqlite redis pymongo sqlalchemy peewee mongoose sequelize pg mysql mysql2 knex better-sqlite3 ioredis conf configstore electron-store
		fs path stream child_process worker_threads events util readline process console winston pino bunyan log4js rich click typer curses pty struct hashlib copy collections`)
	// dataOf ends an expression that gives data out of an answer.
	dataOf = regexp.MustCompile(`(?:\.(?:json|text|read|decode|splitlines|split|strip|items|keys|values)\(\)|\.(?:text|content|data|body|headers|status|status_code|ok))\s*$`)

	choices  = regexp.MustCompile(`\s+or\s+|\|\||\?\?|\s+if\s+|\s+else\s+|\s\?\s|\s:\s`)
	castOf   = regexp.MustCompile(`\s+as\s+(?:unknown|any|const|[A-Z]\w*).*$`)
	leadsIn  = regexp.MustCompile(`^(?:(?:await|new|yield|async\s+with|with|return)\b\s*|\(\s*0\s*,\s*)`)
	lastName = regexp.MustCompile(`([A-Za-z_][\w$]*)\s*$`)
	// ofModule takes several functions out of one module.
	ofModule = regexp.MustCompile(`=\s*(?:await\s+)?(?:(?:require|import)\s*\(|\w+\s*;?\s*$)|\bopen_connection\s*\(`)
	exports  = regexp.MustCompile(`\b(?:require|import)\s*\(\s*["'` + "`" + `](?:node:)?([^"'` + "`" + `]+)["'` + "`" + `]\s*\)`)
)

func wordsIn(list string) map[string]bool {
	out := map[string]bool{}
	for w := range strings.FieldsSeq(list) {
		out[w] = true
	}
	return out
}

// binder reads what the names of the script are given, once.
func newBinder(s *script, names aliases, funcs map[string]int) *binder {
	b := &binder{s: s, names: names, in: map[nameIn][]*binding{}, every: map[string][]*binding{}, funcs: funcs, gives: map[int][]int{}}
	for i := range s.stmts {
		st := &s.stmts[i]
		if !st.doc {
			b.read(st, i)
		}
	}
	return b
}

func (b *binder) add(st *statement, at int, name string, v binding) {
	if name == "" || st.packed && len(name) <= 2 {
		return
	}
	v.at = at
	if len(v.code) > maxValueText {
		v.code, v.text = v.code[:maxValueText], v.text[:maxValueText]
	}
	key := nameIn{name, st.scope}
	if shared(name) {
		key.scope = 0
	}
	p := &v
	b.in[key] = append(b.in[key], p)
	b.every[name] = append(b.every[name], p)
}

// read keeps what one statement gives to names.
func (b *binder) read(st *statement, at int) {
	code := st.code
	first := firstWord([]byte(code))
	switch first {
	case "import", "from":
		b.imports(st, at)
		return
	case "return":
		b.gives[st.scope] = append(b.gives[st.scope], at)
		return
	case "with", "async":
		if from := strings.Index(code, "with"); b.s.lang == langPython && from >= 0 {
			from += len("with")
			// Each "value as name" of the statement, one after another.
			for {
				as := asName.FindStringSubmatchIndex(code[from:])
				if as == nil {
					break
				}
				k := from
				for k < from+as[0] && (code[k] == ' ' || code[k] == ',' || code[k] == ')') {
					k++
				}
				b.add(st, at, code[from+as[2]:from+as[3]], binding{code: code[k : from+as[0]], text: st.text[k : from+as[0]]})
				from += as[1]
			}
			return
		}
	case "class":
		// class Client(requests.Session), class Client extends Session
		if m := classOf.FindStringSubmatch(code); m != nil {
			b.add(st, at, m[1], binding{code: m[2] + "()", text: m[2] + "()"})
		}
		return
	case "for", "foreach":
		if m := loopOf.FindStringSubmatchIndex(code); m != nil {
			for _, name := range identOf.FindAllString(code[m[2]:m[3]], 6) {
				b.add(st, at, name, binding{})
			}
			return
		}
	case "except", "catch":
		if m := catches.FindStringSubmatch(code); m != nil {
			b.add(st, at, m[1], binding{nature: nature{thing: noNetwork}, known: true})
		}
		return
	}
	from := 0
	for range 4 {
		i := setsAt(code, from)
		if i < 0 {
			return
		}
		value := binding{code: strings.TrimSpace(code[i+1:]), text: strings.TrimSpace(st.text[i+1:])}
		if len(value.code) != len(value.text) {
			value.text = value.code
		}
		b.targets(st, at, strings.TrimSpace(code[from:i]), value)
		from = i + 1
	}
}

// setsAt returns the place of the next "=" outside brackets that sets something, -1 without one.
func setsAt(code string, from int) int {
	depth := 0
	for i := from; i < len(code); i++ {
		switch code[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case '=':
			if depth > 0 {
				continue
			}
			next := byte(' ')
			if i+1 < len(code) {
				next = code[i+1]
			}
			if next == '=' || next == '~' {
				i++
				continue
			}
			if next == '>' || i > from && strings.IndexByte("!<>+-*/%&|^.?", code[i-1]) >= 0 {
				return -1
			}
			return i
		}
	}
	return -1
}

// targets keeps a value for the names on the left of "=".
func (b *binder) targets(st *statement, at int, left string, value binding) {
	if left == "" {
		return
	}
	// name: Type = value
	if i := strings.IndexByte(left, ':'); i > 0 && left[0] != '{' && left[0] != '[' && !strings.Contains(left, "::") && strings.IndexByte(left[:i], '(') < 0 && b.s.lang != langPowerShell {
		left = strings.TrimSpace(left[:i])
	}
	switch last := left[len(left)-1]; {
	case last == '}' || last == ']' || last == ')' || strings.ContainsRune(left, ','):
		if i := strings.IndexAny(left, "{[("); i > 0 && isNameByte(left[i-1]) {
			return // x[key] = value
		}
		// One of several values, unless all of them are of one kind.
		all := b.kindOf(value, st, at, 0)
		value = binding{known: true}
		switch {
		case all.thing == noNetwork, all.thing == isNetwork && ofModule.MatchString(st.code):
			value.nature = all
		case strings.Contains(st.code, ".accept("):
			value.as = accepted
		}
		for _, name := range identOf.FindAllString(left, 12) {
			b.add(st, at, name, value)
		}
	default:
		m := lastName.FindStringSubmatchIndex(left)
		if m == nil {
			return
		}
		if m[2] > 0 && (left[m[2]-1] == '.' || left[m[2]-1] == '>') {
			// client.post = Mock(): the client is one no more.
			if doubleOf.MatchString(value.code) || doubleInside.MatchString(value.code) {
				root := identOf.FindString(left)
				if root == "global" || root == "globalThis" || root == "window" {
					root = left[m[2]:m[3]]
				}
				if root != "" {
					b.add(st, at, root, binding{nature: nature{thing: noNetwork, double: true}, known: true})
				}
			}
			return
		}
		name := left[m[2]:m[3]]
		if module := strings.Trim(value.code, " ;"); module == name || strings.HasPrefix(module, "require") && netRoots[name] {
			// axios = require('axios'), which reads as axios = axios.
			value = moduleBinding(name)
			if netRoots[name] {
				value.thing = isNetwork
			}
		}
		b.add(st, at, name, value)
	}
}

// imports keeps the names a statement imports.
func (b *binder) imports(st *statement, at int) {
	module, list := "", ""
	if b.s.lang == langPython {
		if m := fromImport.FindStringSubmatch(st.code); m != nil {
			module, list = m[1], m[2]
		} else if m := importAs.FindStringSubmatch(st.code); m != nil {
			for item := range strings.SplitSeq(m[1], ",") {
				name, as, found := strings.Cut(strings.TrimSpace(item), " as ")
				if !found {
					as, _, _ = strings.Cut(name, ".")
				}
				b.add(st, at, strings.TrimSpace(as), moduleBinding(strings.TrimSpace(name)))
			}
			return
		}
	} else if m := jsImport.FindStringSubmatch(st.code); m != nil {
		module = strings.TrimPrefix(lastLiteral(st), "node:")
		if name := m[1] + m[2]; name != "" {
			b.add(st, at, name, moduleBinding(module))
		}
		list = strings.ReplaceAll(m[3], ":", " as ")
	}
	for item := range strings.SplitSeq(list, ",") {
		name, as, found := strings.Cut(strings.TrimSpace(item), " as ")
		if !found {
			as = name
		}
		b.add(st, at, strings.TrimSpace(as), moduleBinding(module))
	}
}

func moduleBinding(module string) binding {
	out := binding{known: true}
	switch root, _, _ := strings.Cut(module, "."); {
	case doubleModules[module]:
		out.thing, out.double = noNetwork, true
	case netModules[module], root != "" && netModules[root] && flowModules[root] != "":
		out.thing = isNetwork
	case localModules[module], localModules[root]:
		out.thing = noNetwork
	}
	return out
}

// known tells what a value is, looking at it once.
func (b *binder) known(v *binding, st *statement, depth int) nature {
	if !v.known {
		v.known = true // a name given from itself says nothing
		v.nature = b.kindOf(*v, st, v.at, depth)
	}
	return v.nature
}

// resolve tells what a name is where a statement reads it. found is false for a name the script
// gives nothing to.
func (b *binder) resolve(name string, st *statement, at, depth int) (n nature, found bool) {
	every := b.every[name]
	if depth > maxBindingDepth {
		return n, true
	}
	if shared(name) {
		return b.agree(every, depth), len(every) > 0
	}
	for scope := st.scope; ; scope = b.s.scopes[scope].parent {
		if list := b.in[nameIn{name, scope}]; len(list) > 0 {
			before := 0
			if scope == st.scope {
				before = sort.Search(len(list), func(i int) bool { return list[i].at >= at })
			}
			if before == 0 {
				n = b.agree(list, depth)
			} else {
				n = b.known(list[before-1], st, depth+1)
				for k := before - 2; k >= 0 && k > before-maxBindings && (n.thing == noNetwork && !n.double || n.thing == isNothing); k-- {
					// It was a connection before: which of the two is not sure.
					if b.known(list[k], st, depth+1).thing == isNetwork {
						n = nature{}
					}
				}
			}
			if n.thing != isNothing {
				return n, true
			}
			break
		}
		if scope == 0 {
			break
		}
		if slices.Contains(b.s.scopes[scope].params, name) {
			return nature{}, true
		}
	}
	return b.agree(every, depth), len(every) > 0
}

// agree tells what several values are when all of them are the same.
func (b *binder) agree(list []*binding, depth int) nature {
	all := nature{thing: isNothing}
	if len(list) > maxBindings {
		return nature{}
	}
	for _, v := range list {
		switch n := b.known(v, &b.s.stmts[v.at], depth+1); {
		case n.thing == isNothing:
		case all.thing == isNothing:
			all = n
		case all.thing != n.thing:
			return nature{}
		default:
			all.double = all.double && n.double
		}
	}
	if all.thing == isNothing {
		return nature{}
	}
	return all
}

// kindOf tells what the value of an expression is.
func (b *binder) kindOf(v binding, st *statement, at, depth int) nature {
	if v.code == "" || depth > maxBindingDepth {
		return nature{}
	}
	from, to := 0, len(v.code)
	for from < to {
		if strings.IndexByte(" &$@", v.code[from]) >= 0 {
			from++
		} else if m := leadsIn.FindString(v.code[from:to]); m != "" {
			from += len(m)
		} else if end := closing(v.code[:to], from); v.code[from] == '(' && end < to && strings.Trim(v.code[end+1:to], " ;") == "" {
			from, to = from+1, end
		} else {
			break
		}
	}
	code, text := v.code[from:to], v.text[from:to]
	if m := castOf.FindStringIndex(code); m != nil {
		code, text = code[:m[0]], text[:m[0]]
	}
	if code == "" {
		return nature{}
	}
	switch c := code[0]; {
	case c == strByte, c == '"', c == '\'', c == '`', c == '[', c == '{', c == '/', c == '-', c >= '0' && c <= '9':
		if strings.Trim(code, "\"'` ;") == "" {
			return nature{thing: isNothing}
		}
		return nature{thing: noNetwork, double: doubleInside.MatchString(code)}
	}
	switch strings.TrimRight(code, " ;") {
	case "None", "null", "undefined", "nil", "false", "False", "undef":
		return nature{thing: isNothing}
	case "true", "True":
		return nature{thing: noNetwork}
	}
	if parts := outsideBrackets(code, choices); len(parts) > 1 {
		return b.oneOf(parts, code, text, st, at, depth)
	}
	if doubleOf.MatchString(code) || inProcess.MatchString(code) {
		return nature{thing: noNetwork, double: true}
	}
	if m := exports.FindStringSubmatch(text); m != nil && strings.HasPrefix(text, m[0]) {
		rest := code[len(m[0]):]
		if known := flowModules[m[1]]; known != "" && strings.Trim(rest, " ;") != "" {
			code, text = known+rest, known+text[len(m[0]):]
		} else {
			return moduleBinding(m[1]).nature
		}
	}
	code = b.names.rewritten(code)
	for _, c := range flowClasses {
		if c.re.MatchString(code) {
			return nature{thing: isNetwork, as: c.as}
		}
	}
	if m := newObject.FindStringSubmatch(text); m != nil {
		if netObject.MatchString(m[1]) {
			return nature{thing: isNetwork}
		}
		return nature{thing: noNetwork}
	}
	if clientOf.MatchString(code) {
		return nature{thing: isNetwork}
	}
	return b.chain(code, st, at, depth)
}

// oneOf is kindOf for a choice of values: a or b, c ? a : b.
func (b *binder) oneOf(parts [][2]int, code, text string, st *statement, at, depth int) nature {
	all := nature{thing: isNothing}
	for _, p := range parts {
		if strings.TrimSpace(code[p[0]:p[1]]) == "" {
			continue
		}
		n := b.kindOf(binding{code: code[p[0]:p[1]], text: text[p[0]:p[1]]}, st, at, depth+1)
		switch {
		case n.thing == isNetwork:
			return n
		case n.thing == isNothing:
		case all.thing == isNothing:
			all = n
		case all.thing != n.thing:
			all = nature{}
		}
	}
	if all.thing == isNothing {
		return nature{}
	}
	return all
}

// outsideBrackets splits a code at the matches of an expression that stand outside brackets.
func outsideBrackets(code string, re *regexp.Regexp) [][2]int {
	locs := re.FindAllStringIndex(code, 12)
	if locs == nil {
		return nil
	}
	var out [][2]int
	depth, i, start := 0, 0, 0
	for _, loc := range locs {
		for ; i < loc[0]; i++ {
			switch code[i] {
			case '(', '[', '{':
				depth++
			case ')', ']', '}':
				depth--
			}
		}
		if depth == 0 && loc[0] >= start {
			out = append(out, [2]int{start, loc[0]})
			start = loc[1]
		}
	}
	if start == 0 {
		return nil
	}
	return append(out, [2]int{start, len(code)})
}

// chain is kindOf for names, attributes and calls: root.method(…).method(…).
func (b *binder) chain(code string, st *statement, at, depth int) nature {
	end := 0
	for end < len(code) && isNameByte(code[end]) {
		end++
	}
	root, rest := code[:end], code[end:]
	if root == "" {
		return nature{}
	}
	if dataOf.MatchString(rest) {
		return nature{thing: noNetwork}
	}
	n, found := b.resolve(root, st, at, depth)
	if !found {
		switch {
		case netRoots[root]:
			n.thing = isNetwork
		case doubleModules[root]:
			return nature{thing: noNetwork, double: true}
		case localModules[root] && strings.HasPrefix(rest, "."):
			return nature{thing: noNetwork}
		}
	}
	switch n.thing {
	case noNetwork:
		return n
	case isNetwork:
		if strings.Contains(rest, "socketpair") {
			return nature{thing: noNetwork}
		}
		if strings.Trim(rest, " ;") != "" {
			n.as = ""
		}
		return n
	}
	_, own := b.funcs[bareName(root)]
	if !own && localOf.MatchString(code) {
		return nature{thing: noNetwork}
	}
	if own && strings.HasPrefix(rest, "(") && strings.Trim(rest[closing(rest, 0):], ") ;") == "" {
		return b.givenBy(bareName(root), depth)
	}
	return n
}

// givenBy tells what a function of the script gives back.
func (b *binder) givenBy(name string, depth int) nature {
	out := nature{thing: isNothing}
	if depth > maxBindingDepth {
		return nature{}
	}
	for k, i := range b.gives[b.funcs[name]] {
		st := &b.s.stmts[i]
		m := returnOf.FindStringSubmatchIndex(st.code)
		if m == nil || m[2] < 0 || k > maxBindings {
			continue
		}
		n := b.kindOf(binding{code: st.code[m[2]:m[3]], text: st.text[m[2]:m[3]]}, st, i, depth+2)
		switch {
		case n.thing == isNetwork:
			return n
		case out.thing == isNothing:
			out = n
		case out.thing != n.thing:
			out = nature{}
		}
	}
	if out.thing == isNothing {
		return nature{}
	}
	return out
}
