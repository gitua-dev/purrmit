package launch

import (
	"regexp"
	"strings"
)

// Modeled reports whether every sign of shell syntax in a command line is one this reader models:
// no doubt (see Scan), no ANSI-C or locale quoting (`$'…'`, `$"…"`), no array (`NAME=(…)`), no
// arithmetic, no process substitution, no function definition; inside a cmd or PowerShell code
// string, none of the signs of those languages the reader does not follow. Only a word of a
// modeled line may become a hook's name: in syntax the reader does not model, the word it would
// pick may be a part of a value.
func Modeled(line string) bool {
	return understood(cmdLine(line), 0, false)
}

// Understood reports whether a command line for a shell is made only of shapes this reader follows
// to the end, so that what it starts is known. It is an allowlist: a modeled line (Modeled) whose
// simple commands, inside `if`, `case`, loops and groups or joined by `&&`, `||`, `;`, `|`, `&`,
// are each NAME=value words, redirections, a builtin that runs nothing (`cd`, `echo`, `export`,
// `set -e`, a test), `source` of a literal file, or a program given by a literal word or a literal
// path under an app folder the line does not set; a shell given a code string (read the same way)
// or a script; an interpreter given a script or a module. Anything else (`eval`, `trap`, `alias`, a
// shell or an interpreter that reads its standard input, a program word that depends on a
// variable) is a launch not read, whatever it holds.
func Understood(line string) bool {
	return understood(cmdLine(line), 0, true)
}

// understoodDepth bounds how many code strings inside code strings are followed.
const understoodDepth = 3

// psAssignment is a whole PowerShell assignment of a constant: `$name = 'text'`, `$env:NAME="x"`,
// `$n = 5`. Its right side cannot start anything.
var psAssignment = regexp.MustCompile(`^\s*\$(?i:env:)?[A-Za-z_][A-Za-z0-9_]*\s*=\s*('[^']*'|"[^"$` + "`" + `]*"|[0-9]+)\s*$`)

// unreadBuiltins hand text or a file to the shell itself, or change what later words mean.
var unreadBuiltins = map[string]bool{
	"eval": true, "alias": true, "trap": true, "function": true, "coproc": true, "fc": true,
	"mapfile": true, "readarray": true, "shift": true, "getopts": true, "enable": true, "let": true,
	"invoke-expression": true, "iex": true, "invoke-command": true, "icm": true, "start-job": true,
	"invoke-item": true, "pushd": true, "popd": true, "goto": true, "for": true,
}

func understood(line string, depth int, semantic bool) bool {
	return understoodIn(line, depth, semantic, nil)
}

func understoodIn(line string, depth int, semantic bool, outer map[string]bool) bool {
	if depth > understoodDepth || strings.TrimSpace(line) == "" {
		return false
	}
	if psAssignment.MatchString(line) {
		return true
	}
	words, doubt := Scan(line)
	if doubt || len(words) == 0 {
		return false
	}
	for _, w := range words {
		raw := line[w.Start:w.End]
		if !plainWord(raw) {
			return false
		}
		for _, sub := range Substitutions(raw) {
			if !understood(sub, depth+1, semantic) {
				return false
			}
		}
	}
	if !semantic {
		return foreignModeled(words, depth)
	}
	set := assignedNames(words)
	for name := range outer {
		set[name] = true
	}
	cmds := SplitCommands(line)
	parts, _ := structure(cmds)
	raws := commandTexts(line, words)
	for i, c := range parts {
		if i < len(raws) && psAssignment.MatchString(raws[i]) {
			// `$env:NAME='x'; tool`: a constant set in PowerShell starts nothing.
			continue
		}
		if !understoodCommand(c, cmds[i], set, depth) {
			return false
		}
	}
	return true
}

// commandTexts are the simple commands of a line as written, quotes included.
func commandTexts(line string, words []Word) []string {
	var out []string
	start := -1
	for i, w := range words {
		if w.First {
			if start >= 0 {
				out = append(out, line[start:words[i-1].End])
			}
			start = w.Start
		}
	}
	if start >= 0 {
		out = append(out, line[start:words[len(words)-1].End])
	}
	return out
}

// foreignModeled reads the code strings given to cmd and PowerShell in a line for the signs of
// their own language (see understoodForeign).
func foreignModeled(words []Word, depth int) bool {
	var cmd []string
	flush := func() bool {
		if len(cmd) == 0 {
			return true
		}
		inner := dropWrappers(dropRedirections(cmd))
		cmd = nil
		if len(inner) == 0 {
			return true
		}
		name := programName(inner[0])
		if name != "cmd" && name != "powershell" && name != "pwsh" && !shells[name] {
			return true
		}
		code, _, ok := shellOperand(name, inner[1:])
		if !ok || code == "" {
			return true
		}
		if shells[name] {
			return understood(code, depth+1, false)
		}
		return understoodForeign(name, code, depth+1, false)
	}
	for _, w := range words {
		if w.First && !flush() {
			return false
		}
		cmd = append(cmd, w.Text)
	}
	return flush()
}

func understoodCommand(c, whole []string, set map[string]bool, depth int) bool {
	argv := dropKeywords(dropRedirections(c))
	if len(argv) == 0 || testCommand(argv) {
		return true
	}
	at := ProgramAt(argv)
	if at >= len(argv) {
		// Variables alone, or a wrapper with no program after it.
		return at == len(argv) && len(dropAssignments(argv, nil)) == 0
	}
	if inner, ok := unwrapWords(argv, nil); !ok {
		return false
	} else if len(inner) > 0 {
		argv = inner
	}
	prog := strings.TrimLeft(argv[0], "@")
	low := strings.ToLower(prog)
	name := programName(prog)
	switch {
	case unreadBuiltins[low]:
		return false
	case low == "source" || low == ".":
		return len(argv) > 1 && literalPath(argv[1], set)
	case low == "cd" || low == "chdir":
		return len(argv) < 2 || literalPath(argv[len(argv)-1], set)
	case low == "set" && len(whole) > 0:
		// `set -e`, `set -euo pipefail`; cmd's `set NAME=value`.
		for _, a := range argv[1:] {
			if !strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "+") && a != "pipefail" && !assignment.MatchString(a) {
				return false
			}
		}
		return true
	case neverProgram(prog) || assignmentCommand(prog):
		return true
	}
	if !literalPath(prog, set) {
		return false
	}
	if shells[name] || name == "powershell" || name == "pwsh" || name == "cmd" {
		code, file, ok := shellOperand(name, argv[1:])
		switch {
		case !ok:
			return false
		case code != "":
			if shells[name] {
				return understoodIn(code, depth+1, true, set)
			}
			return understoodForeign(name, code, depth+1, true)
		case file != "":
			return literalPath(file, set)
		}
		// A shell with neither code nor a file reads its standard input.
		return false
	}
	if interpreters[name] {
		return !stdinInterpreter(argv[1:])
	}
	return true
}

// understoodForeign reads the code of cmd or PowerShell. cmd: commands joined by `&`, `&&`, `||`
// and `|`, groups, `call`, `if exist`, redirections; no caret, delayed or modified expansion, `;`
// or `,` (cmd does not split a command there, the reader would), and `%NAME%` only for the folders
// of the user that the line does not set. PowerShell: commands joined by `;`, `&&`, `||`, with no
// variable, script block, subexpression, backtick or call of text.
func understoodForeign(shell, code string, depth int, semantic bool) bool {
	if shell == "cmd" {
		if strings.ContainsAny(code, "^!;,") || !cmdVariables(code) {
			return false
		}
		return understood(stripCmdVariables(code), depth, semantic)
	}
	// Assignments of a constant (`$env:NAME='x'; tool`) set data and start nothing.
	var kept []string
	for _, part := range strings.Split(code, ";") {
		if !psAssignment.MatchString(part) {
			kept = append(kept, part)
		}
	}
	code = strings.Join(kept, ";")
	if strings.TrimSpace(code) == "" {
		return true
	}
	if strings.ContainsAny(code, "$`{}@") || strings.Contains(code, "(") {
		return false
	}
	return understood(code, depth, semantic)
}

// cmdFolders are the variables cmd fills with a folder of the user.
var cmdFolders = map[string]bool{
	"APPDATA": true, "LOCALAPPDATA": true, "USERPROFILE": true, "PROGRAMFILES": true,
	"PROGRAMFILES(X86)": true, "PROGRAMDATA": true,
}

var cmdVariable = regexp.MustCompile(`%([^%\s]*)%`)

// cmdVariables reports a cmd line whose every `%…%` is a folder of the user, never set in the line,
// at the start of a word.
func cmdVariables(code string) bool {
	if strings.Count(code, "%")%2 != 0 || strings.Contains(cmdVariable.ReplaceAllString(code, ""), "%") {
		// A percent sign that is no part of a name without spaces: a name with a space in it, or
		// a sign left over.
		return false
	}
	low := strings.ToUpper(code)
	// Whether the line sets a folder is looked up once for each name, however often it is used.
	set := map[string]bool{}
	for _, m := range cmdVariable.FindAllStringSubmatchIndex(code, -1) {
		name := strings.ToUpper(code[m[2]:m[3]])
		if !cmdFolders[name] {
			return false
		}
		isSet, known := set[name]
		if !known {
			isSet = strings.Contains(low, "SET "+name+"=") || strings.Contains(low, "SET \""+name+"=")
			set[name] = isSet
		}
		if isSet {
			return false
		}
		if m[0] > 0 && !strings.ContainsRune(" \t\"&|(", rune(code[m[0]-1])) {
			return false
		}
	}
	return true
}

// stripCmdVariables puts a fixed folder in place of each `%NAME%`, so the shell reader sees a
// literal path.
func stripCmdVariables(code string) string {
	return cmdVariable.ReplaceAllString(code, `C:\Users\u`)
}

// shellOperand finds the code string or the script file a shell is given; ok is false when an
// option is not on the shell's list.
func shellOperand(name string, args []string) (code, file string, ok bool) {
	for i := 0; i < len(args); i++ {
		a, low := args[i], strings.ToLower(args[i])
		switch name {
		case "cmd":
			switch low {
			case "/d", "/s", "/q", "/e:off", "/e:on", "/v:off":
				continue
			case "/c", "/k", "/r":
				return strings.Join(args[i+1:], " "), "", i+1 < len(args)
			}
			return "", "", false
		case "powershell", "pwsh":
			switch {
			case isPSSwitch(low):
				continue
			case isPSValueOption(low):
				i++
				continue
			case isPSFileFlag(low):
				if i+1 < len(args) {
					return "", args[i+1], true
				}
				return "", "", false
			case isPSCommandFlag(low):
				return strings.Join(args[i+1:], " "), "", i+1 < len(args)
			case strings.HasSuffix(low, ".ps1") && !strings.HasPrefix(low, "-"):
				return "", a, true
			}
			return "", "", false
		default:
			switch {
			case strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && strings.HasSuffix(a, "c") && strings.Trim(a[1:], "eulxc") == "":
				if i+1 < len(args) {
					return args[i+1], "", true
				}
				return "", "", false
			case a == "-o" || a == "+o":
				i++
				continue
			case strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && strings.Trim(a[1:], "eulx") == "",
				a == "--norc" || a == "--noprofile" || a == "--posix" || a == "--login":
				continue
			case !strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "+"):
				return "", a, true
			}
			return "", "", false
		}
	}
	return "", "", true
}

// stdinInterpreter reports an interpreter told to read its program from standard input (`-`) or
// given no program at all.
func stdinInterpreter(args []string) bool {
	if len(args) > 0 && args[0] == "--version" {
		// It says its version and stops.
		return false
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-":
			return true
		case inlineCode[a] || a == "-m" || a == "-r":
			return false
		case strings.HasPrefix(a, "-"):
			continue
		default:
			return false
		}
	}
	return true
}

// plainWord reports a word that uses no shell syntax this reader does not model: ANSI-C or locale
// quoting, an array, arithmetic, process substitution, a function definition, a parenthesis inside
// a word. Groups and `case` patterns (`(` in front of a word, `)` after it) are modeled.
// Substitutions are skipped here and read on their own.
func plainWord(raw string) bool {
	if strings.Contains(raw, "()") || strings.Contains(raw, "=(") || strings.HasPrefix(raw, "<(") || strings.HasPrefix(raw, ">(") {
		return false
	}
	body := strings.TrimLeft(raw, "(")
	for strings.HasSuffix(body, ")") && strings.Count(body, ")") > strings.Count(body, "(") {
		body = body[:len(body)-1]
	}
	var quote byte
	for i := 0; i < len(body); i++ {
		c := body[i]
		switch {
		case quote == '\'':
			if c == '\'' {
				quote = 0
			}
		case c == '\\':
			i++
		case quote == '"':
			switch c {
			case '"':
				quote = 0
			case '$', '`':
				if end, ok := substitutionAt(body, i); ok && end > i+1 {
					i = end - 1
				}
			}
		case c == '\'' || c == '"':
			if i > 0 && body[i-1] == '$' {
				return false
			}
			quote = c
		case c == '$' || c == '`':
			if c == '$' && strings.HasPrefix(body[i:], "$((") {
				return false
			}
			if end, ok := substitutionAt(body, i); ok && end > i+1 {
				i = end - 1
			}
		case c == '(' || c == ')':
			return false
		}
	}
	return true
}

// literalPath reports a program or file word that names one file before the line runs: no
// expansion, glob or brace, or a literal path under an app folder the line does not set.
func literalPath(word string, set map[string]bool) bool {
	if word == "" {
		return false
	}
	if strings.HasPrefix(word, "~") {
		home := word == "~" || strings.HasPrefix(word, "~/") || strings.HasPrefix(word, `~\`)
		if set["HOME"] || set["USERPROFILE"] || !home {
			return false
		}
		word = "$HOME/" + strings.TrimLeft(strings.ReplaceAll(word[1:], `\`, "/"), "/")
	}
	if m := cmdVariable.FindStringSubmatchIndex(word); m != nil {
		// cmd's `%NAME%`: only a folder of the user, at the start, before a literal path.
		name := strings.ToUpper(word[m[2]:m[3]])
		rest := strings.ReplaceAll(word[m[1]:], `\`, "/")
		if m[0] != 0 || !cmdFolders[name] || set[name] || strings.ContainsAny(rest, "%$`*?[{}") || dotSegment(rest) {
			return false
		}
		return true
	}
	if !dynamic(word) {
		return !globWord(word)
	}
	name, ok := appFolderName(word)
	if ok && !set[name] && (word == "$"+name || strings.HasPrefix(word, "${") && strings.IndexByte(word, '}') == len(word)-1) {
		// The folder itself (`cd "$CLAUDE_PROJECT_DIR"`).
		return true
	}
	return ok && !set[name] && underAppFolder(word)
}

// appFolderName is the variable an app-folder path starts with: `$HOME/x`, `${CLAUDE_PLUGIN_ROOT}/x`.
func appFolderName(word string) (string, bool) {
	if !strings.HasPrefix(word, "$") {
		return "", false
	}
	n := word[1:]
	if strings.HasPrefix(n, "{") {
		end := strings.IndexByte(n, '}')
		if end < 0 {
			return "", false
		}
		n = withoutDefault(n[1:end])
	} else if end := strings.IndexByte(n, '/'); end >= 0 {
		n = n[:end]
	}
	return n, appFolders[n]
}

// setters are the commands that give a variable a value or take it away.
var setters = map[string]bool{
	"export": true, "declare": true, "local": true, "typeset": true, "readonly": true, "unset": true,
	"read": true, "set": true, "setx": true, "getopts": true, "mapfile": true, "readarray": true,
	"for": true, "select": true, "set-variable": true, "set-item": true, "new-variable": true,
}

var nameWord = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*`)

// assignedNames are the variables any word of a line may set: NAME=value anywhere (also passed to
// `env` or a wrapper, or inside a code string), the operands of export, read, unset and the like,
// `printf -v NAME`, a PowerShell `$NAME =`. A path under such a variable names nothing.
func assignedNames(words []Word) map[string]bool {
	set := map[string]bool{}
	setter := false
	for i, w := range words {
		if w.First {
			setter = false
		}
		for _, t := range strings.Fields(w.Text) {
			t = strings.TrimLeft(t, `"'(`)
			if m := nameWord.FindString(t); m != "" && strings.HasPrefix(t[len(m):], "=") {
				set[m] = true
			}
			if strings.HasPrefix(t, "$") {
				v := t[1:]
				if c := strings.IndexByte(v, ':'); c > 0 && c < 8 {
					v = v[c+1:] // $env:NAME, $global:NAME
				}
				if m := nameWord.FindString(v); m != "" {
					rest := strings.TrimSpace(v[len(m):])
					next := ""
					if i+1 < len(words) {
						next = words[i+1].Text
					}
					if strings.HasPrefix(rest, "=") || strings.HasPrefix(rest, "+=") || rest == "" && strings.HasPrefix(next, "=") {
						set[m] = true
					}
				}
			}
			if setter {
				if m := nameWord.FindString(strings.TrimLeft(t, "-")); m != "" {
					set[m] = true
				}
			}
			if setters[strings.ToLower(t)] || t == "-v" && i > 0 && words[i-1].Text == "printf" {
				setter = true
			}
		}
	}
	return set
}

// dotSegment reports a `.` or `..` part in a path with forward slashes.
func dotSegment(p string) bool {
	for _, seg := range strings.Split(p, "/") {
		if seg == "." || seg == ".." {
			return true
		}
	}
	return false
}

// substitutionAt is substitutionEnd for a `$` or a backtick at i that may end the text.
func substitutionAt(text string, i int) (int, bool) {
	if i+1 >= len(text) {
		return i + 1, false
	}
	return substitutionEnd(text, i)
}

// globWord reports a word a shell may expand into other names: `*`, `?`, a bracket expression
// (`[` with a `]` after it), a brace.
func globWord(word string) bool {
	if strings.ContainsAny(word, "*?{}") {
		return true
	}
	open := strings.IndexByte(word, '[')
	return open >= 0 && strings.IndexByte(word[open+1:], ']') >= 0
}
