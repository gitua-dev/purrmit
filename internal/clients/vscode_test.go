package clients

import (
	"reflect"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
)

var vscodeUser = []string{
	// The key is asked for by VS Code: the file holds a reference.
	"local-server perplexity enabled user | npx -y server-perplexity-ask PERPLEXITY_API_KEY=ref:${input:perplexity-key}",
	"local-server playwright enabled user | npx -y @playwright/mcp@latest",
	"remote-server context7 enabled user | http mcp.context7.com",
	"remote-server slack enabled user | http mcp.slack.com",
	"remote-server weather enabled user | http api.example.com Authorization=ref:Bearer ${input:api-token} X-Region=ref:${env:WEATHER_REGION} X-Api-Key=lit",
	"remote-server legacy-events enabled user | sse events.example.com",
}

const vscodeWorkspace = "local-server myServer enabled project | npx -y @example/mcp-server"

func TestDiscoverVSCode(t *testing.T) {
	e := envtest.Home(t, "vscode-basic")
	res := discoverApp(t, e, "vscode")
	if !res.Present || len(res.Problems) != 0 {
		t.Fatalf("present %v, problems %v", res.Present, res.Problems)
	}
	want := append(append([]string{}, vscodeUser...), vscodeWorkspace)
	if got := describeAll(res.Extensions); !reflect.DeepEqual(got, want) {
		t.Errorf("records:\n got %q\nwant %q", got, want)
	}
	user := at(e, ".config/Code/User/mcp.json")
	workspace := at(e, ".vscode/mcp.json")
	for _, ext := range res.Extensions {
		wantFile, wantScope, wantProject := user, model.ScopeUser, ""
		if ext.Name == "myServer" {
			wantFile, wantScope, wantProject = workspace, model.ScopeProject, e.Cwd
		}
		if ext.Client != "vscode" || ext.File != wantFile || ext.Scope != wantScope || ext.Project != wantProject {
			t.Errorf("%s: client %q file %q scope %s project %q", ext.Name, ext.Client, ext.File, ext.Scope.Code(), ext.Project)
		}
	}
	if !strings.HasPrefix(res.Extensions[0].ID, "vscode|user|~/.config/Code/User/mcp.json|") ||
		!strings.HasPrefix(res.Extensions[len(res.Extensions)-1].ID, "vscode|project|~/.vscode/mcp.json|") {
		t.Errorf("ids: %q, %q", res.Extensions[0].ID, res.Extensions[len(res.Extensions)-1].ID)
	}
	for _, p := range []string{user, workspace} {
		if st, ok := lookedAt(res, p); !ok || st != LookFound {
			t.Errorf("%s not looked at: %+v", p, res.Looked)
		}
	}
}

// The user file sits in the folder of settings.json, which each system puts elsewhere.
func TestVSCodeUserFilePerSystem(t *testing.T) {
	tests := []struct {
		name string
		opts []envtest.Option
		to   string
	}{
		{"linux", nil, ".config/Code/User/mcp.json"},
		{"linux with XDG_CONFIG_HOME", []envtest.Option{envtest.Var("XDG_CONFIG_HOME", "{home}/xdg")}, "xdg/Code/User/mcp.json"},
		{"macOS", []envtest.Option{envtest.OS("darwin")}, "Library/Application Support/Code/User/mcp.json"},
		{"windows", []envtest.Option{envtest.OS("windows")}, "AppData/Roaming/Code/User/mcp.json"},
		{"windows with a moved APPDATA", []envtest.Option{envtest.OS("windows"), envtest.Var("APPDATA", "{home}/Roaming2")}, "Roaming2/Code/User/mcp.json"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := envtest.Home(t, "vscode-basic", tt.opts...)
			if tt.to != ".config/Code/User/mcp.json" {
				move(t, e, ".config/Code/User/mcp.json", tt.to)
			}
			res := discoverApp(t, e, "vscode")
			if !res.Present || len(res.Problems) != 0 {
				t.Fatalf("present %v, problems %v", res.Present, res.Problems)
			}
			want := append(append([]string{}, vscodeUser...), vscodeWorkspace)
			if got := describeAll(res.Extensions); !reflect.DeepEqual(got, want) {
				t.Errorf("records: %q", got)
			}
			if st, ok := lookedAt(res, at(e, tt.to)); !ok || st != LookFound {
				t.Errorf("the file was not looked at where it lives: %+v", res.Looked)
			}
		})
	}
	for _, goos := range []string{"darwin", "windows"} {
		res := discoverApp(t, envtest.Home(t, "vscode-basic", envtest.OS(goos)), "vscode")
		if got := describeAll(res.Extensions); !reflect.DeepEqual(got, []string{vscodeWorkspace}) {
			t.Errorf("%s: the Linux user file was read: %q", goos, got)
		}
	}
}

// Only the default profile is read; other profiles live in User/profiles/<id>/.
func TestVSCodeIgnoresOtherProfiles(t *testing.T) {
	e := envtest.Home(t, "vscode-basic")
	write(t, e, at(e, ".config/Code/User/profiles/1a2b3c/mcp.json"), `{"servers": {"in-profile": {"type": "stdio", "command": "node"}}}`)
	res := discoverApp(t, e, "vscode")
	for _, ext := range res.Extensions {
		if ext.Name == "in-profile" {
			t.Error("a server of another profile was read")
		}
	}
	for _, l := range res.Looked {
		if strings.Contains(l.Path, "profiles") {
			t.Errorf("looked into a profile folder: %s", l.Path)
		}
	}
}

func TestVSCodeWorkspaceFollowsCwd(t *testing.T) {
	e := envtest.Home(t, "vscode-basic", startIn("work/proj"))
	write(t, e, at(e, "work/proj/.vscode/mcp.json"), `{"servers": {"proj-server": {"type": "http", "url": "https://proj.example/mcp"}}}`)
	res := discoverApp(t, e, "vscode")
	var got []string
	for _, ext := range res.Extensions {
		if ext.Scope == model.ScopeProject {
			got = append(got, describe(ext))
			if ext.Project != at(e, "work/proj") || ext.File != at(e, "work/proj/.vscode/mcp.json") {
				t.Errorf("project %q file %q", ext.Project, ext.File)
			}
		}
	}
	// The workspace file in the home is not this project's.
	if want := []string{"remote-server proj-server enabled project | http proj.example"}; !reflect.DeepEqual(got, want) {
		t.Errorf("project records = %q, want %q", got, want)
	}
}

func TestHasVSCodeRef(t *testing.T) {
	for value, want := range map[string]bool{
		"${input:api-key}":            true,
		"${env:GITHUB_TOKEN}":         true,
		"Bearer ${input:api-token}":   true,
		"prefix-${env:C_VALUE}-x":     true,
		"${workspaceFolder}/.env":     false,
		"${userHome}":                 false,
		"${GITHUB_TOKEN}":             false, // the Copilot-harness syntax, not this format's
		"$env:GITHUB_TOKEN":           false,
		"${env:}":                     false,
		"${input:":                    false,
		"ghp_FIXTURE-SECRET-literal":  false,
		"":                            false,
		"{input:api-key}":             false,
		"${ENV:GITHUB_TOKEN}":         false,
		"${input:a} and ${env:B} two": true,
	} {
		if got := HasVSCodeRef(value); got != want {
			t.Errorf("HasVSCodeRef(%q) = %v, want %v", value, got, want)
		}
	}
}

func TestVSCodeStates(t *testing.T) {
	absent := discoverApp(t, envtest.Home(t, "empty"), "vscode")
	if absent.Present || len(absent.Extensions) != 0 || len(absent.Problems) != 0 {
		t.Errorf("no app: %+v", absent)
	}
	if len(absent.Looked) != 2 {
		t.Errorf("both files are looked at and recorded missing: %+v", absent.Looked)
	}
	for _, l := range absent.Looked {
		if l.Status != LookMissing {
			t.Errorf("looked = %+v", absent.Looked)
		}
	}

	empty := discoverApp(t, envtest.Home(t, "vscode-empty"), "vscode")
	if !empty.Present || len(empty.Extensions) != 0 || len(empty.Problems) != 0 {
		t.Errorf("installed, no servers: %+v", empty)
	}

	// Only the user data folder exists: empty, it is no trace; with a file
	// of the app in it, the app is there.
	e := envtest.Home(t, "empty")
	if err := e.MkdirAll(at(e, ".config/Code/User"), 0o700); err != nil {
		t.Fatal(err)
	}
	if bare := discoverApp(t, e, "vscode"); bare.Present {
		t.Errorf("only an empty folder: %+v", bare)
	}
	write(t, e, at(e, ".config/Code/User/settings.json"), "{}")
	if bare := discoverApp(t, e, "vscode"); !bare.Present || len(bare.Extensions) != 0 {
		t.Errorf("only the folder: %+v", bare)
	}

	// Line 5 lacks a comma; the parser stops on line 6.
	e = envtest.Home(t, "vscode-broken")
	broken := discoverApp(t, e, "vscode")
	file := at(e, ".config/Code/User/mcp.json")
	if !broken.Present || len(broken.Extensions) != 0 || !reflect.DeepEqual(broken.Problems, []Problem{{File: file, Line: 6}}) {
		t.Errorf("broken config: %+v", broken)
	}

	// A broken workspace file does not hide the user file.
	e = envtest.Home(t, "vscode-basic")
	write(t, e, at(e, ".vscode/mcp.json"), "{\n  \"servers\": {\n")
	res := discoverApp(t, e, "vscode")
	if len(res.Extensions) != len(vscodeUser) || len(res.Problems) != 1 || res.Problems[0].File != at(e, ".vscode/mcp.json") {
		t.Errorf("broken workspace file: %d records, problems %+v", len(res.Extensions), res.Problems)
	}

	// "servers" holds something else than an object.
	e = envtest.Home(t, "empty")
	write(t, e, at(e, ".config/Code/User/mcp.json"), `{"servers": ["x"]}`)
	if odd := discoverApp(t, e, "vscode"); !odd.Present || len(odd.Extensions) != 0 || len(odd.Problems) != 0 {
		t.Errorf("servers as an array: %+v", odd)
	}

	// The Copilot-harness key is another format and is not mistaken for this one.
	e = envtest.Home(t, "empty")
	write(t, e, at(e, ".config/Code/User/mcp.json"), `{"mcpServers": {"x": {"command": "node"}}}`)
	if odd := discoverApp(t, e, "vscode"); len(odd.Extensions) != 0 {
		t.Errorf("mcpServers read as servers: %+v", odd)
	}
}

func TestVSCodeEdgeCases(t *testing.T) {
	res := discoverApp(t, envtest.Home(t, "vscode-edge"), "vscode")
	got := describeAll(res.Extensions)
	want := []string{
		"local-server дуже-довга-назва-сервера-для-перевірки-обрізання-в-списку-дуже-довга-назва-сервера-для-перевірки-обрізання-в-списку-дуже-довга-назва-сервера-для-перевірки-обрізання-в-списку enabled user | node server.js",
		"local-server escaperedtxt.exe enabled user | node a\ab",
		// ${workspaceFolder} is not a key, so it is not a reference either; the number is a literal.
		"local-server mixed-literal-and-reference enabled user | node A=ref:${input:a} B=lit C=ref:prefix-${env:C_VALUE} D=lit E=lit",
		"remote-server unix-socket enabled user | http ",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("records:\n got %q\nwant %q", got, want)
	}
}

func TestVSCodeNoSecretsInRecords(t *testing.T) {
	for _, set := range []string{"vscode-basic", "vscode-edge"} {
		var out strings.Builder
		for _, ext := range discoverApp(t, envtest.Home(t, set), "vscode").Extensions {
			out.WriteString(asText(t, ext))
		}
		envtest.AssertNoSecrets(t, set, out.String())
	}
}

func FuzzVSCodeConfig(f *testing.F) {
	for _, seed := range []string{
		`{"servers": {"a": {"type": "stdio", "command": "x", "env": {"K": "${input:k}"}}}}`,
		"// c\n{ /* c */ \"servers\": { \"a\": { \"url\": \"https://x/mcp\", \"headers\": {\"A\": \"${env:A}\"}, }, }, }",
		`{"servers": []}`, `{"servers": {"a": 5}}`, `{"servers": {"a": {"type": "http"}}}`, `[]`, ``, `{"servers": {"": {}}}`,
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		doc, err := formats.Parse(data, formats.JSONC)
		if err != nil {
			return
		}
		doc.Root.Get("servers").Each(func(name string, entry *formats.Node) {
			ext, ok := ServerEntry(name, entry, HasVSCodeRef)
			if !ok {
				return
			}
			if (ext.Launch == nil) == (ext.Remote == nil) {
				t.Fatalf("exactly one of Launch and Remote must be set: %+v", ext)
			}
			_ = describe(ext)
		})
	})
}
