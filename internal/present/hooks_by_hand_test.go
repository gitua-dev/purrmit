package present

import (
	"reflect"
	"testing"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
)

func TestHowOffHook(t *testing.T) {
	e := envtest.Home(t, "empty")
	ev := func(label, command string) model.HookEvent {
		return model.HookEvent{Name: "x", Label: label, Command: command}
	}
	hook := func(scope model.Scope, file string, events ...model.HookEvent) model.Extension {
		return model.Extension{Kind: model.KindHook, Scope: scope, File: file, Events: events}
	}
	user := e.Home + "/.gemini/settings.json"
	const (
		inFolder = "In Gemini CLI, type /hooks disable audit. This turns the hook off only in the folder where you started Gemini CLI."
		all      = "To turn it off everywhere, add audit to the list hooksConfig.disabled in ~/.gemini/settings.json."
	)
	off := hook(model.ScopeUser, user, ev("audit", "/x/a"))
	off.State = model.StateDisabled
	part := hook(model.ScopeUser, user, ev("audit", "/x/a"))
	part.Parent = "p"
	for _, tt := range []struct {
		name string
		id   model.ClientID
		app  string
		ext  model.Extension
		want []string
	}{
		{"Cursor", "cursor", "Cursor", hook(model.ScopeUser, e.Home+"/.cursor/hooks.json", ev("", "/x/a")),
			[]string{"Remove this hook from the file ~/.cursor/hooks.json. Cursor describes no switch for a single hook."}},
		{"a name", "gemini-cli", "Gemini CLI", hook(model.ScopeUser, user, ev("audit", "/x/a"), ev("audit", "/x/a --after")), []string{inFolder, all}},
		{"a project's hook", "gemini-cli", "Gemini CLI", hook(model.ScopeProject, "/p/.gemini/settings.json", ev("audit", "/x/a")), []string{inFolder}},
		{"set for the computer", "gemini-cli", "Gemini CLI", hook(model.ScopeManaged, "/etc/gemini-cli/settings.json", ev("audit", "/x/a")), []string{inFolder, all}},
		{"no name", "gemini-cli", "Gemini CLI", hook(model.ScopeUser, user, ev("", "/x/a")),
			[]string{"The hook has no name, so add its command to the list hooksConfig.disabled in ~/.gemini/settings.json."}},
		{"two names", "gemini-cli", "Gemini CLI", hook(model.ScopeUser, user, ev("format", "/x/a f"), ev("lint", "/x/a l")),
			[]string{"To turn it off everywhere, add format, lint to the list hooksConfig.disabled in ~/.gemini/settings.json."}},
		{"a name and a command", "gemini-cli", "Gemini CLI", hook(model.ScopeUser, user, ev("format", "/x/a f"), ev("", "/x/a l")),
			[]string{"To turn it off everywhere, add format, /x/a l to the list hooksConfig.disabled in ~/.gemini/settings.json."}},
		{"off already", "gemini-cli", "Gemini CLI", off, nil},
		{"a part of a plugin", "gemini-cli", "Gemini CLI", part, nil},
		{"another app", "antigravity", "Antigravity", hook(model.ScopeUser, "/x", ev("", "/x/a")), nil},
		{"no hook", "cursor", "Cursor", model.Extension{Kind: model.KindSkill}, nil},
	} {
		app := &clients.AppResult{Spec: clients.Spec{ID: tt.id, Name: tt.app}}
		if got := HowOffHook(en, e, app, &tt.ext); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s:\ngot  %q\nwant %q", tt.name, got, tt.want)
		}
	}
}

// Every event the two apps document has words, in place of its own name, in both languages.
func TestEventsOfCursorAndGeminiHaveWords(t *testing.T) {
	for _, name := range []string{
		"sessionStart", "sessionEnd", "preToolUse", "postToolUse", "postToolUseFailure", "subagentStart", "subagentStop",
		"beforeShellExecution", "afterShellExecution", "beforeMCPExecution", "afterMCPExecution", "beforeReadFile",
		"afterFileEdit", "beforeSubmitPrompt", "preCompact", "stop", "afterAgentResponse", "afterAgentThought",
		"beforeTabFileRead", "afterTabFileEdit", "workspaceOpen",
		"BeforeTool", "AfterTool", "BeforeAgent", "AfterAgent", "Notification", "SessionStart", "SessionEnd",
		"PreCompress", "BeforeModel", "AfterModel", "BeforeToolSelection",
	} {
		for _, loc := range []i18n.Loc{uk, en} {
			if got := EventWord(loc, model.HookEvent{Name: name}); got == name || got == "" {
				t.Errorf("%s: %q", name, got)
			}
		}
	}
}
