package clients

import (
	"regexp"
	"strconv"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// Hooks (hooks.md "Configuration", read 2026-12-04): a settings file holds
//
//	"hooks": { "<Event>": [ { "matcher": "<optional>", "hooks": [ { "type": "command",
//	           "command": "...", "args": [...] }, ... ] } ] }
//
// Five handler types exist (command, http, mcp_tool, prompt, agent; hooks.md, read again 2026-12-07).
// Every one becomes a record: a command by the program it starts, an HTTP handler
// by its address (it posts the event, as JSON, there), a tool handler by its server and tool, a
// prompt or agent handler as one record per file. Commands alone used to be listed, so an
// HTTP hook that sent every action of the agent elsewhere was not shown at all.
// An app that runs fewer types removes the others before (codexHandlers,
// antigravityDefaultTypes).

// hookRecords turns an event map into one record per program:
// every command handler of the file that starts the same program (launch.HookProgram: the
// executable left after the shell wrappers, whatever its arguments) is one event of that
// record. The name is the program's name as clean text (a command that never closes its quote
// leaves blanks around it), with " #2", " #3" when two different programs of one file share it.
// base supplies scope, project, file, parent and state.
//
// flat also accepts a handler written where a group of handlers is expected (an app whose file
// has both shapes); Claude Code itself ignores such an entry, so its callers pass false.
//
// A handler it cannot read is left out: in a plugin the plugin says it has hooks that were not
// read (hookMapUnread). The app's own settings use ownHookRecords instead.
func hookRecords(events *formats.Node, base model.Extension, flat bool) []model.Extension {
	return namedHookRecords(events, base, flat, nil, false)
}

// ownHookRecords is hookRecords for a hook map of the app's own settings: every handler it cannot
// read (a type it does not know, a field missing, an HTTP address without a host) is a record
// too, with the handler model.HandlerUnread, one per type as written. Such a handler
// used to be dropped in silence, or an HTTP one became a row that sends "на ?".
func ownHookRecords(events *formats.Node, base model.Extension) []model.Extension {
	recs, _ := ownHookRecordsCapped(events, base)
	return recs
}

// ownHookRecordsCapped is ownHookRecords, and whether the file held more handlers than are read.
func ownHookRecordsCapped(events *formats.Node, base model.Extension) ([]model.Extension, bool) {
	return hookRecordsAt(events, base, false, nil, true, nil)
}

// namedHookRecords is hookRecords where names, keyed by program (launch.HookProgram's key), gives
// some programs the name their file gives them (an Antigravity hook group) instead of the
// program's own. unread keeps the handlers it cannot read as records (ownHookRecords).
func namedHookRecords(events *formats.Node, base model.Extension, flat bool, names map[string]string, unread bool) []model.Extension {
	out, _ := hookRecordsAt(events, base, flat, names, unread, nil)
	return out
}

// HookAt is where one handler stands in a hook map: the event's key as written, the index of its
// group in the event's list and its own index in the group's "hooks".
type HookAt struct {
	Event          string
	Group, Handler int
}

// ClaudeCodeHookHandlers reads the hook map of a Claude Code settings file the way discovery does
// and returns the record of the given program (model.Extension.Program) with the places of all
// its handlers: what the writer takes out, found by discovery's own
// reader. capped is true when the file has more handlers than discovery reads, so some of the
// program's handlers may not be among them. ok is false when the file has no such record.
func ClaudeCodeHookHandlers(events *formats.Node, base model.Extension, program string) (rec model.Extension, at []HookAt, capped, ok bool) {
	var places [][]HookAt
	recs, capped := hookRecordsAt(events, base, false, nil, true, func(i int, p HookAt) {
		for len(places) <= i {
			places = append(places, nil)
		}
		places[i] = append(places[i], p)
	})
	for i := range recs {
		if recs[i].Program == program {
			return recs[i], places[i], capped, true
		}
	}
	return model.Extension{}, nil, capped, false
}

// hookRecordsAt is namedHookRecords that also tells, when place is given, where each handler it
// made a record's event of stands (the record's index and the place), and whether it stopped at
// maxHooksPerFile.
func hookRecordsAt(events *formats.Node, base model.Extension, flat bool, names map[string]string, unread bool, place func(int, HookAt)) ([]model.Extension, bool) {
	var out []model.Extension
	byKey := map[string]int{}
	used := map[string]bool{}
	handlers := 0
	capped := false
	events.Each(func(event string, groups *formats.Node) {
		if groups.Kind != formats.Array {
			return
		}
		for gi, group := range groups.Items {
			if group.Kind != formats.Object {
				continue
			}
			matcher, _ := group.Get("matcher").Str()
			list := group.Get("hooks")
			if list == nil || list.Kind != formats.Array {
				if !flat {
					continue
				}
				list = &formats.Node{Kind: formats.Array, Items: []*formats.Node{group}}
			}
			for hi, handler := range list.Items {
				if handlers >= maxHooksPerFile {
					capped = true
					return
				}
				var (
					ev        model.HookEvent
					key, name string
					other     *model.Extension
				)
				if c, raw, ok := commandHook(handler); ok {
					ev = c
					// The shell reader gets the line with its line breaks: a break ends a command
					// there, and making it one line first would join two commands into one. The
					// name is made one line below.
					key, name = launch.HookProgram(raw.command, raw.args)
					key = sanitize.Line(key)
					if checks.NameHidesKey(name, raw.command, raw.args) {
						// A second lock behind the reader: a name the masker would hide is a
						// part of a key; the hook is named by its event.
						key, name = launch.LineKey(raw.command, raw.args), ""
					}
				} else if o, target, ok := otherHook(handler); ok {
					other, ev.Target = &o, target
					key, name = o.Program, o.Name
				} else if unread && !windowsOnly(handler) {
					typ := ""
					if handler != nil {
						typ, _ = handler.Get("type").Str()
						typ = sanitize.Line(typ)
					}
					other = &model.Extension{Handler: model.HandlerUnread, Program: "unread:" + typ, Name: typ}
					ev.Target = typ
					key, name = other.Program, other.Name
				} else {
					continue
				}
				handlers++
				ev.Name, ev.Matcher = sanitize.Line(event), sanitize.Line(matcher)
				if label, ok := handler.Get("name").Str(); ok {
					ev.Label = checks.MaskText(sanitize.Line(label))
				}
				i, seen := byKey[key]
				if !seen {
					ext := model.Extension{Kind: model.KindHook, Name: sanitize.Line(name), Program: key}
					if other != nil {
						ext = *other
						ext.Kind = model.KindHook
					}
					if given := names[key]; given != "" {
						ext.Name = given
					}
					if ext.Name == "" {
						ext.Name = ev.Name
					}
					if ext.Name == "" {
						ext.Name = "hook"
					}
					// Two records of one file never share a name: the name is a part of the ID.
					for n, first := 2, ext.Name; used[ext.Name]; n++ {
						ext.Name = first + " #" + strconv.Itoa(n)
					}
					used[ext.Name] = true
					if other == nil {
						ext.Launch = &model.Launch{Command: ev.Command, Args: ev.Args, Concealed: ev.Concealed}
					}
					ext.Scope, ext.Project, ext.File, ext.Parent, ext.State = base.Scope, base.Project, base.File, base.Parent, base.State
					i = len(out)
					byKey[key] = i
					out = append(out, ext)
				}
				out[i].Events = append(out[i].Events, ev)
				if place != nil {
					place(i, HookAt{Event: event, Group: gi, Handler: hi})
				}
			}
		}
	})
	return out, capped
}

// rawHandler is a handler's command line with its line breaks and without escape sequences:
// what the shell reader names the program by.
type rawHandler struct {
	command string
	args    []string
}

// commandHook reads one handler; ok is false for every handler that is not a command. ev holds the
// cleaned text, raw the text as written.
func commandHook(handler *formats.Node) (ev model.HookEvent, raw rawHandler, ok bool) {
	if handler == nil || handler.Kind != formats.Object {
		return ev, raw, false
	}
	if typ, _ := handler.Get("type").Str(); typ != "command" {
		return ev, raw, false
	}
	command, ok := handler.Get("command").Str()
	if !ok {
		return ev, raw, false
	}
	// The event keeps the command as written, line breaks and all: the checks read what the shell
	// receives, and every place that shows it cleans and masks it on the way out. The text that
	// names the program keeps its line breaks (a break ends a command) and loses every escape
	// sequence whole, so a name never carries the text of one; the sequence itself is reported
	// as hidden characters.
	raw.command = sanitize.Block(command)
	ev.Command = command
	ev.Concealed = sanitize.Conceals(command)
	if args, isList := handler.Get("args").Strings(); isList {
		for _, a := range args {
			raw.args = append(raw.args, sanitize.Block(a))
			ev.Args = append(ev.Args, a)
			ev.Concealed = ev.Concealed || sanitize.Conceals(a)
		}
	}
	return ev, raw, true
}

// windowsOnly reports a command handler that has only a Windows command (Codex's
// "commandWindows"): read, and not run on this system (codexHandler puts it in place on Windows).
func windowsOnly(handler *formats.Node) bool {
	if typ, _ := handler.Get("type").Str(); typ != "command" {
		return false
	}
	return handler.Get("commandWindows") != nil || handler.Get("command_windows") != nil
}

// hookHeaderRef is a variable in a header of an HTTP hook: `$NAME` or `${NAME}` (hooks.md, HTTP
// hook fields: values may name variables listed in allowedEnvVars).
var hookHeaderRef = regexp.MustCompile(`\$\{?[A-Za-z_][A-Za-z0-9_]*\}?`)

// otherHook reads a handler that starts no program: the record it belongs to (Program is its key
// in the file, Name the name it gets) and the handler's target (model.HookEvent.Target). ok is
// false for a command and for anything this reader does not know. Two handlers with the same
// address, or the same server and tool, are one record; every prompt handler of a file is one
// record, every agent handler another.
func otherHook(handler *formats.Node) (ext model.Extension, target string, ok bool) {
	if handler == nil || handler.Kind != formats.Object {
		return ext, "", false
	}
	typ, _ := handler.Get("type").Str()
	switch typ {
	case model.HandlerHTTP:
		addr, isStr := handler.Get("url").Str()
		if !isStr {
			return ext, "", false
		}
		remote := &model.Remote{URL: sanitize.Line(addr), Transport: "http", Headers: vars(handler.Get("headers"), hookHeaderRef.MatchString)}
		if remote.Authority() == "" {
			// No address it could post to: nothing says where the events go (such a
			// handler once read "надсилає на ?"). An address built from a variable has one.
			return ext, "", false
		}
		ext = model.Extension{Handler: typ, Remote: remote, Program: "http:" + remote.URL, Name: remote.Authority()}
		return ext, remote.URL, true
	case model.HandlerTool:
		server, okServer := handler.Get("server").Str()
		tool, okTool := handler.Get("tool").Str()
		if !okServer || !okTool {
			return ext, "", false
		}
		server, tool = sanitize.Line(server), sanitize.Line(tool)
		input := ""
		if in := handler.Get("input"); in != nil {
			input = in.Text
			in.Each(func(k string, v *formats.Node) { input += "\x00" + k + "=" + v.Text })
		}
		ext = model.Extension{Handler: typ, HookServer: server, HookTool: tool, Program: "mcp_tool:" + server + "/" + tool, Name: tool}
		return ext, server + "\x00" + tool + "\x00" + input, true
	case model.HandlerPrompt, model.HandlerAgent:
		prompt, _ := handler.Get("prompt").Str()
		model_, _ := handler.Get("model").Str()
		return model.Extension{Handler: typ, Program: typ + ":", Name: typ}, prompt + "\x00" + model_, true
	}
	return ext, "", false
}

// addHooks records the hooks of one event map.
func (d *ccDiscovery) addHooks(events *formats.Node, base model.Extension) {
	recs, capped := ownHookRecordsCapped(events, base)
	if capped {
		d.ctx.res.Problems = append(d.ctx.res.Problems, Problem{File: base.File, HooksCut: maxHooksPerFile})
	}
	for _, ext := range recs {
		d.add(ext)
	}
}

// hooksOff reports whether "disableAllHooks" switches hooks off inside a project (nil: no
// project). The setting may stand in any settings file and turns off user, project, local and
// plugin hooks (code.claude.com/docs/en/settings-reference, read 2026-12-04); the file of
// higher precedence decides. Managed settings are not read, so a managed hook is not known here.
func (d *ccDiscovery) hooksOff(p *ccProject) bool {
	off := false
	for _, root := range d.settingsChain(p) {
		if n := root.Get("disableAllHooks"); n != nil && n.Kind == formats.Bool {
			off = n.Bool
		}
	}
	return off
}

// hookState is the state the hooks of a project start with.
func (d *ccDiscovery) hookState(p *ccProject) model.State {
	if d.hooksOff(p) {
		return model.StateDisabled
	}
	return model.StateUnknown
}

// settingsHooks reads the hooks of the user's settings and of every project's two settings files.
// The user's hooks are judged where purrmit runs.
func (d *ccDiscovery) settingsHooks() {
	d.addHooks(d.userSettings.Get("hooks"), model.Extension{Scope: model.ScopeUser, File: d.userSettingsPath, State: d.hookState(d.cwdProject())})
	for _, p := range d.projects {
		project, state := sanitize.Line(p.path), d.hookState(p)
		d.addHooks(p.settings.Get("hooks"), model.Extension{Scope: model.ScopeProject, Project: project, File: p.settingsPath, State: state})
		d.addHooks(p.local.Get("hooks"), model.Extension{Scope: model.ScopeLocal, Project: project, File: p.localPath, State: state})
	}
}
