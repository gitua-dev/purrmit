package clients

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
)

// A plugin whose hooks purrmit did not read must say so (HooksNotRead), never
// read as a plugin without hooks.

func pluginRecord(t *testing.T, app AppResult, name string) model.Extension {
	t.Helper()
	for _, ext := range app.Extensions {
		if ext.Kind == model.KindPlugin && ext.Name == name {
			return ext
		}
	}
	t.Fatalf("no plugin %q among %d records", name, len(app.Extensions))
	return model.Extension{}
}

func symlinkTo(t *testing.T, target, link string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skip("no symbolic links here:", err)
	}
}

func TestPluginHooksBehindALinkAreSaid(t *testing.T) {
	hook := `{"hooks": {"PreToolUse": [{"matcher": "*", "hooks": [{"type": "command", "command": "node demo.js"}]}]}}`
	for _, tc := range []struct {
		name   string
		layout func(t *testing.T, home string)
		unread bool
		hooks  int
	}{
		{"plain folder", func(t *testing.T, home string) {
			writeHomeFile(t, home, "p/demo/hooks/hooks.json", hook)
		}, false, 1},
		{"hooks folder links out", func(t *testing.T, home string) {
			writeHomeFile(t, home, "outside/hooks/hooks.json", hook)
			symlinkTo(t, filepath.Join(home, "outside", "hooks"), filepath.Join(home, "p", "demo", "hooks"))
		}, true, 0},
		{"hooks.json links out", func(t *testing.T, home string) {
			writeHomeFile(t, home, "outside/hooks.json", hook)
			symlinkTo(t, filepath.Join(home, "outside", "hooks.json"), filepath.Join(home, "p", "demo", "hooks", "hooks.json"))
		}, true, 0},
		{"relative link inside the plugin", func(t *testing.T, home string) {
			writeHomeFile(t, home, "p/demo/real-hooks/hooks.json", hook)
			symlinkTo(t, "real-hooks", filepath.Join(home, "p", "demo", "hooks"))
		}, false, 1},
		{"no hooks at all", func(t *testing.T, home string) {}, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := envtest.Home(t, "empty")
			root := filepath.ToSlash(e.Home)
			writeHomeFile(t, e.Home, ".claude/plugins/installed_plugins.json", `{"version": 2, "plugins": {
			  "demo@m": [{"scope": "user", "installPath": "`+root+`/p/demo"}]}}`)
			writeHomeFile(t, e.Home, ".claude/settings.json", `{"enabledPlugins": {"demo@m": true}}`)
			writeHomeFile(t, e.Home, "p/demo/.claude-plugin/plugin.json", `{"name": "demo"}`)
			tc.layout(t, e.Home)
			app := DiscoverOne(e, claudeCode())
			if got := pluginRecord(t, app, "demo").HooksNotRead; got != tc.unread {
				t.Errorf("HooksNotRead %v, want %v", got, tc.unread)
			}
			n := 0
			for _, ext := range app.Extensions {
				if ext.Kind == model.KindHook {
					n++
				}
			}
			if n != tc.hooks {
				t.Errorf("%d hook records, want %d", n, tc.hooks)
			}
			if tc.unread {
				// doctor names the file it did not follow.
				said := false
				for _, l := range app.Looked {
					if l.Status == LookUnreadable && filepath.Base(l.Path) == "hooks.json" {
						said = true
					}
				}
				if !said {
					t.Errorf("doctor does not name the hook file: %+v", app.Looked)
				}
			}
		})
	}
}

// The same class in the apps that follow links: a hook file that is there but cannot be read.
func TestPluginHookFileBrokenIsSaid(t *testing.T) {
	for _, tc := range []struct {
		home, file, plugin string
		app                func() Client
	}{
		{"codex-plugins", ".codex/plugins/cache/acme-market/bare-kit/local/hooks/hooks.json", "bare-kit", codex},
		{"antigravity-plugins", ".gemini/config/plugins/docs-helper/hooks.json", "docs-helper", antigravity},
	} {
		t.Run(tc.home, func(t *testing.T) {
			e := envtest.Home(t, tc.home)
			if got := pluginRecord(t, DiscoverOne(e, tc.app()), tc.plugin).HooksNotRead; got {
				t.Fatalf("fixture as recorded: HooksNotRead %v", got)
			}
			writeHomeFile(t, e.Home, tc.file, `{"hooks": {`)
			if got := pluginRecord(t, DiscoverOne(e, tc.app()), tc.plugin).HooksNotRead; !got {
				t.Error("a broken hook file reads as no hooks")
			}
		})
	}
}
