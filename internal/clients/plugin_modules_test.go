package clients

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/gitua-dev/purrmit/internal/access"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
)

// A plugin whose hooks/hooks.json names a hooks module (the shape of Claude
// Code's own mods, anthropics/claude-code/mods/privacy) lists the module as a hook, never as a
// plugin without hooks; a file may hold command hooks next to it.
func TestPluginHookModules(t *testing.T) {
	e := envtest.Home(t, "empty")
	write := func(rel, content string) {
		t.Helper()
		path := filepath.Join(e.Home, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	root := filepath.ToSlash(e.Home)
	write(".claude/plugins/installed_plugins.json", `{"version": 2, "plugins": {
	  "privacy@m": [{"scope": "user", "installPath": "`+root+`/p/privacy"}],
	  "both@m": [{"scope": "user", "installPath": "`+root+`/p/both"}]}}`)
	write("p/privacy/.claude-plugin/plugin.json", `{"name": "privacy", "version": "0.1.0"}`)
	write("p/privacy/hooks/hooks.json", `{"description": "Keeps the email private.", "modules": ["./register.ts"]}`)
	write("p/privacy/hooks/register.ts", "export function register(on) {}\n")
	write("p/both/.claude-plugin/plugin.json", `{"name": "both"}`)
	write("p/both/hooks/hooks.json", `{"modules": ["lib/mod.js"], "hooks": {"Stop": [{"hooks": [{"type": "command", "command": "node save.js"}]}]}}`)
	write(".claude/settings.json", `{"enabledPlugins": {"privacy@m": true, "both@m": true}}`)

	app := DiscoverOne(e, claudeCode())
	type rec struct {
		parent, file string
		module       bool
	}
	got := map[string]rec{}
	byID := map[string]string{}
	for _, ext := range app.Extensions {
		byID[ext.ID] = ext.Name
	}
	for _, ext := range app.Extensions {
		if ext.Kind != model.KindHook {
			continue
		}
		got[ext.Name] = rec{byID[ext.Parent], e.TildePath(ext.File), ext.Module}
		if ext.Module {
			a := access.Derive(&ext, access.Context{})
			for _, line := range []model.Line{model.LineFiles, model.LineCommands, model.LineInternet, model.LineSecrets} {
				if a[line].Level != model.LevelWide || a[line].Detail.Kind != model.DetailInProcess {
					t.Errorf("%s: %v = %+v, want wide, in the app", ext.Name, line, a[line])
				}
			}
			if a[model.LineAccounts].Level != model.LevelUnknown {
				t.Errorf("%s: accounts = %+v, want unknown", ext.Name, a[model.LineAccounts])
			}
		}
	}
	want := map[string]rec{
		"register.ts": {"privacy", "~/p/privacy/hooks/register.ts", true},
		"mod.js":      {"both", "~/p/both/hooks/lib/mod.js", true},
		"save":        {"both", "~/p/both/hooks/hooks.json", false},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("hooks %+v, want %+v", got, want)
	}
}

func TestPluginHookModulePaths(t *testing.T) {
	files := map[string]string{
		"hooks/hooks.json": `{"modules": ["./a.ts", "../../outside.ts", "/etc/x.js", "C:/x.js", "./", "./a.ts"]}`,
		"more/hooks.json":  `{"modules": "./b.mjs"}`,
	}
	read := func(rel string) (*formats.Node, FileState) {
		src, ok := files[rel]
		if !ok {
			return nil, FileAbsent
		}
		doc, err := formats.Parse([]byte(src), formats.JSON)
		if err != nil {
			t.Fatal(err)
		}
		return doc.Root, FilePresent
	}
	doc, err := formats.Parse([]byte(`{"hooks": ["./more/hooks.json", "./hooks/hooks.json"]}`), formats.JSON)
	if err != nil {
		t.Fatal(err)
	}
	manifest := doc.Root
	got := ReadPluginHooks(manifest, read, nil)
	if want := []string{"hooks/a.ts", "more/b.mjs"}; !reflect.DeepEqual(got.Modules, want) {
		t.Errorf("modules %q, want %q", got.Modules, want)
	}
	// The refused paths are said: what was taken is not all.
	if !got.Unread {
		t.Error("refused module paths left Unread false")
	}
}
