package check

import (
	"path"
	"sort"
	"strings"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/fetch"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
	"github.com/gitua-dev/purrmit/internal/textfile"
)

// A folder can hold a skill (a SKILL.md) or an MCP server (a package
// manifest that depends on an MCP SDK, or an MCP registry entry). Only the files are read; a
// manifest says what the folder would publish, it does not prove what an app would run.

// Manifest files of a server, in the order they are trusted: an MCP registry entry declares a
// server outright; a package manifest only shows a sign of one.
const (
	manifestRegistry = "server.json"
	manifestNPM      = "package.json"
	manifestPyPI     = "pyproject.toml"
)

// Server is what a check of a repository or a folder found about the server in it.
type Server struct {
	// Manifest is the file the server was recognised by ("package.json", "pyproject.toml",
	// "server.json").
	Manifest string
	// Registry ("npm", "PyPI") and Package name the package the manifest publishes; "" when it
	// publishes none (a private package, a project without a name, a server with no package).
	Registry string
	Package  string
	// Launch says whether purrmit understood what an app would start, and if not, why.
	Launch Launch
	// OtherRepo is the repository the registry names for the package, when it is not this one
	// (LaunchOtherRepo).
	OtherRepo string
}

// Launch says how a server found in a repository or a folder would be started.
type Launch uint8

const (
	// LaunchPackage: the registry knows the package and names this repository as its source; the
	// report is the check of that package, as an app would start it.
	LaunchPackage Launch = iota + 1
	// LaunchRegistryDown: the manifest names a package, but the registry did not answer; the
	// report is the check of the files of the repository, and Missing says what is not known.
	LaunchRegistryDown
	// LaunchNoPackage: the manifest names no package a registry could serve.
	LaunchNoPackage
	// LaunchUnpublished: the registry does not have the package the manifest names.
	LaunchUnpublished
	// LaunchOtherRepo: the registry has a package of that name, built from another repository.
	LaunchOtherRepo
	// LaunchNoRepo: the registry has the package, but does not say which repository it is built
	// from, so nothing ties it to these files.
	LaunchNoRepo
	// LaunchLocal: a server in a folder on this computer; how it would be started is not read.
	LaunchLocal
)

// Code is the stable name of a launch outcome in JSON.
func (l Launch) Code() string {
	switch l {
	case LaunchPackage:
		return "package"
	case LaunchRegistryDown:
		return "registry-down"
	case LaunchNoPackage:
		return "no-package"
	case LaunchUnpublished:
		return "unpublished"
	case LaunchOtherRepo:
		return "other-repository"
	case LaunchNoRepo:
		return "no-repository"
	case LaunchLocal:
		return "local"
	}
	return ""
}

// Understood is true when the report checked what an app would start.
func (l Launch) Understood() bool { return l == LaunchPackage }

// manifest is what a server manifest says.
type manifest struct {
	file        string
	registry    string
	name        string
	description string
}

// thing is one recognisable thing of a bundle: the folder it is in, and the server manifest of a
// server (nil for a skill).
type thing struct {
	dir    string
	server *manifest
	plugin *pluginRef
}

func (t thing) kind() model.Kind {
	switch {
	case t.plugin != nil:
		return model.KindPlugin
	case t.server != nil:
		return model.KindLocalServer
	}
	return model.KindSkill
}

// things lists what a bundle holds, outermost only: whatever lies inside the folder of a plugin, a
// skill or a server is part of it. A folder that is several of them is, in this order, a plugin
// (its manifest declares the most), a skill (a SKILL.md is a declaration), a server (a dependency
// is only a sign). Sorted by folder.
func things(b *model.Bundle) []thing {
	plugins := pluginDirs(b)
	found := map[string]*manifest{}
	isSkill := map[string]bool{}
	for _, dir := range allSkillFolders(b) {
		isSkill[dir] = true
	}
	seen := map[string]bool{}
	for _, f := range b.Files {
		switch path.Base(f.Path) {
		case manifestRegistry, manifestNPM, manifestPyPI:
		default:
			continue
		}
		dir := path.Dir(f.Path)
		if dir == "." {
			dir = ""
		}
		if seen[dir] || isSkill[dir] || plugins[dir] != nil {
			continue
		}
		seen[dir] = true
		if m := readServer(b, dir); m != nil {
			found[dir] = m
		}
	}
	dirs := make([]string, 0, len(plugins)+len(isSkill)+len(found))
	for dir := range plugins {
		dirs = append(dirs, dir)
	}
	for dir := range isSkill {
		if plugins[dir] == nil {
			dirs = append(dirs, dir)
		}
	}
	for dir := range found {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)
	var out []thing
	for _, dir := range dirs {
		if insideAny(dir, out) {
			continue
		}
		if p := plugins[dir]; p != nil {
			out = append(out, thing{dir: dir, plugin: p})
			continue
		}
		out = append(out, thing{dir: dir, server: found[dir]})
	}
	return out
}

// unreadManifest is the file that would make a folder of a bundle a skill or a server, when it is
// there and could not be read (a link, not text, no permission): the outermost one, a SKILL.md
// before a manifest. Its path, spelled for display; "" when there is none. A plugin is known by a
// manifest that was not read (pluginDirs).
func unreadManifest(b *model.Bundle) string {
	best, bestRank := "", 0
	for _, u := range b.Unread {
		rank := 0
		switch path.Base(u.Path) {
		case clients.SkillFile:
		case manifestRegistry, manifestNPM, manifestPyPI:
			rank = 1000
		default:
			continue
		}
		if strings.HasSuffix(u.Path, "/") || b.File(u.Path) != nil || textfile.InSkippedDir(u.Path) {
			// A folder of that name, a file read in part, a file of a dependency.
			continue
		}
		rank += strings.Count(u.Path, "/")
		if best == "" || rank < bestRank {
			best, bestRank = u.Path, rank
		}
	}
	return checks.SpelledName(best)
}

// unreadSkill is the SKILL.md of the skill named name that is there and could not be read, found
// by the name of its folder (root for the folder the bundle starts at); "" when there is none.
func unreadSkill(b *model.Bundle, name, root string) string {
	for _, u := range b.Unread {
		if path.Base(u.Path) != clients.SkillFile || strings.HasSuffix(u.Path, "/") || b.File(u.Path) != nil || textfile.InSkippedDir(u.Path) {
			continue
		}
		folder := root
		if dir := path.Dir(u.Path); dir != "." {
			folder = path.Base(dir)
		}
		if normalizeSkillName(folder) == normalizeSkillName(name) {
			return checks.SpelledName(u.Path)
		}
	}
	return ""
}

// insideAny reports a folder inside the folder of a thing already listed (dirs come sorted, so a
// parent comes before its children).
func insideAny(dir string, listed []thing) bool {
	for _, t := range listed {
		if t.dir == "" || strings.HasPrefix(dir, t.dir+"/") {
			return true
		}
	}
	return false
}

// readServer reads the server manifest of folder dir; nil when the folder shows no sign of an MCP
// server.
func readServer(b *model.Bundle, dir string) *manifest {
	if f := b.File(joinPath(dir, manifestRegistry)); f != nil {
		if m := parseRegistryEntry(f.Data); m != nil {
			return m
		}
	}
	if f := b.File(joinPath(dir, manifestNPM)); f != nil {
		if m := parsePackageJSON(f.Data); m != nil {
			return m
		}
	}
	if f := b.File(joinPath(dir, manifestPyPI)); f != nil {
		if m := parsePyproject(f.Data); m != nil {
			return m
		}
	}
	return nil
}

// parseRegistryEntry reads a server.json of the MCP registry: a server outright. The package it
// names is the first npm or PyPI one ("registryType" and "identifier", or the older
// "registry_name" / "registry_type" and "name").
func parseRegistryEntry(data []byte) *manifest {
	doc, err := formats.Parse(data, formats.JSON)
	if err != nil || doc.Root == nil || doc.Root.Kind != formats.Object {
		return nil
	}
	root := doc.Root
	name, _ := root.Get("name").Str()
	pkgs := root.Get("packages")
	if strings.TrimSpace(name) == "" || (pkgs == nil && root.Get("remotes") == nil) {
		return nil
	}
	m := &manifest{file: manifestRegistry}
	m.description, _ = root.Get("description").Str()
	if pkgs != nil && pkgs.Kind == formats.Array {
		for _, p := range pkgs.Items {
			reg := firstStr(p, "registryType", "registry_type", "registry_name")
			id := firstStr(p, "identifier", "name")
			switch strings.ToLower(reg) {
			case "npm":
				m.registry = "npm"
			case "pypi":
				m.registry = "PyPI"
			default:
				continue
			}
			m.name = id
			break
		}
	}
	if m.name == "" {
		m.registry = ""
	}
	return clean(m)
}

// parsePackageJSON reads a package.json: a server when it depends on an MCP SDK (a package of the
// official scope, fastmcp, mcp-framework) or names itself in the MCP registry ("mcpName"). The
// root of a workspace is not one: its packages are.
func parsePackageJSON(data []byte) *manifest {
	doc, err := formats.Parse(data, formats.JSON)
	if err != nil || doc.Root == nil || doc.Root.Kind != formats.Object {
		return nil
	}
	root := doc.Root
	if root.Get("workspaces") != nil {
		return nil
	}
	_, signs := root.Get("mcpName").Str()
	for _, key := range []string{"dependencies", "peerDependencies"} {
		root.Get(key).Each(func(dep string, _ *formats.Node) {
			signs = signs || serverSDKsNPM[dep] || strings.HasPrefix(dep, officialNPMScope)
		})
	}
	if !signs {
		return nil
	}
	m := &manifest{file: manifestNPM, registry: "npm"}
	m.name, _ = root.Get("name").Str()
	m.description, _ = root.Get("description").Str()
	if p := root.Get("private"); p != nil && p.Kind == formats.Bool && p.Bool {
		m.name = ""
	}
	if m.name == "" {
		m.registry = ""
	}
	return clean(m)
}

// parsePyproject reads a pyproject.toml: a server when the project (or a Poetry project) depends
// on mcp or fastmcp.
func parsePyproject(data []byte) *manifest {
	doc, err := formats.Parse(data, formats.TOML)
	if err != nil || doc.Root == nil {
		return nil
	}
	root := doc.Root
	signs := false
	reqs, _ := root.Path("project", "dependencies").Strings()
	for _, r := range reqs {
		signs = signs || serverSDKsPyPI[requirementName(r)]
	}
	root.Path("tool", "poetry", "dependencies").Each(func(dep string, _ *formats.Node) {
		signs = signs || serverSDKsPyPI[fetch.NormalizePyPIName(dep)]
	})
	if !signs {
		return nil
	}
	m := &manifest{file: manifestPyPI, registry: "PyPI"}
	m.name = firstStr(root.Get("project"), "name")
	m.description = firstStr(root.Get("project"), "description")
	if m.name == "" {
		m.name = firstStr(root.Path("tool", "poetry"), "name")
		m.description = firstStr(root.Path("tool", "poetry"), "description")
	}
	if m.name == "" {
		m.registry = ""
	}
	return clean(m)
}

// requirementName is the normalized name of a PEP 508 requirement ("mcp[cli]>=1.2; python_version
// >= '3.10'" is "mcp").
func requirementName(req string) string {
	req = strings.TrimSpace(req)
	if i := strings.IndexAny(req, " <>=!~;[(@"); i >= 0 {
		req = req[:i]
	}
	return fetch.NormalizePyPIName(req)
}

func firstStr(n *formats.Node, keys ...string) string {
	for _, k := range keys {
		if s, ok := n.Get(k).Str(); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// clean sanitizes what a manifest says: it is the author's text. A package name that no registry
// could serve (spaces, control characters, too long) is no name.
func clean(m *manifest) *manifest {
	m.description = sanitize.Line(m.description)
	name := strings.TrimSpace(m.name)
	if name == "" || len(name) > 214 || strings.ContainsAny(name, " \t\r\n\"'`\\") || sanitize.Line(name) != name {
		name = ""
		m.registry = ""
	}
	m.name = name
	return m
}

// thingName is how a thing is named in a list of several and in its report: the package name of a
// server when it has one, else the folder's (the repository's at the root).
func thingName(t thing, root, full string) string {
	if t.server != nil && t.server.name != "" {
		return t.server.name
	}
	if t.plugin != nil && t.plugin.entry != "" {
		return t.plugin.entry
	}
	if full == "" {
		return sanitize.Line(root)
	}
	return sanitize.Line(path.Base(full))
}
