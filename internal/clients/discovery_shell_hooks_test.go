package clients

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
)

// Discovery findings of a real macOS machine.

func discoverAll(t *testing.T, set string, opts ...envtest.Option) map[model.ClientID]AppResult {
	t.Helper()
	e := envtest.Home(t, set, opts...)
	out := map[model.ClientID]AppResult{}
	for _, app := range Discover(e) {
		out[app.Spec.ID] = app
	}
	return out
}

func namesOf(app AppResult, kind model.Kind) []string {
	var out []string
	for _, ext := range app.Extensions {
		if ext.Kind == kind {
			out = append(out, ext.Name)
		}
	}
	return out
}

// Every app names its hooks after the program the POSIX line runs, never after `[`,
// `:` or `git` in front of it; an Antigravity hook group gives its name.
func TestHookNamesFromShellLines(t *testing.T) {
	apps := discoverAll(t, "hooks-shell-family")
	want := map[model.ClientID][]string{
		// 16 commands of 4 programs over 15 events.
		"claude-code": {"claude-hook", "git-snapshot", "notify-send", "deck-hook"},
		// One command over 9 events.
		"codex": {"codex-hook"},
		// Two named hooks of one program each.
		"antigravity": {"orca agent hooks", "desktop notice"},
	}
	for id, names := range want {
		app := apps[id]
		got := namesOf(app, model.KindHook)
		if !slices.Equal(got, names) {
			t.Errorf("%s: hooks %q, want %q", id, got, names)
		}
		for _, ext := range app.Extensions {
			if ext.Kind == model.KindHook && strings.ContainsAny(ext.Name, "[]:") {
				t.Errorf("%s: a hook named after shell syntax: %q", id, ext.Name)
			}
		}
	}
	events := map[string]int{}
	for _, ext := range apps["claude-code"].Extensions {
		events[ext.Name] = len(ext.Events)
	}
	if events["claude-hook"] != 14 || events["git-snapshot"] != 1 || events["deck-hook"] != 1 {
		t.Errorf("events per program: %v", events)
	}
	if ev := apps["codex"].Extensions; len(ev) == 0 || len(hookNamed(t, apps["codex"], "codex-hook").Events) != 9 {
		t.Errorf("codex: the one program over nine events: %v", namesOf(apps["codex"], model.KindHook))
	}
	if p := hookNamed(t, apps["antigravity"], "orca agent hooks").Program; p != "~/.orca/agent-hooks/antigravity-hook.sh" {
		t.Errorf("antigravity orca agent hooks runs %q", p)
	}
}

func hookNamed(t *testing.T, app AppResult, name string) model.Extension {
	t.Helper()
	for _, ext := range app.Extensions {
		if ext.Kind == model.KindHook && ext.Name == name {
			return ext
		}
	}
	t.Fatalf("%s: no hook %q in %q", app.Spec.ID, name, namesOf(app, model.KindHook))
	return model.Extension{}
}

// Two apps link hooks only when they run the same program. Claude Code and
// Antigravity both start their lines with `[` and both run `notify-send` with other text: four
// different hooks, none names the other app.
func TestHooksLinkByProgramNotName(t *testing.T) {
	apps := discoverAll(t, "hooks-shell-family")
	for _, id := range []model.ClientID{"claude-code", "codex", "antigravity"} {
		for _, ext := range apps[id].Extensions {
			if ext.Kind == model.KindHook && len(ext.AlsoIn) != 0 {
				t.Errorf("%s %q (%s): also in %v", id, ext.Name, ext.Program, ext.AlsoIn)
			}
		}
	}
	cc, ag := hookNamed(t, apps["claude-code"], "notify-send"), hookNamed(t, apps["antigravity"], "desktop notice")
	if cc.Program != ag.Program || cc.Group == ag.Group {
		t.Errorf("same program name %q / %q, groups %q / %q", cc.Program, ag.Program, cc.Group, ag.Group)
	}

	// The same command line in two apps is one hook, though no path names the program.
	e := envtest.Home(t, "hooks-shell-family")
	write(t, e, at(e, ".gemini/config/hooks.json"), `{"desktop notice": {"Stop": [{"type": "command", "command": "notify-send \"Claude finished\""}]}}`)
	for _, app := range Discover(e) {
		if app.Spec.ID != "antigravity" {
			continue
		}
		if got := hookNamed(t, app, "desktop notice").AlsoIn; !slices.Equal(got, []model.ClientID{"claude-code"}) {
			t.Errorf("the same line: also in %v", got)
		}
	}
}

// OpenCode's plugin folders (singular and plural, the user's and the project's) list
// .js and .ts files and plugin folders; other files are not plugins; doctor shows the folders.
func TestOpenCodePlugins(t *testing.T) {
	e := envtest.Home(t, "opencode-plugins", envtest.InProject("proj"))
	var app AppResult
	for _, a := range Discover(e) {
		if a.Spec.ID == "opencode" {
			app = a
		}
	}
	if !app.Present {
		t.Fatal("a plugin folder with plugins is a trace of OpenCode")
	}
	expectRows(t, e, app, []string{
		`skill user enabled "shared-skill" project=- parent=- file=.agents/skills/shared-skill`,
		`plugin user enabled "legacy-guard" project=- parent=- file=.config/opencode/plugin/legacy-guard.ts`,
		`plugin user enabled "notify-done" project=- parent=- file=.config/opencode/plugins/notify-done.js`,
		`plugin user enabled "session-tools" project=- parent=- file=.config/opencode/plugins/session-tools`,
		`plugin project enabled "team-guard" project=proj parent=- file=proj/.opencode/plugins/team-guard.ts`,
	})
	for _, p := range []string{".config/opencode/plugin", ".config/opencode/plugins", "proj/.opencode/plugins"} {
		if st, ok := lookedAt(app, at(e, p)); !ok || st != LookFound {
			t.Errorf("%s: looked %v %v", p, st, ok)
		}
	}
	if st, ok := lookedAt(app, at(e, "proj/.opencode/plugin")); !ok || st != LookMissing {
		t.Errorf("the missing folder is looked at too: %v %v", st, ok)
	}
	// A link in a plugin folder counts as what it leads to.
	if err := os.Symlink(at(e, ".config/opencode/plugins/notify-done.js"), at(e, ".config/opencode/plugins/linked.js")); err == nil {
		got := namesOf(discoverApp(t, e, "opencode"), model.KindPlugin)
		if !slices.Contains(got, "linked") {
			t.Errorf("linked plugin: %v", got)
		}
	}
}

// OpenCode is not shown when only the folders it shares with other apps hold
// something; neither do empty folders of its own (left by another tool) nor a file the system
// leaves in any folder it shows.
func TestOpenCodeAbsentWithSharedFoldersOnly(t *testing.T) {
	e := envtest.Home(t, "opencode-absent")
	for _, dir := range []string{".config/opencode/plugins", ".config/opencode/skills", ".local/share/opencode"} {
		if err := e.MkdirAll(at(e, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write(t, e, at(e, ".config/opencode/plugins/.DS_Store"), "")
	for _, app := range Discover(e) {
		switch app.Spec.ID {
		case "opencode":
			if app.Present || len(app.Extensions) != 0 {
				t.Errorf("opencode: present %v, %d extensions", app.Present, len(app.Extensions))
			}
		case "claude-code":
			// ~/.claude/skills is Claude Code's own folder: there it is a trace.
			if !app.Present || len(app.Extensions) != 1 {
				t.Errorf("claude-code: present %v, %d extensions", app.Present, len(app.Extensions))
			}
		}
	}
	// A plugin in the folder makes OpenCode present, with the shared skills it reads.
	write(t, e, at(e, ".config/opencode/plugins/notify.js"), "export const N = async () => ({})\n")
	for _, app := range Discover(e) {
		if app.Spec.ID == "opencode" && (!app.Present || len(app.Extensions) != 3) {
			t.Errorf("opencode with a plugin: present %v, %v", app.Present, describeAll(app.Extensions))
		}
	}
}

// An empty folder of its own is no trace; a file in it is.
func TestPresenceNeedsContent(t *testing.T) {
	for _, c := range Registry {
		for _, tmpl := range c.Spec.Detect {
			e := envtest.Home(t, "empty")
			p, ok := e.Expand(tmpl)
			if !ok || strings.HasSuffix(p, ".json") {
				continue
			}
			if err := e.MkdirAll(filepath.Join(p, "empty", "deeper"), 0o700); err != nil {
				t.Fatal(err)
			}
			if app := DiscoverOne(e, c); app.Present {
				t.Errorf("%s: empty folders at %s count as installed", c.Spec.ID, tmpl)
			}
			write(t, e, filepath.Join(p, "empty", "state.bin"), "x")
			if app := DiscoverOne(e, c); !app.Present {
				t.Errorf("%s: a file under %s is not a trace", c.Spec.ID, tmpl)
			}
		}
	}
}

// Antigravity's built-in skills of the CLI and the IDE are listed like any skill,
// and ~/.gemini/antigravity/mcp_config.json is read next to ~/.gemini/config/mcp_config.json.
func TestAntigravityBuiltinSkillsAndSecondMCPFile(t *testing.T) {
	e := envtest.Home(t, "antigravity-builtin")
	app := discoverApp(t, e, "antigravity")
	expectRows(t, e, app, []string{
		`remote-server user enabled "docs" project=- parent=- file=.gemini/config/mcp_config.json`,
		`local-server user enabled "legacy-notes" project=- parent=- file=.gemini/antigravity/mcp_config.json`,
		`skill user enabled "code-review" project=- parent=- file=.gemini/antigravity-cli/builtin/skills/code-review`,
		`skill user enabled "env-setup" project=- parent=- file=.gemini/antigravity-cli/builtin/skills/env-setup`,
		`skill user enabled "browser-check" project=- parent=- file=.gemini/antigravity-ide/builtin/skills/browser-check`,
	})
	for _, p := range []string{".gemini/antigravity/mcp_config.json", ".gemini/antigravity-cli/builtin/skills", ".gemini/antigravity-ide/builtin/skills"} {
		if st, ok := lookedAt(app, at(e, p)); !ok || st != LookFound {
			t.Errorf("%s: looked %v %v", p, st, ok)
		}
	}
	// The real file was empty: no problem, no server.
	write(t, e, at(e, ".gemini/antigravity/mcp_config.json"), "")
	if app := discoverApp(t, e, "antigravity"); len(app.Problems) != 0 || len(app.Extensions) != 4 {
		t.Errorf("an empty second file: problems %v, %v", app.Problems, describeAll(app.Extensions))
	}
	// The IDE's folder alone holds something of its own: Antigravity is there.
	e = envtest.Home(t, "empty")
	write(t, e, at(e, ".gemini/antigravity-ide/builtin/skills/browser-check/SKILL.md"), "# a\n")
	if app := discoverApp(t, e, "antigravity"); !app.Present {
		t.Error("the IDE's own folder is a trace of Antigravity")
	}
}
