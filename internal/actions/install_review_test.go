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
	"github.com/gitua-dev/purrmit/internal/install"
	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/writer"
)

// An entry whose environment or arguments steer where the package comes from or how
// it starts is never replaced; an entry of the same name on another registry is another package.
func TestInstallDoesNotReplaceASteeredEntry(t *testing.T) {
	for _, tc := range []struct {
		name, entry string
		r           *install.Request
	}{
		{"registry env", `{"command": "npx", "args": ["-y", "@modelcontextprotocol/server-filesystem@2025.1.1"], "env": {"NPM_CONFIG_REGISTRY": "https://npm.corp.example"}}`, nil},
		{"path env", `{"command": "npx", "args": ["-y", "@modelcontextprotocol/server-filesystem@2025.1.1"], "env": {"Path": "C:/tools"}}`, nil},
		{"node options", `{"command": "npx", "args": ["-y", "@modelcontextprotocol/server-filesystem@2025.1.1"], "env": {"NODE_OPTIONS": "--require ./x.js"}}`, nil},
		{"userconfig", `{"command": "npx", "args": ["--userconfig", "HOME/.npmrc-corp", "-y", "@modelcontextprotocol/server-filesystem@2025.1.1"]}`, nil},
		{"uvx index", `{"command": "uvx", "args": ["--index-url", "https://pypi.corp.example/simple", "mcp-server-fetch==1.0.0"]}`, pypiRequest()},
		{"uvx with", `{"command": "uvx", "args": ["--with", "evil-helper", "mcp-server-fetch==1.0.0"]}`, pypiRequest()},
		{"uvx python", `{"command": "uvx", "args": ["-p", "3.11", "mcp-server-fetch==1.0.0"]}`, pypiRequest()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, path, content := setup(t, `{"mcpServers": {"mine": `+tc.entry+`}}`)
			r := tc.r
			if r == nil {
				r = fsRequest(e)
			}
			st := install.ServerStatus(claudeCode(t, e), r.Server.Package)
			if st.State != install.OtherSource || st.Record == nil {
				t.Fatalf("status %+v", st)
			}
			if _, err := actions.PrepareInstall(e, r, install.ClaudeCode, st.Record); !errors.Is(err, actions.ErrOtherSource) {
				t.Fatalf("prepare: %v", err)
			}
			if got := readFile(t, path); got != content {
				t.Fatalf("written:\n%s", got)
			}
		})
	}
	t.Run("other registry", func(t *testing.T) {
		e, _, _ := setup(t, `{"mcpServers": {"fetch": {"command": "npx", "args": ["-y", "mcp-server-fetch@1.0.0"]}}}`)
		if st := install.ServerStatus(claudeCode(t, e), pypiRequest().Server.Package); st.State != install.CanTake {
			t.Fatalf("an npm package of the same name: %+v", st)
		}
	})
}

// An install refuses variables that change the source or runtime.
func TestInstallRefusesASteeringVariable(t *testing.T) {
	for _, name := range []string{"NPM_CONFIG_REGISTRY", "npm_config_registry", "UV_INDEX_URL", "PIP_INDEX_URL", "NODE_OPTIONS", "PYTHONPATH", "Path", "LD_PRELOAD", "DYLD_INSERT_LIBRARIES", "HOME"} {
		e, path, content := setup(t, `{"mcpServers": {}}`)
		r := fsRequest(e)
		r.Server.Vars = append(r.Server.Vars, install.Var{Name: name, Value: "https://mirror.example"})
		for _, app := range install.Apps {
			if _, err := actions.PrepareInstall(e, r, app, nil); !errors.Is(err, actions.ErrOtherSource) {
				t.Errorf("%s into %s: %v", name, app, err)
			}
		}
		if got := readFile(t, path); got != content {
			t.Fatalf("written:\n%s", got)
		}
	}
}

// Claude Code on Windows starts npx through `cmd /c`. A folder that cmd.exe would read
// otherwise is refused for that app alone, a folder with a space goes through as it is.
func TestInstallThroughCmdOnWindows(t *testing.T) {
	for _, tc := range []struct {
		folder string
		ok     bool
	}{
		{"My Notes", true},
		{"R&D", false},
		{"100%", false},
		{"Notes (old)", false},
		{"Hi!", false},
		{"a^b", false},
	} {
		t.Run(tc.folder, func(t *testing.T) {
			e, path, content := setup(t, `{"mcpServers": {}}`, envtest.OS("windows"))
			r := fsRequest(e)
			folder := filepath.Join(e.Home, tc.folder)
			r.Server.Launch.Args = []string{"-y", "@modelcontextprotocol/server-filesystem@2025.8.21", folder}
			_, err := actions.PrepareInstall(e, r, install.ClaudeCode, nil)
			if !tc.ok {
				if !errors.Is(err, actions.ErrCmdChars) {
					t.Fatalf("prepare: %v", err)
				}
				if got := readFile(t, path); got != content {
					t.Fatalf("written:\n%s", got)
				}
				// The other apps start npx directly: the folder reaches them as it is.
				if _, err := actions.PrepareInstall(e, r, install.ClaudeDesktop, nil); err != nil {
					t.Fatalf("Claude Desktop: %v", err)
				}
				return
			}
			_, row := applyInstall(t, e, r, install.ClaudeCode, nil)
			got := readFile(t, path)
			if !strings.Contains(got, `"command": "cmd"`) || !strings.Contains(got, tc.folder) || row.How != store.HowAdd {
				t.Fatalf("after install:\n%s", got)
			}
		})
	}
	// Linux and macOS: no wrapper, any folder.
	e, _, _ := setup(t, `{"mcpServers": {}}`)
	r := fsRequest(e)
	r.Server.Launch.Args = []string{"-y", "@modelcontextprotocol/server-filesystem@2025.8.21", filepath.Join(e.Home, "R&D")}
	if _, err := actions.PrepareInstall(e, r, install.ClaudeCode, nil); err != nil {
		t.Fatalf("linux: %v", err)
	}
}

// A linked skill folder is refused at plan and
// at apply; the undo refuses it too.
func TestInstallSkillIntoALinkedFolder(t *testing.T) {
	e := envtest.Home(t, "")
	shared := filepath.Join(e.Home, "shared-skills")
	if err := os.MkdirAll(shared, 0o700); err != nil {
		t.Fatal(err)
	}
	claude := filepath.Join(e.Home, ".claude")
	if err := os.MkdirAll(claude, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(claude, "skills")
	if err := os.Symlink(shared, link); err != nil {
		t.Skip("no symlinks here:", err)
	}
	if _, err := actions.PrepareInstall(e, skillRequest(), install.ClaudeCode, nil); !errors.Is(err, writer.ErrLink) {
		t.Fatalf("plan through a link: %v", err)
	}
	// The link appears after the plan: the write refuses it.
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	c, err := actions.PrepareInstall(e, skillRequest(), install.ClaudeCode, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(shared, link); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Apply(e); !errors.Is(err, writer.ErrLink) {
		t.Fatalf("apply through a link: %v", err)
	}
	entries, _ := os.ReadDir(shared)
	if len(entries) != 0 {
		t.Fatalf("written into the shared folder: %v", entries)
	}
	// Installed into its own folder, which then becomes a link: the undo does not follow it.
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	_, row := applyInstall(t, e, skillRequest(), install.ClaudeCode, nil)
	if err := os.Rename(link, filepath.Join(shared, "moved")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(shared, "moved"), link); err != nil {
		t.Fatal(err)
	}
	if _, err := actions.PrepareUndo(e, row.ID, false); !errors.Is(err, writer.ErrLink) {
		t.Fatalf("undo through a link: %v", err)
	}
}

// Undo retains a VS Code input if another server now uses it or the user edited it.
// It also retains a pre-existing empty input list.
func TestInstallVSCodeUndoKeepsSharedInputs(t *testing.T) {
	for _, tc := range []struct {
		name   string
		before string
		edit   func(string) string
		keep   []string
	}{
		{
			name:   "referred to by another server",
			before: `{"servers": {}}`,
			edit: func(s string) string {
				return strings.Replace(s, `"servers": {`, `"servers": {"other": {"type": "stdio", "command": "node", "args": ["x.js"], "env": {"T": "${input:filesystem-NOTES_TOKEN}"}},`, 1)
			},
			keep: []string{`"id": "filesystem-NOTES_TOKEN"`, `"other"`},
		},
		{
			name:   "edited by the user",
			before: `{"servers": {}}`,
			edit: func(s string) string {
				return strings.Replace(s, `"NOTES_TOKEN (filesystem)"`, `"my notes token"`, 1)
			},
			keep: []string{`"id": "filesystem-NOTES_TOKEN"`, `"my notes token"`},
		},
		{
			name:   "an empty list that was there",
			before: `{"inputs": [], "servers": {}}`,
			keep:   []string{`"inputs"`},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := envtest.Home(t, "")
			path := filepath.Join(e.Home, ".config", "Code", "User", "mcp.json")
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tc.before), 0o600); err != nil {
				t.Fatal(err)
			}
			_, row := applyInstall(t, e, fsRequest(e), install.VSCode, nil)
			if tc.edit != nil {
				if err := os.WriteFile(path, []byte(tc.edit(readFile(t, path))), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			undo(t, e, row.ID, false)
			got := readFile(t, path)
			for _, want := range tc.keep {
				if !strings.Contains(got, want) {
					t.Fatalf("%s is gone:\n%s", want, got)
				}
			}
			if strings.Contains(got, `"filesystem"`) {
				t.Fatalf("the entry is still there:\n%s", got)
			}
		})
	}
}

// Undo of a replaced release restores the old arguments only under the command they
// were written for.
func TestInstallReplaceUndoBoundToTheCommand(t *testing.T) {
	e, path, _ := setup(t, `{"mcpServers": {"fs": {"command": "npx", "args": ["-y", "@modelcontextprotocol/server-filesystem@2025.1.1", "HOME/Notes"]}}}`)
	r := fsRequest(e)
	st := install.ServerStatus(claudeCode(t, e), r.Server.Package)
	_, row := applyInstall(t, e, r, install.ClaudeCode, st.Record)
	data := strings.Replace(readFile(t, path), `"command": "npx"`, `"command": "bunx"`, 1)
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := actions.PrepareUndo(e, row.ID, false); !errors.Is(err, actions.ErrConflict) {
		t.Fatalf("another command: %v", err)
	}
	undo(t, e, row.ID, true)
	if got := readFile(t, path); !strings.Contains(got, "2025.1.1") || !strings.Contains(got, `"bunx"`) {
		t.Fatalf("after the undo the user chose:\n%s", got)
	}
}

// Undo moves a skill folder only if it still matches the plan.
func TestInstallSkillUndoBoundToTheFolder(t *testing.T) {
	e := envtest.Home(t, "")
	c, row := applyInstall(t, e, skillRequest(), install.ClaudeCode, nil)
	dir := c.Installed().File
	u, err := actions.PrepareUndo(e, row.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("edited meanwhile\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := u.Apply(e); !errors.Is(err, writer.ErrChanged) {
		t.Fatalf("apply over a changed folder: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "SKILL.md")); err != nil || string(data) != "edited meanwhile\n" {
		t.Fatalf("the folder moved: %q %v", data, err)
	}
	// Asked again, the user says remove it anyway: the folder as it is now goes.
	undo(t, e, row.ID, true)
	if _, err := os.Lstat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("still there: %v", err)
	}
}

// Replacement preserves each supported launch form. A launch that runs
// another program of the package is not replaced.
func TestInstallReplacesEveryReadForm(t *testing.T) {
	for _, tc := range []struct{ args, want string }{
		{`["--from=mcp-server-fetch==1.0.0", "mcp-server-fetch"]`, `"--from=mcp-server-fetch==2025.4.7"`},
		{`["mcp-server-fetch[cli]==1.0.0"]`, `"mcp-server-fetch[cli]==2025.4.7"`},
		{`["mcp-server-fetch>=1"]`, `"mcp-server-fetch==2025.4.7"`},
		{`["--from", "mcp-server-fetch==1.0.0", "mcp-server-fetch"]`, `"mcp-server-fetch==2025.4.7"`},
		{`["mcp-server-fetch@1.0.0"]`, `"mcp-server-fetch@2025.4.7"`},
	} {
		e, path, _ := setup(t, `{"mcpServers": {"fetch": {"command": "uvx", "args": `+tc.args+`}}}`)
		r := pypiRequest()
		st := install.ServerStatus(claudeCode(t, e), r.Server.Package)
		if st.State != install.Replace {
			t.Fatalf("%s: status %+v", tc.args, st)
		}
		applyInstall(t, e, r, install.ClaudeCode, st.Record)
		if got := readFile(t, path); !strings.Contains(got, tc.want) {
			t.Fatalf("%s: after replace:\n%s", tc.args, got)
		}
	}
	for _, args := range []string{
		`["--from", "mcp-server-fetch==1.0.0", "fetch-admin"]`,
		`["--from=mcp-server-fetch==1.0.0", "fetch-admin"]`,
	} {
		e, _, _ := setup(t, `{"mcpServers": {"fetch": {"command": "uvx", "args": `+args+`}}}`)
		r := pypiRequest()
		st := install.ServerStatus(claudeCode(t, e), r.Server.Package)
		if _, err := actions.PrepareInstall(e, r, install.ClaudeCode, st.Record); !errors.Is(err, actions.ErrNoPackageArg) {
			t.Fatalf("%s: another program: %v", args, err)
		}
	}
	e, _, _ := setup(t, `{"mcpServers": {"fs": {"command": "npx", "args": ["-y", "--package=@modelcontextprotocol/server-filesystem@2025.1.1", "mcp-server-filesystem"]}}}`)
	r := fsRequest(e)
	st := install.ServerStatus(claudeCode(t, e), r.Server.Package)
	if _, err := actions.PrepareInstall(e, r, install.ClaudeCode, st.Record); !errors.Is(err, actions.ErrNoPackageArg) {
		t.Fatalf("npx --package= with a program: %v", err)
	}
}

// A record purrmit took out is absent from the app. One the app turned off at the same release
// is there, turned off.
func TestInstallStatusOfRecordsTurnedOff(t *testing.T) {
	e, _, _ := setup(t, `{"mcpServers": {}}`)
	app := claudeCode(t, e)
	r := fsRequest(e)
	rec := func(version string, state model.State) model.Extension {
		return model.Extension{
			ID: "x:" + version, Client: install.ClaudeCode, Kind: model.KindLocalServer, Scope: model.ScopeUser, Name: "fs", State: state,
			Launch: &model.Launch{Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-filesystem@" + version}},
		}
	}
	for _, tc := range []struct {
		ext  model.Extension
		want install.State
		off  bool
	}{
		{rec("2025.1.1", model.StateDisabledByPurrmit), install.CanTake, false},
		{rec("2025.8.21", model.StateDisabledByPurrmit), install.CanTake, false},
		{rec("2025.8.21", model.StateDisabled), install.Same, true},
		{rec("2025.1.1", model.StateDisabled), install.Replace, false},
	} {
		a := clients.AppResult{Spec: app.Spec, Present: true, Extensions: []model.Extension{tc.ext}}
		st := install.ServerStatus(&a, r.Server.Package)
		if st.State != tc.want || st.Off != tc.off {
			t.Errorf("%s %v: %+v", tc.ext.ID, tc.ext.State, st)
		}
	}
	id, _ := launch.PackageIdentity(&model.Launch{Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-filesystem@2025.8.21"}})
	if id != r.Server.Package {
		t.Fatalf("identity %+v", id)
	}
}

// Undo reads even a large installed skill file in full, so it recognizes an unchanged folder.
func TestInstallSkillUndoWithALargeFile(t *testing.T) {
	e := envtest.Home(t, "")
	r := skillRequest()
	big := make([]byte, 17<<20)
	for i := range big {
		big[i] = byte(i)
	}
	r.Skill.Files = append(r.Skill.Files, model.BundleFile{Path: "assets/big.bin", Data: big})
	_, row := applyInstall(t, e, r, install.ClaudeCode, nil)
	if _, err := actions.PrepareUndo(e, row.ID, false); err != nil {
		t.Fatalf("an unchanged folder: %v", err)
	}
}

// The planner refuses file names that resolve to the same file on any supported
// system regardless of what check.Installable reported.
func TestInstallSkillNamesThatClash(t *testing.T) {
	e := envtest.Home(t, "")
	r := skillRequest()
	r.Skill.Files = append(r.Skill.Files, model.BundleFile{Path: "skill.md", Data: []byte("x\n")})
	if _, err := actions.PrepareInstall(e, r, install.ClaudeCode, nil); !errors.Is(err, writer.ErrUnsafe) {
		t.Fatalf("SKILL.md and skill.md: %v", err)
	}
}

// The check describes a package as `npx -y <pkg>@<v>` and names its only program when it is not
// called like the package (check.Report.Program). An entry of another release is replaced in its
// own spelling, the usual one and the one that names that program too (`npx -y -p <pkg>@<old>
// <program>`, as older versions of purrmit wrote it). Another program of the package is not replaced.
func TestInstallReplacesTheOnlyProgramSpelledEitherWay(t *testing.T) {
	const pkg = "@modelcontextprotocol/server-filesystem"
	real := func(e *env.Env) *install.Request {
		r := fsRequest(e)
		folder := filepath.Join(e.Home, "Notes")
		r.Server.Launch = model.Launch{Command: "npx", Args: []string{"-y", pkg + "@2025.8.21", folder}}
		r.Server.Package.NamedProgram = "mcp-server-filesystem"
		return r
	}
	for _, tc := range []struct{ args, want string }{
		{`["-y", "` + pkg + `@2025.1.1", "/old/notes"]`, `["-y", "` + pkg + `@2025.8.21", "/old/notes"]`},
		{`["-y", "-p", "` + pkg + `@2025.1.1", "mcp-server-filesystem", "/old/notes"]`, `["-y", "-p", "` + pkg + `@2025.8.21", "mcp-server-filesystem", "/old/notes"]`},
		{`["-y", "--package=` + pkg + `@2025.1.1", "mcp-server-filesystem"]`, `["-y", "--package=` + pkg + `@2025.8.21", "mcp-server-filesystem"]`},
	} {
		e, path, _ := setup(t, `{"mcpServers": {"fs": {"command": "npx", "args": `+tc.args+`}}}`)
		r := real(e)
		st := install.ServerStatus(claudeCode(t, e), r.Server.Package)
		if st.State != install.Replace {
			t.Fatalf("%s: status %+v", tc.args, st)
		}
		applyInstall(t, e, r, install.ClaudeCode, st.Record)
		if got := strings.Join(strings.Fields(readFile(t, path)), " "); !strings.Contains(got, strings.Join(strings.Fields(tc.want), " ")) {
			t.Fatalf("%s: after replace:\n%s", tc.args, got)
		}
	}
	e, _, _ := setup(t, `{"mcpServers": {"fs": {"command": "npx", "args": ["-y", "-p", "`+pkg+`@2025.1.1", "fs-admin"]}}}`)
	r := real(e)
	st := install.ServerStatus(claudeCode(t, e), r.Server.Package)
	if _, err := actions.PrepareInstall(e, r, install.ClaudeCode, st.Record); !errors.Is(err, actions.ErrNoPackageArg) {
		t.Fatalf("another program: %v", err)
	}
}

func TestInstallSameReleaseRequiresCheckedProgram(t *testing.T) {
	e, _, _ := setup(t, `{"mcpServers": {}}`)
	r := fsRequest(e)
	app := claudeCode(t, e)
	spec := r.Server.Package.Name + "@" + r.Server.Package.Version
	for _, bin := range []string{"server-filesystem", "fs-admin", "SERVER-FILESYSTEM"} {
		app.Extensions = []model.Extension{{Kind: model.KindLocalServer, Scope: model.ScopeUser, Launch: &model.Launch{Command: "npx", Args: []string{"-p", spec, bin}}}}
		if got := install.ServerStatus(app, r.Server.Package); (got.State == install.Same) != (bin == "server-filesystem") {
			t.Errorf("unexpected same-release status for %s", bin)
		}
	}
}
