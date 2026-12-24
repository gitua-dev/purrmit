package checks

import (
	"regexp"
	"strings"
)

// Decoded text run through a variable. A script often decodes a literal into a variable in one
// statement and runs that variable in a later one:
//
//	$c = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('...'))
//	Invoke-Expression $c
//
// The forms of encodedPipe see a decoding and a run only inside one statement. decodedRun
// follows the decoded value through assignments of the same text: a name assigned from a
// decoding, or from a name that already holds decoded text, is tainted; a statement that hands
// a tainted name to something that runs code is the finding. A decoded value only stored, sent
// or written to a file is data, not a command.

// decodeMark is a decoding in an assigned value: a decoding function of a scripting language or
// the base64 tool.
var decodeMark = regexp.MustCompile(`(?i)(b64decode|decodebytes|decodestring|\batob\b|buffer\.from\s*\([^)]*base64|frombase64string|base64_decode|decode64|\bbase64\s+(-d|--decode|-D)\b)`)

// assignment is a statement that sets a name: NAME = value in the scripting languages (with an
// optional declaration word or PowerShell's $), NAME=value in a shell.
var assignment = regexp.MustCompile(`^\s*(?:(?:const|let|var|local|export|my|our|readonly|declare)\s+)?\$?([A-Za-z_][A-Za-z0-9_]*)\s*(?:\[[^\]]*\]\s*)?=([^=~].*|)$`)

// maxFlowStatements bounds how far after its decoding a name is followed: a script decodes and
// runs in a few statements, while a bundle of minified code reuses one-letter names in
// unrelated functions thousands of statements apart.
const maxFlowStatements = 40

// flowStatement is a statement of a text. In a very long line (packed) it knows the number of
// braces open where it starts and the lowest number open inside it.
type flowStatement struct {
	text       string
	packed     bool
	open, down int
}

// flowStatements splits a text into statements: lines, and the parts of a line between
// semicolons. Tools that pack code into such lines call unrelated things by the same one or two letters, so
// there a name counts only inside the block it was set in.
func flowStatements(text string) []flowStatement {
	var out []flowStatement
	for line := range strings.FieldsFuncSeq(text, func(r rune) bool { return r == '\n' || r == '\r' }) {
		packed, depth := len(line) > maxWrittenLine, 0
		for st := range strings.FieldsFuncSeq(line, func(r rune) bool { return r == ';' }) {
			s := flowStatement{text: st, packed: packed, open: depth, down: depth}
			if packed {
				for i := range len(st) {
					switch st[i] {
					case '{':
						depth++
					case '}':
						depth--
						s.down = min(s.down, depth)
					}
				}
			}
			out = append(out, s)
		}
	}
	return out
}

// runsName returns the expression that runs the code held by name: the code runners of the
// scripting languages called with it, PowerShell's Invoke-Expression and script blocks, a
// shell's eval, sh -c or a pipe into an interpreter. A runner written as a method of another
// object (/re/.exec(e), cursor.execute(e)) is not one; module functions are named in full.
func runsName(name string) *regexp.Regexp {
	n := regexp.QuoteMeta(name)
	ref := `\$?\{?` + n + `\b\}?`
	return regexp.MustCompile(`(?i)` +
		// Python, JavaScript, Ruby, Perl, PHP: a runner called with the name, possibly wrapped
		// in a conversion (exec(c.decode()), eval(String(c))).
		`(?:(?:^|[^.\w$])(?:exec|eval|compile|system|popen|execsync|exec_command|spawnsync|shell_exec|passthru|proc_open|runinthiscontext|runinnewcontext|runincontext|check_output|check_call|getoutput|getstatusoutput|popen[234]?|(?-i:Function))` +
		`|\bsubprocess\.(?:run|call|popen|check_output|check_call)|\bos\.(?:system|popen|exec[a-z]*|spawn[a-z]*)|\bpty\.spawn|\bchild_process\.[a-z]+|\bvm\.(?:script|run[a-z]*))` +
		`\s*\(\s*(?:[A-Za-z_.]+\(\s*)?` + ref +
		// PowerShell.
		`|\b(?:iex|invoke-expression)\b\s*\(?\s*` + ref +
		`|scriptblock\]::create\s*\(\s*` + ref +
		`|\binvoke-command\b[^\n]*-scriptblock\b[^\n]*` + ref +
		// A shell.
		`|(?:^|[\s;&|(])eval\s+["']?` + ref +
		`|\b(?:ba|z|da|k)?sh\s+-c\s+["']?` + ref +
		`|(?:echo|printf)\s+(?:-[a-z]+\s+)?(?:'[^']*'\s+|"%[^"]*"\s+)?["']?` + ref + `["']?\s*\|\s*(?:sudo\s+)?(?:(?:ba|z|da|k)?sh|python[0-9.]*|node|perl|ruby|pwsh|powershell|iex)\b` +
		`|` + ref + `\s*\|\s*(?:iex|invoke-expression)\b`)
}

// firstValue cuts an assigned value at its first comma outside brackets and quotes: in
// "let e=x,i=atob(n)" the value of e is x.
func firstValue(v string) string {
	depth := 0
	var q byte
	for i := 0; i < len(v); i++ {
		c := v[i]
		switch {
		case q != 0:
			switch c {
			case '\\':
				i++
			case q:
				q = 0
			}
		case c == '"' || c == '\'' || c == '`':
			q = c
		case c == '(' || c == '[' || c == '{':
			depth++
		case c == ')' || c == ']' || c == '}':
			depth--
		case c == ',' && depth == 0:
			return v[:i]
		}
	}
	return v
}

// mayDecode is the cheap test of decodeMark.
func mayDecode(text string) bool {
	return containsFold(text, "decode", "atob", "buffer.from", "base64")
}

// decodedRun reports a decoded value run through a variable (see above), and the decoded text
// of the literal it came from when that can be read ("" when not).
func decodedRun(text string) (decoded string, found bool) {
	if !containsFold(text, "base64", "b64decode", "decodebytes", "decodestring", "atob", "decode64") {
		return "", false
	}
	type taint struct {
		name      string
		source    string // the value the name was assigned from a decoding
		at        int    // the statement of that assignment
		block     int    // the open braces around it in a very long line, -1 where it is not bound to them
		runs, ref *regexp.Regexp
	}
	// Names in the order they were first tainted, so that the quote does not depend on the
	// order of a map.
	var tainted []*taint
	find := func(name string) int {
		for k, t := range tainted {
			if t.name == name {
				return k
			}
		}
		return -1
	}
	for i, s := range flowStatements(text) {
		st := s.text
		kept := tainted[:0]
		for _, t := range tainted {
			if i-t.at <= maxFlowStatements && (t.block < 0 || s.packed && s.open >= t.block) {
				kept = append(kept, t)
			}
		}
		tainted = kept
		for _, t := range tainted {
			if loc := t.runs.FindStringIndex(st); loc != nil && !shownOnly(st, loc[0], loc[1]) {
				return quote(decodedForm(t.source, false)), true
			}
		}
		if len(tainted) == 0 && !mayDecode(st) {
			continue // nothing to follow yet, and nothing decoded here
		}
		m := assignment.FindStringSubmatch(st)
		if m == nil {
			continue
		}
		name, value := m[1], firstValue(m[2])
		source := ""
		if decodeMark.MatchString(value) {
			source = value
		} else {
			for _, t := range tainted {
				if t.ref.MatchString(value) {
					source = t.source
					break
				}
			}
		}
		block := -1
		if s.packed && s.open > 0 && len(name) <= 2 {
			block = s.open
			if s.down < s.open {
				source = "" // the block ends with the statement
			}
		}
		k := find(name)
		if source == "" {
			// A new value replaces the decoded one.
			if k >= 0 {
				tainted = append(tainted[:k], tainted[k+1:]...)
			}
			continue
		}
		if k >= 0 {
			tainted[k].source, tainted[k].at, tainted[k].block = source, i, block
			continue
		}
		tainted = append(tainted, &taint{name: name, source: source, at: i, block: block, runs: runsName(name),
			ref: regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\b`)})
	}
	return "", false
}
