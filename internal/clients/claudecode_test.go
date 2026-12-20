package clients

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// inDir starts purrmit in a folder of the fixture home.
func inDir(rel string) envtest.Option {
	return func(o *env.Options) { o.Cwd = filepath.Join(o.Home, filepath.FromSlash(rel)) }
}

// sysrootInHome points the {sysroot} token into the fixture home, where the fixtures keep the
// system-wide files.
func sysrootInHome() envtest.Option {
	return func(o *env.Options) { o.SysRoot = filepath.Join(o.Home, "sysroot") }
}

func discoverCC(t *testing.T, set string, opts ...envtest.Option) (*env.Env, AppResult) {
	t.Helper()
	e := envtest.Home(t, set, opts...)
	app := DiscoverOne(e, claudeCode())
	ids := map[string]bool{}
	for _, ext := range app.Extensions {
		if ids[ext.ID] {
			t.Errorf("two records share the ID %q", ext.ID)
		}
		ids[ext.ID] = true
		if strings.Contains(ext.ID, e.Home) {
			t.Errorf("the ID carries the home folder, so it would change with it: %q", ext.ID)
		}
		envtest.AssertNoSecrets(t, "record "+ext.Name, fmt.Sprintf("%+v", ext))
	}
	return e, app
}

// rel shows a path relative to the sandbox home (or its system root), so tables read the same
// on every machine.
func rel(e *env.Env, path string) string {
	switch {
	case path == "":
		return "-"
	case strings.HasPrefix(path, e.SysRoot+"/"):
		return "<sys>/" + strings.TrimPrefix(path, e.SysRoot+"/")
	}
	return strings.TrimPrefix(filepath.ToSlash(path), filepath.ToSlash(e.Home)+"/")
}

// rows describes every record: kind, scope, state, name, then project, parent and file.
func rows(e *env.Env, app AppResult) []string {
	names := map[string]string{}
	for _, ext := range app.Extensions {
		names[ext.ID] = ext.Name
	}
	var out []string
	for _, ext := range app.Extensions {
		parent := "-"
		if ext.Parent != "" {
			parent = names[ext.Parent]
			if parent == "" {
				parent = "?" + ext.Parent
			}
		}
		out = append(out, fmt.Sprintf("%s %s %s %q project=%s parent=%s file=%s",
			ext.Kind.Code(), ext.Scope.Code(), ext.State.Code(), ext.Name, rel(e, ext.Project), parent, rel(e, ext.File)))
	}
	return out
}

func expectRows(t *testing.T, e *env.Env, app AppResult, want []string) {
	t.Helper()
	got := rows(e, app)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("records differ.\ngot:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

func lookedPaths(e *env.Env, app AppResult) []string {
	var out []string
	for _, l := range app.Looked {
		out = append(out, rel(e, l.Path))
	}
	return out
}

func problemFiles(e *env.Env, app AppResult) map[string]int {
	out := map[string]int{}
	for _, p := range app.Problems {
		out[rel(e, p.File)] = p.Line
	}
	return out
}

// Servers of the three scopes, one switched off in the project entry; no crawl.
func TestClaudeCodeServerScopes(t *testing.T) {
	e, app := discoverCC(t, "claude-code-scopes", inDir("work/app"))
	expectRows(t, e, app, []string{
		`local-server user enabled "example" project=- parent=- file=.claude.json`,
		`remote-server user disabled "slack" project=- parent=- file=.claude.json`,
		`remote-server local disabled "stripe" project=work/app parent=- file=.claude.json`,
		`local-server local enabled "local-weather" project=work/other parent=- file=.claude.json`,
		`local-server local enabled "company-internal" project=work/gone parent=- file=.claude.json`,
		`remote-server project not-approved "shared-server" project=work/app parent=- file=work/app/.mcp.json`,
		`remote-server project not-approved "shared-server" project=work/other parent=- file=work/other/.mcp.json`,
	})
	looked := strings.Join(lookedPaths(e, app), "\n")
	for _, folder := range []string{"work/unlisted", "work/gone/"} {
		if strings.Contains(looked, folder) {
			t.Errorf("a folder that is neither the working folder nor opened by a listed, existing project was read: %s\n%s", folder, looked)
		}
	}
	if len(app.Problems) != 0 {
		t.Errorf("problems: %+v", app.Problems)
	}
}

// The folder purrmit runs in counts even when the app does not list it; only that one.
func TestClaudeCodeWorkingFolderIsRead(t *testing.T) {
	e, app := discoverCC(t, "claude-code-scopes", inDir("work/unlisted"))
	var found bool
	for _, ext := range app.Extensions {
		if ext.Name == "unlisted-server" {
			found = ext.Scope == model.ScopeProject && ext.State == model.StateNotApproved && rel(e, ext.Project) == "work/unlisted"
		}
	}
	if !found {
		t.Errorf("the .mcp.json of the working folder was not read:\n%s", strings.Join(rows(e, app), "\n"))
	}
	// The listed projects are still read next to the working folder.
	if n := countKind(app, model.KindRemoteServer, "shared-server"); n != 2 {
		t.Errorf("shared-server of the two listed projects found %d times", n)
	}
	// The user-scope server is not switched off here: the toggle list belongs to work/app.
	for _, ext := range app.Extensions {
		if ext.Name == "slack" && ext.State != model.StateEnabled {
			t.Errorf("slack is %s outside the project that switched it off", ext.State.Code())
		}
	}
}

// Approvals, rejections, and rejection beating approval.
func TestClaudeCodeApprovals(t *testing.T) {
	e, app := discoverCC(t, "claude-code-approvals", inDir("work/app"))
	expectRows(t, e, app, []string{
		`local-server project disabled "filesystem" project=work/app parent=- file=work/app/.mcp.json`,
		`local-server project enabled "memory" project=work/app parent=- file=work/app/.mcp.json`,
		`remote-server project enabled "github" project=work/app parent=- file=work/app/.mcp.json`,
		`remote-server project enabled "extra" project=work/app parent=- file=work/app/.mcp.json`,
		`remote-server project not-approved "shared-server" project=work/app parent=- file=work/app/.mcp.json`,
		`remote-server project enabled "fine" project=work/all parent=- file=work/all/.mcp.json`,
		`remote-server project disabled "blocked" project=work/all parent=- file=work/all/.mcp.json`,
	})
}

func TestApprovalsMerge(t *testing.T) {
	parse := func(src string) *formats.Node {
		doc, err := formats.Parse([]byte(src), formats.JSON)
		if err != nil {
			t.Fatal(err)
		}
		return doc.Root
	}
	tests := []struct {
		name  string
		files []string
		want  map[string]model.State
	}{
		{"nothing says anything", nil, map[string]model.State{"a": model.StateNotApproved}},
		{"named", []string{`{"enabledMcpjsonServers": ["a"]}`}, map[string]model.State{"a": model.StateEnabled, "b": model.StateNotApproved}},
		{"all", []string{`{"enableAllProjectMcpServers": true}`}, map[string]model.State{"a": model.StateEnabled}},
		{"rejection beats approve-all", []string{`{"enableAllProjectMcpServers": true}`, `{"disabledMcpjsonServers": ["a"]}`}, map[string]model.State{"a": model.StateDisabled, "b": model.StateEnabled}},
		{"rejection in the first file still wins", []string{`{"disabledMcpjsonServers": ["a"]}`, `{"enabledMcpjsonServers": ["a"]}`}, map[string]model.State{"a": model.StateDisabled}},
		{"a later false replaces an earlier true", []string{`{"enableAllProjectMcpServers": true}`, `{"enableAllProjectMcpServers": false}`}, map[string]model.State{"a": model.StateNotApproved}},
		{"wrong types are ignored", []string{`{"enabledMcpjsonServers": "a", "enableAllProjectMcpServers": "yes", "disabledMcpjsonServers": [1, null]}`}, map[string]model.State{"a": model.StateNotApproved}},
	}
	for _, tt := range tests {
		a := newApprovals()
		for _, f := range tt.files {
			a.merge(parse(f))
		}
		for name, want := range tt.want {
			if got := a.state(name); got != want {
				t.Errorf("%s: %s is %s, want %s", tt.name, name, got.Code(), want.Code())
			}
		}
	}
	a := newApprovals()
	a.merge(nil)
	if a.state("x") != model.StateNotApproved {
		t.Error("a missing file must change nothing")
	}
}

// Managed settings, and the Windows and macOS path cases.
func TestClaudeCodeManaged(t *testing.T) {
	const names = `remote-server managed enabled "github" project=- parent=- file=%[1]s
remote-server managed enabled "sentry" project=- parent=- file=%[1]s
local-server managed enabled "company-internal" project=- parent=- file=%[1]s`
	tests := []struct {
		goos string
		opts []envtest.Option
		file string
	}{
		{"linux", []envtest.Option{sysrootInHome()}, "<sys>/etc/claude-code/managed-mcp.json"},
		{"darwin", []envtest.Option{envtest.OS("darwin"), sysrootInHome()}, "<sys>/Library/Application Support/ClaudeCode/managed-mcp.json"},
		{"windows", []envtest.Option{envtest.OS("windows"), envtest.Var("ProgramFiles", "{home}/Program Files")}, "Program Files/ClaudeCode/managed-mcp.json"},
	}
	for _, tt := range tests {
		e, app := discoverCC(t, "claude-code-managed", tt.opts...)
		want := strings.Split(fmt.Sprintf(names, tt.file), "\n")
		if got := rows(e, app); !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\ngot:  %q\nwant: %q", tt.goos, got, want)
		}
		if !app.Present {
			t.Errorf("%s: an app with a managed file is present", tt.goos)
		}
	}
	// A system without the file: nothing is invented, and the place is looked at.
	e, app := discoverCC(t, "empty")
	if len(app.Extensions) != 0 || !strings.Contains(strings.Join(lookedPaths(e, app), "\n"), "<sys>/etc/claude-code/managed-mcp.json") {
		t.Errorf("no managed file: %v %v", rows(e, app), lookedPaths(e, app))
	}
}

// User and project skills, and the home folder case where the two are the same folder.
func TestClaudeCodeSkills(t *testing.T) {
	e, app := discoverCC(t, "claude-code-skills", inDir("work/app"))
	expectRows(t, e, app, []string{
		`skill user enabled "summarize-changes" project=- parent=- file=.claude/skills/summarize-changes`,
		`skill project enabled "summarize-changes" project=work/app parent=- file=work/app/.claude/skills/summarize-changes`,
		`skill project enabled "other-skill" project=work/other parent=- file=work/other/.claude/skills/other-skill`,
	})
	if app.Extensions[0].Description == "" || !strings.HasPrefix(app.Extensions[0].Description, "Gives a short account of work not yet committed") {
		t.Errorf("description: %q", app.Extensions[0].Description)
	}

	// Started in the home folder, ~/.claude is the user's folder, not a project's: each skill once.
	e, app = discoverCC(t, "claude-code-skills")
	for _, row := range rows(e, app) {
		if strings.Contains(row, "skill project") && strings.Contains(row, "file=.claude/skills") {
			t.Errorf("the user's skills are read again as a project's: %s", row)
		}
	}
	if n := countKind(app, model.KindSkill, "summarize-changes"); n != 2 {
		// the user one, and the one of the listed project work/app
		t.Errorf("summarize-changes found %d times, want 2", n)
	}
}

func countKind(app AppResult, kind model.Kind, name string) int {
	n := 0
	for _, ext := range app.Extensions {
		if ext.Kind == kind && ext.Name == name {
			n++
		}
	}
	return n
}

// Plugins with their children, switches, scopes, and the places the files live.
func TestClaudeCodePlugins(t *testing.T) {
	e, app := discoverCC(t, "claude-code-plugin", inDir("work/app"))
	const cache = ".claude/plugins/cache/acme-tools/"
	expectRows(t, e, app, []string{
		`plugin user enabled "deploy-tools" project=- parent=- file=` + cache + `deploy-tools/1.2.0`,
		`skill plugin enabled "summarize-changes" project=- parent=deploy-tools file=` + cache + `deploy-tools/1.2.0/skills/summarize-changes`,
		`skill plugin enabled "release-notes" project=- parent=deploy-tools file=` + cache + `deploy-tools/1.2.0/extra-skills/release-notes`,
		`hook plugin enabled "format" project=- parent=deploy-tools file=` + cache + `deploy-tools/1.2.0/hooks/hooks.json`,
		`hook plugin enabled "check-command" project=- parent=deploy-tools file=` + cache + `deploy-tools/1.2.0/config/extra-hooks.json`,
		`local-server plugin disabled "database-tools" project=- parent=deploy-tools file=` + cache + `deploy-tools/1.2.0/.mcp.json`,
		`local-server plugin enabled "deploy-api" project=- parent=deploy-tools file=` + cache + `deploy-tools/1.2.0/.claude-plugin/plugin.json`,

		`plugin project enabled "formatter" project=work/app parent=- file=` + cache + `formatter/0.3.0`,
		`skill plugin enabled "format-code" project=work/app parent=formatter file=` + cache + `formatter/0.3.0`,
		`hook plugin enabled "check-command" project=work/app parent=formatter file=` + cache + `formatter/0.3.0/config/extra-hooks.json`,
		`hook plugin enabled "format" project=work/app parent=formatter file=` + cache + `formatter/0.3.0/.claude-plugin/plugin.json`,
		`local-server plugin enabled "plugin-api" project=work/app parent=formatter file=` + cache + `formatter/0.3.0/mcp/servers.json`,

		`plugin user disabled "sleeper" project=- parent=- file=` + cache + `sleeper/1.0.0`,
		`skill plugin disabled "summarize-changes" project=- parent=sleeper file=` + cache + `sleeper/1.0.0/skills/summarize-changes`,
		`hook plugin disabled "format" project=- parent=sleeper file=` + cache + `sleeper/1.0.0/hooks/hooks.json`,
		`local-server plugin disabled "database-tools" project=- parent=sleeper file=` + cache + `sleeper/1.0.0/.mcp.json`,

		`plugin user enabled "ghost" project=- parent=- file=` + cache + `ghost/9.9.9`,

		`plugin local enabled "broken" project=work/app parent=- file=` + cache + `broken/0.1.0`,
		`skill plugin enabled "summarize-changes" project=work/app parent=broken file=` + cache + `broken/0.1.0/skills/summarize-changes`,
	})
	if got := app.Problems; len(got) != 1 || rel(e, got[0].File) != cache+"broken/0.1.0/.claude-plugin/plugin.json" || got[0].Line == 0 {
		t.Errorf("a broken manifest is one problem with its line: %+v", got)
	}
	plugin := app.Extensions[0]
	if plugin.AppKey != "deploy-tools@acme-tools" || plugin.Description != "Release scripts, a reviewer and a watcher for the rollout" {
		t.Errorf("plugin: key %q description %q", plugin.AppKey, plugin.Description)
	}
	if hook := app.Extensions[3]; hook.Launch == nil || hook.Launch.Command != `"${CLAUDE_PLUGIN_ROOT}/scripts/format.sh"` {
		t.Errorf("hook launch: %+v", hook.Launch)
	}
	looked := strings.Join(lookedPaths(e, app), "\n")
	for _, want := range []string{cache + "ghost/9.9.9/.claude-plugin/plugin.json", cache + "formatter/0.3.0/mcp/servers.json"} {
		if !strings.Contains(looked, want) {
			t.Errorf("not recorded as looked at: %s", want)
		}
	}
	for _, not := range []string{"bundle.mcpb", "escape.json", "no-prefix.json"} {
		if strings.Contains(looked, not) {
			t.Errorf("a manifest path that the docs refuse was opened: %s", not)
		}
	}

	// Started elsewhere: the plugin installed for a project is still judged by that project's settings.
	_, app = discoverCC(t, "claude-code-plugin")
	for _, ext := range app.Extensions {
		if ext.Kind == model.KindPlugin && ext.Name == "formatter" && ext.State != model.StateEnabled {
			t.Errorf("formatter must follow the settings of its own project, got %s", ext.State.Code())
		}
		if ext.Name == "database-tools" && ext.Parent != "" && strings.Contains(ext.File, "deploy-tools") && ext.State != model.StateEnabled {
			t.Errorf("the toggle list of work/app must not reach a run elsewhere")
		}
	}
}

// The plugin switch: the settings chain, and defaultEnabled for a plugin nobody mentions.
func TestClaudeCodePluginSwitch(t *testing.T) {
	e := envtest.Home(t, "empty")
	write := func(rel, content string) {
		t.Helper()
		path := filepath.Join(e.Home, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	root := filepath.ToSlash(e.Home)
	write(".claude/plugins/installed_plugins.json", `{"version": 2, "plugins": {
	  "quiet@m": [{"scope": "user", "installPath": "`+root+`/p/quiet"}],
	  "shy@m": [{"scope": "user", "installPath": "`+root+`/p/shy"}],
	  "loud@m": [{"scope": "user", "installPath": "`+root+`/p/loud"}]}}`)
	write("p/quiet/.claude-plugin/plugin.json", `{"name": "quiet"}`)
	write("p/shy/.claude-plugin/plugin.json", `{"name": "shy", "defaultEnabled": false}`)
	write("p/loud/.claude-plugin/plugin.json", `{"name": "loud", "defaultEnabled": false}`)
	write(".claude/settings.json", `{"enabledPlugins": {"loud@m": true}}`)
	app := DiscoverOne(e, claudeCode())
	got := map[string]model.State{}
	for _, ext := range app.Extensions {
		got[ext.Name] = ext.State
	}
	want := map[string]model.State{"quiet": model.StateEnabled, "shy": model.StateDisabled, "loud": model.StateEnabled}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("states %v, want %v", got, want)
	}
}

// TestClaudeCodePluginProjectSwitches: a project's own settings decide a user plugin there
// (local over project), so the record names each known project that switches it (turned
// off from the home folder, it once stayed on in such a project). A project that does not
// list it, one that is gone and the folder purrmit runs in are not named.
func TestClaudeCodePluginProjectSwitches(t *testing.T) {
	e := envtest.Home(t, "empty")
	write := func(rel, content string) {
		t.Helper()
		path := filepath.Join(e.Home, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	root := filepath.ToSlash(e.Home)
	write(".claude/plugins/installed_plugins.json", `{"version": 2, "plugins": {
	  "demo@m": [{"scope": "user", "installPath": "`+root+`/p/demo"}]}}`)
	write("p/demo/.claude-plugin/plugin.json", `{"name": "demo"}`)
	write(".claude/settings.json", `{"enabledPlugins": {"demo@m": false}}`)
	write(".claude.json", `{"projects": {
	  "`+root+`/on": {}, "`+root+`/off": {}, "`+root+`/quiet": {}, "`+root+`/gone": {}}}`)
	write("on/.claude/settings.json", `{"enabledPlugins": {"demo@m": true}}`)
	write("off/.claude/settings.json", `{"enabledPlugins": {"demo@m": true}}`)
	write("off/.claude/settings.local.json", `{"enabledPlugins": {"demo@m": false}}`)
	write("quiet/.claude/settings.json", `{"enabledPlugins": {"other@m": true}}`)
	app := DiscoverOne(e, claudeCode())
	for _, ext := range app.Extensions {
		if ext.Kind != model.KindPlugin {
			continue
		}
		want := []model.ProjectSwitch{
			{Project: filepath.Join(e.Home, "on"), On: true},
			{Project: filepath.Join(e.Home, "off"), On: false},
		}
		if ext.State != model.StateDisabled || !reflect.DeepEqual(ext.ProjectSwitches, want) {
			t.Errorf("state %v, switches %+v, want %+v", ext.State, ext.ProjectSwitches, want)
		}
		return
	}
	t.Fatal("no plugin record")
}

func TestInstallRecords(t *testing.T) {
	parse := func(src string) *formats.Node {
		doc, err := formats.Parse([]byte(src), formats.JSON)
		if err != nil {
			t.Fatal(err)
		}
		return doc.Root
	}
	tests := []struct {
		name, src string
		want      []pluginInstall
	}{
		{"version 2", `{"version": 2, "plugins": {"a@m": [{"scope": "user", "installPath": "/x/a", "version": "1"}, {"scope": "local", "projectPath": "/p", "installPath": "/x/a2"}]}}`,
			[]pluginInstall{{ID: "a@m", Scope: "user", InstallPath: "/x/a", Version: "1"}, {ID: "a@m", Scope: "local", InstallPath: "/x/a2", ProjectPath: "/p"}}},
		{"a single object per id", `{"version": 1, "plugins": {"a@m": {"scope": "user", "installPath": "/x/a"}}}`,
			[]pluginInstall{{ID: "a@m", Scope: "user", InstallPath: "/x/a"}}},
		{"no wrapper", `{"a@m": [{"scope": "user", "installPath": "/x/a"}]}`,
			[]pluginInstall{{ID: "a@m", Scope: "user", InstallPath: "/x/a"}}},
		{"empty", `{"version": 2, "plugins": {}}`, nil},
		{"not an object", `[1, 2]`, nil},
		{"junk inside", `{"plugins": {"a@m": [1, "x", null, {"scope": 5, "installPath": ["x"]}], "b@m": "text"}}`,
			[]pluginInstall{{ID: "a@m"}}},
	}
	for _, tt := range tests {
		if got := installRecords(parse(tt.src)); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %+v, want %+v", tt.name, got, tt.want)
		}
	}
	if got := installRecords(nil); got != nil {
		t.Errorf("nil root: %+v", got)
	}
}

func TestPluginPath(t *testing.T) {
	tests := []struct {
		rel, want string
		ok        bool
	}{
		{"./skills", "/p/skills", true},
		{"./a/b/c.json", "/p/a/b/c.json", true},
		{".", "/p", true},
		{"./", "/p", true},
		{"skills", "", false},
		{"../x", "", false},
		{"./../x", "", false},
		{"./a/../../x", "", false},
		{"/etc/passwd", "", false},
		{`.\skills`, "", false},
		{`./a\b`, "", false},
		{"", "", false},
		{"https://example.com/x.mcpb", "", false},
	}
	for _, tt := range tests {
		got, ok := pluginPath("/p", tt.rel)
		if ok != tt.ok || (ok && filepath.Clean(got) != filepath.FromSlash(tt.want)) {
			t.Errorf("pluginPath(%q) = %q, %v; want %q, %v", tt.rel, got, ok, tt.want, tt.ok)
		}
	}
}

func TestMcpServerMap(t *testing.T) {
	parse := func(src string) *formats.Node {
		doc, err := formats.Parse([]byte(src), formats.JSON)
		if err != nil {
			t.Fatal(err)
		}
		return doc.Root
	}
	if m := mcpServerMap(parse(`{"mcpServers": {"a": {}}}`)); m == nil || m.Get("a") == nil {
		t.Error("wrapped file")
	}
	if m := mcpServerMap(parse(`{"a": {"command": "x"}}`)); m == nil || m.Get("a") == nil {
		t.Error("file that is the map itself")
	}
	if mcpServerMap(parse(`[]`)) != nil || mcpServerMap(nil) != nil {
		t.Error("not a map")
	}
}

// One record per program, named by the program, with every
// handler that starts it as one of its events.
func TestClaudeCodeHooks(t *testing.T) {
	e, app := discoverCC(t, "claude-code-hooks", inDir("work/app"))
	expectRows(t, e, app, []string{
		`hook user enabled "block-rm" project=- parent=- file=.claude/settings.json`,
		// A line of nothing but `echo` names no program and is shown by its event;
		// `printf … | curl` runs curl.
		`hook user enabled "PreToolUse" project=- parent=- file=.claude/settings.json`,
		`hook user enabled "curl" project=- parent=- file=.claude/settings.json`,
		`hook user enabled "PreToolUse #2" project=- parent=- file=.claude/settings.json`,
		`hook user enabled "PreToolUse #3" project=- parent=- file=.claude/settings.json`,
		`hook user enabled "notify-send" project=- parent=- file=.claude/settings.json`,
		// Handlers that start no program are records too: an HTTP hook by its
		// host, the prompt handlers of the file as one.
		`hook user enabled "localhost" project=- parent=- file=.claude/settings.json`,
		`hook user enabled "prompt" project=- parent=- file=.claude/settings.json`,
		`hook project enabled "lint" project=work/app parent=- file=work/app/.claude/settings.json`,
		`hook local enabled "notify-send" project=work/app parent=- file=work/app/.claude/settings.local.json`,
	})
	type launch struct {
		command string
		args    []string
		events  string
	}
	want := []launch{
		{"${CLAUDE_PROJECT_DIR}/.claude/hooks/block-rm.sh", nil, "PreToolUse:Bash"},
		{"echo second", nil, "PreToolUse:Bash"},
		{"printf 'ready\\n'\ncurl -s https://example.com", []string{"--flag", "x"}, "PreToolUse:Bash"},
		{"echo another group, same matcher", nil, "PreToolUse:Bash"},
		{"echo edit", nil, "PreToolUse:Write|Edit"},
		{"notify-send done", nil, "Stop:"},
		{model.HandlerHTTP, nil, ""},
		{model.HandlerPrompt, nil, ""},
		{`"$CLAUDE_PROJECT_DIR"/.claude/hooks/lint.sh`, nil, "PostToolUse:Write|Edit"},
		{"notify-send 'Claude needs you'", nil, "Notification:"},
	}
	for i, w := range want {
		ext := app.Extensions[i]
		if w.events == "" {
			if ext.Handler != w.command || ext.Launch != nil || ext.Program == "" {
				t.Errorf("hook %d: handler %q, launch %+v, want %q and none", i, ext.Handler, ext.Launch, w.command)
			}
			continue
		}
		l := ext.Launch
		if l == nil || l.Command != w.command || !reflect.DeepEqual(l.Args, w.args) {
			t.Errorf("hook %d: launch %+v, want %+v", i, l, w)
		}
		if got := hookEvents(ext); got != w.events {
			t.Errorf("hook %d: events %q, want %q", i, got, w.events)
		}
		if ext.Program == "" {
			t.Errorf("hook %d: no program", i)
		}
	}
}

// hookEvents lists the events of a hook record as "Event:matcher", joined by spaces.
func hookEvents(ext model.Extension) string {
	var out []string
	for _, ev := range ext.Events {
		out = append(out, ev.Name+":"+ev.Matcher)
	}
	return strings.Join(out, " ")
}

func TestHookRecordsShapes(t *testing.T) {
	parse := func(src string) *formats.Node {
		doc, err := formats.Parse([]byte(src), formats.JSON)
		if err != nil {
			t.Fatal(err)
		}
		return doc.Root
	}
	tests := []struct {
		name, src string
		flat      bool
		want      []string
	}{
		{"two programs under one matcher", `{"PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "a"}, {"type": "command", "command": "b"}]}]}`, false,
			[]string{"a=PreToolUse:Bash", "b=PreToolUse:Bash"}},
		{"one program on many events", `{"Stop": [{"hooks": [{"type": "command", "command": "/x/tool --event Stop"}]}], "PreToolUse": [{"matcher": "*", "hooks": [{"type": "command", "command": "/x/tool --event Pre"}]}, {"hooks": [{"type": "command", "command": "other"}]}]}`, false,
			[]string{"tool=Stop: PreToolUse:*", "other=PreToolUse:"}},
		{"the same program twice on one event", `{"Stop": [{"hooks": [{"type": "command", "command": "/x/tool a"}, {"type": "command", "command": "/x/tool b"}]}]}`, false,
			[]string{"tool=Stop: Stop:"}},
		{"two programs with one name", `{"Stop": [{"hooks": [{"type": "command", "command": "/x/tool"}, {"type": "command", "command": "/y/tool"}]}]}`, false,
			[]string{"tool=Stop:", "tool #2=Stop:"}},
		{"empty matcher is no matcher", `{"Stop": [{"matcher": "", "hooks": [{"type": "command", "command": "a"}]}]}`, false, []string{"a=Stop:"}},
		// The other types are records of their own; a tool handler without its
		// server and tool, an HTTP handler whose address has no host and a handler
		// without a type are not read (ownHookRecords keeps them as records that say so).
		{"other types are records", `{"Stop": [{"hooks": [{"type": "http", "url": "https://h.example/x"}, {"type": "http", "url": "x"}, {"type": "prompt", "prompt": "p"}, {"type": "agent"}, {"type": "mcp_tool"}, {"command": "no type"}]}]}`, false,
			[]string{"h.example=Stop:", "prompt=Stop:", "agent=Stop:"}},
		{"a command that is not text", `{"Stop": [{"hooks": [{"type": "command", "command": 5}, {"type": "command"}]}]}`, false, nil},
		{"wrong shapes", `{"Stop": "x", "Start": [5, {"hooks": 7}, {"hooks": [null, 3]}], "End": {"hooks": []}}`, false, nil},
		{"escapes are removed", `{"Stop\u001b[31m": [{"matcher": "a\u202eb", "hooks": [{"type": "command", "command": "x\u001b]0;t\u0007y"}]}]}`, false, []string{"xy=Stop:ab"}},
		{"a handler in the place of a group is not read", `{"Stop": [{"type": "command", "command": "a"}]}`, false, nil},
		{"a handler in the place of a group, for an app that writes so", `{"Stop": [{"type": "command", "command": "a"}], "PreToolUse": [{"matcher": "*", "hooks": [{"type": "command", "command": "a"}]}]}`, true,
			[]string{"a=Stop: PreToolUse:*"}},
	}
	for _, tt := range tests {
		var got []string
		for _, ext := range hookRecords(parse(tt.src), model.Extension{Scope: model.ScopeUser, File: "f"}, tt.flat) {
			got = append(got, ext.Name+"="+hookEvents(ext))
			if ext.Kind != model.KindHook || ext.Scope != model.ScopeUser || ext.File != "f" || (ext.Launch == nil) == (ext.Handler == "") || ext.Program == "" {
				t.Errorf("%s: record %+v", tt.name, ext)
			}
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
	if got := hookRecords(nil, model.Extension{}, false); got != nil {
		t.Errorf("no event map: %+v", got)
	}
}

// A broken file is a problem with its line and the rest still reads.
func TestClaudeCodeBrokenSettings(t *testing.T) {
	e, app := discoverCC(t, "claude-code-broken-settings", inDir("work/app"))
	problems := problemFiles(e, app)
	wantProblems := map[string]int{".claude/settings.json": 5, "work/app/.mcp.json": 1}
	if !reflect.DeepEqual(problems, wantProblems) {
		t.Errorf("problems %v, want %v", problems, wantProblems)
	}
	expectRows(t, e, app, []string{
		`local-server user enabled "example" project=- parent=- file=.claude.json`,
		`skill user enabled "summarize-changes" project=- parent=- file=.claude/skills/summarize-changes`,
		`hook local enabled "still-read" project=work/app parent=- file=work/app/.claude/settings.local.json`,
	})
	statuses := map[string]LookStatus{}
	for _, l := range app.Looked {
		statuses[rel(e, l.Path)] = l.Status
	}
	if statuses[".claude/settings.json"] != LookBroken || statuses["work/app/.mcp.json"] != LookBroken || statuses[".claude.json"] != LookFound {
		t.Errorf("looked: %v", statuses)
	}
}

// Relocation (CLAUDE_CONFIG_DIR, CLAUDE_CODE_PLUGIN_CACHE_DIR): settings, skills, plugins and
// ~/.claude.json move; the default places are left alone.
func TestClaudeCodeRelocated(t *testing.T) {
	e, app := discoverCC(t, "claude-code-relocated", inDir("work/app"), envtest.Var("CLAUDE_CONFIG_DIR", "{home}/cfg"))
	const plugin = "cfg/plugins/cache/acme-tools/formatter/0.3.0"
	expectRows(t, e, app, []string{
		`local-server user enabled "relocated-server" project=- parent=- file=cfg/.claude.json`,
		`skill user enabled "summarize-changes" project=- parent=- file=cfg/skills/summarize-changes`,
		`skill project enabled "project-skill" project=work/app parent=- file=work/app/.claude/skills/project-skill`,
		`hook user enabled "relocated-hook" project=- parent=- file=cfg/settings.json`,
		`hook project enabled "project-hook" project=work/app parent=- file=work/app/.claude/settings.json`,
		`plugin user enabled "formatter" project=- parent=- file=` + plugin,
		`skill plugin enabled "summarize-changes" project=- parent=formatter file=` + plugin + `/skills/summarize-changes`,
	})
	for _, p := range lookedPaths(e, app) {
		if strings.HasPrefix(p, ".claude/") || p == ".claude.json" {
			t.Errorf("the default place was read although CLAUDE_CONFIG_DIR is set: %s", p)
		}
	}

	e, app = discoverCC(t, "claude-code-relocated", inDir("work/app"), envtest.Var("CLAUDE_CODE_PLUGIN_CACHE_DIR", "{home}/pluginroot"))
	var plugins []string
	for _, ext := range app.Extensions {
		if ext.Kind == model.KindPlugin {
			plugins = append(plugins, ext.Name+"@"+rel(e, ext.File))
		}
	}
	if want := []string{"moved@pluginroot/cache/acme-tools/moved/1.0.0"}; !reflect.DeepEqual(plugins, want) {
		t.Errorf("plugins %v, want %v", plugins, want)
	}
}

// Started in the home folder with the config folder relocated, ~/.claude is an ordinary project
// folder: its settings are read as the project's.
func TestClaudeCodeRelocatedHomeIsAProject(t *testing.T) {
	e, app := discoverCC(t, "claude-code-relocated", envtest.Var("CLAUDE_CONFIG_DIR", "{home}/cfg"))
	var projectHook bool
	for _, row := range rows(e, app) {
		if strings.HasPrefix(row, `hook project enabled "decoy-hook"`) && strings.HasSuffix(row, "file=.claude/settings.json") {
			projectHook = true
		}
	}
	if !projectHook {
		t.Errorf("settings of the working folder were not read:\n%s", strings.Join(rows(e, app), "\n"))
	}
}

// Windows-style project keys: drive letters, backslashes, case.
func TestClaudeCodeWindowsKeys(t *testing.T) {
	e := envtest.Home(t, "empty", envtest.OS("windows"))
	body := `{"projects": {"C:\\Users\\oleh\\Proj": {"mcpServers": {"a": {"command": "x"}}},
	  "c:/users/oleh/proj": {"mcpServers": {"b": {"command": "y"}}},
	  "relative/path": {"mcpServers": {"c": {"command": "z"}}}}}`
	if err := os.WriteFile(filepath.Join(e.Home, ".claude.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	app := DiscoverOne(e, claudeCode())
	var got []string
	for _, ext := range app.Extensions {
		got = append(got, ext.Name+"@"+ext.Project)
	}
	// The same folder written twice is one project (its folder is read once), and the servers of
	// both entries are kept under the first spelling. Only absolute keys count. Drive C: of a
	// jailed Windows layout stands under {sysroot}/mnt/c on every host, Windows included.
	proj := filepath.Join(e.SysRoot, "mnt", "c", "Users", "oleh", "Proj")
	if want := []string{"a@" + proj, "b@" + proj}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestPathHelpers(t *testing.T) {
	for p, want := range map[string]bool{
		"/home/x": true, `C:\Users\x`: true, "c:/Users/x": true, `\\server\share`: true,
		"relative": false, "./x": false, "": false, "C:": false, "1:/x": false, "~/x": false,
	} {
		if isAbsPath(p) != want {
			t.Errorf("isAbsPath(%q) = %v", p, !want)
		}
	}
	if pathKey("windows", "C:/Users/X") != pathKey("windows", "c:/users/x") || pathKey("linux", "/A") == pathKey("linux", "/a") {
		t.Error("only Windows ignores case")
	}
	if cleanPath("  ") != "" || cleanPath("/a/./b/../c") != filepath.FromSlash("/a/c") {
		t.Errorf("cleanPath: %q %q", cleanPath("  "), cleanPath("/a/./b/../c"))
	}
}

// Size, speed and awkward names.
func TestClaudeCodeScaleAndNames(t *testing.T) {
	e := envtest.Home(t, "empty")
	var servers []string
	for i := range 200 {
		servers = append(servers, fmt.Sprintf(`"server-%03d": {"command": "npx", "args": ["-y", "pkg-%d"], "env": {"API_TOKEN": "FIXTURE-SECRET-%d"}}`, i, i, i))
	}
	long := strings.Repeat("д", 300)
	servers = append(servers, `"`+long+`": {"command": "x"}`, `"esc\u001b[31mape\u202e": {"command": "y"}`, `"Сервер-пошуку": {"command": "z"}`)
	if err := os.WriteFile(filepath.Join(e.Home, ".claude.json"), []byte(`{"mcpServers": {`+strings.Join(servers, ",")+`}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	skills := filepath.Join(e.Home, ".claude", "skills")
	for i := range 200 {
		dir := filepath.Join(skills, fmt.Sprintf("skill-%03d", i))
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		text := fmt.Sprintf("---\nname: skill-%03d\ndescription: Skill number %d.\n---\nBody.\n", i, i)
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{strings.Repeat("ж", 120), "evil\x1b]0;title\x07name", "Навичка-перевірки"} {
		dir := filepath.Join(skills, name)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\ndescription: x\n---\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	start := time.Now()
	app := DiscoverOne(e, claudeCode())
	if took := time.Since(start); took > time.Second {
		t.Errorf("400 records took %v", took)
	}
	localServers, skillNames := 0, map[string]bool{}
	names := map[string]bool{}
	for _, ext := range app.Extensions {
		names[ext.Name] = true
		switch ext.Kind {
		case model.KindSkill:
			skillNames[ext.Name] = true
		case model.KindLocalServer:
			localServers++
		}
		if ext.Name != sanitize.Line(ext.Name) {
			t.Errorf("name is not sanitized: %q", ext.Name)
		}
	}
	if localServers != 203 || len(skillNames) != 203 {
		t.Errorf("servers %d, skills %d", localServers, len(skillNames))
	}
	for _, want := range []string{long, "escape", "Сервер-пошуку", strings.Repeat("ж", 120), "evilname", "Навичка-перевірки"} {
		if !names[want] {
			t.Errorf("name %q is missing or shortened", want)
		}
	}
	if len(app.Problems) != 0 {
		t.Errorf("problems: %+v", app.Problems)
	}
}

// A hostile project list and a hostile install list stay bounded.
func TestClaudeCodeLimits(t *testing.T) {
	e := envtest.Home(t, "empty")
	home := filepath.ToSlash(e.Home)
	var projects, plugins []string
	for i := range maxClaudeProjects + 50 {
		projects = append(projects, fmt.Sprintf(`"%s/p/%d": {"mcpServers": {"s": {"command": "x"}}}`, home, i))
	}
	for i := range maxClaudePlugins + 50 {
		plugins = append(plugins, fmt.Sprintf(`"p%d@m": [{"scope": "user", "installPath": "relative"}]`, i))
	}
	if err := os.WriteFile(filepath.Join(e.Home, ".claude.json"), []byte(`{"projects": {`+strings.Join(projects, ",")+`}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(e.Home, ".claude", "plugins"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.Home, ".claude", "plugins", "installed_plugins.json"), []byte(`{"plugins": {`+strings.Join(plugins, ",")+`}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	app := DiscoverOne(e, claudeCode())
	servers, plugs := 0, 0
	for _, ext := range app.Extensions {
		switch ext.Kind {
		case model.KindPlugin:
			plugs++
		case model.KindLocalServer:
			servers++
		}
	}
	// The working folder takes the first of the project slots.
	if servers != maxClaudeProjects-1 || plugs != maxClaudePlugins {
		t.Errorf("servers %d (want %d), plugins %d (want %d)", servers, maxClaudeProjects-1, plugs, maxClaudePlugins)
	}
}

func FuzzClaudeCodeDocuments(f *testing.F) {
	seeds := []string{
		`{"version": 2, "plugins": {"a@m": [{"scope": "user", "installPath": "/x", "projectPath": "/p"}]}}`,
		`{"hooks": {"PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "a", "args": ["b"]}]}]}}`,
		`{"mcpServers": {"a": {"type": "http", "url": "https://x"}}, "enabledMcpjsonServers": ["a"], "disabledMcpjsonServers": ["b"], "enableAllProjectMcpServers": true}`,
		`{"projects": {"/a": {"mcpServers": {"s": {}}, "disabledMcpServers": ["s"]}}}`,
		`{"skills": ["./a", "."], "hooks": ["./h.json", {"Stop": []}], "mcpServers": "./m.json"}`,
		`[]`, `null`, `{"a": [[[[{}]]]]}`,
	}
	for _, s := range seeds {
		f.Add([]byte(s), "./skills/../x")
	}
	for _, rel := range []string{"claude-code-plugin/.claude/plugins/installed_plugins.json", "claude-code-hooks/.claude/settings.json", "claude-code-approvals/work/app/.mcp.json"} {
		if data, err := os.ReadFile(filepath.Join(envtest.RepoRoot(f), "tests", "fixtures", "homes", filepath.FromSlash(rel))); err == nil {
			f.Add(data, "./x")
		}
	}
	f.Fuzz(func(t *testing.T, data []byte, path string) {
		if got, ok := pluginPath("/plugin", path); ok {
			got = filepath.ToSlash(got)
			if got != "/plugin" && !strings.HasPrefix(got, "/plugin/") {
				t.Fatalf("pluginPath(%q) escapes the plugin: %q", path, got)
			}
			for _, part := range strings.Split(got, "/") {
				if part == ".." {
					t.Fatalf("pluginPath(%q) = %q", path, got)
				}
			}
		}
		doc, err := formats.Parse(data, formats.JSON)
		if err != nil {
			return
		}
		root := doc.Root
		for _, in := range installRecords(root) {
			_ = pluginName(in.ID)
		}
		for _, ext := range hookRecords(root.Get("hooks"), model.Extension{}, true) {
			if ext.Kind != model.KindHook || (ext.Launch == nil) == (ext.Handler == "") {
				t.Fatalf("hook record: %+v", ext)
			}
			texts := []string{ext.Name}
			if ext.Launch == nil {
				// A hook that starts no program: its texts are clean too. A command is kept as
				// written for the checks and cleaned where it is shown.
				texts = append(texts, ext.HookServer+ext.HookTool)
				if ext.Remote != nil {
					texts = append(texts, ext.Remote.URL)
				}
			}
			for _, s := range texts {
				if s != sanitize.Line(s) {
					t.Fatalf("hook text is not sanitized: %q", s)
				}
			}
		}
		for _, ext := range hookRecords(root, model.Extension{}, true) {
			if ext.Name != sanitize.Line(ext.Name) {
				t.Fatalf("hook name is not sanitized: %q", ext.Name)
			}
		}
		mcpServerMap(root).Each(func(name string, entry *formats.Node) {
			if ext, ok := ServerEntry(name, entry, HasDollarBraceRef); ok && ext.Name != sanitize.Line(ext.Name) {
				t.Fatalf("server name is not sanitized: %q", ext.Name)
			}
		})
		a := newApprovals()
		a.merge(root)
		_ = a.state("a")
		_ = pathList(root.Get("skills"))
		_ = stringSet(root.Get("disabledMcpServers"))
	})
}
