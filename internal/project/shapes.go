package project

import (
	"slices"

	"github.com/gitua-dev/purrmit/internal/formats"
)

// What a file holds in another shape than the app takes is never passed by: the file is told as
// one that was not read in full. The helpers below read a value and say so.

func given(n *formats.Node) bool { return n != nil && n.Kind != formats.Null }

// str is a text of a settings file; anything else in its place is told.
func (p *Project) str(app, file string, n *formats.Node) string {
	s, ok := n.Str()
	if !ok && given(n) {
		p.notAll(app, file)
	}
	return s
}

// strs is a list of texts; anything else in its place, or in it, is told.
func (p *Project) strs(app, file string, n *formats.Node) []string {
	if !given(n) {
		return nil
	}
	if n.Kind != formats.Array {
		p.notAll(app, file)
		return nil
	}
	var out []string
	for _, item := range n.Items {
		if s, ok := item.Str(); ok {
			out = append(out, s)
		} else {
			p.notAll(app, file)
		}
	}
	return out
}

// switched is a switch of a settings file, "" when the file does not set it.
func (p *Project) switched(app, file string, n *formats.Node) (on, set bool) {
	switch {
	case !given(n):
		return false, false
	case n.Kind != formats.Bool:
		p.notAll(app, file)
		return false, false
	}
	return n.Bool, true
}

// is reports a switch of an entry that is written as want.
func is(entry *formats.Node, key string, want bool) bool {
	n := entry.Get(key)
	return n != nil && n.Kind == formats.Bool && n.Bool == want
}

// disabled is the switch of the apps that turn an entry off by "disabled": OpenCode's newer shape
// (opencode.ai/docs/build/mcp-servers), Antigravity (antigravity.google/docs/mcp) and Copilot's
// language servers (docs.github.com, "add-lsp-servers"), read 2026-12-26.
func disabled(_ string, entry *formats.Node) bool { return is(entry, "disabled", true) }

// off is the switch of the apps that turn an entry off by "enabled": Codex
// (codex-rs/config/src/mcp_types.rs: "enabled" is true when not written, and there is no
// "disabled") and OpenCode's older shape (packages/core/src/v1/config/mcp.ts), read 2026-12-26.
func off(_ string, entry *formats.Node) bool { return is(entry, "enabled", false) }

// The other readers of servers take no switch from the entry, so none is left out for one:
// Claude Code (.mcp.json is switched by settings), Cursor and VS Code (the switch is kept by the
// editor: docs.grok.com/build/agents-window/mcp, microsoft/vscode mcpResourceScannerService.ts and
// pluginParsers.ts, read 2026-12-26) and the Copilot command line ("/mcp disable" is the user's).
// Gemini CLI leaves out by name ("mcp.excluded").

// looksLikeServer reports a value written as a server is.
func looksLikeServer(n *formats.Node) bool {
	return n != nil && n.Kind == formats.Object && slices.ContainsFunc([]string{"command", "url", "httpUrl", "serverUrl"}, func(key string) bool { return given(n.Get(key)) })
}

// strayServers tells what a file of servers holds that its app takes no server from: with none of
// the keys the app reads everything in the file, beside them what is written as a server is.
// besides are the keys that hold something else.
func (p *Project) strayServers(app, file string, root *formats.Node, keys []string, besides ...string) {
	has := slices.ContainsFunc(keys, func(key string) bool { return root.Get(key) != nil })
	root.Each(func(key string, v *formats.Node) {
		if key == "$schema" && v.Kind != formats.Object || slices.Contains(keys, key) || slices.Contains(besides, key) {
			return
		}
		if !has || looksLikeServer(v) {
			p.notAll(app, file)
		}
	})
}
