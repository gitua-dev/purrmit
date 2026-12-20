package clients

import (
	"reflect"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
)

const desktopFile = "claude_desktop_config.json"

var desktopBasic = []string{
	"local-server filesystem enabled user | npx -y @modelcontextprotocol/server-filesystem@2.4.1 /Users/username/Desktop /Users/username/Downloads",
	// Claude Desktop has no reference syntax: a value that looks like one is still a literal.
	"local-server github enabled user | npx -y @modelcontextprotocol/server-github GITHUB_PERSONAL_ACCESS_TOKEN=lit LOOKS_LIKE_A_REFERENCE=lit",
	"local-server quick-notes enabled user | /usr/local/bin/quick-notes --dir /home/username/Notes",
}

func TestRegistryOrder(t *testing.T) {
	want := []string{"Claude Code", "Claude Desktop", "VS Code", "Codex"}
	if got := Names(); len(got) < len(want) || !reflect.DeepEqual(got[:len(want)], want) {
		t.Errorf("display order = %v, want it to start with %v", got, want)
	}
}

func TestDiscoverClaudeDesktop(t *testing.T) {
	e := envtest.Home(t, "claude-desktop-basic")
	res := discoverApp(t, e, "claude-desktop")
	if !res.Present || len(res.Problems) != 0 {
		t.Fatalf("present %v, problems %v", res.Present, res.Problems)
	}
	if got := describeAll(res.Extensions); !reflect.DeepEqual(got, desktopBasic) {
		t.Errorf("records:\n got %q\nwant %q", got, desktopBasic)
	}
	file := at(e, ".config/Claude/"+desktopFile)
	for _, ext := range res.Extensions {
		if ext.Client != "claude-desktop" || ext.File != file || !strings.HasPrefix(ext.ID, "claude-desktop|user|~/.config/Claude/"+desktopFile+"|") {
			t.Errorf("%s: client %q file %q id %q", ext.Name, ext.Client, ext.File, ext.ID)
		}
	}
	if st, ok := lookedAt(res, file); !ok || st != LookFound {
		t.Errorf("looked = %+v", res.Looked)
	}
	// The apps do not see each other's files.
	if other := discoverApp(t, e, "claude-code"); other.Present || len(other.Extensions) != 0 {
		t.Errorf("Claude Code found something in a Desktop-only home: %+v", other)
	}
}

// Each system keeps the file at its own place. The same real sample is moved there, and the
// other systems' places must stay empty.
func TestClaudeDesktopPathPerSystem(t *testing.T) {
	tests := []struct {
		name string
		opts []envtest.Option
		to   string // relative to the home
	}{
		{"linux", nil, ".config/Claude/" + desktopFile},
		{"linux with XDG_CONFIG_HOME", []envtest.Option{envtest.Var("XDG_CONFIG_HOME", "{home}/xdg")}, "xdg/Claude/" + desktopFile},
		{"macOS", []envtest.Option{envtest.OS("darwin")}, "Library/Application Support/Claude/" + desktopFile},
		{"windows, classic installer", []envtest.Option{envtest.OS("windows")}, "AppData/Roaming/Claude/" + desktopFile},
		{"windows with a moved APPDATA", []envtest.Option{envtest.OS("windows"), envtest.Var("APPDATA", "{home}/Roaming2")}, "Roaming2/Claude/" + desktopFile},
		{"windows, Store install", []envtest.Option{envtest.OS("windows")}, "AppData/Local/Packages/Claude_pzs8sxrjxfjjc/LocalCache/Roaming/Claude/" + desktopFile},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := envtest.Home(t, "claude-desktop-basic", tt.opts...)
			if tt.to != ".config/Claude/"+desktopFile {
				move(t, e, ".config/Claude/"+desktopFile, tt.to)
			}
			res := discoverApp(t, e, "claude-desktop")
			if !res.Present || len(res.Problems) != 0 {
				t.Fatalf("present %v, problems %v", res.Present, res.Problems)
			}
			if got := describeAll(res.Extensions); !reflect.DeepEqual(got, desktopBasic) {
				t.Errorf("records: %q", got)
			}
			if st, ok := lookedAt(res, at(e, tt.to)); !ok || st != LookFound {
				t.Errorf("the file was not looked at where it lives: %+v", res.Looked)
			}
		})
	}
}

// A layout of another system is not read: the file must be where this system keeps it.
func TestClaudeDesktopIgnoresOtherSystemsLayout(t *testing.T) {
	for _, goos := range []string{"darwin", "windows"} {
		e := envtest.Home(t, "claude-desktop-basic", envtest.OS(goos))
		res := discoverApp(t, e, "claude-desktop")
		if len(res.Extensions) != 0 {
			t.Errorf("%s: read the Linux layout: %q", goos, describeAll(res.Extensions))
		}
	}
}

func TestClaudeDesktopStoreInstall(t *testing.T) {
	const pkgs = "AppData/Local/Packages/"
	const tail = "/LocalCache/Roaming/Claude/" + desktopFile

	// Both places on one machine: both are read, each record names its own file.
	e := envtest.Home(t, "claude-desktop-basic", envtest.OS("windows"))
	classic := "AppData/Roaming/Claude/" + desktopFile
	store := pkgs + "Claude_pzs8sxrjxfjjc" + tail
	move(t, e, ".config/Claude/"+desktopFile, classic)
	write(t, e, at(e, store), `{"mcpServers": {"only-in-store": {"command": "node"}}}`)
	res := discoverApp(t, e, "claude-desktop")
	files := map[string]string{}
	for _, ext := range res.Extensions {
		files[ext.Name] = ext.File
	}
	if len(res.Extensions) != 4 || files["only-in-store"] != at(e, store) || files["filesystem"] != at(e, classic) {
		t.Errorf("classic and Store together: %v", files)
	}
	for _, p := range []string{classic, store} {
		if st, ok := lookedAt(res, at(e, p)); !ok || st != LookFound {
			t.Errorf("%s not looked at: %+v", p, res.Looked)
		}
	}

	// A Store package without a config file: the app is present, the missing file is recorded.
	e = envtest.Home(t, "empty", envtest.OS("windows"))
	write(t, e, at(e, pkgs+"Claude_pzs8sxrjxfjjc/LocalState/other.txt"), "x")
	res = discoverApp(t, e, "claude-desktop")
	if !res.Present || len(res.Extensions) != 0 || len(res.Problems) != 0 {
		t.Errorf("package without a config: %+v", res)
	}
	if st, ok := lookedAt(res, at(e, pkgs+"Claude_pzs8sxrjxfjjc"+tail)); !ok || st != LookMissing {
		t.Errorf("looked = %+v", res.Looked)
	}

	// Only the "Claude_" prefix matches; nothing else of Packages is opened.
	e = envtest.Home(t, "empty", envtest.OS("windows"))
	for _, name := range []string{"NotClaude_x", "ClaudeCode_x", "Microsoft.Windows_x", "claude_lowercase"} {
		write(t, e, at(e, pkgs+name+tail), `{"mcpServers": {"s": {"command": "node"}}}`)
	}
	res = discoverApp(t, e, "claude-desktop")
	if len(res.Extensions) != 1 || res.Extensions[0].File != at(e, pkgs+"claude_lowercase"+tail) {
		t.Errorf("prefix match: %q", describeAll(res.Extensions))
	}
	for _, l := range res.Looked {
		if strings.Contains(l.Path, "NotClaude") || strings.Contains(l.Path, "ClaudeCode") || strings.Contains(l.Path, "Microsoft") {
			t.Errorf("looked into a package that is not Claude's: %s", l.Path)
		}
	}

	// The Packages folder is a Windows thing: elsewhere it is not even listed.
	e = envtest.Home(t, "empty", envtest.OS("darwin"))
	write(t, e, at(e, pkgs+"Claude_x"+tail), `{"mcpServers": {"s": {"command": "node"}}}`)
	res = discoverApp(t, e, "claude-desktop")
	if len(res.Extensions) != 0 || res.Present {
		t.Errorf("Store layout read on macOS: %+v", res)
	}

	// No Packages folder at all.
	e = envtest.Home(t, "empty", envtest.OS("windows"))
	res = discoverApp(t, e, "claude-desktop")
	if st, ok := lookedAt(res, at(e, "AppData/Local/Packages")); res.Present || !ok || st != LookMissing {
		t.Errorf("empty Windows home: %+v", res)
	}
}

func TestClaudeDesktopStates(t *testing.T) {
	absent := discoverApp(t, envtest.Home(t, "empty"), "claude-desktop")
	if absent.Present || len(absent.Extensions) != 0 || len(absent.Problems) != 0 {
		t.Errorf("no app: %+v", absent)
	}
	if len(absent.Looked) != 1 || absent.Looked[0].Status != LookMissing {
		t.Errorf("the missing file is looked at and recorded: %+v", absent.Looked)
	}

	empty := discoverApp(t, envtest.Home(t, "claude-desktop-empty"), "claude-desktop")
	if !empty.Present || len(empty.Extensions) != 0 || len(empty.Problems) != 0 {
		t.Errorf("installed, no servers: %+v", empty)
	}

	// Only the folder exists: empty, it is no trace; with a file of the
	// app in it, the app is installed and has nothing.
	e := envtest.Home(t, "empty")
	if err := e.MkdirAll(at(e, ".config/Claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	if bare := discoverApp(t, e, "claude-desktop"); bare.Present {
		t.Errorf("only an empty folder: %+v", bare)
	}
	write(t, e, at(e, ".config/Claude/Preferences"), "{}")
	if bare := discoverApp(t, e, "claude-desktop"); !bare.Present || len(bare.Extensions) != 0 || len(bare.Problems) != 0 {
		t.Errorf("only the folder: %+v", bare)
	}

	// A comma is missing at the end of line 6; the parser stops at line 7.
	e = envtest.Home(t, "claude-desktop-broken")
	broken := discoverApp(t, e, "claude-desktop")
	if !broken.Present || len(broken.Extensions) != 0 {
		t.Errorf("broken config: %+v", broken)
	}
	if want := []Problem{{File: at(e, ".config/Claude/"+desktopFile), Line: 7}}; !reflect.DeepEqual(broken.Problems, want) {
		t.Errorf("problems = %+v, want %+v", broken.Problems, want)
	}
	if st, _ := lookedAt(broken, at(e, ".config/Claude/"+desktopFile)); st != LookBroken {
		t.Errorf("looked = %+v", broken.Looked)
	}

	// A folder where the file should be.
	e = envtest.Home(t, "empty")
	if err := e.MkdirAll(at(e, ".config/Claude/"+desktopFile), 0o700); err != nil {
		t.Fatal(err)
	}
	odd := discoverApp(t, e, "claude-desktop")
	if !odd.Present || len(odd.Problems) != 1 || odd.Problems[0].Line != 0 {
		t.Errorf("directory instead of a file: %+v", odd)
	}

	// "mcpServers" holds something else than an object.
	e = envtest.Home(t, "empty")
	write(t, e, at(e, ".config/Claude/"+desktopFile), `{"mcpServers": ["x"]}`)
	if odd := discoverApp(t, e, "claude-desktop"); !odd.Present || len(odd.Extensions) != 0 || len(odd.Problems) != 0 {
		t.Errorf("mcpServers as an array: %+v", odd)
	}
}

func TestClaudeDesktopEdgeCases(t *testing.T) {
	res := discoverApp(t, envtest.Home(t, "claude-desktop-edge"), "claude-desktop")
	if len(res.Extensions) != 2 {
		t.Fatalf("records: %q", describeAll(res.Extensions))
	}
	long, escaped := res.Extensions[0], res.Extensions[1]
	if n := len([]rune(long.Name)); n < 150 || !strings.HasPrefix(long.Name, "дуже-довга") {
		t.Errorf("a long name is kept whole: %d runes", n)
	}
	if escaped.Name != "escaperedtxt.exe" {
		t.Errorf("terminal escapes and direction overrides are stripped from the name: %q", escaped.Name)
	}
	// The arguments stay as written for the checks, marked as hiding characters.
	if got := escaped.Launch.Args; !reflect.DeepEqual(got, []string{"a\ab"}) || !escaped.Launch.Concealed {
		t.Errorf("args = %q, concealed %v", got, escaped.Launch.Concealed)
	}
	for _, ext := range res.Extensions {
		if ext.Kind != model.KindLocalServer || ext.State != model.StateEnabled {
			t.Errorf("%s: %s %s", ext.Name, ext.Kind.Code(), ext.State.Code())
		}
	}
}

func TestClaudeDesktopNoSecretsInRecords(t *testing.T) {
	res := discoverApp(t, envtest.Home(t, "claude-desktop-basic"), "claude-desktop")
	var out strings.Builder
	for _, ext := range res.Extensions {
		out.WriteString(asText(t, ext))
	}
	envtest.AssertNoSecrets(t, "records", out.String())
}
