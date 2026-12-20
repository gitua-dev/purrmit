package clients

import (
	"fmt"
	"os"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
)

const codexCacheDir = ".codex/plugins/cache/"

func codexApp(t *testing.T, set string, opts ...envtest.Option) (*env.Env, AppResult) {
	t.Helper()
	e := envtest.Home(t, set, opts...)
	app := discoverApp(t, e, "codex")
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

// memoryKeys is the identity the verdict memory remembers a record by (internal/verdict `key`): the ID,
// with the folder of the plugin replaced by the plugin's own key.
func memoryKeys(e *env.Env, app AppResult) []string {
	byID := map[string]*model.Extension{}
	for i := range app.Extensions {
		byID[app.Extensions[i].ID] = &app.Extensions[i]
	}
	var out []string
	for i := range app.Extensions {
		ext := &app.Extensions[i]
		root := ext
		if ext.Kind != model.KindPlugin {
			root = byID[ext.Parent]
		}
		if root == nil || root.Kind != model.KindPlugin || root.AppKey == "" {
			out = append(out, ext.ID)
			continue
		}
		out = append(out, strings.Replace(ext.ID, e.TildePath(root.File), "plugin:"+root.AppKey, 1))
	}
	sort.Strings(out)
	return out
}

// The plugins of config.toml with their content from the cache, a plugin switched off,
// a plugin whose cache folder is missing, the skills folder without .system.
func TestCodexPlugins(t *testing.T) {
	e, app := codexApp(t, "codex-plugins")
	kit := codexCacheDir + "acme-market/review-kit/1.4.0"
	off := codexCacheDir + "acme-market/off-kit/0.2.0"
	bare := codexCacheDir + "acme-market/bare-kit/local"
	expectRows(t, e, app, []string{
		`skill user enabled "my-skill" project=- parent=- file=.codex/skills/my-skill`,
		// the skills Codex ships with are read like any other
		`skill user enabled "skill-creator" project=- parent=- file=.codex/skills/.system/skill-creator`,
		`skill user enabled "skill-installer" project=- parent=- file=.codex/skills/.system/skill-installer`,

		`plugin user enabled "review-kit" project=- parent=- file=` + kit,
		`skill plugin enabled "explain" project=- parent=review-kit file=` + kit + `/skills/explain`,
		`skill plugin enabled "review" project=- parent=review-kit file=` + kit + `/skills/review`,
		`remote-server plugin enabled "reviewer-api" project=- parent=review-kit file=` + kit + `/.mcp.json`,
		`local-server plugin enabled "local-tool" project=- parent=review-kit file=` + kit + `/.mcp.json`,
		`remote-server plugin disabled "muted" project=- parent=review-kit file=` + kit + `/.mcp.json`,
		// the manifest names its hooks inline, so hooks/hooks.json is not read
		`hook plugin enabled "check" project=- parent=review-kit file=` + kit + `/.codex-plugin/plugin.json`,

		`plugin user disabled "off-kit" project=- parent=- file=` + off,
		`skill plugin disabled "quiet" project=- parent=off-kit file=` + off + `/skills/quiet`,
		`remote-server plugin disabled "off-api" project=- parent=off-kit file=` + off + `/.mcp.json`,
		`hook plugin disabled "off-hook" project=- parent=off-kit file=` + off + `/hooks/hooks.json`,

		// enabled in config.toml, no folder in the cache: still a row
		`plugin user enabled "ghost-kit" project=- parent=- file=` + codexCacheDir + `acme-market/ghost-kit`,

		// no "enabled" key: on. Portable layout: plugin.json and mcp.json at the root
		`plugin user enabled "bare-kit" project=- parent=- file=` + bare,
		`skill plugin enabled "hello" project=- parent=bare-kit file=` + bare + `/skills/hello`,
		`remote-server plugin enabled "portable" project=- parent=bare-kit file=` + bare + `/mcp.json`,
		`hook plugin enabled "start" project=- parent=bare-kit file=` + bare + `/hooks/hooks.json`,

		// two versions in the cache: 0.10.0 is newer than 0.9.0
		`plugin user enabled "multi" project=- parent=- file=` + codexCacheDir + `acme-market/multi/0.10.0`,
		`skill plugin enabled "new" project=- parent=multi file=` + codexCacheDir + `acme-market/multi/0.10.0/skills/new`,

		`plugin user enabled "broken-kit" project=- parent=- file=` + codexCacheDir + `other-market/broken-kit/1.0.0`,
		`skill plugin enabled "survivor" project=- parent=broken-kit file=` + codexCacheDir + `other-market/broken-kit/1.0.0/skills/survivor`,

		// a name that would leave the cache is a row and nothing is opened for it
		`plugin user enabled "../escape" project=- parent=- file=.codex/plugins/cache/___escape@acme-market`,

		`plugin user enabled "інструмент" project=- parent=- file=` + codexCacheDir + `acme-market/інструмент/1.0.0`,
		`skill plugin enabled "cyr" project=- parent=інструмент file=` + codexCacheDir + `acme-market/інструмент/1.0.0/skills/cyr`,

		// a marketplace config.toml names nowhere: the plugin came from the account and Codex
		// loads it (six such plugins were once not listed)
		`plugin user enabled "stray" project=- parent=- file=` + codexCacheDir + `unlisted-market/stray/1.0.0`,
		`skill plugin enabled "stray" project=- parent=stray file=` + codexCacheDir + `unlisted-market/stray/1.0.0/skills/stray`,
		`remote-server plugin enabled "stray-api" project=- parent=stray file=` + codexCacheDir + `unlisted-market/stray/1.0.0/.mcp.json`,
	})
	keys := map[string]string{}
	for _, ext := range app.Extensions {
		if ext.Kind == model.KindPlugin {
			keys[ext.Name] = ext.AppKey
		}
	}
	want := map[string]string{
		"review-kit": "review-kit@acme-market", "off-kit": "off-kit@acme-market", "ghost-kit": "ghost-kit@acme-market",
		"bare-kit": "bare-kit@acme-market", "multi": "multi@acme-market", "broken-kit": "broken-kit@other-market",
		"../escape": "../escape@acme-market", "інструмент": "інструмент@acme-market", "stray": "stray@unlisted-market",
	}
	if !reflect.DeepEqual(keys, want) {
		t.Errorf("app keys %v, want %v", keys, want)
	}
	for _, ext := range app.Extensions {
		switch account := ext.Kind == model.KindPlugin && ext.Name == "stray"; {
		case account && (ext.Synced == nil || ext.Synced.RemoteServers != 1):
			t.Errorf("stray came from the account and connects one service: %+v", ext.Synced)
		case !account && ext.Synced != nil:
			t.Errorf("%s: only a plugin of the account is synced", ext.Name)
		}
		if ext.Kind == model.KindPlugin && ext.Name == "review-kit" && ext.Description != "Code review helpers" {
			t.Errorf("description %q", ext.Description)
		}
	}
	// Broken files of a plugin are problems with their line.
	if got, want := problemFiles(e, app), map[string]int{
		codexCacheDir + "other-market/broken-kit/1.0.0/.codex-plugin/plugin.json": 2,
		codexCacheDir + "other-market/broken-kit/1.0.0/.mcp.json":                 2,
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("problems %v, want %v", got, want)
	}
	looked := strings.Join(lookedPaths(e, app), "\n")
	for _, w := range []string{".codex/plugins/cache", ".codex/skills", codexCacheDir + "acme-market/review-kit/1.4.0/.mcp.json"} {
		if !strings.Contains(looked, w) {
			t.Errorf("not recorded as looked at (doctor): %s", w)
		}
	}
	// The hook file the manifest replaced and what would lie outside the cache are not opened.
	for _, not := range []string{"review-kit/1.4.0/hooks", "escape/"} {
		if strings.Contains(looked, not) {
			t.Errorf("opened although it is not part of the answer: %s", not)
		}
	}
}

// The identity the verdict memory relies on: the same plugin at another version keeps its key, the
// IDs differ only in the versioned folder, and an update is a "changed", not a "new".
func TestCodexVersionKeepsIdentity(t *testing.T) {
	e := envtest.Home(t, "codex-plugins")
	before := discoverApp(t, e, "codex")
	move(t, e, codexCacheDir+"acme-market/review-kit/1.4.0", codexCacheDir+"acme-market/review-kit/1.5.0")
	after := discoverApp(t, e, "codex")

	if !reflect.DeepEqual(memoryKeys(e, before), memoryKeys(e, after)) {
		t.Errorf("an update changed the identity:\nbefore %v\nafter  %v", memoryKeys(e, before), memoryKeys(e, after))
	}
	idsOf := func(app AppResult) []string {
		var out []string
		for _, ext := range app.Extensions {
			out = append(out, strings.ReplaceAll(ext.ID, "1.5.0", "1.4.0"))
		}
		sort.Strings(out)
		return out
	}
	rawBefore, rawAfter := idsOf(before), idsOf(after)
	if !reflect.DeepEqual(rawBefore, rawAfter) {
		t.Errorf("the IDs differ in more than the versioned folder:\n%v\n%v", rawBefore, rawAfter)
	}
	var plugin model.Extension
	for _, ext := range after.Extensions {
		if ext.Name == "review-kit" {
			plugin = ext
		}
	}
	if plugin.AppKey != "review-kit@acme-market" || !strings.HasSuffix(plugin.File, "review-kit/1.5.0") {
		t.Errorf("the plugin after the update: %+v", plugin)
	}
}

// The skills folder alone, with no config.toml: the skills of .system are read too (the folder
// itself is no skill), a loose file and a folder without SKILL.md are no skills.
func TestCodexSkillsFolder(t *testing.T) {
	e := envtest.Home(t, "empty")
	write(t, e, at(e, ".codex/skills/real/SKILL.md"), "---\nname: real\n---\n")
	write(t, e, at(e, ".codex/skills/.system/shipped/SKILL.md"), "---\nname: shipped\n---\n")
	write(t, e, at(e, ".codex/skills/.system/SKILL.md"), "---\nname: system\n---\n")
	write(t, e, at(e, ".codex/skills/no-skill-file/readme.md"), "x")
	write(t, e, at(e, ".codex/skills/loose.md"), "x")
	app := discoverApp(t, e, "codex")
	expectRows(t, e, app, []string{
		`skill user enabled "real" project=- parent=- file=.codex/skills/real`,
		`skill user enabled "shipped" project=- parent=- file=.codex/skills/.system/shipped`,
	})
}

// Edge states: an empty cache, an empty config, no [plugins] table, a plugin table that is not a
// table, a config that is broken.
func TestCodexEmptyStates(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"nothing":        {},
		"empty cache":    {".codex/plugins/cache/.keep": ""},
		"empty config":   {".codex/config.toml": ""},
		"no plugins":     {".codex/config.toml": "model = \"x\"\n"},
		"plugins scalar": {".codex/config.toml": "plugins = 5\n"},
		"entry scalar":   {".codex/config.toml": "[plugins]\n\"a@b\" = true\n"},
		"empty folders":  {".codex/config.toml": "[plugins.\"a@b\"]\nenabled = true\n", ".codex/plugins/cache/b/a/.keep": ""},
	} {
		e := envtest.Home(t, "empty")
		for rel, body := range files {
			write(t, e, at(e, rel), body)
		}
		app := discoverApp(t, e, "codex")
		var plugins []string
		for _, ext := range app.Extensions {
			if ext.Kind != model.KindPlugin {
				t.Errorf("%s: a part with no plugin: %s", name, ext.Name)
			}
			plugins = append(plugins, ext.Name)
		}
		want := []string(nil)
		if name == "empty folders" {
			want = []string{"a"}
		}
		if !reflect.DeepEqual(plugins, want) {
			t.Errorf("%s: plugins %v, want %v", name, plugins, want)
		}
	}
	e := envtest.Home(t, "empty")
	write(t, e, at(e, ".codex/config.toml"), "[plugins\n")
	app := discoverApp(t, e, "codex")
	if len(app.Problems) != 1 || len(app.Extensions) != 0 {
		t.Errorf("a broken config is one problem: %v %v", app.Problems, rows(e, app))
	}
}

// Names with escapes, a long name, 200 plugins, the limit.
func TestCodexNamesAndSizes(t *testing.T) {
	e := envtest.Home(t, "empty")
	long := strings.Repeat("l", 150)
	var cfg strings.Builder
	cfg.WriteString("[plugins.\"ev\\u001b[31mil\\u202e@mk\"]\nenabled = true\n[plugins.\"" + long + "@mk\"]\nenabled = true\n")
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&cfg, "[plugins.\"p%03d@mk\"]\nenabled = true\n", i)
		write(t, e, at(e, fmt.Sprintf("%smk/p%03d/1.0.0/.mcp.json", codexCacheDir, i)), `{"mcpServers": {"s": {"url": "https://p.example.test/mcp"}}}`)
	}
	write(t, e, at(e, ".codex/config.toml"), cfg.String())
	app := discoverApp(t, e, "codex")
	plugins, servers := 0, 0
	for _, ext := range app.Extensions {
		switch ext.Kind {
		case model.KindPlugin:
			plugins++
			if strings.ContainsAny(ext.Name+ext.AppKey, "\x1b\U0000202e") {
				t.Errorf("an escape reached the record: %q", ext.Name)
			}
			if strings.HasPrefix(ext.Name, "ev") && ext.Name != "evil" {
				t.Errorf("escapes are removed from the name: %q", ext.Name)
			}
			if strings.HasPrefix(ext.Name, "l") && ext.Name != long {
				t.Errorf("a long name is kept whole: %q", ext.Name)
			}
		case model.KindRemoteServer:
			servers++
		}
	}
	if plugins != 202 || servers != 200 {
		t.Errorf("%d plugins and %d servers, want 202 and 200", plugins, servers)
	}

	var many strings.Builder
	for i := 0; i < maxClaudePlugins+30; i++ {
		fmt.Fprintf(&many, "[plugins.\"q%04d@mk\"]\n", i)
	}
	write(t, e, at(e, ".codex/config.toml"), many.String())
	app = discoverApp(t, e, "codex")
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

// OS table: the same home gives the same rows under the three path rules, and CODEX_HOME moves
// the cache and the skills with the config.
func TestCodexSystems(t *testing.T) {
	var base []string
	for _, goos := range []string{"linux", "darwin", "windows"} {
		e, app := codexApp(t, "codex-plugins", envtest.OS(goos))
		got := rows(e, app)
		if base == nil {
			base = got
			continue
		}
		if !reflect.DeepEqual(got, base) {
			t.Errorf("%s differs from linux:\n%s", goos, strings.Join(got, "\n"))
		}
	}
	e := envtest.Home(t, "codex-plugins", envtest.Var("CODEX_HOME", "{home}/chome"))
	move(t, e, ".codex", "chome")
	app := discoverApp(t, e, "codex")
	n := 0
	for _, ext := range app.Extensions {
		if ext.Kind == model.KindPlugin || ext.Kind == model.KindSkill {
			n++
			if !strings.Contains(rel(e, ext.File), "chome/") {
				t.Errorf("%s was read from %s", ext.Name, rel(e, ext.File))
			}
		}
	}
	if n == 0 {
		t.Error("nothing read under CODEX_HOME")
	}
}

// A skill folder that is a link is read like a folder, and the plugin cache can hold a "latest" link.
func TestCodexLinks(t *testing.T) {
	e := envtest.Home(t, "empty")
	write(t, e, at(e, "shared/skills/linked/SKILL.md"), "---\nname: linked\n---\n")
	write(t, e, at(e, "shared/plugin-1.0/.mcp.json"), `{"mcpServers": {"s": {"url": "https://l.example.test/mcp"}}}`)
	if err := os.MkdirAll(at(e, ".codex/skills"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(at(e, ".codex/plugins/cache/mk/lp"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(at(e, "shared/skills/linked"), at(e, ".codex/skills/linked")); err != nil {
		t.Skip("symbolic links are not available:", err)
	}
	if err := os.Symlink(at(e, "shared/plugin-1.0"), at(e, ".codex/plugins/cache/mk/lp/latest")); err != nil {
		t.Fatal(err)
	}
	write(t, e, at(e, ".codex/config.toml"), "[plugins.\"lp@mk\"]\nenabled = true\n")
	app := discoverApp(t, e, "codex")
	got := rows(e, app)
	want := []string{
		`skill user enabled "linked" project=- parent=- file=.codex/skills/linked`,
		`plugin user enabled "lp" project=- parent=- file=.codex/plugins/cache/mk/lp/latest`,
		`remote-server plugin enabled "s" project=- parent=lp file=.codex/plugins/cache/mk/lp/latest/.mcp.json`,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows:\n%s", strings.Join(got, "\n"))
	}
}

// A marketplace with its own [marketplaces] table is local: only the plugins [plugins] names are
// loaded from it, a folder left in the cache is not a plugin of the account. Without any
// config.toml the cache is still read.
func TestCodexAccountPlugins(t *testing.T) {
	e, app := codexApp(t, "codex-plugins")
	for _, ext := range app.Extensions {
		if ext.Kind == model.KindPlugin && strings.Contains(rel(e, ext.File), "acme-market") && ext.Synced != nil {
			t.Errorf("%s of a local marketplace is marked as coming from the account", ext.Name)
		}
	}
	write(t, e, at(e, ".codex/plugins/cache/acme-market/leftover/1.0.0/skills/old/SKILL.md"), "---\nname: old\n---\n")
	write(t, e, at(e, ".codex/plugins/cache/unlisted-market/empty/readme.txt"), "no version folder")
	app = discoverApp(t, e, "codex")
	for _, ext := range app.Extensions {
		if ext.Name == "leftover" || ext.Name == "old" || ext.Name == "empty" {
			t.Errorf("%s is listed", ext.Name)
		}
	}

	e = envtest.Home(t, "codex-plugins")
	if err := os.Remove(at(e, ".codex/config.toml")); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, ext := range discoverApp(t, e, "codex").Extensions {
		if ext.Kind == model.KindPlugin {
			names = append(names, ext.Name)
		}
	}
	// Nothing says which marketplace is local, so every plugin folder is taken as loaded.
	if len(names) < 2 || !slices.Contains(names, "stray") {
		t.Errorf("without config.toml: plugins %q", names)
	}
}

// "notify" of config.toml is a program Codex starts after every turn (it was once
// not shown). It is a hook with one event, named after its program.
func TestCodexNotify(t *testing.T) {
	tests := []struct{ cfg, want string }{
		{`notify = ["C:\\Program Files\\Deck\\bin\\deck-notify.exe", "turn-done"]`, `user enabled "deck-notify" file=.codex/config.toml | Notify:`},
		{`notify = ["python3", "/opt/tools/notify.py"]`, `user enabled "notify" file=.codex/config.toml | Notify:`},
		{`notify = ["notify-send", "Codex"]`, `user enabled "notify-send" file=.codex/config.toml | Notify:`},
		{`notify = []`, ""},
		{`notify = "notify-send"`, ""},
		{`notify = [5]`, ""},
		{`model = "x"`, ""},
	}
	for _, tt := range tests {
		e := envtest.Home(t, "")
		write(t, e, at(e, ".codex/config.toml"), tt.cfg+"\n")
		got := strings.Join(hookRows(e, discoverApp(t, e, "codex")), "\n")
		if got != tt.want {
			t.Errorf("%s:\n got  %s\n want %s", tt.cfg, got, tt.want)
		}
	}
}
