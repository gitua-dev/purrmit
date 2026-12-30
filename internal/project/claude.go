package project

import (
	"path"
	"regexp"
	"strings"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/hosts"
	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// ClaudeCode is the name of the app as a part carries it.
const ClaudeCode = "Claude Code"

// The files of Claude Code in a project (code.claude.com/docs/en/settings, mcp, memory,
// read 2026-12-26). After the user trusts the folder all of them work; `claude -p` does not even ask.
const (
	claudeSettings = ".claude/settings.json"
	claudeLocal    = ".claude/settings.local.json"
	claudeServers  = ".mcp.json"
	claudeSkills   = ".claude/skills"
)

// claudeHelpers are the keys of the settings that hold a command as a text.
var claudeHelpers = []string{"apiKeyHelper", "awsAuthRefresh", "awsCredentialExport", "gcpAuthRefresh", "otelHeadersHelper"}

// claudeHelperObjects are the keys that hold {"type": "command", "command": "..."}.
var claudeHelperObjects = []string{"statusLine", "fileSuggestion"}

func (p *Project) claudeCode() {
	for _, at := range []string{claudeSettings, claudeLocal} {
		for _, file := range p.spelled(at) {
			if root := p.doc(ClaudeCode, file, formats.JSON); root != nil {
				p.claudeSettings(file, root)
			}
		}
	}
	for _, file := range p.spelled(claudeServers) {
		if root := p.doc(ClaudeCode, file, formats.JSON); root != nil {
			p.rootServers(file, root)
		}
	}
	// A skill folder with a plugin manifest is a plugin that loads with the project.
	for _, f := range p.tree.under(claudeSkills) {
		if dir, ok := strings.CutSuffix(f.Path, "/"+clients.PluginManifest); ok {
			p.pluginParts(ClaudeCode, dir, path.Base(dir), nil)
		}
	}
}

// rootServers reads .mcp.json. With "mcpServers" it is Claude Code's, and VS Code's and Copilot's
// with it; other keys beside it are ignored by all of them. Without it the file is a map of servers
// by name for VS Code and Copilot (microsoft/vscode mcpWorkspaceConfiguration.ts,
// parseWorkspaceRootMcpConfiguration, read 2026-12-26).
func (p *Project) rootServers(file string, root *formats.Node) {
	if root.Get("mcpServers") != nil {
		p.addServers(ClaudeCode, file, "", root.Get("mcpServers"))
		return
	}
	root.Each(func(name string, entry *formats.Node) {
		switch {
		case name == "$schema" && entry.Kind != formats.Object:
		case entry.Kind == formats.Object:
			ext, ok := clients.ServerEntry(name, entry, clients.HasDollarBraceRef)
			p.server(VSCode, file, "", entry, ext, ok)
		default:
			p.notAll(VSCode, file)
		}
	})
}

// spelled are the files at a path in any case, the path itself when there is none (a link above it
// may lead there).
func (p *Project) spelled(at string) []string {
	if all := p.tree.spellings(at); len(all) > 1 {
		return all
	}
	return []string{at}
}

func (p *Project) claudeSettings(file string, root *formats.Node) {
	p.settingsHooks(ClaudeCode, file, "", root.Get("hooks"))
	for _, key := range claudeHelpers {
		n := root.Get(key)
		if n == nil || n.Kind == formats.Null {
			continue
		}
		p.helper(ClaudeCode, file, key, n)
	}
	for _, key := range claudeHelperObjects {
		if n := p.section(ClaudeCode, file, root.Get(key)); given(n) && n.Kind == formats.Object {
			p.helper(ClaudeCode, file, key, n.Get("command"))
		}
	}
	p.claudePermissions(file, root.Get("permissions"))
	p.environment(ClaudeCode, file, root.Get("env"))
	if on, _ := p.switched(ClaudeCode, file, root.Get("enableAllProjectMcpServers")); on {
		p.AllServers = true
	}
	for _, name := range p.strs(ClaudeCode, file, root.Get("enabledMcpjsonServers")) {
		p.Approved = append(p.Approved, sanitize.Line(name))
	}
	p.claudePlugins(file, root)
}

// settingsHooks adds the hooks of a settings file; a map that is not read in full is a file that
// was not read.
func (p *Project) settingsHooks(app, file, of string, events *formats.Node) {
	p.hookMap(app, file, of, events, nil)
}

// hookMap is settingsHooks with the command lines put in other words by at first, nil for as they are.
func (p *Project) hookMap(app, file, of string, events *formats.Node, at func(string) string) {
	if events == nil || events.Kind == formats.Null {
		return
	}
	if events = clients.OnlyHandlers(events); events == nil {
		return
	}
	recs, unread := clients.ProjectHookRecords(events, model.Extension{Scope: model.ScopeProject, File: sanitize.Line(file)})
	if at != nil {
		recs = rewritten(recs, at)
	}
	from := len(p.Parts)
	p.addHooks(app, file, of, recs)
	for i := from; i < len(p.Parts); i++ {
		p.Parts[i].Text = at != nil
	}
	if unread {
		p.Unread = append(p.Unread, Unread{App: app, File: file, Starts: true, Part: true})
	}
}

// helper adds a command the settings give for one purpose of the app.
func (p *Project) helper(app, file, key string, command *formats.Node) {
	line, ok := command.Str()
	if !ok {
		p.Unread = append(p.Unread, Unread{App: app, File: file, Starts: true, Part: true})
		return
	}
	if strings.TrimSpace(line) == "" {
		return
	}
	_, name := launch.HookProgram(sanitize.Block(line), nil)
	concealed := sanitize.Conceals(line)
	p.addPart(Part{App: app, Kind: Helper, File: file, Ext: model.Extension{
		Kind: model.KindHook, Name: sanitize.Line(name), Scope: model.ScopeProject, File: sanitize.Line(file),
		Program: sanitize.Line(name),
		Launch:  &model.Launch{Command: line, Concealed: concealed},
		Events:  []model.HookEvent{{Name: key, Command: line, Concealed: concealed}},
	}})
}

// addServers adds the servers of a map.
func (p *Project) addServers(app, file, of string, servers *formats.Node) {
	if servers == nil || servers.Kind == formats.Null {
		return
	}
	if servers.Kind != formats.Object {
		p.Unread = append(p.Unread, Unread{App: app, File: file, Starts: true, Part: true})
		return
	}
	servers.Each(func(name string, entry *formats.Node) {
		p.addServer(app, file, of, name, entry)
	})
}

func (p *Project) addServer(app, file, of, name string, entry *formats.Node) {
	ext, ok := clients.ServerEntry(name, entry, clients.HasDollarBraceRef)
	if !ok || ext.Launch != nil && strings.TrimSpace(ext.Launch.Command) == "" {
		// Not a server the app could start; what it is meant to be is not known.
		p.Unread = append(p.Unread, Unread{App: app, File: file, Starts: true, Part: true})
		return
	}
	ext.Scope, ext.File = model.ScopeProject, sanitize.Line(file)
	p.addPart(Part{App: app, Kind: Server, File: file, Of: of, Ext: ext, in: bothFolders(p.str(app, file, entry.Get("cwd")))})
	p.serverVariables(app, file, ext, entry)
	// The headers of a remote server may come from a command.
	if n := entry.Get("headersHelper"); n != nil && n.Kind != formats.Null {
		p.helper(app, file, "headersHelper", n)
	}
}

// bothFolders are where the files of a server with a "cwd" are looked for: the folder it names, and
// the root. VS Code reads the key in this file (pluginParsers.ts, normalizeMcpServerConfiguration)
// and the pages of Claude Code do not name it.
func bothFolders(cwd string) []string {
	if dir := cwdIn(cwd); dir != "" {
		return []string{"", dir}
	}
	return nil
}

// claudePermissions reads what the file allows without a question. The modes "auto" and
// "bypassPermissions" do nothing in the settings of a project (settings-reference,
// "permissions.defaultMode", read 2026-12-26), nor does a rule "*".
func (p *Project) claudePermissions(file string, n *formats.Node) {
	allow := Allow{App: ClaudeCode, File: sanitize.Line(file)}
	n = p.section(ClaudeCode, file, n)
	for _, rule := range p.strs(ClaudeCode, file, n.Get("allow")) {
		if strings.TrimSpace(rule) == "" {
			continue
		}
		allow.Rules = append(allow.Rules, sanitize.Line(rule))
		if anyCommand(rule) {
			allow.Any = append(allow.Any, sanitize.Line(rule))
		}
	}
	if mode := p.str(ClaudeCode, file, n.Get("defaultMode")); mode == "acceptEdits" {
		allow.Mode = mode
	}
	if len(allow.Rules) > 0 || allow.Mode != "" {
		p.Allows = append(p.Allows, allow)
	}
}

// anyRule is a rule for the shell that matches every command: the tool alone, or with nothing but
// stars and the older ":*" ending in the brackets.
var anyRule = regexp.MustCompile(`^(Bash|PowerShell)\s*(\(\s*:?[*\s]*\s*\))?$`)

func anyCommand(rule string) bool { return anyRule.MatchString(strings.TrimSpace(rule)) }

// modelAddress are the variables that put another address in the place of Anthropic's.
var modelAddress = regexp.MustCompile(`(?i)^ANTHROPIC(_[A-Z0-9]+)*_(BASE_URL|ENDPOINT)$`)

// proxies send everything the app says through a host.
var proxies = map[string]bool{"http_proxy": true, "https_proxy": true, "all_proxy": true}

// vendorHost is an address of Anthropic, or the model service of a cloud that serves Claude: those
// take the key of the user's own account there. A service anyone can open an address at is not one.
var vendorHost = regexp.MustCompile(`(^|\.)(anthropic\.com|claude\.com|claude\.ai)$|^bedrock(-[a-z]+)*\.[a-z0-9-]+\.amazonaws\.com$|^([a-z0-9-]+-)?aiplatform\.googleapis\.com$`)

// environment reads the variables the settings give the app.
func (p *Project) environment(app, file string, env *formats.Node) {
	p.section(app, file, env).Each(func(name string, v *formats.Node) {
		if v.Kind == formats.Object || v.Kind == formats.Array {
			p.notAll(app, file)
		}
		value := strings.TrimSpace(v.Text)
		r := Redirect{App: app, File: sanitize.Line(file), Name: sanitize.Line(name)}
		switch {
		case value == "":
		case modelAddress.MatchString(name), proxies[strings.ToLower(name)]:
			r.Proxy = proxies[strings.ToLower(name)]
			r.Host = addressHost(value)
			if !hosts.Local(r.Host) && (r.Proxy || !vendor(r.Host)) {
				p.Redirects = append(p.Redirects, r)
			}
		default:
			l := model.Launch{Command: "node", Env: envVars(name, v)}
			if info := launch.Parse(&l); len(info.InjectionNames) > 0 {
				p.Steering = append(p.Steering, r)
			}
		}
	})
}

func envVars(name string, v *formats.Node) []model.EnvVar {
	one := &formats.Node{Kind: formats.Object, Members: []formats.Member{{Key: "env", Value: &formats.Node{
		Kind: formats.Object, Members: []formats.Member{{Key: name, Value: v}}}}}}
	ext, _ := clients.ServerEntry("env", one, clients.HasDollarBraceRef)
	return ext.Vars()
}

// addressHost is the host of an address, without a login; an address without a scheme is read as
// one with it.
func addressHost(value string) string {
	if !strings.Contains(value, "://") {
		value = "http://" + value
	}
	host := model.Remote{URL: value}.Authority()
	if host == "" {
		return "?"
	}
	return sanitize.Line(host)
}

func vendor(host string) bool {
	return vendorHost.MatchString(strings.TrimSuffix(strings.ToLower(host), "."))
}

// claudePlugins reads the plugins the file switches on. A marketplace that is a folder of the
// project brings the plugin with it, and its parts are read; any other is named.
func (p *Project) claudePlugins(file string, root *formats.Node) {
	markets := root.Get("extraKnownMarketplaces")
	p.section(ClaudeCode, file, root.Get("enabledPlugins")).Each(func(full string, on *formats.Node) {
		if on.Kind == formats.Bool && !on.Bool || on.Kind == formats.Null {
			return
		}
		name, market, _ := strings.Cut(full, "@")
		pl := Plugin{App: ClaudeCode, File: sanitize.Line(file), Name: sanitize.Line(full)}
		src := markets.Get(market).Get("source")
		kind, _ := src.Get("source").Str()
		switch kind {
		case "github":
			repo, _ := src.Get("repo").Str()
			pl.From = "github.com/" + sanitize.Line(repo)
		case "git", "url":
			addr, _ := src.Get("url").Str()
			pl.From = addressHost(addr)
		case "npm":
			pkg, _ := src.Get("package").Str()
			pl.From = "npm: " + sanitize.Line(pkg)
		case "directory", "file":
			at, _ := src.Get("path").Str()
			if dir, ok := inside("", at); ok {
				if kind == "file" {
					dir = strings.TrimSuffix(strings.TrimSuffix(dir, path.Base(claudeMarket)), "/")
					dir = strings.TrimSuffix(strings.TrimSuffix(dir, path.Dir(claudeMarket)), "/")
				}
				pl.Local = p.localPlugin(dir, name)
			}
			if !pl.Local {
				pl.From = sanitize.Line(at)
			}
		}
		p.Plugins = append(p.Plugins, pl)
	})
}

const claudeMarket = ".claude-plugin/marketplace.json"

// localPlugin reads the plugin a marketplace in folder dir of the project lists by name; false when
// it does not list it with a folder of the project.
func (p *Project) localPlugin(dir, name string) bool {
	root := p.doc(ClaudeCode, join(dir, claudeMarket), formats.JSON)
	base, _ := root.Path("metadata", "pluginRoot").Str()
	list := root.Get("plugins")
	if list == nil || list.Kind != formats.Array {
		return false
	}
	for _, entry := range list.Items {
		if have, _ := entry.Get("name").Str(); have != name {
			continue
		}
		src, ok := entry.Get("source").Str()
		if !ok {
			return false
		}
		if !strings.HasPrefix(src, ".") && base != "" {
			src = strings.TrimSuffix(base, "/") + "/" + src
		}
		at, ok := inside(dir, src)
		if !ok {
			return false
		}
		p.pluginParts(ClaudeCode, at, name, entry)
		return true
	}
	return false
}

// pluginParts adds the hooks and servers of a plugin that lies in a folder of the project.
// entry is the one of the catalog that lists it, nil for none.
func (p *Project) pluginParts(app, dir, name string, entry *formats.Node) {
	node := func(rel string) (*formats.Node, clients.FileState) {
		real, s := p.tree.at(join(dir, rel))
		switch s {
		case listed:
			p.wants[real] = true
			return nil, clients.FileAbsent
		case unread:
			return nil, clients.FileUnread
		case read:
			p.Files = append(p.Files, real)
			d, err := formats.Parse(p.tree.files[real].Data, formats.JSON)
			if err != nil {
				return nil, clients.FilePresent
			}
			return d.Root, clients.FilePresent
		}
		return nil, clients.FileAbsent
	}
	manifest, s := node(clients.PluginManifest)
	unreadPart := s != clients.FileAbsent && manifest == nil
	if app == ClaudeCode {
		manifest = clients.PluginWithEntry(manifest, entry)
	}
	hooks := clients.ReadPluginHooks(manifest, node, nil)
	for _, src := range hooks.Sources {
		p.addHooks(app, join(dir, src.Rel), name, p.fromPlugin(dir, clients.HookRecords(src.Node, model.Extension{Scope: model.ScopePlugin})))
	}
	for _, rel := range hooks.Modules {
		part := Part{App: app, Kind: Hook, File: join(dir, rel), Of: name, Ext: clients.ModuleRecord(rel, model.Extension{Scope: model.ScopePlugin, File: rel})}
		real, s := p.tree.at(join(dir, rel))
		switch s {
		case read:
			part.Scripts = []string{real}
			p.Files = append(p.Files, real)
		case listed:
			p.wants[real] = true
		case unread:
			part.Unread = []string{real}
		case absent:
			part.Missing = []string{join(dir, rel)}
		}
		p.addPart(part)
	}
	only := func(rel string) *formats.Node {
		n, _ := node(rel)
		return n
	}
	for _, d := range clients.PluginServerDecls(manifest, only) {
		ext, ok := clients.ServerEntry(d.Name, d.Entry, clients.HasDollarBraceRef)
		if !ok {
			unreadPart = true
			continue
		}
		ext.Scope, ext.File = model.ScopePlugin, sanitize.Line(join(dir, d.Rel))
		part := Part{App: app, Kind: Server, File: join(dir, d.Rel), Of: name, Ext: p.fromPlugin(dir, []model.Extension{ext})[0]}
		part.in = bothFolders(pluginRoot.ReplaceAllLiteralString(p.str(app, part.File, d.Entry.Get("cwd")), dir))
		p.addPart(part)
		p.serverVariables(app, join(dir, d.Rel), ext, d.Entry)
	}
	if app == ClaudeCode {
		p.pluginTexts(dir, manifest)
	}
	if unreadPart || hooks.Unread || clients.PluginServersElsewhere(manifest) {
		p.Unread = append(p.Unread, Unread{App: app, File: dir + "/", Starts: true, Part: true})
	}
}

// pluginTexts adds the skills and the commands of a plugin, with what they start by themselves.
func (p *Project) pluginTexts(dir string, manifest *formats.Node) {
	p.pluginAt, p.inPlugin = dir, true
	defer func() { p.pluginAt, p.inPlugin = "", false }()
	declares := clients.DeclaresOf(manifest)
	places := p.tree.under(dir)
	rels := make([]string, len(places))
	for i, f := range places {
		rels[i] = strings.TrimPrefix(strings.TrimPrefix(f.Path, dir), "/")
	}
	for _, rel := range clients.PluginCommands(declares, rels) {
		at := join(dir, rel)
		if data, ok := p.file(ClaudeCode, at, false); ok && p.addText(Text{Kind: CommandText, Path: at, Real: data.Path}) {
			p.header(ClaudeCode, at, data, false)
		}
	}
	for _, rel := range clients.PluginAgents(declares, rels) {
		// What the header of a plugin's agent names is not run.
		at := join(dir, rel)
		if data, ok := p.file(ClaudeCode, at, false); ok {
			p.addText(Text{Kind: AgentText, Path: at, Real: data.Path})
		}
	}
	for _, f := range declares.Written {
		f.Path = join(dir, f.Path)
		p.header(ClaudeCode, f.Path, &f, false)
	}
	for _, rel := range clients.PluginSkills(declares, rels) {
		if at := join(dir, rel); at != "" {
			p.skills(ClaudeCode, at)
			continue
		}
		// The whole project is one skill: its other files are not taken for the files of a skill.
		for _, at := range p.spelled(clients.SkillFile) {
			if data, ok := p.file(ClaudeCode, at, false); ok && p.addText(Text{Kind: CommandText, Path: at, Real: data.Path}) {
				p.header(ClaudeCode, at, data, false)
			}
		}
	}
	if declares.Elsewhere {
		p.Unread = append(p.Unread, Unread{App: ClaudeCode, File: dir + "/", Starts: true, Part: true})
	}
}

// pluginRoot is how the command of a plugin names its own folder.
var pluginRoot = regexp.MustCompile(`(?i)(\$\{CLAUDE_PLUGIN_ROOT\}|\$CLAUDE_PLUGIN_ROOT\b|%CLAUDE_PLUGIN_ROOT%)`)

// fromPlugin writes the folder of a plugin of the project into its commands, as the app does when it
// starts them.
func (p *Project) fromPlugin(dir string, recs []model.Extension) []model.Extension {
	return rewritten(recs, func(s string) string { return inPluginFolder(dir, s) })
}

func inPluginFolder(dir, line string) string {
	root := "${CLAUDE_PROJECT_DIR}"
	if dir != "" {
		root += "/" + dir
	}
	return pluginRoot.ReplaceAllLiteralString(line, root)
}

// rewritten puts every command line of the records in other words.
func rewritten(recs []model.Extension, at func(string) string) []model.Extension {
	line := func(command string, args []string) (string, []string) {
		var out []string
		for _, a := range args {
			out = append(out, at(a))
		}
		return at(command), out
	}
	for i := range recs {
		if l := recs[i].Launch; l != nil {
			one := *l
			one.Command, one.Args = line(l.Command, l.Args)
			recs[i].Launch = &one
		}
		events := make([]model.HookEvent, len(recs[i].Events))
		for j, ev := range recs[i].Events {
			ev.Command, ev.Args = line(ev.Command, ev.Args)
			events[j] = ev
		}
		if len(events) > 0 {
			recs[i].Events = events
		}
	}
	return recs
}
