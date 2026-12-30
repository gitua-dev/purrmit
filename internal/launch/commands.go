package launch

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/gitua-dev/purrmit/internal/model"
)

var functionStart = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z_0-9]*\(\)\{?$`)

// CheckedCommands keeps argument boundaries when a shell runs its positional
// parameters. The first argument after the code is $0, outside "$@".
func CheckedCommands(line string, args, positional []string) ([]model.Launch, bool) {
	line = cmdLine(line)
	commands := HookLaunches(line, args)
	words, doubt := Scan(line)
	whole := line
	if len(args) > 0 {
		whole = line + " " + strings.Join(args, " ")
	}
	doubt = doubt || !Understood(whole)
	var out []model.Launch
	for _, w := range words {
		raw := line[w.Start:w.End]
		if strings.HasPrefix(raw, "'") {
			continue
		}
		for _, sub := range Substitutions(raw) {
			out = append(out, model.Launch{Command: "sh", Args: []string{"-c", sub}})
		}
	}
	// Bound repeated expansions across the whole line.
	budget, bytesLeft := maxSplitWords, maxSplitBytes
	for _, l := range commands {
		if l.Command == "" {
			out = append(out, l)
			continue
		}
		argv := append([]string{l.Command}, l.Args...)
		if functionStart.MatchString(l.Command) {
			argv = argv[1:]
			if len(argv) > 0 && argv[0] == "{" {
				argv = argv[1:]
			}
		}
		at := ProgramAt(argv)
		var expanded []string
		for i, word := range argv {
			// A hook has no positional vector. Preserve literal operands for
			// a nested shell, which binds its own parameters.
			if positional == nil {
				expanded = argv
				break
			}
			var values []string
			if word == "$@" || word == "${@}" {
				values = positional[min(1, len(positional)):]
			} else if index, ok := position(word); ok {
				if index >= len(positional) {
					if i == at {
						doubt = true
					}
					continue
				}
				values = positional[index : index+1]
			} else {
				expanded = append(expanded, word)
				continue
			}
			if i == at && len(values) == 0 {
				doubt = true
			}
			if len(values) > budget {
				return out, false
			}
			for _, v := range values {
				bytesLeft -= len(v)
				if bytesLeft < 0 {
					return out, false
				}
			}
			budget -= len(values)
			expanded = append(expanded, values...)
		}
		if len(expanded) == 0 {
			doubt = true
			continue
		}
		if at := ProgramAt(expanded); at < len(expanded) && (expanded[at] == "" || dynamic(expanded[at]) && !underAppFolder(expanded[at])) {
			doubt = true
		}
		l.Command, l.Args = expanded[0], expanded[1:]
		out = append(out, l)
	}
	return out, !doubt
}

func position(word string) (int, bool) {
	if len(word) < 2 || word[0] != '$' {
		return 0, false
	}
	n := word[1:]
	if strings.HasPrefix(n, "{") && strings.HasSuffix(n, "}") {
		n = n[1 : len(n)-1]
	} else if len(n) != 1 {
		return 0, false
	}
	i, err := strconv.Atoi(n)
	return i, err == nil && i >= 0
}

// Indirect returns commands passed to a utility as code or a separate argv.
// Each child goes through the same depth limit as shell code.
func (info Info) Indirect() []model.Launch {
	args := info.Rest
	var out []model.Launch
	switch info.Program {
	case "ssh":
		// ssh joins all words after the destination into one remote command.
		budget := 0
		rest, ok := skipOptions(args, wrapperFlags{scalar: "BbcDEeFIiJLlmOopQRSWw"}, &budget)
		if ok && len(rest) > 1 {
			out = append(out, model.Launch{Command: "sh", Args: []string{"-c", strings.Join(rest[1:], " ")}})
		}
	case "trap":
		if len(args) > 0 && args[0] == "--" {
			args = args[1:]
		}
		if len(args) > 0 && args[0] != "" && !strings.HasPrefix(args[0], "-") {
			out = append(out, model.Launch{Command: "sh", Args: []string{"-c", args[0]}})
		}
	case "find":
		for i := 0; i+1 < len(args); i++ {
			switch args[i] {
			case "-exec", "-execdir", "-ok", "-okdir":
				start := i + 1
				for i = start; i < len(args) && args[i] != ";" && args[i] != "+"; i++ {
				}
				if i > start {
					out = append(out, model.Launch{Command: args[start], Args: args[start+1 : i]})
				}
			}
		}
	case "start-process":
		for i, arg := range args {
			if strings.EqualFold(arg, "-FilePath") && i+1 < len(args) {
				return []model.Launch{{Command: args[i+1]}}
			}
		}
		if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			out = append(out, model.Launch{Command: args[0]})
		}
	}
	return out
}

// These utility options apply to the command being started. They do not
// participate in choosing a hook's display name.
func unwrapUtilities(words []string, vars *[]model.EnvVar) ([]string, bool) {
	for {
		inner, ok := unwrapWords(words, vars)
		if !ok || len(inner) == 0 {
			return inner, ok
		}
		var flags wrapperFlags
		name := programName(inner[0])
		switch name {
		case "ionice":
			flags.scalar = "cnpPu"
			for len(inner) > 2 && (inner[1] == "--class" || inner[1] == "--classdata") {
				inner = inner[2:]
			}
		case "taskset", "firejail", "unshare", "caffeinate":
		case "chrt":
			flags.scalar = "p"
		case "strace":
			flags.scalar = "abeEIopPsSuX"
		case "ltrace":
			flags.scalar = "aeEnopsSu"
		case "xvfb-run":
			flags.scalar = "nsfepwl"
		default:
			return inner, true
		}
		budget := 0
		rest, read := skipOptions(inner[1:], flags, &budget)
		if (name == "taskset" || name == "chrt") && len(rest) > 0 {
			rest = rest[1:]
		}
		if !read || len(rest) == 0 {
			return inner, false
		}
		words = rest
	}
}

// appFolders are the variables an app sets itself to a known folder before it starts a hook or
// server: the plugin's own folder, the project's, the user's home.
var appFolders = map[string]bool{
	"CLAUDE_PLUGIN_ROOT": true, "CLAUDE_PROJECT_DIR": true, "HOME": true,
	// Written into the commands of a skill (code.claude.com/docs/en/skills, read 2026-12-30).
	"CLAUDE_SKILL_DIR": true,
	// Set for a hook by Cursor (docs.grok.com/build/agents-window/hooks) and Gemini CLI
	// (docs/hooks/index.md), read 2026-12-30.
	"CURSOR_PROJECT_DIR": true, "CURSOR_PLUGIN_ROOT": true, "GEMINI_PROJECT_DIR": true, "GEMINI_CWD": true,
	// VS Code and Cursor fill these in a launch before they start it.
	"workspaceFolder": true, "workspaceRoot": true, "userHome": true,
}

// withoutDefault is the name in `${HOME-}`, `${HOME:-}` and `${HOME:-.}`: an empty default, or the
// folder the line runs in, changes nothing for a folder the app sets.
func withoutDefault(name string) string {
	name = strings.TrimSuffix(name, "-.")
	return strings.TrimSuffix(strings.TrimSuffix(name, "-"), ":")
}

// underAppFolder reports whether a program word is a literal path under one of appFolders
// (`${CLAUDE_PLUGIN_ROOT}/scripts/x.sh`): the file it starts is named even though the folder is
// filled in at run time. A variable with an operator other than an empty default (`${X:-/tmp}`) or any other expansion in
// the rest of the path is not.
func underAppFolder(word string) bool {
	if !strings.HasPrefix(word, "$") {
		return false
	}
	name, rest := word[1:], ""
	if strings.HasPrefix(name, "{") {
		end := strings.IndexByte(name, '}')
		if end < 0 {
			return false
		}
		name, rest = name[1:end], name[end+1:]
		name = withoutDefault(name)
	} else {
		end := strings.IndexByte(name, '/')
		if end < 0 {
			return false
		}
		name, rest = name[:end], name[end:]
	}
	if !appFolders[name] || !strings.HasPrefix(rest, "/") || len(rest) < 2 || dynamic(rest) || strings.ContainsAny(rest, `\*?[]{}%`) {
		return false
	}
	for _, seg := range strings.Split(rest[1:], "/") {
		if seg == "." || seg == ".." {
			return false
		}
	}
	return true
}
