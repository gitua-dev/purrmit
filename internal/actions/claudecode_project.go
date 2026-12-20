package actions

import (
	"encoding/json"
	"path/filepath"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/writer"
)

// A server of a project's .mcp.json is shared with the team through the project, so purrmit never
// edits that file. It turns the server off for this user alone using the project's
// .claude/settings.local.json (personal, not committed), whose disabledMcpjsonServers rejects
// it; a rejection wins over every approval (clients/claudecode_servers.go, mcpApprovals).
// «Прибрати» is not offered.

const ccRejected = "disabledMcpjsonServers"

// ccProjectServer plans «Вимкнути» (add the name to the local list) and «Увімкнути» (take it out
// of the local list, when that list is what turns it off).
func ccProjectServer(e *env.Env, ext *model.Extension, act Action, _ string) (*Change, error) {
	if filepath.Base(ext.File) != ".mcp.json" {
		return nil, ErrNotOffered
	}
	project := filepath.Dir(ext.File)
	mcp := located{file: ext.File, format: formats.JSON}
	mcpBytes, doc, err := readDoc(e, mcp)
	if err != nil {
		return nil, err
	}
	// The server's own entry in .mcp.json and the settings that could reject it elsewhere decide
	// this change too.
	deps := []fileDep{{path: ext.File, data: mcpBytes}}
	others, _ := appPaths(e, "claude-code", "settings", "user")
	for _, f := range append(others, filepath.Join(project, ".claude", "settings.json")) {
		d, err := readDep(e, f)
		if err != nil {
			return nil, err
		}
		deps = append(deps, d)
	}
	key, err := serverKey(doc.Root.Get("mcpServers"), ext, clients.ServerEntry)
	if err != nil {
		return nil, err
	}
	local := filepath.Join(project, ".claude", "settings.local.json")
	before, err := writer.Read(e, local)
	if err != nil {
		return nil, err
	}
	var listed *formats.Node
	if before != nil {
		d, err := formats.Parse(before, formats.JSON)
		if err != nil {
			return nil, writer.ErrUnsafe
		}
		listed = d.Root.Get(ccRejected)
	}
	u := undoFile{
		Version: undoVersion, App: string(ext.Client), Role: clients.RoleServer, Scope: ext.Scope.Code(),
		File: local, Project: ext.Project, Format: formatName(formats.JSON),
		Entry: pathOf(writer.Keys("mcpServers", key)), List: pathOf(writer.Keys(ccRejected)), Item: key,
	}
	var edit writer.Edit
	switch act {
	case Off:
		if listIndex(listed, key) >= 0 {
			return nil, ErrNotOffered
		}
		edit = writer.Append(writer.Keys(ccRejected), writer.String(key))
		u.ListNew = listed == nil
	case On:
		// Only the local list may turn it off: a rejection in the team's settings.json or the
		// user's settings.json is not undone from here.
		i := listIndex(listed, key)
		if i < 0 || listCount(listed, key) > 1 || ccRejectedElsewhere(e, project, key) {
			return nil, ErrNotOffered
		}
		edit = writer.Delete(writer.Path{writer.K(ccRejected), writer.I(i)})
		u.Taken = true
	default:
		return nil, ErrNotOffered
	}
	plan, err := writer.Make(local, formats.JSON, before, edit)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(u)
	if err != nil {
		return nil, err
	}
	row := rowOf(e, ext, actionOf(act), store.HowRule, digest(key))
	return &Change{plan: plan, add: &row, copy: data, deps: deps}, nil
}

// ccRejectedElsewhere reports a rejection of the server in the user's settings or the project's
// shared settings.json.
func ccRejectedElsewhere(e *env.Env, project, key string) bool {
	files, _ := appPaths(e, "claude-code", "settings", "user")
	files = append(files, filepath.Join(project, ".claude", "settings.json"))
	for _, f := range files {
		data, err := writer.Read(e, f)
		if err != nil {
			return true // not known: not turned on from here
		}
		if data == nil {
			continue
		}
		if d, err := formats.Parse(data, formats.JSON); err != nil || listIndex(d.Root.Get(ccRejected), key) >= 0 {
			return true
		}
	}
	return false
}

// listCount is how many string items of a list equal item.
func listCount(list *formats.Node, item string) int {
	n := 0
	if list != nil && list.Kind == formats.Array {
		for _, it := range list.Items {
			if s, ok := it.Str(); ok && s == item {
				n++
			}
		}
	}
	return n
}
