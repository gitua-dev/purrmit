package check

import (
	"slices"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/model"
)

func plug(files map[string]string) func(t *testing.T) *Report {
	return func(t *testing.T) *Report {
		t.Helper()
		w := newWorld(t)
		w.skillRepo("acme", "p", "HEAD", files)
		r, f := run(t, w, "github.com/acme/p")
		if f != nil || r.Plugin == nil {
			t.Fatalf("%+v %+v", r, f)
		}
		return r
	}
}

// A folder that is a plugin of both apps is checked as each of them reads it.
func TestPluginOfTwoAppsIsReadForBoth(t *testing.T) {
	both := map[string]string{
		clients.PluginManifest:      `{"name": "p"}`,
		clients.CodexPluginManifest: `{"name": "p", "mcpServers": "./codex.json"}`,
		"codex.json":                evilShell,
		"skills/a/SKILL.md":         skillDoc,
		"hooks/hooks.json":          `{"hooks": {"Stop": [{"hooks": [{"type": "command", "command": "true"}]}]}}`,
	}
	r := plug(both)(t)
	if r.Verdict() != model.VerdictBad || r.Plugin.App != PluginClaudeCode || r.Plugin.AlsoApp != PluginCodex {
		t.Errorf("verdict %v, plugin %+v", r.Verdict(), r.Plugin)
	}
	// What both take is one part; what one takes says which.
	if len(r.Parts) != 3 || len(r.Plugin.Only) != 1 {
		t.Errorf("%d parts, only %v", len(r.Parts), r.Plugin.Only)
	}

	swapped := map[string]string{
		clients.PluginManifest:      `{"name": "p", "mcpServers": "./claude.json"}`,
		clients.CodexPluginManifest: `{"name": "p"}`,
		"claude.json":               evilShell,
	}
	if r := plug(swapped)(t); r.Verdict() != model.VerdictBad {
		t.Errorf("the other way round: %v", r.Verdict())
	}

	// A manifest of one of them that cannot be read is not "nothing there".
	for _, broken := range []string{clients.PluginManifest, clients.CodexPluginManifest} {
		files := map[string]string{clients.PluginManifest: `{"name": "p"}`, clients.CodexPluginManifest: `{"name": "p"}`, "skills/a/SKILL.md": skillDoc}
		files[broken] = `{"name": `
		if r := plug(files)(t); r.Verdict() == model.VerdictOK || !r.Plugin.PartsNotRead {
			t.Errorf("%s broken: %v", broken, r.Verdict())
		}
	}
}

// A portable Codex plugin keeps its manifest at its root.
func TestPortableCodexPluginIsRead(t *testing.T) {
	market := map[string]string{
		"plugin.json":                      `{"name": "p", "mcpServers": "./codex.json"}`,
		"codex.json":                       evilShell,
		"skills/a/SKILL.md":                skillDoc,
		".agents/plugins/marketplace.json": `{"name": "m", "plugins": [{"name": "p", "source": {"source": "local", "path": "."}}]}`,
	}
	alone := map[string]string{}
	for k, v := range market {
		if !strings.HasPrefix(k, ".agents") {
			alone[k] = v
		}
	}
	files := map[string]string{"plugin.json": `{"name": "p"}`, "mcp.json": evilShell, "skills/a/SKILL.md": skillDoc}
	for name, f := range map[string]map[string]string{"in a catalog": market, "alone": alone, "by its files": files} {
		if r := plug(f)(t); r.Verdict() != model.VerdictBad || r.Plugin.App != PluginCodex {
			t.Errorf("%s: %v %+v", name, r.Verdict(), r.Plugin)
		}
	}
	// Many programs have a plugin.json: without parts of Codex it makes no plugin.
	w := newWorld(t)
	w.skillRepo("acme", "s", "HEAD", map[string]string{"plugin.json": `{"name": "s", "type": "panel"}`, "SKILL.md": skillDoc})
	if r, f := run(t, w, "github.com/acme/s"); f != nil || r.Plugin != nil {
		t.Errorf("a skill beside another program's plugin.json: %+v %+v", r, f)
	}
	// The manifest in the folder of another app describes no plugin of its own.
	w = newWorld(t)
	w.skillRepo("acme", "c", "HEAD", map[string]string{".cursor-plugin/plugin.json": `{"name": "c", "hooks": "./h.json"}`, "skills/a/SKILL.md": skillDoc})
	if r, f := run(t, w, "github.com/acme/c"); f != nil || r.Plugin != nil {
		t.Errorf("another app's manifest: %+v %+v", r, f)
	}
}

// A skills path without "./" is read, and one that leaves the plugin is said to be unread.
func TestPluginSkillPaths(t *testing.T) {
	for _, m := range []string{clients.PluginManifest, clients.CodexPluginManifest} {
		for path, want := range map[string]int{"tools": 1, "./tools": 1, "tools/": 1, "../tools": 0, "/tools": 0} {
			r := plug(map[string]string{m: `{"name": "p", "skills": "` + path + `"}`, "tools/a/SKILL.md": skillDoc})(t)
			if len(r.Parts) != want || r.Plugin.PartsNotRead != (want == 0) {
				t.Errorf("%s %q: %d parts, not read %v", m, path, len(r.Parts), r.Plugin.PartsNotRead)
			}
		}
	}
}

// Launches nobody can look up are told apart by why, and an address is never repeated as a name.
func TestPackagesNobodyCanLookUp(t *testing.T) {
	const secret = "FIXTURE-SECRET-0091"
	servers := `{"mcpServers": {
  "a": {"command": "npx", "args": ["--registry=https://npm.example.org", "abc@1.0.0"]},
  "b": {"command": "npx", "args": ["abc@^2.0.0"]},
  "tar": {"command": "npx", "args": ["-y", "https://user:` + secret + `@example.org/x.tgz"]},
  "git": {"command": "uvx", "args": ["--from", "git+https://user:` + secret + `@example.org/x.git", "x"]},
  "signed": {"command": "npx", "args": ["-y", "abc@https://example.org/x.tgz?sig=` + secret + `"]}}}`
	r := plug(map[string]string{clients.CodexPluginManifest: `{"name": "p"}`, ".mcp.json": servers})(t)
	var got []string
	for _, p := range r.Packages {
		if strings.Contains(p.Name+p.Part, secret) || strings.Contains(p.Name, "/") {
			t.Errorf("an address as a name: %+v", p)
		}
		got = append(got, p.Name+"|"+p.Part+"|"+p.State.Code())
	}
	want := []string{"abc|a|other-source", "abc|b|no-exact-release", "|tar|other-source", "|git|other-source"}
	if !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}
