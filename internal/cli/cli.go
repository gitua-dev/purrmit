// Package cli maps command-line arguments to actions and exit codes.
package cli

import (
	"fmt"
	"github.com/gitua-dev/purrmit/internal/actions"
	"github.com/gitua-dev/purrmit/internal/check"
	"io"
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/sanitize"
	"github.com/gitua-dev/purrmit/internal/store"
)

// Version is replaced at build time:
// -ldflags "-X github.com/gitua-dev/purrmit/internal/cli.Version=v0.1.0".
var Version = "dev"

// Exit codes shared by every entry point. 1 and 2 belong to `purrmit check`.
const (
	ExitOK    = 0
	ExitError = 3
)

// invocation is one parsed command line.
type invocation struct {
	env    *env.Env
	loc    i18n.Loc
	stdout io.Writer
	stderr io.Writer
	// args are the positional arguments after the command name.
	args []string
	json bool
	// demo runs the interface on made-up data (--demo).
	demo bool
	// lang is the language asked for with --lang ("" when it was not given).
	lang string
	// settings are the saved settings (the defaults with --demo).
	settings store.Settings
}

// command is one subcommand. Each new command adds a file cmd_<name>.go
// and one line in the commands table.
type command func(inv *invocation) int

var commands = map[string]command{
	"list":   runList,
	"doctor": runDoctor,
	"check":  runCheck,
}

// Run executes one invocation and returns the process exit code.
// It never calls os.Exit and touches the machine only through e, so tests can drive it directly.
func Run(args []string, e *env.Env, stdout, stderr io.Writer) int {
	inv := &invocation{env: e, stdout: stdout, stderr: stderr}
	// --demo reads no state at all, so the settings are not even looked at.
	settings := store.Defaults()
	if !slices.Contains(args, "--demo") {
		settings, _, _ = store.LoadSettings(e)
	}
	inv.settings = settings
	inv.loc = i18n.Loc{Lang: i18n.Detect(e.Locale())}
	if lang, ok := i18n.Parse(settings.Language); ok {
		inv.loc.Lang = lang
	}

	// --lang is read before anything else, so an error about another argument is said in the
	// language asked for wherever --lang stands.
	for i := 0; i < len(args); i++ {
		value, ok, skip := langArg(args, i)
		if !ok {
			continue
		}
		i += skip
		lang, known := i18n.Parse(value)
		if !known {
			inv.errorln(inv.loc.T(i18n.CLIBadLang, i18n.Args{"arg": printable(value)}))
			return ExitError
		}
		inv.loc.Lang = lang
		inv.lang = value
	}

	name := ""
	var version, help bool
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--version":
			version = true
		case arg == "--help" || arg == "-h":
			help = true
		case arg == "--json":
			inv.json = true
		case arg == "--demo":
			inv.demo = true
		case arg == "--lang" || strings.HasPrefix(arg, "--lang="):
			// Read above; only its value is stepped over here.
			_, _, skip := langArg(args, i)
			i += skip
		case strings.HasPrefix(arg, "-") && arg != "-" && (name == "check" && len(inv.args) > 0 || name != "" && commands[name] == nil):
			// A pasted install line carries its own options (`npx skills add o/r --skill pdf`):
			// after the link has begun, an option purrmit does not know is part of it.
			inv.args = append(inv.args, arg)
		case strings.HasPrefix(arg, "-") && arg != "-":
			inv.errorln(inv.loc.T(i18n.CLIUnknownFlag, i18n.Args{"arg": printable(arg)}))
			return ExitError
		case name == "":
			name = arg
		default:
			inv.args = append(inv.args, arg)
		}
	}

	// doctor promises to change nothing, the demo reads no state.
	if !version && !help && name != "help" && name != "doctor" && !inv.demo {
		actions.Tidy(e)
	}
	switch {
	case version:
		_, _ = fmt.Fprintf(stdout, "purrmit %s\n", Version)
		return ExitOK
	case help || name == "help":
		_, _ = io.WriteString(stdout, sanitize.Frame(inv.loc.T(i18n.CLIHelp), nil))
		return ExitOK
	case commands[name] != nil && (inv.demo || inv.json && name != "list" && name != "check"):
		// A flag the command does not take is said, not dropped in silence (`list --demo` must
		// not print the real list). --demo is the interface only, --json the list and the check
		// only.
		flag := "--json"
		if inv.demo {
			flag = "--demo"
		}
		inv.errorln(inv.loc.T(i18n.CLIFlagNotFor, i18n.Args{"flag": flag, "command": printable(name)}))
		return ExitError
	case name == "" && inv.demo && inv.json:
		// The demo is the interface and --json the list: the pair is refused with or without a
		// terminal (--json is never dropped in silence).
		inv.errorln(inv.loc.T(i18n.CLIFlagsClash, i18n.Args{"flag": "--json", "other": "--demo"}))
		return ExitError
	case name == "" && inv.json:
		// `purrmit --json` asks for the list as JSON, in a terminal too.
		return runList(inv)
	case name == "" && inv.demo && !e.Interactive:
		// The demo is the interface and nothing else: with no terminal there is nothing to open.
		inv.errorln(inv.loc.T(i18n.CLIDemoNeedsTerminal))
		return ExitError
	case name == "" && e.Interactive:
		return runTUI(inv)
	case name == "":
		// Without a terminal plain `purrmit` prints the list.
		return runList(inv)
	}
	run, ok := commands[name]
	if !ok && inv.checkable(name) {
		// `purrmit <link>` and `purrmit ./folder` are the check.
		inv.args = append([]string{name}, inv.args...)
		run, ok = runCheck, true
	}
	if !ok {
		inv.errorln(inv.loc.T(i18n.CLIUnknownCommand, i18n.Args{"arg": printable(name)}))
		return ExitError
	}
	return run(inv)
}

// langArg reads args[i] as --lang: its value, whether it is --lang at all, and how many
// following arguments the value took (1 for `--lang uk`, 0 for `--lang=uk`).
func langArg(args []string, i int) (value string, ok bool, skip int) {
	arg := args[i]
	if value, ok := strings.CutPrefix(arg, "--lang="); ok {
		return value, true, 0
	}
	if arg != "--lang" {
		return "", false, 0
	}
	if i+1 < len(args) {
		return args[i+1], true, 1
	}
	return "", true, 0
}

// checkable reports a first word that is a link or an existing file or folder rather than a
// command: the plain words of a typo stay an unknown command.
func (inv *invocation) checkable(word string) bool {
	_, err := check.Parse(inv.env, word)
	return err == nil
}

// errorln and println are the two writers of the plain output: every line passes
// sanitize.Frame on its way out, so a value that was not cleaned where it was made can still not
// reach the terminal as an escape sequence or a control character. Only the colours of the marks
// survive, and only where the output is coloured at all.
func (inv *invocation) errorln(msg string) {
	_, _ = fmt.Fprintln(inv.stderr, sanitize.Frame(msg, nil))
}

func (inv *invocation) println(parts ...string) {
	var keep func(string) bool
	if inv.coloured() {
		keep = sanitize.IsSGR
	}
	_, _ = fmt.Fprintln(inv.stdout, sanitize.Frame(strings.Join(parts, ""), keep))
}

// coloured reports whether the plain output may carry colour codes: a terminal that allows them
// and is not the old Windows console, which shows them as text.
func (inv *invocation) coloured() bool {
	e := inv.env
	return e.OutTerminal && colourAllowed(e) && !asciiOnly(e)
}
