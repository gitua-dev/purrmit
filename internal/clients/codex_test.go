package clients

import (
	"reflect"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
)

var codexBasic = []string{
	"local-server context7 enabled user | npx -y @upstash/context7-mcp MY_ENV_VAR=lit LOCAL_TOKEN=ref:LOCAL_TOKEN REMOTE_TOKEN=ref:REMOTE_TOKEN",
	"remote-server figma enabled user | http mcp.figma.com Authorization=ref:FIGMA_OAUTH_TOKEN X-Figma-Region=lit",
	"remote-server chrome_devtools enabled user | http localhost",
	"remote-server example enabled user | http mcp.example.com",
	"remote-server weather enabled user | http api.example.com X-Api-Key=lit X-Region=lit X-Team-Token=ref:WEATHER_TEAM_TOKEN",
	"local-server legacy-tool disabled user | /usr/local/bin/legacy-tool --quiet",
	"local-server dotted enabled user | node FIXTURE_KEY=lit PLAIN=lit",
	"local-server my.server enabled user | python3 -m my_server",
}

const codexFile = ".codex/config.toml"

func TestDiscoverCodex(t *testing.T) {
	e := envtest.Home(t, "codex-basic")
	res := discoverApp(t, e, "codex")
	if !res.Present || len(res.Problems) != 0 {
		t.Fatalf("present %v, problems %v", res.Present, res.Problems)
	}
	if got := describeAll(res.Extensions); !reflect.DeepEqual(got, codexBasic) {
		t.Errorf("records:\n got %q\nwant %q", got, codexBasic)
	}
	for _, ext := range res.Extensions {
		if ext.Client != "codex" || ext.File != at(e, codexFile) || ext.Scope != model.ScopeUser || ext.Project != "" {
			t.Errorf("%s: client %q file %q scope %s project %q", ext.Name, ext.Client, ext.File, ext.Scope.Code(), ext.Project)
		}
	}
	if !strings.HasPrefix(res.Extensions[7].ID, "codex|user|~/.codex/config.toml|my.server") {
		t.Errorf("id = %q", res.Extensions[7].ID)
	}
	if st, ok := lookedAt(res, at(e, codexFile)); !ok || st != LookFound {
		t.Errorf("looked = %+v", res.Looked)
	}
	// Here the project is the home itself, so its .codex/config.toml is the user file, which is
	// read once; and the fixture trusts another project only, so no project layer is added.
	n := 0
	for _, l := range res.Looked {
		if l.Path == at(e, codexFile) {
			n++
		}
	}
	if n != 1 {
		t.Errorf("the config was looked at %d times: %+v", n, res.Looked)
	}
}

// Remote servers: a header whose value the file holds is a literal, one that names a variable
// is a reference.
func TestCodexRemoteAuthShapes(t *testing.T) {
	res := discoverApp(t, envtest.Home(t, "codex-basic"), "codex")
	byName := map[string]model.Extension{}
	for _, ext := range res.Extensions {
		byName[ext.Name] = ext
	}
	figma := byName["figma"].Remote
	if figma == nil || len(figma.Headers) != 2 || !figma.Headers[0].Reference || figma.Headers[1].Reference {
		t.Errorf("figma: %+v", figma)
	}
	weather := byName["weather"].Remote
	if weather == nil || len(weather.Headers) != 3 {
		t.Fatalf("weather: %+v", weather)
	}
	if weather.Headers[0].Reference || weather.Headers[0].Value.Reveal() != "FIXTURE-SECRET-codex-0001" {
		t.Errorf("a header written in the file is a literal: %+v", weather.Headers[0])
	}
	if !weather.Headers[2].Reference {
		t.Errorf("env_http_headers is a reference: %+v", weather.Headers[2])
	}
	// "env.FIXTURE_KEY = ..." (dotted keys) is the same table as [mcp_servers.dotted.env].
	if env := byName["dotted"].Launch.Env; len(env) != 2 || env[0].Reference || env[0].Value.Reveal() != "FIXTURE-SECRET-codex-0002" {
		t.Errorf("dotted: %+v", env)
	}
	if got := byName["legacy-tool"].State; got != model.StateDisabled {
		t.Errorf("enabled = false must be StateDisabled, got %s", got.Code())
	}
	if got := byName["chrome_devtools"].State; got != model.StateEnabled {
		t.Errorf("enabled = true: %s", got.Code())
	}
}

func TestCodexConfigPerSystem(t *testing.T) {
	tests := []struct {
		name string
		opts []envtest.Option
		to   string
	}{
		{"linux", nil, ".codex/config.toml"},
		{"macOS", []envtest.Option{envtest.OS("darwin")}, ".codex/config.toml"},
		{"windows", []envtest.Option{envtest.OS("windows")}, ".codex/config.toml"},
		{"CODEX_HOME", []envtest.Option{envtest.Var("CODEX_HOME", "{home}/elsewhere/codex")}, "elsewhere/codex/config.toml"},
		{"CODEX_HOME on windows", []envtest.Option{envtest.OS("windows"), envtest.Var("CODEX_HOME", "{home}/elsewhere/codex")}, "elsewhere/codex/config.toml"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := envtest.Home(t, "codex-basic", tt.opts...)
			if tt.to != codexFile {
				move(t, e, codexFile, tt.to)
			}
			res := discoverApp(t, e, "codex")
			if !res.Present || len(res.Problems) != 0 {
				t.Fatalf("present %v, problems %v", res.Present, res.Problems)
			}
			if got := describeAll(res.Extensions); !reflect.DeepEqual(got, codexBasic) {
				t.Errorf("records: %q", got)
			}
			if st, ok := lookedAt(res, at(e, tt.to)); !ok || st != LookFound {
				t.Errorf("the file was not looked at where it lives: %+v", res.Looked)
			}
			// With CODEX_HOME set the default folder is not looked at.
			if tt.to != codexFile {
				if _, ok := lookedAt(res, at(e, codexFile)); ok {
					t.Errorf("looked at ~/.codex although CODEX_HOME is set: %+v", res.Looked)
				}
			}
		})
	}
}

func TestCodexSystemFile(t *testing.T) {
	const content = "[mcp_servers.corporate]\nurl = \"https://mcp.corp.example/mcp\"\n"
	for _, goos := range []string{"linux", "darwin"} {
		e := envtest.Home(t, "codex-empty", envtest.OS(goos))
		path := e.SysRoot + "/etc/codex/config.toml"
		write(t, e, path, content)
		res := discoverApp(t, e, "codex")
		if want := []string{"remote-server corporate enabled managed | http mcp.corp.example"}; !reflect.DeepEqual(describeAll(res.Extensions), want) {
			t.Errorf("%s: %q", goos, describeAll(res.Extensions))
		}
		if st, ok := lookedAt(res, path); !ok || st != LookFound || res.Extensions[0].File != path {
			t.Errorf("%s: looked = %+v", goos, res.Looked)
		}
	}
	// "/etc/codex" is a Unix path: on Windows nothing is looked at there.
	e := envtest.Home(t, "codex-empty", envtest.OS("windows"))
	write(t, e, e.SysRoot+"/etc/codex/config.toml", content)
	res := discoverApp(t, e, "codex")
	if len(res.Extensions) != 0 {
		t.Errorf("windows: %q", describeAll(res.Extensions))
	}
	for _, l := range res.Looked {
		if strings.Contains(l.Path, "etc") {
			t.Errorf("windows: looked at %s", l.Path)
		}
	}
}

// codexTrustedHome builds the home of the trust tests: the user config of the fixture names
// the folder to trust as {{PROJECT}}, replaced here by the real temporary folder.
func codexTrustedHome(t *testing.T, trustKey func(project string) string, level string, opts ...envtest.Option) *env.Env {
	t.Helper()
	opts = append([]envtest.Option{startIn("work/proj")}, opts...)
	e := envtest.Home(t, "codex-trusted", opts...)
	raw, err := e.ReadFile(at(e, codexFile))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(raw), `"{{PROJECT}}"`, `"`+trustKey(e.Cwd)+`"`)
	text = strings.ReplaceAll(text, `"trusted"`, `"`+level+`"`)
	write(t, e, at(e, codexFile), text)
	return e
}

func same(project string) string { return project }

func TestCodexTrustedProject(t *testing.T) {
	e := codexTrustedHome(t, same, "trusted")
	res := discoverApp(t, e, "codex")
	if len(res.Problems) != 0 {
		t.Fatalf("problems %+v", res.Problems)
	}
	want := []string{
		"local-server context7 enabled user | npx -y @upstash/context7-mcp",
		"remote-server chrome_devtools enabled project | http localhost",
		"remote-server team-tickets enabled project | http tickets.example.com Authorization=ref:TEAM_TICKETS_TOKEN",
		"skill skill-name enabled user",
		"skill project-skill enabled project",
	}
	if got := describeAll(res.Extensions); !reflect.DeepEqual(got, want) {
		t.Errorf("records:\n got %q\nwant %q", got, want)
	}
	project := at(e, "work/proj")
	for _, ext := range res.Extensions[1:3] {
		if ext.Scope != model.ScopeProject || ext.Project != project || ext.File != project+"/.codex/config.toml" {
			t.Errorf("%s: scope %s project %q file %q", ext.Name, ext.Scope.Code(), ext.Project, ext.File)
		}
	}
	skills := map[string]model.Extension{}
	for _, ext := range res.Extensions[3:] {
		skills[ext.Name] = ext
	}
	if s := skills["skill-name"]; s.File != at(e, ".agents/skills/skill-name") || s.Project != "" || s.Description == "" {
		t.Errorf("user skill: %+v", s)
	}
	if s := skills["project-skill"]; s.File != project+"/.agents/skills/project-skill" || s.Project != project {
		t.Errorf("project skill: %+v", s)
	}
	for _, p := range []string{at(e, ".agents/skills"), project + "/.agents/skills"} {
		if st, ok := lookedAt(res, p); !ok || st != LookFound {
			t.Errorf("skills folder %s not looked at: %+v", p, res.Looked)
		}
	}
}

func TestCodexProjectFileNeedsTrust(t *testing.T) {
	projectFile := func(e *env.Env) string { return at(e, "work/proj/.codex/config.toml") }
	tests := []struct {
		name    string
		key     func(project string) string
		level   string
		trusted bool
	}{
		{"trusted", same, "trusted", true},
		{"explicitly untrusted", same, "untrusted", false},
		{"another project is trusted", func(p string) string { return p + "-other" }, "trusted", false},
		{"a longer path is trusted", func(p string) string { return p + "/sub" }, "trusted", false},
		{"a parent folder is trusted", func(p string) string { return p[:strings.LastIndex(p, "/")] }, "trusted", true},
		{"a parent folder is untrusted", func(p string) string { return p[:strings.LastIndex(p, "/")] }, "untrusted", false},
		{"a trailing slash is the same folder", func(p string) string { return p + "/" }, "trusted", true},
		{"an unknown level", same, "maybe", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := codexTrustedHome(t, tt.key, tt.level)
			res := discoverApp(t, e, "codex")
			var project []string
			for _, ext := range res.Extensions {
				if ext.Kind != model.KindSkill && ext.Scope == model.ScopeProject {
					project = append(project, ext.Name)
				}
			}
			_, looked := lookedAt(res, projectFile(e))
			if tt.trusted {
				if !reflect.DeepEqual(project, []string{"chrome_devtools", "team-tickets"}) || !looked {
					t.Errorf("trusted: project servers %v, looked %v", project, looked)
				}
				return
			}
			// Not trusted: the file is not even opened.
			if len(project) != 0 || looked {
				t.Errorf("not trusted: project servers %v, looked %v", project, looked)
			}
			// The user's own servers and the skill folders do not depend on trust.
			if len(res.Extensions) != 3 {
				t.Errorf("user servers and skills still show: %q", describeAll(res.Extensions))
			}
		})
	}
}

// Started in the home folder, whose own .codex and .agents are the user's: nothing shows twice,
// even when the home is marked trusted.
func TestCodexStartedInHome(t *testing.T) {
	e := envtest.Home(t, "codex-trusted")
	write(t, e, at(e, codexFile), "[projects.\""+e.Home+"\"]\ntrust_level = \"trusted\"\n\n[mcp_servers.context7]\ncommand = \"npx\"\n")
	res := discoverApp(t, e, "codex")
	want := []string{"local-server context7 enabled user | npx", "skill skill-name enabled user"}
	if got := describeAll(res.Extensions); !reflect.DeepEqual(got, want) {
		t.Errorf("records: %q, want %q", got, want)
	}
	n := 0
	for _, l := range res.Looked {
		if l.Path == at(e, codexFile) {
			n++
		}
	}
	if n != 1 {
		t.Errorf("the config was looked at %d times", n)
	}
}

func TestCodexTrustNeedsAReadableUserConfig(t *testing.T) {
	// No user config at all.
	e := envtest.Home(t, "codex-trusted", startIn("work/proj"))
	if err := e.Remove(at(e, codexFile)); err != nil {
		t.Fatal(err)
	}
	res := discoverApp(t, e, "codex")
	for _, ext := range res.Extensions {
		if ext.Kind != model.KindSkill {
			t.Errorf("a project server without any trust: %s", describe(ext))
		}
	}
	// A broken user config: trust is unknown, so the project file stays closed.
	write(t, e, at(e, codexFile), "[projects.\n")
	res = discoverApp(t, e, "codex")
	if len(res.Problems) != 1 {
		t.Errorf("problems %+v", res.Problems)
	}
	if _, ok := lookedAt(res, at(e, "work/proj/.codex/config.toml")); ok {
		t.Error("the project file was opened although trust is unknown")
	}
}

func TestCodexProjectTrustedPathForms(t *testing.T) {
	tests := []struct {
		name, goos, cwd, config string
		want                    bool
	}{
		{"exact", "linux", "/home/u/p", `[projects."/home/u/p"]` + "\ntrust_level = \"trusted\"", true},
		{"case matters on linux", "linux", "/home/u/P", `[projects."/home/u/p"]` + "\ntrust_level = \"trusted\"", false},
		{"not a path prefix of a sibling", "linux", "/home/u/p2", `[projects."/home/u/p"]` + "\ntrust_level = \"trusted\"", false},
		{"root is a parent of everything", "linux", "/home/u/p", `[projects."/"]` + "\ntrust_level = \"trusted\"", true},
		{"the closest entry wins", "linux", "/home/u/p/sub", "[projects.\"/home/u\"]\ntrust_level = \"trusted\"\n[projects.\"/home/u/p\"]\ntrust_level = \"untrusted\"", false},
		{"the closest entry wins, other order", "linux", "/home/u/p/sub", "[projects.\"/home/u/p\"]\ntrust_level = \"trusted\"\n[projects.\"/home/u\"]\ntrust_level = \"untrusted\"", true},
		{"an entry without a level", "linux", "/home/u/p", `[projects."/home/u/p"]` + "\nother = 1", false},
		{"windows backslashes and case", "windows", `C:\Users\Me\Proj`, `[projects.'c:\users\me\proj']` + "\ntrust_level = \"trusted\"", true},
		{"windows extended-length prefix", "windows", `C:\Users\Me\Proj`, `[projects.'\\?\C:\Users\Me\Proj']` + "\ntrust_level = \"trusted\"", true},
		{"windows parent", "windows", `C:\Users\Me\Proj\sub`, `[projects.'C:\Users\Me']` + "\ntrust_level = \"trusted\"", true},
		{"windows sibling", "windows", `C:\Users\Me\Proj2`, `[projects.'C:\Users\Me\Proj']` + "\ntrust_level = \"trusted\"", false},
		{"no projects table", "linux", "/home/u/p", `model = "x"`, false},
		{"projects is not a table", "linux", "/home/u/p", `projects = ["/home/u/p"]`, false},
	}
	for _, tt := range tests {
		doc, err := formats.Parse([]byte(tt.config), formats.TOML)
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if got := codexProjectTrusted(tt.goos, tt.cwd, doc); got != tt.want {
			t.Errorf("%s: trusted = %v, want %v", tt.name, got, tt.want)
		}
	}
	if codexProjectTrusted("linux", "/home/u/p", nil) {
		t.Error("no config means not trusted")
	}
}

func TestCodexStates(t *testing.T) {
	absent := discoverApp(t, envtest.Home(t, "empty"), "codex")
	if absent.Present || len(absent.Extensions) != 0 || len(absent.Problems) != 0 {
		t.Errorf("no app: %+v", absent)
	}
	if len(absent.Looked) < 3 {
		t.Errorf("config and both skill folders are looked at: %+v", absent.Looked)
	}
	for _, l := range absent.Looked {
		if l.Status != LookMissing {
			t.Errorf("looked = %+v", absent.Looked)
		}
	}

	empty := discoverApp(t, envtest.Home(t, "codex-empty"), "codex")
	if !empty.Present || len(empty.Extensions) != 0 || len(empty.Problems) != 0 {
		t.Errorf("installed, no servers: %+v", empty)
	}

	// Only the folder exists: empty, it is no trace; with a file of the
	// app in it, the app is there.
	e := envtest.Home(t, "empty")
	if err := e.MkdirAll(at(e, ".codex"), 0o700); err != nil {
		t.Fatal(err)
	}
	if bare := discoverApp(t, e, "codex"); bare.Present {
		t.Errorf("only an empty folder: %+v", bare)
	}
	write(t, e, at(e, ".codex/version.json"), "{}")
	if bare := discoverApp(t, e, "codex"); !bare.Present || len(bare.Extensions) != 0 {
		t.Errorf("only the folder: %+v", bare)
	}

	e = envtest.Home(t, "codex-broken")
	broken := discoverApp(t, e, "codex")
	if !broken.Present || len(broken.Extensions) != 0 || len(broken.Problems) != 1 ||
		broken.Problems[0].File != at(e, codexFile) || broken.Problems[0].Line < 5 {
		t.Errorf("broken config: %+v", broken)
	}
	if st, _ := lookedAt(broken, at(e, codexFile)); st != LookBroken {
		t.Errorf("looked = %+v", broken.Looked)
	}

	// A folder where the file should be.
	e = envtest.Home(t, "empty")
	if err := e.MkdirAll(at(e, codexFile), 0o700); err != nil {
		t.Fatal(err)
	}
	odd := discoverApp(t, e, "codex")
	if !odd.Present || len(odd.Problems) != 1 || odd.Problems[0].Line != 0 {
		t.Errorf("directory instead of a file: %+v", odd)
	}

	// mcp_servers holds something else than tables.
	e = envtest.Home(t, "empty")
	write(t, e, at(e, codexFile), "mcp_servers = [\"x\"]\n")
	if odd := discoverApp(t, e, "codex"); !odd.Present || len(odd.Extensions) != 0 || len(odd.Problems) != 0 {
		t.Errorf("mcp_servers as an array: %+v", odd)
	}
}

func TestCodexEdgeCases(t *testing.T) {
	res := discoverApp(t, envtest.Home(t, "codex-edge"), "codex")
	want := []string{
		"local-server дуже-довга-назва-сервера-для-перевірки-обрізання-в-списку-дуже-довга-назва-сервера-для-перевірки-обрізання-в-списку-дуже-довга-назва-сервера-для-перевірки-обрізання-в-списку enabled user | node server.js",
		"local-server escaperedtxt.exe enabled user | node a\ab",
		// Wrong types are skipped, never guessed at; "enabled" must be a boolean to count.
		"local-server wrong-types enabled user | ",
		"remote-server remote-wrong-types enabled user | http x.example X-B=ref:B_VAR",
		"local-server env-vars-shapes enabled user | node PLAIN_NAME=ref:PLAIN_NAME NAMED=ref:NAMED",
		"remote-server disabled-remote disabled user | http x.example",
	}
	if got := describeAll(res.Extensions); !reflect.DeepEqual(got, want) {
		t.Errorf("records:\n got %q\nwant %q", got, want)
	}
}

func TestCodexNoSecretsInRecords(t *testing.T) {
	for _, set := range []string{"codex-basic", "codex-edge"} {
		var out strings.Builder
		for _, ext := range discoverApp(t, envtest.Home(t, set), "codex").Extensions {
			out.WriteString(asText(t, ext))
		}
		envtest.AssertNoSecrets(t, set, out.String())
	}
}

func FuzzCodexConfig(f *testing.F) {
	for _, seed := range []string{
		"[mcp_servers.a]\ncommand = \"x\"\nenv_vars = [\"A\", {name = \"B\"}]\nenabled = false\n",
		"[mcp_servers.a]\nurl = \"https://x/mcp\"\nbearer_token_env_var = \"T\"\nhttp_headers = {A = \"1\"}\nenv_http_headers = {B = \"C\"}\n",
		"[projects.\"/a/b\"]\ntrust_level = \"trusted\"\n[mcp_servers.\"a.b\"]\ncommand = \"x\"\n",
		"[projects.'\\\\?\\C:\\a']\ntrust_level = \"trusted\"\n",
		"mcp_servers = 5", "projects = []", "[mcp_servers.a]\nenv.K = \"v\"\n", "",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		doc, err := formats.Parse(data, formats.TOML)
		if err != nil {
			return
		}
		doc.Root.Get("mcp_servers").Each(func(name string, entry *formats.Node) {
			ext, ok := codexServer(name, entry)
			if !ok {
				return
			}
			if (ext.Launch == nil) == (ext.Remote == nil) {
				t.Fatalf("exactly one of Launch and Remote must be set: %+v", ext)
			}
			_ = describe(ext)
		})
		for _, goos := range []string{"linux", "windows"} {
			_ = codexProjectTrusted(goos, `/a/b`, doc)
			_ = codexProjectTrusted(goos, `C:\a\b`, doc)
		}
	})
}
