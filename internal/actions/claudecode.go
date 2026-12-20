package actions

import (
	"errors"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/writer"
)

// writeRule describes the actions and file edits for one kind of entry in one app.
type writeRule struct {
	// off and remove are the ways «Вимкнути» and «Прибрати» are done (store.How*); "" when the
	// action is not offered. With a switch, «Увімкнути» is offered on an entry the app has off.
	off, remove string
	// locate finds the entry again in its file with the app's own reader.
	locate func(e *env.Env, ext *model.Extension) (located, error)
	// narrow: «Звузити до папки» rewrites the entry's "args" (found by locate) when the
	// reference knows its folder arguments (narrow.go).
	narrow bool
	// prepare, when set, plans every action itself (a way of its own, store.HowRule).
	prepare func(e *env.Env, ext *model.Extension, act Action, how string) (*Change, error)
}

// rule returns the write rule for a supported record. Plugin parts, managed records,
// and synced records have no rule of their own. The interface acts on the parent plugin
// for a plugin part. Each app defines its rules in its own function and file.
func rule(ext *model.Extension) (writeRule, bool) {
	if ext.Parent != "" || ext.Synced != nil || ext.Scope == model.ScopeManaged || ext.Scope == model.ScopePlugin {
		return writeRule{}, false
	}
	for _, rules := range []func(*model.Extension) (writeRule, bool){claudeCodeRule, desktopRule, vscodeRule, codexRule} {
		if r, ok := rules(ext); ok {
			return r, true
		}
	}
	return writeRule{}, false
}

// claudeCodeRule is the rows of Claude Code.
func claudeCodeRule(ext *model.Extension) (writeRule, bool) {
	if ext.Client != "claude-code" {
		return writeRule{}, false
	}
	server := ext.Kind == model.KindLocalServer || ext.Kind == model.KindRemoteServer
	switch {
	case server && ext.Scope == model.ScopeUser:
		// Claude Code's own /mcp toggle is per project (disabledMcpServers), so it is not a switch
		// for a server of the user's scope: the entry is taken out.
		return writeRule{off: store.HowTakeOut, remove: store.HowTakeOut, locate: ccUserServer, narrow: true}, true
	case server && ext.Scope == model.ScopeLocal:
		// projects["<path>"].mcpServers of ~/.claude.json: the user's own file, no switch for the
		// entry itself (disabledMcpServers is the /mcp toggle, kept as the app's own state).
		return writeRule{off: store.HowTakeOut, remove: store.HowTakeOut, locate: ccLocalServer, narrow: true}, true
	case ext.Kind == model.KindPlugin && (ext.Scope == model.ScopeUser || ext.Scope == model.ScopeProject || ext.Scope == model.ScopeLocal):
		// purrmit toggles the switch. The app's /plugin command handles uninstall.
		return writeRule{off: store.HowSwitch, locate: ccPlugin}, true
	case ext.Kind == model.KindSkill && (ext.Scope == model.ScopeUser || ext.Scope == model.ScopeProject) && len(ext.AlsoIn) == 0:
		// A skill has no switch. Move its folder. For a linked skill, move only the
		// link and leave the target in place.
		return writeRule{off: store.HowMove, remove: store.HowMove}, true
	case ext.Kind == model.KindHook && (ext.Scope == model.ScopeUser || ext.Scope == model.ScopeProject || ext.Scope == model.ScopeLocal):
		// Turning off one hook takes the program's handlers out of its settings file. Claude Code
		// has no personal switch for a hook in a project's settings.json, so the card warns
		// that the team sees the change.
		return writeRule{off: store.HowTakeOut, remove: store.HowTakeOut, prepare: ccHook}, true
	case server && ext.Scope == model.ScopeProject:
		// The team's .mcp.json is never edited. The server can be turned off for this
		// user alone in settings.local.json, and it is never removed.
		return writeRule{off: store.HowRule, prepare: ccProjectServer}, true
	}
	return writeRule{}, false
}

// ccUserServer finds a server of the user's scope in ~/.claude.json (top-level mcpServers).
func ccUserServer(e *env.Env, ext *model.Extension) (located, error) {
	paths, spec := appPaths(e, "claude-code", "mcp", "user")
	if len(paths) == 0 || paths[0] != ext.File {
		return located{}, ErrGone
	}
	format, ok := spec.ParseFormat()
	if !ok {
		return located{}, ErrNotOffered
	}
	loc := located{file: ext.File, format: format, role: clients.RoleServer}
	before, doc, err := readDoc(e, loc)
	if err != nil {
		return located{}, err
	}
	loc.before, loc.read = before, true
	key, err := serverKey(doc.Root.Get(spec.ServersKey), ext, clients.ServerEntry)
	if err != nil {
		return located{}, err
	}
	loc.entry = writer.Keys(spec.ServersKey, key)
	return loc, nil
}

// ccLocalServer finds a server of a project's local scope in ~/.claude.json. The app may have
// written the same folder under several spellings; the server must be under exactly one of them.
func ccLocalServer(e *env.Env, ext *model.Extension) (located, error) {
	paths, spec := appPaths(e, "claude-code", "mcp", "user")
	if len(paths) == 0 || paths[0] != ext.File || ext.Project == "" {
		return located{}, ErrGone
	}
	format, ok := spec.ParseFormat()
	if !ok {
		return located{}, ErrNotOffered
	}
	loc := located{file: ext.File, format: format, role: clients.RoleServer}
	before, doc, err := readDoc(e, loc)
	if err != nil {
		return located{}, err
	}
	loc.before, loc.read = before, true
	var found []writer.Path
	doc.Root.Get("projects").Each(func(project string, entry *formats.Node) {
		if entry.Kind != formats.Object || !clients.SameProject(e, project, ext.Project) {
			return
		}
		key, err := serverKey(entry.Get("mcpServers"), ext, clients.ServerEntry)
		switch {
		case err == nil:
			found = append(found, writer.Keys("projects", project, "mcpServers", key))
		case !errors.Is(err, ErrGone):
			found = append(found, nil, nil) // ambiguous inside one spelling
		}
	})
	switch {
	case len(found) == 0:
		return located{}, ErrGone
	case len(found) > 1:
		return located{}, writer.ErrUnsafe
	}
	loc.entry = found[0]
	return loc, nil
}

// appPaths is where an app keeps the files of a role and scope, from its data file.
func appPaths(e *env.Env, app model.ClientID, role, scope string) ([]string, clients.FileSpec) {
	for _, cl := range clients.Registry {
		if cl.Spec.ID == app {
			return clients.SpecPaths(e, cl.Spec, role, scope)
		}
	}
	return nil, clients.FileSpec{}
}

// serverKey finds the key a server record was read from: the one member of the servers map that
// the app's own reader turns into a server of the same name and kind. Names are compared as
// discovery shows them (sanitized); two keys that read as one name are not guessed between.
func serverKey(servers *formats.Node, ext *model.Extension, read func(string, *formats.Node, func(string) bool) (model.Extension, bool)) (string, error) {
	return serverKeyWith(servers, ext, func(key string, entry *formats.Node) (model.Extension, bool) {
		return read(key, entry, clients.HasDollarBraceRef)
	})
}

// serverKeyWith is serverKey with an entry reader that takes the key and the entry only.
func serverKeyWith(servers *formats.Node, ext *model.Extension, read func(string, *formats.Node) (model.Extension, bool)) (string, error) {
	found, n := "", 0
	servers.Each(func(key string, entry *formats.Node) {
		if sanitize.Line(key) != ext.Name {
			return
		}
		if rec, ok := read(key, entry); ok && rec.Kind == ext.Kind {
			found = key
			n++
		}
	})
	switch {
	case n == 0:
		return "", ErrGone
	case n > 1:
		return "", writer.ErrUnsafe
	}
	return found, nil
}
