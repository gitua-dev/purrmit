package clients

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// Plugins synced from the user's claude.ai account (plugins/loading.md "Plugins synced from
// claude.ai", "Find plugins on disk" and "Control which synced plugins load", read 2026-12-04):
//   - each loads as "<name>@synced", with no marketplace and no install record, from
//     ~/.claude/plugins/synced (that folder does not move with CLAUDE_CODE_PLUGIN_CACHE_DIR; it
//     moves with CLAUDE_CONFIG_DIR);
//   - it is on unless a settings file sets "<name>@synced": false (or the manifest sets
//     defaultEnabled: false), and its servers are "plugin:<plugin>:<server>" in the toggle list;
//   - skills, agents, hooks, MCP servers and LSP servers load as for a marketplace plugin.
//
// The docs say nothing about the layout inside synced/. A real machine
// (tests/fixtures/real/windows) shows synced/<id>/manifest.json next to one folder per plugin, each a
// plugin folder as the docs describe (.claude-plugin/plugin.json, .mcp.json, skills/). Neither
// what <id> is nor what manifest.json promises is documented, so the reader asks only for a
// folder that looks like a plugin, and uses manifest.json for the names it lists.
//
// A plugin is read by the same code as an installed one (ccDiscovery.plugin), so its parts, its
// switches and the problems of its files come out the same. It is marked Synced, with the
// number of remote servers among its parts (checks.SyncedRemote).

// syncedMarkers are the names whose presence makes a folder a plugin folder.
var syncedMarkers = []string{
	filepath.Join(".claude-plugin", "plugin.json"), ".mcp.json", "skills", filepath.Join("hooks", "hooks.json"), SkillFile,
}

func (d *ccDiscovery) syncedPlugins() {
	paths, _ := d.ctx.Paths("synced", "user")
	for _, dir := range paths {
		d.syncedDir(dir)
	}
}

// syncedSkills reads the skills that came from the account without a plugin around them. No
// page documents the place; a real machine (tests/fixtures/real/windows) keeps them
// in <config>/skills/synced/<id>/<skill>/SKILL.md, with a manifest.json next to the skill
// folders that lists them ("skills": [{"skillId", "name", ...}]). The folders are what is read:
// a skill is a folder with a SKILL.md, as everywhere else, and it is marked Synced.
func (d *ccDiscovery) syncedSkills() {
	for _, group := range d.ctx.plainFolders(filepath.Join(d.configDir, "skills", "synced")) {
		start := len(d.ctx.res.Extensions)
		d.ctx.ReadSkills(group, model.ScopeUser, "")
		for i := start; i < len(d.ctx.res.Extensions); i++ {
			d.ctx.res.Extensions[i].Synced = &model.SyncedInfo{}
		}
	}
}

// plainFolders lists the folders directly under dir (a link to a folder counts), in name order, and
// records the folder for `doctor`. Names that start with a dot (.trash, .orphaned_at) are skipped.
func (c *Context) plainFolders(dir string) []string {
	entries, err := c.Env.ReadDir(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		c.look(dir, LookMissing)
		return nil
	case err != nil:
		c.look(dir, LookUnreadable)
		return nil
	}
	c.look(dir, LookFound)
	var out []string
	for _, entry := range entries {
		if len(out) >= maxClaudePlugins || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		if info, err := c.Env.Stat(path); err == nil && info.IsDir() {
			out = append(out, path)
		}
	}
	return out
}

func (d *ccDiscovery) syncedDir(dir string) {
	for _, entry := range d.ctx.plainFolders(dir) {
		if d.looksLikePlugin(entry) {
			d.syncedPlugin(entry)
			continue
		}
		// A folder that is no plugin is the group of one account: manifest.json and the plugins.
		listed := map[string]bool{}
		manifest := filepath.Join(entry, "manifest.json")
		if d.ctx.Env.Exists(manifest) {
			if root := d.readRoot(manifest); root != nil {
				if list := root.Get("plugins"); list != nil && list.Kind == formats.Array {
					for _, p := range list.Items {
						if name, ok := p.Get("name").Str(); ok {
							listed[name] = true
						}
					}
				}
			}
		}
		for _, plugin := range d.ctx.plainFolders(entry) {
			if listed[filepath.Base(plugin)] || d.looksLikePlugin(plugin) {
				d.syncedPlugin(plugin)
			}
		}
	}
}

func (d *ccDiscovery) looksLikePlugin(dir string) bool {
	for _, marker := range syncedMarkers {
		if d.ctx.Env.Exists(filepath.Join(dir, marker)) {
			return true
		}
	}
	return false
}

// syncedPlugin reads one plugin folder as "<name>@synced". A plugin an install record already
// names is read once (the record is marked), and so is a name that two groups both hold.
func (d *ccDiscovery) syncedPlugin(root string) {
	name := sanitize.Line(filepath.Base(root))
	if name == "" {
		return
	}
	id := name + "@synced"
	plugins := 0
	for i, ext := range d.ctx.res.Extensions {
		if ext.Kind != model.KindPlugin {
			continue
		}
		if ext.AppKey == id {
			d.markSynced(i)
			return
		}
		plugins++
	}
	if plugins >= maxClaudePlugins {
		return
	}
	start := len(d.ctx.res.Extensions)
	d.plugin(pluginInstall{ID: id, Scope: "user", InstallPath: root}, root)
	if start < len(d.ctx.res.Extensions) {
		d.markSynced(start)
	}
}

// markSynced marks the plugin record at index i as coming from the account and counts the remote
// servers among its parts.
func (d *ccDiscovery) markSynced(i int) { markSynced(d.ctx.res.Extensions, i) }

// markSynced is shared by the apps whose account brings plugins (Claude Code, Codex).
func markSynced(exts []model.Extension, i int) {
	plugin := &exts[i]
	info := &model.SyncedInfo{}
	for _, part := range exts[i+1:] {
		if part.Parent == plugin.ID && connectsOut(part) {
			info.RemoteServers++
		}
	}
	plugin.Synced = info
}

// connectsOut reports whether a record is a server that reaches an address on the internet and
// is not switched off. An entry with no address connects to nothing.
func connectsOut(ext model.Extension) bool {
	return ext.Kind == model.KindRemoteServer && ext.State != model.StateDisabled &&
		ext.Remote != nil && strings.TrimSpace(ext.Remote.URL) != ""
}
