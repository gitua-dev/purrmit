package check

import (
	"path"
	"sort"
	"strings"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/textfile"
)

// The program a manifest starts is what a server does. A bundled file that was not read is
// common and stays a qualified "in what I read"; the program itself not read, or read only in
// part, is a finding (model.UnreadEntry.Entry, checks.ProgramNotRead).

// maxEntries bounds the entry paths taken from one manifest.
const maxEntries = 64

// packageEntries lists the files the package.json or pyproject.toml at the root of a bundle
// starts: package.json "bin", "main" (or a folder's index.js, or the default index.js) and
// "exports"; pyproject.toml [project.scripts] and [project.gui-scripts]. Relative to the bundle,
// cleaned; a path that leaves the bundle is none.
func packageEntries(b *model.Bundle) []string {
	var out []string
	seen := map[string]bool{}
	addPath := func(p string) {
		if len(out) >= maxEntries || seen[p] {
			return
		}
		seen[p] = true
		out = append(out, p)
	}
	if f := b.File(manifestNPM); f != nil {
		if doc, err := formats.Parse(f.Data, formats.JSON); err == nil && doc.Root != nil && doc.Root.Kind == formats.Object {
			add := func(n *formats.Node) {
				if s, ok := n.Str(); ok {
					if p, ok := bundlePath(s); ok {
						addPath(p)
					}
				}
			}
			root := doc.Root
			if bin := root.Get("bin"); bin != nil && bin.Kind == formats.Object {
				bin.Each(func(_ string, v *formats.Node) { add(v) })
			} else {
				add(bin)
			}
			mainNode := root.Get("main")
			if mainStr, ok := mainNode.Str(); !ok || strings.TrimSpace(mainStr) == "" {
				addPath("index.js")
			} else if cleanMain := strings.ReplaceAll(strings.TrimSpace(mainStr), "\\", "/"); cleanMain == "." || cleanMain == "./" {
				addPath("index.js")
			} else if p, ok := bundlePath(mainStr); ok {
				addPath(p)
				if b.File(p) == nil && !strings.HasSuffix(p, ".js") && !strings.HasSuffix(p, ".mjs") && !strings.HasSuffix(p, ".cjs") {
					addPath(path.Join(p, "index.js"))
				}
			}
			var exports func(n *formats.Node, depth int)
			exports = func(n *formats.Node, depth int) {
				if n == nil || depth > 8 || len(out) >= maxEntries {
					return
				}
				switch n.Kind {
				case formats.String:
					add(n)
				case formats.Object:
					n.Each(func(_ string, v *formats.Node) { exports(v, depth+1) })
				case formats.Array:
					for _, it := range n.Items {
						exports(it, depth+1)
					}
				}
			}
			exports(root.Get("exports"), 0)
		}
	}
	if f := b.File(manifestPyPI); f != nil {
		if doc, err := formats.Parse(f.Data, formats.TOML); err == nil && doc.Root != nil {
			for _, tbl := range []*formats.Node{doc.Root.Path("project", "scripts"), doc.Root.Path("project", "gui-scripts")} {
				tbl.Each(func(_ string, v *formats.Node) {
					spec, ok := v.Str()
					if !ok {
						return
					}
					for _, p := range pythonEntryCandidates(b, spec) {
						addPath(p)
					}
				})
			}
		}
	}
	return out
}

// pythonEntryCandidates maps a PEP 621 entry-point spec ("pkg.mod:func [extra]") to the bundle
// file paths it can start. When one of the standard layouts is present in b (read, binary or
// unread), only matching paths are returned so a reading cut elsewhere does not invent absent ones.
func pythonEntryCandidates(b *model.Bundle, spec string) []string {
	spec = strings.TrimSpace(spec)
	if i := strings.IndexAny(spec, " \t["); i >= 0 {
		spec = spec[:i]
	}
	mod, _, _ := strings.Cut(spec, ":")
	if mod == "" {
		return nil
	}
	parts := strings.Split(mod, ".")
	for _, seg := range parts {
		if seg == "" || seg == "." || seg == ".." || strings.ContainsAny(seg, `/\$%:*?<>|`) {
			return nil
		}
	}
	rel, ok := bundlePath(strings.Join(parts, "/"))
	if !ok {
		return nil
	}
	cands := []string{rel + ".py", rel + "/__init__.py", "src/" + rel + ".py", "src/" + rel + "/__init__.py"}
	var matched []string
	for _, c := range cands {
		if b.File(c) != nil || hasBinary(b, c) || unreadAt(b, c) {
			matched = append(matched, c)
		}
	}
	if len(matched) > 0 {
		return matched
	}
	if bundleHasPrefix(b, "src/") {
		return []string{"src/" + rel + ".py"}
	}
	return []string{rel + ".py"}
}

// bundleHasPrefix reports a bundle with a file, read or not, under prefix.
func bundleHasPrefix(b *model.Bundle, prefix string) bool {
	if b == nil {
		return false
	}
	for _, f := range b.Files {
		if strings.HasPrefix(f.Path, prefix) {
			return true
		}
	}
	for _, u := range b.Unread {
		if strings.HasPrefix(u.Path, prefix) {
			return true
		}
	}
	return false
}

// pluginRootVars are the ways a plugin's command line names its own folder.
var pluginRootVars = []string{"${CLAUDE_PLUGIN_ROOT}/", "$CLAUDE_PLUGIN_ROOT/", "${CLAUDE_PLUGIN_ROOT}\\", "$CLAUDE_PLUGIN_ROOT\\"}

// partEntries lists the files of a plugin's folder that its servers and hooks start: a command
// or an argument that names a path under the plugin's folder, or a path that starts with "./".
func partEntries(parts []model.Extension) []string {
	var out []string
	word := func(w string) {
		w = strings.Trim(w, "\"'")
		rel, named := "", strings.HasPrefix(w, "./")
		if named {
			rel = w
		}
		for _, v := range pluginRootVars {
			if rest, ok := strings.CutPrefix(w, v); ok {
				rel, named = rest, true
				break
			}
		}
		if !named || len(out) >= maxEntries {
			return
		}
		if p, ok := bundlePath(rel); ok {
			out = append(out, p)
		}
	}
	line := func(command string, args []string) {
		for _, w := range strings.Fields(command) {
			word(w)
		}
		for _, a := range args {
			for _, w := range strings.Fields(a) {
				word(w)
			}
		}
	}
	for i := range parts {
		part := &parts[i]
		if part.Launch != nil {
			line(part.Launch.Command, part.Launch.Args)
		}
		for _, ev := range part.Events {
			line(ev.Command, ev.Args)
		}
	}
	return out
}

// bundlePath is a path written in a manifest or a command line as a path of the bundle: "\" as
// "/", without "./", cleaned. A path that is absolute, leaves the bundle, names a variable or
// is the bundle itself is none.
func bundlePath(s string) (string, bool) {
	s = strings.ReplaceAll(strings.TrimSpace(s), "\\", "/")
	if s == "" || strings.HasPrefix(s, "/") || strings.ContainsAny(s, "$%:*?<>|") {
		return "", false
	}
	p := path.Clean(s)
	if p == "." || p == ".." || strings.HasPrefix(p, "../") {
		return "", false
	}
	return p, true
}

// markEntries marks the entries of a bundle that are the programs its manifest starts. A program
// that was read whole needs nothing; one that was not read, read only in part, or lies in a
// folder that was not read is marked (and is never inert, whatever its bytes say). One the
// reading never reached, because the listing of the folder stopped at a limit, is added as such.
func markEntries(b *model.Bundle, entries []string) {
	if b == nil {
		return
	}
	stopped := false
	for _, u := range b.Unread {
		stopped = stopped || checks.ListingStopped(u)
	}
	for _, p := range entries {
		found := b.File(p) != nil
		for i := range b.Unread {
			u := &b.Unread[i]
			if dir := strings.TrimSuffix(u.Path, "/"); u.Path == p || strings.HasPrefix(p, dir+"/") {
				u.Entry, u.Program, u.Inert = true, true, false
				found = true
			}
		}
		if !found && stopped && !hasBinary(b, p) {
			b.Unread = append(b.Unread, model.UnreadEntry{Path: p, Reason: model.UnreadLimit, Files: 1, More: true, Program: true, Entry: true})
		}
	}
	sort.SliceStable(b.Unread, func(i, j int) bool { return b.Unread[i].Path < b.Unread[j].Path })
}

// markPluginEntries marks the programs a plugin's servers and hooks start. Unlike markEntries,
// it checks sub (which includes skill folders) for presence and marks any entry absent from the
// plugin or inside an unread folder so it never reads as nothing bad found.
func markPluginEntries(sub, own *model.Bundle, entries []string) {
	if own == nil {
		return
	}
	markEntries(own, entries)
	stopped := false
	for _, u := range own.Unread {
		stopped = stopped || checks.ListingStopped(u)
	}
	for _, p := range entries {
		if sub != nil && sub.File(p) != nil {
			continue
		}
		if unreadAt(own, p) || (sub != nil && (unreadAt(sub, p) || hasBinary(sub, p))) {
			continue
		}
		reason := model.UnreadFailed
		more := false
		switch {
		case inSkippedOrMetadata(p):
			reason = model.UnreadSkippedFolder
		case stopped:
			reason = model.UnreadLimit
			more = true
		}
		entry := model.UnreadEntry{Path: p, Reason: reason, Files: 1, More: more, Program: true, Entry: true}
		own.Unread = append(own.Unread, entry)
		if sub != nil && sub != own {
			sub.Unread = append(sub.Unread, entry)
		}
	}
	sort.SliceStable(own.Unread, func(i, j int) bool { return own.Unread[i].Path < own.Unread[j].Path })
	if sub != nil && sub != own {
		sort.SliceStable(sub.Unread, func(i, j int) bool { return sub.Unread[i].Path < sub.Unread[j].Path })
	}
}

// inSkippedOrMetadata reports a path inside a folder purrmit does not read (dependencies,
// version control, an app's own metadata).
func inSkippedOrMetadata(p string) bool {
	p = strings.TrimSuffix(p, "/")
	for _, seg := range strings.Split(p, "/") {
		if textfile.SkippedDir(seg) || textfile.MetadataDir(seg) {
			return true
		}
	}
	return false
}

func hasBinary(b *model.Bundle, p string) bool {
	for _, f := range b.Binary {
		if f.Path == p {
			return true
		}
	}
	return false
}
