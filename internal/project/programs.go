package project

import (
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// The programs an app loads from a folder of the project by itself, and the files of the project
// they take in. OpenCode (opencode.ai/docs/build/plugins and opencode.ai/v1/docs/plugins, both
// read 2026-12-26): the JavaScript and TypeScript files right in .opencode/plugins/ and the packages
// one folder below, loaded when it starts; "plugin" and "tool" are the older names of the two folders
// (opencode.ai/v1/docs/config). No current page says how deep the folders of tools are read, so
// every program in them is.

var scriptExts = []string{".ts", ".tsx", ".js", ".jsx", ".mts", ".mjs", ".cts", ".cjs"}

// dataExts are files a program takes in that are no program.
var dataExts = []string{".json", ".jsonc", ".md", ".txt", ".yaml", ".yml", ".toml", ".css", ".html", ".svg", ".sql", ".graphql"}

// How far the files a program takes in are followed: levels below the program itself, and files of
// one program. A repository over the limits gives its files in rounds, one level a round.
const (
	maxImportDepth = 5
	maxImported    = 200
	maxFileImports = 200
)

var openCodePluginDirs, openCodeToolDirs = []string{".opencode/plugin", ".opencode/plugins"}, []string{".opencode/tool", ".opencode/tools"}

func isScript(name string) bool { return slices.Contains(scriptExts, strings.ToLower(path.Ext(name))) }

// inOpenCodeFolder reports a folder whose programs are read as OpenCode loads them.
func inOpenCodeFolder(dir string) bool {
	return slices.ContainsFunc(slices.Concat(openCodePluginDirs, openCodeToolDirs), func(d string) bool {
		return strings.EqualFold(dir, d) || len(dir) > len(d) && strings.EqualFold(dir[:len(d)+1], d+"/")
	})
}

func (p *Project) openCodePrograms() {
	for _, dir := range openCodeToolDirs {
		for _, f := range p.files(OpenCode, dir) {
			switch {
			case isScript(f.Path):
				p.program(OpenCode, f.Path)
			case p.tree.leadsAway(f.Real):
				p.known(OpenCode, f.Path, true)
			}
		}
	}
	for _, dir := range openCodePluginDirs {
		packages := map[string]bool{}
		for _, f := range p.files(OpenCode, dir) {
			name, _, deeper := strings.Cut(f.Path[len(dir)+1:], "/")
			switch {
			case deeper:
				packages[name] = true
			case isScript(name):
				p.program(OpenCode, f.Path)
			case p.tree.leadsAway(f.Real):
				p.known(OpenCode, f.Path, true)
			}
		}
		for _, name := range slices.Sorted(maps.Keys(packages)) {
			p.openCodePackage(dir + "/" + name)
		}
	}
}

// leadsAway reports a link whose target is not in the project.
func (t *tree) leadsAway(file string) bool {
	if _, isLink := t.links[strings.ToLower(file)]; !isLink {
		return false
	}
	to, w := t.resolve(file)
	if w != whole {
		return w == ends
	}
	_, s := t.at(to)
	return s == absent
}

// openCodePackage reads a folder that is a plugin: what its package.json exports, else the files
// the app looks for by name.
func (p *Project) openCodePackage(dir string) {
	var named []string
	exports := false
	if manifest := dir + "/package.json"; len(p.tree.spellings(manifest)) > 0 {
		data, ok := p.file(OpenCode, manifest, true)
		if !ok {
			return
		}
		doc, err := formats.Parse(data.Data, formats.JSON)
		if err != nil || doc.Root.Kind != formats.Object {
			p.notAll(OpenCode, manifest)
		} else {
			if e := doc.Root.Get("exports"); given(e) {
				exports = true
				if named = exported(e, 0); len(named) == 0 {
					p.notAll(OpenCode, manifest)
				}
			} else if main := p.str(OpenCode, manifest, doc.Root.Get("main")); main != "" {
				named = []string{main}
			}
			var missing []string
			for _, to := range named {
				found, at := p.takenIn(dir, to)
				if len(found) == 0 && at != "" && !slices.Contains(missing, at) {
					missing = append(missing, at)
				}
				for _, file := range found {
					p.program(OpenCode, file)
				}
			}
			// What the manifest names and the project does not have, as a build would make it.
			if len(missing) > 0 {
				part := p.programPart(OpenCode, data.Path)
				part.Missing = missing
				p.addPart(part)
			}
		}
	}
	for _, file := range p.tree.spellings(dir + "/plugin.toml") {
		p.known(OpenCode, file, true)
	}
	if exports {
		return
	}
	for _, names := range [][]string{{"server", "index"}, {"tui"}, {"rpc"}} {
		for _, name := range names {
			found := false
			for _, ext := range scriptExts {
				for _, file := range p.tree.spellings(dir + "/" + name + ext) {
					p.program(OpenCode, file)
					found = true
				}
			}
			if found {
				break
			}
		}
	}
}

// exported are the files an "exports" of a package.json names, the types aside.
func exported(n *formats.Node, depth int) []string {
	if n == nil || depth > 8 {
		return nil
	}
	if s, ok := n.Str(); ok {
		if strings.Contains(s, "*") || strings.HasSuffix(s, ".d.ts") {
			return nil
		}
		return []string{s}
	}
	var out []string
	for _, item := range n.Items {
		out = append(out, exported(item, depth+1)...)
	}
	for _, m := range n.Members {
		if m.Key != "types" {
			out = append(out, exported(m.Value, depth+1)...)
		}
	}
	return out
}

func (p *Project) programPart(app, file string) Part {
	return Part{App: app, Kind: Hook, File: file, Ext: clients.ModuleRecord(file, model.Extension{Scope: model.ScopeProject, File: sanitize.Line(file)})}
}

// program adds one program an app loads, with what it takes in. A program another one of the app
// already is, is not told twice.
func (p *Project) program(app, at string) {
	file, _ := p.tree.at(at)
	for i := range p.Parts {
		if have := &p.Parts[i]; have.App == app && have.Ext.Module && have.File == sanitize.Line(file) {
			return
		}
	}
	part := p.programPart(app, file)
	p.follow(&part, at)
	p.addPart(part)
}

// follow takes the program and the files it takes in by a path of the project into the part: those
// read are judged with it, one that is there and cannot be read or lies farther than is followed is
// told, one that is not there is a plain line.
func (p *Project) follow(part *Part, at string) {
	type step struct {
		at    string
		depth int
	}
	seen := map[string]bool{}
	queue := []step{{at, 0}}
	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]
		file, state := p.tree.at(s.at)
		if seen[strings.ToLower(file)] {
			continue
		}
		seen[strings.ToLower(file)] = true
		switch state {
		case listed:
			p.wants[file] = true
			continue
		case unread:
			if !p.wantLinks(s.at) {
				part.Unread = append(part.Unread, file)
				// The start of a file over the size limit is judged.
				if p.tree.files[file] != nil {
					part.Scripts = append(part.Scripts, file)
				}
			}
			continue
		case read:
		default:
			continue
		}
		part.Scripts = append(part.Scripts, file)
		p.Files = append(p.Files, file)
		if !isScript(file) {
			continue
		}
		specs, more := imports(string(p.tree.files[file].Data))
		if more && !slices.Contains(part.Unread, file) {
			part.Unread = append(part.Unread, file)
		}
		for _, spec := range specs {
			found, gone := p.takenIn(path.Dir(file), spec)
			if len(found) == 0 && gone != "" && !slices.Contains(part.Missing, gone) {
				part.Missing = append(part.Missing, gone)
			}
			for _, next := range found {
				real, _ := p.tree.at(next)
				switch {
				case seen[strings.ToLower(real)]:
				case s.depth < maxImportDepth && len(seen)+len(queue) < maxImported:
					queue = append(queue, step{next, s.depth + 1})
				case !slices.Contains(part.Unread, real):
					part.Unread = append(part.Unread, real)
				}
			}
		}
	}
}

// takenIn are the files of the project a path written in a program of folder dir may mean. gone is
// the path, when the project has no such file and could.
func (p *Project) takenIn(dir, spec string) (found []string, gone string) {
	spec, _, _ = strings.Cut(spec, "?")
	base, ok := inside(dir, spec)
	if !ok {
		return nil, ""
	}
	ext := strings.ToLower(path.Ext(base))
	if slices.Contains(dataExts, ext) {
		return nil, ""
	}
	var tries []string
	if base != "" {
		tries = append(tries, base)
		// TypeScript names the file it will become.
		stem := base
		if slices.Contains(scriptExts, ext) {
			stem = strings.TrimSuffix(base, path.Ext(base))
		}
		for _, e := range scriptExts {
			tries = append(tries, stem+e)
		}
	}
	for _, e := range scriptExts {
		tries = append(tries, join(base, "index"+e))
	}
	seen := map[string]bool{}
	add := func(at string) {
		if real, s := p.tree.at(at); s != absent && s != folder && !seen[real] {
			seen[real] = true
			found = append(found, at)
		}
	}
	for _, at := range tries {
		add(at)
	}
	// A folder with a manifest of its own starts at what that names.
	if manifest := join(base, "package.json"); base != "" && len(found) == 0 && len(p.tree.spellings(manifest)) > 0 {
		if data, ok := p.file(OpenCode, manifest, true); ok {
			if doc, err := formats.Parse(data.Data, formats.JSON); err == nil {
				main, _ := doc.Root.Get("main").Str()
				if to, ok := inside(base, main); ok && main != "" {
					add(to)
				}
			}
		}
		if len(found) > 0 {
			return found, ""
		}
		return nil, base
	}
	if len(found) > 0 || base == "" || !openable(base) {
		return found, ""
	}
	if _, s := p.tree.at(base + ".json"); s != absent {
		return nil, ""
	}
	return nil, base
}

var (
	// A path of the project written after "from" or "import", or given to require and import().
	importName = regexp.MustCompile(`(?:\bfrom|\bimport)\s*["'](\.\.?(?:/[^"'\n]*)?)["']`)
	importCall = regexp.MustCompile("\\b(?:require|import)(?:\\.resolve)?\\s*\\(\\s*[\"'`](\\.\\.?(?:/[^\"'`$\\n]*)?)[\"'`]\\s*[,)]")
	// What is erased before it runs, and lines that are comments from their start.
	importType  = regexp.MustCompile(`(?m)^\s*(?:import|export)\s+type\s[^"';]*?\bfrom\s*["'][^"'\n]*["']`)
	commentLine = regexp.MustCompile(`(?m)^[ \t]*(?://|\*[ \t]|\*\r?$|/\*\*[ \t]*\r?$).*$`)
)

// imports are the paths of the project a program takes in, as written; more: it has more of them
// than are followed. A path that is put together when the program runs is not one.
func imports(code string) (out []string, more bool) {
	code = importType.ReplaceAllString(commentLine.ReplaceAllString(code, ""), "")
	for _, re := range []*regexp.Regexp{importName, importCall} {
		found := re.FindAllStringSubmatch(code, maxFileImports+1)
		if len(found) > maxFileImports {
			found, more = found[:maxFileImports], true
		}
		for _, m := range found {
			if !slices.Contains(out, m[1]) {
				out = append(out, m[1])
			}
		}
	}
	return out, more
}
