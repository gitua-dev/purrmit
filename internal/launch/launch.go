// Package launch reads a launch command the way a person would: which package it runs and at
// which version, whether it goes through a shell, which host folders a container gets.
// It only parses; what the facts mean is decided by internal/access and internal/checks.
package launch

import (
	"path"
	"regexp"
	"strings"

	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// Runner is the program that actually starts the extension.
type Runner uint8

// Known runners.
const (
	// RunnerDirect: the command is the program itself (a path or a name on PATH).
	RunnerDirect      Runner = iota
	RunnerNpm                // npx, bunx, pnpm dlx, yarn dlx, npm exec
	RunnerPyPI               // uvx, uv tool run, pipx run
	RunnerDocker             // docker run, podman run
	RunnerShell              // sh -c, bash -c, cmd /c, powershell -Command
	RunnerInterpreter        // node file.js, python file.py, deno run, bun run
)

// Registry names used across purrmit.
const (
	RegistryNpm    = "npm"
	RegistryPyPI   = "pypi"
	RegistryDocker = "docker"
)

// Mount is a host path given to a container.
type Mount struct {
	Host     string
	ReadOnly bool
}

// Info is what a launch command says.
type Info struct {
	Runner Runner
	// Program is the base name of the command, lower-cased, without ".exe" or ".cmd".
	Program string
	// Registry, Package and Version name what is run when a package runner is used. Version is
	// as written: "1.4.2", "latest", "" when absent; for Docker a tag or a digest.
	Registry string
	Package  string
	Version  string
	// Pinned is true when Version names exactly one release: an exact version or a digest.
	Pinned bool
	// OtherSource is true when the launch names a registry or an index of its own (npm
	// --registry, uvx --index-url and the like): the package does not come from the public one.
	OtherSource bool
	// Rest are the arguments passed on to the package or script itself.
	Rest []string
	// Script is the file an interpreter runs, or the program path of a direct launch.
	Script string
	// ShellCommand is the text a shell is asked to run; Encoded is true when it was given in an
	// encoded form (powershell -EncodedCommand).
	ShellCommand string
	Encoded      bool
	// Mounts are host paths given to a container.
	Mounts []Mount
	// EnvNames are variables passed into a container by name (-e NAME).
	EnvNames []string
	// Wrapped is true when the launch went through `cmd /c` around one plain command, read as
	// that command (see unwrapCmd).
	Wrapped bool
	// Preloads run before the main script.
	Preloads []string
	// InjectionNames includes assignments made by env. Values never leave the reader.
	InjectionNames []string
	SourceHost     string
	Steered        bool
	// Unread means the program or the effective package cannot be determined.
	Unread bool
	// ShellLine distinguishes commands from inline interpreter code.
	ShellLine bool
	ShellFile bool
	// HostAccess names the container option or socket granting host access.
	HostAccess string
	// NamedProgram is the command selected separately from the package
	// by -p/--package or --from/--spec. Only registry data can confirm
	// that the package provides this command.
	NamedProgram string
	// Positional holds $0 and the arguments of a POSIX shell code string.
	Positional []string
	// RunnerScript marks a script selected through a package runner.
	RunnerScript bool
}

var executableName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)

// ReadStart reports a launch read to the end. A program named apart from the package (`npx -p
// pkg@1.2.3 prog`, `uvx --from pkg==1 prog`) is read only when it is the package's own by its
// name: the package's name without its scope (npm) or its normalised name (PyPI). Any other
// program may be anything on the machine; NamedSource names it for a remembered check that listed
// the package's programs.
func (info Info) ReadStart() bool {
	if info.NamedProgram == "" {
		return !info.Unread
	}
	return info.namedShape() && info.ownName()
}

// ReadStartKnown is ReadStart that also accepts a named program a check of the same release listed
// among the package's programs (known is given NamedSource).
func (info Info) ReadStartKnown(known func(source string) bool) bool {
	if info.ReadStart() {
		return true
	}
	return info.NamedProgram != "" && info.namedShape() && known != nil && known(info.NamedSource())
}

func (info Info) namedShape() bool {
	return !info.Unread && info.Pinned && !info.OtherSource && executableName.MatchString(info.NamedProgram) &&
		!interpreters[programName(info.NamedProgram)] && programName(info.NamedProgram) != "cmd"
}

func (info Info) ownName() bool {
	switch info.Registry {
	case RegistryNpm:
		return info.NamedProgram == path.Base(info.Package)
	case RegistryPyPI:
		return NormalizePyPIName(info.NamedProgram) == NormalizePyPIName(info.Package)
	}
	return false
}

// NamedSource names a program of an exact release of a package, the way a check remembers the
// programs it saw (ProgramSource); "" when the launch names no program apart from its package.
func (info Info) NamedSource() string {
	if info.NamedProgram == "" || !info.Pinned {
		return ""
	}
	return ProgramSource(info.Registry, info.Package, strings.TrimPrefix(info.Version, "v"), info.NamedProgram)
}

// ProgramSource names one program of a release of a package.
func ProgramSource(registry, name, version, program string) string {
	return PackageSource(registry, name, version) + "\x00" + program
}

// PlainStart excludes a separate command even when the package is known.
func (info Info) PlainStart() bool {
	return !info.Unread && info.NamedProgram == ""
}

var exactVersion = regexp.MustCompile(`^v?\d+\.\d+\.\d+([-+][0-9A-Za-z.+-]+)?$`)

// Parse reads a launch record. It never fails: an unknown shape is a direct launch.
func Parse(l *model.Launch) Info {
	return ParseIn(l, "", "")
}

// ParseIn uses the known home and project roots to distinguish local import paths.
func ParseIn(l *model.Launch, home, project string) Info {
	if l == nil {
		return Info{}
	}
	words := append([]string{l.Command}, l.Args...)
	var vars []model.EnvVar
	words, read := unwrapUtilities(words, &vars)
	wrapped := false
	if len(words) > 0 {
		if inner, ok := unwrapCmd(words[0], words[1:], 0); ok {
			words, read = unwrapUtilities(append([]string{inner.Command}, inner.Args...), &vars)
			wrapped = true
		}
	}
	var info Info
	if len(words) > 0 {
		info = parseProgram(words[0], words[1:])
		for _, arg := range words[1 : len(words)-len(info.Rest)] {
			if SteeringArg(info.Runner, arg) {
				info.Steered = true
			}
		}
	}
	info.Unread = info.Unread || !read
	info.Wrapped = wrapped
	info.readEnvironment(l.Env, home, project)
	info.readEnvironment(vars, home, project)
	info.Steered = info.Steered || info.OtherSource
	return info
}

func parseProgram(command string, args []string) Info {
	info := Info{Program: programName(command), Script: command}
	if packageRunners[info.Program] && strings.ContainsAny(command, `/\$%`) && !runnerPlace(command) {
		// A runner at a path of its own is whatever that file is: the package it names says
		// nothing of what runs.
		return parseDirect(info, args)
	}
	switch info.Program {
	case "npx", "bunx", "pnpx":
		return parseNpm(info, args)
	case "npm", "pnpm", "yarn", "bun":
		if len(args) > 0 && (args[0] == "dlx" || args[0] == "exec" || args[0] == "x") {
			return parseNpm(info, args[1:])
		}
		if info.Program == "bun" {
			if len(args) > 0 && args[0] == "run" {
				args = args[1:]
			}
			return parseInterpreter(info, args)
		}
	case "uvx", "pipx":
		if info.Program == "pipx" {
			if len(args) == 0 || args[0] != "run" {
				return info
			}
			args = args[1:]
		}
		return parsePyPI(info, args)
	case "uv":
		dir := ""
		for len(args) > 0 {
			flag, value, inline := strings.Cut(args[0], "=")
			if flag != "--directory" && flag != "-C" {
				break
			}
			args = args[1:]
			if !inline {
				if len(args) == 0 {
					info.Unread = true
					return info
				}
				value, args = args[0], args[1:]
			}
			dir = strings.ReplaceAll(value, `\`, "/")
			info.Steered = true
		}
		if len(args) >= 2 && args[0] == "tool" && args[1] == "run" {
			return parsePyPI(info, args[2:])
		}
		if len(args) >= 1 && args[0] == "run" {
			info = parseInterpreter(info, args[1:])
			if dir != "" && info.Script != "" {
				if !path.IsAbs(info.Script) && !strings.Contains(info.Script, ":") {
					info.Script = path.Join(dir, info.Script)
				}
				info.RunnerScript = true
			}
			return info
		}
	case "docker", "podman", "nerdctl":
		for len(args) > 0 && strings.HasPrefix(args[0], "-") {
			name, _, inline := strings.Cut(args[0], "=")
			args = args[1:]
			switch name {
			case "--debug", "-D", "--tls", "--tlsverify":
				continue
			case "--log-level", "-l":
			case "--context", "-c", "-H", "--host", "--config", "--tlscacert", "--tlscert", "--tlskey":
				// Another daemon or another client config: the image name no longer says what runs.
				info.Steered = true
			default:
				if strings.HasPrefix(name, "-H") {
					info.Steered = true
					continue
				}
				info.Unread = true
			}
			if !inline && len(args) > 0 {
				args = args[1:]
			}
		}
		if len(args) > 1 && (args[0] == "container" || args[0] == "compose") {
			info.Unread = info.Unread || args[0] == "compose"
			args = args[1:]
		}
		if len(args) > 0 && args[0] == "run" {
			return parseDocker(info, args[1:])
		}
	case "eval":
		// The shell runs text built at run time; the text as written is still checked.
		info.Runner, info.ShellLine = RunnerShell, true
		info.ShellCommand = strings.Join(args, " ")
		info.Unread = true
		return info
	case "cd", "source", ".":
		if len(args) > 0 {
			info.Script = args[0]
			info.Unread = !literalPath(info.Script, nil)
		}
		return info
	case "sh", "bash", "zsh", "dash", "ksh", "fish", "cmd", "powershell", "pwsh":
		return parseShell(info, args)
	case "node", "nodejs", "python", "python3", "py", "deno", "perl", "ruby", "php", "java", "tsx", "ts-node":
		if info.Program == "deno" && len(args) > 0 && args[0] == "run" {
			args = args[1:]
		}
		return parseInterpreter(info, args)
	}
	return parseDirect(info, args)
}

// packageRunners are the programs parsed as package runners when given by their bare name.
var packageRunners = map[string]bool{
	"npx": true, "bunx": true, "pnpx": true, "npm": true, "pnpm": true, "yarn": true, "bun": true,
	"uvx": true, "pipx": true, "uv": true, "docker": true, "podman": true, "nerdctl": true,
}

// runnerPlaces are the folders package runners are installed in by Node.js, npm, Homebrew, uv,
// pipx, Docker and the version managers (lower case, forward slashes; `*` is one folder name).
var runnerPlaces = []string{
	"/usr/bin/", "/usr/local/bin/", "/bin/", "/opt/homebrew/bin/", "/snap/bin/",
	"c:/program files/nodejs/", "c:/program files (x86)/nodejs/", "c:/program files/docker/docker/resources/bin/",
	"~/.local/bin/", "~/.cargo/bin/", "~/.volta/bin/", "~/.bun/bin/", "~/.nvm/versions/node/*/bin/",
	"~/.fnm/node-versions/*/installation/bin/", "~/appdata/roaming/npm/", "~/appdata/local/volta/bin/",
	"$home/.local/bin/", "%appdata%/npm/",
}

var homePrefix = regexp.MustCompile(`^(/home/[^/]+|/users/[^/]+|c:/users/[^/]+|/root)/`)

// runnerPlace reports a runner given by a path in one of runnerPlaces.
func runnerPlace(command string) bool {
	p := strings.ToLower(strings.ReplaceAll(command, `\`, "/"))
	p = homePrefix.ReplaceAllString(p, "~/")
	p = strings.Replace(p, "${home}/", "~/", 1)
	if strings.HasPrefix(p, "$home/") {
		p = "~/" + p[len("$home/"):]
	}
	dir := p[:strings.LastIndexByte(p, '/')+1]
	for _, place := range runnerPlaces {
		if ok, _ := path.Match(place, dir); ok || place == dir {
			return true
		}
	}
	return false
}

// codeRunners are programs that run their arguments, or a command named in an option, as a
// program or as code of their own; purrmit does not read those arguments.
var codeRunners = map[string]bool{
	"su": true, "script": true, "watch": true, "systemd-run": true, "osascript": true, "open": true,
	"mshta": true, "rundll32": true, "wscript": true, "cscript": true, "at": true, "batch": true,
	"crontab": true, "schtasks": true, "launchctl": true, "start": true, "runas": true,
	"parallel": true, "tmux": true, "screen": true, "expect": true,
	"invoke-item": true, "start-job": true, "invoke-command": true, "invoke-expression": true, "iex": true,
}

// parseDirect reads a program started as itself. It is read when its word names one file before
// the launch starts (a literal path or name, or a literal path under an app folder) and no
// argument holds code for a shell; a program known to run its arguments as code is not read.
func parseDirect(info Info, args []string) Info {
	info.Runner = RunnerDirect
	info.Rest = args
	if neverProgram(info.Script) {
		// A builtin or a test: it prints or compares its arguments and starts nothing.
		return info
	}
	if !literalPath(info.Script, nil) || codeRunners[info.Program] {
		info.Unread = true
	}
	for i, a := range args {
		if codeArg(a) || info.Program == "ssh" && sshCommandOption(args, i) ||
			info.Program == "git" && (a == "-c" || strings.HasPrefix(a, "--config-env")) {
			info.Unread = true
		}
	}
	return info
}

// codeArg reports an argument that holds a command line for a shell: an operator or a
// substitution.
// Terminal escape sequences in an argument are read without their own signs (the `;` of
// `ESC]0;title`): they are reported as hidden characters, and they are no command.
func codeArg(a string) bool {
	a = sanitize.Line(a)
	return strings.ContainsAny(a, "|;`") || strings.Contains(a, "$(") || strings.Contains(a, "&&") ||
		strings.Contains(a, "<(")
}

// sshCommandOption reports an ssh option that names a command ssh runs on this machine.
func sshCommandOption(args []string, i int) bool {
	a := strings.ToLower(args[i])
	value := ""
	switch {
	case a == "-o" && i+1 < len(args):
		value = strings.ToLower(args[i+1])
	case strings.HasPrefix(a, "-o"):
		value = a[2:]
	default:
		return false
	}
	for _, k := range []string{"proxycommand", "localcommand", "knownhostscommand", "permitlocalcommand"} {
		if strings.HasPrefix(strings.TrimSpace(value), k) {
			return true
		}
	}
	return false
}

// cmdMeta are the characters that make cmd.exe read a line as more than one plain command:
// chaining, pipes, redirections, its escape character and variable expansion.
const cmdMeta = "&|<>^%"

// cmdUnsafe are the characters an argument may not hold when purrmit itself writes a launch
// through `cmd /c`: cmd.exe's metacharacters, the delayed-expansion "!", quotes and
// brackets, and line breaks. Stricter than reading (unwrapCmd): what purrmit writes must reach the
// program exactly as given.
const cmdUnsafe = "&|<>^%!\"()\r\n"

// CmdVerbatim reports whether cmd.exe passes arg to the program it starts as it is.
// Spaces are allowed: the caller quotes the argument.
func CmdVerbatim(arg string) bool {
	if strings.ContainsAny(arg, cmdUnsafe) {
		return false
	}
	for _, r := range arg {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// unwrapCmd reads `cmd /c <program> <args>` (with /d, /s, /q before /c, any case) as the program
// inside when that is one plain command: the wrapper exists because Windows cannot start a .cmd
// file such as npx.cmd directly, and Claude Code's own docs write it for npx on native Windows
// Anything cmd.exe would read differently from the words as given (a metacharacter, one
// argument holding the whole line) stays a shell launch. Nested wrappers are read twice at most.
func unwrapCmd(command string, args []string, depth int) (*model.Launch, bool) {
	if depth > 1 || programName(command) != "cmd" {
		return nil, false
	}
	i := 0
	for ; i < len(args); i++ {
		switch strings.ToLower(args[i]) {
		case "/d", "/s", "/q":
			continue
		case "/c":
		default:
			return nil, false
		}
		break
	}
	rest := args[min(i+1, len(args)):]
	if i >= len(args) || len(rest) == 0 || strings.ContainsAny(rest[0], " \t\"") {
		return nil, false
	}
	for _, a := range rest {
		if strings.ContainsAny(a, cmdMeta) || strings.ContainsAny(a, "\r\n") {
			return nil, false
		}
	}
	if programName(rest[0]) == "cmd" {
		return unwrapCmd(rest[0], rest[1:], depth+1)
	}
	if cmdLanguage(rest[0]) {
		return nil, false
	}
	return &model.Launch{Command: rest[0], Args: rest[1:]}, true
}

// cmdInternal are cmd.exe's internal commands: not programs it starts but its own language.
var cmdInternal = map[string]bool{
	"assoc": true, "break": true, "call": true, "cd": true, "chdir": true, "cls": true, "color": true,
	"copy": true, "date": true, "del": true, "dir": true, "dpath": true, "echo": true, "endlocal": true,
	"erase": true, "exit": true, "for": true, "ftype": true, "goto": true, "if": true, "keys": true,
	"md": true, "mkdir": true, "mklink": true, "move": true, "path": true, "pause": true, "popd": true,
	"prompt": true, "pushd": true, "rd": true, "rem": true, "ren": true, "rename": true, "rmdir": true,
	"set": true, "setlocal": true, "shift": true, "start": true, "time": true, "title": true,
	"type": true, "ver": true, "verify": true, "vol": true,
}

// batchRunners are the package runners that Windows installs as batch files (npx.cmd, uvx.cmd...):
// cmd only starts them, Parse reads their arguments.
var batchRunners = map[string]bool{
	"npx": true, "bunx": true, "pnpx": true, "npm": true, "pnpm": true, "yarn": true, "bun": true,
	"uvx": true, "uv": true, "pipx": true,
}

// cmdLanguage reports whether the first word of a `cmd /c` line is cmd's own language (seen on a real Windows machine,
// `cmd /d /s /c call ./scripts/start.cmd ./server.mjs` read as a program "call"): an internal
// command, or a batch script other than a package runner. Such a line stays a shell launch.
func cmdLanguage(word string) bool {
	name := strings.ToLower(path.Base(strings.ReplaceAll(word, `\`, "/")))
	if cmdInternal[strings.TrimLeft(name, "@")] {
		return true
	}
	ext := path.Ext(name)
	return (ext == ".cmd" || ext == ".bat") && !batchRunners[strings.TrimSuffix(name, ext)]
}

func programName(command string) string {
	name := strings.ToLower(path.Base(strings.ReplaceAll(command, `\`, "/")))
	for _, ext := range []string{".exe", ".cmd", ".bat", ".ps1"} {
		name = strings.TrimSuffix(name, ext)
	}
	return name
}

// parseNpm reads `npx [-y] [-p pkg] <spec> [args]`.
func parseNpm(info Info, args []string) Info {
	info.Runner, info.Registry = RunnerNpm, RegistryNpm
	spec := ""
	i := 0
	separated := false
	for ; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			separated = true
			i++
		case a == "-p" || a == "--package" || strings.HasPrefix(a, "--package="):
			spec, i = info.packageOption(spec, args, i)
			continue
		case a == "-c" || a == "--call":
			info.Unread = true
			i++
			continue
		case a == "--node-options" || strings.HasPrefix(a, "--node-options="):
			_, value, inline := strings.Cut(a, "=")
			if !inline && i+1 < len(args) {
				i++
				value = args[i]
			}
			if !benignSetting("node_options", value, "", "", false) {
				info.InjectionNames = append(info.InjectionNames, "--node-options")
			}
			continue
		case a == "--script-shell" || a == "--prefix" || strings.HasPrefix(a, "--script-shell=") || strings.HasPrefix(a, "--prefix="):
			name, _, inline := strings.Cut(a, "=")
			info.InjectionNames = append(info.InjectionNames, name)
			if !inline {
				i++
			}
			continue
		case npmValueFlags[a]:
			// An option with its value as the next word: the value is not the package. A
			// config file of its own may name another registry.
			info.OtherSource = info.OtherSource || a == "--userconfig" || a == "--globalconfig"
			i++
			continue
		case strings.HasPrefix(a, "--userconfig=") || strings.HasPrefix(a, "--globalconfig="):
			info.OtherSource = true
			continue
		case a == "--registry" || strings.HasPrefix(a, "--registry=") || strings.HasPrefix(a, "--@"):
			// --registry URL, --@scope:registry=URL: another registry than npm's.
			info.readSourceOption(args, i)
			if !strings.Contains(a, "=") {
				i++
			}
			continue
		case npmSwitches[a] || a == "--bun" && (info.Program == "bunx" || info.Program == "bun"):
			continue
		case strings.HasPrefix(a, "-"):
			// An unknown option may consume the apparent package name.
			name, _, inline := strings.Cut(a, "=")
			if !npmValueFlags[name] {
				info.Unread = true
				if !inline {
					i++
				}
			}
			continue
		}
		break
	}
	spec = info.packageCommand(spec, args, i)
	if info.Program == "npm" || info.Program == "pnpm" || info.Program == "yarn" {
		// npm exec takes its own options after the package as well, up to a "--".
		for i, a := range info.Rest {
			if a == "--" {
				separated = true
			}
			name, _, _ := strings.Cut(a, "=")
			switch {
			case separated:
			case name == "--registry" || strings.HasPrefix(a, "--@"):
				info.readSourceOption(info.Rest, i)
			case name == "--userconfig" || name == "--globalconfig":
				info.OtherSource = true
			}
			if SteeringArg(RunnerNpm, a) || strings.HasPrefix(a, "--registry") || strings.HasPrefix(a, "--script-shell") {
				info.Steered = true
			}
		}
	}
	info.Package, info.Version = splitNpmSpec(spec)
	info.readSpec(spec)
	info.Pinned = exactVersion.MatchString(info.Version)
	if info.NamedProgram == "" && (info.Package == "tsx" || info.Package == "ts-node") {
		child := parseInterpreter(Info{Program: info.Package}, info.Rest)
		info.Script, info.RunnerScript = child.Script, child.Script != ""
		info.Unread = info.Unread || !info.RunnerScript
		info.Steered = true
	}
	return info
}

// packageOption accepts one explicit package. A second option makes
// the package ambiguous even if both happen to name the same release.
func (info *Info) packageOption(spec string, args []string, i int) (string, int) {
	_, value, inline := strings.Cut(args[i], "=")
	if !inline && i+1 < len(args) {
		i++
		value = args[i]
	}
	if spec != "" || value == "" {
		info.Unread = true
		return spec, i
	}
	return value, i
}

// packageCommand separates the package operand from a named program.
// Without a package option the operand itself identifies the package.
func (info *Info) packageCommand(spec string, args []string, i int) string {
	if i >= len(args) {
		info.Unread = info.Unread || spec != ""
		return spec
	}
	info.Rest = args[i+1:]
	if spec == "" {
		return args[i]
	}
	info.NamedProgram = args[i]
	if info.NamedProgram == "" || strings.HasPrefix(info.NamedProgram, "-") {
		info.Unread = true
	}
	return spec
}

// splitNpmSpec splits "@scope/name@1.2.3" into name and version.
func splitNpmSpec(spec string) (name, version string) {
	at := strings.IndexByte(strings.TrimPrefix(spec, "@"), '@')
	if at >= 0 && strings.HasPrefix(spec, "@") {
		at++
	}
	if at <= 0 {
		return spec, ""
	}
	return spec[:at], spec[at+1:]
}

// parsePyPI reads `uvx [--from spec] <spec-or-command> [args]`.
func parsePyPI(info Info, args []string) Info {
	info.Runner, info.Registry = RunnerPyPI, RegistryPyPI
	spec := ""
	i := 0
	for ; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			i++
		case a == "--from" || a == "--spec" || strings.HasPrefix(a, "--from=") || strings.HasPrefix(a, "--spec="):
			spec, i = info.packageOption(spec, args, i)
			continue
		case pyIndexFlags[a]:
			// Another index than PyPI: what the name means there is not what PyPI says.
			info.readSourceOption(args, i)
			i++
			continue
		case strings.HasPrefix(a, "--") && pyIndexFlags[a[:max(0, strings.IndexByte(a, '='))]]:
			info.readSourceOption(args, i)
			continue
		case a == "--pip-args" || strings.HasPrefix(a, "--pip-args="):
			// pipx passes these to pip, an index among them: not read, so not taken as PyPI's.
			info.OtherSource = true
			if a == "--pip-args" {
				i++
			}
			continue
		case a == "--with" || a == "--with-editable" || a == "--with-requirements":
			info.Unread = true
			i++
			continue
		case strings.HasPrefix(a, "--with=") || strings.HasPrefix(a, "--with-editable=") || strings.HasPrefix(a, "--with-requirements="):
			info.Unread = true
			continue
		case pyValueFlags[a]:
			if (a == "--python" || a == "-p") && i+1 < len(args) && strings.ContainsAny(args[i+1], `/\`) {
				info.Preloads = append(info.Preloads, args[i+1])
			}
			i++
			continue
		case pySwitches[a]:
			continue
		case strings.HasPrefix(a, "-"):
			// An unknown option may consume the apparent package name.
			name, _, inline := strings.Cut(a, "=")
			if !pyValueFlags[name] {
				info.Unread = true
				if !inline {
					i++
				}
			}
			continue
		}
		break
	}
	spec = info.packageCommand(spec, args, i)
	info.Package, info.Version, info.Pinned = splitPySpec(spec)
	info.readSpec(spec)
	return info
}

var npmSwitches = map[string]bool{
	"-y": true, "--yes": true, "--no-install": true, "--ignore-existing": true, "--silent": true,
	"-q": true, "--quiet": true, "--prefer-offline": true, "--offline": true,
}
var pySwitches = map[string]bool{
	"--isolated": true, "--no-cache": true, "--quiet": true, "-q": true, "--offline": true, "--native-tls": true,
}

// npmValueFlags are options of npx and npm exec that take the next word as their value.
var npmValueFlags = map[string]bool{
	"--userconfig": true, "--globalconfig": true, "--cache": true, "--prefix": true,
	"--node-options": true, "--script-shell": true, "-w": true, "--workspace": true,
	"--loglevel": true,
}

// pyValueFlags are options of uvx, uv tool run and pipx run that take the next word as their
// value (the index options are pyIndexFlags).
var pyValueFlags = map[string]bool{
	"--with": true, "--python": true, "-p": true, "--directory": true, "--with-requirements": true,
	"--with-editable": true, "--config-file": true, "--constraints": true, "--overrides": true,
	"--prerelease": true, "--index-strategy": true, "--cache-dir": true, "--project": true,
}

// pyIndexFlags are the options of uvx, uv tool run and pipx run that name another index or a
// folder of packages to take the package from.
var pyIndexFlags = map[string]bool{
	"--index-url": true, "-i": true, "--extra-index-url": true, "--index": true,
	"--default-index": true, "--find-links": true, "-f": true,
}

// splitPySpec splits "name==1.2.3", "name@1.2.3", "name>=1" and "name[extra]==1".
func splitPySpec(spec string) (name, version string, pinned bool) {
	if strings.Contains(spec, "://") || strings.HasPrefix(spec, "git+") {
		// A direct URL or a git reference: not a registry package.
		return spec, "", false
	}
	for _, op := range []string{"==", "@"} {
		if n, v, ok := strings.Cut(spec, op); ok {
			return stripExtras(n), v, exactVersion.MatchString(v) || regexp.MustCompile(`^\d+(\.\d+)*$`).MatchString(v)
		}
	}
	if i := strings.IndexAny(spec, "<>=~!"); i > 0 {
		return stripExtras(spec[:i]), spec[i:], false
	}
	return stripExtras(spec), "", false
}

func stripExtras(name string) string {
	if i := strings.IndexByte(name, '['); i > 0 {
		return name[:i]
	}
	return name
}

// Docker flags that take a value as the next argument.
var dockerValueFlags = map[string]bool{
	"-e": true, "--env": true, "--env-file": true, "-v": true, "--volume": true, "--mount": true,
	"-p": true, "--publish": true, "--name": true, "--network": true, "--net": true, "-w": true,
	"--workdir": true, "-u": true, "--user": true, "--entrypoint": true, "-l": true, "--label": true,
	"--platform": true, "--pull": true, "-h": true, "--hostname": true, "--add-host": true,
	"--cap-add": true, "--cap-drop": true, "--memory": true, "-m": true, "--cpus": true,
	"--security-opt": true, "--tmpfs": true, "--device": true, "--dns": true, "--ipc": true,
	"--pid": true, "--restart": true, "--runtime": true, "--shm-size": true, "--ulimit": true,
	"--stop-signal": true, "--stop-timeout": true, "--volumes-from": true, "--gpus": true, "--log-driver": true, "--log-opt": true,
}

// parseDocker reads `docker run [flags] image[:tag|@digest] [args]`.
func parseDocker(info Info, args []string) Info {
	info.Runner, info.Registry = RunnerDocker, RegistryDocker
	// An unfamiliar option may have a value. Keep the first possible image,
	// but continue looking for mounts if that word might be the option value.
	uncertain := false
	imageIndex := -1
	i := 0
	for ; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") {
			if imageIndex < 0 {
				imageIndex = i
			}
			if !uncertain {
				break
			}
			uncertain = false
			continue
		}
		name, value, inline := strings.Cut(a, "=")
		if len(a) > 2 && a[2] != '=' && dockerValueFlags[a[:2]] {
			name, value, inline = a[:2], a[2:], true
		}
		switch name {
		case "-i", "-t", "-it", "-ti", "--rm", "--interactive", "--tty", "--init", "--privileged", "--read-only", "--detach", "-d":
			uncertain = false
		default:
			uncertain = !inline && !dockerValueFlags[name]
			info.Unread = info.Unread || !dockerValueFlags[name]
		}
		switch name {
		case "--entrypoint", "--cap-add", "--device", "--runtime", "--volumes-from":
			info.Unread = true
		case "--env-file", "-u", "--user", "-v", "--volume", "--mount", "--tmpfs":
			// The launch is readable, but the image alone no longer describes its runtime.
			info.Steered = true
		}
		if !inline && dockerValueFlags[name] && i+1 < len(args) {
			i++
			value = args[i]
		}
		switch name {
		case "--security-opt":
			if value != "no-new-privileges" && value != "no-new-privileges=true" {
				info.Unread = true
			}
		case "--privileged":
			if value != "false" {
				info.HostAccess = name
			}
		case "--pid", "--ipc", "--network", "--net":
			if value == "host" {
				info.HostAccess = name + "=host"
			}
		case "-v", "--volume":
			if m, ok := volumeMount(value); ok {
				info.Mounts = append(info.Mounts, m)
			}
		case "--mount":
			if m, ok := mountOption(value); ok {
				info.Mounts = append(info.Mounts, m)
			}
		case "-e", "--env":
			n, v, hasValue := strings.Cut(value, "=")
			if SteeringVar(n) {
				info.Steered = true
			}
			if InjectionVar(n) && !benignSetting(strings.ToLower(n), v, "", "", !hasValue) {
				info.InjectionNames = append(info.InjectionNames, sanitize.Line(n))
			}
			if !hasValue && n != "" {
				info.EnvNames = append(info.EnvNames, n)
			}
		}
	}
	for _, mount := range info.Mounts {
		host := strings.TrimRight(strings.ReplaceAll(mount.Host, `\`, "/"), "/")
		switch {
		case path.Base(host) == "docker.sock" || path.Base(host) == "podman.sock",
			host == "" || host == "/var/run" || host == "/run" || host == "/var" || host == "/run/user" || host == "/var/run/docker":
			// The daemon's socket, or a folder that holds it.
			info.HostAccess = mount.Host
		}
	}
	if info.HostAccess != "" {
		info.Unread = true
	}
	if imageIndex < 0 {
		return info
	}
	image := args[imageIndex]
	info.Rest = args[imageIndex+1:]
	switch {
	case strings.Contains(image, "@sha256:"):
		info.Package, info.Version, _ = strings.Cut(image, "@")
		info.Pinned = true
	default:
		// The tag is after the last colon, unless that colon belongs to a registry port.
		if c := strings.LastIndexByte(image, ':'); c > 0 && !strings.Contains(image[c:], "/") {
			info.Package, info.Version = image[:c], image[c+1:]
			info.Pinned = exactVersion.MatchString(info.Version)
		} else {
			info.Package = image
		}
	}
	return info
}

// volumeMount reads the value of -v: host:container[:options]. Named volumes are not host paths.
func volumeMount(v string) (Mount, bool) {
	// A Windows drive letter ("C:\Users:/data") holds a colon of its own.
	start := 0
	if len(v) > 2 && driveLetter(v[0]) && v[1] == ':' && (v[2] == '\\' || v[2] == '/') {
		start = 2
	}
	c := strings.IndexByte(v[start:], ':')
	if c < 0 {
		return Mount{}, false
	}
	host, rest := v[:start+c], v[start+c+1:]
	if !looksLikePath(host) {
		return Mount{}, false
	}
	ro := false
	if parts := strings.Split(rest, ":"); len(parts) > 1 {
		for _, opt := range strings.Split(parts[len(parts)-1], ",") {
			if opt == "ro" {
				ro = true
			}
		}
	}
	return Mount{Host: host, ReadOnly: ro}, true
}

// mountOption reads the value of --mount: type=bind,source=/host,target=/c[,readonly].
func mountOption(v string) (Mount, bool) {
	var m Mount
	bind := true
	for _, field := range strings.Split(v, ",") {
		key, value, _ := strings.Cut(field, "=")
		switch strings.ToLower(key) {
		case "type":
			bind = value == "bind"
		case "source", "src":
			m.Host = value
		case "readonly", "ro":
			m.ReadOnly = value == "" || value == "true" || value == "1"
		}
	}
	return m, bind && looksLikePath(m.Host)
}

func driveLetter(b byte) bool { return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }

func looksLikePath(s string) bool {
	return strings.HasPrefix(s, "/") || strings.HasPrefix(s, "~") || strings.HasPrefix(s, ".") ||
		strings.HasPrefix(s, "$") || strings.HasPrefix(s, "%") ||
		(len(s) > 2 && driveLetter(s[0]) && s[1] == ':' && (s[2] == '\\' || s[2] == '/'))
}

// parseShell reads `sh -c "text"`, `cmd /c text`, `powershell -Command text` and the encoded
// PowerShell form.
func parseShell(info Info, args []string) Info {
	info.Runner = RunnerShell
	info.ShellLine = true
	base := strings.ToLower(path.Base(strings.ReplaceAll(info.Script, `\`, "/")))
	powershell := base == "powershell" || base == "pwsh" || base == "powershell.exe" || base == "pwsh.exe"
	for i := 0; i < len(args); i++ {
		a := args[i]
		low := strings.ToLower(a)
		switch {
		case powershell && IsPSEncodedFlag(low):
			info.ShellCommand = strings.Join(args[i+1:], " ")
			info.Encoded = true
			return info
		case powershell && isPSFileFlag(low):
			if i+1 < len(args) {
				info.Script, info.ShellFile = args[i+1], true
				info.Rest = args[i+2:]
			} else {
				info.Unread = true
			}
			return info
		case powershell && isPSCommandFlag(low),
			info.Program == "cmd" && (low == "/c" || low == "/k" || low == "/r"):
			info.ShellCommand = strings.Join(args[i+1:], " ")
			info.Unread = info.ShellCommand == ""
			return info
		case powershell && isPSValueOption(low):
			i++
		case powershell && !strings.HasPrefix(low, "-") && !strings.HasSuffix(low, ".ps1"):
			// A positional string is a command for PowerShell.
			info.ShellCommand = strings.Join(args[i:], " ")
			info.Unread = true
			return info
		case shells[info.Program] && strings.HasPrefix(a, "--") && a != "--norc" && a != "--noprofile" && a != "--posix" && a != "--login":
			info.Unread = true
		case shells[info.Program] && strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && strings.Contains(a, "c"):
			// POSIX shells take only the next argument as code. The rest are positional values.
			if i+1 < len(args) {
				info.ShellCommand = args[i+1]
				info.Positional = args[i+2:]
			} else {
				info.Unread = true
			}
			return info
		case shells[info.Program] && strings.HasPrefix(a, "-") && strings.HasSuffix(a, "o"):
			i++
		case shells[info.Program] && !strings.HasPrefix(a, "-"), powershell && strings.HasSuffix(low, ".ps1"):
			info.ShellFile = true
			info.Script = a
			info.Rest = args[i+1:]
			info.Unread = info.Unread || !literalPath(a, nil)
			return info
		}
	}
	// No code and no script: the shell runs what its standard input holds.
	info.Unread = true
	return info
}

// parseInterpreter reads `node [flags] file.js [args]`.
func parseInterpreter(info Info, args []string) Info {
	info.Runner = RunnerInterpreter
	info.Script = ""
	if len(args) > 0 && args[0] == "--version" {
		// It says its version and stops.
		return info
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if info.Program == "java" && strings.HasPrefix(a, "-javaagent:") {
			agent, _, _ := strings.Cut(strings.TrimPrefix(a, "-javaagent:"), "=")
			info.Preloads = append(info.Preloads, agent)
			info.InjectionNames = append(info.InjectionNames, "-javaagent")
			continue
		}
		flag, value, inline := strings.Cut(a, "=")
		switch flag {
		case "-r", "--require", "--import", "--loader", "-X", "-W":
			if !inline && i+1 < len(args) {
				i++
				value = args[i]
			}
			if flag != "-X" && flag != "-W" && value != "" {
				info.Preloads = append(info.Preloads, value)
			}
			continue
		}
		if a == "-m" && i+1 < len(args) {
			// python -m module: the module name stands for the script.
			info.Script = args[i+1]
			info.Rest = args[i+2:]
			return info
		}
		if a == "-e" || a == "-c" || a == "--eval" || a == "-p" || a == "--print" || info.Program == "php" && a == "-r" {
			// Code of the interpreter's own language: read as text only.
			info.Runner = RunnerShell
			info.ShellCommand = strings.Join(args[i+1:], " ")
			info.Unread = true
			return info
		}
		if strings.HasPrefix(a, "-") {
			if !interpreterSwitch(info.Program, a) {
				info.Unread = true
			}
			continue
		}
		info.Script = a
		info.Rest = args[i+1:]
		info.Unread = info.Unread || !literalPath(a, nil)
		return info
	}
	// No script: the interpreter reads its program from standard input.
	info.Unread = true
	return info
}

// uvSwitches are the options of `uv run` that take no value and leave the script as it is.
var uvSwitches = map[string]bool{
	"--no-cache": true, "--no-project": true, "--no-sync": true, "--frozen": true, "--locked": true,
	"--offline": true, "--isolated": true, "--quiet": true, "-q": true,
}

// interpreterSwitches are the options of interpreters that take no value and change neither
// which file runs nor what it loads first.
var interpreterSwitches = map[string]bool{
	"-u": true, "-B": true, "-O": true, "-OO": true, "-I": true, "-E": true, "-s": true, "-S": true,
	"-q": true, "-b": true, "-bb": true, "-v": true, "-w": true,
	"--no-warnings": true, "--experimental-strip-types": true, "--enable-source-maps": true, "--no-deprecation": true, "--trace-warnings": true,
	"--trace-uncaught": true, "--unhandled-rejections": true, "--preserve-symlinks": true,
	"--allow-all": true, "-A": true, "--quiet": true, "--no-check": true,
	"--expose-gc": true, "--abort-on-uncaught-exception": true,
}

// interpreterSwitch reports an interpreter option on the list: whole, or with its value after
// "=", a deno permission (`--allow-net=…`), a node memory, stack or inspector setting.
func interpreterSwitch(program, a string) bool {
	name, _, _ := strings.Cut(a, "=")
	switch {
	case interpreterSwitches[name]:
		return true
	case program == "uv":
		return uvSwitches[name]
	case name == "--disable-warning":
		// Its value may also be the next word, which would then be taken for the script.
		return name != a
	case strings.HasPrefix(name, "--allow-") || strings.HasPrefix(name, "--deny-"):
		return program == "deno"
	case strings.HasPrefix(name, "--max-old-space-size") || strings.HasPrefix(name, "--stack-size") ||
		strings.HasPrefix(name, "--inspect"):
		return program == "node" || program == "nodejs" || program == "tsx"
	}
	return false
}
