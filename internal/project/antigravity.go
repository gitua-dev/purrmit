package project

import (
	"path"
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// The files of Antigravity in a project (antigravity.google/docs/hooks and mcp, read 2026-12-26):
// .agents/hooks.json and .agents/mcp_config.json, both held back until the folder is trusted.
// The plugins of a workspace, .agents/plugins/<name>/, bring the same two files of their own
// (antigravity.google/docs/plugins; the shapes are the ones read for installed plugins).
const (
	antigravityServers = ".agents/mcp_config.json"
	antigravityHooks   = ".agents/hooks.json"
	antigravityPlugins = ".agents/plugins"
)

func (p *Project) antigravity() {
	for _, file := range p.spelled(antigravityServers) {
		p.antigravityServerFile(file, "")
	}
	for _, file := range p.spelled(antigravityHooks) {
		p.antigravityHookFile(file, "")
	}
	for _, f := range p.files(Antigravity, antigravityPlugins) {
		rel := strings.TrimPrefix(f.Path[len(antigravityPlugins):], "/")
		name, file, ok := strings.Cut(rel, "/")
		if !ok {
			continue
		}
		switch strings.ToLower(file) {
		case "mcp_config.json":
			p.antigravityServerFile(f.Path, sanitize.Line(name))
		case "hooks.json":
			p.antigravityHookFile(f.Path, sanitize.Line(name))
		}
		if strings.EqualFold(path.Base(file), clients.SkillFile) {
			p.skills(Antigravity, path.Join(antigravityPlugins, name))
		}
	}
}

func (p *Project) antigravityServerFile(file, of string) {
	if root := p.doc(Antigravity, file, formats.JSON); root != nil {
		p.servers(Antigravity, file, of, root.Get("mcpServers"), clients.AntigravityServer, disabled)
		p.strayServers(Antigravity, file, root, []string{"mcpServers"})
	}
}

// antigravityHookFile reads a file of named hooks. Every top-level key is a name of the author's;
// its events are lists, and "enabled": false switches the named hook off.
func (p *Project) antigravityHookFile(file, of string) {
	root := p.doc(Antigravity, file, formats.JSON)
	if root == nil {
		return
	}
	bad := false
	root.Each(func(name string, hook *formats.Node) {
		switch hook.Kind {
		case formats.Object:
			hook.Each(func(key string, v *formats.Node) {
				bad = bad || v.Kind != formats.Array && v.Kind != formats.Null && !slices.Contains([]string{"enabled", "description"}, key)
			})
		case formats.Array, formats.Null:
		default:
			bad = bad || !slices.Contains([]string{"$schema", "version", "description"}, name)
		}
	})
	p.hooksOf(Antigravity, file, of, clients.AntigravityHookEvents(root), hookShape{flat: true, handler: func(h *formats.Node) ([]*formats.Node, bool) {
		if len(h.Members) == 0 {
			// Another type than "command": the app does not run it.
			return nil, true
		}
		if typ, _ := h.Get("type").Str(); typ == "command" {
			return p.commandHandlers(file, h, "command")
		}
		return []*formats.Node{h}, true
	}})
	if bad {
		p.notAll(Antigravity, file)
	}
}
