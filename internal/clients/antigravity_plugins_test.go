package clients

import (
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
)

const agyPluginsDir = ".gemini/config/plugins/"

func antigravityApp(t *testing.T, set string, opts ...envtest.Option) (*env.Env, AppResult) {
	t.Helper()
	e := envtest.Home(t, set, opts...)
	app := discoverApp(t, e, "antigravity")
	ids := map[string]bool{}
	for _, ext := range app.Extensions {
		if ids[ext.ID] {
			t.Errorf("two records share the ID %q", ext.ID)
		}
		ids[ext.ID] = true
		envtest.AssertNoSecrets(t, "record "+ext.Name, fmt.Sprintf("%+v", ext))
	}
	return e, app
}

// The plugins of ~/.gemini/config/plugins with their parts, and the skills of the
// folders the apps read.
func TestAntigravityPlugins(t *testing.T) {
	e, app := antigravityApp(t, "antigravity-plugins")
	docs := agyPluginsDir + "docs-helper"
	expectRows(t, e, app, []string{
		`skill user enabled "review" project=- parent=- file=.gemini/config/skills/review`,
		`skill user enabled "legacy-note" project=- parent=- file=.gemini/antigravity/skills/legacy-note`,
		`skill user enabled "cli-only" project=- parent=- file=.gemini/antigravity-cli/skills/cli-only`,
		`skill user enabled "cli-note" project=- parent=- file=.gemini/skills/cli-note`,

		// the manifest is broken: its problem is reported, the folder name stands in for the name
		`plugin user enabled "broken-plugin" project=- parent=- file=` + agyPluginsDir + `broken-plugin`,
		`skill plugin enabled "alive" project=- parent=broken-plugin file=` + agyPluginsDir + `broken-plugin/skills/alive`,
		`remote-server plugin enabled "ok-api" project=- parent=broken-plugin file=` + agyPluginsDir + `broken-plugin/mcp_config.json`,

		`plugin user enabled "docs-helper" project=- parent=- file=` + docs,
		// skills/ holds a SKILL.md itself: the folder is a skill named by its frontmatter
		`skill plugin enabled "docs-guide" project=- parent=docs-helper file=` + docs + `/skills`,
		`skill plugin enabled "outline" project=- parent=docs-helper file=` + docs + `/skills/outline`,
		`remote-server plugin enabled "docs-api" project=- parent=docs-helper file=` + docs + `/mcp_config.json`,
		`local-server plugin enabled "local-bridge" project=- parent=docs-helper file=` + docs + `/mcp_config.json`,
		`remote-server plugin disabled "paused" project=- parent=docs-helper file=` + docs + `/mcp_config.json`,
		`hook plugin enabled "policy" project=- parent=docs-helper file=` + docs + `/hooks.json`,
		`hook plugin enabled "verify" project=- parent=docs-helper file=` + docs + `/hooks.json`,

		// the docs: .mcp.json and mcp.json are ignored by the app
		`plugin user enabled "ignored-files" project=- parent=- file=` + agyPluginsDir + `ignored-files`,
		// .antigravity-plugin/plugin.json wins over plugin.json
		`plugin user enabled "agy-name" project=- parent=- file=` + agyPluginsDir + `multi-provider`,
		// "disabled": true: the plugin and everything it brings are off
		`plugin user disabled "paused-plugin" project=- parent=- file=` + agyPluginsDir + `paused-plugin`,
		`skill plugin disabled "idle" project=- parent=paused-plugin file=` + agyPluginsDir + `paused-plugin/skills/idle`,
		`remote-server plugin disabled "idle-api" project=- parent=paused-plugin file=` + agyPluginsDir + `paused-plugin/mcp_config.json`,
		// the app uses the name of the manifest
		`plugin user enabled "actual-name" project=- parent=- file=` + agyPluginsDir + `renamed-dir`,
		`plugin user enabled "інструмент" project=- parent=- file=` + agyPluginsDir + `інструмент`,
	})
	keys := map[string]string{}
	for _, ext := range app.Extensions {
		if ext.Kind == model.KindPlugin {
			keys[ext.Name] = ext.AppKey
		}
		if ext.Synced != nil {
			t.Errorf("%s: only a plugin of the account is synced", ext.Name)
		}
	}
	if len(keys) != 7 || keys["actual-name"] != "actual-name" || keys["agy-name"] != "agy-name" {
		t.Errorf("app keys %v", keys)
	}
	if got, want := problemFiles(e, app), map[string]int{agyPluginsDir + "broken-plugin/plugin.json": 2}; !reflect.DeepEqual(got, want) {
		t.Errorf("problems %v, want %v", got, want)
	}
	looked := strings.Join(lookedPaths(e, app), "\n")
	for _, w := range []string{agyPluginsDir[:len(agyPluginsDir)-1], ".gemini/config/skills", ".gemini/antigravity/skills", ".gemini/antigravity-cli/skills", ".gemini/skills"} {
		if !strings.Contains(looked, w) {
			t.Errorf("not recorded as looked at (doctor): %s", w)
		}
	}
	for _, not := range []string{"ignored-files/.mcp.json", "ignored-files/mcp.json", "no-manifest", "empty-dir/"} {
		if strings.Contains(looked, not) {
			t.Errorf("opened although it is not part of the plugin: %s", not)
		}
	}
}

// A symbolic link to a folder another folder holds is one skill. A copy of
// the same name in another place stays a second skill.
func TestAntigravitySkillLinkedOnce(t *testing.T) {
	e := envtest.Home(t, "antigravity-plugins")
	if err := os.Symlink(at(e, ".gemini/config/skills/review"), at(e, ".gemini/antigravity/skills/review")); err != nil {
		t.Skip("symbolic links are not available:", err)
	}
	// the whole ~/.gemini/skills folder is a link to the config folder, as on a real machine
	if err := os.RemoveAll(at(e, ".gemini/skills")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(at(e, ".gemini/config/skills"), at(e, ".gemini/skills")); err != nil {
		t.Fatal(err)
	}
	write(t, e, at(e, ".agents/skills/review/SKILL.md"), "---\nname: review\n---\n") // a copy, not a link
	var app AppResult
	for _, a := range Discover(e) {
		if a.Spec.ID == "antigravity" {
			app = a
		}
	}
	var files []string
	for _, ext := range app.Extensions {
		if ext.Kind == model.KindSkill && ext.Name == "review" && ext.Parent == "" {
			files = append(files, rel(e, ext.File))
		}
	}
	if want := []string{".gemini/config/skills/review"}; !reflect.DeepEqual(files, want) {
		t.Errorf("review listed as %v, want once as %v", files, want)
	}
	// Gemini CLI reads ~/.gemini/skills too: with a trace of its own it is named in "also in".
	write(t, e, at(e, ".gemini/settings.json"), `{}`)
	for _, a := range Discover(e) {
		if a.Spec.ID != "antigravity" {
			continue
		}
		for _, ext := range a.Extensions {
			if ext.Name == "review" && ext.Parent == "" && !reflect.DeepEqual(ext.AlsoIn, []model.ClientID{"gemini-cli"}) {
				t.Errorf("also in: %v", ext.AlsoIn)
			}
		}
	}
}

// Edge states: empty and missing folders, a plugin folder with no manifest, names with escapes,
// long names, 200 plugins and the limit.
func TestAntigravityEdges(t *testing.T) {
	e := envtest.Home(t, "empty")
	for _, dir := range []string{".gemini/config/plugins/empty", ".gemini/config/skills", ".gemini/antigravity/skills"} {
		if err := e.MkdirAll(at(e, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write(t, e, at(e, ".gemini/config/plugins/loose-file.txt"), "x")
	app := discoverApp(t, e, "antigravity")
	if len(app.Extensions) != 0 || len(app.Problems) != 0 {
		t.Fatalf("empty folders give no records: %v %v", rows(e, app), app.Problems)
	}

	long := strings.Repeat("a", 150)
	write(t, e, at(e, ".gemini/config/plugins/p-evil/plugin.json"), `{"name": "ev\u001b[31mil\u202e", "description": "d\u001b]0;title\u0007esc"}`)
	write(t, e, at(e, ".gemini/config/plugins/p-long/plugin.json"), `{"name": "`+long+`"}`)
	write(t, e, at(e, ".gemini/config/plugins/p-empty-name/plugin.json"), `{"name": "\u001b[2J"}`)
	app = discoverApp(t, e, "antigravity")
	var got []string
	for _, ext := range app.Extensions {
		got = append(got, ext.Name+"|"+ext.Description)
	}
	if want := []string{"p-empty-name|", "evil|desc", long + "|"}; !reflect.DeepEqual(got, want) {
		t.Errorf("plugins %q, want %q", got, want)
	}
	for _, ext := range app.Extensions {
		assertClean(t, ext)
	}

	e = envtest.Home(t, "empty")
	for i := 0; i < 200; i++ {
		write(t, e, at(e, fmt.Sprintf("%sp%03d/plugin.json", agyPluginsDir, i)), `{"name": "p"}`)
		write(t, e, at(e, fmt.Sprintf("%sp%03d/mcp_config.json", agyPluginsDir, i)), `{"mcpServers": {"s": {"serverUrl": "https://p.example.test/mcp"}}}`)
	}
	app = discoverApp(t, e, "antigravity")
	plugins, servers := 0, 0
	for _, ext := range app.Extensions {
		switch ext.Kind {
		case model.KindPlugin:
			plugins++
		case model.KindRemoteServer:
			servers++
		}
	}
	if plugins != 200 || servers != 200 {
		t.Errorf("%d plugins and %d servers, want 200 and 200", plugins, servers)
	}
}

// The hooks.json of a plugin holds named groups (antigravity.google/docs/build-plugins.md): each maps
// events to handlers, tool events through a matcher group and the others as a flat list, and a
// group can be switched off. Written at test time: the group names are keys the user chose.
func TestAntigravityPluginHookGroups(t *testing.T) {
	e := envtest.Home(t, "empty")
	root := agyPluginsDir + "hooked/"
	write(t, e, at(e, root+"plugin.json"), `{"name": "hooked"}`)
	write(t, e, at(e, root+"hooks.json"), `{
	  "policy-guard": {"enabled": true,
	    "PreToolUse": [{"matcher": "run_command|edit_file", "hooks": [{"type": "command", "command": "node ./scripts/policy.mjs"}]}],
	    "Stop": [{"type": "command", "command": "node ./scripts/verify.mjs"}]},
	  "second": {"enabled": false, "SessionStart": [{"type": "command", "command": "node ./scripts/policy.mjs"}]},
	  "third": {"Stop": [{"type": "command", "command": "bash ./scripts/verify.mjs"}]}
	}`)
	app := discoverApp(t, e, "antigravity")
	// One record per program of the file, as in the app's own hooks.json: "policy" keeps the one
	// event of the named hook that is on, "verify" is started by two named hooks.
	expectRows(t, e, app, []string{
		`plugin user enabled "hooked" project=- parent=- file=` + root[:len(root)-1],
		`hook plugin enabled "policy" project=- parent=hooked file=` + root + `hooks.json`,
		`hook plugin enabled "verify" project=- parent=hooked file=` + root + `hooks.json`,
	})
	if ev := app.Extensions[1].Events; len(ev) != 1 || ev[0].Name != "PreToolUse" || ev[0].Matcher != "run_command|edit_file" {
		t.Errorf("events of the first hook: %+v", ev)
	}
	if ev := app.Extensions[2].Events; len(ev) != 2 || ev[0].Name != "Stop" || ev[1].Name != "Stop" || ev[0].Command == ev[1].Command {
		t.Errorf("events of the second hook: %+v", ev)
	}

	// A program whose every named hook is switched off stays in the list as switched off.
	write(t, e, at(e, root+"hooks.json"), `{
	  "second": {"enabled": false, "SessionStart": [{"type": "command", "command": "node ./scripts/policy.mjs"}]}
	}`)
	app = discoverApp(t, e, "antigravity")
	expectRows(t, e, app, []string{
		`plugin user enabled "hooked" project=- parent=- file=` + root[:len(root)-1],
		`hook plugin disabled "second" project=- parent=hooked file=` + root + `hooks.json`,
	})
}

// A plugin counts once in the totals of its app; its parts stand under it.
func TestPluginCountsOnce(t *testing.T) {
	for _, c := range []struct {
		set, app string
		plugins  int
	}{{"claude-code-synced", "claude-code", 11}, {"codex-plugins", "codex", 9}, {"antigravity-plugins", "antigravity", 7}} {
		e := envtest.Home(t, c.set, inDir("work/app"))
		app := discoverApp(t, e, model.ClientID(c.app))
		top := app.TopLevel()
		plugins := 0
		for _, i := range top {
			ext := app.Extensions[i]
			if ext.Parent != "" {
				t.Errorf("%s: %q is a part of a plugin and is counted as a row", c.app, ext.Name)
			}
			if ext.Kind == model.KindPlugin {
				plugins++
			}
		}
		if plugins != c.plugins {
			t.Errorf("%s: %d plugin rows, want %d", c.app, plugins, c.plugins)
		}
		if len(top) >= len(app.Extensions) {
			t.Errorf("%s: parts are rows too: %d of %d", c.app, len(top), len(app.Extensions))
		}
	}
}

// OS table: the home folder rule is the same on the three systems.
func TestAntigravitySystems(t *testing.T) {
	var base []string
	for _, goos := range []string{"linux", "darwin", "windows"} {
		e, app := antigravityApp(t, "antigravity-plugins", envtest.OS(goos))
		got := rows(e, app)
		if base == nil {
			base = got
		} else if !reflect.DeepEqual(got, base) {
			t.Errorf("%s differs from linux:\n%s", goos, strings.Join(got, "\n"))
		}
	}
}
