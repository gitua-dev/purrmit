package checks

import (
	"sort"
	"strings"

	"github.com/gitua-dev/purrmit/internal/hosts"
	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
)

// Hooks, app switches that disable confirmations, leftover approvals and synced plugins
// can all be worth a look. These are findings, so lists, cards, JSON and the corpus gate
// treat them the same way as other findings.
const (
	// RunsOnEveryAction: a hook started on every action of the agent.
	RunsOnEveryAction = "runs-on-every-action"
	// AllowWithoutServer: a rule that allows the tools of a server configured nowhere.
	AllowWithoutServer = "allow-without-server"
	// SyncedRemote: a plugin that came from the account and connects services on the internet.
	SyncedRemote = "synced-remote"
	// HooksNotRead: a plugin has hooks purrmit did not read, so it cannot say what they do. A
	// fact, not a guess: a green plugin would otherwise hide a hook that runs on every action.
	HooksNotRead = "hooks-not-read"
	// HookSendsOnline: an HTTP hook posts agent activity outside the user's computer or network.
	HookSendsOnline = "hook-sends-online"
	// HookNotRead: purrmit could not determine what a handler in the app's own settings does,
	// for example because the type is unknown or a field is missing. Plugin handlers are covered
	// by HooksNotRead instead.
	HookNotRead = "hook-not-read"
	// LaunchNotRead: a wrapper gives the command it starts as a string purrmit does not resolve
	// (`env -S` with escapes or variables, or over its limits), so the program it starts is
	// unknown.
	LaunchNotRead = "launch-not-read"
)

// Params of the new reasons.
const (
	ParamServer = "server" // allow-without-server: the server's name
	ParamCount  = "count"  // synced-remote: how many remote services
)

// checkHTTPHook reports an HTTP hook whose address is not known to be the user's own: the app
// posts each event to it, as JSON with what the agent does (the tool, its input: commands, file
// paths and contents). An address built from variables is not known to be local either.
func checkHTTPHook(ext *model.Extension, out *[]model.Finding) {
	if ext.Remote == nil {
		return
	}
	host := ext.Remote.Authority()
	if hosts.Local(host) {
		return
	}
	if host == "" {
		// Discovery reads no HTTP hook without an address (otherHook); kept so a text never has
		// a hole.
		host = "?"
	}
	*out = append(*out, model.Finding{ID: HookSendsOnline, Outcome: model.OutcomeWorthALook, Params: map[string]string{ParamHost: host}})
}

// toolEvents are the events an app fires around every tool call of the agent. The names are the
// same in Claude Code, Codex and Antigravity (their hook files, read 2026-12-04); Cursor writes
// them with a small letter and Gemini CLI has its own (read 2026-12-30).
var toolEvents = map[string]bool{
	"PreToolUse": true, "PostToolUse": true,
	"preToolUse": true, "postToolUse": true,
	"BeforeTool": true, "AfterTool": true,
}

// EveryAction reports whether a hook fires on every action of the agent: an event around tool
// calls whose matcher is absent or matches everything.
func EveryAction(events []model.HookEvent) bool {
	for _, ev := range events {
		if !toolEvents[ev.Name] {
			continue
		}
		switch strings.TrimSpace(ev.Matcher) {
		case "", "*", ".*":
			return true
		}
	}
	return false
}

// checkHook runs the checks of a launch on every command line of a hook (each event may start
// the program with its own arguments, or be another command altogether when the program is a
// name on PATH) and adds the reason for a hook that sees every action. A handler's command is a
// line for a shell, so it is read twice: as text, for what its commands do together (a download
// piped into a shell), and command by command as a program with its arguments and variables
// (launch.HookLaunches), which is the shape the checks of a launch and of its values expect. A
// finding that repeats over the events is reported once.
func checkHook(ext *model.Extension, ctx Context, out *[]model.Finding) {
	buffered, flush := explained(func(id string, outcome model.Outcome, evidence string, params map[string]string) {
		*out = append(*out, model.Finding{ID: id, Outcome: outcome, Evidence: evidence, Params: params})
	})
	defer flush()
	add := uniqueLaunchFindings(buffered)
	lines := map[string]bool{}
	for _, ev := range ext.Events {
		line := ev.Command + "\x00" + strings.Join(ev.Args, "\x00")
		if lines[line] {
			continue
		}
		lines[line] = true
		if ev.Concealed {
			// Unquoted for the reason given in checkLaunch.
			add(HiddenChars, model.OutcomeWorthALook, "", nil)
		}
		checkLine(ev.Command, ev.Args, false, ev.Command, add)
		commands, read := launch.CheckedCommands(ev.Command, ev.Args, nil)
		if !read {
			add(LaunchNotRead, model.OutcomeWorthALook, "", nil)
		}
		for _, l := range commands {
			one := *ext
			if ext.Launch != nil {
				l.Env = append(l.Env, ext.Launch.Env...)
				l.EnvAll = ext.Launch.EnvAll
			}
			one.Launch = &l
			checkLaunchDepth(&one, ctx, add, 0)
			checkSecrets(&one, ctx, add)
		}
	}
	if EveryAction(ext.Events) {
		// A fact about how much a hook sees, not a sign of harm: what it runs is judged by the
		// other checks, and a hook that appears after the first run is new.
		*out = append(*out, model.Finding{ID: RunsOnEveryAction, Outcome: model.OutcomeNote})
	}
}

// A nested command can be seen both in the outer line and as a launch.
func uniqueLaunchFindings(add adder) adder {
	seen := map[string]bool{}
	return func(id string, outcome model.Outcome, evidence string, params map[string]string) {
		names := make([]string, 0, len(params))
		for name := range params {
			names = append(names, name)
		}
		sort.Strings(names)
		k := id + "\x00" + evidence
		for _, name := range names {
			k += "\x00" + name + "=" + params[name]
		}
		if seen[k] {
			return
		}
		seen[k] = true
		add(id, outcome, evidence, params)
	}
}
