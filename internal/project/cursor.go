package project

import (
	"path"
	"strings"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// The files of Cursor in a project (the vendor calls it Grok Build now: docs.grok.com/build/
// agents-window/ mcp, hooks, reference/third-party-hooks, reference/permissions,
// reference/sandbox, configuration/worktrees, read 2026-12-26). It also runs the hooks of Claude
// Code's two settings files (reference/third-party-hooks, on by default). The pages say both that
// project hooks run without a separate trust step and that they need a trusted workspace.
//
// The command line of the vendor kept a .cursor/cli.json that no current page describes: it is
// named and not read.
const (
	cursorServers     = ".cursor/mcp.json"
	cursorHooksFile   = ".cursor/hooks.json"
	cursorPermissions = ".cursor/permissions.json"
	cursorWorktrees   = ".cursor/worktrees.json"
)

func (p *Project) cursor() {
	for _, file := range p.spelled(cursorServers) {
		if root := p.doc(Cursor, file, formats.JSON); root != nil {
			keys := []string{"mcpServers", "servers"}
			for _, key := range keys {
				p.servers(Cursor, file, "", root.Get(key), entryReader(clients.CursorRef), nil)
			}
			p.strayServers(Cursor, file, root, keys)
		}
	}
	for _, file := range p.spelled(cursorHooksFile) {
		if root := p.doc(Cursor, file, formats.JSON); root != nil {
			p.hooksOf(Cursor, file, "", root.Get("hooks"), hookShape{flat: true, handler: func(h *formats.Node) ([]*formats.Node, bool) {
				if typ, ok := h.Get("type").Str(); ok && typ != "command" {
					return []*formats.Node{h}, true
				}
				return p.commandHandlers(file, h, "command")
			}})
			p.strayHooks(Cursor, file, root)
		}
	}
	for _, file := range p.spelled(cursorPermissions) {
		if root := p.doc(Cursor, file, formats.JSON); root != nil {
			p.cursorAllows(file, root)
		}
	}
	for _, file := range p.spelled(cursorWorktrees) {
		if root := p.doc(Cursor, file, formats.JSON); root != nil {
			p.cursorWorktrees(file, root)
		}
	}
	for _, at := range []string{".cursor/sandbox.json", ".cursor/cli.json"} {
		for _, file := range p.tree.spellings(at) {
			p.known(Cursor, file, false)
		}
	}
}

// cursorAllows reads the two lists of what runs without approval. The page names no entry that
// stands for every terminal command, so none is taken for one.
func (p *Project) cursorAllows(file string, root *formats.Node) {
	a := Allow{App: Cursor, File: file}
	for _, key := range []string{"terminalAllowlist", "mcpAllowlist"} {
		list := root.Get(key)
		for _, rule := range p.strs(Cursor, file, list) {
			if strings.TrimSpace(rule) != "" {
				a.Rules = append(a.Rules, sanitize.Line(rule))
			}
		}
	}
	p.allow(a)
}

// cursorWorktrees reads the commands the app runs by itself when it makes a worktree: a list of
// commands, or the name of a script beside the file.
func (p *Project) cursorWorktrees(file string, root *formats.Node) {
	for _, key := range []string{"setup-worktree", "setup-worktree-unix", "setup-worktree-windows"} {
		n := root.Get(key)
		if n == nil || n.Kind == formats.Null {
			continue
		}
		if name, ok := n.Str(); ok {
			if strings.TrimSpace(name) != "" {
				p.command(Cursor, file, "WorktreeCreate", text("./"+path.Join(path.Dir(file), name)))
			}
			continue
		}
		if n.Kind != formats.Array {
			p.notAll(Cursor, file)
			continue
		}
		for _, it := range n.Items {
			p.command(Cursor, file, "WorktreeCreate", it)
		}
	}
}
