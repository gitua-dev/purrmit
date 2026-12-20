package clients

import (
	"sort"
	"strings"

	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// An allow rule for a whole server ("mcp__<server>" or "mcp__<server>__*" under
// permissions.allow) outlives its server: remove the server and the rule stays, and whatever is
// later added under that name runs without a question. Such a rule is listed as a record of its
// own (model.KindAllowRule) when its server is configured nowhere.
//
// False alarms are the risk here, so "nowhere" is read widely and the rule must be clearly
// about a server of the user's own:
//   - a server counts as configured when any record of the app carries its name: every scope,
//     every project the app lists, managed servers, parts of plugins, switched-off ones too;
//   - a server of a plugin is "plugin_<plugin>_<server>" in a rule; such a rule is not an orphan
//     while a plugin of that name is installed, whether or not the server was read from it;
//   - connectors of the account ("claude_ai_<name>") are configured on claude.ai, not here;
//   - servers the app and its companions bring by themselves are never in a settings file.
//
// Not covered, and then a rule reads as an orphan although its server exists: a server given
// only on the command line (--mcp-config), a server of a program built on the Agent SDK, a
// project the app does not list. The answer "I know, it is mine" settles such a rule.

// builtinRuleServers are the servers that come with the app or its companions (the IDE
// extensions, the browser extension, the desktop app), in the spelling of a rule. They are
// seen in the tool names of the apps (mcp__ide__getDiagnostics, mcp__claude-in-chrome__*,
// mcp__computer-use__*, mcp__Claude_Browser__*, mcp__remote-devices__*, mcp__claude-artifacts__*).
var builtinRuleServers = map[string]bool{
	"ide": true, "claude-in-chrome": true, "computer-use": true, "Claude_Browser": true,
	"remote-devices": true, "claude-artifacts": true,
}

// maxOrphanRules bounds the records one settings file can add.
const maxOrphanRules = 100

// orphanRules adds a record for every whole-server allow rule whose server is configured
// nowhere. It runs last: it needs every server and plugin the app has.
func (d *ccDiscovery) orphanRules() {
	known := map[string]bool{}
	var plugins []string
	byID := map[string]*model.Extension{}
	for i := range d.ctx.res.Extensions {
		byID[d.ctx.res.Extensions[i].ID] = &d.ctx.res.Extensions[i]
	}
	for i := range d.ctx.res.Extensions {
		ext := &d.ctx.res.Extensions[i]
		switch ext.Kind {
		case model.KindPlugin:
			plugins = append(plugins, ruleName(ext.Name))
		case model.KindLocalServer, model.KindRemoteServer:
			known[ruleName(ext.Name)] = true
			if p := byID[ext.Parent]; p != nil && p.Kind == model.KindPlugin {
				known["plugin_"+ruleName(p.Name)+"_"+ruleName(ext.Name)] = true
			}
		}
	}
	orphan := func(server string) bool {
		switch {
		case known[server], builtinRuleServers[server], strings.HasPrefix(server, "claude_ai_"):
			return false
		case strings.HasPrefix(server, "plugin_"):
			rest := strings.TrimPrefix(server, "plugin_")
			for _, plugin := range plugins {
				if plugin != "" && strings.HasPrefix(rest, plugin+"_") {
					return false
				}
			}
		}
		return true
	}
	add := func(root *formats.Node, base model.Extension) {
		rules := map[string]bool{}
		allowedServers(rules, root)
		names := make([]string, 0, len(rules))
		for name := range rules {
			names = append(names, name)
		}
		sort.Strings(names)
		n := 0
		for _, server := range names {
			name := sanitize.Line(server)
			if n >= maxOrphanRules || name == "" || !orphan(server) {
				continue
			}
			n++
			ext := base
			ext.Kind, ext.Name = model.KindAllowRule, name
			d.add(ext)
		}
	}
	add(d.userSettings, model.Extension{Scope: model.ScopeUser, File: d.userSettingsPath})
	for _, p := range d.projects {
		project := sanitize.Line(p.path)
		add(p.settings, model.Extension{Scope: model.ScopeProject, Project: project, File: p.settingsPath})
		add(p.local, model.Extension{Scope: model.ScopeLocal, Project: project, File: p.localPath})
	}
}
