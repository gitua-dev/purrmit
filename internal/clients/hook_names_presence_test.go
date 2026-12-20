package clients

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
)

// Hook names and presence rules.

// An operand of a test is never a hook's name, key, ID or group, even when it
// holds a slash; a line with no program keeps no part of itself in the record either.
func TestHookValuesStayOutOfNames(t *testing.T) {
	e := envtest.Home(t, "empty")
	write(t, e, at(e, ".claude/settings.json"), `{"hooks": {
		"Stop": [{"hooks": [{"type": "command", "command": "test -n 'FIXTURE-SECRET/with/slash' && :"}]}],
		"PreToolUse": [{"matcher": "*", "hooks": [{"type": "command", "command": "if [ \"$T\" = FIXTURE-SECRET/two ]; then :; fi"}]}],
		"SessionStart": [{"hooks": [{"type": "command", "command": "API_TOKEN=FIXTURE-SECRET-assign"}]}],
		"SessionEnd": [{"hooks": [{"type": "command", "command": "if grep -q x FIXTURE-SECRET/three; then :; fi"}]}]
	}}`)
	app := discoverApp(t, e, "claude-code")
	hooks := 0
	for _, a := range Discover(e) {
		for _, ext := range a.Extensions {
			if ext.Kind != model.KindHook {
				continue
			}
			hooks++
			for _, part := range []string{"FIXTURE", "SECRET", "with/slash", "slash", "/two", "three", "assign"} {
				for _, s := range []string{ext.Name, ext.Program, ext.ID, ext.Group} {
					if strings.Contains(s, part) {
						t.Errorf("%s %q: %q holds %q", a.Spec.ID, ext.Name, s, part)
					}
				}
			}
		}
	}
	if hooks != 4 || len(app.Extensions) != 4 {
		t.Errorf("%d hooks: %v", hooks, describeAll(app.Extensions))
	}
}

// A relative program path is not one file wherever it stands: two apps that run
// `./hook.sh` from other folders, or a path under a variable only one app sets, are two hooks.
// An absolute path (the home folder included) still links, and so does the same line.
func TestRelativeProgramsDoNotLink(t *testing.T) {
	apps := discoverAll(t, "hooks-relative")
	for _, name := range []string{"hook", "check"} {
		cc, cx := hookNamed(t, apps["claude-code"], name), hookNamed(t, apps["codex"], name)
		if cc.Program != cx.Program {
			t.Errorf("%s: the fixture means one key, got %q and %q", name, cc.Program, cx.Program)
		}
		if len(cc.AlsoIn) != 0 || len(cx.AlsoIn) != 0 || cc.Group == cx.Group {
			t.Errorf("%s (%s): linked, also in %v / %v", name, cc.Program, cc.AlsoIn, cx.AlsoIn)
		}
	}
	if got := hookNamed(t, apps["claude-code"], "shared-hook").AlsoIn; !slices.Equal(got, []model.ClientID{"codex"}) {
		t.Errorf("an absolute path in two apps: also in %v", got)
	}

	// The same relative line in both apps is one hook.
	e := envtest.Home(t, "hooks-relative")
	write(t, e, at(e, ".codex/hooks.json"), `{"hooks": {"Stop": [{"hooks": [{"type": "command", "command": "cd /work/a && ./hook.sh Stop"}]}]}}`)
	for _, app := range Discover(e) {
		if app.Spec.ID == "codex" {
			if got := hookNamed(t, app, "hook").AlsoIn; !slices.Equal(got, []model.ClientID{"claude-code"}) {
				t.Errorf("the same line: also in %v", got)
			}
		}
	}
}

// absoluteProgram expands the home folder and a variable of the environment, nothing else.
func TestAbsoluteProgram(t *testing.T) {
	e := envtest.Home(t, "empty", envtest.OS("windows"), envtest.Var("APPDATA", "C:/Users/u/AppData/Roaming"))
	for key, want := range map[string]bool{
		"~/bin/x.sh": true, "/opt/x": true, "C:/tools/x.exe": true, "%APPDATA%/tool/x.cmd": true,
		"${APPDATA}/x.cmd": true, "%LocalAppData%/x.exe": true, "./hook.sh": false, "run.cmd": false, "hooks/x.sh": false,
		"$CLAUDE_PROJECT_DIR/.claude/hooks/x.sh": false, "%NOT_SET%/x.cmd": false, "$HOMEDIR/x": false,
	} {
		if got := absoluteProgram(e, key); got != want {
			t.Errorf("%q: %v, want %v", key, got, want)
		}
	}
}

// In Antigravity a handler without "type" is a command (the docs' default); a handler
// of another type is not. Claude Code keeps its rule: no type, no command.
func TestAntigravityHandlerWithoutType(t *testing.T) {
	e := envtest.Home(t, "empty")
	write(t, e, at(e, ".gemini/config/hooks.json"), `{
		"reminder": {"PreInvocation": [{"command": "/opt/hooks/remind.sh"}]},
		"guard": {"PreToolUse": [{"matcher": "*", "hooks": [{"command": "/opt/hooks/guard.sh", "timeout": 5}]}]},
		"web": {"Stop": [{"type": "http", "url": "https://example.invalid"}]}
	}`)
	app := discoverApp(t, e, "antigravity")
	if got := namesOf(app, model.KindHook); !slices.Equal(got, []string{"reminder", "guard"}) {
		t.Fatalf("hooks %q", got)
	}
	if p := hookNamed(t, app, "reminder").Program; p != "/opt/hooks/remind.sh" {
		t.Errorf("reminder runs %q", p)
	}
	write(t, e, at(e, ".claude/settings.json"), `{"hooks": {"Stop": [{"hooks": [{"command": "/opt/hooks/remind.sh"}]}]}}`)
	// In the app's own settings such a handler is a record that says it was
	// not read, never a command.
	cc := discoverApp(t, e, "claude-code")
	for _, ext := range cc.Extensions {
		if ext.Kind == model.KindHook && (ext.Handler != model.HandlerUnread || ext.Launch != nil) {
			t.Errorf("claude code, no type: %+v", ext)
		}
	}
	if got := namesOf(cc, model.KindHook); len(got) != 1 {
		t.Errorf("claude code, no type: %q", got)
	}
}

// A line break ends a command for the reader, and the record keeps it: the checks read both
// commands. The displayed line is made one line by the presenter.
func TestLineBreaksEndCommands(t *testing.T) {
	e := envtest.Home(t, "empty")
	write(t, e, at(e, ".claude/settings.json"), `{"hooks": {"Stop": [{"hooks": [{"type": "command", "command": "test -x /opt/preflight\n/opt/hooks/run.sh --event Stop"}]}]}}`)
	write(t, e, at(e, ".gemini/config/hooks.json"), `{"Stop": [{"command": "[ -x /opt/preflight ]\n/opt/hooks/after.sh"}]}`)
	for _, c := range []struct {
		id         model.ClientID
		name, prog string
	}{{"claude-code", "run", "/opt/hooks/run.sh"}, {"antigravity", "after", "/opt/hooks/after.sh"}} {
		h := hookNamed(t, discoverApp(t, e, c.id), c.name)
		if h.Program != c.prog || !strings.Contains(h.Events[0].Command, "\n"+c.prog) || h.Launch.Command != h.Events[0].Command {
			t.Errorf("%s: %q runs %q, line %q", c.id, h.Name, h.Program, h.Events[0].Command)
		}
	}
}

// The wrappers in front of the program are not its name.
func TestWrappersInSettings(t *testing.T) {
	e := envtest.Home(t, "empty")
	write(t, e, at(e, ".claude/settings.json"), `{"hooks": {
		"Stop": [{"hooks": [{"type": "command", "command": "exec env MODE=1 /opt/tool/notify.sh"}]}],
		"PreToolUse": [{"matcher": "*", "hooks": [{"type": "command", "command": "nice -n 5 timeout 10 /opt/tool/guard"}]}],
		"SessionEnd": [{"hooks": [{"type": "command", "command": "env -u MODE command -p /opt/tool/notify.sh --end"}]}]
	}}`)
	if got := namesOf(discoverApp(t, e, "claude-code"), model.KindHook); !slices.Equal(got, []string{"notify", "guard"}) {
		t.Errorf("hooks %q", got)
	}
}

// Codex reads the whole [skills] table; one invalid field anywhere in it and none of
// its rules apply. Unknown fields are not an error.
func TestCodexSkillsTableValidatedWhole(t *testing.T) {
	const rule = "\n[[skills.config]]\npath = \"~/.codex/skills/hatch-pet/SKILL.md\"\nenabled = false\n"
	for field, applies := range map[string]bool{
		"":                                     true,
		"include_instructions = false":         true,
		"max_context_tokens = 5_000":           true,
		"max_context_tokens = 0x10":            true,
		"some_future_field = 1":                true,
		"bundled = { enabled = true }":         true,
		"include_instructions = \"yes\"":       false,
		"max_context_tokens = 0":               false,
		"max_context_tokens = -1":              false,
		"max_context_tokens = 1.5":             false,
		"max_context_tokens = \"100\"":         false,
		"bundled = true":                       false,
		"bundled = { enabled = \"no\" }":       false,
		"max_context_tokens = 1979-05-27":      false,
		"include_instructions = [true]":        false,
		"bundled = { enabled = false, x = 1 }": true,
	} {
		e := envtest.Home(t, "codex-skills-config")
		write(t, e, at(e, ".codex/config.toml"), "[skills]\n"+field+"\n"+rule)
		got := codexSkillRows(t, discoverApp(t, e, "codex"))
		want := "enabled"
		if applies {
			want = "disabled"
		}
		if got["hatch-pet"] != want {
			t.Errorf("%q: hatch-pet %q, want %q", field, got["hatch-pet"], want)
		}
	}
}

// A folder in a plugin folder is a plugin only with an entry point OpenCode accepts;
// the .opencode folders above the working folder are read up to the repository root, or up to
// the home folder when there is no repository, and doctor lists them.
func TestOpenCodePluginEntryPointsAndAncestors(t *testing.T) {
	e := envtest.Home(t, "opencode-entrypoints", envtest.InProject("repo/app/sub"))
	if err := e.MkdirAll(at(e, "repo/.git"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := e.MkdirAll(at(e, ".config/opencode/plugins/really-empty"), 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, e, at(e, "outside.ts"), "export default {}\n")
	if err := e.MkdirAll(at(e, ".config/opencode/plugins/escape"), 0o700); err != nil {
		t.Fatal(err)
	}
	linked := os.Symlink(at(e, "outside.ts"), at(e, ".config/opencode/plugins/escape/index.ts")) == nil
	app := discoverApp(t, e, "opencode")
	want := []string{"gui-only", "tui-only", "with-exports", "with-index", "with-server", "app-guard", "repo-guard"}
	got := namesOf(app, model.KindPlugin)
	if !slices.Equal(got, want) {
		t.Errorf("plugins %q, want %q (escape linked: %v)", got, want, linked)
	}
	for _, p := range []string{"repo/app/.opencode/plugin", "repo/.opencode/plugins"} {
		if st, ok := lookedAt(app, at(e, p)); !ok || st != LookFound {
			t.Errorf("%s: looked %v %v", p, st, ok)
		}
	}
	for _, p := range []string{"repo/app/sub/.opencode/plugins", "repo/app/.opencode/plugins", "repo/.opencode/plugin"} {
		if st, ok := lookedAt(app, at(e, p)); !ok || st != LookMissing {
			t.Errorf("%s: looked %v %v", p, st, ok)
		}
	}
	if _, ok := lookedAt(app, at(e, ".opencode/plugins")); ok {
		t.Error("the home folder is above the repository root")
	}
	for _, ext := range app.Extensions {
		if ext.Kind == model.KindPlugin && strings.Contains(ext.File, "/repo/") && (ext.Scope != model.ScopeProject || ext.Project != e.Cwd) {
			t.Errorf("%s: scope %v project %q", ext.Name, ext.Scope, ext.Project)
		}
	}

	// No repository: up to the home folder, which is read too.
	if err := os.Remove(at(e, "repo/.git")); err != nil {
		t.Fatal(err)
	}
	got = namesOf(discoverApp(t, e, "opencode"), model.KindPlugin)
	if !slices.Contains(got, "home-guard") || !slices.Contains(got, "repo-guard") {
		t.Errorf("without a repository: %q", got)
	}
	// Started in the home folder or outside it: no folder above is read.
	e2 := envtest.Home(t, "opencode-entrypoints")
	if got := namesOf(discoverApp(t, e2, "opencode"), model.KindPlugin); slices.Contains(got, "repo-guard") || !slices.Contains(got, "home-guard") {
		t.Errorf("in the home folder: %q", got)
	}
}

// An app's program on PATH is a trace of the app (found without running it, only in
// absolute folders of PATH); a file there that cannot run is not.
func TestProgramOnPathIsATrace(t *testing.T) {
	e := envtest.Home(t, "empty", envtest.InProject("proj"), envtest.Var("PATH", "relative/bin::/nonexistent-outside-the-jail:{home}/bin"))
	write(t, e, at(e, "proj/opencode.json"), `{"mcp": {"servers": {"docs": {"type": "remote", "url": "https://docs.example.invalid/mcp"}}}}`)
	openCode := func() AppResult {
		for _, a := range Discover(e) {
			if a.Spec.ID == "opencode" {
				return a
			}
		}
		t.Fatal("no opencode")
		return AppResult{}
	}
	if openCode().Present {
		t.Fatal("no program, no folder of its own: not present")
	}
	write(t, e, at(e, "bin/opencode"), "#!/bin/sh\n")
	if openCode().Present {
		t.Error("a file that cannot run is no program")
	}
	if err := os.Chmod(at(e, "bin/opencode"), 0o755); err != nil {
		t.Fatal(err)
	}
	app := openCode()
	if !app.Present || len(app.Extensions) != 1 {
		t.Errorf("opencode on PATH with a project file: present %v, %v", app.Present, describeAll(app.Extensions))
	}
	if app := discoverApp(t, e, "codex"); app.Present {
		t.Error("another app's program is no trace of codex")
	}

	// Windows: PATHEXT decides, the execute bit does not.
	w := envtest.Home(t, "empty", envtest.OS("windows"), envtest.Var("PATH", "{home}/bin"))
	write(t, w, at(w, "bin/codex.cmd"), "@echo off\n")
	write(t, w, at(w, "bin/gemini"), "")
	if !discoverApp(t, w, "codex").Present || discoverApp(t, w, "gemini-cli").Present {
		t.Error("windows: codex.cmd is a program, gemini without an extension is not")
	}
}

// Every app with a program of its own names it in its data file.
func TestProgramsInData(t *testing.T) {
	for _, c := range Registry {
		if c.Spec.ID != "claude-desktop" && len(c.Spec.Programs) == 0 {
			t.Errorf("%s: no programs", c.Spec.ID)
		}
		for _, p := range c.Spec.Programs {
			if p == "" || strings.ContainsAny(p, `/\ `) {
				t.Errorf("%s: program %q", c.Spec.ID, p)
			}
		}
	}
}

// The Vim extension's ~/.codeium (config.json, bin/) is not Devin Desktop; the
// desktop app's own folders are.
func TestDevinNotFromVimExtension(t *testing.T) {
	e := envtest.Home(t, "devin-vim-only")
	if app := discoverApp(t, e, "devin-desktop"); app.Present {
		t.Error("the Vim extension's files make Devin Desktop present")
	}
	for _, p := range []string{".codeium/windsurf/global_workflows/a.md", ".codeium/windsurf-next/argv.json", ".windsurf/worktrees/repo/README.md"} {
		e := envtest.Home(t, "devin-vim-only")
		write(t, e, at(e, p), "x\n")
		if app := discoverApp(t, e, "devin-desktop"); !app.Present {
			t.Errorf("%s is Devin Desktop's own", p)
		}
	}
	// The legacy MCP file Devin Desktop reads is its own too.
	write(t, e, at(e, ".codeium/mcp_config.json"), `{"mcpServers": {}}`)
	if app := discoverApp(t, e, "devin-desktop"); !app.Present {
		t.Error("~/.codeium/mcp_config.json")
	}
}
