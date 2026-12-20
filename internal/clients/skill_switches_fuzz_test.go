package clients

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
)

// FuzzSkillSwitchesAndHookNames feeds arbitrary bytes to these readers:
// the [skills] table of Codex's config.toml (rules by path and by name, [skills.bundled]), the
// hook files of Antigravity (names of hook groups) and of Claude Code and Codex (names from shell
// lines), and the plugin folders of OpenCode. No panic, no file outside the home (the jailed
// environment fails the test), clean text, and the switches only ever turn a skill off.
func FuzzSkillSwitchesAndHookNames(f *testing.F) {
	for _, file := range []string{
		"codex-skills-config/.codex/config.toml",
		"hooks-shell-family/.gemini/config/hooks.json",
		"hooks-shell-family/.claude/settings.json",
		"hooks-shell-family/.codex/hooks.json",
	} {
		if data, err := os.ReadFile(filepath.Join(envtest.RepoRoot(f), "tests", "fixtures", "homes", filepath.FromSlash(file))); err == nil {
			f.Add(data)
		}
	}
	f.Add([]byte("[[skills.config]]\npath = \"~\"\nenabled = false\n[[skills.config]]\npath = \"../../../../etc/x\"\nenabled = false\n[[skills.config]]\nname = 5\nenabled = false\n"))
	f.Add([]byte("[skills]\nconfig = 3\nbundled = \"no\"\n"))
	f.Add([]byte(`{"a\u001b[31m": {"Stop": [{"type": "command", "command": "[ -x /p ] && /p"}]}, "": {"Stop": [{"type": "command", "command": ":"}]}}`))
	// Handlers without a type, line breaks, wrappers, the whole [skills]
	// table, exports of a plugin folder.
	f.Add([]byte(`{"n": {"Stop": [{"command": "test -x /a\nexec env A=1 /b"}], "PreToolUse": [{"hooks": [{"command": "nice -n 5 x"}]}]}}`))
	f.Add([]byte("[skills]\nmax_context_tokens = 0x10\ninclude_instructions = true\nbundled = { enabled = false }\n"))
	f.Add([]byte(`{"name": "r", "exports": {"./*": {"import": "./dist/*.js"}, ".": ["./a.js", {"node": "./b.js"}]}}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		body := string(data)
		e := envtest.Home(t, "codex-skills-config")
		write(t, e, at(e, ".codex/config.toml"), body)
		for _, ext := range DiscoverOne(e, codex()).Extensions {
			assertClean(t, ext)
		}

		e = envtest.Home(t, "empty", envtest.InProject("proj"))
		for _, rel := range []string{".gemini/config/hooks.json", ".claude/settings.json", ".codex/hooks.json"} {
			write(t, e, at(e, rel), body)
		}
		write(t, e, at(e, ".config/opencode/plugins/p.js"), body)
		write(t, e, at(e, "proj/.opencode/plugin/q/tui.js"), body)
		write(t, e, at(e, ".config/opencode/plugins/r/package.json"), body)
		for _, cl := range []Client{claudeCode(), codex(), antigravity(), openCode()} {
			app := DiscoverOne(e, cl)
			names := map[string]bool{}
			for _, ext := range app.Extensions {
				assertClean(t, ext)
				if ext.Kind != model.KindHook || ext.Parent != "" {
					continue
				}
				key := ext.File + "\x00" + ext.Name
				if names[key] {
					t.Fatalf("%s: two hooks of one file named %q", app.Spec.ID, ext.Name)
				}
				names[key] = true
			}
		}
	})
}
