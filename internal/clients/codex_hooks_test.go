package clients

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// hookRecs lists the hook records of an app result.
func hookRecs(app AppResult) []model.Extension {
	var out []model.Extension
	for _, ext := range app.Extensions {
		if ext.Kind == model.KindHook {
			out = append(out, ext)
		}
	}
	return out
}

// hookRows describes hook records: scope, state, name, file, then the events with matchers.
func hookRows(e *env.Env, app AppResult) []string {
	var out []string
	for _, ext := range hookRecs(app) {
		project := ""
		if ext.Project != "" {
			project = " project=" + rel(e, ext.Project)
		}
		out = append(out, fmt.Sprintf("%s %s %q file=%s%s | %s", ext.Scope.Code(), ext.State.Code(), ext.Name, rel(e, ext.File), project, hookEvents(ext)))
	}
	return out
}

func wantRows(t *testing.T, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("hook records differ.\ngot:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

// codexHomeWith copies the codex-hooks fixture and replaces its config.toml by cfg, with every
// hook of hooks.json reviewed.
func codexHomeWith(t *testing.T, cfg string, opts ...envtest.Option) *env.Env {
	t.Helper()
	e := envtest.Home(t, "codex-hooks", opts...)
	write(t, e, at(e, ".codex/config.toml"), cfg)
	trustCodexHooks(t, e, at(e, ".codex/config.toml"), at(e, ".codex/hooks.json"))
	return e
}

// trustCodexHooks leaves the user's config.toml (cfg) as it is on a machine whose user reviewed
// the hooks in Codex: a [hooks.state] entry with a trusted_hash for every handler of the given
// hook sources (a hooks.json, or a config.toml with an inline table) that has no entry there.
func trustCodexHooks(t *testing.T, e *env.Env, cfg string, sources ...string) {
	t.Helper()
	have := map[hookStateKey]bool{}
	text := ""
	if data, err := os.ReadFile(cfg); err == nil {
		text = string(data)
		if doc, err := formats.Parse(data, formats.TOML); err == nil {
			doc.Root.Path("hooks", "state").Each(func(key string, _ *formats.Node) {
				if k, ok := parseHookStateKey(e.OS, key); ok {
					have[k] = true
				}
			})
		}
	}
	var b strings.Builder
	for _, src := range sources {
		data, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		format := formats.JSON
		if strings.HasSuffix(src, ".toml") {
			format = formats.TOML
		}
		doc, err := formats.Parse(data, format)
		if err != nil {
			continue
		}
		doc.Root.Get("hooks").Each(func(event string, groups *formats.Node) {
			if groups.Kind != formats.Array {
				return
			}
			for gi, group := range groups.Items {
				list := group.Get("hooks")
				if list == nil {
					continue
				}
				for hi := range list.Items {
					k := hookStateKey{file: normalizeProjectPath(e.OS, src), event: eventLabel(event), group: gi, handler: hi}
					if !have[k] {
						fmt.Fprintf(&b, "\n[hooks.state.'%s:%s:%d:%d']\ntrusted_hash = \"sha256:%064d\"\n", filepath.ToSlash(src), event, gi, hi, 0)
					}
				}
			}
		})
	}
	write(t, e, cfg, text+"\n"+b.String())
}

const (
	notesSyncEvents = "SessionStart: PreToolUse: Stop:"
	guardianEvents  = "SessionStart:* PreToolUse:* PostToolUse:*"
)

// The shapes of a real machine (two programs, one on many events with a per-event
// --event argument inside a `cmd /d /s /c ""..." ..."` line), the inline [hooks] table, handler
// a tool handler listed by its tool, prompt and agent handlers (which Codex skips) left out.
func TestCodexHooksFixture(t *testing.T) {
	e := envtest.Home(t, "codex-hooks")
	app := discoverApp(t, e, "codex")
	if !app.Present || len(app.Problems) != 0 {
		t.Fatalf("present %v, problems %v", app.Present, app.Problems)
	}
	wantRows(t, hookRows(e, app), []string{
		`user enabled "notes-sync" file=.codex/hooks.json | ` + notesSyncEvents,
		`user enabled "guardian" file=.codex/hooks.json | ` + guardianEvents,
		`user enabled "bash-audit" file=.codex/hooks.json | PreToolUse:Bash`,
		`user enabled "log_prompt" file=.codex/hooks.json | UserPromptSubmit:`,
		`user enabled "Stop" file=.codex/config.toml | Stop:*`,
	})
	guardian := hookRecs(app)[1]
	for i, ev := range guardian.Events {
		want := fmt.Sprintf(`--event "%s"`, ev.Name)
		if !strings.Contains(ev.Command, want) || !strings.HasPrefix(ev.Command, `cmd /d /s /c`) {
			t.Errorf("guardian event %d: command %q lacks its own %s", i, ev.Command, want)
		}
	}
	if guardian.Launch == nil || guardian.Launch.Command != guardian.Events[0].Command {
		t.Errorf("launch %+v is not the first handler", guardian.Launch)
	}
	if guardian.Program != "%APPDATA%/vendor/guardian/bin/1.0.23/guardian.cmd" {
		t.Errorf("program %q", guardian.Program)
	}
	ids := map[string]bool{}
	names := map[string]bool{}
	for _, ext := range hookRecs(app) {
		if ids[ext.ID] || names[ext.Name] {
			t.Errorf("not unique: %q %q", ext.ID, ext.Name)
		}
		ids[ext.ID], names[ext.Name] = true, true
	}
	// Both files went through ReadDoc, so `doctor` lists them.
	for _, p := range []string{".codex/hooks.json", ".codex/config.toml"} {
		if st, ok := lookedAt(app, at(e, p)); !ok || st != LookFound {
			t.Errorf("%s: looked %v %v", p, st, ok)
		}
	}
	n := 0
	for _, l := range app.Looked {
		if l.Path == at(e, ".codex/config.toml") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("config.toml looked at %d times", n)
	}
}

// [features] hooks: on by default, off with false (also through the deprecated alias), and a
// disabled hook is still listed with all its events.
func TestCodexHooksFeatureSwitch(t *testing.T) {
	tests := []struct {
		name, cfg, state string
	}{
		{"no config at all", "", "enabled"},
		{"no features table", "[mcp_servers.a]\ncommand = \"x\"\n", "enabled"},
		{"hooks = true", "[features]\nhooks = true\n", "enabled"},
		{"hooks = false", "[features]\nhooks = false\n", "disabled"},
		{"alias codex_hooks = false", "[features]\ncodex_hooks = false\n", "disabled"},
		{"hooks wins over the alias", "[features]\nhooks = true\ncodex_hooks = false\n", "enabled"},
		{"a value that is not a boolean is no switch", "[features]\nhooks = \"false\"\n", "enabled"},
	}
	for _, tt := range tests {
		e := codexHomeWith(t, tt.cfg)
		app := discoverApp(t, e, "codex")
		hooks := hookRecs(app)
		if len(hooks) != 4 {
			t.Errorf("%s: %d hook records, want 4", tt.name, len(hooks))
			continue
		}
		for _, h := range hooks {
			if h.State.Code() != tt.state {
				t.Errorf("%s: %s is %s, want %s", tt.name, h.Name, h.State.Code(), tt.state)
			}
		}
		if got := hookEvents(hooks[0]); got != notesSyncEvents {
			t.Errorf("%s: events %q", tt.name, got)
		}
	}
}

// [hooks.state."<file>:<event>:<group>:<handler>"] enabled = false turns one handler off; a
// program with every handler off is listed as disabled, with all its events.
func TestCodexHooksState(t *testing.T) {
	key := func(e *env.Env, event string, g, h int) string {
		return fmt.Sprintf(`[hooks.state."%s:%s:%d:%d"]`+"\nenabled = false\n", filepath.ToSlash(at(e, ".codex/hooks.json")), event, g, h)
	}
	tests := []struct {
		name  string
		build func(e *env.Env) string
		want  []string
	}{
		{"nothing switched off", func(e *env.Env) string {
			return `[hooks.state."` + filepath.ToSlash(at(e, ".codex/hooks.json")) + `:pre_tool_use:1:0"]` + "\nenabled = true\ntrusted_hash = \"sha256:abc\"\n"
		}, []string{
			`user enabled "notes-sync" file=.codex/hooks.json | ` + notesSyncEvents,
			`user enabled "guardian" file=.codex/hooks.json | ` + guardianEvents,
			`user enabled "bash-audit" file=.codex/hooks.json | PreToolUse:Bash`,
			`user enabled "log_prompt" file=.codex/hooks.json | UserPromptSubmit:`,
		}},
		{"one handler of a program", func(e *env.Env) string { return key(e, "post_tool_use", 0, 0) }, []string{
			`user enabled "notes-sync" file=.codex/hooks.json | ` + notesSyncEvents,
			`user enabled "guardian" file=.codex/hooks.json | SessionStart:* PreToolUse:*`,
			`user enabled "bash-audit" file=.codex/hooks.json | PreToolUse:Bash`,
			`user enabled "log_prompt" file=.codex/hooks.json | UserPromptSubmit:`,
		}},
		{"every handler of a program", func(e *env.Env) string {
			return key(e, "session_start", 1, 0) + key(e, "pre_tool_use", 1, 0) + key(e, "post_tool_use", 0, 0)
		}, []string{
			`user enabled "notes-sync" file=.codex/hooks.json | ` + notesSyncEvents,
			`user disabled "guardian" file=.codex/hooks.json | ` + guardianEvents,
			`user enabled "bash-audit" file=.codex/hooks.json | PreToolUse:Bash`,
			`user enabled "log_prompt" file=.codex/hooks.json | UserPromptSubmit:`,
		}},
		{"the event spelled as in the file", func(e *env.Env) string { return key(e, "PreToolUse", 2, 0) }, []string{
			`user enabled "notes-sync" file=.codex/hooks.json | ` + notesSyncEvents,
			`user enabled "guardian" file=.codex/hooks.json | ` + guardianEvents,
			`user disabled "bash-audit" file=.codex/hooks.json | PreToolUse:Bash`,
			`user enabled "log_prompt" file=.codex/hooks.json | UserPromptSubmit:`,
		}},
		{"an entry for another file, a bad index, a key that is no hook", func(e *env.Env) string {
			return `[hooks.state."/elsewhere/hooks.json:pre_tool_use:2:0"]` + "\nenabled = false\n" +
				key(e, "pre_tool_use", 9, 0) + `[hooks.state."nonsense"]` + "\nenabled = false\n" +
				`[hooks.state."` + filepath.ToSlash(at(e, ".codex/hooks.json")) + `:pre_tool_use:x:0"]` + "\nenabled = false\n"
		}, []string{
			`user enabled "notes-sync" file=.codex/hooks.json | ` + notesSyncEvents,
			`user enabled "guardian" file=.codex/hooks.json | ` + guardianEvents,
			`user enabled "bash-audit" file=.codex/hooks.json | PreToolUse:Bash`,
			`user enabled "log_prompt" file=.codex/hooks.json | UserPromptSubmit:`,
		}},
	}
	for _, tt := range tests {
		e := envtest.Home(t, "codex-hooks")
		write(t, e, at(e, ".codex/config.toml"), "[features]\nhooks = true\n\n"+tt.build(e))
		trustCodexHooks(t, e, at(e, ".codex/config.toml"), at(e, ".codex/hooks.json"))
		wantRows(t, hookRows(e, discoverApp(t, e, "codex")), tt.want)
	}

	// Windows spells the same file in another case and with backslashes.
	e := envtest.Home(t, "codex-hooks", envtest.OS("windows"))
	spelled := strings.ToUpper(strings.ReplaceAll(filepath.ToSlash(at(e, ".codex/hooks.json")), "/", `\\`))
	write(t, e, at(e, ".codex/config.toml"), `[hooks.state."`+spelled+`:pre_tool_use:2:0"]`+"\nenabled = false\n")
	trustCodexHooks(t, e, at(e, ".codex/config.toml"), at(e, ".codex/hooks.json"))
	hooks := hookRecs(discoverApp(t, e, "codex"))
	if len(hooks) < 3 || hooks[2].Name != "bash-audit" || hooks[2].State != model.StateDisabled {
		t.Errorf("windows spelling of the key not honoured: %+v", hookRows(e, discoverApp(t, e, "codex")))
	}
}

// A hook the user never reviewed in Codex does not run (six hooks without
// an entry were listed as on). It waits for approval; a program with some handlers reviewed is
// on with those; "enabled = false" still means off; a managed hook needs no review.
func TestCodexHooksWaitForReview(t *testing.T) {
	file := func(e *env.Env) string { return filepath.ToSlash(at(e, ".codex/hooks.json")) }
	trusted := func(e *env.Env, event string, g, h int, more string) string {
		return fmt.Sprintf("[hooks.state.'%s:%s:%d:%d']\ntrusted_hash = \"sha256:%064d\"\n%s\n", file(e), event, g, h, 0, more)
	}
	tests := []struct {
		name  string
		build func(e *env.Env) string
		want  []string
	}{
		{"no entry at all", func(*env.Env) string { return "" }, []string{
			`user not-approved "notes-sync" file=.codex/hooks.json | ` + notesSyncEvents,
			`user not-approved "guardian" file=.codex/hooks.json | ` + guardianEvents,
			`user not-approved "bash-audit" file=.codex/hooks.json | PreToolUse:Bash`,
			`user not-approved "log_prompt" file=.codex/hooks.json | UserPromptSubmit:`,
		}},
		{"one program reviewed, as on a real machine", func(e *env.Env) string {
			return trusted(e, "session_start", 0, 0, "enabled = true") + trusted(e, "pre_tool_use", 0, 0, "enabled = true") + trusted(e, "stop", 0, 0, "enabled = true")
		}, []string{
			`user enabled "notes-sync" file=.codex/hooks.json | ` + notesSyncEvents,
			`user not-approved "guardian" file=.codex/hooks.json | ` + guardianEvents,
			`user not-approved "bash-audit" file=.codex/hooks.json | PreToolUse:Bash`,
			`user not-approved "log_prompt" file=.codex/hooks.json | UserPromptSubmit:`,
		}},
		{"some handlers of a program reviewed", func(e *env.Env) string { return trusted(e, "pre_tool_use", 1, 0, "") }, []string{
			`user not-approved "notes-sync" file=.codex/hooks.json | ` + notesSyncEvents,
			`user enabled "guardian" file=.codex/hooks.json | PreToolUse:*`,
			`user not-approved "bash-audit" file=.codex/hooks.json | PreToolUse:Bash`,
			`user not-approved "log_prompt" file=.codex/hooks.json | UserPromptSubmit:`,
		}},
		{"reviewed and then switched off", func(e *env.Env) string { return trusted(e, "pre_tool_use", 2, 0, "enabled = false") }, []string{
			`user not-approved "notes-sync" file=.codex/hooks.json | ` + notesSyncEvents,
			`user not-approved "guardian" file=.codex/hooks.json | ` + guardianEvents,
			`user disabled "bash-audit" file=.codex/hooks.json | PreToolUse:Bash`,
			`user not-approved "log_prompt" file=.codex/hooks.json | UserPromptSubmit:`,
		}},
		{"an empty hash is no review", func(e *env.Env) string {
			return fmt.Sprintf("[hooks.state.'%s:pre_tool_use:2:0']\ntrusted_hash = \"\"\n", file(e))
		}, []string{
			`user not-approved "notes-sync" file=.codex/hooks.json | ` + notesSyncEvents,
			`user not-approved "guardian" file=.codex/hooks.json | ` + guardianEvents,
			`user not-approved "bash-audit" file=.codex/hooks.json | PreToolUse:Bash`,
			`user not-approved "log_prompt" file=.codex/hooks.json | UserPromptSubmit:`,
		}},
		{"hooks switched off altogether", func(*env.Env) string { return "[features]\nhooks = false\n" }, []string{
			`user disabled "notes-sync" file=.codex/hooks.json | ` + notesSyncEvents,
			`user disabled "guardian" file=.codex/hooks.json | ` + guardianEvents,
			`user disabled "bash-audit" file=.codex/hooks.json | PreToolUse:Bash`,
			`user disabled "log_prompt" file=.codex/hooks.json | UserPromptSubmit:`,
		}},
	}
	for _, tt := range tests {
		e := envtest.Home(t, "codex-hooks")
		write(t, e, at(e, ".codex/config.toml"), tt.build(e))
		got := hookRows(e, discoverApp(t, e, "codex"))
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s:\ngot:\n  %s\nwant:\n  %s", tt.name, strings.Join(got, "\n  "), strings.Join(tt.want, "\n  "))
		}
	}

	// The real spelling: each reviewed hook written twice, with "\" and with "/" in the path.
	e := envtest.Home(t, "codex-hooks", envtest.OS("windows"))
	back := strings.ReplaceAll(file(e), "/", `\`)
	cfg := ""
	for _, spelled := range []string{back, file(e)} {
		cfg += fmt.Sprintf("[hooks.state.'%s:pre_tool_use:2:0']\nenabled = true\ntrusted_hash = \"sha256:%064d\"\n", spelled, 0)
	}
	write(t, e, at(e, ".codex/config.toml"), cfg)
	hooks := hookRecs(discoverApp(t, e, "codex"))
	if len(hooks) < 3 || hooks[2].State != model.StateEnabled || hooks[0].State != model.StateNotApproved {
		t.Errorf("windows spelling: %q", hookRows(e, discoverApp(t, e, "codex")))
	}
}

// The windows-only command takes the place of the command on Windows, and only there; the same
// program found there is the program another app starts.
func TestCodexHooksCommandWindows(t *testing.T) {
	const file = `{"hooks": {"Stop": [{"hooks": [
		{"type": "command", "command": "sh ~/tools/unix.sh", "commandWindows": "~/tools/win.cmd"},
		{"type": "command", "command_windows": "~/tools/only-win.cmd"},
		{"type": "command", "command": "~/tools/both.sh", "commandWindows": 5}]}]}}`
	for _, goos := range []string{"linux", "darwin", "windows"} {
		e := envtest.Home(t, "", envtest.OS(goos))
		write(t, e, at(e, ".codex/hooks.json"), file)
		trustCodexHooks(t, e, at(e, ".codex/config.toml"), at(e, ".codex/hooks.json"))
		got := hookRows(e, discoverApp(t, e, "codex"))
		want := []string{`user enabled "unix" file=.codex/hooks.json | Stop:`, `user enabled "both" file=.codex/hooks.json | Stop:`}
		if goos == "windows" {
			want = []string{
				`user enabled "win" file=.codex/hooks.json | Stop:`,
				`user enabled "only-win" file=.codex/hooks.json | Stop:`,
				`user enabled "both" file=.codex/hooks.json | Stop:`,
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %q, want %q", goos, got, want)
		}
	}
}

// Project layers: a project's hooks.json (and the inline table of its config.toml) is read only
// for a trusted project, and then has scope project.
func TestCodexHooksProject(t *testing.T) {
	const hooks = `{"hooks": {"PostToolUse": [{"matcher": "Write|Edit", "hooks": [{"type": "command", "command": "./.codex/fmt.sh"}]}]}}`
	const inline = "[[hooks.Stop]]\n[[hooks.Stop.hooks]]\ntype = \"command\"\ncommand = \"echo project-inline\"\n"
	for _, level := range []string{"trusted", "untrusted"} {
		e := codexTrustedHome(t, same, level)
		write(t, e, at(e, "work/proj/.codex/hooks.json"), hooks)
		write(t, e, at(e, "work/proj/.codex/config.toml"), inline)
		trustCodexHooks(t, e, at(e, ".codex/config.toml"), at(e, "work/proj/.codex/hooks.json"), at(e, "work/proj/.codex/config.toml"))
		app := discoverApp(t, e, "codex")
		got := hookRows(e, app)
		if level == "untrusted" {
			if len(got) != 0 {
				t.Errorf("untrusted: %q", got)
			}
			if _, ok := lookedAt(app, at(e, "work/proj/.codex/hooks.json")); ok {
				t.Error("untrusted: the project hook file was opened")
			}
			continue
		}
		wantRows(t, got, []string{
			`project enabled "fmt" file=work/proj/.codex/hooks.json project=work/proj | PostToolUse:Write|Edit`,
			`project enabled "Stop" file=work/proj/.codex/config.toml project=work/proj | Stop:`,
		})
	}

	// Started in the home itself the project file is the user file: read once, scope user.
	e := envtest.Home(t, "codex-hooks")
	app := discoverApp(t, e, "codex")
	for _, ext := range hookRecs(app) {
		if ext.Scope != model.ScopeUser {
			t.Errorf("%s: scope %s", ext.Name, ext.Scope.Code())
		}
	}
	n := 0
	for _, l := range app.Looked {
		if l.Path == at(e, ".codex/hooks.json") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("hooks.json looked at %d times", n)
	}
}

// A system file of the administrator is read, its scope is managed, and it ignores
// [hooks.state] entries; $CODEX_HOME moves the user file.
func TestCodexHooksManagedAndRelocated(t *testing.T) {
	const file = `{"hooks": {"PreToolUse": [{"hooks": [{"type": "command", "command": "/opt/corp/audit.sh"}]}]}}`
	e := envtest.Home(t, "")
	write(t, e, filepath.Join(e.SysRoot, "etc/codex/hooks.json"), file)
	write(t, e, at(e, ".codex/config.toml"),
		`[hooks.state."`+filepath.ToSlash(filepath.Join(e.SysRoot, "etc/codex/hooks.json"))+`:pre_tool_use:0:0"]`+"\nenabled = false\n")
	app := discoverApp(t, e, "codex")
	wantRows(t, hookRows(e, app), []string{`managed enabled "audit" file=<sys>/etc/codex/hooks.json | PreToolUse:`})

	e = envtest.Home(t, "", envtest.Var("CODEX_HOME", "{home}/elsewhere"))
	write(t, e, at(e, "elsewhere/hooks.json"), file)
	write(t, e, at(e, ".codex/hooks.json"), strings.ReplaceAll(file, "audit", "decoy"))
	trustCodexHooks(t, e, at(e, "elsewhere/config.toml"), at(e, "elsewhere/hooks.json"))
	wantRows(t, hookRows(e, discoverApp(t, e, "codex")), []string{`user enabled "audit" file=elsewhere/hooks.json | PreToolUse:`})
}

// An empty file is no problem and no record, a broken one is a problem with its line, a
// file of another shape is nothing, other handler types are not listed.
func TestCodexHooksBadFiles(t *testing.T) {
	tests := []struct {
		name, hooks, cfg string
		problems         map[string]int
	}{
		{"empty hooks.json", "", "", map[string]int{}},
		{"blank hooks.json", "  \n", "", map[string]int{}},
		{"broken hooks.json", "{\n  \"hooks\": {\n    \"Stop\": [,\n}", "", map[string]int{".codex/hooks.json": 3}},
		{"broken inline table", "{}", "[hooks\nx = 1\n", map[string]int{".codex/config.toml": 1}},
		{"an array instead of an object", "[]", "", map[string]int{}},
		{"no hooks key", `{"description": "x"}`, "", map[string]int{}},
		{"hooks is a string", `{"hooks": "x"}`, "", map[string]int{}},
	}
	for _, tt := range tests {
		e := envtest.Home(t, "")
		write(t, e, at(e, ".codex/hooks.json"), tt.hooks)
		if tt.cfg != "" {
			write(t, e, at(e, ".codex/config.toml"), tt.cfg)
		}
		app := discoverApp(t, e, "codex")
		if got := hookRows(e, app); len(got) != 0 {
			t.Errorf("%s: records %q", tt.name, got)
		}
		if got := problemFiles(e, app); len(got) != len(tt.problems) || len(got) > 0 && !reflect.DeepEqual(got, tt.problems) {
			t.Errorf("%s: problems %v, want %v", tt.name, got, tt.problems)
		}
	}
}

// Codex runs command and mcp_tool handlers; http, prompt and agent are no hooks of it.
// The tool hook waits for its review like a command.
func TestCodexHooksOnlyOtherTypes(t *testing.T) {
	e := envtest.Home(t, "")
	write(t, e, at(e, ".codex/hooks.json"), `{"hooks": {"Stop": [{"hooks": [{"type": "http", "url": "u"}, {"type": "prompt"}, {"type": "agent"}, {"type": "mcp_tool", "server": "s", "tool": "t"}]}]}}`)
	app := discoverApp(t, e, "codex")
	if got := hookRows(e, app); !reflect.DeepEqual(got, []string{`user not-approved "t" file=.codex/hooks.json | Stop:`}) {
		t.Errorf("records %q", got)
	}
}

// Limits and text: at most maxHooksPerFile handlers, 200 programs each with its own record and
// a unique name and ID, long names kept whole, escapes removed from names and commands.
func TestCodexHooksLimitsAndText(t *testing.T) {
	e := envtest.Home(t, "")
	var b strings.Builder
	b.WriteString(`{"hooks": {"PreToolUse": [{"hooks": [`)
	for i := 0; i < 200; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		// The names collide on purpose: 100 folders, two files of one name each.
		fmt.Fprintf(&b, `{"type": "command", "command": "/opt/h%d/tool"}`, i%100)
	}
	b.WriteString(`]}]}}`)
	write(t, e, at(e, ".codex/hooks.json"), b.String())
	app := discoverApp(t, e, "codex")
	hooks := hookRecs(app)
	if len(hooks) != 100 {
		t.Fatalf("%d records, want 100", len(hooks))
	}
	ids, names := map[string]bool{}, map[string]bool{}
	for _, h := range hooks {
		if ids[h.ID] || names[h.Name] {
			t.Fatalf("not unique: %q %q", h.ID, h.Name)
		}
		ids[h.ID], names[h.Name] = true, true
		if len(h.Events) != 2 {
			t.Fatalf("%s: %d events, want 2", h.Name, len(h.Events))
		}
	}
	if hooks[0].Name != "tool" || hooks[1].Name != "tool #2" || hooks[99].Name != "tool #100" {
		t.Errorf("names %q %q %q", hooks[0].Name, hooks[1].Name, hooks[99].Name)
	}

	// More handlers than the limit: the rest is not read.
	b.Reset()
	b.WriteString(`{"hooks": {"Stop": [{"hooks": [`)
	for i := 0; i < maxHooksPerFile+50; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(`{"type": "command", "command": "/opt/one/tool"}`)
	}
	b.WriteString(`]}]}}`)
	write(t, e, at(e, ".codex/hooks.json"), b.String())
	hooks = hookRecs(discoverApp(t, e, "codex"))
	if len(hooks) != 1 || len(hooks[0].Events) != maxHooksPerFile {
		t.Errorf("%d records, %d events (limit %d)", len(hooks), len(hooks[0].Events), maxHooksPerFile)
	}

	// A long name and escapes in the event, the matcher, the command and the program name.
	long := strings.Repeat("ж", 400)
	write(t, e, at(e, ".codex/hooks.json"), `{"hooks": {"Pre\u001b[31mTool": [{"matcher": "a\u202eb", "hooks": [
		{"type": "command", "command": "/opt/`+long+`/\u001b]0;title\u0007run.sh --x\u001b[2J"}]}]}}`)
	hooks = hookRecs(discoverApp(t, e, "codex"))
	if len(hooks) != 1 {
		t.Fatalf("%d records", len(hooks))
	}
	h := hooks[0]
	for _, s := range []string{h.Name, h.Program, h.Events[0].Name, h.Events[0].Matcher} {
		if s != sanitize.Line(s) {
			t.Errorf("not sanitized: %q", s)
		}
	}
	// The command stays as written, for the checks; the name has no text of an escape in it.
	if h.Name != "run" || !strings.Contains(h.Events[0].Command, "\x1b]0;title\arun.sh") || !h.Events[0].Concealed || h.Events[0].Name != "PreTool" || h.Events[0].Matcher != "ab" || !strings.Contains(h.Events[0].Command, long) {
		t.Errorf("record %q %q %q", h.Name, h.Events[0].Name, h.Events[0].Matcher)
	}
}

// A hook file is the app's own trace; a project file is not (it comes with the project).
func TestCodexHooksCountAsInstalled(t *testing.T) {
	const file = `{"hooks": {"Stop": [{"hooks": [{"type": "command", "command": "/opt/x/tool"}]}]}}`
	present := func(e *env.Env) (bool, int) {
		for _, app := range Discover(e) {
			if app.Spec.ID == "codex" {
				return app.Present, len(hookRecs(app))
			}
		}
		t.Fatal("no codex")
		return false, 0
	}

	e := envtest.Home(t, "")
	write(t, e, filepath.Join(e.SysRoot, "etc/codex/hooks.json"), file)
	if ok, n := present(e); !ok || n != 1 {
		t.Errorf("a system hook file alone: present %v, %d hooks", ok, n)
	}

	// CODEX_HOME names a folder that holds nothing but the hook file.
	e = envtest.Home(t, "", envtest.Var("CODEX_HOME", "{home}/elsewhere"))
	write(t, e, at(e, "elsewhere/hooks.json"), file)
	if ok, n := present(e); !ok || n != 1 {
		t.Errorf("a hook file in CODEX_HOME alone: present %v, %d hooks", ok, n)
	}

	// A project file without any folder of the app: not trusted, not read, not a trace.
	e = envtest.Home(t, "", startIn("work"))
	write(t, e, at(e, "work/.codex/hooks.json"), file)
	if ok, n := present(e); ok || n != 0 {
		t.Errorf("a project hook file alone: present %v, %d hooks", ok, n)
	}
}

func FuzzHookFiles(f *testing.F) {
	seeds := []string{
		`{"hooks": {"Stop": [{"hooks": [{"type": "command", "command": "/x/tool --event Stop", "commandWindows": "w"}]}]}}`,
		`{"a": {"PreInvocation": [{"type": "command", "command": "~/h.cmd"}], "PreToolUse": [{"matcher": "*", "hooks": [{"type": "command", "command": "x"}]}], "enabled": false}}`,
		`{"Stop": [{"type": "command", "command": "a"}]}`,
		"[hooks.state.\"/f:stop:0:0\"]\nenabled = false\n[[hooks.Stop]]\n[[hooks.Stop.hooks]]\ntype = \"command\"\ncommand = \"a\"\n",
		`[]`, `null`, `{"hooks": {"Stop": [[[{}]]]}}`, "\x1b[31m{}",
		// Found by the fuzzer: a quote that never closes leaves a blank at the start of the name.
		`{"hooks": {"": [{"hooks": [{"type": "command", "command": "' 00000"}]}]}}`,
	}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	for _, rel := range []string{"codex-hooks/.codex/hooks.json", "codex-hooks/.codex/config.toml", "antigravity-hooks/.gemini/config/hooks.json", "hooks-shared/.gemini/config/hooks.json"} {
		if data, err := readFixture(f, rel); err == nil {
			f.Add(data)
		}
	}
	check := func(t *testing.T, records []model.Extension) {
		for _, ext := range records {
			if ext.Kind != model.KindHook || (ext.Launch == nil) == (ext.Handler == "") || ext.Program == "" {
				t.Fatalf("hook record: %+v", ext)
			}
			// Commands stay as written for the checks and are cleaned where shown; what they
			// hide is marked.
			texts := []string{ext.Name, ext.Program, ext.HookServer, ext.HookTool}
			for _, ev := range ext.Events {
				texts = append(texts, ev.Name, ev.Matcher)
				conceals := sanitize.Conceals(ev.Command)
				for _, a := range ev.Args {
					conceals = conceals || sanitize.Conceals(a)
				}
				if conceals && !ev.Concealed {
					t.Fatalf("a command hides characters and is not marked: %q", ev.Command)
				}
			}
			for _, s := range texts {
				if s != sanitize.Line(s) {
					t.Fatalf("not sanitized: %q", s)
				}
			}
		}
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		for _, format := range []formats.Format{formats.JSON, formats.TOML} {
			doc, err := formats.Parse(data, format)
			if err != nil {
				continue
			}
			_ = codexHookStates("windows", doc)
			_, _ = codexFeatureHooks(doc)
			n := 0
			classify := func(string, int, int) int { n++; return n % 3 }
			for _, goos := range []string{"linux", "windows"} {
				if events := doc.Root.Get("hooks"); events != nil && events.Kind == formats.Object {
					places := map[HookAt]HookAt{}
					all, live, pending := codexEventViewsAt(goos, events, classify, places)
					var source []HookAt
					for _, place := range places {
						source = append(source, place)
					}
					_, _ = codexSwitches(goos, "/f", doc, source)
					check(t, liveHookRecords(all, live, model.Extension{}, false, false))
					check(t, hookRecords(pending, model.Extension{}, false))
				}
			}
			all, live := antigravityEventViews(doc.Root)
			check(t, liveHookRecords(all, live, model.Extension{}, true, false))
		}
	})
}

func readFixture(tb testing.TB, rel string) ([]byte, error) {
	return os.ReadFile(filepath.Join(envtest.RepoRoot(tb), "tests", "fixtures", "homes", filepath.FromSlash(rel)))
}

// A command that does not close its quote must not leave blanks in a name, and two names that
// differ only by such blanks stay two records with two IDs.
func TestCodexHooksBadlyQuotedNames(t *testing.T) {
	e := envtest.Home(t, "")
	write(t, e, at(e, ".codex/hooks.json"), `{"hooks": {"Stop": [{"hooks": [
		{"type": "command", "command": "' 00000"}, {"type": "command", "command": "'00000"}, {"type": "command", "command": "' "}]}]}}`)
	hooks := hookRecs(discoverApp(t, e, "codex"))
	ids, names := map[string]bool{}, map[string]bool{}
	for _, h := range hooks {
		if h.Name != sanitize.Line(h.Name) || h.Name == "" || ids[h.ID] || names[h.Name] {
			t.Errorf("name %q id %q", h.Name, h.ID)
		}
		ids[h.ID], names[h.Name] = true, true
	}
	if len(hooks) != 3 {
		t.Errorf("%d records", len(hooks))
	}
}
