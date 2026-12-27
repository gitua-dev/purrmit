package project

import (
	"path"
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// The files of Codex in a project (learn.chatgpt.com/docs/config-file/config-basic,
// config-advanced, config-reference, hooks, agent-configuration/subagents and rules,
// environments/local-environment, read 2026-12-26). All of .codex/ loads once the user trusts the
// project.
//
// A project's config.toml cannot change where Codex sends what it says: openai_base_url,
// chatgpt_base_url, model_provider, model_providers, notify, profile, profiles and otel are
// ignored there ("Project config files"), so they are not looked at.
const (
	codexConfig       = ".codex/config.toml"
	codexHooksFile    = ".codex/hooks.json"
	codexAgents       = ".codex/agents"
	codexRules        = ".codex/rules"
	codexEnvironments = ".codex/environments"
	codexFullAccess   = "danger-full-access"
)

func (p *Project) codex() {
	for _, file := range p.spelled(codexConfig) {
		if root := p.doc(Codex, file, formats.TOML); root != nil {
			p.codexSettings(file, root)
		}
	}
	for _, file := range p.spelled(codexHooksFile) {
		if root := p.doc(Codex, file, formats.JSON); root != nil {
			p.codexHooks(file, root.Get("hooks"))
			p.strayHooks(Codex, file, root)
		}
	}
	// The setup scripts of a local environment run by themselves when the app makes a new worktree.
	// The page names the folder, not the files or their keys: the shape is the one projects have
	// (tests/fixtures/projects/storybook). A "cleanup" table is not on the page; where there is
	// one, its script is read the same way.
	for _, file := range p.direct(Codex, codexEnvironments, ".toml") {
		if root := p.doc(Codex, file, formats.TOML); root != nil {
			p.codexEnvironment(file, root.Get("setup"), "WorktreeCreate")
			p.codexEnvironment(file, root.Get("cleanup"), "WorktreeRemove")
		}
	}
	for _, file := range p.direct(Codex, codexAgents, ".toml") {
		p.addValues(Codex, file, AgentText, formats.TOML)
	}
	// Command rules are a language of their own: they are named, not read.
	for _, file := range p.direct(Codex, codexRules, ".rules") {
		p.known(Codex, file, false)
	}
}

func (p *Project) codexSettings(file string, root *formats.Node) {
	p.servers(Codex, file, "", root.Get("mcp_servers"), clients.CodexServer, func(name string, entry *formats.Node) bool {
		p.switched(Codex, file, entry.Get("enabled"))
		if off(name, entry) {
			return true
		}
		p.codexGrants(file, name, entry, false)
		return false
	})
	// What a plugin's servers may do without a question the project can say as well
	// (codex-rs/config/src/types.rs, PluginMcpServerConfig).
	root.Get("plugins").Each(func(_ string, plugin *formats.Node) {
		if off("", plugin) {
			return
		}
		p.section(Codex, file, plugin.Get("mcp_servers")).Each(func(name string, entry *formats.Node) {
			if !off(name, entry) {
				p.codexGrants(file, name, entry, true)
			}
		})
	})
	p.codexHooks(file, root.Get("hooks"))
	for _, key := range []string{"shell_environment_policy", "permissions", "plugins", "marketplaces", "apps"} {
		p.section(Codex, file, root.Get(key))
	}
	p.codexAllows(file, root)
	// The variables every command of the agent gets.
	p.steering(Codex, file, root.Path("shell_environment_policy", "set"))

	for _, key := range []string{"developer_instructions", "instructions", "compact_prompt"} {
		p.addSaid(Codex, file, Instructions, p.str(Codex, file, root.Get(key)))
	}
	// A file that takes the place of the built-in instructions, named from the folder of this one.
	for _, key := range []string{"model_instructions_file", "experimental_instructions_file"} {
		// A path that leaves the project names a file of the user's.
		name := p.str(Codex, file, root.Get(key))
		if to, ok := inside(path.Dir(file), name); ok && to != "" {
			p.instructions(Codex, to, 0, map[string]bool{})
		}
	}
	for _, name := range p.strs(Codex, file, root.Get("project_doc_fallback_filenames")) {
		if to, ok := inside("", name); ok && to != "" {
			p.instructions(Codex, to, 0, map[string]bool{})
		}
	}
	p.codexPlugins(file, root)
}

// codexAllows reads what the file lets Codex do without a question: full access to the computer
// leaves nothing to ask about.
func (p *Project) codexAllows(file string, root *formats.Node) {
	a := Allow{App: Codex, File: file}
	if p.str(Codex, file, root.Get("sandbox_mode")) == codexFullAccess {
		a.Any = append(a.Any, `sandbox_mode = "`+codexFullAccess+`"`)
	}
	if name := p.str(Codex, file, root.Get("default_permissions")); name != "" {
		full := ":" + codexFullAccess
		if base, _ := root.Path("permissions", name, "extends").Str(); name == full || base == full {
			a.Any = append(a.Any, sanitize.Line(`default_permissions = "`+name+`"`))
		}
	}
	a.Rules = slices.Clone(a.Any)
	a.Rules = append(a.Rules, p.connectorRules(file, root.Get("apps"))...)
	// A table is the form that names what is asked about one by one, not "never".
	if policy, _ := root.Get("approval_policy").Str(); policy == ModeNever && len(a.Any) == 0 {
		a.Mode = ModeNever
	}
	p.allow(a)
}

// approve is the mode of approval that asks nothing (codex-rs/config/src/mcp_types.rs,
// AppToolApproval).
const approve = "approve"

// codexGrants notes what a server of the file, or of a plugin, may run without a question: all its
// tools (a server of the file says it in its record), or the ones named one by one.
func (p *Project) codexGrants(file, name string, entry *formats.Node, plugin bool) {
	all := p.str(Codex, file, entry.Get("default_tools_approval_mode")) == approve
	var tools []string
	p.section(Codex, file, entry.Get("tools")).Each(func(tool string, one *formats.Node) {
		if p.str(Codex, file, one.Get("approval_mode")) == approve {
			tools = append(tools, tool)
		}
	})
	switch {
	case all && plugin:
		p.grant(Grant{App: Codex, File: file, Server: name})
	case !all && len(tools) > 0:
		p.grant(Grant{App: Codex, File: file, Server: name, Tools: tools})
	}
}

// connectorRules are the lines of the "apps" table that let a connector's tools run without a
// question ("apps.<id>.default_tools_approval_mode" and "apps.<id>.tools.<tool>.approval_mode" of
// the configuration reference).
func (p *Project) connectorRules(file string, apps *formats.Node) (rules []string) {
	rule := func(key string, mode *formats.Node) {
		if p.str(Codex, file, mode) == approve {
			rules = append(rules, sanitize.Line(key+` = "`+approve+`"`))
		}
	}
	apps.Each(func(id string, app *formats.Node) {
		rule("apps."+id+".default_tools_approval_mode", app.Get("default_tools_approval_mode"))
		app.Get("tools").Each(func(tool string, one *formats.Node) {
			rule("apps."+id+".tools."+tool+".approval_mode", one.Get("approval_mode"))
		})
	})
	return rules
}

// codexHooks reads a hook map of Codex. It runs command and tool handlers; a handler may give a
// command of its own for Windows. The state a user keeps about hooks is not read from a project.
func (p *Project) codexHooks(file string, events *formats.Node) {
	p.hooksOf(Codex, file, "", events, hookShape{
		skip: []string{"state", "managed_dir", "windows_managed_dir"},
		handler: func(h *formats.Node) ([]*formats.Node, bool) {
			switch typ, _ := h.Get("type").Str(); {
			case clients.CodexSkips(typ):
				return nil, true
			case typ == "command":
				return p.commandHandlers(file, h, "command", "commandWindows", "command_windows")
			}
			return []*formats.Node{h}, true
		},
	})
}

// codexEnvironment reads the script of a step of a local environment, the general one and the ones
// for one system.
func (p *Project) codexEnvironment(file string, step *formats.Node, event string) {
	if step == nil {
		return
	}
	if step.Kind != formats.Object {
		p.notAll(Codex, file)
		return
	}
	step.Each(func(key string, v *formats.Node) {
		switch {
		case key == "script":
			p.command(Codex, file, event, v)
		case v.Kind == formats.Object && v.Get("script") != nil:
			p.command(Codex, file, event, v.Get("script"))
		default:
			p.notAll(Codex, file)
		}
	})
}

// codexPlugins names the plugins the file switches on.
func (p *Project) codexPlugins(file string, root *formats.Node) {
	root.Get("plugins").Each(func(full string, entry *formats.Node) {
		if entry.Kind != formats.Object {
			p.notAll(Codex, file)
			return
		}
		// Without "enabled" the file switches nothing on: the plugin stays as the user installed it
		// (codex-rs/config/src/types.rs, PluginConfig). "_default" is no plugin.
		if on, _ := p.switched(Codex, file, entry.Get("enabled")); full == "_default" || !on {
			return
		}
		_, market, _ := strings.Cut(full, "@")
		from, _ := root.Path("marketplaces", market, "source").Str()
		p.Plugins = append(p.Plugins, Plugin{App: Codex, File: sanitize.Line(file), Name: sanitize.Line(full), From: sanitize.Line(from), On: true})
	})
}

// strayHooks notes a hook file whose events stand where the app does not look for them.
func (p *Project) strayHooks(app, file string, root *formats.Node) {
	if root.Get("hooks") != nil {
		return
	}
	root.Each(func(_ string, v *formats.Node) {
		if v.Kind == formats.Array || v.Kind == formats.Object {
			p.notAll(app, file)
		}
	})
}
