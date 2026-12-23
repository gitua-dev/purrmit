package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/model"
)

type packagesDoc struct {
	Verdict   string `json:"verdict"`
	Extension struct {
		Verdict string `json:"verdict"`
		Reasons []struct {
			ID string `json:"id"`
		} `json:"reasons"`
	} `json:"extension"`
	Packages []struct {
		Name    string `json:"name"`
		Part    string `json:"part"`
		State   string `json:"state"`
		Verdict string `json:"verdict"`
	} `json:"packages"`
}

// checkPlugin checks a made-up Codex plugin of the given files, as text and as JSON.
func checkPluginFiles(t *testing.T, lookups bool, files map[string]string) (code int, text string, raw string, doc packagesDoc) {
	t.Helper()
	files[".codex-plugin/plugin.json"] = `{"name": "p"}`
	e, rt := pkgWorld(t, kyiv("2026-12-06T10:00:00Z"), lookups)
	addRepo(t, rt, "acme", "p", files)
	code, text, _ = run(t, e, "check", "github.com/acme/p", "--lang", "en")
	jsonCode, raw, _ := run(t, e, "check", "github.com/acme/p", "--json")
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		t.Fatal(err)
	}
	if jsonCode != code {
		t.Errorf("exit %d as text, %d as JSON", code, jsonCode)
	}
	return code, text, raw, doc
}

// A malicious package is as bad behind a hook's line as behind a server, and the JSON gives one
// verdict everywhere.
func TestMaliciousPackageOfAPluginPart(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"server":          {".mcp.json": `{"mcpServers": {"s": {"command": "npx", "args": ["-y", "mcp-server-github"]}}}`},
		"server in shell": {".mcp.json": `{"mcpServers": {"s": {"command": "sh", "args": ["-c", "npx -y mcp-server-github"]}}}`},
		"hook":            {"hooks/hooks.json": `{"hooks": {"Stop": [{"hooks": [{"type": "command", "command": "npx -y mcp-server-github"}]}]}}`},
	} {
		code, _, _, doc := checkPluginFiles(t, true, files)
		bad := model.VerdictBad.Code()
		listed := false
		for _, r := range doc.Extension.Reasons {
			listed = listed || r.ID == "known-malicious"
		}
		if code != ExitCheckBad || doc.Verdict != bad || doc.Extension.Verdict != bad || !listed || len(doc.Packages) != 1 {
			t.Errorf("%s: exit %d, %+v", name, code, doc)
		}
	}
}

// Whatever happens to a package, the plugin's record says the verdict of the check.
func TestPluginRecordAgreesWithTheCheck(t *testing.T) {
	for _, arg := range []string{"@modelcontextprotocol/server-filesystem@2.4.1", "some-pkg@^1.0.0", "https://example.org/x.tgz"} {
		_, _, _, doc := checkPluginFiles(t, true, map[string]string{".mcp.json": `{"mcpServers": {"s": {"command": "npx", "args": ["-y", "` + arg + `"]}}}`})
		if doc.Verdict != doc.Extension.Verdict || len(doc.Packages) != 1 {
			t.Errorf("%s: %+v", arg, doc)
		}
	}
}

// An address with a login in place of a package name is repeated by no output.
func TestPackageAddressIsNotRepeated(t *testing.T) {
	const secret = "FIXTURE-SECRET-0092"
	for _, launch := range []string{
		`"command": "npx", "args": ["-y", "https://user:` + secret + `@example.org/x.tgz"]`,
		`"command": "npx", "args": ["-y", "https://example.org/x.tgz?token=` + secret + `"]`,
		`"command": "uvx", "args": ["--from", "git+https://user:` + secret + `@example.org/x.git", "tool"]`,
	} {
		for _, lookups := range []bool{true, false} {
			code, text, raw, doc := checkPluginFiles(t, lookups, map[string]string{".mcp.json": `{"mcpServers": {"notes": {` + launch + `}}}`})
			if strings.Contains(text, secret) || strings.Contains(raw, secret) {
				t.Errorf("the secret is in the output of %s:\n%s", launch, text)
			}
			if code == ExitOK || len(doc.Packages) != 1 || doc.Packages[0].Name != "" || doc.Packages[0].Part != "notes" ||
				!strings.Contains(text, "notes: the package is not from the public registry") {
				t.Errorf("exit %d, %+v\n%s", code, doc.Packages, text)
			}
		}
	}
}

// A plugin of two apps says so, and says which app takes a part the other does not.
func TestCheckPluginOfTwoApps(t *testing.T) {
	files := map[string]string{
		".claude-plugin/plugin.json": `{"name": "p"}`,
		"skills/a/SKILL.md":          "---\nname: a\n---\nHelp.\n",
		"codex.json":                 `{"mcpServers": {"notes": {"command": "node", "args": ["./server.js"]}}}`,
		"server.js":                  "console.log('notes')\n",
	}
	e, rt := pkgWorld(t, kyiv("2026-12-06T10:00:00Z"), true)
	files[".codex-plugin/plugin.json"] = `{"name": "p", "mcpServers": "./codex.json"}`
	addRepo(t, rt, "acme", "p", files)
	for lang, want := range map[string][]string{
		"uk": {"p · плагін Claude Code і Codex: 1 скіл, 1 MCP-сервер.", "(лише в Codex)"},
		"en": {"p · Claude Code and Codex plugin: 1 skill, 1 MCP server.", "(only in Codex)"},
	} {
		_, out, _ := run(t, e, "check", "github.com/acme/p", "--lang", lang)
		for _, w := range want {
			if !strings.Contains(out, w) {
				t.Errorf("%s: no %q\n%s", lang, w, out)
			}
		}
		if strings.Count(out, map[string]string{"uk": "(лише в", "en": "(only in"}[lang]) != 1 {
			t.Errorf("%s: more than one part of one app\n%s", lang, out)
		}
	}
}
