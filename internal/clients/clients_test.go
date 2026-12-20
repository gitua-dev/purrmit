package clients

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
)

// TestRegistryData checks every client data file: the registry is the contribution surface, so
// a mistake in a data file must fail here, not on a user's machine.
func TestRegistryData(t *testing.T) {
	entries, err := dataFS.ReadDir("data")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != len(Registry) {
		t.Errorf("%d data files but %d registered clients", len(entries), len(Registry))
	}
	seen := map[model.ClientID]bool{}
	e := envtest.Home(t, "empty")
	for _, c := range Registry {
		s := c.Spec
		if s.ID == "" || s.Name == "" || seen[s.ID] {
			t.Errorf("client %q: empty or duplicate id or name", s.ID)
		}
		seen[s.ID] = true
		if c.Discover == nil {
			t.Errorf("%s: no Discover", s.ID)
		}
		if len(s.Detect) == 0 {
			t.Errorf("%s: no detect paths", s.ID)
		}
		for _, tmpl := range s.Detect {
			if _, ok := e.Expand(tmpl); !ok {
				t.Errorf("%s: detect template %q does not resolve", s.ID, tmpl)
			}
		}
		for _, f := range s.Files {
			if _, ok := f.ParseFormat(); !ok {
				t.Errorf("%s: unknown format %q", s.ID, f.Format)
			}
			if f.ParseScope() == model.ScopeUnknown {
				t.Errorf("%s: unknown scope %q", s.ID, f.Scope)
			}
			if f.Role == "" || len(f.Paths) == 0 {
				t.Errorf("%s: a file without a role or paths", s.ID)
			}
			for system, templates := range f.Paths {
				switch system {
				case "all", "linux", "darwin", "windows":
				default:
					t.Errorf("%s: unknown system %q in paths", s.ID, system)
				}
				for _, tmpl := range templates {
					for _, goos := range []string{"linux", "darwin", "windows"} {
						if system != "all" && system != goos {
							continue
						}
						if _, ok := envtest.Home(t, "", envtest.OS(goos)).Expand(tmpl); !ok {
							t.Errorf("%s: path template %q does not resolve on %s", s.ID, tmpl, goos)
						}
					}
				}
			}
		}
	}
}

func entry(t *testing.T, src string) *formats.Node {
	t.Helper()
	doc, err := formats.Parse([]byte(src), formats.JSON)
	if err != nil {
		t.Fatal(err)
	}
	return doc.Root
}

func TestServerEntry(t *testing.T) {
	tests := []struct {
		name      string
		src       string
		kind      model.Kind
		command   string
		args      []string
		host      string
		transport string
		vars      []string // name, or name* for a reference
	}{
		{"stdio without type", `{"command": "npx", "args": ["-y", "pkg"]}`, model.KindLocalServer, "npx", []string{"-y", "pkg"}, "", "", nil},
		{"stdio with type and env", `{"type": "stdio", "command": "/bin/s", "env": {"A_TOKEN": "x", "B": "${B_VALUE}", "N": 5}}`, model.KindLocalServer, "/bin/s", []string{}, "", "", []string{"A_TOKEN", "B*", "N"}},
		{"http", `{"type": "http", "url": "https://api.weather.com/mcp", "headers": {"Authorization": "Bearer ${API_KEY}"}}`, model.KindRemoteServer, "", nil, "api.weather.com", "http", []string{"Authorization*"}},
		{"streamable-http alias", `{"type": "streamable-http", "url": "https://x.example/mcp"}`, model.KindRemoteServer, "", nil, "x.example", "http", nil},
		{"sse", `{"type": "sse", "url": "https://x.example/sse"}`, model.KindRemoteServer, "", nil, "x.example", "sse", nil},
		{"ws", `{"type": "ws", "url": "wss://mcp.example.com/socket"}`, model.KindRemoteServer, "", nil, "mcp.example.com", "ws", nil},
		{"url without type", `{"url": "https://x.example/mcp"}`, model.KindRemoteServer, "", nil, "x.example", "http", nil},
		{"command wins without type", `{"command": "npx", "url": "https://x.example"}`, model.KindLocalServer, "npx", []string{}, "", "", nil},
		{"stdio type wins over url", `{"type": "stdio", "url": "https://x.example", "command": "a"}`, model.KindLocalServer, "a", []string{}, "", "", nil},
		{"empty object", `{}`, model.KindLocalServer, "", []string{}, "", "", nil},
		{"wrong types inside", `{"command": 5, "args": "x", "env": []}`, model.KindLocalServer, "", []string{}, "", "", nil},
		{"escapes in values", `{"command": "sh\u001b[31m", "args": ["a\u0007b"]}`, model.KindLocalServer, "sh\x1b[31m", []string{"a\ab"}, "", "", nil},
	}
	for _, tt := range tests {
		ext, ok := ServerEntry("name", entry(t, tt.src), HasDollarBraceRef)
		if !ok {
			t.Errorf("%s: not read", tt.name)
			continue
		}
		if ext.Kind != tt.kind {
			t.Errorf("%s: kind %s", tt.name, ext.Kind.Code())
		}
		var vars []string
		for _, v := range ext.Vars() {
			name := v.Name
			if v.Reference {
				name += "*"
			}
			vars = append(vars, name)
		}
		if !reflect.DeepEqual(vars, tt.vars) {
			t.Errorf("%s: vars %v, want %v", tt.name, vars, tt.vars)
		}
		if tt.kind == model.KindLocalServer {
			if ext.Launch == nil || ext.Launch.Command != tt.command || !reflect.DeepEqual(append([]string{}, ext.Launch.Args...), tt.args) {
				t.Errorf("%s: launch %+v", tt.name, ext.Launch)
			}
			continue
		}
		if ext.Remote == nil || ext.Remote.Host() != tt.host || ext.Remote.Transport != tt.transport {
			t.Errorf("%s: remote %+v", tt.name, ext.Remote)
		}
	}
	for _, src := range []string{`"text"`, `[]`, `null`, `5`} {
		if _, ok := ServerEntry("x", entry(t, src), nil); ok {
			t.Errorf("%s must not be read as a server", src)
		}
	}
	if _, ok := ServerEntry("x", nil, nil); ok {
		t.Error("a nil node must not be read as a server")
	}
}

func TestDiscoverClaudeCode(t *testing.T) {
	e := envtest.Home(t, "claude-code-basic")
	apps := Discover(e)
	if len(apps) != len(Registry) {
		t.Fatalf("apps = %d", len(apps))
	}
	cc := apps[0]
	if !cc.Present || len(cc.Problems) != 0 {
		t.Fatalf("present %v, problems %v", cc.Present, cc.Problems)
	}
	var names []string
	for _, ext := range cc.Extensions {
		names = append(names, ext.Name)
		if ext.Client != "claude-code" || ext.State != model.StateEnabled || ext.File != filepath.Join(e.Home, ".claude.json") {
			t.Errorf("%s: client %q state %s file %q", ext.Name, ext.Client, ext.State.Code(), ext.File)
		}
		if ext.Name == "stripe" {
			// The local-scope server of the project the app lists in the same file.
			if ext.Scope != model.ScopeLocal || ext.Project != filepath.Join(e.Home, "your-project") {
				t.Errorf("stripe: scope %s project %q", ext.Scope.Code(), ext.Project)
			}
			continue
		}
		if ext.Scope != model.ScopeUser || !strings.HasPrefix(ext.ID, "claude-code|user|~/.claude.json|") {
			t.Errorf("%s: scope %s id %q", ext.Name, ext.Scope.Code(), ext.ID)
		}
	}
	// File order: user scope, then local scope.
	want := []string{"example", "local-weather", "weather-api", "api-server", "events-server", "company-internal", "slack", "stripe"}
	if !reflect.DeepEqual(names, want) {
		t.Errorf("names = %v, want %v", names, want)
	}
	if got := cc.Looked; len(got) == 0 || got[0].Path != filepath.Join(e.Home, ".claude.json") || got[0].Status != LookFound {
		t.Errorf("looked = %+v", got)
	}
}

func TestDiscoverStates(t *testing.T) {
	absent := Discover(envtest.Home(t, "empty"))[0]
	if absent.Present || len(absent.Extensions) != 0 || len(absent.Problems) != 0 {
		t.Errorf("no app: %+v", absent)
	}
	if len(absent.Looked) == 0 || absent.Looked[0].Status != LookMissing {
		t.Errorf("a missing file is looked at and reported missing: %+v", absent.Looked)
	}
	for _, l := range absent.Looked {
		if l.Status != LookMissing {
			t.Errorf("nothing exists in an empty home, yet %+v", l)
		}
	}

	broken := Discover(envtest.Home(t, "claude-code-broken"))[0]
	if !broken.Present || len(broken.Problems) != 1 || broken.Problems[0].Line != 5 {
		t.Errorf("broken config: %+v", broken)
	}
	if broken.Looked[0].Status != LookBroken {
		t.Errorf("looked = %+v", broken.Looked)
	}

	// A directory where the file should be: unreadable, reported, no crash.
	e := envtest.Home(t, "empty")
	if err := os.Mkdir(filepath.Join(e.Home, ".claude.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	odd := Discover(e)[0]
	if !odd.Present || len(odd.Problems) != 1 || odd.Problems[0].Line != 0 || odd.Looked[0].Status != LookUnreadable {
		t.Errorf("directory instead of a file: %+v", odd)
	}

	// Only the settings directory exists: empty, it is no trace; with a
	// file of the app in it, the app is present and has nothing.
	e = envtest.Home(t, "empty")
	if err := os.MkdirAll(filepath.Join(e.Home, ".claude", "projects"), 0o700); err != nil {
		t.Fatal(err)
	}
	if bare := Discover(e)[0]; bare.Present {
		t.Errorf("only empty folders in ~/.claude: %+v", bare)
	}
	if err := os.WriteFile(filepath.Join(e.Home, ".claude", "projects", "session.jsonl"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if bare := Discover(e)[0]; !bare.Present || len(bare.Extensions) != 0 || len(bare.Problems) != 0 {
		t.Errorf("only ~/.claude exists: %+v", bare)
	}

	// The servers key holds something else than an object.
	e = envtest.Home(t, "empty")
	if err := os.WriteFile(filepath.Join(e.Home, ".claude.json"), []byte(`{"mcpServers": ["x"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if odd := Discover(e)[0]; !odd.Present || len(odd.Extensions) != 0 {
		t.Errorf("mcpServers as an array: %+v", odd)
	}
}
