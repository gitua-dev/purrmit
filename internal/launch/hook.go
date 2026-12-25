package launch

import (
	"crypto/sha256"
	"encoding/hex"
	"path"
	"regexp"
	"strings"
	"unicode"

	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/secrets"
)

// SplitCommands breaks a shell command line into simple commands and each of those into words
// (see Words).
func SplitCommands(line string) [][]string {
	var out [][]string
	var arms []bool
	for _, w := range Words(line) {
		if w.First {
			out = append(out, nil)
			arms = append(arms, w.Arm)
		}
		out[len(out)-1] = append(out[len(out)-1], w.Text)
	}
	return dropCase(out, arms)
}

// caseState is where a reader stands inside `case WORD in pattern) commands ;; ... esac`.
type caseState uint8

const (
	casePattern caseState = iota // in the patterns of an arm, up to `)`
	caseBody                     // in the commands of an arm
)

// dropCase removes the syntax of `case` from simple commands: `case WORD in`, the patterns of each
// arm up to their `)` (alternatives split by `|` are commands of their own until the `)`), and
// `esac`. What is left are the commands the arms run. A pattern (`msys*|cygwin*)`) is a value the
// line compares, never a program: it once named a hook (`cygwin*`).
// An empty command stays empty, so the places of the others do not move.
func dropCase(cmds [][]string, arms []bool) [][]string {
	var stack []caseState
	for i, c := range cmds {
		if len(stack) > 0 && arms[i] && stack[len(stack)-1] == caseBody {
			stack[len(stack)-1] = casePattern
		}
		var kept []string
		for j := 0; j < len(c); j++ {
			w := c[j]
			top := len(stack) - 1
			switch {
			case top >= 0 && stack[top] == casePattern:
				if w == "esac" && len(kept) == 0 {
					stack = stack[:top]
					continue
				}
				if strings.HasSuffix(w, ")") {
					stack[top] = caseBody
				}
				continue
			case len(kept) == 0 && w == "case" && j+2 < len(c) && c[j+2] == "in":
				stack = append(stack, casePattern)
				j += 2
				continue
			case top >= 0 && len(kept) == 0 && w == "esac":
				stack = stack[:top]
				continue
			}
			kept = append(kept, w)
		}
		cmds[i] = kept
	}
	return cmds
}

// HookLaunches is the command line of a hook handler as programs with their arguments, the
// shape every reader of a launch expects. A handler's command is a line for a shell: it may hold
// several commands and variables set in front of a program (`TOKEN=… node hook.js`). Each simple
// command of the line is one launch and the NAME=value words in front of it are its variables;
// the handler's own list of arguments, when it has one, belongs to the first command. A command
// of variables alone is a launch without a program.
func HookLaunches(command string, args []string) []model.Launch {
	cmds := SplitCommands(cmdLine(command))
	if len(cmds) == 0 {
		return nil
	}
	cmds[0] = append(cmds[0], args...)
	cmds, _ = structure(cmds)
	dir := ""
	out := make([]model.Launch, 0, len(cmds))
	for _, words := range cmds {
		var l model.Launch
		// A redirection in front of the program is not the program; those among the arguments
		// stay, the checks read them (`bash -i >& /dev/tcp/...`).
		for len(words) > 0 && redirection.MatchString(words[0]) {
			if m := redirection.FindStringSubmatch(words[0]); m[2] == "" && len(words) > 1 {
				words = words[1:]
			}
			words = words[1:]
		}
		if len(words) == 0 {
			continue
		}
		if programName(words[0]) == "env" && len(words) > 1 {
			budget := maxSplits
			if inner, ok := skipOptions(words[1:], wrapperOptions["env"], &budget); ok {
				words = inner
			}
		}
		if len(words) == 0 {
			continue
		}
		if assignmentCommand(words[0]) {
			for _, word := range words[1:] {
				dropAssignments([]string{word}, &l.Env)
			}
			words = nil
		} else if name, value, ok := strings.Cut(strings.Join(words, " "), "="); ok && psVariable.MatchString(strings.TrimSpace(name)) && !strings.HasPrefix(value, "=") {
			// A PowerShell assignment is data even when its value looks like a path. A shell
			// default (`${X:=/tmp}/x.sh`) is a program word, not an assignment.
			name = strings.TrimSpace(name)[1:]
			if strings.HasPrefix(strings.ToLower(name), "env:") {
				name = name[4:]
			}
			dropAssignments([]string{name + "=" + strings.TrimSpace(value)}, &l.Env)
			words = nil
		} else if strings.HasPrefix(strings.ToLower(words[0]), "[environment]::setenvironmentvariable(") {
			continue
		}
		words = dropAssignments(words, &l.Env)
		if len(words) > 0 {
			l.Command, l.Args = words[0], words[1:]
			if l.Command == "cd" && len(l.Args) > 0 {
				dir = l.Args[len(l.Args)-1]
				if !dynamic(dir) {
					continue
				}
			} else if dir != "" && !dynamic(dir) && strings.HasPrefix(l.Command, "./") {
				l.Command = path.Join(dir, l.Command)
			} else if dir != "" && !dynamic(dir) && interpreters[programName(l.Command)] {
				// `cd D && bash run.sh` runs D/run.sh.
				for i, a := range l.Args {
					if strings.HasPrefix(a, "-") {
						continue
					}
					if !pathIsAbs(a) {
						l.Args = append(append([]string{}, l.Args[:i]...), append([]string{path.Join(dir, a)}, l.Args[i+1:]...)...)
					}
					break
				}
			}
		}
		if l.Command != "" || len(l.Env) > 0 {
			out = append(out, l)
		}
	}
	return out
}

// hookDepth bounds how many wrappers HookProgram looks through.
const hookDepth = 4

var (
	shells       = map[string]bool{"sh": true, "bash": true, "zsh": true, "dash": true, "ksh": true, "fish": true}
	interpreters = map[string]bool{
		"node": true, "nodejs": true, "python": true, "python3": true, "py": true, "deno": true, "bun": true,
		"ruby": true, "php": true, "perl": true, "tsx": true, "ts-node": true,
		"sh": true, "bash": true, "zsh": true, "dash": true, "ksh": true, "fish": true, "powershell": true, "pwsh": true,
	}
	assignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
	// psVariable is the left side of a PowerShell assignment: `$name`, `$env:name`.
	psVariable = regexp.MustCompile(`^\$(?i:env:)?[A-Za-z_][A-Za-z0-9_]*$`)
	// Only recognized program/subcommand pairs can extend a name. Even a
	// short alphabetic operand of a different program can be a credential.
	subcommands = map[string]bool{
		"git pull": true, "git push": true, "git diff": true, "git status": true,
		"git rev-parse": true, "git commit": true, "git add": true, "ntfy publish": true,
	}
	scriptExts = []string{".exe", ".cmd", ".bat", ".ps1", ".sh", ".bash", ".zsh", ".js", ".mjs", ".cjs", ".ts", ".py", ".rb", ".pl", ".php"}
)

// HookProgram says which program a hook's command line starts, apart from its arguments: the
// executable or script left after the shell wrappers (`cmd /d /s /c "…"`, `sh -c '…'`,
// `powershell -Command …`, `env A=b …`) and after an interpreter (`node hook.js`). Shell syntax
// around it is not the program: tests and no-ops (`[ -x p ] && p`, `: ; p`), the reserved words
// of `if … then … fi` and `while … do … done`, `exec`, `command` (mainCommand says which of
// several commands wins). A word of the shell's syntax or one of its builtins never comes back
// as a name.
//
// key identifies the program: the path with forward slashes (the home folder as `~` in any of
// its spellings, see homeForms) for a program given by a path, the
// name for a command found on PATH. name is what a list shows: the file name without its
// extension, or the command with a known subcommand (`git pull`). Two command lines with the
// same key are the same program started with other arguments.
//
// It is a reader, not a shell: a line it does not understand is its own program, and a line in
// doubt (Scan) names nothing.
func HookProgram(command string, args []string) (key, name string) {
	key, name = hookProgram(command, args)
	if name != "" && !plainName.MatchString(name) {
		// Second lock: a name that is not a plain program word may be a part of a value.
		return lineKey(command, args), ""
	}
	return key, name
}

func hookProgram(command string, args []string) (key, name string) {
	// read is the line as the readers take it (cmdLine); command, the line as written, stays
	// the key of a line that names nothing.
	read := cmdLine(command)
	if Doubtful(read) || !Modeled(read) {
		// A word picked from a line shells read differently may be a part of a value
		// (`PGPASSWORD=my\ key psql`): the line is named by nothing in it.
		return lineKey(command, args), ""
	}
	cmds := SplitCommands(read)
	if len(cmds) == 0 {
		cmds = [][]string{nil}
	}
	cmds[0] = append(cmds[0], args...)
	var words []string
	for depth := 0; depth < hookDepth; depth++ {
		var at int
		words, at = mainCommand(cmds)
		if len(words) == 0 {
			break
		}
		prog := programName(words[0])
		inner, ok := wrapped(prog, words[1:])
		if !ok {
			break
		}
		if prog == "cmd" {
			// cmd takes the rest of its line: what follows `&` there is still its own.
			inner = append(inner, cmds[at+1:]...)
		}
		cmds = inner
	}
	if len(words) == 0 {
		// Nothing but assignments, tests and no-ops (`TOKEN=... `, `:`): there is no program to
		// name, and the line is neither a name nor a key, since a value in it may be a secret.
		// The key stays a digest of the line, even when a substitution supplies a display name.
		return lineKey(command, args), substitutionName(command)
	}
	target := words[0]
	prog := programName(target)
	if interpreters[prog] {
		if script := firstScript(prog, words[1:]); script != "" {
			target = script
		} else if len(words) > 2 && words[1] == "-m" && nameable(words[2]) {
			// A module run by name is the program: `python -m tool`.
			return "cmd:" + prog + " -m " + words[2], words[2]
		}
	}
	if !nameable(target) {
		return lineKey(command, args), ""
	}
	if !pathLike(target) {
		// A package runner starts the package, not itself: `npx -y pkg@1` is "npx pkg".
		if info := Parse(&model.Launch{Command: words[0], Args: words[1:]}); nameable(info.Package) && info.PlainStart() && !info.OtherSource && info.Runner != RunnerDirect {
			name = prog + " " + info.Package
			return "cmd:" + name, name
		}
	}
	if pathLike(target) {
		key = strings.ReplaceAll(homeKey(target), `\`, "/")
		name = key[strings.LastIndex(key, "/")+1:]
		lower := strings.ToLower(name)
		for _, ext := range scriptExts {
			// A script whose bare name is only signs of the shell (`!.sh`, `[.cmd`) keeps its
			// extension; `done.ps1` is the script "done".
			if base := name[:max(len(name)-len(ext), 0)]; strings.HasSuffix(lower, ext) && base != "" && (!neverNames[base] || hasLetter(base)) {
				name = base
				break
			}
		}
		if name == "" {
			name = key
		}
		if neverProgram(key) {
			// `/usr/bin/[`, `/bin/true`: a path to a builtin's twin is still no name.
			name = ""
		}
		return key, name
	}
	name = target
	if len(words) > 1 && target == words[0] && subcommands[target+" "+words[1]] {
		name += " " + words[1]
	}
	return "cmd:" + name, name
}

func assignmentCommand(word string) bool {
	switch strings.ToLower(strings.TrimLeft(word, "@")) {
	case "set", "export", "set-item", "set-variable", "setx":
		return true
	}
	return false
}

// A variable directory can qualify a literal script name. Only the
// basename is displayed, and the unresolved directory stays in the key.
var variableRoot = regexp.MustCompile(`^\$(?:[a-zA-Z_][a-zA-Z_0-9]*|\{[a-zA-Z_][a-zA-Z_0-9]*\})[/\\]`)

func nameable(word string) bool {
	word = homeKey(word)
	if root := variableRoot.FindString(word); root != "" && !strings.HasSuffix(word, "/") && !strings.HasSuffix(word, `\`) {
		word = word[len(root):]
	}
	if len(word) > 2 && driveLetter(word[0]) && word[1] == ':' && (word[2] == '/' || word[2] == '\\') {
		word = word[2:]
	}
	return word != "" && !strings.ContainsAny(word, "=$'\"[]:") && !assignmentCommand(word)
}

// hasLetter reports whether a word has a letter or a digit.
func hasLetter(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) >= 0
}

// LineKey is the key of a line that names no program (see lineKey).
func LineKey(command string, args []string) string { return lineKey(command, args) }

// lineKey is the key of a line that names no program: a digest of the line and its arguments, so
// that the same line is the same key and no value written in it is kept.
func lineKey(command string, args []string) string {
	sum := sha256.Sum256([]byte(strings.Join(append([]string{command}, args...), "\x00")))
	return "cmd:#" + hex.EncodeToString(sum[:12])
}

// mainCommand picks, among the simple commands of a line, the one that starts its program. In
// order of preference:
//
//  1. of the commands run for their effect that are more than a preparation of the shell
//     (`set X=1&& tool.exe`, `cd /d C:\tool && run.cmd`, `chcp 65001 >nul & tool.exe`) and more
//     than a test or a no-op (`[ -x p ] && p`, `: ; p`); a command inside `then`, `else` or `do`
//     is run for its effect, one between `if`/`while` and `then`/`do` is a condition: the
//     first of the highest runRank (a script before a program by path before a name on PATH);
//  2. when there is none, the file a file test looks at (`[ -x ~/hook.sh ]`, `test -f p`): what
//     the line checks for is what it is about. Only the operand of a file test is taken
//     (testedFile): any other operand (`test -n '…'`) or argument of a condition is a value,
//     which may be a secret, and never a name;
//  3. then the first program run as a condition (`if git diff --quiet; then :; fi`);
//  4. then the first preparation (`cd /tmp`).
//
// The words come back without redirections, assignments and keywords; at is the place of the
// command in cmds. No words: the line names no program.
func mainCommand(cmds [][]string) (words []string, at int) {
	parts, roles := structure(cmds)
	prep, cond, path, effect, effectRank := -1, -1, -1, -1, 0
	var prepWords, condWords, effectWords []string
	var pathWord string
	for i, c := range parts {
		c = dropWrappers(dropRedirections(c))
		isTest := testCommand(c)
		if !isTest {
			c = dropWrappers(dropKeywords(c))
		}
		if len(c) == 0 || !isTest && !nameable(c[0]) {
			continue
		}
		if isTest || roles[i] == roleCondition {
			if path < 0 && isTest {
				if w := testedFile(c); w != "" {
					pathWord, path = w, i
				}
			}
			if !isTest && cond < 0 && !neverProgram(c[0]) {
				condWords, cond = c, i
			}
			continue
		}
		if neverProgram(c[0]) {
			continue
		}
		if !prelude(c) {
			if r := runRank(c); r > effectRank {
				effectWords, effect, effectRank = c, i, r
			}
			continue
		}
		if prep < 0 {
			prepWords, prep = c, i
		}
	}
	switch {
	case effect >= 0:
		return effectWords, effect
	case path >= 0:
		return []string{pathWord}, path
	case cond >= 0:
		return condWords, cond
	case prep >= 0:
		return prepWords, prep
	}
	return nil, 0
}

// posixScripts are the extensions of scripts a POSIX shell line runs on its own system; a script
// of cmd or PowerShell (.cmd, .bat, .ps1) in such a line is the branch for Windows.
var posixScripts = map[string]bool{
	".sh": true, ".bash": true, ".zsh": true, ".js": true, ".mjs": true, ".cjs": true, ".ts": true,
	".py": true, ".rb": true, ".pl": true, ".php": true,
}

// runRank says how surely a command run for its effect is the program of its line, when a line
// runs several (a line that branches by system, seen on a real macOS machine: `echo`, `cat`, a
// PowerShell fallback and `/bin/sh ~/.orca/agent-hooks/claude-hook.sh` in one hook): 3 a script
// of a POSIX system given by its path or to an interpreter, 2 a script of Windows or any other
// program given by a path, 1 a command found on PATH by name (`cat`, `git`; `echo` and the other
// builtins are no program at all, neverNames). The first command of the highest rank wins.
func runRank(words []string) int {
	target := words[0]
	if prog := programName(target); interpreters[prog] {
		if script := firstScript(prog, words[1:]); script != "" {
			target = script
		}
	}
	name := strings.ToLower(fileName(target))
	if i := strings.LastIndexByte(name, '.'); i > 0 && posixScripts[name[i:]] {
		return 3
	}
	if pathLike(target) {
		return 2
	}
	return 1
}

// cmdRole is what a simple command does in its line.
type cmdRole uint8

const (
	// roleEffect: the command is run for what it does.
	roleEffect cmdRole = iota
	// roleCondition: the command only decides whether others run (`if <cmd>; then`).
	roleCondition
)

// structure reads the compound commands of a POSIX shell line: it removes the reserved words
// (`if`, `then`, `else`, `elif`, `fi`, `while`, `until`, `do`, `done`, `{`, `}`, `!`) from the
// front of each simple command and says which commands are conditions. A line is read as POSIX
// compound commands only when it holds a `then` or a `do`: `if exist tool.exe tool.exe` of cmd
// has none and keeps its own reading (dropKeywords). parts has the length of cmds.
func structure(cmds [][]string) (parts [][]string, roles []cmdRole) {
	posix := false
	for _, c := range cmds {
		if len(c) > 0 && (c[0] == "then" || c[0] == "do") {
			posix = true
			break
		}
	}
	parts = make([][]string, len(cmds))
	roles = make([]cmdRole, len(cmds))
	role := roleEffect
	for i, c := range cmds {
	words:
		for len(c) > 0 {
			switch w := c[0]; {
			case posix && (w == "if" || w == "elif" || w == "while" || w == "until"):
				role = roleCondition
			case posix && (w == "then" || w == "else" || w == "do" || w == "fi" || w == "done" || w == "esac"):
				role = roleEffect
			case posix && (w == "for" || w == "select"):
				c = nil
				break words
			case w == "{" || w == "}" || w == "!" || w == "(" || w == ")":
			case strings.HasPrefix(w, "("):
				c = append([]string{strings.TrimRight(strings.TrimLeft(w, "("), ")")}, c[1:]...)
				break words
			default:
				break words
			}
			c = c[1:]
		}
		parts[i], roles[i] = c, role
	}
	return parts, roles
}

// testCommand reports whether a simple command only tests something and starts nothing: `[ … ]`,
// `[[ … ]]`, `test …`, the no-ops `:`, `true`, `false`, and `command -v prog` (a lookup).
func testCommand(words []string) bool {
	if len(words) == 0 {
		return false
	}
	switch fileName(words[0]) {
	case "[", "[[", "test", ":", "true", "false":
		return true
	case "command", "type", "which", "hash":
		return words[0] != "command" || len(words) > 1 && (words[1] == "-v" || words[1] == "-V")
	}
	return false
}

// fileTests are the operators of `test` whose operand is a file. `-a` and `-o` are left out: inside
// a test they also mean "and" and "or", and the word after them is then any value.
var fileTests = map[string]bool{
	"-b": true, "-c": true, "-d": true, "-e": true, "-f": true, "-g": true, "-h": true, "-k": true,
	"-p": true, "-r": true, "-s": true, "-u": true, "-w": true, "-x": true, "-G": true, "-L": true,
	"-N": true, "-O": true, "-S": true,
}

// testedFile returns the first file a test command looks at: the path right after a file test
// operator (`[ -x ~/hook.sh ]`). No other word of a test is ever returned.
func testedFile(words []string) string {
	for j := 1; j+1 < len(words); j++ {
		if fileTests[words[j]] && pathLike(words[j+1]) {
			return words[j+1]
		}
	}
	return ""
}

// neverNames are words of the shell's own syntax and its builtins: whatever stands where a
// program would, they never name one. Besides syntax and flow, the builtins that only write text
// (`echo`, `printf`, PowerShell's `Write-Output`) or set up the shell (`source`, `eval`, `trap`,
// `umask`) are here: a hook that logs a line before its program is that program (four hooks
// `echo start; tool-eN` were once one row "echo start"), and a line of nothing else
// names no program. The preparations the list falls back to (`cd`, `set`, `export`) are preludes.
var neverNames = map[string]bool{
	"[": true, "]": true, "[[": true, "]]": true, "test": true, ":": true, "true": true, "false": true,
	"if": true, "then": true, "else": true, "elif": true, "fi": true, "while": true, "until": true,
	"do": true, "done": true, "case": true, "esac": true, "{": true, "}": true, "!": true,
	"exec": true, "command": true, "builtin": true, "env": true,
	"exit": true, "return": true, "break": true, "continue": true, "shift": true, "unset": true,
	// POSIX shells: text out, reading, set-up of the shell.
	"echo": true, "printf": true, "print": true, "read": true, ".": true, "source": true,
	"eval": true, "trap": true, "umask": true, "ulimit": true, "shopt": true, "local": true,
	"declare": true, "typeset": true, "readonly": true, "alias": true, "unalias": true,
	"let": true, "getopts": true, "times": true, "popd": true, "dirs": true,
	// cmd.exe.
	"cls": true, "ver": true, "pause": true, "goto": true,
	// PowerShell, compared without case like PowerShell does.
	"write-output": true, "write-host": true, "write-information": true, "write-verbose": true,
	"write-warning": true, "write-error": true, "write-debug": true, "write": true,
	"out-null": true, "out-host": true, "out-file": true, "add-content": true, "set-content": true,
}

// neverProgram reports whether a word is shell syntax or a builtin, also given by a path
// (`/usr/bin/[`, `/bin/true`). The file name is compared whole (`done.ps1` is a script), without
// case and without cmd's `@` that hides the echo of a line (`@echo`, `ECHO`).
func neverProgram(word string) bool {
	return neverNames[strings.ToLower(strings.TrimLeft(fileName(word), "@"))]
}

// fileName is the last part of a path, with either slash.
func fileName(word string) string {
	word = strings.ReplaceAll(word, `\`, "/")
	if i := strings.LastIndexByte(word, '/'); i >= 0 && i < len(word)-1 {
		return word[i+1:]
	}
	return word
}

// homeForms are the ways a shell line writes the home folder at the start of a path; a program
// key writes all of them as `~`, so that `${HOME-}/x/hook.sh` in one app and `~/x/hook.sh` in
// another are one program.
var homeForms = regexp.MustCompile(`^(\$\{HOME(:?-[^}]*)?\}|\$HOME|%USERPROFILE%|\$env:USERPROFILE)([/\\]|$)`)

func homeKey(path string) string {
	if m := homeForms.FindStringSubmatchIndex(path); m != nil {
		return "~" + path[m[3]:]
	}
	return path
}

// preludes are the commands of a shell that prepare the ground for the program and start
// nothing themselves.
var preludes = map[string]bool{
	"set": true, "setlocal": true, "cd": true, "chdir": true, "pushd": true, "chcp": true,
	"export": true, "title": true, "rem": true, "sleep": true, "wait": true,
}

// prelude reports whether a simple command only prepares the shell. `echo` in any form is a
// builtin (neverNames) and never reaches here.
func prelude(words []string) bool {
	return preludes[strings.ToLower(strings.TrimLeft(words[0], "@("))]
}

// redirection matches a word that sends a stream somewhere: `2>nul`, `>nul`, `>>log.txt`,
// `2>&1`, `<input.txt`, and the bare signs whose target is the next word (`> nul`).
var redirection = regexp.MustCompile(`^[0-9]?(>>?|<)(\S*)$`)

// dropRedirections removes the redirections of a simple command, wherever they stand: `cmd /c
// 2>nul tool.exe` starts tool.exe, and `2>nul` is neither the program nor its argument.
func dropRedirections(words []string) []string {
	clean := true
	for _, w := range words {
		if redirection.MatchString(w) {
			clean = false
			break
		}
	}
	if clean {
		return words
	}
	out := make([]string, 0, len(words))
	for i := 0; i < len(words); i++ {
		m := redirection.FindStringSubmatch(words[i])
		if m == nil {
			out = append(out, words[i])
			continue
		}
		if m[2] == "" {
			i++ // the target is the next word
		}
	}
	return out
}

// dropAssignments removes leading NAME=value words.
func dropAssignments(words []string, vars *[]model.EnvVar) []string {
	for len(words) > 0 && assignment.MatchString(words[0]) {
		if vars != nil {
			name, value, _ := strings.Cut(words[0], "=")
			*vars = append(*vars, model.EnvVar{Name: name, Value: secrets.New(value)})
		}
		words = words[1:]
	}
	return words
}

// A wrapper's scalar short options consume a value. Its split options supply
// additional argv words, which may themselves start with wrapper options.
type wrapperFlags struct {
	scalar     string
	splitShort byte
	splitLong  string
}

var wrapperOptions = map[string]wrapperFlags{
	"env":     {scalar: "uC", splitShort: 'S', splitLong: "--split-string"},
	"exec":    {scalar: "a"},
	"command": {},
	"builtin": {},
	"nohup":   {},
	"nice":    {scalar: "n"},
	"stdbuf":  {scalar: "ioe"},
	"timeout": {scalar: "sk"},
	"sudo":    {scalar: "ughpCDrtTUR"},
	"time":    {scalar: "fo"},
	"setsid":  {},
	"doas":    {scalar: "uC"},
	"xargs":   {scalar: "aEILnPs"},
	"flock":   {scalar: "wE"},
	"busybox": {},
	"wsl":     {scalar: "du"},
}

var longValued = map[string]bool{
	"--max-args": true, "--max-procs": true, "--replace": true, "--arg-file": true, "--distribution": true,
	"--unset": true, "--chdir": true, "--adjustment": true, "--signal": true,
	"--kill-after": true, "--user": true, "--group": true, "--host": true, "--prompt": true,
	"--close-from": true, "--role": true, "--type": true, "--command-timeout": true,
	"--other-user": true, "--chroot": true, "--format": true, "--output": true, "--input": true, "--error": true,
}

// duration is the time limit of `timeout`: `5`, `1.5m`, `10s`.
var duration = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?[smhd]?$`)

// dropWrappers removes, as often as they stand there, NAME=value words and the wrappers in front
// of a program with their options: `env -u A B=1`, `exec -a n`, `command -p`, `nohup`,
// `nice -n 5`, `timeout -s KILL 5`, `sudo -u x --`, `time -p`. `command -v` is a lookup, not a
// wrapper, and stays.
func dropWrappers(words []string) []string {
	inner, _ := unwrapWords(words, nil)
	return inner
}

func unwrapWords(words []string, vars *[]model.EnvVar) (out []string, read bool) {
	unread := false
	defer func() { read = read && !unread }()
	budget := maxSplits
	for len(words) > 0 {
		words = dropAssignments(words, vars)
		if len(words) == 0 {
			break
		}
		if strings.ContainsAny(words[0], "=[]") {
			break
		}
		w := programName(words[0])
		valued, ok := wrapperOptions[w]
		if !ok || w == "command" && len(words) > 1 && (words[1] == "-v" || words[1] == "-V") {
			break
		}
		if w == "env" || w == "sudo" || w == "doas" {
			for _, a := range words[1:] {
				if !strings.HasPrefix(a, "-") {
					break
				}
				if a == "-C" || strings.HasPrefix(a, "--chdir") || strings.HasPrefix(a, "-C") && w == "env" ||
					w != "env" && (a == "-s" || a == "-i" || a == "--shell" || a == "--login") {
					// Another working folder, or a shell of the user's: what starts is not the word read.
					unread = true
				}
			}
		}
		inner, read := skipOptions(words[1:], valued, &budget)
		if !read {
			return words, false
		}
		if w == "flock" && len(inner) > 0 {
			inner = inner[1:]
			if len(inner) > 0 && (inner[0] == "-c" || inner[0] == "--command") {
				return append([]string{"sh", "-c"}, inner[1:]...), true
			}
		}
		if (w == "xargs" || w == "flock" || w == "wsl") && (len(inner) == 0 || dynamic(inner[0])) {
			return words, false
		}
		words = inner
		if w == "timeout" && len(words) > 0 && duration.MatchString(words[0]) {
			words = words[1:]
		}
	}
	return words, true
}

func dynamic(s string) bool { return strings.ContainsAny(s, "$`") || strings.HasPrefix(s, "<(") }

// skipOptions stops at the first operand or explicit option terminator.
func skipOptions(words []string, flags wrapperFlags, budget *int) ([]string, bool) {
	for len(words) > 0 && strings.HasPrefix(words[0], "-") {
		w := words[0]
		words = words[1:]
		if w == "--" {
			break
		}
		var value string
		var inline, split, scalar bool
		if strings.HasPrefix(w, "--") {
			var name string
			name, value, inline = strings.Cut(w, "=")
			split = name == flags.splitLong
			scalar = longValued[name]
		} else {
			for i := 1; i < len(w); i++ {
				split = flags.splitShort != 0 && w[i] == flags.splitShort
				scalar = strings.IndexByte(flags.scalar, w[i]) >= 0
				if split || scalar {
					value = w[i+1:]
					inline = value != ""
					break
				}
			}
		}
		if !split && !scalar {
			continue
		}
		if !inline {
			if len(words) == 0 {
				return nil, !split
			}
			value, words = words[0], words[1:]
		}
		if split {
			if *budget == 0 {
				return nil, false
			}
			*budget--
			parts, ok := splitEnv(value)
			if !ok {
				return nil, false
			}
			words = append(parts, words...)
		}
	}
	return words, true
}

// lineKeywords are the words of a cmd line that stand before the program and are not it:
// `call tool.cmd`, `if exist tool.exe tool.exe ...`, `start "" /b tool.exe`. The file tested by
// `if exist` is taken as the program: such a line runs what it has just found. The wrappers of a
// POSIX shell (`exec`, `nohup`, `env`, ...) are dropWrappers'.
var lineKeywords = map[string]bool{
	"call": true, "if": true, "not": true, "exist": true, "start": true,
}

// dropKeywords removes the leading keywords of a command line, with the window title and the
// switches of `start`.
func dropKeywords(words []string) []string {
	for len(words) > 0 {
		w := strings.ToLower(strings.TrimLeft(words[0], "@("))
		if !lineKeywords[w] {
			// A group opened before the program: `(tool.exe hook || echo {})`.
			if t := strings.TrimLeft(words[0], "("); t != words[0] && t != "" {
				words = append([]string{t}, words[1:]...)
			}
			break
		}
		words = words[1:]
		for w == "start" && len(words) > 0 && (words[0] == "" || strings.HasPrefix(words[0], "/") && !strings.ContainsAny(words[0][1:], `/\.`)) {
			words = words[1:]
		}
	}
	return words
}

// wrapped returns the line a shell was asked to run, as simple commands; ok is false when prog is not a
// shell or runs no inline command (`bash script.sh` is an interpreter case).
func wrapped(prog string, args []string) (inner [][]string, ok bool) {
	switch {
	case prog == "cmd":
		for i, a := range args {
			if l := strings.ToLower(a); l == "/c" || l == "/k" {
				return resplit(args[i+1:]), len(args) > i+1
			}
		}
	case prog == "powershell" || prog == "pwsh":
		for i, a := range args {
			switch strings.ToLower(a) {
			case "-command", "-c":
				return resplit(args[i+1:]), len(args) > i+1
			case "-file", "-f":
				if len(args) > i+1 {
					return [][]string{args[i+1 : i+2]}, true
				}
			}
		}
	case shells[prog]:
		for i, a := range args {
			if !strings.HasPrefix(a, "-") {
				break
			}
			if !strings.HasPrefix(a, "--") && strings.HasSuffix(a, "c") && len(args) > i+1 {
				return SplitCommands(args[i+1]), true
			}
		}
	}
	return nil, false
}

// resplit reads words that together are one command line (what follows `cmd /c`): quoting put
// several of them into one word, so the text is split once more.
func resplit(words []string) [][]string {
	parts := make([]string, 0, len(words))
	for i, w := range words {
		// The first word may be a quoted path with spaces: keep it whole when it is one.
		if i == 0 && pathLike(w) && strings.ContainsAny(w, " \t") && !strings.ContainsAny(w, `"'`) && hasScriptExt(w) {
			parts = append(parts, `"`+w+`"`)
			continue
		}
		parts = append(parts, w)
	}
	return SplitCommands(strings.Join(parts, " "))
}

func hasScriptExt(s string) bool {
	lower := strings.ToLower(s)
	for _, ext := range scriptExts {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}

// inlineCode are the options of an interpreter whose value is the code it runs (`node -e '…'`,
// `python -c '…'`): such a line runs no script, and the code is a value, never a name.
var inlineCode = map[string]bool{"-e": true, "-E": true, "-c": true, "-p": true, "--eval": true, "--print": true}

// firstScript returns the first argument of an interpreter that is not a flag; nothing when the
// interpreter is given its code inline.
func firstScript(prog string, args []string) string {
	for _, a := range args {
		if inlineCode[a] || prog == "php" && a == "-r" {
			return ""
		}
		if strings.HasPrefix(a, "-") {
			continue
		}
		if pathLike(a) || hasScriptExt(a) {
			return a
		}
		return ""
	}
	return ""
}

// pathLike reports whether a word names a file by its place rather than a command on PATH.
func pathLike(s string) bool {
	if strings.ContainsAny(s, `/\`) {
		return true
	}
	return strings.HasPrefix(s, "~") || hasScriptExt(s)
}

// pathIsAbs reports a path that does not depend on the working folder: POSIX, home, Windows
// drive or share, or a variable.
func pathIsAbs(p string) bool {
	return strings.HasPrefix(p, "/") || strings.HasPrefix(p, "~") || strings.HasPrefix(p, "$") ||
		strings.HasPrefix(p, `\\`) || len(p) > 2 && driveLetter(p[0]) && p[1] == ':'
}

// plainName is what a hook's name may be: program words, a package name, a subcommand.
var plainName = regexp.MustCompile(`^[@A-Za-z0-9_][A-Za-z0-9_.@/+-]*( [@A-Za-z0-9_][A-Za-z0-9_.@/+-]*)?$`)
