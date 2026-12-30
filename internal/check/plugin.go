package check

import (
	"context"
	"path"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/gitua-dev/purrmit/internal/access"
	"github.com/gitua-dev/purrmit/internal/checks"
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
	codexManifest      = clients.CodexPluginManifest
	claudeMarketplace  = ".claude-plugin/marketplace.json"
	codexMarketplace   = ".agents/plugins/marketplace.json"
	maxMarketplaceList = 200
)

// Plugin is what a check of a plugin found besides its parts.
type Plugin struct {
	// App is the app the plugin is made for (PluginClaudeCode, PluginCodex).
	App string
	// AlsoApp is the other app the same folder is a plugin for, "" when there is none; Only names
	// the app of every part (by its ID) that just one of the two apps takes.
	AlsoApp string
	Only    map[string]string
	// Marketplace is the name of the catalog that lists it ("" when none does); Entry the name the
	// catalog gives it. Together they make the app's install command.
	Marketplace string
	Entry       string
	// Repo is "<owner>/<repo>" of a GitHub link, the source of `/plugin marketplace add`.
	Repo string
	// PartsNotRead is true when the plugin names servers or services purrmit does not read (a
	// bundle, an address, the services of an account): they are unknown, not absent.
	PartsNotRead bool
	// HooksNotRead is true when the plugin has a hook file purrmit could not turn into hooks (a
	// shape it does not read yet, such as code modules): its hooks are unknown, not absent.
	HooksNotRead bool
	// AgentFiles are the Markdown files of the plugin's agents and commands, SkillFiles the
	// SKILL.md of each of its skills, relative to the plugin root.
	AgentFiles []string
	SkillFiles []string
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
	// also is the same folder as a plugin of the other app.
	also *pluginRef
}

// pluginRefs holds the plugins of a bundle while they are looked for: folder, then app.
type pluginRefs map[string]map[string]*pluginRef

// of is the plugin of an app in a folder, added when it is not there yet.
func (refs pluginRefs) of(dir, app string) *pluginRef {
	if refs[dir] == nil {
		refs[dir] = map[string]*pluginRef{}
	}
	if refs[dir][app] == nil {
		refs[dir][app] = &pluginRef{app: app}
	}
	return refs[dir][app]
}

// merged gives each folder one plugin. A folder made for both apps is one plugin of Claude Code
// that is also one of Codex, or the other way round when only the catalog of Codex lists it.
func (refs pluginRefs) merged() map[string]*pluginRef {
	out := map[string]*pluginRef{}
	for dir, apps := range refs {
		first, second := apps[PluginClaudeCode], apps[PluginCodex]
		switch {
		case first == nil:
			first, second = second, nil
		case second != nil && first.marketplace == "" && second.marketplace != "":
			first, second = second, first
		}
		first.also = second
		out[dir] = first
	}
	return out
}

// pluginDirs finds the plugins of a bundle: folders with a manifest (read or unread), and the
// folders catalogs list. The key is the folder.
func pluginDirs(b *model.Bundle) map[string]*pluginRef {
	out := pluginRefs{}
	addManifest := func(p string) {
		for _, m := range []struct{ file, app string }{{clients.PluginManifest, PluginClaudeCode}, {codexManifest, PluginCodex}} {
			if dir, ok := strings.CutSuffix(p, m.file); ok && (dir == "" || strings.HasSuffix(dir, "/")) {
				out.of(strings.TrimSuffix(dir, "/"), m.app)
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
		if path.Base(f.Path) == clients.CodexPortableManifest && portablePlugin(b, f) {
			out.of(strings.TrimSuffix(strings.TrimSuffix(f.Path, clients.CodexPortableManifest), "/"), PluginCodex)
		}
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
	return out.merged()
}

// portablePlugin reports a plugin.json that makes its folder a portable Codex plugin. A folder
// whose name starts with a dot belongs to an app (.claude-plugin, .cursor-plugin): its plugin.json
// describes the folder above.
func portablePlugin(b *model.Bundle, f model.BundleFile) bool {
	dir := path.Dir(f.Path)
	if dir != "." && strings.HasPrefix(path.Base(dir), ".") {
		return false
	}
	doc, err := formats.Parse(f.Data, formats.JSON)
	if err != nil {
		return false
	}
	return clients.CodexPortablePlugin(doc.Root, func(rel string) bool {
		rel = path.Join(dir, rel)
		return b.File(rel) != nil || unreadAt(b, rel)
	})
}

// readMarketplace adds the plugins a catalog lists with a folder of the same bundle. A plugin
// another repository or a registry serves is not followed: that would be a check of another link.
func readMarketplace(data []byte, app, at string, out pluginRefs) {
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
		ref := out.of(dir, app)
		if ref.entryNode == nil {
			ref.entryNode = entry
		}
		if ref.marketplace == "" {
			rawName, _ := entry.Get("name").Str()
			ref.marketplace, ref.entry, ref.rawEntry = sanitize.Line(market), sanitize.Line(name), rawName
		}
	}
}

// pluginCheck checks a plugin with its parts.
func pluginCheck(ctx context.Context, e *env.Env, c *fetch.Client, o *origin, bundle *model.Bundle, t thing, progress func(Step)) (*Report, error) {
	full := o.full(t.dir)
	sub := partOf(bundle, t.dir)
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
	made := []pluginMade{madeFor(sub, ref, read)}
	if ref.also != nil {
		made = append(made, madeFor(sub, ref.also, read))
	}
	manifest := made[0].manifest
	if manifest == nil && len(made) > 1 {
		manifest = made[1].manifest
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
	plugin := &Plugin{App: ref.app, Marketplace: ref.marketplace, Entry: ref.entry}
	if ref.also != nil {
		plugin.AlsoApp, plugin.Only = ref.also.app, map[string]string{}
	}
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
	takenBy := map[string][]string{} // the apps that take a skill folder
	var skillDirs, declaredParts []string
	for _, m := range made {
		dirs, unread := pluginSkillDirs(sub, m.manifest)
		plugin.PartsNotRead = plugin.PartsNotRead || unread || m.unread
		for _, dir := range dirs {
			if takenBy[dir] == nil {
				skillDirs = append(skillDirs, dir)
			}
			takenBy[dir] = append(takenBy[dir], m.app)
		}
		declaredParts = append(declaredParts, clients.PluginDeclaredParts(m.manifest)...)
	}
	for _, dir := range skillDirs {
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
		if len(made) > 1 && len(takenBy[dir]) == 1 {
			plugin.Only[parts[len(parts)-1].ID] = takenBy[dir][0]
		}
	}
	readFile := func(rel string) (*formats.Node, clients.FileState) {
		switch {
		case sub.File(rel) != nil:
			return read(rel), clients.FilePresent
		case sub.BehindUnfollowed(rel), unreadAt(sub, rel):
			return nil, clients.FileUnread
		}
		return nil, clients.FileAbsent
	}
	usedIDs := map[string]bool{}
	// of holds the parts of each app that are no skills, to tell what both apps take alike.
	of := map[int]string{}
	both := map[int]bool{}
	addPart := func(app, kind, name string, part model.Extension) {
		for i, by := range of {
			if by != app && !both[i] && samePart(&parts[i], &part) {
				both[i] = true
				return
			}
		}
		of[len(parts)] = app
		partID := id + "#" + kind + ":" + name
		for n := 2; usedIDs[partID]; n++ {
			partID = id + "#" + kind + ":" + name + "#" + strconv.Itoa(n)
		}
		usedIDs[partID] = true
		part.ID, part.Scope, part.Parent = partID, model.ScopePlugin, id
		// A part its own file switches off is one switch away from running: it is judged as on.
		if part.State == model.StateDisabled {
			part.State = 0
		}
		parts = append(parts, part)
	}
	for _, m := range made {
		switch m.app {
		case PluginCodex:
			decl := clients.ReadCodexPlugin(m.manifest, m.rel, readFile)
			for _, h := range decl.Hooks {
				addPart(m.app, "hook", h.File+":"+h.Name, h)
			}
			for _, s := range decl.Servers {
				addPart(m.app, "server", s.Name, s)
			}
			plugin.HooksNotRead = plugin.HooksNotRead || decl.HooksUnread
			plugin.PartsNotRead = plugin.PartsNotRead || decl.ServersUnread
		case PluginClaudeCode:
			decl := clients.ReadPluginHooks(m.manifest, readFile, nil)
			for _, src := range decl.Sources {
				for _, h := range clients.HookRecords(src.Node, model.Extension{File: src.Rel}) {
					addPart(m.app, "hook", src.Rel+":"+h.Name, h)
				}
			}
			for _, rel := range decl.Modules {
				addPart(m.app, "module", rel, clients.ModuleRecord(rel, model.Extension{File: rel}))
			}
			plugin.HooksNotRead = plugin.HooksNotRead || decl.Unread
			for _, decl := range clients.PluginServerDecls(m.manifest, read) {
				s, ok := clients.ServerEntry(decl.Name, decl.Entry, clients.HasDollarBraceRef)
				if !ok {
					continue
				}
				s.File = decl.Rel
				addPart(m.app, "server", decl.Name, s)
			}
			plugin.PartsNotRead = plugin.PartsNotRead || clients.PluginServersElsewhere(m.manifest)
		}
	}
	// Another app starts nothing by itself from the texts of a plugin.
	starts := &model.Starts{}
	commandStarts := starts
	if at := slices.IndexFunc(made, func(m pluginMade) bool { return m.app == PluginClaudeCode }); at >= 0 {
		starts, commandStarts = nil, clients.MarkPluginStarts(sub, clients.DeclaresOf(made[at].manifest), skillDirs, hooksOf(parts))
	} else {
		clients.MarkPluginStarts(sub, &model.PluginDeclares{}, nil, hooksOf(parts))
	}
	for i, dir := range skillDirs {
		parts[i].Bundle = clients.CarryMarks(sub, parts[i].Bundle, dir)
	}
	if len(made) > 1 {
		for i, app := range of {
			if !both[i] {
				plugin.Only[parts[i].ID] = app
			}
		}
	}
	ownedDirs := make([]string, 0, len(owned))
	for dir := range owned {
		ownedDirs = append(ownedDirs, dir)
	}
	own := inventory.PluginFiles(sub, ownedDirs, declaredParts)
	for _, dir := range skillDirs {
		plugin.SkillFiles = append(plugin.SkillFiles, joinPath(dir, clients.SkillFile))
	}
	plugin.AgentFiles = agentFiles(sub, plugin.SkillFiles, made)
	// The programs its servers and hooks start are what the plugin does.
	markPluginEntries(sub, own, partEntries(parts))
	markUnreadPluginParts(bundle, t.dir, sub, own, declaredParts, o.cut)
	for i := range parts {
		parts[i].Starts = starts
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
		HooksNotRead: plugin.HooksNotRead, Starts: commandStarts,
	})
	if sanitize.HasHidden(rawName) {
		hiddenNames = append([]string{rawName}, hiddenNames...)
		addHiddenCharsFinding(&r.Ext, made[0].rel)
		r.Ext.Judgement = verdict.Check(&r.Ext)
	}
	if plugin.PartsNotRead && !slices.ContainsFunc(r.Ext.Findings, func(f model.Finding) bool { return f.ID == checks.PartsNotRead }) {
		r.Ext.Findings = append(r.Ext.Findings, model.Finding{ID: checks.PartsNotRead, Outcome: model.OutcomeWorthALook})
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
	if err := r.checkPackages(ctx, e, c, progress); err != nil {
		return nil, err
	}
	return o.finish(ctx, e, c, r, progress)
}

func hooksOf(parts []model.Extension) (hooks []model.Extension) {
	for _, p := range parts {
		if p.Kind == model.KindHook {
			hooks = append(hooks, p)
		}
	}
	return hooks
}

// pluginMade is a plugin as one app reads it: its manifest and the file that is.
type pluginMade struct {
	app      string
	manifest *formats.Node
	rel      string
	// unread is true when the manifest is there and could not be read: what it names is unknown.
	unread bool
}

// madeFor finds the manifest an app takes: the first of its files that is there, with what the entry of
// the catalog adds to it in Claude Code, else that entry.
func madeFor(sub *model.Bundle, ref *pluginRef, read func(rel string) *formats.Node) pluginMade {
	files, catalog := []string{clients.PluginManifest}, claudeMarketplace
	if ref.app == PluginCodex {
		files, catalog = []string{codexManifest, clients.CodexPortableManifest}, codexMarketplace
	}
	for _, rel := range files {
		if sub.File(rel) == nil && !unreadAt(sub, rel) {
			continue
		}
		if m := read(rel); m != nil {
			if ref.app == PluginClaudeCode {
				m = clients.PluginWithEntry(m, ref.entryNode)
			}
			return pluginMade{app: ref.app, manifest: m, rel: rel}
		}
		return pluginMade{app: ref.app, manifest: ref.entryNode, rel: rel, unread: true}
	}
	return pluginMade{app: ref.app, manifest: ref.entryNode, rel: catalog}
}

// samePart reports a server or hook two apps read from one plugin alike: the same name, started
// the same way on the same events. Anything else about it is judged from these.
func samePart(a, b *model.Extension) bool {
	return a.Kind == b.Kind && a.Name == b.Name && a.Program == b.Program && a.Handler == b.Handler &&
		reflect.DeepEqual(a.Launch, b.Launch) && reflect.DeepEqual(a.Remote, b.Remote) && reflect.DeepEqual(a.Events, b.Events)
}

// pluginSkillDirs lists the skill folders of a plugin, relative to its root (clients.PluginSkills).
// unread is true when the manifest names a place purrmit does not read.
func pluginSkillDirs(sub *model.Bundle, manifest *formats.Node) (dirs []string, unread bool) {
	d := clients.DeclaresOf(manifest)
	var files []string
	for _, f := range sub.Files {
		// The rest of the check takes the file by its usual name.
		if name := path.Base(f.Path); name == clients.SkillFile || !strings.EqualFold(name, clients.SkillFile) {
			files = append(files, f.Path)
		}
	}
	return clients.PluginSkills(d, files), d.Elsewhere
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
