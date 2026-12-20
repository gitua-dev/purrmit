package clients

import (
	"strings"

	"path/filepath"

	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// mcpApprovals is what the settings files say about the servers of a project's .mcp.json
// (settings.md, mcp.md "Project server approvals"): a server runs only when approved, and a
// rejection beats an approval wherever it is written.
type mcpApprovals struct {
	enableAll bool
	enabled   map[string]bool
	disabled  map[string]bool
}

func newApprovals() *mcpApprovals {
	return &mcpApprovals{enabled: map[string]bool{}, disabled: map[string]bool{}}
}

// merge adds one settings file. Lists add up across files; the yes/no switch of a file with higher
// precedence (user, then project, then local, so call in that order) replaces the earlier one.
func (a *mcpApprovals) merge(root *formats.Node) {
	if n := root.Get("enableAllProjectMcpServers"); n != nil && n.Kind == formats.Bool {
		a.enableAll = n.Bool
	}
	for name := range stringSet(root.Get("enabledMcpjsonServers")) {
		a.enabled[name] = true
	}
	for name := range stringSet(root.Get("disabledMcpjsonServers")) {
		a.disabled[name] = true
	}
}

func (a *mcpApprovals) state(name string) model.State {
	switch {
	case a.disabled[name]:
		return model.StateDisabled
	case a.enableAll || a.enabled[name]:
		return model.StateEnabled
	}
	return model.StateNotApproved
}

// approvalsFor gathers the approvals that apply to a project: user settings, then the project's
// own two settings files.
func (d *ccDiscovery) approvalsFor(p *ccProject) *mcpApprovals {
	a := newApprovals()
	a.merge(d.userSettings)
	a.merge(p.settings)
	a.merge(p.local)
	return a
}

// allowedServers adds the servers a settings file allows as a whole: a rule "mcp__<server>" or
// "mcp__<server>__*" under permissions.allow lets every tool of the server run without a
// question (code.claude.com/docs/en/permissions, read 2026-12-04). A rule for one tool
// ("mcp__<server>__<tool>") is not counted, and a rule with parentheses is skipped by the app.
// The bare form cannot name a server with "__" in its name; the wildcard form can. The rule
// spells the name the way the app builds tool names: "characters such as . or spaces" become
// "_". The page gives no exact set, so everything outside letters, digits, "_" and "-" is
// taken as replaced, and names are compared in that form.
func allowedServers(into map[string]bool, root *formats.Node) {
	list := root.Get("permissions").Get("allow")
	if list == nil || list.Kind != formats.Array {
		return
	}
	for _, item := range list.Items {
		rule, ok := item.Str()
		if !ok || !strings.HasPrefix(rule, "mcp__") {
			continue
		}
		if strings.ContainsAny(rule, "()") {
			continue
		}
		name := strings.TrimPrefix(rule, "mcp__")
		whole, wildcard := strings.CutSuffix(name, "__*")
		switch {
		case wildcard && whole != "" && !strings.Contains(whole, "*"):
			into[whole] = true
		case !wildcard && name != "" && !strings.Contains(name, "__") && !strings.Contains(name, "*"):
			into[name] = true
		}
	}
}

// ruleName is a server name as permission rules spell it.
func ruleName(name string) string {
	return strings.Map(func(c rune) rune {
		if c == '_' || c == '-' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
			return c
		}
		return '_'
	}, name)
}

// allowedIn gathers the whole-server rules that apply inside a project: the user's settings and
// the project's own two files. p may be nil (no project).
func (d *ccDiscovery) allowedIn(p *ccProject) map[string]bool {
	out := map[string]bool{}
	allowedServers(out, d.userSettings)
	if p != nil {
		allowedServers(out, p.settings)
		allowedServers(out, p.local)
	}
	return out
}

// cwdProject is the project purrmit runs in.
func (d *ccDiscovery) cwdProject() *ccProject {
	for _, p := range d.projects {
		if p.isCwd {
			return p
		}
	}
	return nil
}

// serverList reads the entries of a servers map into records with the given base fields.
// allowed holds the servers whose tools run without a question (nil: none).
func (d *ccDiscovery) serverList(servers *formats.Node, base model.Extension, state func(name string) model.State, allowed map[string]bool) {
	servers.Each(func(name string, entry *formats.Node) {
		ext, ok := ServerEntry(name, entry, HasDollarBraceRef)
		if !ok {
			return
		}
		ext.Scope, ext.Project, ext.File, ext.Parent = base.Scope, base.Project, base.File, base.Parent
		ext.AutoApprove = allowed[ruleName(name)]
		if state != nil {
			ext.State = state(name)
		}
		d.add(ext)
	})
}

// userServers reads the top-level servers of ~/.claude.json.
func (d *ccDiscovery) userServers() {
	toggled := func(name string) model.State {
		if d.cwdDisabled[name] {
			return model.StateDisabled
		}
		return model.StateEnabled
	}
	d.serverList(d.global.Get(d.serversKey), model.Extension{Scope: model.ScopeUser, File: d.globalPath}, toggled, d.allowedIn(d.cwdProject()))
}

// localServers reads projects["<path>"].mcpServers of ~/.claude.json for every listed project.
// The folder itself need not exist: the servers are in the user's own file. A server named in
// the project entry's disabledMcpServers list is switched off.
func (d *ccDiscovery) localServers() {
	for _, p := range d.projects {
		off := p.disabledServers()
		for _, entry := range p.entries {
			d.serverList(entry.Get("mcpServers"), model.Extension{Scope: model.ScopeLocal, Project: sanitize.Line(p.path), File: d.globalPath},
				func(name string) model.State {
					if off[name] {
						return model.StateDisabled
					}
					return model.StateEnabled
				}, d.allowedIn(p))
		}
	}
}

// projectServers reads <project>/.mcp.json of every project that exists.
func (d *ccDiscovery) projectServers() {
	for _, p := range d.projects {
		if !p.exists {
			continue
		}
		file := filepath.Join(p.path, ".mcp.json")
		var root *formats.Node
		d.inProject(p, func() { root = d.readRoot(file) })
		if root == nil {
			continue
		}
		approvals := d.approvalsFor(p)
		d.serverList(root.Get("mcpServers"), model.Extension{Scope: model.ScopeProject, Project: sanitize.Line(p.path), File: file}, approvals.state, d.allowedIn(p))
	}
}

// managedServers reads managed-mcp.json, deployed by an organization.
func (d *ccDiscovery) managedServers() {
	paths, spec := d.ctx.Paths("mcp", "managed")
	for _, path := range paths {
		root := d.readRoot(path)
		d.serverList(root.Get(spec.ServersKey), model.Extension{Scope: model.ScopeManaged, File: path}, nil, d.allowedIn(d.cwdProject()))
	}
}
