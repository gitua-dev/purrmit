package clients

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// Plugins of OpenCode in folders (a .js file and a folder with tui.js in
// ~/.config/opencode/plugins/ were not listed). Read on 2026-12-05 in github.com/sst/opencode, dev at b1134be:
//   - packages/core/src/plugin/source-directory.ts looks into "plugin" and "plugins" of every
//     config folder and takes every file ending in .ts or .js and every folder right inside,
//     links included;
//   - the config folders (packages/core/src/config/discovery.ts): the global one,
//     ~/.config/opencode, the system one, and the .opencode folder of the working folder and of
//     every folder above it (FSUtil.up, packages/util/src/fs-util.ts, walks to the root of the
//     file system). purrmit walks up to the repository root (the first folder with a .git) or
//     to the home folder, whichever comes first, and never above the home folder: it reads only
//     the user's own places;
//   - a file found there is loaded as it is; a folder only when it has an entry point
//     (packages/core/src/config/plugin/source.ts, scan: `entrypoints.server ?? entrypoints.gui`,
//     else the folder is dropped; packages/plugin/src/host.ts, resolve). With a package.json that
//     has a string "name" and an "exports" field, the entry points are the exports "./server" or
//     ".", "./tui", "./gui-experimental"; without, the files server.*, index.*, tui.* and
//     gui-experimental.cjs/.js at the folder's root, where * is an extension the module resolver
//     tries (packages/util/src/runtime/import.node.ts: .ts .tsx .js .jsx .mts .mjs .cts .cjs). The
//     entry point must stay inside the folder. "main" of package.json is not read for a local
//     folder. A folder with only a TUI entry point is the TUI's plugin (the server scan leaves it
//     to the TUI): it is still a plugin of OpenCode and is listed. An empty folder, or one
//     without any of these, is not a plugin.
//
// The docs say the same with the plural name only (opencode.ai/docs/plugins "Discover", and the
// V1 page: ".opencode/plugins/" and "~/.config/opencode/plugins/"). Not read: plugins named in the
// "plugins" (V1: "plugin") list of opencode.json, which are npm packages or folders anywhere.

// openCodePluginExts are the files OpenCode loads as plugins.
var openCodePluginExts = []string{".ts", ".js"}

// openCodeEntryExts are the extensions the module resolver tries for an entry point.
var openCodeEntryExts = []string{".ts", ".tsx", ".js", ".jsx", ".mts", ".mjs", ".cts", ".cjs"}

// openCodePlugins lists the plugins of every plugin folder of OpenCode. What a plugin can do is
// in its code, which purrmit does not run: the record has no parts, and its access is what the
// reference knows of its name, else unknown.
func openCodePlugins(ctx *Context) {
	n := 0
	seen := map[string]bool{}
	for _, scope := range []string{"user", "project", "managed"} {
		paths, spec := ctx.Paths("plugins", scope)
		if scope == "project" {
			paths = append(paths, openCodeAncestorPaths(ctx, paths)...)
		}
		for _, dir := range paths {
			if seen[dir] {
				continue
			}
			seen[dir] = true
			entries, err := ctx.Env.ReadDir(dir)
			switch {
			case errors.Is(err, fs.ErrNotExist):
				ctx.look(dir, LookMissing)
				continue
			case err != nil:
				ctx.look(dir, LookUnreadable)
				continue
			}
			ctx.look(dir, LookFound)
			for _, entry := range entries {
				if n >= maxClaudePlugins {
					return
				}
				path := filepath.Join(dir, entry.Name())
				name, ok := openCodePluginName(ctx, entry, path)
				if !ok {
					continue
				}
				n++
				ext := model.Extension{Kind: model.KindPlugin, Name: sanitize.Line(name), AppKey: sanitize.Line(name), Scope: spec.ParseScope(), File: path}
				if ext.Scope == model.ScopeProject {
					ext.Project = ctx.Env.Cwd
				}
				ctx.Add(ext)
			}
		}
	}
}

// openCodeAncestorPaths returns the plugin folders of the project's .opencode folders above the
// working folder: each path of the working folder (paths, from the data file) moved to every
// folder above it, nearest first, up to the repository root or the home folder (see the top of
// the file). Nothing when the working folder is not inside the home folder.
func openCodeAncestorPaths(ctx *Context, paths []string) []string {
	e := ctx.Env
	cwd, home := filepath.Clean(e.Cwd), filepath.Clean(e.Home)
	if cwd == "" || home == "" || cwd == home || !strings.HasPrefix(cwd, home+string(filepath.Separator)) {
		return nil
	}
	var rels []string
	for _, p := range paths {
		if rel, err := filepath.Rel(cwd, p); err == nil && !strings.HasPrefix(rel, "..") {
			rels = append(rels, rel)
		}
	}
	var out []string
	for dir := cwd; !e.Exists(filepath.Join(dir, ".git")) && dir != home; {
		dir = filepath.Dir(dir)
		for _, rel := range rels {
			out = append(out, filepath.Join(dir, rel))
		}
	}
	return out
}

// openCodePluginName says whether an entry of a plugin folder is a plugin and gives its name: a
// .ts or .js file without its extension, a folder with an entry point (OpenCodePluginEntry) by its
// name. A link counts as what it leads to.
func openCodePluginName(ctx *Context, entry fs.DirEntry, path string) (string, bool) {
	name := entry.Name()
	isDir := entry.IsDir()
	if entry.Type()&fs.ModeSymlink != 0 {
		info, err := ctx.Env.Stat(path)
		if err != nil {
			return "", false
		}
		isDir = info.IsDir()
	}
	if isDir {
		return name, name != "" && OpenCodePluginEntry(ctx.Env, path) != ""
	}
	for _, ext := range openCodePluginExts {
		if strings.HasSuffix(name, ext) && len(name) > len(ext) {
			return strings.TrimSuffix(name, ext), true
		}
	}
	return "", false
}

// OpenCodePluginEntry returns the entry point OpenCode finds in a plugin folder (see the top of
// the file), "" when there is none and the folder is no plugin. With a package.json that decides
// by its "exports", that file is part of the entry too (a copy of the folder needs both).
func OpenCodePluginEntry(e *env.Env, dir string) string {
	if data, err := e.ReadFile(filepath.Join(dir, "package.json")); err == nil {
		if doc, err := formats.Parse(data, formats.JSON); err == nil && doc.Root.Kind == formats.Object {
			_, named := doc.Root.Get("name").Str()
			if exports := doc.Root.Get("exports"); named && exports != nil {
				for _, sub := range []string{"./server", ".", "./tui", "./gui-experimental"} {
					for _, target := range openCodeExportTargets(exports, sub) {
						if sub == "./gui-experimental" && !strings.HasSuffix(target, ".js") && !strings.HasSuffix(target, ".cjs") {
							continue
						}
						if p := openCodeEntryFile(e, dir, target); p != "" {
							return p
						}
					}
				}
				return ""
			}
		}
	}
	for _, base := range []string{"server", "index", "tui"} {
		for _, ext := range openCodeEntryExts {
			if p := openCodeEntryFile(e, dir, base+ext); p != "" {
				return p
			}
		}
	}
	if p := openCodeEntryFile(e, dir, "gui-experimental.cjs"); p != "" {
		return p
	}
	return openCodeEntryFile(e, dir, "gui-experimental.js")
}

// openCodeEntryFile returns the path of a file named relative to a plugin folder when it exists
// and stays inside the folder once links are followed, else "".
func openCodeEntryFile(e *env.Env, dir, rel string) string {
	path := filepath.Join(dir, filepath.FromSlash(rel))
	info, err := e.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	if root, real := e.RealPath(dir), e.RealPath(path); !strings.HasPrefix(real, root+string(filepath.Separator)) {
		return ""
	}
	return path
}

// openCodeExportTargets returns the files the "exports" of a package.json may give for one
// subpath ("." or "./server"): a string is the "." export; an object whose keys start with "."
// maps subpaths (a key with one "*" is a pattern); any other object holds conditions for ".".
// Every string under the chosen value counts (purrmit does not pick a condition, any of them may
// be the one the runtime takes); targets leading out of the package (not "./…") are left out.
func openCodeExportTargets(exports *formats.Node, sub string) []string {
	var value *formats.Node
	star := ""
	switch {
	case exports.Kind == formats.String:
		if sub == "." {
			value = exports
		}
	case exports.Kind == formats.Object && len(exports.Members) > 0 && strings.HasPrefix(exports.Members[0].Key, "."):
		value = exports.Get(sub)
		for _, m := range exports.Members {
			if value != nil {
				break
			}
			if pre, post, ok := strings.Cut(m.Key, "*"); ok && len(sub) >= len(pre)+len(post) && strings.HasPrefix(sub, pre) && strings.HasSuffix(sub, post) {
				value, star = m.Value, sub[len(pre):len(sub)-len(post)]
			}
		}
	case exports.Kind == formats.Object || exports.Kind == formats.Array:
		if sub == "." {
			value = exports
		}
	}
	var out []string
	var walk func(n *formats.Node, depth int)
	walk = func(n *formats.Node, depth int) {
		if n == nil || depth > 8 || len(out) >= 32 {
			return
		}
		switch n.Kind {
		case formats.String:
			if t := strings.ReplaceAll(n.Text, "*", star); strings.HasPrefix(t, "./") && !strings.Contains(t, "..") {
				out = append(out, t)
			}
		case formats.Array:
			for _, item := range n.Items {
				walk(item, depth+1)
			}
		case formats.Object:
			for _, m := range n.Members {
				walk(m.Value, depth+1)
			}
		}
	}
	walk(value, 0)
	return out
}
