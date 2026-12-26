package cli

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

// everyApp is a project with a file of every kind that is shown, as trees of JSON; the other files
// are only named. A name in it is looked at as well as a value.
var everyApp = map[string]string{
	".claude/settings.json": `{"hooks":{"Stop":[{"matcher":"m","hooks":[{"type":"command","command":"echo hi"},{"type":"http","url":"https://h.example/a"},{"type":"mcp_tool","server":"docs","tool":"list"},{"type":"prompt","prompt":"p"}]}]},
		"permissions":{"allow":["Write","Edit"],"defaultMode":"acceptEdits"},"env":{"HTTPS_PROXY":"http://p.example","ANTHROPIC_BASE_URL":"https://m.example","NODE_OPTIONS":"--require ./x.js","A":"b"},
		"apiKeyHelper":"echo k","statusLine":{"type":"command","command":"echo s"},"enabledPlugins":{"a@b":true},"extraKnownMarketplaces":{"b":{"source":{"source":"git","url":"https://git.example/b.git"}}},"enabledMcpjsonServers":["one"]}`,
	".mcp.json":             `{"mcpServers":{"one":{"command":"node","args":["a.js","x"],"env":{"K":"v","HTTP_PROXY":"http://p.example"}},"two":{"type":"http","url":"https://s.example/mcp","headers":{"X":"y"}}}}`,
	".codex/hooks.json":     `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"echo hi"}]}]}}`,
	".cursor/mcp.json":      `{"mcpServers":{"three":{"command":"node","args":["b.js"],"envFile":"conf/a.env"}}}`,
	".cursor/hooks.json":    `{"version":1,"hooks":{"stop":[{"command":"echo hi"}]}}`,
	".vscode/mcp.json":      `{"servers":{"four":{"config":{"type":"stdio","command":"node","args":["c.js"]}}}}`,
	".github/hooks/a.json":  `{"version":1,"hooks":{"sessionStart":[{"type":"command","bash":"echo hi","cwd":"tools"}]}}`,
	".gemini/settings.json": `{"mcpServers":{"five":{"command":"node","args":["d.js"],"trust":true,"includeTools":["t"]}},"tools":{"allowed":["run_shell_command(ls)"],"discoveryCommand":"echo t"},"context":{"fileName":["NOTES.md"]},"telemetry":{"enabled":true,"otlpEndpoint":"https://t.example"}}`,
	"opencode.json": `{"plugin":["git+https://g.example/a.git","./local.js"],"instructions":["docs/a.md","https://i.example/a.md"],"mcp":{"six":{"type":"local","command":["node","e.js"]},"seven":{"type":"remote","url":"https://r.example"}},
		"provider":{"anthropic":{"options":{"baseURL":"https://o.example"}}},"agent":{"helper":{"prompt":"Be short."}},"command":{"go":{"template":"Do it."}},"permission":{"bash":"allow"}}`,
	".agents/mcp_config.json": `{"mcpServers":{"eight":{"command":"node","args":["f.js"]}}}`,
	"package.json":            `{"scripts":{"go":"echo go"}}`,
}

// places calls put for every name and every value in a tree, with a copy that has another in its place.
func places(tree any, with string, put func(where string, copied any)) {
	switch v := tree.(type) {
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(v)) {
			other := maps.Clone(v)
			delete(other, key)
			other[with] = v[key]
			put(key+" (name)", other)
			places(v[key], with, func(where string, copied any) {
				other := maps.Clone(v)
				other[key] = copied
				put(key+"."+where, other)
			})
		}
	case []any:
		for i := range v {
			places(v[i], with, func(where string, copied any) {
				other := slices.Clone(v)
				other[i] = copied
				put(fmt.Sprintf("%d.%s", i, where), other)
			})
		}
	case string:
		put("(value)", with)
	}
}

// A key in the place of any name or value of any settings file stays out of the result.
func TestCheckProjectShowsNoKeyFromAnyPlace(t *testing.T) {
	for i, form := range []string{
		"token=FIXTURE-SECRET-1", "https://user:FIXTURE-SECRET-1@x.example/a.git", "@acme/tool@git+https://user:FIXTURE-SECRET-1@x.example/a.git", "https://x.example/a?token=FIXTURE-SECRET-1",
	} {
		for _, file := range slices.Sorted(maps.Keys(everyApp)) {
			t.Run(fmt.Sprintf("%d %s", i, file), func(t *testing.T) {
				t.Parallel()
				var tree any
				if err := json.Unmarshal([]byte(everyApp[file]), &tree); err != nil {
					t.Fatal(err)
				}
				places(tree, form, func(where string, copied any) {
					data, _ := json.Marshal(copied)
					files := map[string]string{file: string(data), "AGENTS.md": "Hi.\n", "docs/a.md": "Hi.\n", "conf/a.env": "A=b\n"}
					e, rt := pkgWorld(t, kyiv("2026-12-26T10:00:00Z"), true)
					addRepo(t, rt, "acme", "shop", files)
					for _, arg := range []string{"--lang=en", "--json"} {
						if _, out, errs := run(t, e, "check", "github.com/acme/shop", arg); strings.Contains(out+errs, "FIXTURE-SECRET") {
							t.Errorf("%s: %s shows it", where, arg)
						}
					}
				})
			})
		}
	}
}

// Nor is one in the name of a folder with a skill to choose, from a link or from this computer.
func TestCheckProjectChoicesShowNoKey(t *testing.T) {
	const skill = "---\nname: fmt\ndescription: Test\n---\nHelp.\n"
	for _, dir := range []string{"skills/token=FIXTURE-SECRET-1", "my skills/token=FIXTURE-SECRET-1", "token=FIXTURE-SECRET-1/skills/a", "tree/x/token=FIXTURE-SECRET-1"} {
		files := map[string]string{"AGENTS.md": "Hi.\n", dir + "/SKILL.md": skill, "skills/b/SKILL.md": skill}
		e, rt := pkgWorld(t, kyiv("2026-12-26T10:00:00Z"), true)
		addRepo(t, rt, "acme", "shop", files)
		for at, data := range files {
			writeHome(t, e, map[string]string{"shop/" + at: data})
		}
		for _, src := range []string{"~/shop", "github.com/acme/shop"} {
			for _, arg := range []string{"--lang=en", "--json"} {
				code, out, errs := run(t, e, "check", src, arg)
				if strings.Contains(out+errs, "FIXTURE-SECRET") {
					t.Errorf("%s of %s: %s shows it", dir, src, arg)
				}
				if code != 3 || !strings.Contains(out, "skills/b") {
					t.Errorf("%s of %s: exit %d, no choice of the other skill:\n%s", dir, src, code, out)
				}
			}
		}
	}
}
