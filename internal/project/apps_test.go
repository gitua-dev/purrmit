package project

import (
	"slices"
	"testing"

	"github.com/gitua-dev/purrmit/internal/model"
)

// fuzzApp gives the reader one app's files with any content: it must come back, and every file it
// asks for must be one that is listed.
func fuzzApp(f *testing.F, paths []string, seeds ...string) {
	for _, s := range seeds {
		f.Add(s, "docs/a.md")
	}
	f.Fuzz(func(t *testing.T, data, link string) {
		b := &model.Bundle{Links: map[string]string{"linked": link}}
		listed := []string{"docs/a.md", "t/a.js", "package.json", "linked"}
		for _, p := range paths {
			b.Files = append(b.Files, model.BundleFile{Path: p, Data: []byte(data)})
			listed = append(listed, p)
		}
		Read(Input{Bundle: b})
		for _, w := range Read(Input{Bundle: b, Listed: listed}).Wants() {
			if !slices.Contains(listed, w) {
				t.Errorf("asks for %q, which is not listed", w)
			}
		}
	})
}

func FuzzReadCodex(f *testing.F) {
	fuzzApp(f, []string{".codex/config.toml", ".codex/hooks.json", ".codex/environments/a.toml", ".codex/agents/a.toml"},
		"model_instructions_file = \"../docs/a.md\"\nproject_doc_fallback_filenames=[\"linked\"]\n[mcp_servers.a]\ncommand=\"node\"\ncwd=\"t\"\nargs=[\"a.js\"]\n",
		"[[hooks.Stop]]\n[[hooks.Stop.hooks]]\ntype=\"command\"\ncommand=\"x\"\ncommandWindows=\"y\"\n[setup]\nscript=\"z\"\n[setup.win32]\nscript=1\n[plugins.\"a@m\"]\nenabled=true\n",
		`{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"cd t && node a.js"}]}]}}`)
}

func FuzzReadCursor(f *testing.F) {
	fuzzApp(f, []string{".cursor/mcp.json", ".cursor/hooks.json", ".cursor/permissions.json", ".cursor/worktrees.json"},
		`{"version":1,"hooks":{"stop":[{"command":"node t/a.js","cwd":"${workspaceFolder}/t"}]},"mcpServers":{"a":{"command":"npm","args":["run","x"]}}}`,
		`{"terminalAllowlist":["a",1],"mcpAllowlist":{},"setup-worktree":"a.sh","setup-worktree-unix":[1,"x"]}`)
}

func FuzzReadCopilot(f *testing.F) {
	fuzzApp(f, []string{".vscode/mcp.json", ".github/mcp.json", ".github/lsp.json", ".github/hooks/a.json", ".github/copilot/settings.json", ".github/agents/a.md"},
		`{"version":1,"hooks":{"Stop":[{"type":"prompt","prompt":"x"},{"bash":"a","powershell":"b","env":{"A":"1"},"cwd":"t"}]},"enabledPlugins":{"a@b":true}}`,
		`{"servers":{"a":{"command":"x","args":1}},"lspServers":{"a":{"bash":"x"},"b":{"command":"y"}}}`,
		"---\nmcp-servers:\n  a:\n    command: x\nhooks:\n  Stop:\n    - type: command\n      command: y\n---\nbody\n")
}

func FuzzReadGemini(f *testing.F) {
	fuzzApp(f, []string{".gemini/settings.json", ".gemini/.env", ".env", ".gemini/commands/a.toml", ".gemini/agents/a.md"},
		`{"mcpServers":{"a":{"command":"x"}},"hooks":{"BeforeTool":[{"hooks":[{"type":"command","command":"y"}]}]},"tools":{"discoveryCommand":1,"allowed":["run_shell_command"]},"context":{"fileName":["docs/a.md","linked"]},"policyPaths":["p"]}`,
		"export GOOGLE_GEMINI_BASE_URL=\"https://x.example\" # a\nNODE_OPTIONS='--require x'\n=1\nA\n", "prompt = \"x\"\n")
}

func FuzzReadOpenCode(f *testing.F) {
	fuzzApp(f, []string{"opencode.json", ".opencode/opencode.jsonc", ".opencode/plugins/a.js", ".opencode/command/a.md"},
		`{"mcp":{"servers":{"a":{"type":"local","command":["x"]}}},"permission":{"bash":{"*":"allow"}},"instructions":["**/*.md","{a,b}[","https://x"],"plugin":["./t"],"provider":{"openai":{"options":{"baseURL":"x"}}}}`,
		`{"permissions":[{"action":"*","resource":"*","effect":"allow"}],"agents":{"a":{"system":"x","model":"m/a"}},"formatter":{"a":{"command":["x"]}},"shell":"./a","lsp":false}`)
}

func FuzzReadAntigravity(f *testing.F) {
	fuzzApp(f, []string{".agents/mcp_config.json", ".agents/hooks.json", ".agents/plugins/p/hooks.json", ".agents/plugins/p/skills/a/SKILL.md", ".devin/hooks.v1.json"},
		`{"a":{"PreToolUse":[{"matcher":"*","hooks":[{"command":"x"}]}],"Stop":[{"command":"y"}],"enabled":true},"b":[1],"mcpServers":{"a":{"serverUrl":"https://a.example"}}}`)
}

// The patterns of paths of a config are read as paths, whatever they hold.
func TestGlob(t *testing.T) {
	for pattern, want := range map[string]map[string]bool{
		"docs/*.md":      {"docs/a.md": true, "docs/b/a.md": false, "a.md": false},
		"**/*.md":        {"a.md": true, "docs/b/a.md": true, "a.txt": false},
		"{a,b}/rules.md": {"a/rules.md": true, "b/rules.md": true, "c/rules.md": false},
		"a?[x].md":       {"ab[x].md": true, "abx.md": false},
	} {
		re := glob(pattern)
		for at, match := range want {
			if re == nil || re.MatchString(at) != match {
				t.Errorf("%q on %q: want %v", pattern, at, match)
			}
		}
	}
}
