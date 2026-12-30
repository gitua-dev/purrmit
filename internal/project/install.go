package project

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// What the installation of the dependencies starts. Read 2026-12-30: docs.npmjs.com/cli/v11/using-npm/
// scripts, pnpm.io/scripts, yarnpkg.com/advanced/lifecycle-scripts, bun.com/docs/pm/lifecycle. Which of
// the scripts run depends on the manager; the one the user has is not known, so all are told. An
// install in the root runs those of the packages inside too (npm 10.9.9 does).
var installScripts = []string{"pnpm:devPreinstall", "preinstall", "install", "postinstall", "prepublish", "preprepare", "prepare", "postprepare"}

const (
	manifestFile  = "package.json"
	workspaceFile = "pnpm-workspace.yaml"
	// maxInner is how many packages inside are asked for in a project that is not read whole.
	maxInner = 60
	// maxGlobs is how many patterns of folders are looked at.
	maxGlobs = 256
)

// installHooks are files a package manager loads as code while it installs: pnpm.io/pnpmfile and the
// "extensions" of npm 12.
var installHooks = []string{".pnpmfile.cjs", ".pnpmfile.mjs", ".npm-extension.cjs", ".npm-extension.mjs"}

func (p *Project) installs() {
	there := false
	for _, file := range p.spelled(manifestFile) {
		if _, s := p.tree.at(file); s != absent {
			there = true
		}
		if root := p.manifest(file); root != nil {
			p.installScripts(file, "", root)
			p.inner(p.members(root))
		}
	}
	if !there {
		// Nothing is installed in the root, so whoever installs does it in a folder below.
		p.inner([]string{"*", "*/*", "!**/{test,tests,testdata,__tests__,fixtures,__fixtures__,example,examples,template,templates}/**", "!{test,tests,testdata,__tests__,fixtures,__fixtures__,example,examples,template,templates}/**"})
	}
	for _, at := range installHooks {
		for _, file := range p.tree.spellings(at) {
			p.installProgram(file)
		}
	}
	p.yarn()
}

// manifest is a package.json as a tree. One that is broken installs nothing: it is named, and is no
// reason to look, nor does it make a project of a folder with nothing else (finish).
func (p *Project) manifest(file string) *formats.Node {
	if slices.ContainsFunc(p.in.Bundle.Unread, func(u model.UnreadEntry) bool { return u.Path == file && u.Reason == model.UnreadBinary }) {
		p.broken = append(p.broken, file)
		return nil
	}
	f, ok := p.file(Installing, file, false)
	if !ok {
		return nil
	}
	d, err := formats.Parse(f.Data, formats.JSONC)
	if err != nil || d.Root == nil || d.Root.Kind != formats.Object {
		p.broken = append(p.broken, file)
		return nil
	}
	return d.Root
}

func (p *Project) installScripts(file, dir string, root *formats.Node) {
	scripts := root.Get("scripts")
	for _, name := range installScripts {
		if line, ok := scripts.Get(name).Str(); ok {
			p.start(start{app: Installing, file: file, event: name, stage: OnInstall, command: line, place: dir, dir: dir})
		}
	}
	// A package with a file for native code and no script of its own is built.
	if given(scripts.Get("install")) || given(scripts.Get("preinstall")) || is(root, "gypfile", false) {
		return
	}
	for _, gyp := range p.tree.spellings(join(dir, "binding.gyp")) {
		p.start(start{app: Installing, file: gyp, event: "install", stage: OnInstall, command: "node-gyp rebuild", place: dir, dir: dir})
		if f, ok := p.file(Installing, gyp, true); ok {
			for _, m := range gypCommand.FindAllStringSubmatch(string(f.Data), maxScripts) {
				p.start(start{app: Installing, file: gyp, event: "install", stage: OnInstall, command: m[1], place: dir, dir: dir})
			}
		}
	}
}

// gypCommand is a command a file for native code runs to get a value: <!(command), <!@(command).
var gypCommand = regexp.MustCompile(`<!@?\(((?:[^()\n]|\([^()\n]*\))*)\)`)

// members are the patterns of the folders of the packages inside that an installation in the root
// takes in: those the manifest names, and the file of pnpm.
func (p *Project) members(root *formats.Node) []string {
	list := root.Get("workspaces")
	if list != nil && list.Kind == formats.Object {
		list = list.Get("packages")
	}
	globs, _ := list.Strings()
	for _, file := range p.spelled(workspaceFile) {
		if n := p.yamlKey(file, "packages", packagesBlock); given(n) {
			more, isList := n.Strings()
			if !isList {
				p.notAll(Installing, file)
			}
			globs = append(globs, more...)
		}
	}
	if len(globs) > maxGlobs {
		globs = globs[:maxGlobs]
		p.notAll(Installing, manifestFile)
	}
	return globs
}

// yamlKey is the value of a key at the top of a file in YAML: from the lines block finds, else from
// the whole file, which has other ways to write it. A file that cannot be read and names the key is
// told.
func (p *Project) yamlKey(file, key string, block *regexp.Regexp) *formats.Node {
	f, ok := p.file(Installing, file, true)
	if !ok {
		return nil
	}
	if lines := block.Find(f.Data); lines != nil {
		if n := clients.YAML(lines).Get(key); n != nil {
			return n
		}
	}
	doc := clients.YAML(f.Data)
	if doc == nil && strings.Contains(string(f.Data), key) {
		p.notAll(Installing, file)
	}
	return doc.Get(key)
}

// inner reads the packages in the folders the patterns name and counts the others.
func (p *Project) inner(globs []string) {
	var in, out []*regexp.Regexp
	for _, g := range globs {
		if rest, not := strings.CutPrefix(g, "!"); not {
			out = append(out, folderGlob(rest))
		} else {
			in = append(in, folderGlob(g))
		}
	}
	matches := func(dir string) func(*regexp.Regexp) bool {
		return func(re *regexp.Regexp) bool { return re.MatchString(dir) }
	}
	// A package a link leads to is one that is taken in, wherever it lies: the rest is counted after.
	n, taken, left := 0, map[string]bool{}, map[string]state{}
	for _, file := range p.manifests() {
		dir := path.Dir(file)
		real, s := p.tree.at(file)
		if dir == "." || !openable(file) || s == absent || s == unknown || s == folder || taken[real] {
			continue
		}
		if !slices.ContainsFunc(in, matches(dir)) || slices.ContainsFunc(out, matches(dir)) || s == unread && !p.wantLinks(file) {
			left[real] = s
			continue
		}
		taken[real] = true
		if n++; p.in.Listed != nil && n > maxInner {
			p.MorePackages++
			continue
		}
		if m := p.manifest(file); m != nil {
			p.installScripts(file, dir, m)
		}
	}
	for real, s := range left {
		if !taken[real] && p.hasInstall(real, s) {
			p.MorePackages++
		}
	}
}

// manifests are the manifests of the project, the ones in folders that are links or submodules
// among them; the files themselves come first.
func (p *Project) manifests() (files []string) {
	var links []string
	for _, at := range p.tree.paths {
		low := strings.ToLower(at)
		_, isLink := p.tree.links[low]
		_, away := p.tree.away[low]
		switch {
		case path.Base(low) == manifestFile:
			files = append(files, at)
		case (isLink || away) && path.Ext(low) == "":
			links = append(links, at+"/"+manifestFile)
		}
	}
	return append(files, links...)
}

// hasInstall reports a manifest left out that has, or may have, scripts an installation there runs.
func (p *Project) hasInstall(real string, s state) bool {
	if s != read {
		// Of what is out of sight nobody knows whether it is a package.
		return s == listed && strings.EqualFold(path.Base(real), manifestFile)
	}
	d, err := formats.Parse(p.tree.files[real].Data, formats.JSONC)
	return err != nil || slices.ContainsFunc(installScripts, func(name string) bool { return given(d.Root.Get("scripts").Get(name)) })
}

// packagesBlock is the part of the file of pnpm that names the packages; the versions beside it can be
// long.
var packagesBlock = regexp.MustCompile(`(?m)^["']?packages["']?[ \t]*:.*(?:\r?\n(?:[ \t\-#].*)?)*`)

// folderGlob is a pattern of folders as an expression.
func folderGlob(g string) *regexp.Regexp {
	g = strings.Trim(strings.TrimPrefix(strings.ReplaceAll(g, `\`, "/"), "./"), "/")
	var b strings.Builder
	depth := 0
	for i := 0; i < len(g); i++ {
		switch c := g[i]; {
		case strings.HasPrefix(g[i:], "**/"):
			b.WriteString(`(?:.*/)?`)
			i += 2
		case strings.HasPrefix(g[i:], "**"):
			b.WriteString(`.*`)
			i++
		case c == '*':
			b.WriteString(`[^/]*`)
		case c == '?':
			b.WriteString(`[^/]`)
		case c == '{':
			depth++
			b.WriteString(`(?:`)
		case c == '}' && depth > 0:
			depth--
			b.WriteString(`)`)
		case c == ',' && depth > 0:
			b.WriteString(`|`)
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	b.WriteString(strings.Repeat(")", depth))
	re, err := regexp.Compile(`(?i)^(?:` + b.String() + `)$`)
	if err != nil {
		return regexp.MustCompile(`^` + regexp.QuoteMeta(g) + `$`)
	}
	return re
}

// installProgram adds a file a package manager loads as code.
func (p *Project) installProgram(file string) {
	before := len(p.Parts)
	p.program(Installing, file)
	for i := before; i < len(p.Parts); i++ {
		p.Parts[i].Stage = OnInstall
		p.Parts[i].Ext.Events = []model.HookEvent{{Name: "installing"}}
	}
}

var (
	yarnPath  = regexp.MustCompile(`(?m)^yarnPath[ \t]*:.*$`)
	yarnOldRC = regexp.MustCompile(`(?m)^\s*"?yarn-path"?\s+["']?([^"'\r\n]+?)["']?\s*$`)
)

// yarn notes the copy of Yarn the project brings (yarnpkg.com/configuration/yarnrc, "yarnPath"): the
// installed one starts it in its place. A release where Yarn keeps them is only named; any other file
// is a program of the project.
func (p *Project) yarn() {
	for _, rc := range []struct {
		at   string
		path func(file string) (string, bool)
	}{{".yarnrc.yml", func(file string) (string, bool) { return p.yamlKey(file, "yarnPath", yarnPath).Str() }}, {".yarnrc", func(file string) (string, bool) {
		f, ok := p.file(Installing, file, true)
		if !ok {
			return "", false
		}
		m := yarnOldRC.FindSubmatch(f.Data)
		if m == nil {
			return "", false
		}
		return string(m[1]), true
	}}} {
		for _, file := range p.spelled(rc.at) {
			at, ok := rc.path(file)
			if ok {
				at, ok = inside("", at)
			}
			switch {
			case !ok || at == "":
			case strings.HasPrefix(strings.ToLower(at), ".yarn/releases/"):
				p.YarnFile = sanitize.Line(at)
			default:
				p.installProgram(at)
			}
		}
	}
}
