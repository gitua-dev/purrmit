package clients

import (
	"path"
	"strconv"
	"strings"

	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// The declarations of a Claude Code plugin, read the same way from an installed copy (a folder
// of the app) and from a download (files in memory): read gives the root of a JSON file of the
// plugin by its path relative to the plugin root, with forward slashes, nil when it is absent or
// cannot be read. Paths in plugin.json are resolved by PluginRel.

// PluginManifest is the path of a plugin's own manifest, relative to the plugin root.
const PluginManifest = ".claude-plugin/plugin.json"

// PluginDecl is one declaration of a plugin: the file it is in (relative to the plugin root) and
// its value.
type PluginDecl struct {
	Rel  string
	Node *formats.Node
}

// PluginServerDecl is one MCP server a plugin declares.
type PluginServerDecl struct {
	Name  string
	Entry *formats.Node
	Rel   string
}

// PluginRel resolves a path written in plugin.json to a path relative to the plugin root. The docs
// require the "./" prefix ("." for the root) and containment; anything else is refused.
func PluginRel(rel string) (string, bool) {
	switch {
	case rel == "." || rel == "./":
		return "", true
	case !strings.HasPrefix(rel, "./"), strings.ContainsRune(rel, '\\'):
		return "", false
	}
	var parts []string
	for _, part := range strings.Split(rel[2:], "/") {
		switch part {
		case "..":
			return "", false
		case "", ".":
			continue
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, "/"), true
}

// PluginSkillDirs lists the folders a plugin's skills are read from, relative to its root: the
// default skills/ folder, then every folder plugin.json names.
func PluginSkillDirs(manifest *formats.Node) []string {
	dirs := []string{"skills"}
	for _, rel := range pathList(manifest.Get("skills")) {
		if dir, ok := PluginRel(rel); ok {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

// CheckedSkillDirs are PluginSkillDirs for a check of a download: a path without its "./" counts,
// and unread is true when the manifest names a place that is not the plugin's own.
func CheckedSkillDirs(manifest *formats.Node) (dirs []string, unread bool) {
	dirs = []string{"skills"}
	for _, item := range declared(manifest.Get("skills")) {
		s, _ := item.Str()
		dir, ok := LooseRel(strings.TrimSpace(s))
		if !ok || s == "" {
			unread = true
			continue
		}
		dirs = append(dirs, dir)
	}
	return dirs, unread
}

// declared lists a manifest value that is one item or an array of them.
func declared(n *formats.Node) []*formats.Node {
	switch {
	case n == nil:
		return nil
	case n.Kind == formats.Array:
		return n.Items
	}
	return []*formats.Node{n}
}

// PluginHooks is what a plugin declares of hooks.
type PluginHooks struct {
	// Sources are the hook maps ({"<event>": [...]}) in the order the app reads them:
	// hooks/hooks.json, then what plugin.json declares (an object, or a "./" path to a JSON
	// file). A file named twice is read once.
	Sources []PluginDecl
	// Modules are the hooks modules, relative to the plugin root.
	Modules []string
	// Unread is true when something declared was not taken: a hook file that is absent (other
	// than the optional default one), not JSON or of a shape purrmit does not know, a path that
	// is not the plugin's own, any hook file behind a link purrmit does not follow (the default
	// one too), a module past maxHookModules, a hook map with an entry the reader skips
	// (hookMapUnread). What was taken is then not all.
	Unread bool
	// Shapeless are the hook files (relative to the plugin root) that were read and have a shape
	// purrmit does not know: `doctor` says "не читається" for them, not "знайдено".
	Shapeless []string
}

// FileState tells what stands at a path of a plugin.
type FileState uint8

const (
	// FileAbsent: the plugin has no such file.
	FileAbsent FileState = iota
	// FilePresent: the file is the plugin's own and was read (root may still be nil: not JSON).
	FilePresent
	// FileUnread: something is there that purrmit does not follow: a link that leads out of the
	// plugin, or a link or special file in a downloaded or local folder. The app may well read it,
	// so it is not "absent".
	FileUnread
)

// PluginFile reads a JSON file of a plugin by its path relative to the plugin root. root is nil
// unless state is FilePresent and the file is JSON that can be read.
type PluginFile func(rel string) (root *formats.Node, state FileState)

// maxHookModules bounds the modules read from one plugin (the docs allow one per hook file).
const maxHookModules = 8

// ReadPluginHooks reads the hooks a plugin declares. inside says whether a module path stays in
// the plugin once its links are resolved (an installed copy); nil when the files are in memory.
//
// The docs give a module one path "relative to this file" (code.claude.com/docs/en/plugins/mods/
// reference, "Files", read 2026-12-07); a path that leaves the plugin is refused.
func ReadPluginHooks(manifest *formats.Node, read PluginFile, inside func(rel string) bool) PluginHooks {
	var out PluginHooks
	const defaultRel = "hooks/hooks.json"
	type doc struct {
		rel      string
		declared bool
		inline   *formats.Node // a hook map written in plugin.json itself
	}
	docs := []doc{{rel: defaultRel}}
	seenDoc := map[string]bool{defaultRel: true}
	for _, item := range declared(manifest.Get("hooks")) {
		switch item.Kind {
		case formats.Object:
			docs = append(docs, doc{rel: PluginManifest, inline: item})
		case formats.String:
			rel, ok := PluginRel(item.Text)
			if !ok || !strings.HasSuffix(rel, ".json") {
				out.Unread = true
				continue
			}
			if !seenDoc[rel] {
				seenDoc[rel] = true
				docs = append(docs, doc{rel: rel, declared: true})
			}
		default:
			out.Unread = true
		}
	}
	seenModule := map[string]bool{}
	for _, d := range docs {
		if d.inline != nil {
			out.Sources = append(out.Sources, PluginDecl{Rel: PluginManifest, Node: d.inline})
			continue
		}
		root, state := read(d.rel)
		switch {
		case state == FileUnread:
			// Even the optional default file: the app reads what purrmit did not.
			out.Unread = true
			continue
		case state == FileAbsent:
			out.Unread = out.Unread || d.declared
			continue
		case root == nil:
			// Not JSON: doctor already says "зіпсований".
			out.Unread = true
			continue
		case root.Kind != formats.Object:
			out.Unread = true
			out.Shapeless = append(out.Shapeless, d.rel)
			continue
		}
		hooks, modules := root.Get("hooks"), root.Get("modules")
		if hooks == nil && modules == nil {
			if !emptyHookFile(root) {
				out.Unread = true
				out.Shapeless = append(out.Shapeless, d.rel)
			}
			continue
		}
		if hooks != nil {
			if hooks.Kind != formats.Object {
				out.Unread = true
				out.Shapeless = append(out.Shapeless, d.rel)
			} else {
				out.Sources = append(out.Sources, PluginDecl{Rel: d.rel, Node: hooks})
			}
		}
		if modules == nil {
			continue
		}
		list := pathList(modules)
		if len(list) == 0 {
			out.Unread = true
		}
		for _, m := range list {
			full, ok := moduleRel(d.rel, m)
			if !ok || (inside != nil && !inside(full)) || len(out.Modules) >= maxHookModules {
				out.Unread = true
				continue
			}
			if !seenModule[full] {
				seenModule[full] = true
				out.Modules = append(out.Modules, full)
			}
		}
	}
	for _, src := range out.Sources {
		if hookMapUnread(src.Node, false, nil) || hookMapOverCap(src.Node) {
			out.Unread = true
		}
	}
	return out
}

// hookMapOverCap reports an event map with more handlers than are read of one file
// (maxHooksPerFile).
func hookMapOverCap(events *formats.Node) bool {
	if events == nil || events.Kind != formats.Object {
		return false
	}
	n := 0
	events.Each(func(_ string, groups *formats.Node) {
		if groups.Kind != formats.Array || n > maxHooksPerFile {
			return
		}
		for _, group := range groups.Items {
			list := group.Get("hooks")
			if list == nil || list.Kind != formats.Array {
				continue
			}
			n += len(list.Items)
			if n > maxHooksPerFile {
				return
			}
		}
	})
	return n > maxHooksPerFile
}

// emptyHookFile reports a hook file that holds no hooks at all: `{}`, or a description alone. The
// app reads nothing from it either, so it is no hook purrmit missed (a
// plugin that ships an empty hooks.json read "has hooks I did not read").
func emptyHookFile(root *formats.Node) bool {
	for _, m := range root.Members {
		if m.Key != "description" {
			return false
		}
	}
	return true
}

// hookMapUnread reports whether a hook map holds an entry the reader of records skips while the
// app may run it: a map that is not an object, an event that is not a list, a group that is not
// an object or has no list of handlers (flat: a handler may stand in place of a group), a handler
// that is neither a command nor another handler the reader knows (otherHook), unless skipped says
// the app itself does not run its type. Such an entry used to leave a plugin "fine" with no
// word (a hook map wrapped once more inside plugin.json).
func hookMapUnread(events *formats.Node, flat bool, skipped func(typ string) bool) bool {
	if events == nil {
		return false
	}
	if events.Kind != formats.Object {
		return true
	}
	unread := false
	handler := func(h *formats.Node) {
		if _, _, ok := commandHook(h); ok {
			return
		}
		if _, _, ok := otherHook(h); ok {
			return
		}
		if typ, ok := h.Get("type").Str(); ok && skipped != nil && skipped(typ) {
			return
		}
		unread = true
	}
	events.Each(func(_ string, groups *formats.Node) {
		if groups.Kind != formats.Array {
			unread = true
			return
		}
		for _, group := range groups.Items {
			list := group.Get("hooks")
			switch {
			case group.Kind != formats.Object:
				unread = true
			case list != nil && list.Kind == formats.Array:
				for _, h := range list.Items {
					handler(h)
				}
			case flat:
				handler(group)
			default:
				unread = true
			}
		}
	})
	return unread
}

// moduleRel resolves the path of a module, written relative to its hook file, to a path relative
// to the plugin root; false for an absolute path, a drive or a scheme, or one that leaves the plugin.
func moduleRel(file, m string) (string, bool) {
	if strings.HasPrefix(m, "/") || strings.ContainsRune(m, ':') {
		return "", false
	}
	if !strings.HasPrefix(m, "./") {
		m = "./" + m
	}
	rel, ok := PluginRel(m)
	if !ok || rel == "" {
		return "", false
	}
	full, ok := PluginRel("./" + path.Join(path.Dir(file), rel))
	return full, ok && full != ""
}

// ModuleRecord is the hook record of a hooks module: base holds its file, scope and parent.
func ModuleRecord(rel string, base model.Extension) model.Extension {
	ext := base
	ext.Kind, ext.Module = model.KindHook, true
	ext.Name = sanitize.Line(path.Base(rel))
	return ext
}

// PluginServerDecls lists the MCP servers, LSP servers and monitors of a plugin: .mcp.json and
// plugin.json "mcpServers"; .lsp.json and plugin.json "lspServers"; monitors/monitors.json and
// plugin.json "experimental.monitors" (or "monitors"). Within each kind a later declaration of a
// name replaces the earlier one. Bundles (.mcpb, .dxt) and URLs are not read: that needs
// unpacking or the network.
func PluginServerDecls(manifest *formats.Node, read func(rel string) *formats.Node) []PluginServerDecl {
	var decls []PluginServerDecl
	addGroup := func() func(name string, entry *formats.Node, rel string) {
		index := map[string]int{}
		return func(name string, entry *formats.Node, rel string) {
			decl := PluginServerDecl{Name: name, Entry: entry, Rel: rel}
			if i, dup := index[name]; dup {
				decls[i] = decl
				return
			}
			index[name] = len(decls)
			decls = append(decls, decl)
		}
	}

	collectMCP := func(servers *formats.Node, rel string, put func(string, *formats.Node, string)) {
		servers.Each(func(name string, entry *formats.Node) {
			put(name, entry, rel)
		})
	}
	mcpPut := addGroup()
	const defaultMCP = ".mcp.json"
	if root := read(defaultMCP); root != nil {
		collectMCP(mcpServerMap(root), defaultMCP, mcpPut)
	}
	for _, item := range declared(manifest.Get("mcpServers")) {
		switch item.Kind {
		case formats.Object:
			collectMCP(item, PluginManifest, mcpPut)
		case formats.String:
			rel, ok := PluginRel(item.Text)
			if !ok || !strings.HasSuffix(rel, ".json") {
				continue
			}
			if root := read(rel); root != nil {
				collectMCP(mcpServerMap(root), rel, mcpPut)
			}
		}
	}

	hasLaunch := func(entry *formats.Node) bool {
		return entry != nil && entry.Kind == formats.Object && (entry.Get("command") != nil || entry.Get("url") != nil)
	}
	collectLSP := func(servers *formats.Node, rel string, put func(string, *formats.Node, string)) {
		servers.Each(func(name string, entry *formats.Node) {
			if hasLaunch(entry) {
				put(name, entry, rel)
			}
		})
	}
	lspMap := func(root *formats.Node) *formats.Node {
		if m := root.Get("lspServers"); m != nil && m.Kind == formats.Object {
			return m
		}
		if root != nil && root.Kind == formats.Object {
			return root
		}
		return nil
	}
	lspPut := addGroup()
	const defaultLSP = ".lsp.json"
	if root := read(defaultLSP); root != nil {
		collectLSP(lspMap(root), defaultLSP, lspPut)
	}
	for _, item := range declared(manifest.Get("lspServers")) {
		switch item.Kind {
		case formats.Object:
			collectLSP(item, PluginManifest, lspPut)
		case formats.String:
			rel, ok := PluginRel(item.Text)
			if !ok || !strings.HasSuffix(rel, ".json") {
				continue
			}
			if root := read(rel); root != nil {
				collectLSP(lspMap(root), rel, lspPut)
			}
		}
	}

	monPut := addGroup()
	unnamedMon := 0
	nextMonName := func(entry *formats.Node) string {
		if s, ok := entry.Get("name").Str(); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
		unnamedMon++
		if unnamedMon == 1 {
			return "monitor"
		}
		return "monitor #" + strconv.Itoa(unnamedMon)
	}
	var collectMonitors func(node *formats.Node, rel string, depth int)
	collectMonitors = func(node *formats.Node, rel string, depth int) {
		if node == nil || depth > 4 {
			return
		}
		switch node.Kind {
		case formats.String:
			subRel, ok := PluginRel(node.Text)
			if !ok || !strings.HasSuffix(subRel, ".json") {
				return
			}
			if root := read(subRel); root != nil {
				collectMonitors(root, subRel, depth+1)
			}
		case formats.Array:
			for _, it := range node.Items {
				collectMonitors(it, rel, depth+1)
			}
		case formats.Object:
			if hasLaunch(node) {
				monPut(nextMonName(node), node, rel)
				return
			}
			if m := node.Get("monitors"); m != nil {
				collectMonitors(m, rel, depth+1)
				return
			}
			node.Each(func(name string, entry *formats.Node) {
				if hasLaunch(entry) {
					monPut(name, entry, rel)
				}
			})
		}
	}
	const defaultMonitors = "monitors/monitors.json"
	if root := read(defaultMonitors); root != nil {
		collectMonitors(root, defaultMonitors, 0)
	}
	for _, monNode := range []*formats.Node{manifest.Path("experimental", "monitors"), manifest.Get("monitors")} {
		collectMonitors(monNode, PluginManifest, 0)
	}
	return decls
}

// PluginServersElsewhere reports a manifest that names MCP servers by an address or by a path that
// is not the plugin's own: servers purrmit does not read and no file of the plugin stands for.
func PluginServersElsewhere(manifest *formats.Node) bool {
	for _, item := range declared(manifest.Get("mcpServers")) {
		if s, ok := item.Str(); ok {
			if _, own := PluginRel(s); !own {
				return true
			}
		}
	}
	return false
}

// HookRecords turns a hook map into one record per program, as discovery does for a plugin's
// hooks. base supplies scope, file, parent and state.
func HookRecords(events *formats.Node, base model.Extension) []model.Extension {
	return hookRecords(events, base, false)
}

// PluginDescription is the author's description in a plugin manifest.
func PluginDescription(manifest *formats.Node) string { return descriptionOf(manifest) }

// PluginManifests are the places of a plugin's manifest in the apps purrmit reads, relative to
// the plugin root: Claude Code's, Codex's, Antigravity's, and a portable plugin's at the root.
var PluginManifests = []string{PluginManifest, ".codex-plugin/plugin.json", ".antigravity-plugin/plugin.json", "plugin.json"}

// declaredPartKeys are the keys of a manifest that may name files or folders of the plugin as its
// parts. Hooks are not among them: a hook file the plugin declares is read as hooks
// (ReadPluginHooks), and one that could not be read is said as such.
var declaredPartKeys = []string{"mcpServers", "lspServers", "commands", "agents", "skills", "outputStyles", "monitors"}

// maxDeclaredParts bounds the paths taken from one manifest.
const maxDeclaredParts = 256

// PluginDeclaredParts lists the files and folders a plugin's manifest names as its parts (servers
// files, commands, agents, skill folders, output styles, monitors), relative to the plugin root
// (PluginRel): a path, a list of paths, or a map whose entries are a path or carry one in
// "source". What it names is text the app reads as the plugin's, wherever it lies in the folder.
func PluginDeclaredParts(manifest *formats.Node) []string {
	var out []string
	for _, key := range declaredPartKeys {
		out = append(out, namedPaths(manifest.Get(key))...)
	}
	out = append(out, namedPaths(manifest.Path("experimental", "monitors"))...)
	return out[:min(len(out), maxDeclaredParts)]
}

// namedPaths are the paths one key of a manifest names.
func namedPaths(n *formats.Node) (out []string) {
	add := func(n *formats.Node) {
		s, ok := n.Str()
		if !ok || len(out) >= maxDeclaredParts {
			return
		}
		if rel, ok := LooseRel(strings.TrimSpace(s)); ok && rel != "" {
			out = append(out, rel)
		}
	}
	for _, item := range declared(n) {
		switch item.Kind {
		case formats.String:
			add(item)
		case formats.Object:
			item.Each(func(_ string, v *formats.Node) {
				add(v)
				add(v.Get("source"))
			})
		}
	}
	return out
}
