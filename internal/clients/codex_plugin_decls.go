package clients

import (
	"reflect"
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
)

// The servers and hooks of a Codex plugin that is not installed yet, read from files in memory by
// the rules the installed copy is read by (partReader): the same names, the same record builder,
// the same handlers. Paths are relative to the plugin root, with forward slashes.

// CodexPluginManifest is the path of a Codex plugin's own manifest, relative to the plugin root.
const CodexPluginManifest = ".codex-plugin/plugin.json"

// CodexPortableManifest is where a portable Codex plugin keeps its manifest instead.
const CodexPortableManifest = "plugin.json"

// CodexPortablePlugin tells a portable Codex plugin from any other folder with a plugin.json (many
// programs have one): it has a name and brings servers, hooks or services, by its manifest or by
// the files Codex reads them from. has reports a file of the folder.
func CodexPortablePlugin(manifest *formats.Node, has func(rel string) bool) bool {
	if name, ok := manifest.Get("name").Str(); !ok || name == "" {
		return false
	}
	for _, key := range []string{"mcpServers", "hooks", "apps"} {
		if manifest.Get(key) != nil {
			return true
		}
	}
	for _, rel := range []string{".mcp.json", "mcp.json", "hooks/hooks.json", codexAppsFile} {
		if has(rel) {
			return true
		}
	}
	return false
}

// codexAppsFile names services of a ChatGPT account a plugin connects; purrmit does not read it.
const codexAppsFile = ".app.json"

// CodexPluginParts is what a Codex plugin declares besides skills.
type CodexPluginParts struct {
	// Servers and Hooks hold their file (File) and no ID, scope or parent.
	Servers, Hooks []model.Extension
	// HooksUnread is true when a declared hook was not taken (see PluginHooks.Unread).
	HooksUnread bool
	// ServersUnread is true when the plugin names servers purrmit did not read: a bundle, an
	// address, a path that is not the plugin's own, a file that is missing or not JSON, or the
	// services of an account (codexAppsFile).
	ServersUnread bool
}

// ReadCodexPlugin reads the servers and hooks of a Codex plugin. manifestRel is the file manifest
// was read from.
func ReadCodexPlugin(manifest *formats.Node, manifestRel string, read PluginFile) CodexPluginParts {
	var out CodexPluginParts
	out.servers(manifest, manifestRel, read)
	out.hooks(manifest, manifestRel, read)
	if _, state := read(codexAppsFile); state != FileAbsent || manifest.Get("apps") != nil {
		out.ServersUnread = true
	}
	return out
}

// LooseRel resolves a path of a manifest that may leave out the leading "./", as Codex reads it. A
// check reads a Claude Code plugin's paths this way too: at worst it reads more than the app.
func LooseRel(p string) (string, bool) {
	if !strings.HasPrefix(p, "./") && p != "." && !strings.HasPrefix(p, "/") && !strings.ContainsRune(p, ':') {
		p = "./" + p
	}
	return PluginRel(p)
}

func (out *CodexPluginParts) servers(manifest *formats.Node, manifestRel string, read PluginFile) {
	var decls []PluginServerDecl
	index := map[string]int{}
	collect := func(servers *formats.Node, rel string) {
		if servers == nil {
			out.ServersUnread = true
			return
		}
		servers.Each(func(name string, entry *formats.Node) {
			d := PluginServerDecl{Name: name, Entry: entry, Rel: rel}
			if i, dup := index[name]; dup {
				decls[i] = d
				return
			}
			index[name] = len(decls)
			decls = append(decls, d)
		})
	}
	readFile := func(rel string, declared bool) {
		root, state := read(rel)
		switch {
		case state == FileAbsent:
			out.ServersUnread = out.ServersUnread || declared
		case state == FileUnread, root == nil:
			out.ServersUnread = true
		default:
			collect(mcpServerMap(root), rel)
		}
	}
	readFile(".mcp.json", false)
	readFile("mcp.json", false)
	for _, item := range declared(manifest.Get("mcpServers")) {
		switch item.Kind {
		case formats.Object:
			collect(item, manifestRel)
		case formats.String:
			rel, ok := LooseRel(item.Text)
			if !ok || !strings.HasSuffix(rel, ".json") {
				out.ServersUnread = true
				continue
			}
			readFile(rel, true)
		default:
			out.ServersUnread = true
		}
	}
	for _, d := range decls {
		ext, ok := codexServer(d.Name, d.Entry)
		if !ok {
			continue
		}
		ext.File = d.Rel
		out.Servers = append(out.Servers, ext)
	}
}

func (out *CodexPluginParts) hooks(manifest *formats.Node, manifestRel string, read PluginFile) {
	live := func(string, int, int) int { return handlerLive }
	emit := func(events *formats.Node, rel string) {
		if hookMapUnread(events, false, codexSkips) {
			out.HooksUnread = true
		}
		if events == nil || events.Kind != formats.Object {
			return
		}
		// A plugin is checked for whoever will install it: a handler may start one program on
		// Windows and another elsewhere, and both are what it brings.
		var taken []model.Extension
		for _, goos := range []string{"linux", "windows"} {
			all, _, _ := codexEventViews(goos, events, live)
			recs, capped := hookRecordsAt(all, model.Extension{File: rel}, false, nil, false, nil)
			out.HooksUnread = out.HooksUnread || capped
			for _, h := range recs {
				if !slices.ContainsFunc(taken, func(o model.Extension) bool {
					return o.Program == h.Program && reflect.DeepEqual(o.Events, h.Events)
				}) {
					taken = append(taken, h)
				}
			}
		}
		out.Hooks = append(out.Hooks, taken...)
	}
	readFile := func(rel string, declared bool) {
		root, state := read(rel)
		switch {
		case state == FileAbsent:
			out.HooksUnread = out.HooksUnread || declared
		case state == FileUnread, root == nil:
			out.HooksUnread = true
		case root.Kind == formats.Object && root.Get("hooks") == nil && emptyHookFile(root):
		case root.Kind != formats.Object || root.Get("hooks") == nil || root.Get("hooks").Kind != formats.Object:
			out.HooksUnread = true
		default:
			emit(root.Get("hooks"), rel)
		}
	}
	value := manifest.Get("hooks")
	if value == nil {
		readFile("hooks/hooks.json", false)
		return
	}
	for _, item := range declared(value) {
		switch item.Kind {
		case formats.Object:
			// An inline value is the event map, or the whole file with its wrapper.
			if wrapped := item.Get("hooks"); wrapped != nil && wrapped.Kind == formats.Object {
				item = wrapped
			}
			emit(item, manifestRel)
		case formats.String:
			rel, ok := LooseRel(item.Text)
			if !ok || !strings.HasSuffix(rel, ".json") {
				out.HooksUnread = true
				continue
			}
			readFile(rel, true)
		default:
			out.HooksUnread = true
		}
	}
}
