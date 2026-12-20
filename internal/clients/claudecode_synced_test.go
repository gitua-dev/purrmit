package clients

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
)

const syncedRoot = ".claude/plugins/synced/"

// remoteCounts lists the number of remote servers carried on every synced plugin.
func remoteCounts(app AppResult) map[string]int {
	out := map[string]int{}
	for _, ext := range app.Extensions {
		if ext.Synced != nil {
			out[ext.Name] = ext.Synced.RemoteServers
		}
	}
	return out
}

// Every plugin under plugins/synced is a plugin record with its skills, servers and
// hooks as parts, marked as coming from the account; a plugin or a server switched off in the
// settings is disabled; a plugin an install record also names is listed once.
func TestClaudeCodeSynced(t *testing.T) {
	e, app := discoverCC(t, "claude-code-synced", inDir("work/app"))
	acme := syncedRoot + "acme_org/"
	expectRows(t, e, app, []string{
		// the install record comes first and is the only one of its name
		`plugin user enabled "also-installed" project=- parent=- file=` + acme + `also-installed`,
		`remote-server plugin enabled "cloud" project=- parent=also-installed file=` + acme + `also-installed/.mcp.json`,

		`plugin user enabled "acme-tools" project=- parent=- file=` + acme + `acme-tools`,
		`skill plugin enabled "summarize" project=- parent=acme-tools file=` + acme + `acme-tools/skills/summarize`,
		`skill plugin enabled "triage" project=- parent=acme-tools file=` + acme + `acme-tools/skills/triage`,
		`hook plugin enabled "format" project=- parent=acme-tools file=` + acme + `acme-tools/hooks/hooks.json`,
		`remote-server plugin enabled "crm" project=- parent=acme-tools file=` + acme + `acme-tools/.mcp.json`,
		`remote-server plugin enabled "docs" project=- parent=acme-tools file=` + acme + `acme-tools/.mcp.json`,
		`local-server plugin enabled "local-notes" project=- parent=acme-tools file=` + acme + `acme-tools/.mcp.json`,
		`remote-server plugin enabled "no-address" project=- parent=acme-tools file=` + acme + `acme-tools/.mcp.json`,

		`plugin user enabled "broken-manifest" project=- parent=- file=` + acme + `broken-manifest`,
		`skill plugin enabled "still-here" project=- parent=broken-manifest file=` + acme + `broken-manifest/skills/still-here`,
		`remote-server plugin enabled "remote-b" project=- parent=broken-manifest file=` + acme + `broken-manifest/.mcp.json`,

		`plugin user enabled "broken-servers" project=- parent=- file=` + acme + `broken-servers`,
		`skill plugin enabled "fine" project=- parent=broken-servers file=` + acme + `broken-servers/skills/fine`,

		// named in manifest.json, nothing inside: still a row. "gone-listed" has no folder: no row
		`plugin user enabled "empty-listed" project=- parent=- file=` + acme + `empty-listed`,

		`plugin user enabled "local-only" project=- parent=- file=` + acme + `local-only`,
		`skill plugin enabled "note" project=- parent=local-only file=` + acme + `local-only/skills/note`,
		`local-server plugin enabled "notes" project=- parent=local-only file=` + acme + `local-only/.mcp.json`,

		`plugin user enabled "one-server-off" project=- parent=- file=` + acme + `one-server-off`,
		`remote-server plugin disabled "alpha" project=- parent=one-server-off file=` + acme + `one-server-off/.mcp.json`,
		`remote-server plugin enabled "beta" project=- parent=one-server-off file=` + acme + `one-server-off/.mcp.json`,

		`plugin user enabled "skills-only" project=- parent=- file=` + acme + `skills-only`,
		`skill plugin enabled "helper" project=- parent=skills-only file=` + acme + `skills-only/skills/helper`,

		`plugin user disabled "switched-off" project=- parent=- file=` + acme + `switched-off`,
		`skill plugin disabled "quiet" project=- parent=switched-off file=` + acme + `switched-off/skills/quiet`,
		`remote-server plugin disabled "remote-a" project=- parent=switched-off file=` + acme + `switched-off/.mcp.json`,

		`plugin user enabled "інструменти" project=- parent=- file=` + acme + `інструменти`,
		`skill plugin enabled "нотатка" project=- parent=інструменти file=` + acme + `інструменти/skills/нотатка`,
		`remote-server plugin enabled "сервер" project=- parent=інструменти file=` + acme + `інструменти/.mcp.json`,

		// a second group: "acme-tools" is not listed twice, "extra" is new
		`plugin user enabled "extra" project=- parent=- file=` + syncedRoot + `other_org/extra`,
		`skill plugin enabled "more" project=- parent=extra file=` + syncedRoot + `other_org/extra/skills/more`,
	})

	// Every plugin carries the key the app uses and is marked; the trash folder is never read.
	for _, ext := range app.Extensions {
		if ext.Kind != model.KindPlugin {
			if ext.Synced != nil {
				t.Errorf("%s: a part is not marked as synced", ext.Name)
			}
			continue
		}
		if want := ext.Name + "@synced"; ext.AppKey != want || ext.Synced == nil {
			t.Errorf("plugin %s: key %q (want %q), synced %v", ext.Name, ext.AppKey, want, ext.Synced)
		}
	}
	wantRemote := map[string]int{
		"also-installed": 1, "acme-tools": 2, "broken-manifest": 1, "broken-servers": 0, "empty-listed": 0, "local-only": 0,
		"one-server-off": 1, "skills-only": 0, "switched-off": 0, "інструменти": 1, "extra": 0,
	}
	if got := remoteCounts(app); !reflect.DeepEqual(got, wantRemote) {
		t.Errorf("remote servers per plugin:\n got %v\nwant %v", got, wantRemote)
	}
	plugin := app.Extensions[2]
	if plugin.Description != "Acme CRM and docs tools" {
		t.Errorf("description %q", plugin.Description)
	}
	// A broken plugin.json and a broken .mcp.json are problems with their line.
	want := map[string]int{
		acme + "broken-manifest/.claude-plugin/plugin.json": 2,
		acme + "broken-servers/.mcp.json":                   2,
	}
	if got := problemFiles(e, app); !reflect.DeepEqual(got, want) {
		t.Errorf("problems %v, want %v", got, want)
	}
	looked := strings.Join(lookedPaths(e, app), "\n")
	for _, w := range []string{syncedRoot[:len(syncedRoot)-1], acme + "manifest.json"} {
		if !strings.Contains(looked, w) {
			t.Errorf("not recorded as looked at (doctor): %s", w)
		}
	}
	if strings.Contains(looked, ".trash") || strings.Contains(looked, "dup.acme") {
		t.Errorf("a trash folder or a second copy was read:\n%s", looked)
	}
}

// A synced plugin whose settings entry is missing is on; the install record of a plugin of the same
// name wins and is marked as synced too (the record is not listed twice).
func TestSyncedMarksTheInstalledRecord(t *testing.T) {
	_, app := discoverCC(t, "claude-code-synced", inDir("work/app"))
	n := 0
	for _, ext := range app.Extensions {
		if ext.Kind == model.KindPlugin && ext.Name == "also-installed" {
			n++
			if ext.Synced == nil || ext.Synced.RemoteServers != 1 {
				t.Errorf("the record is not marked: %+v", ext.Synced)
			}
		}
	}
	if n != 1 {
		t.Errorf("also-installed listed %d times", n)
	}
}

// The folder follows CLAUDE_CONFIG_DIR, and the default place is then left alone.
func TestSyncedFollowsConfigDir(t *testing.T) {
	e := envtest.Home(t, "claude-code-synced", inDir("work/app"), envtest.Var("CLAUDE_CONFIG_DIR", "{home}/cfg"))
	move(t, e, ".claude", "cfg")
	app := DiscoverOne(e, claudeCode())
	names := func(app AppResult) []string {
		var out []string
		for _, ext := range app.Extensions {
			if ext.Kind == model.KindPlugin {
				out = append(out, ext.Name)
			}
		}
		return out
	}
	_, base := discoverCC(t, "claude-code-synced", inDir("work/app"))
	if got, want := names(app), names(base); len(want) != 11 || !reflect.DeepEqual(got, want) {
		t.Errorf("plugins under CLAUDE_CONFIG_DIR %v, in the default place %v", got, want)
	}
	for _, p := range lookedPaths(e, app) {
		// the install record of the fixture holds an absolute path of the default place
		if strings.HasPrefix(p, ".claude/") && !strings.Contains(p, "/also-installed") {
			t.Errorf("the default place was read: %s", p)
		}
	}
}

// A synced plugin that is not mentioned anywhere is on; defaultEnabled: false switches it off, and
// a settings entry wins over the manifest (the same rule as for an installed plugin).
func TestSyncedDefaultEnabled(t *testing.T) {
	e := envtest.Home(t, "empty")
	base := syncedRoot + "org/"
	write(t, e, at(e, base+"quiet/.claude-plugin/plugin.json"), `{"name": "quiet", "defaultEnabled": false}`)
	write(t, e, at(e, base+"loud/.claude-plugin/plugin.json"), `{"name": "loud", "defaultEnabled": false}`)
	write(t, e, at(e, base+"loud/.mcp.json"), `{"mcpServers": {"s": {"type": "http", "url": "https://loud.example.test/mcp"}}}`)
	write(t, e, at(e, ".claude/settings.json"), `{"enabledPlugins": {"loud@synced": true}}`)
	app := DiscoverOne(e, claudeCode())
	states := map[string]string{}
	for _, ext := range app.Extensions {
		if ext.Kind == model.KindPlugin {
			states[ext.Name] = ext.State.Code()
		}
	}
	if want := map[string]string{"quiet": "disabled", "loud": "enabled"}; !reflect.DeepEqual(states, want) {
		t.Errorf("states %v, want %v", states, want)
	}
}

// Edge states: an empty synced folder, no folder, a loose file, names with escapes, long and
// Cyrillic names, 200 plugins and the limit.
func TestSyncedEdges(t *testing.T) {
	e := envtest.Home(t, "empty")
	if app := DiscoverOne(e, claudeCode()); len(app.Extensions) != 0 {
		t.Fatalf("nothing there, found %v", rows(e, app))
	}
	if err := e.MkdirAll(at(e, syncedRoot), 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, e, at(e, syncedRoot+"loose-file.txt"), "not a folder")
	write(t, e, at(e, syncedRoot+".hidden/.mcp.json"), `{"mcpServers": {"h": {"type": "http", "url": "https://h.example.test/mcp"}}}`)
	if err := e.MkdirAll(at(e, syncedRoot+"empty-org"), 0o700); err != nil {
		t.Fatal(err)
	}
	if app := DiscoverOne(e, claudeCode()); len(app.Extensions) != 0 || len(app.Problems) != 0 {
		t.Fatalf("empty folders give no records: %v %v", rows(e, app), app.Problems)
	}

	// Escapes in a folder name never reach the record; a name that is only escapes is skipped.
	evil := "ev\x1b[31mil\U0000202e-plugin"
	long := strings.Repeat("long-", 40)
	write(t, e, at(e, syncedRoot+"org/"+evil+"/.mcp.json"), `{"mcpServers": {"s": {"type": "http", "url": "https://e.example.test/mcp"}}}`)
	write(t, e, at(e, syncedRoot+"org/"+long+"/skills/x/SKILL.md"), "---\nname: x\n---\n")
	write(t, e, at(e, syncedRoot+"org/\x1b[2J/.mcp.json"), `{"mcpServers": {}}`)
	app := DiscoverOne(e, claudeCode())
	var names []string
	for _, ext := range app.Extensions {
		if ext.Kind == model.KindPlugin {
			names = append(names, ext.Name)
			if ext.Name != strings.TrimSpace(ext.Name) || strings.ContainsAny(ext.Name+ext.AppKey, "\x1b\U0000202e") {
				t.Errorf("an escape reached the record: %q %q", ext.Name, ext.AppKey)
			}
		}
	}
	if want := []string{"evil-plugin", long}; !reflect.DeepEqual(names, want) {
		t.Errorf("names %q, want %q", names, want)
	}
}

func manySynced(t *testing.T, n int) AppResult {
	t.Helper()
	e := envtest.Home(t, "empty")
	for i := 0; i < n; i++ {
		write(t, e, at(e, fmt.Sprintf("%sorg/p%04d/.mcp.json", syncedRoot, i)), `{"mcpServers": {"s": {"type": "http", "url": "https://p.example.test/mcp"}}}`)
	}
	return DiscoverOne(e, claudeCode())
}

func TestSyncedManyPlugins(t *testing.T) {
	app := manySynced(t, 200)
	plugins, servers := 0, 0
	for _, ext := range app.Extensions {
		switch ext.Kind {
		case model.KindPlugin:
			plugins++
			if ext.Synced == nil || ext.Synced.RemoteServers != 1 {
				t.Fatalf("%s: %+v", ext.Name, ext.Synced)
			}
		case model.KindRemoteServer:
			servers++
		}
	}
	if plugins != 200 || servers != 200 {
		t.Errorf("200 plugins give %d plugins and %d servers", plugins, servers)
	}
	// The same limit as for installed plugins.
	app = manySynced(t, maxClaudePlugins+50)
	plugins = 0
	for _, ext := range app.Extensions {
		if ext.Kind == model.KindPlugin {
			plugins++
		}
	}
	if plugins != maxClaudePlugins {
		t.Errorf("%d plugins read, the limit is %d", plugins, maxClaudePlugins)
	}
}

// What the verdict memory relies on: a part's ID holds the plugin's folder, so replacing that folder
// by the plugin's key makes the IDs equal wherever the folder lies.
func TestSyncedIdentity(t *testing.T) {
	e, app := discoverCC(t, "claude-code-synced", inDir("work/app"))
	byID := map[string]model.Extension{}
	for _, ext := range app.Extensions {
		byID[ext.ID] = ext
	}
	for _, ext := range app.Extensions {
		if ext.Parent == "" {
			continue
		}
		parent := byID[ext.Parent]
		if !strings.Contains(ext.ID, e.TildePath(parent.File)) {
			t.Errorf("the ID of %q does not hold the folder of its plugin: %q (%s)", ext.Name, ext.ID, e.TildePath(parent.File))
		}
		if !strings.HasPrefix(filepath.ToSlash(ext.File), filepath.ToSlash(parent.File)) {
			t.Errorf("%q lies outside its plugin: %s", ext.Name, ext.File)
		}
	}
}

// Parts of a plugin are never read from outside its folder, even through a link.
func TestSyncedLinkedFolderIsRead(t *testing.T) {
	e := envtest.Home(t, "claude-code-synced", inDir("work/app"))
	target := at(e, syncedRoot+"acme_org/skills-only")
	link := at(e, syncedRoot+"acme_org/linked-plugin")
	if err := os.Symlink(target, link); err != nil {
		t.Skip("symbolic links are not available:", err)
	}
	app := DiscoverOne(e, claudeCode())
	found := false
	for _, ext := range app.Extensions {
		if ext.Kind == model.KindPlugin && ext.Name == "linked-plugin" {
			found = true
		}
	}
	if !found {
		t.Error("a link to a plugin folder is a plugin folder")
	}
}

// Skills that came from the account without a plugin: <config>/skills/synced/<id>/<skill>/, the
// layout of the real machine (tests/fixtures/real/windows: a manifest.json next to the
// skill folders, an empty file next to the group). They are rows of the user, marked as synced;
// the user's own skill next to them is not marked.
func TestSyncedSkills(t *testing.T) {
	e := envtest.Home(t, "empty")
	skills := ".claude/skills/"
	group := skills + "synced/acct-1/"
	write(t, e, at(e, skills+"own/SKILL.md"), "---\nname: own\ndescription: mine\n---\nbody\n")
	write(t, e, at(e, skills+"synced/marker"), "")
	write(t, e, at(e, group+"manifest.json"), `{"lastUpdated": 1000000000000, "skills": [
	  {"skillId": "pdf-tools", "name": "pdf-tools", "description": "d", "source": "s", "updatedAt": "t"},
	  {"skillId": "gone", "name": "gone", "description": "d", "source": "s", "updatedAt": "t"}]}`)
	write(t, e, at(e, group+"pdf-tools/SKILL.md"), "---\nname: pdf-tools\ndescription: reads PDF files\n---\nbody\n")
	write(t, e, at(e, group+"pdf-tools/scripts/run.py"), "print(1)\n")
	write(t, e, at(e, group+"notes/SKILL.md"), "---\nname: notes\ndescription: keeps notes\n---\nbody\n")
	write(t, e, at(e, group+"no-skill/readme.txt"), "nothing\n")
	write(t, e, at(e, skills+"synced/.trash/old/SKILL.md"), "---\nname: old\ndescription: removed\n---\n")
	write(t, e, at(e, skills+"synced/acct-2/notes/SKILL.md"), "---\nname: notes\ndescription: of another account\n---\n")

	app := DiscoverOne(e, claudeCode())
	expectRows(t, e, app, []string{
		`skill user enabled "own" project=- parent=- file=` + skills + `own`,
		`skill user enabled "notes" project=- parent=- file=` + group + `notes`,
		`skill user enabled "pdf-tools" project=- parent=- file=` + group + `pdf-tools`,
		`skill user enabled "notes" project=- parent=- file=` + skills + `synced/acct-2/notes`,
	})
	ids := map[string]bool{}
	for _, ext := range app.Extensions {
		if got, want := ext.Synced != nil, ext.Name != "own"; got != want {
			t.Errorf("%s: synced %v, want %v", ext.Name, got, want)
		}
		if ids[ext.ID] {
			t.Errorf("%s: the ID %s is used twice", ext.Name, ext.ID)
		}
		ids[ext.ID] = true
	}
	looked := strings.Join(lookedPaths(e, app), "\n")
	if !strings.Contains(looked, skills+"synced") || strings.Contains(looked, ".trash") {
		t.Errorf("places looked at:\n%s", looked)
	}

	// The folder follows CLAUDE_CONFIG_DIR with the rest of the skills.
	e = envtest.Home(t, "empty", envtest.Var("CLAUDE_CONFIG_DIR", "{home}/cfg"))
	write(t, e, at(e, "cfg/skills/synced/acct-1/pdf-tools/SKILL.md"), "---\nname: pdf-tools\ndescription: d\n---\n")
	write(t, e, at(e, group+"notes/SKILL.md"), "---\nname: notes\ndescription: d\n---\n")
	app = DiscoverOne(e, claudeCode())
	expectRows(t, e, app, []string{
		`skill user enabled "pdf-tools" project=- parent=- file=cfg/skills/synced/acct-1/pdf-tools`,
	})
}
