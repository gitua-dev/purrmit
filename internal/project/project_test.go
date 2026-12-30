package project

import (
	"fmt"
	"testing"

	"github.com/gitua-dev/purrmit/internal/model"
)

// FuzzRead gives the reader settings, servers and texts of any shape: it must come back, and every
// file it asks for must be one that is listed.
func FuzzRead(f *testing.F) {
	f.Add(`{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"cd \"$CLAUDE_PROJECT_DIR\"/t && node a.js"}]}]},"env":{"HTTPS_PROXY":"x"}}`,
		`{"mcpServers":{"a":{"command":"npm","args":["run","go"]}}}`, "---\nname: a\nhooks:\n  Stop: []\n---\n@AGENTS.md\n", "../CLAUDE.md")
	f.Add(`{"permissions":{"allow":["Bash(*)",1,null]},"enabledPlugins":{"p@m":true},"extraKnownMarketplaces":{"m":{"source":{"source":"directory","path":"./"}}}}`,
		`{"mcpServers":[]}`, "@CLAUDE.md @./CLAUDE.md", "CLAUDE.md")
	f.Add(`{"statusLine":"x","apiKeyHelper":7,"hooks":[[]]}`, `null`, "---\n- a\n---", "")
	f.Fuzz(func(t *testing.T, settings, servers, text, link string) {
		b := &model.Bundle{Links: map[string]string{"AGENTS.md": link, ".claude/skills": link}, Files: []model.BundleFile{
			{Path: ".claude/settings.json", Data: []byte(settings)}, {Path: ".mcp.json", Data: []byte(servers)},
			{Path: "CLAUDE.md", Data: []byte(text)}, {Path: ".claude/agents/a.md", Data: []byte(text)},
		}}
		listed := []string{".claude/settings.json", ".mcp.json", "CLAUDE.md", ".claude/agents/a.md", "t/a.js", "package.json"}
		has := map[string]bool{}
		for _, p := range listed {
			has[p] = true
		}
		Read(Input{Bundle: b})
		for _, w := range Read(Input{Bundle: b, Listed: listed}).Wants() {
			if !has[w] {
				t.Errorf("asks for %q, which is not listed", w)
			}
		}
	})
}

// In a project that is read file by file only the first packages inside are read, and the rest are
// counted; one that is read whole leaves none out.
func TestPackagesPastTheLimit(t *testing.T) {
	b := &model.Bundle{Files: []model.BundleFile{{Path: "package.json", Data: []byte(`{"workspaces":["packages/*"]}`)}}}
	listed := []string{"package.json"}
	for i := range maxInner + 7 {
		at := fmt.Sprintf("packages/p%03d/package.json", i)
		b.Files = append(b.Files, model.BundleFile{Path: at, Data: []byte(`{"scripts":{"postinstall":"husky"}}`)})
		listed = append(listed, at)
	}
	if p := Read(Input{Bundle: b, Listed: listed}); p.MorePackages != 7 || len(p.Parts) != maxInner {
		t.Errorf("file by file: %d more, %d commands", p.MorePackages, len(p.Parts))
	}
	if p := Read(Input{Bundle: b}); p.MorePackages != 0 || len(p.Parts) != maxInner+7 {
		t.Errorf("read whole: %d more, %d commands", p.MorePackages, len(p.Parts))
	}
}
