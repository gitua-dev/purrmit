package clients

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
)

// FuzzPluginFiles feeds the same arbitrary bytes to every file the plugin readers of Claude Code
// (synced), Codex and Antigravity open: manifests, server files, hook files, skill files and
// config.toml. None may panic or open a file outside the home (the jailed environment fails the
// test), and every text that could reach a screen must be clean.
func FuzzPluginFiles(f *testing.F) {
	root := filepath.Join(envtest.RepoRoot(f), "tests", "fixtures", "homes")
	for _, set := range []string{"claude-code-synced", "codex-plugins", "antigravity-plugins"} {
		_ = filepath.WalkDir(filepath.Join(root, set), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			if data, err := os.ReadFile(path); err == nil {
				f.Add(data)
			}
			return nil
		})
	}
	f.Add([]byte(`{"name": "x\u001b[31m", "skills": ["../../..", "./a", "/etc"], "hooks": ["./h.json", {"hooks": {"Stop": 5}}], "mcpServers": ["../x.json", {"s": {"url": 5}}]}`))
	f.Add([]byte("[plugins.\"a@b\"]\nenabled = \"yes\"\n[plugins.\"../x@..\"]\n"))
	f.Add([]byte(`{"g": {"enabled": false, "Stop": [{"command": {}}], "PreToolUse": [{"matcher": 1, "hooks": [5]}]}}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		body := string(data)
		e := envtest.Home(t, "empty", envtest.InProject("proj"))
		put := func(rel string) { write(t, e, at(e, rel), body) }

		put(".claude/plugins/synced/org/manifest.json")
		for _, name := range []string{".claude-plugin/plugin.json", ".mcp.json", ".lsp.json", "monitors/monitors.json", "hooks/hooks.json", "skills/s/SKILL.md", "SKILL.md"} {
			put(".claude/plugins/synced/org/p/" + name)
		}
		put(".claude/plugins/synced/org/q/.mcp.json")

		write(t, e, at(e, ".codex/config.toml"), "[plugins.\"p@mk\"]\nenabled = true\n[plugins.\"r@mk\"]\n")
		cache := ".codex/plugins/cache/mk/p/1.0.0/"
		for _, name := range []string{".codex-plugin/plugin.json", "plugin.json", ".mcp.json", "mcp.json", "hooks/hooks.json", "skills/s/SKILL.md", "skills/SKILL.md"} {
			put(cache + name)
		}
		put(".codex/skills/s/SKILL.md")

		agy := ".gemini/config/plugins/p/"
		for _, name := range []string{"plugin.json", ".antigravity-plugin/plugin.json", "mcp_config.json", "hooks.json", "skills/s/SKILL.md", "skills/SKILL.md"} {
			put(agy + name)
		}
		put(".gemini/config/skills/s/SKILL.md")

		for _, app := range Discover(e) {
			for _, ext := range app.Extensions {
				assertClean(t, ext)
				for _, s := range []string{ext.AppKey, ext.Project} {
					if s != "" && strings.ContainsAny(s, "\x1b\x07") {
						t.Fatalf("%s: an escape in %q", ext.Name, s)
					}
				}
				if ext.Parent != "" && ext.Scope != model.ScopePlugin {
					t.Fatalf("%s: a part with scope %s", ext.Name, ext.Scope.Code())
				}
			}
		}

		// config.toml alone, with the arbitrary bytes as its content
		e = envtest.Home(t, "empty")
		write(t, e, at(e, ".codex/config.toml"), body)
		for _, ext := range DiscoverOne(e, codex()).Extensions {
			assertClean(t, ext)
		}
	})
}
