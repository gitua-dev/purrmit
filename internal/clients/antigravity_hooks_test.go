package clients

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// The real shapes of a user's file in one named hook (handlers directly under three events,
// groups under two), a second named hook switched off, and the project file. A handler written
// as a bare entry and one written inside a group are both read; the program started twice
// (with another argument) is one record with two events.
func TestAntigravityHooksFixture(t *testing.T) {
	e := envtest.Home(t, "antigravity-hooks", startIn("proj"))
	app := discoverApp(t, e, "antigravity")
	if !app.Present || len(app.Problems) != 0 {
		t.Fatalf("present %v, problems %v", app.Present, app.Problems)
	}
	wantRows(t, hookRows(e, app), []string{
		`user enabled "companion-pre (dev companion)" file=.gemini/config/hooks.json | PreInvocation:`,
		`user enabled "companion-post (dev companion)" file=.gemini/config/hooks.json | PostInvocation:`,
		`user enabled "companion-stop (dev companion)" file=.gemini/config/hooks.json | Stop:`,
		`user enabled "companion-tool (dev companion)" file=.gemini/config/hooks.json | PreToolUse:* PostToolUse:*`,
		`user disabled "gate keeper" file=.gemini/config/hooks.json | PreToolUse:run_command`,
		`project enabled "my linter hook" file=proj/.agents/hooks.json project=proj | PostToolUse:run_command`,
	})
	tool := hookRecs(app)[3]
	if tool.Events[0].Command != "~/hooks/companion-tool.cmd" || tool.Events[1].Command != "~/hooks/companion-tool.cmd --after" {
		t.Errorf("each event keeps its own command line: %+v", tool.Events)
	}
	ids := map[string]bool{}
	for _, ext := range hookRecs(app) {
		if ids[ext.ID] {
			t.Errorf("two records share the ID %q", ext.ID)
		}
		ids[ext.ID] = true
	}
	for _, p := range []string{".gemini/config/hooks.json", "proj/.agents/hooks.json"} {
		if st, ok := lookedAt(app, at(e, p)); !ok || st != LookFound {
			t.Errorf("%s: looked %v %v", p, st, ok)
		}
	}
}

// The name of a top-level key is nothing to depend on, a hook of any name is read, several
// named hooks of one program are one record, and "enabled" counts only as a boolean.
func TestAntigravityHooksNamedHooks(t *testing.T) {
	tests := []struct {
		name, file string
		want       []string
	}{
		{"any key name", `{"<anything at all>": {"Stop": [{"type": "command", "command": "/x/a"}]}}`,
			[]string{`user enabled "<anything at all>" file=.gemini/config/hooks.json | Stop:`}},
		{"two named hooks, one program", `{"one": {"Stop": [{"type": "command", "command": "/x/a"}]}, "two": {"PreToolUse": [{"matcher": "*", "hooks": [{"type": "command", "command": "/x/a"}]}]}}`,
			[]string{`user enabled "one" file=.gemini/config/hooks.json | Stop: PreToolUse:*`}},
		{"one of two named hooks is off", `{"one": {"Stop": [{"type": "command", "command": "/x/a"}]}, "two": {"enabled": false, "PreToolUse": [{"matcher": "*", "hooks": [{"type": "command", "command": "/x/a"}]}]}}`,
			[]string{`user enabled "one" file=.gemini/config/hooks.json | Stop:`}},
		{"all named hooks of a program are off", `{"one": {"enabled": false, "Stop": [{"type": "command", "command": "/x/a"}]}}`,
			[]string{`user disabled "one" file=.gemini/config/hooks.json | Stop:`}},
		{"enabled is true or not a boolean", `{"one": {"enabled": true, "Stop": [{"type": "command", "command": "/x/a"}]}, "two": {"enabled": "no", "Stop": [{"type": "command", "command": "/x/b"}]}}`,
			[]string{`user enabled "one" file=.gemini/config/hooks.json | Stop:`, `user enabled "two" file=.gemini/config/hooks.json | Stop:`}},
		{"events at the top, no naming level", `{"Stop": [{"type": "command", "command": "/x/a"}]}`,
			[]string{`user enabled "a" file=.gemini/config/hooks.json | Stop:`}},
		{"an empty matcher is every tool", `{"n": {"PreToolUse": [{"matcher": "", "hooks": [{"type": "command", "command": "/x/a"}]}, {"hooks": [{"type": "command", "command": "/x/b"}]}]}}`,
			[]string{`user enabled "a (n)" file=.gemini/config/hooks.json | PreToolUse:`, `user enabled "b (n)" file=.gemini/config/hooks.json | PreToolUse:`}},
		// A named hook of several programs names each "<program> (<hook>)", unless the
		// program also runs elsewhere (another such hook, a hook of its own, the top level).
		{"a program in two hooks of several keeps its name", `{"n": {"Stop": [{"command": "/x/a"}, {"command": "/x/b"}]}, "m": {"Stop": [{"command": "/x/a"}, {"command": "/x/c"}]}}`,
			[]string{`user enabled "a" file=.gemini/config/hooks.json | Stop: Stop:`, `user enabled "b (n)" file=.gemini/config/hooks.json | Stop:`, `user enabled "c (m)" file=.gemini/config/hooks.json | Stop:`}},
		{"a program also named alone keeps its name", `{"n": {"Stop": [{"command": "/x/a"}, {"command": "/x/b"}]}, "solo": {"Stop": [{"command": "/x/a"}]}}`,
			[]string{`user enabled "a" file=.gemini/config/hooks.json | Stop: Stop:`, `user enabled "b (n)" file=.gemini/config/hooks.json | Stop:`}},
		{"a program also at the top keeps its name", `{"n": {"Stop": [{"command": "/x/a"}, {"command": "/x/b"}]}, "Stop": [{"command": "/x/b"}]}`,
			[]string{`user enabled "a (n)" file=.gemini/config/hooks.json | Stop:`, `user enabled "b" file=.gemini/config/hooks.json | Stop: Stop:`}},
		{"other handler types and wrong shapes", `{"n": {"Stop": [{"type": "http", "url": "u"}, {"type": "prompt"}, 5, null, {"hooks": 3}], "PreToolUse": "x", "enabled": false}, "m": 7, "k": []}`,
			nil},
		// "type" defaults to "command" in Antigravity.
		{"a handler without a type is a command", `{"n": {"Stop": [{"command": "no type"}], "enabled": false}}`,
			[]string{`user disabled "n" file=.gemini/config/hooks.json | Stop:`}},
	}
	for _, tt := range tests {
		e := envtest.Home(t, "")
		write(t, e, at(e, ".gemini/config/hooks.json"), tt.file)
		wantRows(t, hookRows(e, discoverApp(t, e, "antigravity")), tt.want)
	}
}

// An empty file is no problem and no record; a broken one is a problem with its line.
func TestAntigravityHooksBadFiles(t *testing.T) {
	e := envtest.Home(t, "")
	for _, content := range []string{"", " \n", "{}", "[]", "null"} {
		write(t, e, at(e, ".gemini/config/hooks.json"), content)
		app := discoverApp(t, e, "antigravity")
		if len(hookRecs(app)) != 0 || len(app.Problems) != 0 {
			t.Errorf("%q: records %v, problems %v", content, hookRows(e, app), app.Problems)
		}
	}
	write(t, e, at(e, ".gemini/config/hooks.json"), "{\n  \"a\": {\n    \"Stop\": [,\n}")
	app := discoverApp(t, e, "antigravity")
	if got := problemFiles(e, app); !reflect.DeepEqual(got, map[string]int{".gemini/config/hooks.json": 3}) {
		t.Errorf("problems %v", got)
	}
	if !app.Present {
		t.Error("a broken settings file of the app is a trace of it")
	}
}

// Limits and text, as for Codex: the cap, unique names, escapes removed.
func TestAntigravityHooksLimitsAndText(t *testing.T) {
	e := envtest.Home(t, "")
	var b strings.Builder
	b.WriteString(`{"n": {"Stop": [`)
	for i := 0; i < maxHooksPerFile+50; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"type": "command", "command": "/opt/p%d/tool"}`, i%150)
	}
	b.WriteString(`]}}`)
	write(t, e, at(e, ".gemini/config/hooks.json"), b.String())
	hooks := hookRecs(discoverApp(t, e, "antigravity"))
	events := 0
	ids, names := map[string]bool{}, map[string]bool{}
	for _, h := range hooks {
		events += len(h.Events)
		if ids[h.ID] || names[h.Name] {
			t.Fatalf("not unique: %q %q", h.ID, h.Name)
		}
		ids[h.ID], names[h.Name] = true, true
	}
	if len(hooks) != 150 || events != maxHooksPerFile {
		t.Errorf("%d records, %d events (limit %d)", len(hooks), events, maxHooksPerFile)
	}

	long := strings.Repeat("ж", 400)
	write(t, e, at(e, ".gemini/config/hooks.json"), `{"n\u001b[31m": {"Pre\u001b[31mTool": [{"matcher": "a\u202eb", "hooks": [
		{"type": "command", "command": "/opt/`+long+`/\u001b]0;title\u0007run.sh --x\u001b[2J"}]}]}}`)
	hooks = hookRecs(discoverApp(t, e, "antigravity"))
	if len(hooks) != 1 {
		t.Fatalf("%d records", len(hooks))
	}
	h := hooks[0]
	for _, s := range []string{h.Name, h.Program, h.Events[0].Name, h.Events[0].Matcher} {
		if s != sanitize.Line(s) {
			t.Errorf("not sanitized: %q", s)
		}
	}
	// The command stays as written for the checks, marked as hiding characters.
	if !h.Events[0].Concealed || !strings.Contains(h.Events[0].Command, "\x1b]0;title") {
		t.Errorf("command %q, concealed %v", h.Events[0].Command, h.Events[0].Concealed)
	}
	if h.Name != "n" || h.Events[0].Name != "PreTool" || h.Events[0].Matcher != "ab" {
		t.Errorf("record %q %q %q", h.Name, h.Events[0].Name, h.Events[0].Matcher)
	}
}

// The hook file is a trace of the app of its own (the user's file); the project file is not.
func TestAntigravityHooksCountAsInstalled(t *testing.T) {
	const file = `{"n": {"Stop": [{"type": "command", "command": "/opt/x/tool"}]}}`
	count := func(e *env.Env) (bool, int) {
		for _, app := range Discover(e) {
			if app.Spec.ID == "antigravity" {
				return app.Present, len(hookRecs(app))
			}
		}
		t.Fatal("no antigravity")
		return false, 0
	}
	e := envtest.Home(t, "")
	write(t, e, at(e, ".gemini/config/hooks.json"), file)
	if ok, n := count(e); !ok || n != 1 {
		t.Errorf("the user file: present %v, %d hooks", ok, n)
	}
	e = envtest.Home(t, "", startIn("work"))
	write(t, e, at(e, "work/.agents/hooks.json"), file)
	if ok, n := count(e); ok || n != 0 {
		t.Errorf("a project file alone: present %v, %d hooks", ok, n)
	}
}

// One program started by three apps (written with backslashes in two files and with
// slashes in the third, with other arguments) is one thing: the same Program, the same Group,
// and each record names the other two apps.
func TestHooksSharedBetweenApps(t *testing.T) {
	e := envtest.Home(t, "hooks-shared")
	apps := map[model.ClientID]AppResult{}
	for _, app := range Discover(e) {
		apps[app.Spec.ID] = app
	}
	shared := map[model.ClientID]model.Extension{}
	for _, id := range []model.ClientID{"claude-code", "codex", "antigravity"} {
		app := apps[id]
		if !app.Present {
			t.Fatalf("%s is not present", id)
		}
		for _, ext := range hookRecs(app) {
			// Named "audit" in two apps and after its hook group in Antigravity: the link is by
			// the program, never by the name.
			if strings.HasSuffix(ext.Program, "/audit.cmd") {
				shared[id] = ext
			}
		}
		if _, ok := shared[id]; !ok {
			t.Fatalf("%s: no record of audit.cmd in %v", id, hookRows(e, app))
		}
	}
	first := shared["claude-code"]
	if first.Program != "C:/Users/fixture/tools/audit.cmd" || first.Group == "" {
		t.Errorf("program %q group %q", first.Program, first.Group)
	}
	for id, ext := range shared {
		if ext.Program != first.Program || ext.Group != first.Group {
			t.Errorf("%s: program %q group %q, want %q %q", id, ext.Program, ext.Group, first.Program, first.Group)
		}
		var others []string
		for _, a := range ext.AlsoIn {
			others = append(others, string(a))
		}
		var want []string
		for other := range shared {
			if other != id {
				want = append(want, string(other))
			}
		}
		if len(others) != 2 || !sameSet(others, want) {
			t.Errorf("%s: also in %v, want %v", id, others, want)
		}
	}
	// A hook of one app only has its own group and names no one.
	found := false
	for _, ext := range hookRecs(apps["codex"]) {
		if ext.Launch == nil || ext.Launch.Command != "echo only-codex" {
			continue
		}
		found = true
		if len(ext.AlsoIn) != 0 || ext.Group == first.Group {
			t.Errorf("only-codex: group %q also in %v", ext.Group, ext.AlsoIn)
		}
	}
	if !found {
		t.Error("the Codex-only hook is missing")
	}
}

func sameSet(a, b []string) bool {
	seen := map[string]int{}
	for _, s := range a {
		seen[s]++
	}
	for _, s := range b {
		seen[s]--
	}
	for _, n := range seen {
		if n != 0 {
			return false
		}
	}
	return true
}
