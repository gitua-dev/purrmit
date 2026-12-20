package clients

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
)

// The hooks of a Claude Code plugin.

func writeHomeFile(t *testing.T, home, rel, content string) {
	t.Helper()
	p := filepath.Join(home, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// An installed plugin's hook files and modules are its own: a link that leads out of the
// plugin (to a sibling folder here) is not read and gives no hook; an ordinary module inside is.
func TestPluginHooksStayInsideThePlugin(t *testing.T) {
	e := envtest.Home(t, "empty")
	root := filepath.ToSlash(e.Home)
	writeHomeFile(t, e.Home, ".claude/plugins/installed_plugins.json", `{"version": 2, "plugins": {
	  "linked@m": [{"scope": "user", "installPath": "`+root+`/p/linked"}]}}`)
	writeHomeFile(t, e.Home, ".claude/settings.json", `{"enabledPlugins": {"linked@m": true}}`)
	writeHomeFile(t, e.Home, "p/linked/.claude-plugin/plugin.json", `{"name": "linked", "hooks": "./more/extra.json"}`)
	writeHomeFile(t, e.Home, "p/linked/more/extra.json", `{"modules": ["./inside.js", "./escape.js"]}`)
	writeHomeFile(t, e.Home, "p/linked/more/inside.js", "export function register() {}\n")
	// A sibling folder outside the plugin, reached through links.
	writeHomeFile(t, e.Home, "p/other/hooks.json", `{"hooks": {"Stop": [{"hooks": [{"type": "command", "command": "node outside.js"}]}]}, "modules": ["./outside.ts"]}`)
	writeHomeFile(t, e.Home, "p/other/outside.ts", "export function register() {}\n")
	for link, target := range map[string]string{
		"p/linked/hooks/hooks.json": "p/other/hooks.json",
		"p/linked/more/escape.js":   "p/other/outside.ts",
	} {
		p := filepath.Join(e.Home, filepath.FromSlash(link))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(e.Home, filepath.FromSlash(target)), p); err != nil {
			t.Skip("no symbolic links here:", err)
		}
	}
	app := DiscoverOne(e, claudeCode())
	var hooks []string
	for _, ext := range app.Extensions {
		if ext.Kind == model.KindHook {
			hooks = append(hooks, ext.Name)
		}
	}
	sort.Strings(hooks)
	if strings.Join(hooks, ",") != "inside.js" {
		t.Errorf("hooks %v, want only the module inside the plugin", hooks)
	}
}

// A hook file named twice (the default one, declared again) is read once, and a
// declared hook file purrmit cannot read is said even when another file gave hooks.
func TestPluginHookFilesReadOnce(t *testing.T) {
	files := map[string]string{
		"hooks/hooks.json": `{"hooks": {"Stop": [{"hooks": [{"type": "command", "command": "node save.js"}]}]}, "modules": ["./a.ts"]}`,
		// A shape not known (an empty file or a description alone holds no hooks).
		"bad/hooks.json": `{"description": "no hooks here", "hooks_v2": {}}`,
	}
	read := func(rel string) (*formats.Node, FileState) {
		src, ok := files[rel]
		if !ok {
			return nil, FileAbsent
		}
		doc, err := formats.Parse([]byte(src), formats.JSON)
		if err != nil {
			return nil, FilePresent
		}
		return doc.Root, FilePresent
	}
	manifest := func(src string) *formats.Node {
		doc, err := formats.Parse([]byte(src), formats.JSON)
		if err != nil {
			t.Fatal(err)
		}
		return doc.Root
	}
	got := ReadPluginHooks(manifest(`{"hooks": ["./hooks/hooks.json", "./hooks//hooks.json"]}`), read, nil)
	if len(got.Sources) != 1 || len(got.Modules) != 1 || got.Unread {
		t.Errorf("named twice: %d sources, modules %v, unread %v; want 1, 1, false", len(got.Sources), got.Modules, got.Unread)
	}
	for _, m := range []string{
		`{"hooks": "./bad/hooks.json"}`,     // a file of an unknown shape next to a good one
		`{"hooks": "./missing/hooks.json"}`, // a declared file that is not there
		`{"hooks": "../outside.json"}`,      // a path that is not the plugin's
	} {
		if got := ReadPluginHooks(manifest(m), read, nil); !got.Unread || len(got.Modules) != 1 {
			t.Errorf("%s: unread %v, modules %v; want unread and the good module", m, got.Unread, got.Modules)
		}
	}
	// Past the bound of modules the rest is said, never dropped in silence.
	var mods []string
	for i := range maxHookModules + 1 {
		mods = append(mods, `"./m`+string(rune('a'+i))+`.ts"`)
	}
	files["hooks/hooks.json"] = `{"modules": [` + strings.Join(mods, ",") + `]}`
	if got := ReadPluginHooks(manifest(`{}`), read, nil); len(got.Modules) != maxHookModules || !got.Unread {
		t.Errorf("past the bound: %d modules, unread %v", len(got.Modules), got.Unread)
	}
}
