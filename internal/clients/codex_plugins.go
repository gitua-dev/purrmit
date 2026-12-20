package clients

import (
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// Codex plugins and skills. Facts and where they were read (2026-12-04):
//   - a plugin is switched on or off by [plugins."<name>@<marketplace>"] enabled = true | false
//     in the user's config.toml; the key is the plugin name and the marketplace name, and
//     "enabled = false" disables it without uninstalling (developers.openai.com/codex/plugins/
//     build, "config.toml enablement");
//   - an installed plugin lies in ~/.codex/plugins/cache/<marketplace>/<plugin>/<version>/, and
//     <version> is "local" for a local plugin (same page, "Local cache path"); the cache moves
//     with CODEX_HOME;
//   - inside: .codex-plugin/plugin.json (a portable plugin has plugin.json at the root), skills/
//     with skills/<name>/SKILL.md, .mcp.json (a portable plugin: mcp.json) holding "mcpServers",
//     hooks/hooks.json holding {"hooks": {...}}, .app.json; plugin.json "skills" is "./skills/",
//     "hooks" is a path, a list of paths, an inline hooks object or a list of both (an explicit
//     value replaces hooks/hooks.json), every path starts with "./" and stays inside the plugin;
//   - ~/.codex/skills is not in the documentation (skills are read from .agents/skills,
//     $HOME/.agents/skills and /etc/codex/skills: learn.chatgpt.com/docs/build-skills). Its
//     ".system" folder holds the skills Codex ships with; third-party notes put them there. Both
//     are read: a folder purrmit skips is a folder where anything can be put unseen.
//
// Seen on a real machine (tests/fixtures/real/windows),
// not in the documentation: plugin.json can also name its servers ("mcpServers":
// "./.mcp.json"); an inline "hooks" value can carry the wrapper ({"hooks": {"hooks": {...}}}); a
// server entry of .mcp.json uses the Codex keys of config.toml ("enabled", "env_vars",
// "default_tools_approval_mode"); a cache folder can hold a "latest" link. `codex plugin list`
// reports as "installed, enabled" also the plugins of a marketplace that config.toml names
// nowhere: they come from the account (Codex's log: "completed remote installed plugin bundle
// sync materialized_remote_plugins=[...]"), lie only in the cache, and the config reference
// says of [plugins] "Omit the table to keep the source or account activation settings". So a
// plugin folder of a marketplace without a [marketplaces] table and without its own [plugins]
// table is listed as a plugin of the account (Synced), on: whether the account switched it off
// cannot be read from the files.
//
// Checked again in github.com/openai/codex (main at dac6ca8, 2026-12-05) after a real macOS machine
// showed it (6 plugins of openai-curated-remote on, visualize twice): codex-rs/core-plugins/src/
// loader.rs takes the plugins of the account from the installed list the server sends
// (remote_installed_plugins_to_config, "enabled" as the account has it) and only those whose
// folder is in the cache; remote_installed_plugin_sync.rs removes the folders of plugins the
// account no longer lists. While the remote catalog is active, a remote "visualize" or "sites"
// replaces the bundled one of the same name (merge_configured_plugins_with_remote_installed).
// None of that is in a file: the reading above stays, and two plugins of one name in two
// marketplaces are two records told apart by their key.
//
// "notify" of config.toml is a program with its arguments that Codex starts after every turn of
// the agent (config reference); it is listed as a hook with the one event "Notify".
//
// Not done: plugin tables of a project's config.toml, .app.json (apps).

// codexSystemSkills is the folder of the skills Codex ships with.
const codexSystemSkills = ".system"

func discoverCodexPlugins(ctx *Context, userDoc *formats.Doc, userCfg string) {
	if paths, _ := ctx.Paths("skills", "user"); len(paths) > 0 {
		for _, dir := range paths {
			start := len(ctx.res.Extensions)
			ctx.ReadSkills(dir, model.ScopeUser, "")
			kept := ctx.res.Extensions[:start]
			for _, ext := range ctx.res.Extensions[start:] {
				if filepath.Base(ext.File) != codexSystemSkills {
					kept = append(kept, ext)
				}
			}
			ctx.res.Extensions = kept
			if system := filepath.Join(dir, codexSystemSkills); ctx.Env.Exists(system) {
				from := len(ctx.res.Extensions)
				ctx.ReadSkills(system, model.ScopeUser, "")
				markShipped(ctx.res.Extensions[from:])
			}
		}
	}
	codexNotify(ctx, userDoc, userCfg)
	caches, _ := ctx.Paths("plugin-cache", "user")
	if len(caches) == 0 {
		return
	}
	// The cache is looked at even when no plugin is configured: `doctor` shows it.
	if ctx.Env.Exists(caches[0]) {
		ctx.look(caches[0], LookFound)
	} else {
		ctx.look(caches[0], LookMissing)
	}
	n := 0
	named := map[string]bool{}
	local := map[string]bool{}
	if userDoc != nil {
		userDoc.Root.Get("plugins").Each(func(key string, entry *formats.Node) {
			if entry == nil || entry.Kind != formats.Object || n >= maxClaudePlugins {
				return
			}
			n++
			named[key] = true
			readCodexPlugin(ctx, caches[0], key, entry, false)
		})
		userDoc.Root.Get("marketplaces").Each(func(name string, _ *formats.Node) { local[name] = true })
	}
	// What the account brought: the plugins of a marketplace the config names nowhere.
	for _, market := range ctx.plainFolders(caches[0]) {
		if local[filepath.Base(market)] {
			continue
		}
		for _, plugin := range ctx.plainFolders(market) {
			key := filepath.Base(plugin) + "@" + filepath.Base(market)
			if named[key] || n >= maxClaudePlugins || newestFolder(ctx, plugin) == "" {
				continue
			}
			n++
			readCodexPlugin(ctx, caches[0], key, nil, true)
		}
	}
}

// codexNotifyEvent is the name of the one event of the "notify" program.
const codexNotifyEvent = "Notify"

// codexNotify lists the program of `notify = ["program", "arg", ...]` as a hook.
func codexNotify(ctx *Context, userDoc *formats.Doc, userCfg string) {
	if userDoc == nil {
		return
	}
	argv := userDoc.Root.Get("notify")
	if argv == nil || argv.Kind != formats.Array || len(argv.Items) == 0 {
		return
	}
	program, ok := argv.Items[0].Str()
	if !ok || strings.TrimSpace(program) == "" {
		return
	}
	// The program is one word of the list, not a line for a shell: a path with blanks stays whole.
	if strings.ContainsAny(program, " \t") && !strings.ContainsAny(program, `"'`) {
		program = `"` + program + `"`
	}
	handler := &formats.Node{Kind: formats.Object, Members: []formats.Member{
		{Key: "type", Value: &formats.Node{Kind: formats.String, Text: "command"}},
		{Key: "command", Value: &formats.Node{Kind: formats.String, Text: program}},
		{Key: "args", Value: &formats.Node{Kind: formats.Array, Items: argv.Items[1:]}},
	}}
	events := newEventMap()
	events.add(codexNotifyEvent, &formats.Node{Kind: formats.Object, Members: []formats.Member{
		{Key: "hooks", Value: &formats.Node{Kind: formats.Array, Items: []*formats.Node{handler}}},
	}})
	for _, ext := range hookRecords(events.node, model.Extension{Scope: model.ScopeUser, File: userCfg}, false) {
		ctx.Add(ext)
	}
}

// codexPluginKey splits "<name>@<marketplace>" at the last "@".
func codexPluginKey(key string) (name, marketplace string) {
	if i := strings.LastIndexByte(key, '@'); i > 0 {
		return key[:i], key[i+1:]
	}
	return key, ""
}

// folderSafe turns a name from a file into one folder name that stays where it is joined.
var folderSafe = strings.NewReplacer("..", "__", "/", "_", `\`, "_", ":", "_")

// safeFolderName reports whether a name from a file can be one folder name: it never reaches
// outside the folder it is joined to.
func safeFolderName(name string) bool {
	return name != "" && name != "." && !strings.ContainsAny(name, `/\:`) && !strings.Contains(name, "..")
}

// readCodexPlugin lists one plugin of the cache with its parts. entry is its [plugins] table,
// nil for a plugin of the account (synced), which has none.
func readCodexPlugin(ctx *Context, cache, key string, entry *formats.Node, synced bool) {
	name, marketplace := codexPluginKey(key)
	ext := model.Extension{
		Kind:   model.KindPlugin,
		Name:   sanitize.Line(name),
		AppKey: sanitize.Line(key),
		Scope:  model.ScopeUser,
		// Where the folder would be, as one name that cannot leave the cache (it is never opened).
		File: filepath.Join(cache, folderSafe.Replace(sanitize.Line(key))),
	}
	if on := entry.Get("enabled"); on != nil && on.Kind == formats.Bool && !on.Bool {
		ext.State = model.StateDisabled
	}
	var root string
	if safeFolderName(name) && safeFolderName(marketplace) {
		dir := filepath.Join(cache, marketplace, name)
		ext.File = dir
		if version := newestFolder(ctx, dir); version != "" {
			ext.File, root = version, version
		}
	}
	var manifest *formats.Node
	manifestFile := ""
	if root != "" {
		manifest, manifestFile = readManifest(ctx, root, ext.Name, filepath.Join(".codex-plugin", "plugin.json"), "plugin.json")
		ext.Description = descriptionOf(manifest)
	}
	ctx.Add(ext)
	at := len(ctx.res.Extensions) - 1
	if synced {
		// The parts are counted when the function returns: a plugin of the account that
		// connects services on the internet is worth a look (checks.SyncedRemote).
		defer func() { markSynced(ctx.res.Extensions, at) }()
	}
	if root == "" {
		return
	}
	r := &partReader{ctx: ctx, root: root, id: ctx.res.Extensions[at].ID, plugin: ext.Name,
		disabled: ext.State == model.StateDisabled, manifest: manifest, manifestFile: manifestFile}
	r.skills(append([]string{filepath.Join(root, "skills")}, r.declaredDirs("skills")...), ext.Name)
	r.servers([]string{".mcp.json", "mcp.json"}, codexServer)
	r.hooks(manifest.Get("hooks"), filepath.Join("hooks", "hooks.json"))
}

// newestFolder picks the version folder of a plugin in the cache: the folder with the highest
// version name. Which folder Codex loads when several remain is not documented; the highest one
// is the one an update leaves last. "" when there is none.
func newestFolder(ctx *Context, dir string) string {
	folders := ctx.plainFolders(dir)
	if len(folders) == 0 {
		return ""
	}
	sort.SliceStable(folders, func(i, j int) bool {
		return versionLess(filepath.Base(folders[i]), filepath.Base(folders[j]))
	})
	return folders[len(folders)-1]
}

// versionLess orders folder names that look like versions: dotted numbers by value, a name that
// is no number below any number, anything else by text.
func versionLess(a, b string) bool {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) && i < len(bs); i++ {
		an, aerr := strconv.Atoi(as[i])
		bn, berr := strconv.Atoi(bs[i])
		switch {
		case aerr == nil && berr == nil:
			if an != bn {
				return an < bn
			}
		case aerr == nil:
			return false
		case berr == nil:
			return true
		case as[i] != bs[i]:
			return as[i] < bs[i]
		}
	}
	return len(as) < len(bs)
}

// readManifest reads the manifest of a plugin: the first of the given relative paths that exists.
// A manifest that cannot be parsed is a problem of its file and the plugin is still read.
func readManifest(ctx *Context, root, plugin string, rels ...string) (*formats.Node, string) {
	for _, rel := range rels {
		file := filepath.Join(root, rel)
		if !ctx.Env.Exists(file) {
			continue
		}
		if doc := ctx.readPluginDoc(file, plugin); doc != nil {
			return doc.Root, file
		}
		return nil, file
	}
	return nil, ""
}

// partReader reads the parts of a plugin for the apps whose plugins are not read by ccDiscovery
// (Codex, Antigravity). Every part is a record whose Parent is the plugin and whose scope is
// "plugin"; a switched-off plugin switches its parts off.
type partReader struct {
	ctx          *Context
	root         string
	id           string
	plugin       string
	disabled     bool
	manifest     *formats.Node
	manifestFile string
}

func (r *partReader) child(ext *model.Extension) {
	ext.Scope = model.ScopePlugin
	ext.Parent = r.id
	if r.disabled {
		ext.State = model.StateDisabled
	}
}

// declaredDirs resolves the folders the manifest names under key (a path or a list of paths).
func (r *partReader) declaredDirs(key string) []string {
	var out []string
	for _, rel := range pathList(r.manifest.Get(key)) {
		if !strings.HasPrefix(rel, "./") && rel != "." && !filepath.IsAbs(rel) && !isAbsPath(rel) {
			rel = "./" + rel
		}
		if dir, ok := pluginPath(r.root, rel); ok {
			out = append(out, dir)
		}
	}
	return out
}

// skills adds the skills of each folder: the folder's own SKILL.md (a folder that is itself a
// skill, as real plugins have it; own names it when its frontmatter does not) and the skill
// folders under it. A folder reached twice is read once.
func (r *partReader) skills(dirs []string, own string) {
	ctx := r.ctx
	seen := map[string]bool{}
	for _, dir := range dirs {
		start := len(ctx.res.Extensions)
		if data, err := ctx.Env.ReadFile(filepath.Join(dir, SkillFile)); err == nil {
			meta, _, _ := ParseSkill(data)
			name := meta.Name
			if name == "" {
				name = own
			}
			ctx.Add(model.Extension{Kind: model.KindSkill, Name: name, Scope: model.ScopePlugin, File: dir, Description: meta.Description})
			ctx.look(filepath.Join(dir, SkillFile), LookFound)
		}
		ctx.ReadSkills(dir, model.ScopePlugin, "")
		kept := ctx.res.Extensions[:start]
		for _, ext := range ctx.res.Extensions[start:] {
			if seen[ext.File] {
				continue
			}
			seen[ext.File] = true
			r.child(&ext)
			kept = append(kept, ext)
		}
		ctx.res.Extensions = kept
	}
}

// servers reads the server files of a plugin (the default names, then what the manifest names
// under "mcpServers": a path, an inline map or a list of both); a later declaration of a name
// replaces an earlier one. read builds the record of one entry as the app's own reader does.
func (r *partReader) servers(defaults []string, read func(name string, entry *formats.Node) (model.Extension, bool)) {
	type decl struct {
		name  string
		entry *formats.Node
		file  string
	}
	var decls []decl
	index := map[string]int{}
	collect := func(servers *formats.Node, file string) {
		servers.Each(func(name string, entry *formats.Node) {
			d := decl{name, entry, file}
			if i, dup := index[name]; dup {
				decls[i] = d
				return
			}
			index[name] = len(decls)
			decls = append(decls, d)
		})
	}
	readFile := func(path string) {
		if doc := r.ctx.readPluginDoc(path, r.plugin); doc != nil {
			collect(mcpServerMap(doc.Root), path)
		}
	}
	for _, rel := range defaults {
		if path := filepath.Join(r.root, rel); r.ctx.Env.Exists(path) {
			readFile(path)
		}
	}
	declared := r.manifest.Get("mcpServers")
	items := []*formats.Node{declared}
	if declared != nil && declared.Kind == formats.Array {
		items = declared.Items
	}
	for _, item := range items {
		switch {
		case item == nil:
		case item.Kind == formats.Object:
			collect(item, r.manifestFile)
		case item.Kind == formats.String:
			// Bundles and addresses are not read: that needs unpacking or the network.
			path, ok := pluginPath(r.root, item.Text)
			if ok && strings.HasSuffix(path, ".json") && r.ctx.Env.Exists(path) {
				readFile(path)
			}
		}
	}
	for _, d := range decls {
		ext, ok := read(d.name, d.entry)
		if !ok {
			continue
		}
		ext.File = d.file
		r.child(&ext)
		r.ctx.Add(ext)
	}
}

// hooks reads the hooks of a Codex plugin. declared is the manifest's own "hooks" value: absent, the
// default file (a path relative to the plugin) is read; present, it replaces the default.
func (r *partReader) hooks(declared *formats.Node, defaultRel string) {
	emit := func(events *formats.Node, file string) {
		if hookMapUnread(events, false, codexSkips) {
			r.ctx.hooksNotRead(r.id)
		}
		if events == nil || events.Kind != formats.Object {
			return
		}
		base := model.Extension{File: file}
		r.child(&base)
		// The Windows override of a command applies as in the user's own hook file. The key of a
		// plugin's hook in [hooks.state] is not known, so no handler is taken as switched off there.
		all, _, _ := codexEventViews(r.ctx.Env.OS, events, func(string, int, int) int { return handlerLive })
		recs, capped := hookRecordsAt(all, base, false, nil, false, nil)
		if capped {
			r.ctx.hooksNotRead(r.id)
		}
		for _, ext := range recs {
			r.ctx.Add(ext)
		}
	}
	// read reads one hook file; a file that is there but not read, or a declared one that is
	// not there, marks the plugin (checks.HooksNotRead).
	// The rules are those of a Claude Code plugin: a link out of the plugin is not followed,
	// an empty file holds no hooks.
	read := func(path string, declared bool) {
		root, state := r.ctx.pluginHookFile(r.root, path)
		switch {
		case state == FileAbsent:
			if declared {
				r.ctx.hooksNotRead(r.id)
			}
			return
		case state == FileUnread, root == nil:
			r.ctx.hooksNotRead(r.id)
			return
		case root.Kind == formats.Object && root.Get("hooks") == nil && emptyHookFile(root):
			return
		case root.Kind != formats.Object || root.Get("hooks") == nil || root.Get("hooks").Kind != formats.Object:
			r.ctx.hooksNotRead(r.id)
			r.ctx.relook(path, LookUnreadable)
			return
		}
		emit(root.Get("hooks"), path)
	}
	if declared == nil {
		read(filepath.Join(r.root, defaultRel), false)
		return
	}
	items := []*formats.Node{declared}
	if declared.Kind == formats.Array {
		items = declared.Items
	}
	for _, item := range items {
		switch item.Kind {
		case formats.Object:
			// An inline value is the event map, or the whole file with its wrapper.
			if wrapped := item.Get("hooks"); wrapped != nil && wrapped.Kind == formats.Object {
				item = wrapped
			}
			emit(item, r.manifestFile)
		case formats.String:
			path, ok := pluginPath(r.root, item.Text)
			if !ok || !strings.HasSuffix(path, ".json") {
				r.ctx.hooksNotRead(r.id)
				continue
			}
			read(path, true)
		}
	}
}
