package actions_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/actions"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/install"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/knowledge"
	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/writer"
)

// testKey is the key typed in the tests: it must end up in the app's file and nowhere in purrmit's.
const testKey = "sk-test-FIXTURE-SECRET-install"

func fsRequest(e *env.Env) *install.Request {
	ref := knowledge.LookupPackage(launch.Info{Registry: launch.RegistryNpm, Package: "@modelcontextprotocol/server-filesystem"})
	folder := filepath.Join(e.Home, "Notes")
	return &install.Request{ID: "inst-fs", Server: &install.Server{
		Name: install.ServerName("@modelcontextprotocol/server-filesystem", ref),
		Launch: model.Launch{Command: "npx", Args: append([]string{"-y", "@modelcontextprotocol/server-filesystem@2025.8.21"},
			install.FolderArgs(ref, folder)...)},
		Package: launch.Identity{Registry: launch.RegistryNpm, Name: "@modelcontextprotocol/server-filesystem", Version: "2025.8.21", Release: launch.ReleaseExact},
		Vars:    []install.Var{{Name: "NOTES_TOKEN", Value: testKey, Secret: true}, {Name: "NOTES_MODE", Value: "fast"}},
	}}
}

func pypiRequest() *install.Request {
	return &install.Request{ID: "inst-fetch", Server: &install.Server{
		Name:    "fetch-server",
		Launch:  model.Launch{Command: "uvx", Args: []string{"mcp-server-fetch@2025.4.7"}},
		Package: launch.Identity{Registry: launch.RegistryPyPI, Name: "mcp-server-fetch", Version: "2025.4.7", Release: launch.ReleaseExact},
	}}
}

func skillRequest() *install.Request {
	text := []model.BundleFile{
		{Path: "SKILL.md", Data: []byte("---\nname: notes-helper\ndescription: Notes helper.\n---\nUse the notes.\n")},
		{Path: "scripts/run.py", Data: []byte("print('notes')\n")},
	}
	files := append(append([]model.BundleFile(nil), text...), model.BundleFile{Path: "fonts/a.ttf", Data: []byte{0, 1, 2, 3, 0xff}})
	return &install.Request{ID: "inst-skill", Skill: &install.Skill{Name: "notes-helper", Files: files, Text: text}}
}

// installedRecord finds what an install put into app in a fresh scan: a user-level server of
// the request's package and name, or a user skill of its name.
func installedRecord(e *env.Env, app model.ClientID, r *install.Request, name string) *model.Extension {
	for _, res := range inventory.Load(e).Apps {
		if res.Spec.ID != app {
			continue
		}
		for i := range res.Extensions {
			x := &res.Extensions[i]
			if x.Scope != model.ScopeUser || x.Name != name || x.Parent != "" {
				continue
			}
			if r.Skill != nil && x.Kind == model.KindSkill {
				return x
			}
			if r.Server != nil && x.Kind == model.KindLocalServer {
				if id, ok := launch.PackageIdentity(x.Launch); ok && id == r.Server.Package {
					return x
				}
			}
		}
	}
	return nil
}

// stateHolds reports whether any file of purrmit's state folder holds text.
func stateHolds(t *testing.T, e *env.Env, text string) string {
	t.Helper()
	found := ""
	_ = filepath.WalkDir(e.StateDir(), func(path string, d os.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if data, _ := os.ReadFile(path); strings.Contains(string(data), text) {
				found = path
			}
		}
		return nil
	})
	return found
}

// TestInstallEveryHomeAndUndo installs into each fixture home, on the path
// rules of each system, every app takes a server from npm (with a key, a plain variable and a
// folder), one from PyPI and a skill with a binary file; the next scan lists it at the user's
// level with the pinned release; no file of purrmit's holds the key; «Скасувати встановлення»
// leaves every file as it was.
func TestInstallEveryHomeAndUndo(t *testing.T) {
	homes, err := os.ReadDir(filepath.Join(envtest.RepoRoot(t), "tests", "fixtures", "homes"))
	if err != nil {
		t.Fatal(err)
	}
	installed, refused := 0, 0
	for _, goos := range []string{"linux", "darwin", "windows"} {
		for _, home := range homes {
			if !home.IsDir() {
				continue
			}
			t.Run(goos+"/"+home.Name(), func(t *testing.T) {
				e := envtest.Home(t, home.Name(), envtest.OS(goos))
				if err := os.MkdirAll(filepath.Join(e.Home, "Notes"), 0o700); err != nil {
					t.Fatal(err)
				}
				for _, r := range []*install.Request{fsRequest(e), pypiRequest(), skillRequest()} {
					for _, app := range install.Apps {
						if r.Skill != nil && !install.TakesSkills(app) {
							if _, err := actions.PrepareInstall(e, r, app, nil); !errors.Is(err, actions.ErrNotOffered) {
								t.Errorf("%s: a skill offered: %v", app, err)
							}
							continue
						}
						before := snapshot(t, e)
						c, err := actions.PrepareInstall(e, r, app, nil)
						if errors.Is(err, writer.ErrUnsafe) || errors.Is(err, actions.ErrExists) {
							// A broken settings file, a folder of the name: refused, nothing written.
							refused++
							continue
						}
						if err != nil {
							t.Fatalf("%s %s: prepare: %v", app, r.ID, err)
						}
						row, err := c.Apply(e)
						if err != nil {
							t.Fatalf("%s %s: apply: %v", app, r.ID, err)
						}
						installed++
						if row.Install != r.ID || row.Action != store.ActionInstall {
							t.Errorf("%s %s: row %+v", app, r.ID, row)
						}
						got := installedRecord(e, app, r, c.Installed().Name)
						if got == nil {
							t.Fatalf("%s %s: not listed after the install as %q", app, r.ID, c.Installed().Name)
						}
						if r.Server != nil && r.ID == "inst-fs" {
							if l := got.Access[model.LineFiles]; l.Level != model.LevelLimited {
								t.Errorf("%s: files line %+v, want the one folder", app, l)
							}
							raw, _ := os.ReadFile(c.Installed().File)
							if (app == install.VSCode) == strings.Contains(string(raw), testKey) {
								t.Errorf("%s: key in the file: %v (VS Code never gets it)", app, strings.Contains(string(raw), testKey))
							}
						}
						if p := stateHolds(t, e, testKey); p != "" {
							t.Fatalf("%s: the key is in purrmit's %s", app, p)
						}
						rows, err := actions.InstallRows(e, r.ID)
						if err != nil || len(rows) != 1 {
							t.Fatalf("%s: rows of the install %v %v", app, rows, err)
						}
						u, err := actions.PrepareUndo(e, rows[0].ID, false)
						if err != nil {
							t.Fatalf("%s %s: undo: %v", app, r.ID, err)
						}
						if _, err := u.Apply(e); err != nil {
							t.Fatalf("%s %s: undo apply: %v", app, r.ID, err)
						}
						sameFiles(t, string(app)+" "+r.ID, before, snapshot(t, e))
						if installedRecord(e, app, r, c.Installed().Name) != nil {
							t.Errorf("%s %s: still listed after the undo", app, r.ID)
						}
					}
				}
			})
		}
	}
	if installed == 0 {
		t.Fatal("nothing was installed")
	}
	t.Logf("installed %d, refused %d", installed, refused)
}

func applyInstall(t *testing.T, e *env.Env, r *install.Request, app model.ClientID, replace *model.Extension) (*actions.Change, store.HistoryRow) {
	t.Helper()
	c, err := actions.PrepareInstall(e, r, app, replace)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	row, err := c.Apply(e)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	return c, row
}

// Another release of the package is replaced in place with its key kept. Undo gives the
// bytes back.
func TestInstallReplacesAnotherRelease(t *testing.T) {
	e, path, content := setup(t, `{
  "mcpServers": {
    "fs": {"command": "npx", "args": ["-y", "@modelcontextprotocol/server-filesystem@2025.1.1", "HOME/Notes"], "env": {"NOTES_TOKEN": "mine"}},
    "fetch": {"command": "uvx", "args": ["--from", "mcp-server-fetch==1.0.0", "mcp-server-fetch"]}
  }
}
`)
	for _, tc := range []struct {
		name string
		r    *install.Request
		want string
	}{
		{"fs", fsRequest(e), `"@modelcontextprotocol/server-filesystem@2025.8.21"`},
		{"fetch", pypiRequest(), `"mcp-server-fetch==2025.4.7"`},
	} {
		ext := mustFind(t, e, tc.name)
		st := install.ServerStatus(claudeCode(t, e), tc.r.Server.Package)
		if st.State != install.Replace || st.Record.ID != ext.ID {
			t.Fatalf("%s: status %+v", tc.name, st)
		}
		c, row := applyInstall(t, e, tc.r, install.ClaudeCode, st.Record)
		got := readFile(t, path)
		if !strings.Contains(got, tc.want) || c.Installed().Name != tc.name || row.How != store.HowArgs {
			t.Fatalf("%s: after replace %s\n%s", tc.name, row.How, got)
		}
		if !strings.Contains(got, `"NOTES_TOKEN": "mine"`) {
			t.Fatalf("the key the user had is gone:\n%s", got)
		}
		if st := install.ServerStatus(claudeCode(t, e), tc.r.Server.Package); st.State != install.Same {
			t.Fatalf("%s: after replace %+v", tc.name, st)
		}
		undo(t, e, row.ID, false)
		if got := readFile(t, path); got != content {
			t.Fatalf("%s: after undo:\n%s", tc.name, got)
		}
	}
}

func claudeCode(t *testing.T, e *env.Env) *clients.AppResult {
	t.Helper()
	for _, app := range inventory.Load(e).Apps {
		if app.Spec.ID == install.ClaudeCode {
			return &app
		}
	}
	t.Fatal("no Claude Code")
	return nil
}

// A name another entry holds gets the next free one.
func TestInstallTakesTheNextFreeName(t *testing.T) {
	e, path, _ := setup(t, `{"mcpServers": {"filesystem": {"command": "node", "args": ["x.js"]}, "filesystem-2": {"command": "node", "args": ["y.js"]}}}`)
	c, _ := applyInstall(t, e, fsRequest(e), install.ClaudeCode, nil)
	if c.Installed().Name != "filesystem-3" || !strings.Contains(readFile(t, path), `"filesystem-3"`) {
		t.Fatalf("name %q:\n%s", c.Installed().Name, readFile(t, path))
	}
}

// Removing an entry changed since install requires confirmation. «Прибрати все одно» deletes it.
func TestInstallUndoOfAChangedEntry(t *testing.T) {
	e, path, content := setup(t, `{"mcpServers": {}}`)
	_, row := applyInstall(t, e, fsRequest(e), install.ClaudeCode, nil)
	// Changing a key value leaves the masked digest unchanged.
	data := strings.Replace(readFile(t, path), testKey, "another-key", 1)
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := actions.PrepareUndo(e, row.ID, false); err != nil {
		t.Fatalf("a new key value is not a change: %v", err)
	}
	data = strings.Replace(data, `"fast"`, `"slow"`, 1)
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := actions.PrepareUndo(e, row.ID, false); !errors.Is(err, actions.ErrConflict) {
		t.Fatalf("changed since: %v", err)
	}
	undo(t, e, row.ID, true)
	if got := readFile(t, path); !sameTree(parse(t, got), parse(t, content)) {
		t.Fatalf("after undo:\n%s", got)
	}
}

// VS Code gets an input that prompts for the key. The install never writes its value.
// The install reuses an input of the same ID and shape. Undo removes only what the
// install added.
func TestInstallVSCodeInputs(t *testing.T) {
	e := envtest.Home(t, "")
	path := filepath.Join(e.Home, ".config", "Code", "User", "mcp.json")
	content := `{
  // mine
  "inputs": [
    {"type": "promptString", "id": "filesystem-NOTES_TOKEN", "description": "old", "password": true},
    {"type": "promptString", "id": "other", "description": "x"}
  ],
  "servers": {}
}
`
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	_, row := applyInstall(t, e, fsRequest(e), install.VSCode, nil)
	got := readFile(t, path)
	if strings.Contains(got, testKey) || !strings.Contains(got, `"NOTES_TOKEN": "${input:filesystem-NOTES_TOKEN}"`) || strings.Count(got, `"id": "filesystem-NOTES_TOKEN"`) != 1 {
		t.Fatalf("after install:\n%s", got)
	}
	undo(t, e, row.ID, false)
	// The map emptied by undo retains the line break added during install. It represents the same
	// tree, not the same bytes.
	if got := readFile(t, path); !sameTree(parseC(t, got), parseC(t, content)) {
		t.Fatalf("after undo:\n%s", got)
	}
	// An input of that id that is not a hidden prompt: the install takes the next id, and its
	// undo removes that one alone.
	clash := strings.Replace(content, `"description": "old", "password": true`, `"description": "old"`, 1)
	if err := os.WriteFile(path, []byte(clash), 0o600); err != nil {
		t.Fatal(err)
	}
	_, row = applyInstall(t, e, fsRequest(e), install.VSCode, nil)
	if got := readFile(t, path); !strings.Contains(got, `"id": "filesystem-NOTES_TOKEN-2"`) {
		t.Fatalf("after install over a clash:\n%s", got)
	}
	undo(t, e, row.ID, false)
	if got := readFile(t, path); !sameTree(parseC(t, got), parseC(t, clash)) {
		t.Fatalf("after undo:\n%s", got)
	}
}

// The install writes the whole skill. Undo moves it into purrmit's store and keeps it there
// until its row expires; a file the user edited since asks first.
func TestInstallSkillAndItsUndo(t *testing.T) {
	e := envtest.Home(t, "")
	r := skillRequest()
	c, row := applyInstall(t, e, r, install.ClaudeCode, nil)
	dir := c.Installed().File
	if data, err := os.ReadFile(filepath.Join(dir, "fonts", "a.ttf")); err != nil || string(data) != "\x00\x01\x02\x03\xff" {
		t.Fatalf("binary file: %q %v", data, err)
	}
	for _, f := range []string{"SKILL.md", "scripts/run.py"} {
		info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f)))
		if err != nil || info.Mode().Perm()&0o111 != 0 {
			t.Fatalf("%s: %v %v", f, err, info)
		}
	}
	entries, _ := os.ReadDir(filepath.Dir(dir))
	if len(entries) != 1 {
		t.Fatalf("left in the skill folder: %v", entries)
	}
	if _, err := actions.PrepareInstall(e, r, install.ClaudeCode, nil); !errors.Is(err, actions.ErrExists) {
		t.Fatalf("installed twice: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("edited"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := actions.PrepareUndo(e, row.ID, false); !errors.Is(err, actions.ErrConflict) {
		t.Fatalf("edited since: %v", err)
	}
	undo(t, e, row.ID, true)
	if _, err := os.Lstat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("still there: %v", err)
	}
	// Another change sweeps the store: the folder the undo moved is kept with its row.
	_, other := applyInstall(t, e, pypiRequest(), install.ClaudeCode, nil)
	undo(t, e, other.ID, false)
	moved, _ := os.ReadDir(filepath.Join(e.StateDir(), "moved"))
	if len(moved) != 1 {
		t.Fatalf("moved folders: %v", moved)
	}
	// So does the cleanup at the next start: that undo's copy names the folder.
	actions.Tidy(e)
	if moved, _ := os.ReadDir(filepath.Join(e.StateDir(), "moved")); len(moved) != 1 {
		t.Fatalf("moved folders after the cleanup: %v", moved)
	}
}

// A Codex config that is not there is created with the server; the undo leaves it empty.
func TestInstallIntoAMissingCodexConfig(t *testing.T) {
	e := envtest.Home(t, "")
	c, row := applyInstall(t, e, fsRequest(e), install.Codex, nil)
	got := readFile(t, c.Installed().File)
	if !strings.Contains(got, "[mcp_servers.filesystem]\n") || !strings.Contains(got, "[mcp_servers.filesystem.env]\nNOTES_TOKEN = \""+testKey+"\"\nNOTES_MODE = \"fast\"\n") {
		t.Fatalf("config.toml:\n%s", got)
	}
	undo(t, e, row.ID, false)
	if got := strings.TrimSpace(readFile(t, c.Installed().File)); got != "" {
		t.Fatalf("after undo: %q", got)
	}
}

func parseC(t *testing.T, text string) *formats.Node {
	t.Helper()
	doc, err := formats.Parse([]byte(text), formats.JSONC)
	if err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	return doc.Root
}
