package clients

import (
	"path/filepath"
	"strings"

	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
)

// Claude Code (the CLI). Everything below comes from the public documentation of
// code.claude.com/docs/en, read 2026-12-04, plus the public issue tracker of the app for the one
// shape the documentation leaves out (installed_plugins.json, see claudecode_plugins.go).
//
// MCP servers (mcp.md, managed-mcp.md):
//   - user and local scope live in ~/.claude.json; local scope is projects["<abs path>"].mcpServers;
//     project scope is <project>/.mcp.json ({"mcpServers": {...}});
//   - with CLAUDE_CONFIG_DIR set, ~/.claude and ~/.claude.json move under that directory;
//   - an entry without "type" is stdio; "http", "sse", "ws" and "streamable-http" are remote;
//   - ${VAR} and ${VAR:-default} are expanded in command, args, env, url and headers;
//   - the /mcp toggle records "disabledMcpServers" per project in ~/.claude.json;
//   - a .mcp.json server runs only once approved: enabledMcpjsonServers, disabledMcpjsonServers
//     and enableAllProjectMcpServers in settings files, rejection wins;
//   - managed-mcp.json has the shape of .mcp.json and lives in /Library/Application
//     Support/ClaudeCode/, /etc/claude-code/ or C:\Program Files\ClaudeCode\.
//
// Skills (skills.md): ~/.claude/skills/<name>/SKILL.md and <project>/.claude/skills/<name>/SKILL.md.
//
// Settings (settings.md): ~/.claude/settings.json, <project>/.claude/settings.json and
// <project>/.claude/settings.local.json; hooks and enabledPlugins live there.
//
// Plugins and hooks: claudecode_plugins.go and claudecode_hooks.go.
//
// Assumed until a real sample confirms it (the docs show the key only for local scope, as
// projects["<path>"].mcpServers): user-scope servers sit under the top-level "mcpServers" key,
// and the per-project toggle list sits in projects["<path>"].disabledMcpServers.
func claudeCode() Client {
	return Client{Spec: loadSpec("claude-code"), Discover: discoverClaudeCode}
}

// Limits against a hostile or runaway file.
const (
	maxClaudeProjects = 2000
	maxClaudePlugins  = 1000
	maxHooksPerFile   = 5000
)

// ccDiscovery is one run of the Claude Code reader.
type ccDiscovery struct {
	ctx *Context
	// configDir is ~/.claude, or $CLAUDE_CONFIG_DIR.
	configDir string
	// globalPath and global are ~/.claude.json (global is nil when missing or broken).
	globalPath string
	global     *formats.Node
	serversKey string
	// userSettingsPath and userSettings are the user's settings.json.
	userSettingsPath string
	userSettings     *formats.Node
	projects         []*ccProject
	// cwdDisabled is the toggle list (disabledMcpServers) of the project purrmit runs in.
	cwdDisabled map[string]bool
}

func discoverClaudeCode(ctx *Context) {
	d := &ccDiscovery{ctx: ctx}
	d.load()
	d.userServers()
	d.localServers()
	d.projectServers()
	d.managedServers()
	d.skills()
	d.syncedSkills()
	d.settingsHooks()
	d.plugins()
	d.syncedPlugins()
	d.orphanRules()
}

// load reads the global files once and decides which projects are looked at.
func (d *ccDiscovery) load() {
	ctx := d.ctx
	d.configDir, _ = ctx.Env.Expand("{env:CLAUDE_CONFIG_DIR} || {home}/.claude")
	paths, spec := ctx.Paths("mcp", "user")
	d.serversKey = spec.ServersKey
	if len(paths) > 0 {
		d.globalPath = paths[0]
		d.global = d.readRoot(d.globalPath)
	}
	if paths, _ := ctx.Paths("settings", "user"); len(paths) > 0 {
		d.userSettingsPath = paths[0]
		d.userSettings = d.readRoot(d.userSettingsPath)
	}
	d.loadProjects()
}

// readRoot reads one JSON settings file; nil when it is missing or broken (ReadDoc records both).
func (d *ccDiscovery) readRoot(path string) *formats.Node {
	if doc := d.ctx.ReadDoc(path, formats.JSON); doc != nil {
		return doc.Root
	}
	return nil
}

// ccProject is one project folder purrmit looks at: the folder it runs in, and every folder the
// app itself lists under "projects" in ~/.claude.json. No other folder is ever opened.
type ccProject struct {
	path string
	key  string
	// entries are the projects["<path>"] objects of ~/.claude.json that name this folder, none
	// for a folder the app does not list. Several appear when the app wrote the same folder
	// under spellings that differ only by case or slash (it does, on Windows).
	entries []*formats.Node
	isCwd   bool
	exists  bool
	// ownConfig is true when the project's .claude folder is the user's own configuration
	// folder (purrmit started in the home folder): its settings and skills are the user's, not
	// the project's, and are read once as such.
	ownConfig bool

	settingsPath, localPath string
	settings, local         *formats.Node
}

func (d *ccDiscovery) loadProjects() {
	e := d.ctx.Env
	seen := map[string]*ccProject{}
	add := func(path string, entry *formats.Node, isCwd bool) {
		path = cleanPath(e.HostPath(path))
		if path == "" || len(d.projects) >= maxClaudeProjects {
			return
		}
		key := pathKey(e.OS, path)
		if p, dup := seen[key]; dup {
			if entry != nil {
				p.entries = append(p.entries, entry)
			}
			p.isCwd = p.isCwd || isCwd
			return
		}
		p := &ccProject{path: path, key: key, isCwd: isCwd}
		if entry != nil {
			p.entries = []*formats.Node{entry}
		}
		seen[key] = p
		d.projects = append(d.projects, p)
	}
	add(e.Cwd, nil, true)
	d.global.Get("projects").Each(func(key string, v *formats.Node) {
		if v.Kind == formats.Object && isAbsPath(key) {
			add(key, v, false)
		}
	})
	configKey := pathKey(e.OS, cleanPath(d.configDir))
	for _, p := range d.projects {
		p.exists = p.isCwd || e.Exists(p.path)
		p.ownConfig = pathKey(e.OS, filepath.Join(p.path, ".claude")) == configKey
		if p.isCwd {
			d.cwdDisabled = p.disabledServers()
		}
		if !p.exists || p.ownConfig {
			continue
		}
		p.settingsPath = filepath.Join(p.path, ".claude", "settings.json")
		p.localPath = filepath.Join(p.path, ".claude", "settings.local.json")
		d.inProject(p, func() {
			p.settings = d.readRoot(p.settingsPath)
			p.local = d.readRoot(p.localPath)
		})
	}
}

// inProject runs the reads of one project's files. The paths of a project other than the folder
// purrmit runs in are marked as such for `doctor`.
func (d *ccDiscovery) inProject(p *ccProject, read func()) {
	if !p.isCwd {
		d.ctx.project = p.path
	}
	read()
	d.ctx.project = ""
}

// disabledServers is the union of the toggle lists (disabledMcpServers) of the project's entries.
func (p *ccProject) disabledServers() map[string]bool {
	set := map[string]bool{}
	for _, entry := range p.entries {
		for name := range stringSet(entry.Get("disabledMcpServers")) {
			set[name] = true
		}
	}
	return set
}

// add records an extension. Entries of several projects share one file (~/.claude.json,
// installed_plugins.json, the plugin cache), so the project joins their identity.
func (d *ccDiscovery) add(ext model.Extension) {
	d.ctx.Add(ext)
	d.fixID(&d.ctx.res.Extensions[len(d.ctx.res.Extensions)-1])
}

func (d *ccDiscovery) fixID(ext *model.Extension) {
	if ext.Project == "" {
		return
	}
	if (ext.Scope == model.ScopeLocal && ext.File == d.globalPath) || ext.Scope == model.ScopePlugin || ext.Kind == model.KindPlugin {
		ext.ID = model.MakeID(ext.Client, ext.Scope, d.ctx.Env.TildePath(ext.File)+"#"+d.ctx.Env.TildePath(ext.Project), model.IDName(ext))
	}
}

// cleanPath normalizes a path from a file the way the file system will see it. A path an app
// wrote goes through Env.HostPath first: on the Windows side of a WSL machine it is "C:\...".
func cleanPath(p string) string {
	if strings.TrimSpace(p) == "" {
		return ""
	}
	return filepath.Clean(filepath.FromSlash(p))
}

// pathKey makes paths comparable: Windows paths ignore case and the kind of slash.
func pathKey(goos, p string) string {
	p = filepath.ToSlash(p)
	if goos == "windows" {
		p = strings.ToLower(strings.ReplaceAll(p, `\`, "/"))
	}
	return p
}

// isAbsPath accepts the absolute forms of every system, whatever system purrmit runs on: the
// files of an app are read on the system they were written on, and tests use another one.
func isAbsPath(p string) bool {
	if strings.HasPrefix(p, "/") || strings.HasPrefix(p, `\\`) {
		return true
	}
	return len(p) >= 3 && p[1] == ':' && (p[2] == '\\' || p[2] == '/') &&
		(p[0] >= 'a' && p[0] <= 'z' || p[0] >= 'A' && p[0] <= 'Z')
}

// stringSet reads an array of strings into a set; anything else gives an empty set.
func stringSet(n *formats.Node) map[string]bool {
	set := map[string]bool{}
	if n == nil || n.Kind != formats.Array {
		return set
	}
	for _, it := range n.Items {
		if s, ok := it.Str(); ok {
			set[s] = true
		}
	}
	return set
}
