package clients

import (
	"path/filepath"

	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
)

// Hooks of Cursor. Facts from docs.grok.com/build/agents-window/hooks (read 2026-12-30):
//   - the files are ~/.cursor/hooks.json, <project>/.cursor/hooks.json and one for the whole
//     computer: /etc/cursor/hooks.json, /Library/Application Support/Cursor/hooks.json or
//     C:\ProgramData\Cursor\hooks.json; the hooks of all of them run;
//   - "hooks" maps an event to a list of handlers. There are no groups: "matcher" stands on the
//     handler. "type" is "command" (default) or "prompt";
//   - whether the file may hold comments is not said: one with comments is read;
//   - no switch for one hook or for all of them is described, so every hook read counts as on.
//
// The hooks of Claude Code's settings run in Cursor too (docs.grok.com/build/agents-window/
// reference/third-party-hooks, on by default): ClaudeHooksInCursor. Hooks of plugins and those a
// team hands out from its dashboard are not read.
func cursorHooks(ctx *Context) {
	ctx.hookFiles(func(doc *formats.Doc, base model.Extension) ([]model.Extension, bool) {
		events := cursorDefaultTypes(doc.Root.Get("hooks"))
		return hookRecordsAt(events, base, true, nil, true, nil)
	})
}

// hookFiles reads every file of the role "hooks" (the user's, the project's, the computer's), each
// path once, and adds the records read makes of it; read also tells whether the file held more
// handlers than are read.
func (c *Context) hookFiles(read func(doc *formats.Doc, base model.Extension) ([]model.Extension, bool)) {
	seen := map[string]bool{}
	for _, scope := range []string{"user", "project", "managed"} {
		paths, spec := c.Paths("hooks", scope)
		format, ok := spec.ParseFormat()
		if !ok {
			continue
		}
		for _, path := range paths {
			if seen[path] {
				continue
			}
			seen[path] = true
			doc := c.ReadDoc(path, format)
			if doc == nil {
				continue
			}
			base := model.Extension{Scope: spec.ParseScope(), File: path}
			if base.Scope == model.ScopeProject {
				base.Project = c.Env.Cwd
			}
			recs, capped := read(doc, base)
			c.addHookRecords(path, recs, capped)
		}
	}
}

// addHookRecords adds the hooks of one file and says when the file held more than are read.
func (c *Context) addHookRecords(path string, recs []model.Extension, capped bool) {
	if capped {
		c.res.Problems = append(c.res.Problems, Problem{File: path, HooksCut: maxHooksPerFile})
	}
	for _, ext := range recs {
		c.Add(ext)
	}
}

// cursorDefaultTypes gives a handler with a command and no "type" the type "command", its default
// in Cursor. The file's nodes are not changed.
func cursorDefaultTypes(events *formats.Node) *formats.Node {
	out := newEventMap()
	events.Each(func(event string, list *formats.Node) {
		if list.Kind != formats.Array {
			return
		}
		for _, h := range list.Items {
			out.add(event, cursorHandler(h))
		}
	})
	return out.node
}

func cursorHandler(h *formats.Node) *formats.Node {
	if h == nil || h.Kind != formats.Object {
		return h
	}
	// The nested form of Claude Code, which the app reads in Claude Code's own files.
	if nested := h.Get("hooks"); nested != nil && nested.Kind == formats.Array {
		list := &formats.Node{Kind: formats.Array}
		for _, inner := range nested.Items {
			if inner != nil && inner.Kind == formats.Object && inner.Get("hooks") == nil {
				inner = cursorHandler(inner)
			}
			list.Items = append(list.Items, inner)
		}
		return withFields(h, map[string]*formats.Node{"hooks": list})
	}
	if h.Get("type") != nil || h.Get("command") == nil {
		return h
	}
	return withFields(h, map[string]*formats.Node{"type": {Kind: formats.String, Text: "command"}})
}

// claudeEventsInCursor are the events of Claude Code that Cursor maps to its own ("Supported
// features" of reference/third-party-hooks); it does not support Notification and
// PermissionRequest, and names no other.
var claudeEventsInCursor = map[string]bool{
	"PreToolUse": true, "PostToolUse": true, "Stop": true, "SubagentStop": true,
	"SessionStart": true, "SessionEnd": true, "PreCompact": true, "UserPromptSubmit": true,
}

// ClaudeHooksInCursor counts the hooks of the user's Claude Code settings that Cursor runs as
// well: those that are on, start a command or ask the model, and have an event Cursor supports.
// It reads ~/.claude/settings.json only, wherever Claude Code itself was moved to. homes are the
// home folders to look in (forward slashes).
func ClaudeHooksInCursor(apps []AppResult, homes []string) int {
	files := map[string]bool{}
	for _, home := range homes {
		files[home+"/.claude/settings.json"] = true
	}
	n := 0
	for a := range apps {
		if apps[a].Spec.ID != "claude-code" {
			continue
		}
		for i := range apps[a].Extensions {
			ext := &apps[a].Extensions[i]
			if ext.Kind != model.KindHook || ext.Parent != "" || ext.State == model.StateDisabled ||
				ext.Handler != "" && ext.Handler != model.HandlerPrompt || !files[filepath.ToSlash(ext.File)] {
				continue
			}
			for _, ev := range ext.Events {
				if claudeEventsInCursor[ev.Name] {
					n++
					break
				}
			}
		}
	}
	return n
}
