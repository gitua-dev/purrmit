package clients

import (
	"path/filepath"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
)

// A broken manifest or server file of a plugin once read as the app's own
// settings ("<app>: не зміг прочитати налаштування"). Its Problem names the plugin; a broken
// settings file of the app names none.
func TestPluginFileProblemNamesThePlugin(t *testing.T) {
	ccPlugin := func(t *testing.T, home string) {
		root := filepath.ToSlash(home)
		writeHomeFile(t, home, ".claude/plugins/installed_plugins.json", `{"version": 2, "plugins": {
		  "demo@m": [{"scope": "user", "installPath": "`+root+`/p/demo"}]}}`)
		writeHomeFile(t, home, ".claude/settings.json", `{"enabledPlugins": {"demo@m": true}}`)
		writeHomeFile(t, home, "p/demo/.claude-plugin/plugin.json", `{"name": "demo"}`)
	}
	for _, tc := range []struct {
		name, home, file, plugin string
		setup                    func(t *testing.T, home string)
		app                      func() Client
		line                     int
	}{
		{"claude code server file", "empty", "p/demo/.mcp.json", "demo", ccPlugin, claudeCode, 2},
		{"claude code manifest", "empty", "p/demo/.claude-plugin/plugin.json", "demo", ccPlugin, claudeCode, 2},
		{"claude code own settings", "empty", ".claude/settings.json", "", ccPlugin, claudeCode, 2},
		{"codex server file", "codex-plugins", ".codex/plugins/cache/acme-market/bare-kit/local/.mcp.json", "bare-kit", nil, codex, 2},
		{"antigravity server file", "antigravity-plugins", ".gemini/config/plugins/docs-helper/mcp_config.json", "docs-helper", nil, antigravity, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := envtest.Home(t, tc.home)
			if tc.setup != nil {
				tc.setup(t, e.Home)
			}
			writeHomeFile(t, e.Home, tc.file, "{\n  \"mcpServers\": {,\n")
			app := DiscoverOne(e, tc.app())
			want := filepath.Join(e.Home, filepath.FromSlash(tc.file))
			for _, p := range app.Problems {
				if p.File != want {
					continue
				}
				if p.Plugin != tc.plugin {
					t.Errorf("Plugin %q, want %q", p.Plugin, tc.plugin)
				}
				if p.Line != tc.line {
					t.Errorf("Line %d, want %d", p.Line, tc.line)
				}
				return
			}
			t.Fatalf("no problem for %s among %+v", want, app.Problems)
		})
	}
}

// A skill whose frontmatter name is not its folder's keeps the folder as Name (the
// identity) and carries its own name as Title; a skill named like its folder has no Title.
func TestSkillTitleFromFrontmatter(t *testing.T) {
	e := envtest.Home(t, "empty")
	writeHomeFile(t, e.Home, ".claude/skills/summarize-changes/SKILL.md", "---\nname: summarize\ndescription: Sum up.\n---\nBody.\n")
	writeHomeFile(t, e.Home, ".claude/skills/plain/SKILL.md", "---\nname: plain\n---\nBody.\n")
	got := map[string]string{}
	for _, ext := range DiscoverOne(e, claudeCode()).Extensions {
		got[ext.Name] = ext.Title
	}
	if title, ok := got["summarize-changes"]; !ok || title != "summarize" {
		t.Errorf("summarize-changes: Title %q (found %v), want summarize", title, ok)
	}
	if title, ok := got["plain"]; !ok || title != "" {
		t.Errorf("plain: Title %q (found %v), want none", title, ok)
	}
}
