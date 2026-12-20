package clients

import (
	"path/filepath"

	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// Antigravity plugins and skills. Facts and where they were read (2026-12-04):
//   - a plugin is a folder of ~/.gemini/config/plugins/<plugin>/ (antigravity.google/docs/
//     plugins, "Install location"; a workspace .agents/plugins/ also exists and is not read);
//   - its manifest is plugin.json at the root, or .antigravity-plugin/plugin.json, which takes
//     precedence; "disabled": true makes it start switched off, and a choice of the user wins
//     over that default, but where the choice is stored is not documented (antigravity.google/
//     docs/build-plugins.md);
//   - inside: skills/<skill>/SKILL.md (the manifest's "skills" can add folders), mcp_config.json
//     (the docs say .mcp.json and mcp.json are ignored; its "mcpServers" entries are the entries
//     of the app's own mcp_config.json), hooks.json with named groups of events;
//   - skills of the user are read from ~/.gemini/config/skills (App, CLI, IDE),
//     ~/.gemini/antigravity/skills (legacy, IDE), ~/.gemini/antigravity-cli/skills and
//     ~/.gemini/skills (CLI only): antigravity.google/docs/skills.
//
// A real machine (tests/fixtures/real/windows) also shows a SKILL.md directly inside
// a plugin's skills/ folder next to skill folders, and a name in plugin.json that differs from
// the folder's. The name the app uses is the manifest's ("agy plugin enable <plugin_name>"), so
// the record carries it and the folder name only when the manifest has none. The state file
// that sits next to some plugins (sidecar.json) is not read: its meaning is not documented.

// antigravityCLISkills are the user skill folders only the CLI reads. ~/.gemini/skills is also a
// folder of Gemini CLI: the file is one skill, listed under both apps.
var antigravityCLISkills = []string{"{home}/.gemini/antigravity-cli/skills", "{home}/.gemini/skills"}

// antigravityBuiltinSkills hold the skills the CLI and the IDE ship with. The docs name no folder
// for them (antigravity.google/docs/skills mentions only the built-in /env-setup, read 2026-12-05); both folders come from a
// real macOS machine (9 skills and 3). They are listed like any skill, as the shipped .system skills of Codex are:
// a folder purrmit skips is a place where anything can be put unseen. Whether the
// app can switch one off is not documented.
var antigravityBuiltinSkills = []string{"{home}/.gemini/antigravity-cli/builtin/skills", "{home}/.gemini/antigravity-ide/builtin/skills"}

// markShipped marks the records just read from an app's own shipped root.
func markShipped(exts []model.Extension) {
	for i := range exts {
		exts[i].Shipped = true
	}
}

func discoverAntigravityPlugins(ctx *Context) {
	paths, _ := ctx.Paths("skills", "user")
	for _, tmpl := range antigravityCLISkills {
		if path, ok := ctx.Env.Expand(tmpl); ok {
			paths = append(paths, path)
		}
	}
	builtin := map[string]bool{}
	for _, tmpl := range antigravityBuiltinSkills {
		if path, ok := ctx.Env.Expand(tmpl); ok {
			paths = append(paths, path)
			builtin[path] = true
		}
	}
	read := map[string]bool{}
	for _, dir := range paths {
		if !read[dir] {
			read[dir] = true
			from := len(ctx.res.Extensions)
			ctx.ReadSkills(dir, model.ScopeUser, "")
			if builtin[dir] {
				markShipped(ctx.res.Extensions[from:])
			}
		}
	}
	roots, _ := ctx.Paths("plugins", "user")
	n := 0
	for _, dir := range roots {
		for _, root := range ctx.plainFolders(dir) {
			if n < maxClaudePlugins && readAntigravityPlugin(ctx, root) {
				n++
			}
		}
	}
}

// readAntigravityPlugin reads one plugin folder; a folder with no manifest is not a plugin.
func readAntigravityPlugin(ctx *Context, root string) bool {
	// A manifest that cannot be read names the plugin by its folder.
	manifest, manifestFile := readManifest(ctx, root, sanitize.Line(filepath.Base(root)), filepath.Join(".antigravity-plugin", "plugin.json"), "plugin.json")
	if manifestFile == "" {
		return false
	}
	name, _ := manifest.Get("name").Str()
	name = sanitize.Line(name)
	if name == "" {
		name = sanitize.Line(filepath.Base(root))
	}
	ext := model.Extension{
		Kind:        model.KindPlugin,
		Name:        name,
		AppKey:      name,
		Scope:       model.ScopeUser,
		File:        root,
		Description: descriptionOf(manifest),
	}
	if off := manifest.Get("disabled"); off != nil && off.Kind == formats.Bool && off.Bool {
		ext.State = model.StateDisabled
	}
	ctx.Add(ext)
	r := &partReader{ctx: ctx, root: root, id: ctx.res.Extensions[len(ctx.res.Extensions)-1].ID, plugin: name,
		disabled: ext.State == model.StateDisabled, manifest: manifest, manifestFile: manifestFile}
	r.skills(append([]string{filepath.Join(root, "skills")}, r.declaredDirs("skills")...), name)
	r.servers([]string{"mcp_config.json"}, func(name string, entry *formats.Node) (model.Extension, bool) {
		server, ok := antigravityEntry(name, entry)
		if ok && disabledFlag(entry) {
			server.State = model.StateDisabled
		}
		return server, ok
	})
	r.antigravityHooks()
	return true
}

// antigravityHooks reads <plugin>/hooks.json. The file has the shape of the app's own hooks.json
// (named hooks, "enabled": false switching one off), so it is read by the same code: one record
// per program of the file.
func (r *partReader) antigravityHooks() {
	path := filepath.Join(r.root, "hooks.json")
	root, state := r.ctx.pluginHookFile(r.root, path)
	switch {
	case state == FileAbsent:
		return
	case state == FileUnread, root == nil:
		// There, not read: the plugin says so (checks.HooksNotRead), a link out of the plugin
		// too.
		r.ctx.hooksNotRead(r.id)
		return
	}
	base := model.Extension{File: path}
	r.child(&base)
	for _, ext := range antigravityHookRecords(root, base) {
		r.ctx.Add(ext)
	}
}
