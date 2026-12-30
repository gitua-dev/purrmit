// Package project reads what a project does to an AI app that is opened in it: the commands and
// servers it starts, what it allows without a question, and the texts the agent follows. It works
// on files that others read or downloaded, starts nothing and judges nothing: internal/check runs
// the rules over what this package finds.
//
// Only what an app loads by itself from the root of the project is read. The same files deeper down
// are counted. A file that is there and could not be read is always named, never passed by.
package project

import (
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
	"github.com/gitua-dev/purrmit/internal/textfile"
)

// Kind says why an app starts something.
type Kind uint8

const (
	// Hook: on an event of the agent.
	Hook Kind = iota + 1
	// Server: a server of tools the app connects.
	Server
	// Helper: a command of the settings that makes a key, a status line and the like.
	Helper
)

// Part is one thing the project makes an app start or connect.
type Part struct {
	App  string
	Kind Kind
	// File is the settings file it is written in, Of the plugin, skill or agent of the project it
	// belongs to ("" for the project's own settings).
	File string
	Of   string
	// Ext is the record the rules read: a hook with one command line and all its events, or a server.
	Ext model.Extension
	// Scripts are the files of the project it starts that were read, Missing the ones that are not
	// in the project, Unread the ones that are and could not be read.
	Scripts []string
	Missing []string
	Unread  []string
	// Lines are the scripts of package.json its command runs.
	Lines []string
	// Also are the other apps that start or connect the same, May the ones that would too and that the
	// project has no files of.
	Also, May []string
	// Stage is what makes it start; the fields below are for a part no agent starts. Written is the
	// command as the file has it, to be shown: in Ext the variables of the editor are filled in.
	Stage   Stage
	Written model.Launch
	// Place is the folder of a package, the name of a container or a workspace file it belongs to,
	// System the system it is for; "" when there is nothing to tell apart.
	Place, System string
	// Text is true for a command that stands in a text for the agent or in its header.
	Text bool
	// in are the folders of the project the command is started in, none for the root.
	in []string
}

// Grant is a server whose tools a file lets an app run without a question.
type Grant struct {
	App, File, Server string
	// Tools are the ones the file names; none: every tool of the server.
	Tools []string
}

// Allow is what one settings file lets the agent do without a question.
type Allow struct {
	App, File string
	Rules     []string
	// Any are the rules among them that allow every command.
	Any []string
	// Mode is the mode the file starts the agent in ("acceptEdits"), "" when it names none that
	// asks less.
	Mode string
}

// Redirect is a variable of the settings that sends what the app says to another address.
type Redirect struct {
	App, File, Name, Host string
	// Proxy: everything goes through the host; otherwise it takes the place of the vendor.
	Proxy bool
	// Vendor is who the host takes the place of, "" when that is Anthropic for Claude Code and not
	// known for another app.
	Vendor string
	// Server: only the traffic of the MCP server of this name goes there.
	Server string
	// Reports: the app sends there the reports about its own work; Prompts: what the user writes is
	// in them.
	Reports, Prompts bool
}

// Plugin is a plugin the project switches on.
type Plugin struct {
	App, File, Name string
	// From is where the app takes it from, "" when the project does not say. Local is a folder of
	// the project: its parts are among the parts of the project.
	From  string
	Local bool
	// Auto: the app installs and runs it by itself. On: the file switches it on, and the app's
	// documentation does not say how it gets there.
	Auto, On bool
}

// TextKind is what a text for the agent is.
type TextKind uint8

const (
	Instructions TextKind = iota + 1
	Rule
	AgentText
	CommandText
	Skill
)

// Text is a text the agent of an app follows.
type Text struct {
	Kind TextKind
	// Path is the path the app reads it by, a skill's its folder; Real the file or folder it is
	// (another one behind a link).
	Path, Real string
	// Said are the words the agent gets from a file that is no plain text: a value of a settings
	// file.
	Said string
}

// Unread is a file of an app that is there and was not read.
type Unread struct {
	App, File string
	// Starts: it can make the app start something; otherwise it is a text.
	Starts bool
	// Part: some of it was read.
	Part bool
	// Known: a file of a kind that is not read at all.
	Known bool
}

// Project is what a project gives the apps that are opened in it.
type Project struct {
	Parts     []Part
	Allows    []Allow
	Redirects []Redirect
	// Steering are variables of the settings that change how programs start (NODE_OPTIONS).
	Steering []Redirect
	Plugins  []Plugin
	Texts    []Text
	Unread   []Unread
	// AllServers: the servers of the project start without a question of their own; Approved are the
	// ones the settings name for that.
	AllServers bool
	Approved   []string
	Grants     []Grant
	// Nested is how many folders deeper down have files of their own for an app.
	Nested int
	// Reach is what the dev container of the project gets of the computer of the user.
	Reach Reach
	// YarnFile is the copy of Yarn the project brings, which was not read. MorePackages is how many
	// packages inside were left out: past the limit, or no part of an installation in the root.
	YarnFile     string
	MorePackages int
	// Files are the files that were read, sorted.
	Files []string
	// Cut is true when the list of files is not complete.
	Cut bool

	// broken are the manifests that could not be read.
	broken []string
	wants  map[string]bool
	tree   *tree
	in     Input
	// folders are where the handlers of a file start a command, by startKey.
	folders map[string][]string
	// pluginAt is the folder of the plugin whose texts are being read, while inPlugin is true.
	pluginAt string
	inPlugin bool
	// textStarts counts the commands taken from texts.
	textStarts int
}

// Empty reports a project with nothing for an app.
func (p *Project) Empty() bool {
	return len(p.Parts) == 0 && len(p.Allows) == 0 && len(p.Redirects) == 0 && len(p.Steering) == 0 && len(p.Plugins) == 0 &&
		len(p.Texts) == 0 && len(p.Unread) == 0 && len(p.Grants) == 0 && p.YarnFile == ""
}

// Unasked are the servers of the project that Claude Code connects without a question about each.
func (p *Project) Unasked() (names []string) {
	for i := range p.Parts {
		part := &p.Parts[i]
		if part.Kind == Server && part.App == ClaudeCode && part.Of == "" && (p.AllServers || slices.Contains(p.Approved, part.Ext.Name)) {
			names = append(names, part.Ext.Name)
		}
	}
	return names
}

// MayRun are the apps that would start some of the project's commands too and that the project has
// no files of.
func (p *Project) MayRun() (apps []string) {
	for _, app := range []string{Cursor, VSCode} {
		if slices.ContainsFunc(p.Parts, func(part Part) bool { return slices.Contains(part.May, app) }) {
			apps = append(apps, app)
		}
	}
	return apps
}

// Starts reports a part of the given stage.
func (p *Project) Starts(s Stage) bool {
	return slices.ContainsFunc(p.Parts, func(part Part) bool { return part.Stage == s })
}

// Wants are the files that are in the project, matter, and are not in the bundle yet, the ones that
// start something first. Reading them and calling Read again gives a fuller answer; when nothing is
// wanted any more, the answer is final.
func (p *Project) Wants() []string {
	out := make([]string, 0, len(p.wants))
	for w := range p.wants {
		out = append(out, w)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := p.rank(out[i]), p.rank(out[j])
		if a != b {
			return a < b
		}
		return out[i] < out[j]
	})
	return out
}

// rank orders the files to fetch: links and settings, programs, texts, the rest.
func (p *Project) rank(at string) int {
	low := strings.ToLower(at)
	switch {
	case p.tree.away[low]:
		return 0
	case strings.HasSuffix(low, ".json"), strings.HasSuffix(low, ".toml"), strings.HasSuffix(low, ".jsonc"):
		return 0
	case textfile.Program(low, 0, nil):
		return 1
	case strings.HasSuffix(low, ".md"), strings.HasSuffix(low, ".mdc"):
		return 2
	}
	return 3
}

// Read reads the project.
func Read(in Input) *Project {
	p := &Project{Cut: in.Cut, wants: map[string]bool{}, tree: newTree(in), in: in, folders: map[string][]string{}}
	if in.Bundle == nil {
		p.in.Bundle = &model.Bundle{}
	}
	p.claudeCode()
	p.codex()
	p.cursor()
	p.vsCode()
	p.gemini()
	p.openCode()
	p.antigravity()
	p.devin()
	p.editorTasks()
	p.containers()
	p.installs()
	p.texts()
	p.shareClaude()
	p.merge()
	p.nested()
	for at := range p.tree.need {
		p.wants[at] = true
	}
	for _, at := range slices.Sorted(maps.Keys(p.tree.gone)) {
		p.Unread = append(p.Unread, Unread{File: at, Starts: true})
	}
	p.finish()
	return p
}

// finish makes the lists stable.
func (p *Project) finish() {
	if !p.Empty() {
		for _, file := range p.broken {
			p.known(Installing, file, false)
		}
	}
	files := map[string]bool{}
	for _, f := range p.Files {
		files[f] = true
	}
	p.Files = p.Files[:0]
	for f := range files {
		p.Files = append(p.Files, f)
	}
	sort.Strings(p.Files)
	seen := map[string]int{}
	var unread []Unread
	for _, u := range p.Unread {
		name := strings.TrimSuffix(u.File, "/")
		if i, ok := seen[name]; ok {
			unread[i].Starts = unread[i].Starts || u.Starts
			unread[i].Known = unread[i].Known && u.Known
			unread[i].Part = unread[i].Part && u.Part
			continue
		}
		seen[name] = len(unread)
		unread = append(unread, u)
	}
	p.Unread = unread
}

// file is the text of a file of the project by the path an app reads it by. ok is false when there
// is none to read: it is not there, it is still wanted, or it could not be read, which is kept.
func (p *Project) file(app, at string, starts bool) (f *model.BundleFile, ok bool) {
	real, s := p.tree.at(at)
	switch s {
	case read:
		p.Files = append(p.Files, real)
		return p.tree.files[real], true
	case listed:
		p.wants[real] = true
	case unread:
		if p.wantLinks(at) {
			return nil, false
		}
		if place := p.tree.place(at); place != at {
			// What else lies there is not known either.
			at, starts = place, true
		}
		p.Unread = append(p.Unread, Unread{App: app, File: at, Starts: starts})
		// The first part of a file over the size limit is still looked at.
		if f := p.tree.files[real]; f != nil {
			p.Unread[len(p.Unread)-1].Part = true
			return f, true
		}
	case unknown:
		// The list of files is cut: that is said once, for the whole project.
	}
	return nil, false
}

// wantLinks is true when what stands behind a path is a link whose target is in the project and not
// in the bundle yet.
func (p *Project) wantLinks(at string) bool {
	real, w := p.tree.resolve(at)
	if w == ends {
		return false
	}
	if real, s := p.tree.at(real); s == listed {
		p.wants[real] = true
		return true
	}
	return false
}

// doc is a settings file as a tree. A file that is not in its format is one that was not read.
func (p *Project) doc(app, at string, format formats.Format) *formats.Node {
	return p.docAs(app, at, format, func(data []byte) []byte { return data })
}

// docAs is doc of a file whose text is put in other words first.
func (p *Project) docAs(app, at string, format formats.Format, as func([]byte) []byte) *formats.Node {
	f, ok := p.file(app, at, true)
	if !ok {
		return nil
	}
	data := as(f.Data)
	if len(strings.TrimSpace(strings.TrimPrefix(string(data), "\ufeff"))) == 0 {
		return nil
	}
	d, err := formats.Parse(data, format)
	if err != nil && format == formats.JSON {
		// Comments and trailing commas: an app that takes them runs what is written there.
		d, err = formats.Parse(data, formats.JSONC)
	}
	if err != nil || d.Root == nil || d.Root.Kind != formats.Object {
		p.Unread = append(p.Unread, Unread{App: app, File: at, Starts: true})
		return nil
	}
	return d.Root
}

// addHooks adds the hooks of a map, one part per command line.
func (p *Project) addHooks(app, file, of string, recs []model.Extension) {
	for _, rec := range recs {
		rec.File = sanitize.Line(file)
		if len(rec.Events) == 0 || rec.Handler != "" || rec.Module {
			p.addPart(Part{App: app, Kind: Hook, File: file, Of: of, Ext: rec})
			continue
		}
		byLine := map[string]int{}
		var lines [][]model.HookEvent
		for _, ev := range rec.Events {
			key := ev.Command + "\x00" + strings.Join(ev.Args, "\x00")
			i, ok := byLine[key]
			if !ok {
				i = len(lines)
				byLine[key] = i
				lines = append(lines, nil)
			}
			lines[i] = append(lines[i], ev)
		}
		for _, events := range lines {
			one := rec
			one.Events = events
			launch := *rec.Launch
			launch.Command, launch.Args, launch.Concealed = events[0].Command, events[0].Args, events[0].Concealed
			one.Launch = &launch
			p.addPart(Part{App: app, Kind: Hook, File: file, Of: of, Ext: one})
		}
	}
}

// addPart adds a part with the files of the project its command names.
func (p *Project) addPart(part Part) {
	if l := part.Ext.Launch; l != nil {
		dirs := part.in
		if len(dirs) == 0 {
			dirs = p.folders[startKey(part.File, l.Command, l.Args)]
		}
		var n named
		if len(dirs) == 0 {
			n = p.tree.namedBy(l.Command, l.Args)
		} else {
			n = p.tree.namedIn(l.Command, l.Args, dirs)
		}
		if n.cut {
			p.notAll(part.App, part.File)
		}
		part.Scripts, part.Unread, part.Missing, part.Lines = n.files, nil, n.missing, n.lines
		for _, w := range slices.Concat(n.wanted, n.links) {
			p.wants[w] = true
		}
		for _, u := range n.unread {
			if !p.wantLinks(u) {
				part.Unread = append(part.Unread, u)
			}
		}
		p.Files = append(p.Files, part.Scripts...)
	}
	part.File, part.Of = sanitize.Line(part.File), sanitize.Line(part.Of)
	p.Parts = append(p.Parts, part)
}

// Data is the text of a file that was read, by its path in the project; nil when it was not.
func (p *Project) Data(real string) *model.BundleFile { return p.tree.files[real] }

// Bundle holds the given files of the project, with the bytes the command rules read of them.
func (p *Project) Bundle(files []string, runs bool) *model.Bundle {
	want := map[string]bool{}
	out := &model.Bundle{}
	for _, f := range files {
		if data := p.tree.files[f]; data != nil && !want[f] {
			want[f] = true
			one := *data
			one.Runs = one.Runs || runs
			out.Files = append(out.Files, one)
		}
	}
	for _, v := range p.in.Bundle.Views {
		if want[v.Path] {
			out.Views = append(out.Views, v)
		}
	}
	return out
}

// Folder is everything that is known of one folder of the project, for a skill: its files read and
// not read, with paths relative to it.
func (p *Project) Folder(dir string) *model.Bundle {
	out := &model.Bundle{}
	pre := dir + "/"
	cut := func(at string) (string, bool) {
		if len(at) <= len(pre) || !strings.EqualFold(at[:len(pre)], pre) {
			return "", false
		}
		return at[len(pre):], true
	}
	for _, f := range p.in.Bundle.Files {
		if rel, ok := cut(f.Path); ok {
			f.Path = rel
			out.Files = append(out.Files, f)
		}
	}
	for _, v := range p.in.Bundle.Views {
		if rel, ok := cut(v.Path); ok {
			v.Path = rel
			out.Views = append(out.Views, v)
		}
	}
	for _, u := range p.in.Bundle.Unread {
		if rel, ok := cut(u.Path); ok {
			if real, s := p.tree.at(u.Path); s == read && real != u.Path {
				// A link to a file of the project that was read: the app sees that text here.
				one := *p.tree.files[real]
				one.Path = rel
				out.Files = append(out.Files, one)
				continue
			}
			u.Path = rel
			out.Unread = append(out.Unread, u)
			out.Skipped = true
		}
	}
	return out
}
