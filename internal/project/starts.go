package project

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// What a project starts without an agent: when its folder is opened in an editor, when its
// dependencies are installed, when its dev container is made. tasks.go, install.go and container.go
// read the files; here is what they share.

// Stage says what makes a part start.
type Stage uint8

const (
	// InAgent: an agent, on its own events. The parts of the apps have it.
	InAgent Stage = iota
	// OnOpen: an editor, once the folder is opened.
	OnOpen
	// OnInstall: a package manager, while it installs the dependencies.
	OnInstall
	// OnHost: a dev container, on the computer of the user, before the container starts.
	OnHost
	// InContainer: a dev container, inside of it.
	InContainer
)

// The names a part has for an app when none of the apps starts it.
const (
	Installing   = "install"
	DevContainer = "Dev container"
)

// Script is code written into a command line (`node -e "…"`), under the name it stands by in
// the line put plainly.
type Script struct{ Name, Code string }

// start is one command of those files.
type start struct {
	app, file, event string
	stage            Stage
	command          string
	args             []string
	// place is the folder of a package, the name of a container or a workspace file; system the
	// system the command is for, "" for all.
	place, system string
	// dir is the folder of the project it starts in.
	dir string
	// also are the other apps that start the same.
	also []string
}

// start keeps the command as a part: as it is written, to be shown, and with the variables of the
// editor filled in, to be read.
func (p *Project) start(s start) {
	line := known(s.command)
	if strings.TrimSpace(line) == "" {
		return
	}
	args := make([]string, len(s.args))
	conceals := sanitize.Conceals(s.command)
	for i, a := range s.args {
		args[i] = known(a)
		conceals = conceals || sanitize.Conceals(a)
	}
	_, name := launch.HookProgram(sanitize.Block(line), args)
	part := Part{
		App: s.app, Kind: Hook, File: s.file, Stage: s.stage, Place: sanitize.Line(s.place), System: s.system, Also: s.also,
		Written: model.Launch{Command: s.command, Args: s.args},
		Ext: model.Extension{
			Kind: model.KindHook, Name: sanitize.Line(name), Scope: model.ScopeProject, File: sanitize.Line(s.file),
			Program: sanitize.Line(name),
			Launch:  &model.Launch{Command: line, Args: args, Concealed: conceals},
			Events:  []model.HookEvent{{Name: s.event, Command: line, Args: args, Concealed: conceals}},
		},
		in: []string{s.dir},
	}
	p.addPart(part)
}

// editorVar is a variable of the editor or of a dev container.
var editorVar = regexp.MustCompile(`\$\{(/|[A-Za-z]+)(?::([^}]*))?\}`)

// containerRoot is the folder a dev container puts the project in when it does not say otherwise.
var containerRoot = regexp.MustCompile(`(?i)/workspaces/\$\{(?:localWorkspaceFolderBasename|containerWorkspaceFolderBasename)\}`)

// known fills in the variables whose value is known or that a shell knows by another name. The
// others stay as they are written: what they start is not known.
func known(s string) string {
	s = containerRoot.ReplaceAllLiteralString(s, "${workspaceFolder}")
	s = editorVar.ReplaceAllStringFunc(s, func(ref string) string {
		m := editorVar.FindStringSubmatch(ref)
		switch m[1] {
		case "workspaceFolder", "workspaceRoot", "localWorkspaceFolder", "containerWorkspaceFolder":
			return "${workspaceFolder}"
		case "workspaceFolderBasename", "localWorkspaceFolderBasename", "containerWorkspaceFolderBasename":
			return "project"
		case "/", "pathSeparator":
			return "/"
		case "userHome":
			return "$HOME"
		case "env", "localEnv", "containerEnv":
			name, _, _ := strings.Cut(m[2], ":")
			switch {
			case strings.EqualFold(name, "COMSPEC"):
				return "cmd"
			case plainName.MatchString(name):
				return "$" + name
			}
		case "command":
			// The interpreter the user chose in the editor.
			if m[2] == "python.interpreterPath" || m[2] == "python.selectedInterpreter" {
				return "python"
			}
		}
		return ref
	})
	return sameLine(s)
}

func sameLine(s string) string {
	for _, r := range sameLines {
		s = r.re.ReplaceAllString(s, r.as)
	}
	return s
}

// sameLines are ways to write a command the rules read in another one.
var sameLines = []struct {
	re *regexp.Regexp
	as string
}{
	{regexp.MustCompile(`\bpy(?:\.exe)?\s+-[23](?:\.\d+)?\b`), "python"},
	{regexp.MustCompile(`\bnode\s+--run\s+`), "npm run "},
	{regexp.MustCompile(`\bbun\s+run\s+--cwd[ =](\S+)\s+`), "npm --prefix $1 run "},
	{regexp.MustCompile(`\bdocker\s+compose\b`), "docker-compose"},
}

var plainName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

var (
	// terminal is a line that only opens a shell for the user.
	terminal = regexp.MustCompile(`(?i)^\s*(?:exec\s+|eval\s+)?["']?(?:\$SHELL|\$\{SHELL\}|\$env:COMSPEC|%COMSPEC%|(?:[\w./\\:-]*[/\\])?(?:bash|zsh|sh|fish|cmd|pwsh|powershell|nu)(?:\.exe)?)["']?(?:\s+(?:-l|-i|-il|-li|--login|-NoLogo|-NoExit))*\s*$`)
	// facts are commands put into a line that only say something about the computer.
	facts = regexp.MustCompile("\\$\\(\\s*(?:nproc|hostname|whoami|date|uname(?: -[a-z]+)?|id(?: -[a-zA-Z]+)?|git config(?: --(?:global|local|get))* user\\.(?:name|email))\\s*\\)|`(?:nproc|hostname|whoami|uname(?: -[a-z]+)?|id(?: -[a-zA-Z]+)?)`")
	page  = regexp.MustCompile(`(?i)(^|[;&|]\s*)(?:open|xdg-open|start|explorer)\s+["']?https?://[^\s"';&|]+["']?`)
	// version is a program asked only for its version.
	version = regexp.MustCompile(`(^|[;&]\s*)(?:node|nodejs|bun|deno|npm|pnpm|yarn|python3?|ruby|php|git|docker)\s+(?:-v|-V|--version)(\s*(?:$|;|&&))`)
	here    = regexp.MustCompile("\\$\\(\\s*pwd\\s*\\)|`pwd`|\\$PWD\\b|\\$\\{PWD\\}")
)

// PlainLine is the line with what is harmless and hard to read put plainly: a shell for the user is
// nothing, the number of processors is a number, code written into the line is a script beside it.
// Its scripts are numbered after the n that are there already. The rules read it in addition to the line itself, and say of it alone what could not be read.
func PlainLine(line string, args []string, n int) (string, []Script) {
	if len(args) == 0 && terminal.MatchString(line) {
		return "true", nil
	}
	for _, a := range args {
		line += " " + quoted(a)
	}
	if terminal.MatchString(line) {
		return "true", nil
	}
	line = AtRoot(sameLine(line))
	line = strings.ReplaceAll(line, "${workspaceFolder}", ".")
	line = page.ReplaceAllString(line, "${1}true")
	line = version.ReplaceAllString(line, "${1}true$2")
	line = here.ReplaceAllString(facts.ReplaceAllString(line, "1"), ".")
	return inlineCode(line, n)
}

// codeRunners start code given on the command line, by the option it follows.
var codeRunners = map[string]struct {
	options []string
	ext     string
}{
	"node": {[]string{"-e", "-p", "-pe", "--eval", "--print"}, ".js"}, "bun": {[]string{"-e", "--eval"}, ".js"},
	"python": {[]string{"-c"}, ".py"}, "python3": {[]string{"-c"}, ".py"}, "py": {[]string{"-c"}, ".py"},
}

// inlineCode takes the code out of `node -e "…"` and the like: the line then names a script, and the
// code is that script.
func inlineCode(line string, n int) (string, []Script) {
	words, doubt := launch.Scan(line)
	if doubt {
		return line, nil
	}
	var out strings.Builder
	var scripts []Script
	at := 0
	for i := 0; i < len(words); i++ {
		run, ok := codeRunners[strings.TrimSuffix(strings.ToLower(path.Base(strings.ReplaceAll(words[i].Text, `\`, "/"))), ".exe")]
		if !ok {
			continue
		}
		j := i + 1
		for j < len(words) && strings.HasPrefix(words[j].Text, "-") && !slices.Contains(run.options, words[j].Text) && !words[j].First {
			j++
		}
		if j+1 >= len(words) || !slices.Contains(run.options, words[j].Text) || words[j].First || words[j+1].First {
			continue
		}
		name := "inline-code-" + strconv.Itoa(n+len(scripts)+1) + run.ext
		scripts = append(scripts, Script{Name: name, Code: words[j+1].Text})
		out.WriteString(line[at:words[j].Start] + name)
		at, i = words[j+1].End, j+1
	}
	return out.String() + line[at:], scripts
}

// quoted is an argument as a word of a line for a shell.
func quoted(a string) string {
	if a != "" && !strings.ContainsAny(a, " \t\r\n\"'`$&|;<>()*?[]#~\\") {
		return a
	}
	return "'" + strings.ReplaceAll(a, "'", `'"'"'`) + "'"
}
