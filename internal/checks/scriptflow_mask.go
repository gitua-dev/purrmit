package checks

import (
	"regexp"
	"strings"

	"github.com/gitua-dev/purrmit/internal/access"
	"github.com/gitua-dev/purrmit/internal/secrets"
)

// The credentials in a line of code. A quoted line may hold a key of its own beside the one it is
// quoted for: a header, a login, a cookie. maskCode hides the text of every string that stands
// where a credential does, in any language: after a name that says so ("X-API-Key": "…",
// token="…", 'Cookie' => '…', set("Authorization", "…"), "Name: …"), in a login (auth=("u", "p"),
// -u u:p), in an address (https://u:p@host, ?key=…). It knows nothing of the language but its
// strings. What is not sure to be harmless is hidden; the code around the strings stays, and so
// do the names of files and variables, which the finding is about.

var (
	credentialName = regexp.MustCompile(`(?i)token|secret|passw|pwd|key|auth|cookie|credential|bearer|session|signature|cert|login|usr?pwd`)
	// holdsHeaders are the names of a set of headers or of cookies: every value in it that is not
	// known to be harmless may be a key.
	holdsHeaders = regexp.MustCompile(`(?i)^(?:-*(?:custom|extra|default)?_?-?headers?|\w*httpheader|-h|cookies?|cookie_?jar|setrequestheader|setheader|addheader|add_header|set_header|putheader|request)$`)
	plainHeaders = wordsIn(`content-type accept accept-encoding accept-language user-agent content-length content-encoding content-disposition host origin referer
		cache-control connection pragma transfer-encoding expect range if-none-match if-modified-since x-requested-with te upgrade date method mode type name contenttype`)
	// loginCalls take a user and a password, or encode them for a header.
	loginCalls = regexp.MustCompile(`(?i)^(?:.*auth|login|.*credentials?|.*password|.*token|.*secret|btoa|.*b64encode|encodebytes|base64_encode|strict_encode64|encode64|set_?cookie|setx|setenv|putenv)$`)
	// readsPlace are the calls whose argument names a file or a variable, not its value.
	readsPlace = regexp.MustCompile(`(?i)(?:^|[^\w])(?:open|path|join|resolve|expanduser|expandvars|readfile(?:sync)?|createreadstream|read|file_get_contents|getenv|environ|env|fetch|env\.get|environ\.get|fopen|file|get-content|cat|require|import|expand_path|home|loads?file)$`)
	userOption = regexp.MustCompile(`^(?:-u|-U|--user|--proxy-user|--login)$`)
	// valueOption are options whose value is a credential though the name does not say it.
	valueOption  = regexp.MustCompile(`^(?:-b|--cookie|--oauth2-bearer|--http-password|--pass|--proxy-pass|-H|--header|--proxy-header)$`)
	userAndPass  = regexp.MustCompile(`(://)([^\s"'` + "`" + `<>/?#]*)@`)
	portAndPath  = regexp.MustCompile(`^[^:]*:\d+$`)
	variableOnly = regexp.MustCompile(`^(?:\$\{?\w+\}?|\$\(\w+\)|#?\{[\w.]*\}|%[sdr]|\s)*$`)
)

// maxMaskedCode bounds the part of a line that is read; what follows it is dropped.
const maxMaskedCode = 20_000

type codeMasker struct {
	s     string
	out   strings.Builder
	at    int // written up to here
	stack []codeBracket
	// name is the last word that may name a value, sep whether it is followed by a sign that
	// gives it one.
	name     string
	named    bool // name is a whole string: it may be followed by a comma
	sep      bool
	comma    bool // the sign was only a comma: what follows may be the next name as well
	lastWord string
}

type codeBracket struct {
	kind   byte
	hide   bool // every string in it is a value of a credential
	header bool // every value in it is that of a header
	place  bool // the strings in it name files or variables
	count  int
}

// maskCode masks the credentials in the strings of a line of code. A line without a string or a
// name of a credential stays as it is.
func maskCode(s string) string {
	if len(s) > maxMaskedCode {
		s = s[:maxMaskedCode]
	}
	if strings.Contains(s, "@") && strings.Contains(s, "://") {
		s = userAndPass.ReplaceAllStringFunc(s, func(m string) string {
			who := m[3 : len(m)-1]
			if portAndPath.MatchString(who) || variableOnly.MatchString(who) {
				return m
			}
			return "://" + secrets.Mask + "@"
		})
	}
	if !strings.ContainsAny(s, "\"'`") || !credentialName.MatchString(s) && !strings.Contains(s, "eader") && !strings.Contains(s, "X-") && !strings.Contains(s, "x-") && !optionInside.MatchString(s) {
		return s
	}
	m := codeMasker{s: s, stack: make([]codeBracket, 1, 16)}
	m.run()
	return m.out.String()
}

var optionInside = regexp.MustCompile(`(?:^|[\s"'` + "`" + `,\[(])(?:-u|-b|-H|--user|--header|--pass)`)

func (m *codeMasker) top() *codeBracket { return &m.stack[len(m.stack)-1] }

func (m *codeMasker) hide(from, to int) {
	if to > from {
		m.out.WriteString(m.s[m.at:from] + secrets.Mask)
		m.at = to
	}
}

func (m *codeMasker) run() {
	s := m.s
	for i := 0; i < len(s); {
		switch c := s[i]; {
		case c == '"' || c == '\'' || c == '`':
			// An apostrophe inside a word opens nothing.
			i = m.str(i)
		case c == '(' || c == '[' || c == '{':
			m.open(c)
			i++
		case c == ')' || c == ']' || c == '}':
			if len(m.stack) > 1 {
				m.stack = m.stack[:len(m.stack)-1]
			}
			m.name, m.named, m.sep, m.comma, m.lastWord = "", false, false, false, ""
			i++
		case c == ':' || c == '=':
			// name: value, name = value, 'name' => value, not a comparison
			if m.name != "" {
				m.sep, m.comma = true, false
			}
			i++
			for i < len(s) && (s[i] == '=' || s[i] == '>' || s[i] == ':') {
				i++
			}
		case c == ',' || c == ';' || c == '&' && i+1 < len(s) && s[i+1] == '&':
			top := m.top()
			top.count++
			if m.named && c == ',' && !m.sep {
				m.sep, m.comma = true, true // ("name", "value")
			} else {
				m.name, m.sep, m.named, m.comma = "", false, false, false
			}
			i++
		case isNameByte(c) || c == '$' || c == '-' && i+1 < len(s) && (isNameByte(s[i+1]) || s[i+1] == '-'):
			j := i + 1
			for j < len(s) && (isNameByte(s[j]) || s[j] == '-' && s[i] != '$' || s[j] == '.' && j+1 < len(s) && isNameByte(s[j+1])) {
				j++
			}
			word := s[i:j]
			m.lastWord = word
			if j < len(s) && (s[j] == '"' || s[j] == '\'') && j-i <= 2 && c != '-' && c != '$' {
				i = j // the prefix of a string: b"…", f'…'
				continue
			}
			if !m.sep || word[0] == '-' {
				m.name, m.named = word[strings.LastIndexByte(word, '.')+1:], false
				if word[0] == '-' {
					// An option takes the next word: -Token "…".
					m.sep, m.comma = true, false
				}
			}
			i = j
		default:
			i++
		}
	}
	m.out.WriteString(s[m.at:])
}

func isHeaderPlain(name string) bool {
	return plainHeaders[strings.ToLower(strings.TrimLeft(name, "-$"))]
}

// credential reports a name whose value is one, where it stands.
func (m *codeMasker) credential(name string) bool {
	if name == "" {
		return false
	}
	top := m.top()
	if (top.header || strings.HasPrefix(name, "x-") || strings.HasPrefix(name, "X-")) && !isHeaderPlain(name) {
		return true
	}
	return credentialName.MatchString(name) && (access.IsKeyName(name) || len(name) < 64)
}

func (m *codeMasker) open(c byte) {
	top := m.top()
	next := codeBracket{kind: c, hide: top.hide, header: top.header}
	name := m.name
	call := c == '(' && m.lastWord != ""
	last := m.lastWord[strings.LastIndexByte(m.lastWord, '.')+1:]
	switch {
	case call && readsPlace.MatchString(m.lastWord):
		next.place, next.hide = true, false
	case c == '[' && m.lastWord != "" && readsPlace.MatchString(m.lastWord):
		next.place, next.hide = true, false
	case call && loginCalls.MatchString(last):
		next.hide = true
	case call && holdsHeaders.MatchString(last):
		next.header = true
	case call && m.sep && !next.hide && m.credential(name):
		// 'Authorization': make("…")
		next.hide = true
	case m.sep && holdsHeaders.MatchString(name):
		next.header = true
	case m.sep && m.credential(name) && !call:
		next.hide = true
	case call && !m.sep:
		next.hide = false
		next.header = top.header && c != '('
	}
	if top.header && call && !next.hide {
		next.header = true // new Headers({…}), dict([…])
	}
	m.stack = append(m.stack, next)
	m.name, m.sep, m.named, m.lastWord = "", false, false, ""
}

// str reads a string that starts at i and returns the place after it.
func (m *codeMasker) str(i int) int {
	s := m.s
	q := s[i]
	from, end := i+1, 0
	if q != '`' && strings.HasPrefix(s[i:], strings.Repeat(string(q), 3)) {
		from = i + 3
		if k := strings.Index(s[from:], strings.Repeat(string(q), 3)); k >= 0 {
			end = from + k
		} else {
			end = len(s)
		}
	} else {
		for end = from; end < len(s) && s[end] != q; end++ {
			if s[end] == '\\' && end+1 < len(s) {
				end++
			}
		}
		end = min(end, len(s))
	}
	after := min(end+(from-i), len(s))
	text := s[from:end]
	top := m.top()
	word := m.lastWord
	m.lastWord = ""
	isName := false
	if !m.sep || top.place {
		isName = wordLike(text)
	}
	switch {
	case top.place && (!m.sep || top.count == 0 || !m.credential(m.name)) && (top.count == 0 || strings.ContainsAny(text, "/\\.~")):
		// os.environ["API_KEY"], open("…/id_rsa"): names, not values.
	case m.sep && userOption.MatchString(m.name):
		if k := strings.IndexByte(text, ':'); k >= 0 {
			m.hide(from+k+1, end)
		}
		m.name, m.sep, m.comma = "", false, false
		return after
	case m.sep && valueOption.MatchString(m.name):
		switch header := m.name == "-H" || strings.HasSuffix(m.name, "header"); {
		case header:
			m.header(from, end)
		case m.name != "-b" || strings.Contains(text, "="):
			m.hide(from, end)
		}
		m.name, m.sep, m.comma = "", false, false
		return after
	case m.sep && m.credential(m.name), top.hide && (!isName || m.sep || top.kind == '(' || !followedBySign(s, after)):
		if !variableOnly.MatchString(text) && text != "" {
			m.hide(from, end)
		}
		return after
	default:
		m.inside(from, end, top.header || holdsHeaders.MatchString(m.name) || holdsHeaders.MatchString(word))
	}
	if !m.sep || m.comma || followedBySign(s, after) {
		m.name, m.named, m.sep, m.comma = "", false, false, false
		if name := strings.TrimSpace(text); wordLike(name) {
			m.name, m.named = name, true
		}
	}
	return after
}

// followedBySign reports a string that is a name: a colon, an arrow or "=" follows it.
func followedBySign(s string, i int) bool {
	for i < len(s) && (s[i] == ' ' || s[i] == ']') {
		i++
	}
	return i < len(s) && (s[i] == ':' || s[i] == '=')
}

func wordLike(text string) bool {
	if text == "" || len(text) > 64 {
		return false
	}
	for i := range len(text) {
		if !isNameByte(text[i]) && text[i] != '-' && text[i] != '.' && text[i] != '$' {
			return false
		}
	}
	return true
}

var (
	// pairInside is a name with its value inside one string: "X-API-Key: …", "?token=…",
	// {\"password\": …}.
	pairInside   = regexp.MustCompile(`([A-Za-z_][\w.\-]*)(\\?["']?\s*(?::|=>?)\s*\\?["']?)`)
	optionPair   = regexp.MustCompile(`(?:^|\s)(-u|-U|--user|--proxy-user|-b|--cookie|--oauth2-bearer|--http-password|--pass|-H|--header)(?:[\s=]*)(\\?["']?)`)
	attachedUser = regexp.MustCompile(`(?:^|\s)-u(\w[^\s:"']*:)`)
)

// inside masks the pairs and the options inside a string that is no value itself: a command
// line, an address, a header written as one text.
func (m *codeMasker) inside(from, end int, header bool) {
	s := m.s
	for i := from; i < end; {
		text := s[i:end]
		pair, option, user := pairInside.FindStringSubmatchIndex(text), optionPair.FindStringSubmatchIndex(text), attachedUser.FindStringSubmatchIndex(text)
		if user != nil && (option == nil || user[0] <= option[0]) && (pair == nil || user[0] <= pair[0]) {
			stop := valueEnd(s, i+user[3], end, 0, true)
			m.hide(i+user[3], stop)
			i = stop
			continue
		}
		if option != nil && (pair == nil || option[0] <= pair[0]) {
			quote := byte(0)
			if option[5] > option[4] {
				quote = text[option[5]-1]
			}
			start := i + option[1]
			stop := valueEnd(s, start, end, quote, true)
			switch name := text[option[2]:option[3]]; {
			case userOption.MatchString(name):
				if k := strings.IndexByte(s[start:stop], ':'); k >= 0 {
					m.hide(start+k+1, stop)
				}
			case name == "-H" || name == "--header":
				m.header(start, stop)
			case strings.ContainsAny(s[start:stop], "=") || strings.HasPrefix(name, "--"):
				m.hide(start, stop)
			}
			i = max(stop, start)
			if i == start && stop <= start {
				i = start + 1
			}
			continue
		}
		if pair == nil {
			return
		}
		name, sign := text[pair[2]:pair[3]], text[pair[4]:pair[5]]
		start := i + pair[1]
		if strings.HasPrefix(s[start:end], "//") || !m.credential(name) && (!header || !strings.Contains(sign, ":") || isHeaderPlain(name)) {
			i = start
			continue
		}
		quote := byte(0)
		if k := strings.IndexAny(sign, `"'`); k >= 0 && k == len(sign)-1 {
			quote = sign[len(sign)-1]
		} else if strings.Contains(sign, ":") {
			quote = openedBefore(s[from : i+pair[2]])
		}
		stop := valueEnd(s, start, end, quote, strings.Contains(sign, "="))
		if !variableOnly.MatchString(s[start:stop]) {
			m.hide(start, stop)
		}
		i = max(stop, start)
	}
}

// header masks the value of a header written as "Name: value", unless its name is harmless.
func (m *codeMasker) header(from, end int) {
	name, _, found := strings.Cut(m.s[from:end], ":")
	if !found || isHeaderPlain(strings.TrimSpace(name)) {
		return
	}
	value := from + len(name) + 1
	for value < end && m.s[value] == ' ' {
		value++
	}
	if !variableOnly.MatchString(m.s[value:end]) {
		m.hide(value, end)
	}
}

// valueEnd returns where a value inside a string ends: at its quote, or, for a value without
// one, at a blank or "&" when it is one word, and at the end of the string.
func valueEnd(s string, from, end int, quote byte, word bool) int {
	for i := from; i < end; i++ {
		switch c := s[i]; {
		case quote != 0 && c == quote:
			if i > from && s[i-1] == '\\' {
				return i - 1
			}
			return i
		case quote == 0 && word && (c == ' ' || c == '&' || c == '"' || c == '\'' || c == '#'):
			return i
		}
	}
	return end
}

// openedBefore returns the quote left open at the end of a text, 0 without one.
func openedBefore(text string) byte {
	var open byte
	for i := range len(text) {
		if c := text[i]; c == '"' || c == '\'' {
			switch open {
			case 0:
				open = c
			case c:
				open = 0
			}
		}
	}
	return open
}
