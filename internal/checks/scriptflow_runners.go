package checks

import (
	"regexp"
	"strings"
)

// Which names start something. exec, system or spawn written alone are words any program may call
// its own functions: what they do is told by the language that has them, or by the import that
// brings them in. A name nobody gave a meaning starts nothing.

// ownRunners are the bare names a language has itself.
var ownRunners = map[scriptLang]map[string]bool{
	langPython: {"exec": true, "eval": true, "execfile": true},
	langJS:     {"eval": true, "Function": true, "runInTerminal": true},
	langPHP:    {"exec": true, "eval": true, "system": true, "popen": true, "shell_exec": true, "passthru": true, "proc_open": true, "pcntl_exec": true, "assert": true, "create_function": true},
	langRuby:   {"exec": true, "eval": true, "system": true, "spawn": true, "instance_eval": true, "class_eval": true, "module_eval": true},
	langPerl:   {"exec": true, "eval": true, "system": true},
}

var (
	// runnerModule is a module whose functions start programs.
	runnerModule = regexp.MustCompile(`(?:^|[^\w./@-])(?:(?:node:)?child_process|child-process-promise|promisify-child-process|cross-spawn(?:-promise)?|execa|shelljs|zx(?:/\w+)?|bun|tinyexec|nano-spawn|node-pty|sudo-prompt|@actions/exec|@npmcli/promise-spawn|os|posix|subprocess|pty|pexpect|commands|sh|invoke|plumbum)(?:$|[^\w/-])`)
	// takesRunner are the statements that give a name something of a module.
	takesRunner = regexp.MustCompile(`^\s*(?:export\s+)?(?:import\b|from\b|(?:(?:const|let|var)\s+)?[\w$]+\s*(?::[^=]*)?=[^=>]|(?:const|let|var)\s*\{)`)
	bareCallee  = regexp.MustCompile(`([A-Za-z_][\w$]*)\s*\($`)
	pythonOwn   = regexp.MustCompile(`(?m)^(?:async[ \t]+)?def[ \t]+(exec|eval)\b`)
)

// collectRunners notes the names a script is given by the modules that start programs. It reads the
// statements before the names are replaced by what they stand for.
func (f *flow) collectRunners() {
	f.runners = map[string]bool{}
	if f.lang != langJS && f.lang != langPython {
		return
	}
	for range 2 { // const run = promisify(exec), with exec brought in above or below
		for i := range f.stmts {
			st := &f.stmts[i]
			if st.words&(wordRun|wordAlias) == 0 || st.doc || len(st.text) > maxRuleLine || !takesRunner.MatchString(st.code) {
				continue
			}
			// The module is named in a string, or in the code of Python and after a rename.
			gives := (f.lang == langPython || strings.Contains(st.code, "child_process")) && runnerModule.MatchString(st.code)
			for _, lit := range st.lits {
				gives = gives || len(lit.content) < 40 && runnerModule.MatchString(lit.content)
			}
			if !gives && len(f.runners) == 0 {
				continue
			}
			names := identOf.FindAllString(st.code[:min(len(st.code), 400)], 40)
			for _, name := range names {
				gives = gives || f.runners[name]
			}
			if !gives {
				continue
			}
			if at := strings.IndexByte(st.code, '='); at > 0 && !strings.HasPrefix(strings.TrimSpace(st.code), "import") {
				names = identOf.FindAllString(st.code[:at], 40)
			}
			for _, name := range names {
				f.runners[name] = true
			}
			if strings.Contains(st.code, "import *") {
				f.runners["*"] = true
			}
		}
	}
}

// starts reports whether what is called there, up to the opening bracket, can start something in
// this script. A dotted name was matched with its module.
func (f *flow) starts(called string) bool {
	m := bareCallee.FindStringSubmatchIndex(called)
	if m == nil || m[2] > 0 && called[m[2]-1] == '.' {
		return true
	}
	name := called[m[2]:m[3]]
	if ownRunners[f.lang][name] {
		return !f.redefined[name]
	}
	return !ownNames[name] || f.lang == langPowerShell || f.lang == langShell || f.runners[name] || f.runners["*"]
}

// ownNames are the bare names of the rules that a program may as well have given to a function of its own.
var ownNames = map[string]bool{"exec": true, "eval": true, "execfile": true, "system": true, "popen": true, "spawn": true, "execSync": true, "spawnSync": true,
	"execFile": true, "execFileSync": true, "execa": true, "execAsync": true, "execPromise": true, "runInTerminal": true, "shell_exec": true, "passthru": true,
	"proc_open": true, "pcntl_exec": true, "assert": true, "create_function": true, "instance_eval": true, "class_eval": true, "module_eval": true}

// commandCalls finds the calls that start a program.
func (f *flow) commandCalls(code string, most int) [][]int {
	if !mayStart(code) {
		return nil
	}
	var out [][]int
	for _, loc := range commandCall.FindAllStringIndex(code, most) {
		if f.starts(code[loc[0]:loc[1]]) {
			out = append(out, loc)
		}
	}
	return out
}
