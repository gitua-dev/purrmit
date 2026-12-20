package clients

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
)

// Inside WSL the apps of the Windows side are found through /mnt/c and merged into the same app.
func TestDiscoverThroughWSL(t *testing.T) {
	e := envtest.Home(t, "readonly-apps", envtest.InProject("proj"))
	envtest.Sysroot(t, e, "wsl")
	apps := Discover(e)

	devin := appByID(t, apps, "devin-desktop")
	win := filepath.Join(e.SysRoot, "mnt", "c", "Users", "oleh-fixture")
	var names []string
	for _, x := range devin.Extensions {
		names = append(names, x.Name)
	}
	// The Linux side first, then the Windows side.
	wantNames := []string{
		"my-server", "notion", "legacy-sse", "paused", "windsurf-era-server", "server-name", "server-name",
		"notion", "win-secret-holder",
	}
	if !reflect.DeepEqual(names, wantNames) {
		t.Errorf("devin extensions = %v, want %v", names, wantNames)
	}
	winNotion := devin.Extensions[len(devin.Extensions)-2]
	if winNotion.File != filepath.Join(win, "AppData", "Roaming", "devin", "mcp_config.json") || winNotion.Scope != model.ScopeUser {
		t.Errorf("windows-side record: file %q scope %s", winNotion.File, winNotion.Scope.Code())
	}
	linuxNotion := devin.Extensions[1]
	if winNotion.ID == linuxNotion.ID {
		t.Errorf("the same name on both sides must keep two identities, both %q", winNotion.ID)
	}
	if !strings.HasPrefix(winNotion.ID, "devin-desktop|user|") || !strings.HasSuffix(winNotion.ID, "/mnt/c/Users/oleh-fixture/AppData/Roaming/devin/mcp_config.json|notion") {
		t.Errorf("windows-side ID %q carries the full path", winNotion.ID)
	}

	cursor := appByID(t, apps, "cursor")
	var cursorNames []string
	for _, x := range cursor.Extensions {
		cursorNames = append(cursorNames, x.Name)
	}
	wantCursor := []string{"server-name", "python-server", "remote-server", "service", cursor.Extensions[4].Name, "project-tools", "win-cursor"}
	if !reflect.DeepEqual(cursorNames, wantCursor) {
		t.Errorf("cursor extensions = %v", cursorNames)
	}

	// Profiles that belong to no person, and anything of the Linux side's project, stay out.
	for _, app := range apps {
		for _, x := range app.Extensions {
			if strings.Contains(x.Name, "trap") {
				t.Errorf("%s: read a folder that belongs to no person: %s", app.Spec.ID, x.File)
			}
		}
		for _, l := range app.Looked {
			if strings.Contains(l.Path, filepath.Join("Users", "Public")) || strings.Contains(l.Path, filepath.Join("Users", "Default")) {
				t.Errorf("%s: looked at %s", app.Spec.ID, l.Path)
			}
		}
	}

	// The Windows side is looked at with its own paths and listed for `doctor`.
	var sawWinPath bool
	for _, l := range devin.Looked {
		if l.Path == filepath.Join(win, "AppData", "Roaming", "devin", "mcp_config.json") && l.Status == LookFound {
			sawWinPath = true
		}
		if !filepath.IsAbs(l.Path) {
			t.Errorf("relative path %q in the looked-at list", l.Path)
		}
	}
	if !sawWinPath {
		t.Errorf("the Windows config is not in the looked-at list: %+v", devin.Looked)
	}
}

// Without a WSL marker nothing under /mnt is ever looked at.
func TestNoWindowsSideOutsideWSL(t *testing.T) {
	e := envtest.Home(t, "readonly-apps")
	envtest.Sysroot(t, e, "wsl")
	if err := os.Remove(filepath.Join(e.SysRoot, "proc", "version")); err != nil {
		t.Fatal(err)
	}
	for _, app := range Discover(e) {
		for _, x := range app.Extensions {
			if strings.HasPrefix(x.File, filepath.Join(e.SysRoot, "mnt")) {
				t.Errorf("%s: %s read without a WSL marker", app.Spec.ID, x.File)
			}
		}
		for _, l := range app.Looked {
			if strings.Contains(l.Path, string(filepath.Separator)+"mnt"+string(filepath.Separator)) {
				t.Errorf("%s: looked at %s without a WSL marker", app.Spec.ID, l.Path)
			}
		}
	}
	// The same tree with the distro variable set is WSL, whatever /proc/version says.
	e = envtest.Home(t, "empty", envtest.Var("WSL_DISTRO_NAME", "Debian"))
	envtest.Sysroot(t, e, "wsl")
	if err := os.Remove(filepath.Join(e.SysRoot, "proc", "version")); err != nil {
		t.Fatal(err)
	}
	if got := appByID(t, Discover(e), "cursor"); len(got.Extensions) != 1 || got.Extensions[0].Name != "win-cursor" {
		t.Errorf("cursor through WSL_DISTRO_NAME: %+v", got.Extensions)
	}
}

// Windows paths of the sandbox and the relocation variables of the Linux side stay apart.
func TestWindowsSideIgnoresLinuxVariables(t *testing.T) {
	e := envtest.Home(t, "empty", envtest.Var("GEMINI_CLI_HOME", "{home}/elsewhere"))
	envtest.Sysroot(t, e, "wsl")
	win := filepath.Join(e.SysRoot, "mnt", "c", "Users", "oleh-fixture")
	writeRaw(t, filepath.Join(win, ".gemini", "settings.json"), `{"mcpServers": {"win-side": {"command": "node"}}}`)
	writeRaw(t, filepath.Join(e.Home, "elsewhere", ".gemini", "settings.json"), `{"mcpServers": {"linux-side": {"command": "node"}}}`)
	got := roRows(e, appByID(t, Discover(e), "gemini-cli"))
	want := []string{
		"user local-server enabled linux-side ~/elsewhere/.gemini/settings.json",
		"user local-server enabled win-side " + filepath.Join(win, ".gemini", "settings.json"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows %v, want %v", got, want)
	}
}

// Paths the Windows side writes into its own files ("C:\...") are read through /mnt/c: the
// project of a local-scope server, its .mcp.json, and the folder of an installed plugin.
func TestWindowsSidePathsFromFiles(t *testing.T) {
	e := envtest.Home(t, "empty")
	envtest.Sysroot(t, e, "wsl")
	win := filepath.Join(e.SysRoot, "mnt", "c", "Users", "oleh-fixture")
	proj := filepath.Join(win, "work", "shop")
	plugin := filepath.Join(win, ".claude", "plugins", "cache", "market", "tools", "1.0.0")

	writeRaw(t, filepath.Join(win, ".claude.json"),
		`{"projects": {"C:\\Users\\oleh-fixture\\work\\shop": {"mcpServers": {"win-local": {"command": "node"}}}}}`)
	writeRaw(t, filepath.Join(proj, ".mcp.json"), `{"mcpServers": {"win-project": {"command": "npx"}}}`)
	writeRaw(t, filepath.Join(win, ".claude", "plugins", "installed_plugins.json"),
		`{"version": 2, "plugins": {"tools@market": [{"scope": "user",
		  "installPath": "C:\\Users\\oleh-fixture\\.claude\\plugins\\cache\\market\\tools\\1.0.0"}]}}`)
	writeRaw(t, filepath.Join(plugin, ".mcp.json"), `{"mcpServers": {"win-plugin-server": {"command": "uvx"}}}`)
	writeRaw(t, filepath.Join(plugin, "skills", "win-skill", "SKILL.md"), "# skill\n")

	app := DiscoverOne(e, claudeCode())
	got := map[string]string{}
	for _, x := range app.Extensions {
		got[x.Name] = x.File
		if x.Project != "" && x.Project != proj {
			t.Errorf("%s: project %q, want the folder under /mnt/c %q", x.Name, x.Project, proj)
		}
	}
	want := map[string]string{
		"win-local":         filepath.Join(win, ".claude.json"),
		"win-project":       filepath.Join(proj, ".mcp.json"),
		"tools":             plugin,
		"win-plugin-server": filepath.Join(plugin, ".mcp.json"),
		"win-skill":         filepath.Join(plugin, "skills", "win-skill"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("windows-side records:\n got %v\nwant %v", got, want)
	}
	for _, l := range app.Looked {
		if !filepath.IsAbs(l.Path) {
			t.Errorf("a path of the Windows side was left relative: %q", l.Path)
		}
	}
}

// The identity of a Windows-side record keeps what tells it apart (a project, a parent plugin).
func TestWindowsSideIDKeepsProjectAndParent(t *testing.T) {
	const home = "/mnt/c/Users/oleh"
	for _, tt := range []struct{ in, want string }{
		{"claude-code|u|~/.claude.json|notes", "claude-code|u|/mnt/c/Users/oleh/.claude.json|notes"},
		{"claude-code|l|~/.claude.json#~/work/a|db", "claude-code|l|/mnt/c/Users/oleh/.claude.json#/mnt/c/Users/oleh/work/a|db"},
		{"claude-code|l|~/.claude.json#~/work/b|db", "claude-code|l|/mnt/c/Users/oleh/.claude.json#/mnt/c/Users/oleh/work/b|db"},
		{"codex|u|D:/tools/config.toml|x", "codex|u|D:/tools/config.toml|x"},
		{"claude-code|p|~/.claude/plugins/p|name|with|bars", "claude-code|p|/mnt/c/Users/oleh/.claude/plugins/p|name|with|bars"},
	} {
		if got := windowsSideID(tt.in, home); got != tt.want {
			t.Errorf("%s: %s, want %s", tt.in, got, tt.want)
		}
	}
}

// The identity a Windows-side record had before it kept its project is rebuilt from the record;
// a record of the Linux side has none.
func TestWindowsSideLegacyID(t *testing.T) {
	const home = "/mnt/c/Users/oleh"
	homes := []string{home}
	local := model.Extension{
		ID:     windowsSideID("claude-code|local|~/.claude.json#~/work/a|db", home),
		Client: "claude-code", Scope: model.ScopeLocal, Kind: model.KindLocalServer, Name: "db", File: home + "/.claude.json",
	}
	if got, ok := WindowsSideLegacyID(homes, &local); !ok || got != "claude-code|local|/mnt/c/Users/oleh/.claude.json|db" {
		t.Errorf("per-project record: %q %v", got, ok)
	}
	linux := model.Extension{ID: "claude-code|local|~/.claude.json#~/work/a|db", Client: "claude-code", Scope: model.ScopeLocal, Name: "db", File: "/home/u/.claude.json"}
	if got, ok := WindowsSideLegacyID(homes, &linux); ok {
		t.Errorf("a Linux-side record has no older Windows identity: %q", got)
	}
	if _, ok := WindowsSideLegacyID(nil, &local); ok {
		t.Error("outside WSL nothing is of the Windows side")
	}
}
