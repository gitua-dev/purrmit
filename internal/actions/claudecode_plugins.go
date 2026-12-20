package actions

import (
	"path/filepath"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
	"github.com/gitua-dev/purrmit/internal/writer"
)

// A Claude Code plugin is switched by enabledPlugins["name@marketplace"] in the chain of
// settings files: the user's settings.json, then the project's settings.json, then its
// settings.local.json; the last one that lists it decides (clients/claudecode_plugins.go). purrmit
// writes the switch into the file that decides today, so the change takes effect. When that
// is the team's settings.json, into the project's personal settings.local.json instead, which wins
// over it. If no file lists the plugin, the switch goes in the user's settings.json.
// For a plugin installed for a project, use that project's settings.local.json instead.

// ccPlugin locates the switch of a plugin.
func ccPlugin(e *env.Env, ext *model.Extension) (located, error) {
	if ext.AppKey == "" {
		return located{}, ErrNotOffered
	}
	users, _ := appPaths(e, "claude-code", "settings", "user")
	if len(users) == 0 {
		return located{}, ErrNotOffered
	}
	chain := []string{users[0]}
	project := ext.Project
	if ext.Scope == model.ScopeUser {
		project = e.Cwd
	}
	var team, local string
	if project != "" {
		dot := filepath.Join(project, ".claude")
		// Started in the home folder, the project's .claude is the user's own folder.
		if filepath.Join(dot, "settings.json") != users[0] {
			team, local = filepath.Join(dot, "settings.json"), filepath.Join(dot, "settings.local.json")
			chain = append(chain, team, local)
		}
	}
	if ext.Scope != model.ScopeUser && local == "" {
		return located{}, ErrNotOffered
	}
	decider, id := "", ""
	var deps []fileDep
	for _, f := range chain {
		dep, err := readDep(e, f)
		if err != nil {
			return located{}, err
		}
		deps = append(deps, dep)
		data := dep.data
		if data == nil {
			continue
		}
		doc, err := formats.Parse(data, formats.JSON)
		if err != nil {
			return located{}, writer.ErrUnsafe
		}
		key, n := "", 0
		if list := doc.Root.Get("enabledPlugins"); list != nil && list.Kind == formats.Object {
			for _, m := range list.Members {
				if sanitize.Line(m.Key) == ext.AppKey {
					key = m.Key
					n++
				}
			}
		}
		if n > 1 {
			return located{}, writer.ErrUnsafe
		}
		if n == 1 {
			decider, id = f, key
		}
	}
	switch {
	case decider == "" && ext.Scope == model.ScopeUser:
		decider = users[0]
	case decider == "" || decider == team:
		decider = local
	}
	if id == "" {
		id = ext.AppKey
	}
	key := writer.Keys("enabledPlugins", id)
	loc := located{file: decider, format: formats.JSON, entry: key, key: key, on: true}
	// Every file of the chain decided where the switch goes: a new winning entry in another one
	// would make this write miss its aim.
	for _, d := range deps {
		if d.path == decider {
			loc.before, loc.read = d.data, true
		} else {
			loc.deps = append(loc.deps, d)
		}
	}
	return loc, nil
}
