package clients

import (
	"path/filepath"
	"strings"

	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// Plugins (plugins-reference.md, plugins/loading.md, plugins/components.md, plugins/cli-reference.md,
// settings-reference.md "enabledPlugins", mcp.md "Plugin-provided MCP servers"; read 2026-12-04):
//   - an install is recorded in <plugins root>/installed_plugins.json, with its scope, installPath,
//     version and (for project and local scope) projectPath; the plugins root is ~/.claude/plugins
//     unless CLAUDE_CODE_PLUGIN_CACHE_DIR is set, and moves with CLAUDE_CONFIG_DIR;
//   - the plugin id is "name@marketplace"; enabledPlugins in any settings file maps the id to a
//     boolean; project settings win over user settings, local over project;
//   - the plugin folder (installPath) holds .claude-plugin/plugin.json (optional), skills/<name>/SKILL.md,
//     hooks/hooks.json ({"hooks": {...}}), .mcp.json ({"mcpServers": {...}});
//   - plugin.json can add skills (path or paths, "." is the plugin root), hooks (path, inline
//     event map, or an array of both) and mcpServers (.json path, inline map, bundle, or an array);
//     every path starts with "./" and stays inside the plugin folder;
//   - a later declaration of a server name replaces an earlier one.
//
// The docs do not show the layout of installed_plugins.json itself. Public issue reports of the app
// show {"version": 2, "plugins": {"<id>": [ {"scope", "installPath", "version", "projectPath"...} ]}}
// (github.com/anthropics/claude-code issues 110633 and 111282, read 2026-12-04); the reader also
// accepts a single object instead of the array and a file without the "plugins" wrapper. What the
// catalog entry of the plugin declares stands in "entryDeclarations" of the record, and nowhere in the
// folder of the plugin (seen with version 2.1.358).

// pluginInstall is one install record of installed_plugins.json.
type pluginInstall struct {
	ID          string
	Scope       string
	InstallPath string
	ProjectPath string
	Version     string
	// Entry is what the catalog entry adds to the manifest.
	Entry *formats.Node
}

// installRecords reads installed_plugins.json in file order. Records the reader cannot make sense
// of are skipped, never a reason to fail.
func installRecords(root *formats.Node) []pluginInstall {
	container := root.Get("plugins")
	if container == nil {
		container = root
	}
	var out []pluginInstall
	container.Each(func(id string, v *formats.Node) {
		var records []*formats.Node
		switch v.Kind {
		case formats.Array:
			records = v.Items
		case formats.Object:
			records = []*formats.Node{v}
		}
		for _, r := range records {
			if r.Kind != formats.Object || len(out) >= maxClaudePlugins {
				continue
			}
			in := pluginInstall{ID: id}
			in.Scope, _ = r.Get("scope").Str()
			in.InstallPath, _ = r.Get("installPath").Str()
			in.ProjectPath, _ = r.Get("projectPath").Str()
			in.Version, _ = r.Get("version").Str()
			in.Entry = r.Get("entryDeclarations")
			out = append(out, in)
		}
	})
	return out
}

// pluginName is the name part of a plugin id.
func pluginName(id string) string {
	if i := strings.LastIndexByte(id, '@'); i > 0 {
		return id[:i]
	}
	return id
}

// pluginPath resolves a path written in plugin.json against the plugin folder (PluginRel).
func pluginPath(root, rel string) (string, bool) {
	r, ok := PluginRel(rel)
	if !ok {
		return "", false
	}
	if r == "" {
		return root, true
	}
	return filepath.Join(root, filepath.FromSlash(r)), true
}

// pathList reads a manifest value that is one string or an array of strings.
func pathList(n *formats.Node) []string {
	if s, ok := n.Str(); ok {
		return []string{s}
	}
	if n != nil && n.Kind == formats.Array {
		var out []string
		for _, it := range n.Items {
			if s, ok := it.Str(); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// mcpServerMap finds the server map of an MCP file: the "mcpServers" object, or, for a file that
// is the map itself, the root.
func mcpServerMap(root *formats.Node) *formats.Node {
	if m := root.Get("mcpServers"); m != nil && m.Kind == formats.Object {
		return m
	}
	if root != nil && root.Kind == formats.Object {
		return root
	}
	return nil
}

// ccPlugin is an install being read.
type ccPlugin struct {
	ext      model.Extension
	id       string // the ID of the plugin record, the Parent of its children
	enabled  bool
	root     string
	manifest *formats.Node
	// project is the project whose settings decide about the plugin (nil: only the user's).
	project *ccProject
}

// plugins reads every install record and the parts each plugin brings.
func (d *ccDiscovery) plugins() {
	paths, _ := d.ctx.Paths("plugins", "user")
	for _, path := range paths {
		root := d.readRoot(path)
		if root == nil {
			continue
		}
		for _, in := range installRecords(root) {
			d.plugin(in, path)
		}
	}
}

func (d *ccDiscovery) plugin(in pluginInstall, recordsFile string) {
	e := d.ctx.Env
	file := recordsFile
	p := &ccPlugin{}
	if isAbsPath(in.InstallPath) {
		p.root = cleanPath(e.HostPath(in.InstallPath))
		file = p.root
	}
	ext := model.Extension{
		Kind:   model.KindPlugin,
		Name:   sanitize.Line(pluginName(in.ID)),
		AppKey: sanitize.Line(in.ID),
		File:   file,
	}
	switch in.Scope {
	case "user":
		ext.Scope = model.ScopeUser
	case "project":
		ext.Scope = model.ScopeProject
	case "local":
		ext.Scope = model.ScopeLocal
	case "managed":
		ext.Scope = model.ScopeManaged
	}
	var project *ccProject
	if in.ProjectPath != "" && isAbsPath(in.ProjectPath) {
		projectPath := cleanPath(e.HostPath(in.ProjectPath))
		ext.Project = sanitize.Line(projectPath)
		key := pathKey(e.OS, projectPath)
		for _, q := range d.projects {
			if q.key == key {
				project = q
			}
		}
	} else if ext.Scope == model.ScopeUser {
		for _, q := range d.projects {
			if q.isCwd {
				project = q
			}
		}
	}
	p.project = project
	p.enabled = d.pluginEnabled(in.ID, project)

	if p.root != "" {
		manifestPath := filepath.Join(p.root, ".claude-plugin", "plugin.json")
		if doc := d.ctx.readPluginDoc(manifestPath, ext.Name); doc != nil {
			p.manifest = doc.Root
			ext.Description = descriptionOf(doc.Root)
			if n := doc.Root.Get("defaultEnabled"); n != nil && n.Kind == formats.Bool && !n.Bool && !d.pluginListed(in.ID, project) {
				p.enabled = false
			}
		}
		p.manifest = PluginWithEntry(p.manifest, in.Entry)
		ext.Declares = DeclaresOf(p.manifest)
	}
	if !p.enabled {
		ext.State = model.StateDisabled
	}
	if ext.Scope == model.ScopeUser {
		ext.ProjectSwitches = d.projectSwitches(in.ID)
	}
	p.ext = ext
	d.add(ext)
	p.id = d.ctx.res.Extensions[len(d.ctx.res.Extensions)-1].ID
	if p.root == "" {
		return
	}
	p.skills(d)
	p.hooks(d)
	p.servers(d)
}

func descriptionOf(manifest *formats.Node) string {
	s, _ := manifest.Get("description").Str()
	return sanitize.Line(s)
}

// settingsChain lists the settings files that decide a plugin's switch, lowest precedence first.
func (d *ccDiscovery) settingsChain(project *ccProject) []*formats.Node {
	chain := []*formats.Node{d.userSettings}
	if project != nil {
		chain = append(chain, project.settings, project.local)
	}
	return chain
}

// pluginListed reports whether any settings file in the chain has an enabledPlugins entry for id.
func (d *ccDiscovery) pluginListed(id string, project *ccProject) bool {
	for _, root := range d.settingsChain(project) {
		if root.Path("enabledPlugins", id) != nil {
			return true
		}
	}
	return false
}

// projectSwitches lists the known projects, other than the folder purrmit runs in, whose own
// settings switch the plugin id: the last of the project's settings.json and settings.local.json
// that lists it decides there, whatever the user's settings say.
func (d *ccDiscovery) projectSwitches(id string) []model.ProjectSwitch {
	var out []model.ProjectSwitch
	for _, q := range d.projects {
		if q.isCwd || !q.exists || q.ownConfig {
			continue
		}
		listed, on := false, false
		for _, root := range []*formats.Node{q.settings, q.local} {
			if n := root.Path("enabledPlugins", id); n != nil && n.Kind == formats.Bool {
				listed, on = true, n.Bool
			}
		}
		if listed {
			out = append(out, model.ProjectSwitch{Project: sanitize.Line(q.path), On: on})
		}
	}
	return out
}

// pluginEnabled merges the enabledPlugins entry of id over the settings chain. A plugin nobody
// mentions counts as enabled unless its manifest says defaultEnabled: false (decided by the caller).
func (d *ccDiscovery) pluginEnabled(id string, project *ccProject) bool {
	enabled := true
	for _, root := range d.settingsChain(project) {
		if n := root.Path("enabledPlugins", id); n != nil && n.Kind == formats.Bool {
			enabled = n.Bool
		}
	}
	return enabled
}

// child fills the fields every record brought by a plugin shares.
func (p *ccPlugin) child(ext *model.Extension) {
	ext.Scope = model.ScopePlugin
	ext.Parent = p.id
	ext.Project = p.ext.Project
	if !p.enabled {
		ext.State = model.StateDisabled
	}
}

// skillDirs lists the folders to read skills from, in order: the default skills/ folder, then
// every folder plugin.json names.
func (p *ccPlugin) skillDirs() []string {
	var dirs []string
	for _, rel := range PluginSkillDirs(p.manifest) {
		dirs = append(dirs, p.abs(rel))
	}
	return dirs
}

// abs is the path of a file of the plugin given relative to its root.
func (p *ccPlugin) abs(rel string) string {
	if rel == "" {
		return p.root
	}
	return filepath.Join(p.root, filepath.FromSlash(rel))
}

// read reads a JSON file of the plugin given relative to its root.
func (p *ccPlugin) read(d *ccDiscovery) func(rel string) *formats.Node {
	return func(rel string) *formats.Node {
		if doc := d.ctx.readPluginDoc(p.abs(rel), p.ext.Name); doc != nil {
			return doc.Root
		}
		return nil
	}
}

// inside reports whether a path of the plugin, relative to its root, stays in the plugin once its
// links (and junctions) are resolved. A path that does not exist resolves to itself.
func (p *ccPlugin) inside(d *ccDiscovery, rel string) bool {
	return pluginInside(d.ctx.Env, p.root, p.abs(rel))
}

// readInside reads a hook file of the plugin that stays inside it (PluginFile).
func (p *ccPlugin) readInside(d *ccDiscovery) PluginFile {
	return func(rel string) (*formats.Node, FileState) { return d.ctx.pluginHookFile(p.root, p.abs(rel)) }
}

func (p *ccPlugin) skills(d *ccDiscovery) {
	ctx := d.ctx
	seen := map[string]bool{}
	read := func(dir string) {
		start := len(ctx.res.Extensions)
		if data, err := ctx.Env.ReadFile(filepath.Join(dir, SkillFile)); err == nil {
			// The folder is itself one skill.
			meta, _, _ := ParseSkill(data)
			name := meta.Name
			if name == "" {
				name = sanitize.Line(filepath.Base(dir))
			}
			ctx.Add(model.Extension{Kind: model.KindSkill, Name: name, Scope: model.ScopePlugin, File: dir, Description: meta.Description})
			ctx.look(filepath.Join(dir, SkillFile), LookFound)
		} else {
			ctx.ReadSkills(dir, model.ScopePlugin, "")
		}
		kept := ctx.res.Extensions[:start]
		for _, ext := range ctx.res.Extensions[start:] {
			if seen[ext.File] {
				continue
			}
			seen[ext.File] = true
			p.child(&ext)
			d.fixID(&ext)
			kept = append(kept, ext)
		}
		ctx.res.Extensions = kept
	}
	for _, dir := range p.skillDirs() {
		read(dir)
	}
	// A SKILL.md at the plugin root is one skill when there is no skills/ folder and no "skills" key.
	if p.manifest.Get("skills") == nil && !ctx.Env.Exists(filepath.Join(p.root, "skills")) {
		if _, err := ctx.Env.ReadFile(filepath.Join(p.root, SkillFile)); err == nil && !seen[p.root] {
			read(p.root)
		}
	}
}

// hooks reads hooks/hooks.json and what plugin.json declares: files and modules of the plugin
// itself only, a link that leads out of the plugin is not followed.
func (p *ccPlugin) hooks(d *ccDiscovery) {
	decl := ReadPluginHooks(p.manifest, p.readInside(d), func(rel string) bool { return p.inside(d, rel) })
	if decl.Unread {
		d.ctx.hooksNotRead(p.id)
	}
	for _, rel := range decl.Shapeless {
		d.ctx.relook(p.abs(rel), LookUnreadable)
	}
	for _, src := range decl.Sources {
		base := model.Extension{File: p.abs(src.Rel), State: d.hookState(p.project)}
		p.child(&base)
		for _, ext := range hookRecords(src.Node, base, false) {
			d.add(ext)
		}
	}
	for _, rel := range decl.Modules {
		base := model.Extension{File: p.abs(rel), State: d.hookState(p.project)}
		p.child(&base)
		d.add(ModuleRecord(rel, base))
	}
}

// servers reads .mcp.json and what plugin.json declares; a later declaration of a name replaces
// the earlier one.
func (p *ccPlugin) servers(d *ccDiscovery) {
	decls := PluginServerDecls(p.manifest, p.read(d))
	allowed := d.allowedIn(p.project)
	for _, decl := range decls {
		ext, ok := ServerEntry(decl.Name, decl.Entry, HasDollarBraceRef)
		if !ok {
			continue
		}
		ext.File = p.abs(decl.Rel)
		// Permission rules name a plugin server "plugin_<plugin>_<server>".
		ext.AutoApprove = allowed["plugin_"+ruleName(p.ext.Name)+"_"+ruleName(decl.Name)]
		p.child(&ext)
		// The app's own toggle list names a plugin server "plugin:<plugin>:<server>".
		if d.cwdDisabled["plugin:"+p.ext.Name+":"+decl.Name] {
			ext.State = model.StateDisabled
		}
		d.add(ext)
	}
}

// skills reads the user's skills and the skills of every project.
func (d *ccDiscovery) skills() {
	d.ctx.ReadSkills(filepath.Join(d.configDir, "skills"), model.ScopeUser, "")
	for _, p := range d.projects {
		if p.exists && !p.ownConfig {
			d.inProject(p, func() {
				d.ctx.ReadSkills(filepath.Join(p.path, ".claude", "skills"), model.ScopeProject, sanitize.Line(p.path))
			})
		}
	}
}
