package project

import (
	"path"
	"strings"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// The files of VS Code and of Copilot, which VS Code and the Copilot command line share, in a
// project. Pages, read 2026-12-26:
//   - code.visualstudio.com/docs/agents/reference/mcp-configuration: .mcp.json at the root
//     ("mcpServers") is read by Copilot; .vscode/mcp.json ("servers") by the older harness;
//   - docs.github.com/en/copilot/.../add-mcp-servers: .github/mcp.json;
//   - docs.github.com/en/copilot/reference/hooks-reference and
//     code.visualstudio.com/docs/agent-customization/hooks: .github/hooks/*.json, the "hooks" of
//     .github/copilot/settings.json and settings.local.json, and the hooks of Claude Code's two
//     settings files;
//   - .../copilot-cli-reference/cli-config-dir-reference: the keys a repository may set;
//   - .../set-up-copilot-cli/add-lsp-servers: .github/lsp.json, started once the folder is trusted;
//   - .../concepts/customizations/extensions and tutorials/create-an-extension:
//     .github/extensions/<name>/, programs Copilot runs;
//   - .../custom-agents-configuration: "mcp-servers" and "hooks" in the header of an agent.
//
// Settings that approve commands without a question are the user's: the pages name none a project
// may set, so .vscode/settings.json is not read.
const (
	vscodeServers    = ".vscode/mcp.json"
	githubServers    = ".github/mcp.json"
	githubLSP        = ".github/lsp.json"
	githubHooks      = ".github/hooks"
	githubExtensions = ".github/extensions"
	githubAgents     = ".github/agents"
)

var githubSettings = []string{".github/copilot/settings.json", ".github/copilot/settings.local.json"}

func (p *Project) vsCode() {
	for _, file := range p.spelled(vscodeServers) {
		if root := p.doc(VSCode, file, formats.JSON); root != nil {
			keys := []string{"servers", "mcpServers"}
			for _, key := range keys {
				p.servers(VSCode, file, "", unwrapped(root.Get(key)), entryReader(clients.HasVSCodeRef), nil)
			}
			p.strayServers(VSCode, file, root, keys, "inputs", "sandbox")
		}
	}
	for _, file := range p.spelled(githubServers) {
		if root := p.doc(VSCode, file, formats.JSON); root != nil {
			p.servers(VSCode, file, "", root.Get("mcpServers"), entryReader(clients.HasDollarBraceRef), nil)
			p.strayServers(VSCode, file, root, []string{"mcpServers"})
		}
	}
	for _, file := range p.spelled(githubLSP) {
		if root := p.doc(VSCode, file, formats.JSON); root != nil {
			p.languageServers(VSCode, file, root.Get("lspServers"))
		}
	}
	for _, file := range p.direct(VSCode, githubHooks, ".json") {
		if root := p.doc(VSCode, file, formats.JSON); root != nil {
			p.copilotHooks(file, "", root.Get("hooks"))
			p.strayHooks(VSCode, file, root)
		}
	}
	for _, at := range githubSettings {
		for _, file := range p.spelled(at) {
			if root := p.doc(VSCode, file, formats.JSON); root != nil {
				p.copilotHooks(file, "", root.Get("hooks"))
				p.section(VSCode, file, root.Get("enabledPlugins")).Each(func(name string, on *formats.Node) {
					if on.Kind != formats.Null && (on.Kind != formats.Bool || on.Bool) {
						p.Plugins = append(p.Plugins, Plugin{App: VSCode, File: sanitize.Line(file), Name: sanitize.Line(name), Auto: true})
					}
				})
			}
		}
	}
	p.oneUnread(VSCode, githubExtensions, scriptExts)
	for _, file := range p.direct(VSCode, githubAgents, ".md") {
		data, ok := p.file(VSCode, file, false)
		if !ok {
			continue
		}
		if clients.FrontmatterUnread(data.Data) {
			p.notAll(VSCode, file)
			continue
		}
		head := clients.Frontmatter(data.Data)
		of := sanitize.Line(strings.TrimSuffix(strings.TrimSuffix(path.Base(file), path.Ext(file)), ".agent"))
		p.servers(VSCode, file, of, head.Get("mcp-servers"), entryReader(clients.HasDollarBraceRef), nil)
		p.copilotHooks(file, of, head.Get("hooks"))
	}
}

// unwrapped is a map of servers of .vscode/mcp.json with the older shape of an entry taken apart:
// what stands under "config" is the server (sanitizeServer of microsoft/vscode
// mcpResourceScannerService.ts, read 2026-12-26).
func unwrapped(list *formats.Node) *formats.Node {
	if list == nil || list.Kind != formats.Object {
		return list
	}
	out := &formats.Node{Kind: formats.Object}
	for _, m := range list.Members {
		if config := m.Value.Get("config"); config != nil && config.Kind == formats.Object {
			m.Value = config
		}
		out.Members = append(out.Members, m)
	}
	return out
}

// copilotHooks reads a hook map of Copilot: handlers right in the list of an event or in groups,
// with a command for every system, a program to run, an address or a text to put in as the user's.
func (p *Project) copilotHooks(file, of string, events *formats.Node) {
	p.hooksOf(VSCode, file, of, events, hookShape{flat: true, handler: func(h *formats.Node) ([]*formats.Node, bool) {
		typ, typed := h.Get("type").Str()
		// A prompt of a hook is put in as if the user typed it.
		if typ == model.HandlerPrompt {
			words, _ := h.Get("prompt").Str()
			p.addSaid(VSCode, file, Instructions, words)
		}
		if typed && typ != "command" {
			return []*formats.Node{h}, true
		}
		p.steering(VSCode, file, h.Get("env"))
		return p.commandHandlers(file, h, "command", "bash", "powershell", "windows", "linux", "osx", "exec")
	}})
}

// languageServers adds the programs a file starts to help with code.
func (p *Project) languageServers(app, file string, list *formats.Node) {
	if list == nil || list.Kind == formats.Null {
		return
	}
	if list.Kind != formats.Object {
		p.notAll(app, file)
		return
	}
	list.Each(func(name string, entry *formats.Node) {
		if disabled(name, entry) {
			return
		}
		if entry.Get("command") != nil && entry.Get("bash") == nil && entry.Get("powershell") == nil {
			// The program and its arguments, as a server is written.
			ext, ok := clients.ServerEntry(name, entry, clients.HasDollarBraceRef)
			p.server(app, file, "", entry, ext, ok)
			return
		}
		// Only the command lines are taken here: arguments beside them are not put together with them.
		handlers, ok := p.commandHandlers(file, entry, "bash", "powershell", "command")
		if !ok || given(entry.Get("args")) {
			p.notAll(app, file)
		}
		for _, h := range handlers {
			p.command(app, file, "lsp", h.Get("command"))
		}
		p.steering(app, file, entry.Get("env"))
	})
}
