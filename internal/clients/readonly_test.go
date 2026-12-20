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
	"github.com/gitua-dev/purrmit/internal/model"
)

// The five apps purrmit only shows, in registry order.
var readonlyIDs = []model.ClientID{"antigravity", "gemini-cli", "opencode", "cursor", "devin-desktop"}

func appByID(t *testing.T, apps []AppResult, id model.ClientID) AppResult {
	t.Helper()
	for _, a := range apps {
		if a.Spec.ID == id {
			return a
		}
	}
	t.Fatalf("no app %q", id)
	return AppResult{}
}

// roRows renders each extension as "scope kind state name file", the file from "~", so that a test
// compares whole records at a glance.
func roRows(e *env.Env, app AppResult) []string {
	out := make([]string, 0, len(app.Extensions))
	for _, x := range app.Extensions {
		out = append(out, fmt.Sprintf("%s %s %s %s %s", x.Scope.Code(), x.Kind.Code(), x.State.Code(), x.Name, e.TildePath(x.File)))
	}
	return out
}

func find(t *testing.T, app AppResult, name string) model.Extension {
	t.Helper()
	for _, x := range app.Extensions {
		if x.Name == name {
			return x
		}
	}
	t.Fatalf("%s: no extension %q in %v", app.Spec.ID, name, rowsOf(app))
	return model.Extension{}
}

func rowsOf(app AppResult) []string {
	var names []string
	for _, x := range app.Extensions {
		names = append(names, x.Name)
	}
	return names
}

// varsOf lists "NAME" or "NAME*" (a reference) of the variables or headers of an extension.
func varsOf(x model.Extension) []string {
	var out []string
	for _, v := range x.Vars() {
		name := v.Name
		if v.Reference {
			name += "*"
		}
		out = append(out, name)
	}
	return out
}

func TestRegistryHasTheReadonlyApps(t *testing.T) {
	var ids []model.ClientID
	for _, c := range Registry {
		if !c.Spec.Writable {
			ids = append(ids, c.Spec.ID)
			if !c.Spec.Writable && c.Spec.Name == "" {
				t.Errorf("%s: no name", c.Spec.ID)
			}
		}
	}
	if !reflect.DeepEqual(ids, readonlyIDs) {
		t.Errorf("read-only apps in registry order = %v, want %v", ids, readonlyIDs)
	}
	for _, c := range Registry {
		switch c.Spec.ID {
		case "devin-desktop":
			if c.Spec.Name != "Devin Desktop" || !reflect.DeepEqual(c.Spec.FormerNames, []string{"Windsurf"}) {
				t.Errorf("devin names: %q %v", c.Spec.Name, c.Spec.FormerNames)
			}
		case "cursor":
			if c.Spec.Name != "Cursor" || !reflect.DeepEqual(c.Spec.FormerNames, []string{"Grok Build"}) {
				t.Errorf("cursor names: %q %v", c.Spec.Name, c.Spec.FormerNames)
			}
		}
	}
}

func TestDiscoverAntigravity(t *testing.T) {
	e := envtest.Home(t, "readonly-apps", envtest.InProject("proj"))
	app := appByID(t, Discover(e), "antigravity")
	if !app.Present || len(app.Problems) != 0 {
		t.Fatalf("present %v, problems %v", app.Present, app.Problems)
	}
	want := []string{
		"user local-server enabled sqlite-explorer ~/.gemini/config/mcp_config.json",
		"user remote-server enabled my-remote-server ~/.gemini/config/mcp_config.json",
		"user remote-server enabled docs-by-url ~/.gemini/config/mcp_config.json",
		"project local-server disabled workspace-notes ~/proj/.agents/mcp_config.json",
		// ~/.gemini/skills is read by the Antigravity CLI too (docs/skills, 2026-12-04); the skill is
		// also Gemini CLI's, which linkShared reports as "also in".
		"user skill enabled gemini-notes ~/.gemini/skills/gemini-notes",
	}
	if got := roRows(e, app); !reflect.DeepEqual(got, want) {
		t.Errorf("rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	local := find(t, app, "sqlite-explorer")
	if local.Launch.Command != "node" || !reflect.DeepEqual(local.Launch.Args, []string{"/usr/local/bin/sqlite-mcp-server.js"}) {
		t.Errorf("launch %+v", local.Launch)
	}
	if got := varsOf(local); !reflect.DeepEqual(got, []string{"SQLITE_DB_PATH"}) {
		t.Errorf("vars %v", got)
	}
	remote := find(t, app, "my-remote-server")
	if remote.Remote.Host() != "api.example.com" || remote.Remote.Transport != "http" {
		t.Errorf("remote %+v", remote.Remote)
	}
	if got := varsOf(remote); !reflect.DeepEqual(got, []string{"Authorization"}) {
		t.Errorf("a header without a reference syntax must stay a literal: %v", got)
	}
	if find(t, app, "docs-by-url").Remote.Host() != "docs.example.com" {
		t.Error(`"url" is an alias of "serverUrl"`)
	}
	if proj := find(t, app, "workspace-notes").Project; proj != e.Cwd {
		t.Errorf("project %q, want %q", proj, e.Cwd)
	}
	if user := find(t, app, "sqlite-explorer").Project; user != "" {
		t.Errorf("a user-level server has no project: %q", user)
	}
}

func TestDiscoverGeminiCLI(t *testing.T) {
	e := envtest.Home(t, "readonly-apps", envtest.InProject("proj"))
	app := appByID(t, Discover(e), "gemini-cli")
	if !app.Present || len(app.Problems) != 0 {
		t.Fatalf("present %v, problems %v", app.Present, app.Problems)
	}
	const f = "~/.gemini/settings.json"
	want := []string{
		"user local-server enabled mainServer " + f,
		"user local-server enabled anotherServer " + f,
		"user local-server enabled github " + f,
		"user remote-server enabled discoveredServer " + f,
		"user remote-server enabled streamServer " + f,
		"user local-server disabled Experimental-Server " + f,
		"user local-server disabled paused-by-cli " + f,
		"project local-server enabled project-db ~/proj/.gemini/settings.json",
		"user skill enabled gemini-notes ~/.gemini/skills/gemini-notes",
	}
	if got := roRows(e, app); !reflect.DeepEqual(got, want) {
		t.Errorf("rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got := varsOf(find(t, app, "github")); !reflect.DeepEqual(got, []string{"GITHUB_PERSONAL_ACCESS_TOKEN*"}) {
		t.Errorf("$VAR is a reference: %v", got)
	}
	if got := varsOf(find(t, app, "project-db")); !reflect.DeepEqual(got, []string{"DB_URL*"}) {
		t.Errorf("${VAR:-default} is a reference: %v", got)
	}
	if r := find(t, app, "discoveredServer").Remote; r.Transport != "sse" || r.Host() != "api.example.com" {
		t.Errorf("a plain url is an SSE endpoint: %+v", r)
	}
	stream := find(t, app, "streamServer")
	if stream.Remote.Transport != "http" || stream.Description != "Streams build logs" {
		t.Errorf("httpUrl is streamable HTTP and the description is the author's: %+v %q", stream.Remote, stream.Description)
	}
	if got := varsOf(stream); !reflect.DeepEqual(got, []string{"Authorization"}) {
		t.Errorf("headers %v", got)
	}
	if find(t, app, "gemini-notes").Description != "Keeps short notes about the current task in a scratch file." {
		t.Error("skill description")
	}
	if find(t, app, "mainServer").State != model.StateEnabled {
		t.Error(`{"enabled": true} in the enablement file must not disable anything`)
	}
	var found bool
	for _, l := range app.Looked {
		if l.Path == filepath.Join(e.Home, ".gemini", "mcp-server-enablement.json") && l.Status == LookFound {
			found = true
		}
	}
	if !found {
		t.Errorf("the enablement file is looked at: %+v", app.Looked)
	}
}

func TestGeminiHomeRelocation(t *testing.T) {
	e := envtest.Home(t, "readonly-apps", envtest.Var("GEMINI_CLI_HOME", "{home}/elsewhere"), envtest.InProject("proj"))
	dir := filepath.Join(e.Home, "elsewhere", ".gemini")
	if err := os.MkdirAll(filepath.Join(dir, "skills", "moved-skill"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeRaw(t, filepath.Join(dir, "settings.json"), `{"mcpServers": {"moved": {"command": "npx"}}}`)
	writeRaw(t, filepath.Join(dir, "mcp-server-enablement.json"), `{"moved": {"enabled": false}}`)
	writeRaw(t, filepath.Join(dir, "skills", "moved-skill", "SKILL.md"), "# moved\n")
	app := appByID(t, Discover(e), "gemini-cli")
	want := []string{
		"user local-server disabled moved ~/elsewhere/.gemini/settings.json",
		// The project file does not move with GEMINI_CLI_HOME; the default ~/.gemini is ignored.
		"project local-server enabled project-db ~/proj/.gemini/settings.json",
		"user skill enabled moved-skill ~/elsewhere/.gemini/skills/moved-skill",
	}
	if got := roRows(e, app); !reflect.DeepEqual(got, want) {
		t.Errorf("GEMINI_CLI_HOME not honoured: %v", got)
	}
}

func TestDiscoverOpenCode(t *testing.T) {
	e := envtest.Home(t, "readonly-apps", envtest.InProject("proj"))
	app := appByID(t, Discover(e), "opencode")
	if !app.Present || len(app.Problems) != 0 {
		t.Fatalf("present %v, problems %v", app.Present, app.Problems)
	}
	const user = "~/.config/opencode/opencode.jsonc"
	want := []string{
		"user local-server enabled my-server " + user,
		"user local-server enabled everything " + user,
		"user remote-server enabled context7 " + user,
		"user remote-server enabled sentry " + user,
		"user remote-server enabled authed " + user,
		"user local-server disabled paused " + user,
		"project local-server enabled playwright ~/proj/opencode.json",
		"project remote-server disabled old-remote ~/proj/opencode.json",
		"user skill enabled git-release ~/.config/opencode/skills/git-release",
	}
	if got := roRows(e, app); !reflect.DeepEqual(got, want) {
		t.Errorf("rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if l := find(t, app, "my-server").Launch; l.Command != "npx" || !reflect.DeepEqual(l.Args, []string{"-y", "example-mcp-server"}) {
		t.Errorf("the command array is the program followed by its arguments: %+v", l)
	}
	if got := varsOf(find(t, app, "everything")); !reflect.DeepEqual(got, []string{"LOG_LEVEL", "MCP_API_KEY*"}) {
		t.Errorf("environment: %v", got)
	}
	if got := varsOf(find(t, app, "context7")); !reflect.DeepEqual(got, []string{"CONTEXT7_API_KEY*"}) {
		t.Errorf("headers: %v", got)
	}
	if got := varsOf(find(t, app, "authed")); !reflect.DeepEqual(got, []string{"Authorization"}) {
		t.Errorf("a literal header: %v", got)
	}
	if r := find(t, app, "sentry").Remote; r.Host() != "mcp.sentry.dev" {
		t.Errorf("remote %+v", r)
	}
	for _, x := range app.Extensions {
		if x.Name == "servers" || x.Name == "timeout" {
			t.Errorf("%q is a container, not a server", x.Name)
		}
	}
}

// OpenCode reads files that mix the V1 and the V2 form inside "mcp".
func TestOpenCodeMixedFormats(t *testing.T) {
	e := envtest.Home(t, "empty")
	writeRaw(t, filepath.Join(e.Home, ".config", "opencode", "opencode.json"), `{
  "mcp": {
    "v1-style": {"type": "local", "command": ["a", "b"], "enabled": false},
    "servers": {
      "v2-style": {"type": "remote", "url": "https://v2.example.com/mcp", "disabled": true},
      "no-type": {"command": ["x"]},
      "not-an-object": 5
    },
    "timeout": {"startup": 1000},
    "enabled-only": {"enabled": true},
    "text": "x"
  }
}`)
	got := roRows(e, appByID(t, Discover(e), "opencode"))
	want := []string{
		"user remote-server disabled v2-style ~/.config/opencode/opencode.json",
		"user local-server disabled v1-style ~/.config/opencode/opencode.json",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows %v, want %v", got, want)
	}

	// A V1 server that happens to be called "servers" is a server, not the V2 container.
	e = envtest.Home(t, "empty")
	writeRaw(t, filepath.Join(e.Home, ".config", "opencode", "opencode.json"),
		`{"mcp": {"servers": {"type": "local", "command": ["npx"]}}}`)
	got = roRows(e, appByID(t, Discover(e), "opencode"))
	if want := []string{"user local-server enabled servers ~/.config/opencode/opencode.json"}; !reflect.DeepEqual(got, want) {
		t.Errorf("rows %v, want %v", got, want)
	}
}

func TestDiscoverCursor(t *testing.T) {
	e := envtest.Home(t, "readonly-apps", envtest.InProject("proj"))
	app := appByID(t, Discover(e), "cursor")
	if !app.Present || len(app.Problems) != 0 {
		t.Fatalf("present %v, problems %v", app.Present, app.Problems)
	}
	const user = "~/.cursor/mcp.json"
	want := []string{
		"user local-server enabled server-name " + user,
		"user local-server enabled python-server " + user,
		"user remote-server enabled remote-server " + user,
		"user remote-server enabled service " + user,
		"user local-server enabled дуже-довга-назва-сервера-для-перевірки-обрізання-у-списку-застосунку " + user,
		"project local-server enabled project-tools ~/proj/.cursor/mcp.json",
	}
	if got := roRows(e, app); !reflect.DeepEqual(got, want) {
		t.Errorf("rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got := varsOf(find(t, app, "server-name")); !reflect.DeepEqual(got, []string{"API_KEY"}) {
		t.Errorf("a literal key: %v", got)
	}
	if got := varsOf(find(t, app, "python-server")); !reflect.DeepEqual(got, []string{"API_KEY*"}) {
		t.Errorf("${env:NAME} is a reference: %v", got)
	}
	if got := varsOf(find(t, app, "service")); !reflect.DeepEqual(got, []string{"Authorization*"}) {
		t.Errorf("a header with ${env:NAME}: %v", got)
	}
	if args := find(t, app, "python-server").Launch.Args; len(args) != 1 || args[0] != "${workspaceFolder}/tools/mcp_server.py" {
		t.Errorf("args %v", args)
	}
	if r := find(t, app, "remote-server").Remote; r.Host() != "localhost" {
		t.Errorf("remote %+v", r)
	}
}

func TestDiscoverDevinDesktop(t *testing.T) {
	e := envtest.Home(t, "readonly-apps", envtest.InProject("proj"))
	app := appByID(t, Discover(e), "devin-desktop")
	if !app.Present || len(app.Problems) != 0 {
		t.Fatalf("present %v, problems %v", app.Present, app.Problems)
	}
	const user = "~/.config/devin/mcp_config.json"
	want := []string{
		"user local-server enabled my-server " + user,
		"user remote-server enabled notion " + user,
		"user remote-server enabled legacy-sse " + user,
		"user local-server disabled paused " + user,
		"user local-server enabled windsurf-era-server ~/.codeium/mcp_config.json",
		"project local-server enabled server-name ~/proj/.devin/mcp_config.json",
		"local local-server enabled server-name ~/proj/.devin/mcp_config.local.json",
	}
	if got := roRows(e, app); !reflect.DeepEqual(got, want) {
		t.Errorf("rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if r := find(t, app, "notion").Remote; r.Transport != "http" || r.Host() != "mcp.notion.com" {
		t.Errorf("remote %+v", r)
	}
	sse := find(t, app, "legacy-sse")
	if sse.Remote.Transport != "sse" {
		t.Errorf("transport %q", sse.Remote.Transport)
	}
	if got := varsOf(sse); !reflect.DeepEqual(got, []string{"Authorization*", "X-Key*"}) {
		t.Errorf("${env:VAR} and ${file:path} are references: %v", got)
	}
	ids := map[string]bool{}
	for _, x := range app.Extensions {
		if ids[x.ID] {
			t.Errorf("duplicate ID %q: the same server name in a shared and a local file must stay apart", x.ID)
		}
		ids[x.ID] = true
	}
	if find(t, app, "paused").State != model.StateDisabled {
		t.Error(`"disabled": true`)
	}
}

// A project folder that is the home folder must not read the same file twice.
func TestProjectFolderIsHome(t *testing.T) {
	e := envtest.Home(t, "readonly-apps")
	app := appByID(t, Discover(e), "gemini-cli")
	count := 0
	for _, x := range app.Extensions {
		if x.Name == "mainServer" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("mainServer read %d times", count)
	}
	seen := map[string]bool{}
	for _, l := range app.Looked {
		if seen[l.Path] {
			t.Errorf("%s looked at twice", l.Path)
		}
		seen[l.Path] = true
	}
}

func TestReadonlyAppsHaveNoSecretsInRecords(t *testing.T) {
	e := envtest.Home(t, "readonly-apps", envtest.InProject("proj"))
	for _, app := range Discover(e) {
		for _, x := range app.Extensions {
			text := fmt.Sprintf("%v %+v %+v %+v", x, x.Launch, x.Remote, x.Vars())
			envtest.AssertNoSecrets(t, app.Spec.Name+" "+x.Name, text)
		}
	}
}

func TestReadonlyStates(t *testing.T) {
	t.Run("nothing installed", func(t *testing.T) {
		e := envtest.Home(t, "empty")
		for _, id := range readonlyIDs {
			app := appByID(t, Discover(e), id)
			if app.Present || len(app.Extensions) != 0 || len(app.Problems) != 0 {
				t.Errorf("%s: %+v", id, app)
			}
			if len(app.Looked) == 0 {
				t.Errorf("%s: no path was looked at", id)
			}
			for _, l := range app.Looked {
				if l.Status != LookMissing {
					t.Errorf("%s: %+v", id, l)
				}
			}
		}
	})
	t.Run("present without servers", func(t *testing.T) {
		e := envtest.Home(t, "readonly-empty")
		for _, id := range readonlyIDs {
			app := appByID(t, Discover(e), id)
			if !app.Present || len(app.Extensions) != 0 || len(app.Problems) != 0 {
				t.Errorf("%s: present %v, %d extensions, problems %v", id, app.Present, len(app.Extensions), app.Problems)
			}
		}
	})
	t.Run("broken files", func(t *testing.T) {
		e := envtest.Home(t, "readonly-broken")
		wantLine := map[model.ClientID]int{"antigravity": 5, "gemini-cli": 5, "opencode": 6, "cursor": 5, "devin-desktop": 5}
		for _, id := range readonlyIDs {
			app := appByID(t, Discover(e), id)
			if !app.Present || len(app.Extensions) != 0 || len(app.Problems) != 1 || app.Problems[0].Line != wantLine[id] {
				t.Errorf("%s: present %v, extensions %d, problems %+v, want line %d", id, app.Present, len(app.Extensions), app.Problems, wantLine[id])
				continue
			}
			broken := 0
			for _, l := range app.Looked {
				if l.Status == LookBroken {
					broken++
				}
			}
			if broken != 1 {
				t.Errorf("%s: %d paths looked at as broken", id, broken)
			}
		}
	})
	t.Run("a folder where a file should be", func(t *testing.T) {
		e := envtest.Home(t, "empty")
		if err := os.MkdirAll(filepath.Join(e.Home, ".cursor", "mcp.json"), 0o700); err != nil {
			t.Fatal(err)
		}
		app := appByID(t, Discover(e), "cursor")
		if !app.Present || len(app.Problems) != 1 || app.Problems[0].Line != 0 {
			t.Errorf("%+v", app)
		}
	})
	t.Run("keys of the wrong type", func(t *testing.T) {
		e := envtest.Home(t, "empty")
		writeRaw(t, filepath.Join(e.Home, ".cursor", "mcp.json"), `{"mcpServers": ["x"]}`)
		writeRaw(t, filepath.Join(e.Home, ".gemini", "settings.json"), `{"mcpServers": 5, "mcp": {"excluded": "x"}}`)
		writeRaw(t, filepath.Join(e.Home, ".gemini", "mcp-server-enablement.json"), `[1, 2]`)
		writeRaw(t, filepath.Join(e.Home, ".config", "opencode", "opencode.json"), `{"mcp": []}`)
		writeRaw(t, filepath.Join(e.Home, ".config", "devin", "mcp_config.json"), `{"mcpServers": {"a": "text", "b": []}}`)
		writeRaw(t, filepath.Join(e.Home, ".gemini", "config", "mcp_config.json"), `[]`)
		for _, app := range Discover(e) {
			if len(app.Extensions) != 0 || len(app.Problems) != 0 {
				t.Errorf("%s: %+v", app.Spec.ID, app)
			}
		}
	})
}

// Skills of the shared folders and of the compatibility folders OpenCode reads.
func TestReadonlySkillFolders(t *testing.T) {
	e := envtest.Home(t, "agents-skills", envtest.InProject("proj"))
	want := []string{
		"user skill enabled shared-skill ~/.agents/skills/shared-skill",
		"project skill enabled team-skill ~/proj/.agents/skills/team-skill",
	}
	for _, id := range []model.ClientID{"gemini-cli", "opencode"} {
		// What the app reads, asked of the app alone: whether it counts as installed is the
		// business of TestSharedFoldersAndInstalledApps.
		app := discoverApp(t, e, id)
		if got := roRows(e, app); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v, want %v", id, got, want)
		}
		if find(t, app, "team-skill").Project != e.Cwd {
			t.Errorf("%s: the project skill has no project", id)
		}
	}
	for _, id := range []model.ClientID{"antigravity", "cursor", "devin-desktop"} {
		if got := appByID(t, Discover(e), id).Extensions; len(got) != 0 {
			t.Errorf("%s does not read ~/.agents/skills here: %v", id, got)
		}
	}

	// OpenCode also reads the Claude Code skill folders.
	e = envtest.Home(t, "empty", envtest.InProject("proj"))
	writeRaw(t, filepath.Join(e.Home, ".config", "opencode", "opencode.json"), "{}")
	writeRaw(t, filepath.Join(e.Home, ".claude", "skills", "from-claude", "SKILL.md"), "# a\n")
	writeRaw(t, filepath.Join(e.Cwd, ".claude", "skills", "project-from-claude", "SKILL.md"), "# b\n")
	writeRaw(t, filepath.Join(e.Cwd, ".opencode", "skills", "own", "SKILL.md"), "# c\n")
	got := roRows(e, appByID(t, Discover(e), "opencode"))
	want = []string{
		"user skill enabled from-claude ~/.claude/skills/from-claude",
		"project skill enabled own ~/proj/.opencode/skills/own",
		"project skill enabled project-from-claude ~/proj/.claude/skills/project-from-claude",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("opencode compatibility folders: %v", got)
	}
}

// Found on a real machine: Gemini CLI was shown with 22 extensions on a
// computer that never had it, because Antigravity keeps its files in ~/.gemini and skills lay
// in ~/.gemini/skills. An app is shown only when it left a trace that is its own; a folder it
// would read, shared or not, is not one.
func TestFoldersAloneDoNotMakeAnApp(t *testing.T) {
	e := envtest.Home(t, "empty")
	writeRaw(t, filepath.Join(e.Home, ".gemini", "config", "mcp_config.json"), `{"mcpServers": {}}`)
	writeRaw(t, filepath.Join(e.Home, ".gemini", "GEMINI.md"), "# rules\n")
	writeRaw(t, filepath.Join(e.Home, ".gemini", "skills", "only-here", "SKILL.md"), "# a\n")
	writeRaw(t, filepath.Join(e.Home, ".agents", "skills", "shared", "SKILL.md"), "# b\n")
	apps := Discover(e)
	if app := appByID(t, apps, "gemini-cli"); app.Present || len(app.Extensions) != 0 {
		t.Errorf("gemini-cli is shown without a trace of its own: %d extensions", len(app.Extensions))
	}
	if app := appByID(t, apps, "antigravity"); !app.Present {
		t.Error("antigravity left ~/.gemini/config and is not shown")
	}
	// Its own settings file is a trace: then the skills are listed.
	writeRaw(t, filepath.Join(e.Home, ".gemini", "settings.json"), "{}")
	if app := appByID(t, Discover(e), "gemini-cli"); !app.Present || len(app.Extensions) != 2 {
		t.Errorf("gemini-cli with settings.json: present %v, %d extensions", app.Present, len(app.Extensions))
	}
}

// Found on a real machine: Antigravity keeps a 0-byte mcp_config.json and
// runs with it, and purrmit called the file broken. An empty JSON settings file, with or without
// a byte order mark or blank lines, means no settings, for every app.
func TestEmptySettingsFileIsNotBroken(t *testing.T) {
	for _, content := range []string{"", "\n", "  \r\n\t", "\xef\xbb\xbf", "\xef\xbb\xbf\n"} {
		e := envtest.Home(t, "empty")
		writeRaw(t, filepath.Join(e.Home, ".gemini", "config", "mcp_config.json"), content)
		writeRaw(t, filepath.Join(e.Home, ".cursor", "mcp.json"), content)
		writeRaw(t, filepath.Join(e.Home, ".claude.json"), content)
		for _, id := range []model.ClientID{"antigravity", "cursor", "claude-code"} {
			app := appByID(t, Discover(e), id)
			if !app.Present || len(app.Problems) != 0 || len(app.Extensions) != 0 {
				t.Errorf("%q, %s: present %v, problems %v, %d extensions", content, id, app.Present, app.Problems, len(app.Extensions))
			}
			for _, l := range app.Looked {
				if l.Status == LookBroken {
					t.Errorf("%q, %s: %s is called broken", content, id, e.TildePath(l.Path))
				}
			}
		}
	}
	// A file with something in it that is not JSON is still broken.
	e := envtest.Home(t, "empty")
	writeRaw(t, filepath.Join(e.Home, ".cursor", "mcp.json"), "not json")
	if app := appByID(t, Discover(e), "cursor"); len(app.Problems) != 1 {
		t.Errorf("a broken file went unnoticed: %v", app.Problems)
	}
}

// Found on a real Windows machine: skills in ~/.claude/skills were links
// (junctions) to folders of ~/.agents/skills. OpenCode, which reads both places, listed each
// twice, and Claude Code did not name Codex as another app that loads the same folder. One
// folder under two names is one extension.
func TestLinkedSkillFoldersAreOne(t *testing.T) {
	e := envtest.Home(t, "empty")
	writeRaw(t, filepath.Join(e.Home, ".claude.json"), "{}")
	// Codex and OpenCode are installed: each has a settings file (an empty folder is no trace).
	writeRaw(t, filepath.Join(e.Home, ".codex", "config.toml"), "")
	writeRaw(t, filepath.Join(e.Home, ".config", "opencode", "opencode.json"), "{}")
	if err := os.MkdirAll(filepath.Join(e.Home, ".claude", "skills"), 0o700); err != nil {
		t.Fatal(err)
	}
	real := filepath.Join(e.Home, ".agents", "skills", "linked-tool")
	writeRaw(t, filepath.Join(real, "SKILL.md"), "# a\n")
	if err := os.Symlink(real, filepath.Join(e.Home, ".claude", "skills", "linked-tool")); err != nil {
		t.Skipf("no links here: %v", err)
	}
	// A copy with the same name is another folder and stays a row of its own.
	writeRaw(t, filepath.Join(e.Home, ".agents", "skills", "copied-tool", "SKILL.md"), "# b\n")
	writeRaw(t, filepath.Join(e.Home, ".claude", "skills", "copied-tool", "SKILL.md"), "# b\n")

	apps := Discover(e)
	count := func(id model.ClientID, name string) (n int) {
		for _, x := range appByID(t, apps, id).Extensions {
			if x.Name == name {
				n++
			}
		}
		return n
	}
	if n := count("opencode", "linked-tool"); n != 1 {
		t.Errorf("opencode lists the linked folder %d times", n)
	}
	if n := count("opencode", "copied-tool"); n != 2 {
		t.Errorf("opencode lists the two copies %d times", n)
	}
	if got := find(t, appByID(t, apps, "claude-code"), "linked-tool").AlsoIn; !reflect.DeepEqual(got, []model.ClientID{"codex", "opencode"}) {
		t.Errorf("claude-code linked-tool: also in %v", got)
	}
	if got := find(t, appByID(t, apps, "codex"), "linked-tool").AlsoIn; !reflect.DeepEqual(got, []model.ClientID{"claude-code", "opencode"}) {
		t.Errorf("codex linked-tool: also in %v", got)
	}
}

// A folder several apps read does not make an app installed, and an extension from such a
// folder names the other installed apps that load it.
func TestSharedFoldersAndInstalledApps(t *testing.T) {
	alsoIn := func(apps []AppResult, id model.ClientID, name string) []model.ClientID {
		return find(t, appByID(t, apps, id), name).AlsoIn
	}
	// ~/.agents/skills alone: none of the apps that read it has left a trace of its own.
	e := envtest.Home(t, "agents-skills", envtest.InProject("proj"))
	for _, app := range Discover(e) {
		if app.Present || len(app.Extensions) != 0 {
			t.Errorf("%s is shown because of a shared folder: %d extensions", app.Spec.ID, len(app.Extensions))
		}
	}
	// One of them installed: the skills are its, and nothing else loads them.
	// (~/.gemini alone is not a trace of Gemini CLI: Antigravity keeps files there too.)
	writeRaw(t, filepath.Join(e.Home, ".gemini", "settings.json"), "{}")
	apps := Discover(e)
	if app := appByID(t, apps, "gemini-cli"); !app.Present || len(app.Extensions) != 2 {
		t.Fatalf("gemini-cli: present %v, %d extensions", app.Present, len(app.Extensions))
	}
	if got := alsoIn(apps, "gemini-cli", "shared-skill"); len(got) != 0 {
		t.Errorf("no other app is installed, yet: %v", got)
	}
	if app := appByID(t, apps, "opencode"); app.Present || len(app.Extensions) != 0 {
		t.Errorf("opencode is not installed: %+v", app.Extensions)
	}
	// Two installed: each names the other, in the order of the list of apps.
	writeRaw(t, filepath.Join(e.Home, ".config", "opencode", "opencode.json"), "{}")
	apps = Discover(e)
	if got := alsoIn(apps, "gemini-cli", "shared-skill"); !reflect.DeepEqual(got, []model.ClientID{"opencode"}) {
		t.Errorf("gemini-cli shared-skill: also in %v", got)
	}
	if got := alsoIn(apps, "opencode", "team-skill"); !reflect.DeepEqual(got, []model.ClientID{"gemini-cli"}) {
		t.Errorf("opencode team-skill: also in %v", got)
	}

	// ~/.claude/skills belongs to Claude Code; OpenCode shows it only when it is installed too.
	e = envtest.Home(t, "skills-basic")
	apps = Discover(e)
	if app := appByID(t, apps, "opencode"); app.Present || len(app.Extensions) != 0 {
		t.Errorf("opencode without a trace of its own: %d extensions", len(app.Extensions))
	}
	if got := alsoIn(apps, "claude-code", "mcp-builder"); len(got) != 0 {
		t.Errorf("claude-code mcp-builder: also in %v", got)
	}
	writeRaw(t, filepath.Join(e.Home, ".config", "opencode", "opencode.json"), "{}")
	apps = Discover(e)
	if got := alsoIn(apps, "claude-code", "mcp-builder"); !reflect.DeepEqual(got, []model.ClientID{"opencode"}) {
		t.Errorf("claude-code mcp-builder: also in %v", got)
	}
	// A server of an app's own file is nobody else's.
	e = envtest.Home(t, "readonly-apps")
	for _, app := range Discover(e) {
		for _, ext := range app.Extensions {
			if len(ext.AlsoIn) != 0 && ext.Kind != model.KindSkill {
				t.Errorf("%s %s: also in %v", app.Spec.ID, ext.Name, ext.AlsoIn)
			}
		}
	}
}

// The same data file gives different paths on each system.
func TestReadonlyPathsPerOS(t *testing.T) {
	t.Run("windows", func(t *testing.T) {
		e := envtest.Home(t, "readonly-windows", envtest.OS("windows"))
		apps := Discover(e)
		got := map[model.ClientID][]string{}
		for _, id := range readonlyIDs {
			got[id] = roRows(e, appByID(t, apps, id))
		}
		want := map[model.ClientID][]string{
			"antigravity":   nil,
			"gemini-cli":    {"user local-server enabled win-gemini ~/.gemini/settings.json"},
			"opencode":      {"user remote-server enabled win-opencode ~/.config/opencode/opencode.json"},
			"cursor":        {"user local-server enabled win-cursor ~/.cursor/mcp.json"},
			"devin-desktop": {"user remote-server enabled notion ~/AppData/Roaming/devin/mcp_config.json"},
		}
		for id, w := range want {
			if len(got[id]) != len(w) || (len(w) > 0 && !reflect.DeepEqual(got[id], w)) {
				t.Errorf("%s on windows: %v, want %v", id, got[id], w)
			}
		}
		if ref := varsOf(find(t, appByID(t, apps, "gemini-cli"), "win-gemini")); !reflect.DeepEqual(ref, []string{"TEMP_DIR*"}) {
			t.Errorf("%%VAR%% is a reference on Windows: %v", ref)
		}
	})
	t.Run("windows reads %APPDATA% when it is set", func(t *testing.T) {
		e := envtest.Home(t, "empty", envtest.OS("windows"), envtest.Var("APPDATA", "{home}/Roaming2"))
		writeRaw(t, filepath.Join(e.Home, "Roaming2", "devin", "mcp_config.json"), `{"mcpServers": {"x": {"command": "a"}}}`)
		if got := roRows(e, appByID(t, Discover(e), "devin-desktop")); len(got) != 1 {
			t.Errorf("rows %v", got)
		}
	})
	for _, goos := range []string{"linux", "darwin"} {
		t.Run(goos, func(t *testing.T) {
			e := envtest.Home(t, "readonly-windows", envtest.OS(goos))
			apps := Discover(e)
			if got := roRows(e, appByID(t, apps, "devin-desktop")); len(got) != 0 {
				t.Errorf("%%APPDATA%% folder read on %s: %v", goos, got)
			}
			if got := roRows(e, appByID(t, apps, "cursor")); len(got) != 1 {
				t.Errorf("cursor on %s: %v", goos, got)
			}
			if ref := varsOf(find(t, appByID(t, apps, "gemini-cli"), "win-gemini")); !reflect.DeepEqual(ref, []string{"TEMP_DIR"}) {
				t.Errorf("%%VAR%% is not a reference on %s: %v", goos, ref)
			}
		})
	}
	t.Run("devin on darwin", func(t *testing.T) {
		e := envtest.Home(t, "readonly-apps", envtest.OS("darwin"))
		if got := appByID(t, Discover(e), "devin-desktop").Extensions; len(got) == 0 {
			t.Error("~/.config/devin is read on macOS as well")
		}
	})
}

// System-wide settings, per system, through {sysroot}.
func TestReadonlyManagedFiles(t *testing.T) {
	tests := []struct {
		goos    string
		vars    []envtest.Option
		gemini  string // path of the Gemini CLI system file under the sandbox, "" when named by a variable
		opencde string
	}{
		{"linux", nil, "sysroot/etc/gemini-cli/settings.json", "sysroot/etc/opencode/opencode.json"},
		{"darwin", nil, "sysroot/Library/Application Support/GeminiCli/settings.json", "sysroot/Library/Application Support/opencode/opencode.jsonc"},
		{"windows", []envtest.Option{envtest.Var("ProgramData", "{home}/ProgramData")}, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.goos, func(t *testing.T) {
			e := envtest.Home(t, "empty", append([]envtest.Option{envtest.OS(tt.goos)}, tt.vars...)...)
			gemini, opencode := tt.gemini, tt.opencde
			root := filepath.Dir(e.Home)
			if tt.goos == "windows" {
				gemini, opencode = filepath.Join("home", "ProgramData", "gemini-cli", "settings.json"), filepath.Join("home", "ProgramData", "opencode", "opencode.json")
			}
			writeRaw(t, filepath.Join(root, gemini), `{"mcpServers": {"corp-gemini": {"command": "corp"}}}`)
			writeRaw(t, filepath.Join(root, opencode), `{"mcp": {"servers": {"corp-opencode": {"type": "local", "command": ["corp"]}}}}`)
			apps := Discover(e)
			for _, c := range []struct {
				id   model.ClientID
				name string
			}{{"gemini-cli", "corp-gemini"}, {"opencode", "corp-opencode"}} {
				x := find(t, appByID(t, apps, c.id), c.name)
				if x.Scope != model.ScopeManaged || x.Project != "" {
					t.Errorf("%s: scope %s, project %q", c.id, x.Scope.Code(), x.Project)
				}
			}
		})
	}
	t.Run("the settings path variable of Gemini CLI wins", func(t *testing.T) {
		e := envtest.Home(t, "empty", envtest.Var("GEMINI_CLI_SYSTEM_SETTINGS_PATH", "{home}/corp.json"))
		writeRaw(t, filepath.Join(e.Home, "corp.json"), `{"mcpServers": {"corp": {"command": "corp"}}}`)
		writeRaw(t, filepath.Join(e.SysRoot, "etc", "gemini-cli", "settings.json"), `{"mcpServers": {"ignored": {"command": "x"}}}`)
		got := roRows(e, appByID(t, Discover(e), "gemini-cli"))
		if len(got) != 1 || !strings.HasPrefix(got[0], "managed local-server enabled corp ") {
			t.Errorf("rows %v", got)
		}
	})
}

func writeRaw(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Where an app's own file says that an extension's actions run without a question, the record
// carries it. A setting for a single tool does not count.
func TestAutoApprove(t *testing.T) {
	e := envtest.Home(t, "empty", envtest.InProject("proj"))
	writeRaw(t, filepath.Join(e.Home, ".gemini", "settings.json"), `{"mcpServers": {
		"trusted": {"command": "npx", "trust": true},
		"asked": {"command": "npx", "trust": false},
		"odd": {"command": "npx", "trust": "true"}
	}}`)
	writeRaw(t, filepath.Join(e.Home, ".codex", "config.toml"), `
[mcp_servers.all]
command = "npx"
default_tools_approval_mode = "approve"

[mcp_servers.asks]
command = "npx"
default_tools_approval_mode = "prompt"

[mcp_servers.one-tool]
command = "npx"
[mcp_servers.one-tool.tools.open]
approval_mode = "approve"
`)
	writeRaw(t, filepath.Join(e.Home, ".claude.json"), `{"mcpServers": {
		"github": {"command": "npx"}, "notes": {"command": "npx"}, "my server.v2": {"command": "npx"},
		"one-tool": {"command": "npx"}, "in-project-rule": {"command": "npx"}, "plain": {"command": "npx"},
		"two__parts": {"command": "npx"}, "bare__parts": {"command": "npx"}, "in-brackets": {"command": "npx"}
	}}`)
	writeRaw(t, filepath.Join(e.Home, ".claude", "settings.json"), `{"permissions": {"allow": [
		"Bash(ls:*)", "mcp__github", "mcp__notes__*", "mcp__my_server_v2", "mcp__one-tool__read", "mcp__", 7,
		"mcp__two__parts__*", "mcp__bare__parts", "mcp__in-brackets(x)", "mcp__*", "mcp__plain*"
	]}}`)
	writeRaw(t, filepath.Join(e.Cwd, ".claude", "settings.local.json"), `{"permissions": {"allow": ["mcp__in-project-rule", "mcp__team"]}}`)
	writeRaw(t, filepath.Join(e.Cwd, ".mcp.json"), `{"mcpServers": {"team": {"command": "npx"}, "other": {"command": "npx"}}}`)

	apps := Discover(e)
	want := map[model.ClientID]map[string]bool{
		"gemini-cli": {"trusted": true, "asked": false, "odd": false},
		"codex":      {"all": true, "asks": false, "one-tool": false},
		"claude-code": {
			"github": true, "notes": true, "my server.v2": true, "one-tool": false, "in-project-rule": true,
			"plain": false, "team": true, "other": false,
			// A name with "__" needs the wildcard form; the bare form reads as server and tool.
			"two__parts": true, "bare__parts": false, "in-brackets": false,
		},
	}
	for id, servers := range want {
		app := appByID(t, apps, id)
		if len(app.Extensions) != len(servers) || len(app.Problems) != 0 {
			t.Errorf("%s: %d extensions, problems %v", id, len(app.Extensions), app.Problems)
		}
		for name, auto := range servers {
			if got := find(t, app, name).AutoApprove; got != auto {
				t.Errorf("%s %s: AutoApprove %v, want %v", id, name, got, auto)
			}
		}
	}
}

// "disableAllHooks" switches off the hooks of the settings files and of plugins; the file of
// higher precedence decides, and other kinds of extensions are not touched.
func TestDisableAllHooks(t *testing.T) {
	states := func(e *env.Env) (hooks map[model.State]int, others map[model.State]int) {
		hooks, others = map[model.State]int{}, map[model.State]int{}
		for _, ext := range discoverApp(t, e, "claude-code").Extensions {
			if ext.Kind == model.KindHook {
				hooks[ext.State]++
			} else {
				others[ext.State]++
			}
		}
		return hooks, others
	}
	for _, set := range []string{"claude-code-hooks", "claude-code-plugin"} {
		e := envtest.Home(t, set)
		before, othersBefore := states(e)
		if before[model.StateEnabled] == 0 {
			t.Fatalf("%s has no enabled hooks to switch off: %v", set, before)
		}
		settings := filepath.Join(e.Home, ".claude", "settings.json")
		data, err := os.ReadFile(settings)
		if err != nil {
			data = []byte("{}")
		}
		at := strings.Index(string(data), "{")
		writeRaw(t, settings, string(data[:at+1])+`"disableAllHooks": true,`+string(data[at+1:]))
		after, othersAfter := states(e)
		total := before[model.StateEnabled] + before[model.StateDisabled]
		if after[model.StateEnabled] != 0 || after[model.StateDisabled] != total {
			t.Errorf("%s: hooks after the switch %v, before %v", set, after, before)
		}
		if !reflect.DeepEqual(othersBefore, othersAfter) {
			t.Errorf("%s: other extensions changed: %v, before %v", set, othersAfter, othersBefore)
		}
		// The project's own file says no to the switch: it has the higher precedence. (In the
		// home folder the .claude folder is the user's own, so this needs a project.)
		e = envtest.Home(t, set, envtest.InProject("proj"))
		writeRaw(t, filepath.Join(e.Home, ".claude", "settings.json"), string(data[:at+1])+`"disableAllHooks": true,`+string(data[at+1:]))
		writeRaw(t, filepath.Join(e.Cwd, ".claude", "settings.local.json"), `{"disableAllHooks": false}`)
		if again, _ := states(e); again[model.StateEnabled] == 0 {
			t.Errorf("%s: the project file did not switch the hooks back on: %v", set, again)
		}
	}
}
