package clients

import (
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// Hooks of Antigravity. Facts from antigravity.google/docs/hooks (read 2026-12-04):
//   - the files are ~/.gemini/config/hooks.json and <workspace>/.agents/hooks.json (the app, the
//     IDE and the CLI use the same two paths); a plugin brings its own hooks.json (not read);
//     hooks in ~/.gemini/antigravity-cli/settings.json "aren't loaded";
//   - the file maps hook names to their event configurations: every top-level key is a name the
//     author chose, its value holds the events, and "enabled": false next to the events
//     switches that named hook off without removing it (default true);
//   - the events are SessionStart, PreToolUse, PostToolUse, PreInvocation, PostInvocation and
//     Stop. PreToolUse and PostToolUse take groups (matcher, "hooks"); the other four take
//     handlers directly under the event. A matcher is a regular expression, "" or "*" means
//     every tool; "type" is "command" only and may be left out (it defaults to "command",
//     "Hook handler configuration", read again 2026-12-05), "timeout" is in seconds.
//
// The real file of a user (tests/fixtures/real/windows) has both handler shapes in one
// named hook, so both are read. The docs do not say whether a project's file needs the project
// to be trusted, so it is read as it is.

// antigravityHooks reads the user's and the project's hooks.json.
func antigravityHooks(ctx *Context) {
	read := map[string]bool{}
	for _, scope := range []string{"user", "project"} {
		paths, spec := ctx.Paths("hooks", scope)
		for _, path := range paths {
			if read[path] {
				continue
			}
			read[path] = true
			doc := ctx.ReadDoc(path, formats.JSON)
			if doc == nil {
				continue
			}
			base := model.Extension{Scope: spec.ParseScope(), File: path}
			if base.Scope == model.ScopeProject {
				base.Project = ctx.Env.Cwd
			}
			recs, capped := antigravityHookRecordsCapped(doc.Root, base)
			if capped {
				ctx.res.Problems = append(ctx.res.Problems, Problem{File: path, HooksCut: maxHooksPerFile})
			}
			for _, ext := range recs {
				ctx.Add(ext)
			}
		}
	}
}

// antigravityHookRecords reads one hooks.json (the user's, a project's or a plugin's): one record
// per program, switched off when every named hook that runs it says "enabled": false, and named
// after its hook (antigravityHookNames).
func antigravityHookRecords(root *formats.Node, base model.Extension) []model.Extension {
	recs, _ := antigravityHookRecordsCapped(root, base)
	return recs
}

// antigravityHookRecordsCapped is antigravityHookRecords, and whether the file held more
// handlers than are read.
func antigravityHookRecordsCapped(root *formats.Node, base model.Extension) ([]model.Extension, bool) {
	root = antigravityDefaultTypes(root)
	all, live := antigravityEventViews(root)
	return liveNamedHookRecordsCapped(all, live, base, true, antigravityHookNames(root), false)
}

// antigravityDefaultTypes gives every handler of a file that has no "type" the type "command":
// in Antigravity "type" is optional and defaults to "command" (antigravity.google/docs/hooks,
// "Hook handler configuration", read 2026-12-05). A handler with another type is dropped: it is
// not a hook Antigravity runs. The other apps keep their own rule (Claude Code requires the type).
// The file's nodes are not changed: the result is a copy where a handler needs the type.
func antigravityDefaultTypes(root *formats.Node) *formats.Node {
	if root == nil || root.Kind != formats.Object {
		return root
	}
	handler := func(n *formats.Node) *formats.Node {
		if typ, ok := n.Get("type").Str(); ok && typ != "command" && n.Kind == formats.Object {
			// Antigravity runs command handlers only: another type is no hook of it (an empty
			// object stands for it, so nothing reads it as one).
			return &formats.Node{Kind: formats.Object}
		}
		if n == nil || n.Kind != formats.Object || n.Get("type") != nil || n.Get("command") == nil {
			return n
		}
		return withFields(n, map[string]*formats.Node{"type": {Kind: formats.String, Text: "command"}})
	}
	// mapItems copies an array with every item passed through f.
	mapItems := func(arr *formats.Node, f func(*formats.Node) *formats.Node) *formats.Node {
		out := *arr
		out.Items = make([]*formats.Node, len(arr.Items))
		for i, item := range arr.Items {
			out.Items[i] = f(item)
		}
		return &out
	}
	// mapMembers copies an object with the value of every member of the given kind passed through
	// f, member by member (a key written twice stays twice, each with its own value).
	mapMembers := func(obj *formats.Node, kind formats.Kind, f func(*formats.Node) *formats.Node) *formats.Node {
		out := *obj
		out.Members = make([]formats.Member, len(obj.Members))
		for i, m := range obj.Members {
			if m.Value != nil && m.Value.Kind == kind {
				m.Value = f(m.Value)
			}
			out.Members[i] = m
		}
		return &out
	}
	// An item of an event list is a handler, or a group (matcher + "hooks") of handlers.
	item := func(n *formats.Node) *formats.Node {
		if hooks := n.Get("hooks"); hooks != nil && hooks.Kind == formats.Array {
			return mapMembers(n, formats.Array, func(v *formats.Node) *formats.Node {
				if v != hooks {
					return v
				}
				return mapItems(v, handler)
			})
		}
		return handler(n)
	}
	eventList := func(arr *formats.Node) *formats.Node { return mapItems(arr, item) }
	// Event lists right at the top, and the events of every named hook.
	out := mapMembers(root, formats.Array, eventList)
	return mapMembers(out, formats.Object, func(hook *formats.Node) *formats.Node {
		return mapMembers(hook, formats.Array, eventList)
	})
}

// antigravityHookNames gives a program the name of the named hook (the top-level key the user
// chose) that runs it, when that says more than the command line: a hook named "orca" whose
// command is `/bin/sh -c '[ -x … ] && …'`. A named hook of one program gives it its name; the
// first such hook in file order wins. A named hook of several programs names each
// "<program> (<hook>)" (so its rows say they belong together), when the
// program runs in no other named hook. A program also written at the top without a name, or
// run by both kinds of hook, or by several hooks of several programs, keeps its own name. The
// name is for display only: the record's identity is its program.
func antigravityHookNames(root *formats.Node) map[string]string {
	if root == nil || root.Kind != formats.Object {
		return nil
	}
	alone := map[string]string{} // from a named hook of one program
	joint := map[string]string{} // "<program> (<hook>)" from a named hook of several
	groups := map[string]int{}   // how many named hooks of several programs run it
	mixed := map[string]bool{}
	programs := func(events *formats.Node) []model.Extension {
		return hookRecords(events, model.Extension{}, true)
	}
	root.Each(func(group string, value *formats.Node) {
		if value.Kind != formats.Object {
			return
		}
		recs := programs(value)
		name := sanitize.Line(group)
		for _, r := range recs {
			key := r.Program
			switch {
			case name == "":
				mixed[key] = true
			case len(recs) > 1:
				groups[key]++
				if joint[key] == "" {
					joint[key] = r.Name + " (" + name + ")"
				}
			case alone[key] == "":
				alone[key] = name
			}
		}
	})
	// Event lists right at the top, outside any named hook.
	for _, r := range programs(root) {
		mixed[r.Program] = true
	}
	names := map[string]string{}
	for key, name := range alone {
		if !mixed[key] && groups[key] == 0 {
			names[key] = name
		}
	}
	for key, name := range joint {
		if !mixed[key] && groups[key] == 1 && alone[key] == "" {
			names[key] = name
		}
	}
	return names
}

// antigravityEventViews merges the event maps of every named hook of a file into one, once with
// all of them and once without the hooks that say "enabled": false. The names are not looked
// at: any top-level object whose members are event lists is a hook. An event list standing
// directly at the top (a file without the naming level) is read as a hook of its own.
func antigravityEventViews(root *formats.Node) (all, live *formats.Node) {
	a, l := newEventMap(), newEventMap()
	if root == nil || root.Kind != formats.Object {
		return a.node, l.node
	}
	merge := func(hook *formats.Node, enabled bool) {
		hook.Each(func(event string, groups *formats.Node) {
			if groups.Kind != formats.Array {
				return
			}
			a.add(event, groups.Items...)
			if enabled {
				l.add(event, groups.Items...)
			}
		})
	}
	root.Each(func(_ string, value *formats.Node) {
		if value.Kind != formats.Object {
			return
		}
		enabled := true
		if on := value.Get("enabled"); on != nil && on.Kind == formats.Bool {
			enabled = on.Bool
		}
		merge(value, enabled)
	})
	merge(root, true)
	return a.node, l.node
}
