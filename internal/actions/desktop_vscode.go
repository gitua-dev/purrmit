package actions

import (
	"slices"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/writer"
)

// Claude Desktop and VS Code have no server switch in their files. «Вимкнути» takes out the
// entry and saves its copy. «Увімкнути» puts it back. A server in .vscode/mcp.json has
// no personal switch either, so its entry is taken out after the interface warns
// that the team may see the change.

// desktopRule is the rows of Claude Desktop: servers of claude_desktop_config.json.
func desktopRule(ext *model.Extension) (writeRule, bool) {
	if ext.Client != "claude-desktop" || !isServer(ext) || ext.Scope != model.ScopeUser {
		return writeRule{}, false
	}
	return writeRule{off: store.HowTakeOut, remove: store.HowTakeOut, locate: mapServer(nil), narrow: true}, true
}

// vscodeRule is the rows of VS Code: servers of the user's and the project's mcp.json.
func vscodeRule(ext *model.Extension) (writeRule, bool) {
	if ext.Client != "vscode" || !isServer(ext) || (ext.Scope != model.ScopeUser && ext.Scope != model.ScopeProject) {
		return writeRule{}, false
	}
	return writeRule{off: store.HowTakeOut, remove: store.HowTakeOut, locate: mapServer(clients.HasVSCodeRef), narrow: true}, true
}

func isServer(ext *model.Extension) bool {
	return ext.Kind == model.KindLocalServer || ext.Kind == model.KindRemoteServer
}

// mapServer locates a server in a map of servers of one of the app's own files, read with the
// app's reader (isRef is its reference syntax).
func mapServer(isRef func(string) bool) func(e *env.Env, ext *model.Extension) (located, error) {
	return func(e *env.Env, ext *model.Extension) (located, error) {
		paths, spec := clients.ServerFiles(e, ext.Client, ext.Scope.Code())
		if !slices.Contains(paths, ext.File) {
			return located{}, ErrGone
		}
		format, ok := spec.ParseFormat()
		if !ok || spec.ServersKey == "" {
			return located{}, ErrNotOffered
		}
		loc := located{file: ext.File, format: format, role: clients.RoleServer}
		before, doc, err := readDoc(e, loc)
		if err != nil {
			return located{}, err
		}
		loc.before, loc.read = before, true
		key, err := serverKeyWith(doc.Root.Get(spec.ServersKey), ext, func(k string, n *formats.Node) (model.Extension, bool) {
			return clients.ServerEntry(k, n, isRef)
		})
		if err != nil {
			return located{}, err
		}
		loc.entry = writer.Keys(spec.ServersKey, key)
		return loc, nil
	}
}
