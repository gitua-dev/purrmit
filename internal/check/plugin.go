package check

import (
	"context"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/gitua-dev/purrmit/internal/access"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/fetch"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// A plugin link names a folder with a plugin manifest or a plugin whose
// catalog (marketplace.json) entry names a folder in the same repository. It is checked with its
// parts, the way discovery reads an installed copy: every file once, the skills, hooks and servers
// as records of their own. purrmit does not install plugins; the report says how the app does.

// Plugin apps.
const (
	PluginClaudeCode = "Claude Code"
	PluginCodex      = "Codex"
)

const (
	codexManifest      = ".codex-plugin/plugin.json"
	claudeMarketplace  = ".claude-plugin/marketplace.json"
	codexMarketplace   = ".agents/plugins/marketplace.json"
	maxMarketplaceList = 200
)

// Plugin is what a check of a plugin found besides its parts.
type Plugin struct {
	// App is the app the plugin is made for (PluginClaudeCode, PluginCodex).
	App string
	// Marketplace is the name of the catalog that lists it ("" when none does); Entry the name the
	// catalog gives it. Together they make the app's install command.
	Marketplace string
	Entry       string
	// Repo is "<owner>/<repo>" of a GitHub link, the source of `/plugin marketplace add`.
	Repo string
	// PartsNotRead is true when the parts other than skills were not read (a Codex plugin).
	PartsNotRead bool
	// HooksNotRead is true when the plugin has a hook file purrmit could not turn into hooks (a
	// shape it does not read yet, such as code modules): its hooks are unknown, not absent.
	HooksNotRead bool
}

// pluginRef is a plugin thing of a bundle: the app, and the catalog entry that lists it.
type pluginRef struct {
	app         string
	marketplace string
	entry       string
	// manifest is the catalog entry when the plugin has no manifest of its own (Claude Code reads
	// the entry as the manifest then).
	entryNode *formats.Node
	rawEntry  string
}

// pluginDirs finds the plugins of a bundle: folders with a manifest (read or unread), and the
// folders catalogs list. The key is the folder.
func pluginDirs(b *model.Bundle) map[string]*pluginRef {
	out := map[string]*pluginRef{}
	addManifest := func(p string) {
		for _, m := range []struct{ file, app string }{{clients.PluginManifest, PluginClaudeCode}, {codexManifest, PluginCodex}} {
			if dir, ok := strings.CutSuffix(p, m.file); ok && (dir == "" || strings.HasSuffix(dir, "/")) {
				dir = strings.TrimSuffix(dir, "/")
				if out[dir] == nil {
					out[dir] = &pluginRef{app: m.app}
				}
			}
		}
	}
	for _, f := range b.Files {
		addManifest(f.Path)
	}
	for _, u := range b.Unread {
		addManifest(u.Path)
	}
	for _, f := range b.Files {
		var app string
		var at string
		switch {
		case f.Path == claudeMarketplace || strings.HasSuffix(f.Path, "/"+claudeMarketplace):
			app, at = PluginClaudeCode, strings.TrimSuffix(strings.TrimSuffix(f.Path, claudeMarketplace), "/")
		case f.Path == codexMarketplace || strings.HasSuffix(f.Path, "/"+codexMarketplace):
			app, at = PluginCodex, strings.TrimSuffix(strings.TrimSuffix(f.Path, codexMarketplace), "/")
		default:
			continue
		}
		readMarketplace(f.Data, app, at, out)
	}
	return out
}

// readMarketplace adds the plugins a catalog lists with a folder of the same bundle. A plugin
// another repository or a registry serves is not followed: that would be a check of another link.
func readMarketplace(data []byte, app, at string, out map[string]*pluginRef) {
	doc, err := formats.Parse(data, formats.JSON)
	if err != nil || doc.Root == nil {
		return
	}
	root := doc.Root
	market := firstStr(root, "name")
	pluginRoot := firstStr(root.Get("metadata"), "pluginRoot")
	list := root.Get("plugins")
	if list == nil || list.Kind != formats.Array {
		return
	}
	for i, entry := range list.Items {
		if i >= maxMarketplaceList {
			return
		}
		name := firstStr(entry, "name")
		var rel string
		src := entry.Get("source")
		switch {
		case src == nil:
			continue
		case src.Kind == formats.String:
			rel = src.Text
			if !strings.HasPrefix(rel, "./") && rel != "." && pluginRoot != "" {
				// A bare name sits under metadata.pluginRoot.
				rel = strings.TrimSuffix(pluginRoot, "/") + "/" + rel
			}
		case firstStr(src, "source") == "local":
			rel = firstStr(src, "path")
		default:
			continue
		}
		if !strings.HasPrefix(rel, "./") && rel != "." {
			rel = "./" + rel
		}
		dir, ok := clients.PluginRel(rel)
		if !ok {
			continue
		}
		dir = joinPath(at, dir)
		ref := out[dir]
		if ref == nil {
			ref = &pluginRef{app: app, entryNode: entry}
			out[dir] = ref
		}
		if ref.marketplace == "" && ref.app == app {
			rawName, _ := entry.Get("name").Str()
			ref.marketplace, ref.entry, ref.rawEntry = sanitize.Line(market), sanitize.Line(name), rawName
		}
	}
}

// pluginCheck checks a plugin with its parts.
func pluginCheck(ctx context.Context, e *env.Env, c *fetch.Client, o *origin, bundle *model.Bundle, t thing, progress func(Step)) (*Report, error) {
	full := o.full(t.dir)
	sub := Narrow(bundle, t.dir)
	ref := t.plugin
	read := func(rel string) *formats.Node {
		f := sub.File(rel)
		if f == nil {
			return nil
		}
		doc, err := formats.Parse(f.Data, formats.JSON)
		if err != nil {
			return nil
		}
		return doc.Root
	}
	manifest := read(clients.PluginManifest)
	if ref.app == PluginCodex {
		manifest = read(codexManifest)
	}
	if manifest == nil {
		manifest = ref.entryNode
	}
	rawName, _ := manifest.Get("name").Str()
	if rawName == "" {
		rawName = ref.rawEntry
	}
	name := firstStr(manifest, "name")
	if name == "" {
		name = ref.entry
	}
	if name == "" {
		name = thingName(t, o.root(), full)
	}
	plugin := &Plugin{App: ref.app, Marketplace: ref.marketplace, Entry: ref.entry, PartsNotRead: ref.app == PluginCodex}
	if o.local == "" {
		plugin.Repo = o.link.Owner + "/" + o.link.Repo
	}

	// The parts. Skills keep their own files; whatever no skill holds is the plugin's own.
	address := o.address(full)
	id := "check:" + address
	var parts []model.Extension
	var hiddenNames []string
	var hiddenSkillParts []int
	owned := map[string]bool{}
	for _, dir := range pluginSkillDirs(sub, manifest) {
		skill := Narrow(sub, dir)
		meta, _, _ := clients.ParseSkill(skill.File(clients.SkillFile).Data)
		partName := strings.TrimSpace(meta.Name)
		if partName == "" {
			partName = path.Base(joinPath(full, dir))
		}
		if sanitize.HasHidden(meta.RawName) {
			hiddenNames = append(hiddenNames, meta.RawName)
			hiddenSkillParts = append(hiddenSkillParts, len(parts))
		}
		parts = append(parts, model.Extension{
			ID: id + "#skill:" + dir, Kind: model.KindSkill, Name: sanitize.Line(partName), Scope: model.ScopePlugin,
			Parent: id, Description: meta.Description, Bundle: skill,
		})
		owned[dir] = true
	}
	if ref.app == PluginClaudeCode {
		decl := clients.ReadPluginHooks(manifest, func(rel string) (*formats.Node, clients.FileState) {
			switch {
			case sub.File(rel) != nil:
				return read(rel), clients.FilePresent
			case sub.BehindUnfollowed(rel), unreadAt(sub, rel):
				return nil, clients.FileUnread
			}
			return nil, clients.FileAbsent
		}, nil)
		for _, src := range decl.Sources {
			base := model.Extension{File: src.Rel, Scope: model.ScopePlugin, Parent: id}
			for _, h := range clients.HookRecords(src.Node, base) {
				h.ID = id + "#hook:" + src.Rel + ":" + h.Name
				parts = append(parts, h)
			}
		}
		for _, rel := range decl.Modules {
			h := clients.ModuleRecord(rel, model.Extension{File: rel, Scope: model.ScopePlugin, Parent: id})
			h.ID = id + "#module:" + rel
			parts = append(parts, h)
		}
		plugin.HooksNotRead = decl.Unread
		usedServerIDs := map[string]bool{}
		for _, decl := range clients.PluginServerDecls(manifest, read) {
			s, ok := clients.ServerEntry(decl.Name, decl.Entry, clients.HasDollarBraceRef)
			if !ok {
				continue
			}
			partID := id + "#server:" + decl.Name
			for n := 2; usedServerIDs[partID]; n++ {
				partID = id + "#server:" + decl.Name + "#" + strconv.Itoa(n)
			}
			usedServerIDs[partID] = true
			s.ID, s.File, s.Scope, s.Parent = partID, decl.Rel, model.ScopePlugin, id
			parts = append(parts, s)
		}
	}
	ownedDirs := make([]string, 0, len(owned))
	for dir := range owned {
		ownedDirs = append(ownedDirs, dir)
	}
	declaredParts := clients.PluginDeclaredParts(manifest)
	own := inventory.PluginFiles(sub, ownedDirs, declaredParts)
	// The programs its servers and hooks start are what the plugin does.
	markPluginEntries(sub, own, partEntries(parts))
	markUnreadPluginParts(bundle, t.dir, sub, own, declaredParts, o.cut)
	for i := range parts {
		inventory.Examine(e, &parts[i])
	}
	for _, idx := range hiddenSkillParts {
		addHiddenCharsFinding(&parts[idx], clients.SkillFile)
	}
	for i := range parts {
		parts[i].Judgement = verdict.Check(&parts[i])
	}

	r := o.report(e, full, model.Extension{
		Kind: model.KindPlugin, Name: sanitize.Line(name), Description: clients.PluginDescription(manifest), Bundle: own,
		HooksNotRead: plugin.HooksNotRead,
	})
	if sanitize.HasHidden(rawName) {
		hiddenNames = append([]string{rawName}, hiddenNames...)
		manifestFile := clients.PluginManifest
		if ref.app == PluginCodex {
			manifestFile = codexManifest
		}
		if sub.File(manifestFile) == nil && ref.entryNode != nil {
			manifestFile = claudeMarketplace
			if ref.app == PluginCodex {
				manifestFile = codexMarketplace
			}
		}
		addHiddenCharsFinding(&r.Ext, manifestFile)
		r.Ext.Judgement = verdict.Check(&r.Ext)
	}
	r.HiddenNames = append(r.HiddenNames, hiddenNames...)
	r.FilesRead = len(sub.Files)
	r.Unread = sub.Unread
	r.Parts = parts
	r.Plugin = plugin
	partRefs := make([]*model.Extension, len(parts))
	for i := range parts {
		partRefs[i] = &r.Parts[i]
	}
	r.Ext.Access = access.Plugin(r.Ext.Access, partRefs)
	if o.link.Via != fetch.ViaNone {
		r.GitHub = sanitize.Line(o.pinned(full))
	}
	return o.finish(ctx, e, c, r, progress)
}

// pluginSkillDirs lists the skill folders of a plugin, relative to its root, as the app reads them:
// the skill folders under skills/ and every folder plugin.json names (a named folder may be one
// skill itself), and a SKILL.md at the root when there is neither a skills/ folder nor a "skills"
// key. Each folder once, outermost only.
func pluginSkillDirs(sub *model.Bundle, manifest *formats.Node) []string {
	seen := map[string]bool{}
	var out []string
	add := func(dir string) {
		for _, d := range out {
			if d == dir || d != "" && strings.HasPrefix(dir, d+"/") {
				return
			}
		}
		if !seen[dir] {
			seen[dir] = true
			out = append(out, dir)
		}
	}
	hasSkillsDir := false
	for _, base := range clients.PluginSkillDirs(manifest) {
		in := Narrow(sub, base)
		if base == "skills" && len(in.Files) > 0 {
			hasSkillsDir = true
		}
		for _, dir := range SkillFolders(in) {
			add(joinPath(base, dir))
		}
	}
	if manifest.Get("skills") == nil && !hasSkillsDir && sub.File(clients.SkillFile) != nil {
		add("")
	}
	return out
}

// unreadAt reports a path of a bundle that is there and was not read, or lies in a folder that
// was not read: a file the plugin may hold, as opposed to one it does not have.
func unreadAt(b *model.Bundle, p string) bool {
	if b == nil {
		return false
	}
	p = strings.TrimSuffix(p, "/")
	for _, u := range b.Unread {
		dir := strings.TrimSuffix(u.Path, "/")
		if u.Path == p || dir == p || strings.HasPrefix(p, dir+"/") {
			return true
		}
	}
	return false
}

// markUnreadPluginParts records Parts on unread entries when a plugin's folder read zero files or
// when a part named by its manifest was not read (in a skipped folder, version control read aside,
// behind an unfollowed link or past a cut).
func markUnreadPluginParts(bundle *model.Bundle, pluginDir string, sub, own *model.Bundle, declared []string, cut bool) {
	addUnread := func(u model.UnreadEntry) {
		own.Unread = append(own.Unread, u)
		if sub != nil && sub != own {
			sub.Unread = append(sub.Unread, u)
		}
	}
	if len(sub.Files) == 0 {
		marked := false
		for i := range own.Unread {
			if own.Unread[i].CouldChange() {
				marked = true
			}
		}
		if !marked {
			if u, ok := unreadCovering(bundle, pluginDir); ok {
				u.Part, u.Parts = true, true
				addUnread(u)
			} else {
				reason := model.UnreadFailed
				more := false
				switch {
				case pluginDir != "" && inSkippedOrMetadata(pluginDir):
					reason = model.UnreadSkippedFolder
				case sub.Truncated || cut:
					reason = model.UnreadLimit
					more = true
				}
				addUnread(model.UnreadEntry{Path: "./", Reason: reason, Files: 1, More: more, Part: true, Parts: true})
			}
		}
	}
	for _, rel := range declared {
		if hasReadFile(sub, rel) || unreadAt(sub, rel) || sub.BehindUnfollowed(rel) {
			continue
		}
		if inSkippedOrMetadata(rel) || hasViewAt(bundle, pluginDir, rel) || sub.Truncated || cut {
			reason := model.UnreadSkippedFolder
			more := false
			if sub.Truncated || cut {
				reason = model.UnreadLimit
				more = true
			}
			addUnread(model.UnreadEntry{Path: rel, Reason: reason, Files: 1, More: more, Part: true, Parts: true})
		}
	}
	sort.SliceStable(own.Unread, func(i, j int) bool { return own.Unread[i].Path < own.Unread[j].Path })
	if sub != nil && sub != own {
		sort.SliceStable(sub.Unread, func(i, j int) bool { return sub.Unread[i].Path < sub.Unread[j].Path })
	}
}

// unreadCovering returns the entry not read that is the folder dir or one of its parents.
func unreadCovering(b *model.Bundle, dir string) (model.UnreadEntry, bool) {
	if b == nil || dir == "" {
		return model.UnreadEntry{}, false
	}
	for _, u := range b.Unread {
		uDir := strings.TrimSuffix(u.Path, "/")
		if uDir == dir || strings.HasPrefix(dir, uDir+"/") {
			return u, true
		}
	}
	return model.UnreadEntry{}, false
}

// hasReadFile reports a file read at rel or under it; with rel empty, any file read.
func hasReadFile(b *model.Bundle, rel string) bool {
	if b == nil {
		return false
	}
	if rel == "" {
		return len(b.Files) > 0
	}
	for _, f := range b.Files {
		if f.Path == rel || strings.HasPrefix(f.Path, rel+"/") {
			return true
		}
	}
	return false
}

// hasViewAt reports a byte view of the bundle at rel of the plugin at pluginDir, or under it.
func hasViewAt(b *model.Bundle, pluginDir, rel string) bool {
	if b == nil {
		return false
	}
	full := joinPath(pluginDir, rel)
	for _, v := range b.Views {
		if v.Path == full || strings.HasPrefix(v.Path, full+"/") {
			return true
		}
	}
	return false
}
