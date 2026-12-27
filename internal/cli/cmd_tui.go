package cli

import (
	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/demo"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
	"github.com/gitua-dev/purrmit/internal/verdict"
	"github.com/gitua-dev/purrmit/internal/writeui"
)

// terminalVars are the variables the terminal library may look at to learn what the terminal
// can draw. It gets these and nothing else of the environment.
// lookupsReady says whether this build checks installed packages against the public lists
// (cmd_lookups.go). While it was false the interface neither asked about the lookups nor said
// it went online.
const lookupsReady = true

var terminalVars = []string{
	"TERM", "COLORTERM", "NO_COLOR", "CLICOLOR", "CLICOLOR_FORCE", "TERM_PROGRAM", "TERM_PROGRAM_VERSION",
	"WT_SESSION", "TMUX", "ConEmuANSI", "ANSICON", "LANG", "LC_ALL", "LC_CTYPE",
}

// tuiProgramOptions are the terminal options of the interface; tests replace them with buffers.
var tuiProgramOptions = func(inv *invocation) []tea.ProgramOption {
	return []tea.ProgramOption{tea.WithOutput(inv.stdout)}
}

// runTUI opens the interface: on this computer, or on made-up data with --demo, which reads and
// writes no state.
func runTUI(inv *invocation) int {
	in := tuiInput(inv)
	opts := append(tuiProgramOptions(inv), tea.WithEnvironment(terminalEnviron(inv.env)))
	if _, err := tea.NewProgram(tui.New(in), opts...).Run(); err != nil {
		inv.errorln(inv.loc.T(i18n.CLIInterfaceFailed, i18n.Args{"error": printable(err.Error())}))
		return ExitError
	}
	return ExitOK
}

// tuiInput wires the interface to this computer (or to made-up data with --demo).
func tuiInput(inv *invocation) tui.Input {
	e := inv.env
	in := tui.Input{
		Env:      e,
		AppNames: clients.Names(),
		Locale:   e.Locale(),
		Language: inv.lang,
		Version:  Version,
		Color:    colourAllowed(e),
		// The depth comes from the program's own detection of the terminal (the colour profile
		// it downsamples every colour to), so the two never disagree.
		Depth:    tui.DepthTerminal,
		ASCII:    asciiOnly(e),
		Settings: store.Defaults(),
		Lookups:  lookupsReady,
	}
	if inv.demo {
		demo.Fill(&in)
	} else {
		settings, exists, _ := store.LoadSettings(e)
		in.Settings = settings
		in.FirstRun = !exists
		var session *verdict.Session
		var first bool
		in.FirstScan = func() bool { return first }
		var memory inventory.Memory
		in.Load = func(progress func(clients.AppResult)) inventory.Inventory {
			found, s, _ := scanAgain(e, &memory, true, false, progress, nil)
			session = s
			// It stays the first launch after a scan that follows a change.
			first = first || s.First()
			return found
		}
		in.Answer = func(apps []clients.AppResult, refs []verdict.Ref, kind string) error {
			if session == nil {
				return nil
			}
			return session.Answer(apps, refs, kind)
		}
		in.AcceptUpdates = func(apps []clients.AppResult, refs []verdict.Ref) error {
			if session == nil {
				return nil
			}
			return session.AcceptUpdates(apps, refs)
		}
		in.NotSaved = func() error {
			if session == nil {
				return nil
			}
			return session.NotSaved()
		}
		in.Save = func(s store.Settings) error { return store.SaveSettings(e, s) }
		in.Write = writeui.New(e)
		in.Check = checkForTUI(e)
		in.Remember = rememberForTUI(e)
		in.Lookup = lookupInstalled(e)
		in.Rejudge = func(apps []clients.AppResult) {
			if session != nil {
				session.Judge(apps)
			}
		}
		in.Acknowledge = func(apps []clients.AppResult, before map[string]map[string]string) {
			if session != nil {
				_ = session.Acknowledge(apps, before)
			}
		}
		in.View = store.LoadView(e)
		in.SaveView = func(v store.View) error { return store.SaveView(e, v) }
		if e.IsWSL() {
			in.Notes = []tui.Words{tui.Text(i18n.ListNoteWSL)}
		}
	}
	return in
}

func terminalEnviron(e *env.Env) []string {
	var out []string
	for _, k := range terminalVars {
		if v, ok := e.LookupEnv(k); ok {
			out = append(out, k+"="+v)
		}
	}
	return out
}

// colourAllowed is false under NO_COLOR (no-color.org: any non-empty value) and on a dumb
// terminal.
func colourAllowed(e *env.Env) bool {
	return e.Getenv("NO_COLOR") == "" && e.Getenv("TERM") != "dumb"
}

// terminalConsole asks whether a terminal program draws the console; tests replace it.
var terminalConsole = env.TerminalConsole

// asciiOnly picks the ASCII drawing: asked for with PURRMIT_ASCII=1, or guessed for the old
// Windows console (no Windows Terminal by its variable or by its window, no ConEmu, no TERM). The guess is best effort and not
// verified on a real legacy console.
func asciiOnly(e *env.Env) bool {
	if e.Getenv("PURRMIT_ASCII") == "1" {
		return true
	}
	return e.OS == "windows" && !terminalConsole() && e.Getenv("WT_SESSION") == "" && e.Getenv("TERM_PROGRAM") == "" &&
		e.Getenv("ConEmuANSI") == "" && e.Getenv("TERM") == ""
}
