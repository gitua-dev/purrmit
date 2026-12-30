package clients

import (
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
)

// Hooks of Gemini CLI. Facts from github.com/google-gemini/gemini-cli at d27a931 (docs/hooks/,
// packages/core/src/hooks/hookRegistry.ts and types.ts, packages/cli/src/config/settings.ts),
// read 2026-12-30:
//   - "hooks" of every settings file maps an event to groups ("matcher", "hooks") of handlers; the
//     lists of the user's, the project's and the computer's file are put together;
//   - a handler has "type" ("command"), "command" and maybe "name". "hooksConfig.disabled" lists
//     the hooks that are off, by the name or, without one, by the whole command; the lists of all
//     files add up. "hooksConfig.enabled": false in the file that decides turns every hook off
//     (the computer's file over the project's over the user's);
//   - "enabled", "disabled" and "notifications" inside "hooks" are left from older versions and
//     are no events.
//
// The app leaves out a handler of another type; it is shown here all the same, a version that runs
// it would otherwise do so unseen. Not read: hooks of extensions
// (~/.gemini/extensions/<name>/hooks/hooks.json) and system-defaults.json.
func geminiHooks(ctx *Context, files []mcpFile) {
	disabled := map[string]bool{}
	off := false
	// files are in the order user, project, computer: the last one that says it decides.
	for _, f := range files {
		cfg := f.doc.Root.Get("hooksConfig")
		if list, ok := cfg.Get("disabled").Strings(); ok {
			for _, name := range list {
				disabled[name] = true
			}
		}
		if on := cfg.Get("enabled"); on != nil && on.Kind == formats.Bool {
			off = !on.Bool
		}
	}
	for _, f := range files {
		events := f.doc.Root.Get("hooks")
		all, live := geminiEventViews(events, off, disabled)
		recs, capped := liveNamedHookRecordsCapped(all, live, f.place(model.Extension{}), false, geminiHookNames(all), true)
		ctx.addHookRecords(f.path, recs, capped)
	}
}

// geminiEventViews is the event map of one file, once with every handler and once without those
// that are switched off.
func geminiEventViews(events *formats.Node, off bool, disabled map[string]bool) (all, live *formats.Node) {
	a, l := newEventMap(), newEventMap()
	events.Each(func(event string, groups *formats.Node) {
		if groups.Kind != formats.Array || event == "enabled" || event == "disabled" || event == "notifications" {
			return
		}
		for _, group := range groups.Items {
			a.add(event, group)
			handlers := group.Get("hooks")
			if off || handlers == nil || handlers.Kind != formats.Array {
				continue
			}
			on := &formats.Node{Kind: formats.Array}
			for _, h := range handlers.Items {
				if name := geminiHookName(h); name == "" || !disabled[name] {
					on.Items = append(on.Items, h)
				}
			}
			l.add(event, withFields(group, map[string]*formats.Node{"hooks": on}))
		}
	})
	return a.node, l.node
}

// geminiHookName is what the app calls a handler in its lists: the name, else the command.
func geminiHookName(h *formats.Node) string {
	if name, _ := h.Get("name").Str(); name != "" {
		return name
	}
	command, _ := h.Get("command").Str()
	return command
}

// geminiHookNames gives a program the name its handlers have in the file, when they have one name
// between them. A program with several keeps its own.
func geminiHookNames(events *formats.Node) map[string]string {
	names := map[string]string{}
	for _, rec := range ownHookRecords(events, model.Extension{}) {
		name := ""
		for _, ev := range rec.Events {
			switch label := ev.Label; {
			case label == "" || label == name:
			case name == "":
				name = label
			default:
				name = "\x00"
			}
		}
		if name != "" && name != "\x00" {
			names[rec.Program] = name
		}
	}
	return names
}
