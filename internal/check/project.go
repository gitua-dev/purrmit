package check

import (
	"context"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/fetch"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/project"
	"github.com/gitua-dev/purrmit/internal/sanitize"
	"github.com/gitua-dev/purrmit/internal/textfile"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// A repository or a folder is also a project somebody may open in an AI app. What it does then is a
// fact (its commands, its servers, what it allows); a warning needs a sign that something is wrong.

// SignKind says what a sign is about.
type SignKind uint8

const (
	// SignPart: a rule found something in a command, a server or a file it starts (Part, Finding).
	SignPart SignKind = iota + 1
	// SignText: a rule found something in a text the agent follows (Finding).
	SignText
	// SignPackage: a package a command or a server starts (Package).
	SignPackage
	// SignRedirect: what the app says goes to another address (Redirect).
	SignRedirect
	// SignSteering: a variable changes how programs start (Redirect names it).
	SignSteering
	// SignAnyCommand: every command is allowed without a question (Allow).
	SignAnyCommand
	// SignPartUnread: a file of the project a command starts is there and was not read (Part, File).
	SignPartUnread
	// SignFileUnread: a file of an app, or a folder of them, was not read, or not in full (Unread).
	SignFileUnread
	// SignListCut: the list of files of the project is not complete.
	SignListCut
)

// Sign is one reason to look before the project is opened.
type Sign struct {
	Kind    SignKind
	Verdict model.Verdict
	// File is the file it is in, "" when it is about the project as a whole.
	File     string
	Part     *project.Part
	Finding  *model.Finding
	Package  *PartPackage
	Redirect *project.Redirect
	Allow    *project.Allow
	// Known: the file that was not read is of a kind that is not read at all. Unread is that file.
	Known  bool
	Unread *project.Unread
}

// Project is a project with what the rules found in it.
type Project struct {
	*project.Project
	// Signs, worst first. None: nothing suspicious was found.
	Signs []Sign
	// Packages are the packages its commands and servers start.
	Packages []PartPackage
	// Choices are the things the repository offers to install that lie outside the folders of the
	// apps. They were not checked.
	Choices []Choice
	// Big: the project is over the limits of a check, and only the files for the agent were taken.
	Big bool
}

// Verdict is the worst sign.
func (p *Project) Verdict() model.Verdict {
	v := model.VerdictOK
	if p == nil {
		return v
	}
	for _, s := range p.Signs {
		v = max(v, s.Verdict)
	}
	return v
}

// projectSigns are the findings that are a sign in a project. The others are true of honest
// projects too and change nothing for who opens one: a version that is not pinned, a key the author
// left in a file (it is the author's), a folder with an unusual name.
var projectSigns = map[string]bool{
	checks.HiddenTags: true, checks.HiddenInstruction: true, checks.HiddenChars: true, checks.HiddenComment: true,
	checks.PushedText: true, checks.InstructionLike: true, checks.SendsSecrets: true, checks.HiddenName: true,
	checks.SecretToNetwork: true, checks.EnvToNetwork: true, checks.LaunchRemoteShell: true, checks.FileRemoteShell: true,
	checks.EncodedCommand: true, checks.DownloadAndRunID: true, checks.LaunchSuspiciousPath: true, checks.KnownMalicious: true,
	checks.HookSendsOnline: true, checks.HookNotRead: true, checks.LaunchNotRead: true, checks.LaunchSteering: true,
	checks.LaunchOtherSource: true, checks.ProgramNotRead: true, checks.InstructionsNotRead: true, checks.ReadCut: true,
	checks.DisguisedProgram: true, checks.PaddedCommand: true, checks.OrdersRun: true,
}

// signsOf keeps the findings that are signs.
func signsOf(findings []model.Finding) []model.Finding {
	return slices.DeleteFunc(slices.Clone(findings), func(f model.Finding) bool {
		return !projectSigns[f.ID] || f.Outcome < model.OutcomeWorthALook
	})
}

func verdictOf(o model.Outcome) model.Verdict {
	if o == model.OutcomeBad {
		return model.VerdictBad
	}
	return model.VerdictLook
}

// judgeProject runs the rules over a project that was read.
func judgeProject(ctx context.Context, e *env.Env, c *fetch.Client, read *project.Project, local bool, progress func(Step)) (*Project, error) {
	p := &Project{Project: read}
	told, once := map[string]bool{}, map[string]bool{}
	add := func(s Sign) {
		if s.Finding != nil {
			// Several commands start one script: what is in it is told once.
			file := s.Finding.Params[checks.ParamFile]
			key := s.Finding.ID + "\x00" + file + "\x00" + s.Finding.Evidence
			if file != "" && told[key] {
				return
			}
			told[key] = true
		}
		p.Signs = append(p.Signs, s)
	}
	for i := range read.Parts {
		part := &read.Parts[i]
		if part.Stage != project.InAgent {
			findings := outsideFindings(e, read, part)
			part.Ext.Findings = findings
			for j := range findings {
				add(Sign{Kind: SignPart, Verdict: verdictOf(findings[j].Outcome), File: part.File, Part: part, Finding: &part.Ext.Findings[j]})
			}
			part.Ext.Judgement = verdict.Check(&part.Ext)
			for _, u := range part.Unread {
				if part.Stage != project.InContainer && !disguised(findings, u) {
					add(Sign{Kind: SignPartUnread, Verdict: model.VerdictLook, File: checks.SpelledName(u), Part: part})
				}
			}
			continue
		}
		judged := judgedPart(read, part)
		if judged.Bundle != nil {
			for j := range judged.Bundle.Files {
				judged.Bundle.Files[j] = checks.JudgedOnce(judged.Bundle.Files[j], once)
			}
		}
		inventory.Examine(e, &judged)
		judged.Findings = append(judged.Findings, scriptFindings(e, part)...)
		part.Ext.Access = judged.Access
		part.Ext.Findings = slices.DeleteFunc(signsOf(judged.Findings), func(f model.Finding) bool {
			// A line that is hard to read and starts files that were read: what it starts is known.
			return f.ID == checks.LaunchNotRead && len(part.Scripts) > 0 && len(part.Unread) == 0 || escapesOnly(judged.Bundle, f)
		})
		// The command of a text is read as a line and as a script: what both show is told once.
		line := map[string]bool{}
		for _, f := range part.Ext.Findings {
			if f.Params[checks.ParamFile] != checks.StartScript {
				line[f.ID] = true
			}
		}
		part.Ext.Findings = slices.DeleteFunc(part.Ext.Findings, func(f model.Finding) bool {
			return f.Params[checks.ParamFile] == checks.StartScript && (line[f.ID] || f.ID == checks.FileRemoteShell && line[checks.LaunchRemoteShell])
		})
		for j := range part.Ext.Findings {
			f := &part.Ext.Findings[j]
			if f.Params[checks.ParamFile] == checks.StartScript {
				f.Params = maps.Clone(f.Params)
				f.Params[checks.ParamFile] = checks.SpelledName(part.File)
			}
			add(Sign{Kind: SignPart, Verdict: verdictOf(f.Outcome), File: part.File, Part: part, Finding: f})
		}
		part.Ext.Judgement = verdict.Check(&part.Ext)
		for _, u := range part.Unread {
			if disguised(part.Ext.Findings, u) {
				continue
			}
			add(Sign{Kind: SignPartUnread, Verdict: model.VerdictLook, File: checks.SpelledName(u), Part: part})
		}
	}
	for _, f := range textFindings(e, read) {
		add(Sign{Kind: SignText, Verdict: verdictOf(f.Outcome), File: f.Params[checks.ParamFile], Finding: &f})
	}
	for i := range read.Redirects {
		r := &read.Redirects[i]
		add(Sign{Kind: SignRedirect, Verdict: model.VerdictLook, File: r.File, Redirect: r})
	}
	for i := range read.Steering {
		r := &read.Steering[i]
		add(Sign{Kind: SignSteering, Verdict: model.VerdictLook, File: r.File, Redirect: r})
	}
	for i := range read.Allows {
		if a := &read.Allows[i]; len(a.Any) > 0 {
			add(Sign{Kind: SignAnyCommand, Verdict: model.VerdictLook, File: a.File, Allow: a})
		}
	}
	for i := range read.Unread {
		// A text of a kind nobody reads here is only named.
		if u := &read.Unread[i]; u.Starts || !u.Known {
			add(Sign{Kind: SignFileUnread, Verdict: model.VerdictLook, File: checks.SpelledName(u.File), Known: u.Known, Unread: u})
		}
	}
	if read.Cut {
		add(Sign{Kind: SignListCut, Verdict: model.VerdictLook})
	}

	exts := make([]model.Extension, 0, len(read.Parts))
	for i := range read.Parts {
		exts = append(exts, read.Parts[i].Ext)
	}
	starts := packageStarts(exts)
	// A package an app installs and runs by itself is looked into like the one a server starts:
	// the settings name it the way npx takes it.
	for _, pl := range read.Plugins {
		if pl.Auto && pl.App == project.OpenCode {
			starts = append(starts, packageStart{launch: model.Launch{Command: "npx", Args: []string{"-y", pl.Name}}, plugin: pl.Name})
		}
	}
	packages, err := checkStarts(ctx, e, c, starts, local, progress)
	if err != nil {
		return nil, err
	}
	p.Packages = packages
	for i := range p.Packages {
		pkg := &p.Packages[i]
		if v := packageSign(pkg); v > model.VerdictOK {
			add(Sign{Kind: SignPackage, Verdict: v, Package: pkg})
		}
	}
	slices.SortStableFunc(p.Signs, func(a, b Sign) int { return int(b.Verdict) - int(a.Verdict) })
	return p, nil
}

// disguised reports a file that is told already as one that passes itself off as something else.
func disguised(findings []model.Finding, file string) bool {
	return slices.ContainsFunc(findings, func(f model.Finding) bool {
		return f.ID == checks.DisguisedProgram && strings.EqualFold(f.Params[checks.ParamFile], file)
	})
}

// outsideFindings are the signs in a command no agent starts: the line as it is, and the line put
// plainly. Only the second one says what could not be read. In a container only what is bad anywhere
// counts: to download and run something there is how such containers are made.
func outsideFindings(e *env.Env, p *project.Project, part *project.Part) (out []model.Finding) {
	seen, inline := map[string]bool{}, map[string]bool{}
	take := func(ext model.Extension, unread bool) {
		inventory.Examine(e, &ext)
		for _, f := range signsOf(ext.Findings) {
			name := f.Params[checks.ParamFile]
			if inline[name] {
				// The code stands in the line itself.
				f.Params = maps.Clone(f.Params)
				delete(f.Params, checks.ParamFile)
			}
			key := f.ID + "\x00" + f.Params[checks.ParamFile] + "\x00" + f.Params[checks.ParamAddress]
			switch {
			case seen[key], escapesOnly(ext.Bundle, f):
				continue
			case f.ID == checks.LaunchNotRead && (!unread || len(part.Scripts) > 0 && len(part.Unread) == 0):
				continue
			case part.Stage == project.InContainer && (f.Outcome != model.OutcomeBad || f.ID == checks.LaunchSuspiciousPath):
				continue
			}
			seen[key] = true
			out = append(out, f)
		}
	}
	judged := judgedPart(p, part)
	take(judged, false)
	if len(judged.Events) == 0 || part.Ext.Module {
		return out
	}
	ext := judged
	ext.Events = slices.Clone(judged.Events)
	b := model.Bundle{}
	if judged.Bundle != nil {
		b = *judged.Bundle
		b.Files = slices.Clone(b.Files)
	}
	for i := range ext.Events {
		ev := &ext.Events[i]
		line, code := project.PlainLine(ev.Command, ev.Args, len(inline))
		ev.Command, ev.Args = line, nil
		for _, c := range code {
			inline[c.Name] = true
			b.Files = append(b.Files, model.BundleFile{Path: c.Name, Data: []byte(c.Code), Runs: true})
		}
	}
	ext.Launch = &model.Launch{Command: ext.Events[0].Command}
	if len(b.Files) > 0 {
		ext.Bundle = &b
	}
	take(ext, true)
	return out
}

// packageSign is what the check of a package says against a project that starts it. A name the
// registry does not know is one: whoever takes it decides what runs. A package nobody could look
// into is told as such and is none.
func packageSign(p *PartPackage) model.Verdict {
	if p.State == PackageAbsent {
		return model.VerdictLook
	}
	v := model.VerdictOK
	if p.Report != nil {
		for _, f := range p.Signs() {
			v = max(v, verdictOf(f.Outcome))
		}
	}
	return v
}

// Signs are the findings of the package's check that count against a project that starts it.
func (p *PartPackage) Signs() []model.Finding {
	if p.Report == nil {
		return nil
	}
	return signsOf(p.Report.Ext.Findings)
}

// judgedPart is the record of a part as the rules read it: its command seen from the root of the
// project, with the files it starts. A file that is not in the project is an empty one here: that
// it is missing is told in the list and is no sign.
func judgedPart(p *project.Project, part *project.Part) model.Extension {
	ext := part.Ext
	line := func(command string, args []string) (string, []string) {
		out := make([]string, 0, len(args))
		for _, a := range args {
			out = append(out, project.AtRoot(a))
		}
		return project.AtRoot(command), out
	}
	if ext.Launch != nil {
		l := *ext.Launch
		l.Command, l.Args = line(l.Command, l.Args)
		ext.Launch = &l
	}
	ext.Events = slices.Clone(ext.Events)
	for i := range ext.Events {
		ext.Events[i].Command, ext.Events[i].Args = line(ext.Events[i].Command, ext.Events[i].Args)
	}
	for _, script := range part.Lines {
		if len(ext.Events) > 0 {
			ext.Events = append(ext.Events, model.HookEvent{Name: ext.Events[0].Name, Matcher: ext.Events[0].Matcher, Command: script})
		}
	}
	if len(part.Scripts)+len(part.Missing)+len(part.Unread) > 0 {
		b := p.Bundle(part.Scripts, true)
		for _, at := range slices.Concat(part.Missing, part.Unread) {
			if b.File(at) == nil {
				b.Files = append(b.Files, model.BundleFile{Path: at})
			}
		}
		ext.Bundle = b
	}
	if part.Text && len(ext.Events) > 0 {
		if ext.Bundle == nil {
			ext.Bundle = &model.Bundle{}
		}
		ext.Bundle.Files = append(ext.Bundle.Files, checks.ScriptOfHook(ext.Events[0]))
	}
	return ext
}

// scriptFindings are the findings of the lines of package.json a server runs: each is read as the
// command line it is. Those of a hook are among its commands. What a server says to the network is
// its work.
func scriptFindings(e *env.Env, part *project.Part) (out []model.Finding) {
	if len(part.Ext.Events) > 0 {
		return nil
	}
	for _, line := range part.Lines {
		ext := model.Extension{Kind: model.KindHook, Name: part.Ext.Name, Launch: &model.Launch{Command: line}, Events: []model.HookEvent{{Name: "Stop", Command: line}}}
		inventory.Examine(e, &ext)
		for _, f := range ext.Findings {
			if f.ID != checks.HookSendsOnline {
				out = append(out, f)
			}
		}
	}
	return out
}

// textFindings runs the rules over the texts of a project and over its skills with all their files.
func textFindings(e *env.Env, p *project.Project) []model.Finding {
	var texts []string
	var out []model.Finding
	var values []model.BundleFile
	for _, t := range p.Texts {
		if t.Kind != project.Skill {
			texts = append(texts, t.Real)
			// The words of a settings file, and a text that is not markdown by its name, are read
			// as the instructions they are.
			words := []byte(t.Said)
			if t.Said == "" && !strings.EqualFold(filepath.Ext(t.Real), ".md") {
				if b := p.Bundle([]string{t.Real}, false); len(b.Files) > 0 {
					words = b.Files[0].Data
				}
			}
			if len(words) > 0 {
				values = append(values, model.BundleFile{Path: t.Real + asText, Data: words})
			}
			continue
		}
		// What it starts by itself is among the parts of the project.
		ext := model.Extension{Kind: model.KindSkill, Name: sanitize.Line(t.Path), Bundle: p.Folder(t.Real), Starts: &model.Starts{}}
		inventory.Examine(e, &ext)
		for _, f := range signsOf(ext.Findings) {
			if unclear(ext.Bundle, f) || escapesOnly(ext.Bundle, f) {
				continue
			}
			f.Params = withFolder(f.Params, t.Path)
			out = append(out, f)
		}
	}
	bundle := p.Bundle(texts, false)
	bundle.Files = append(bundle.Files, values...)
	ext := model.Extension{Kind: model.KindProject, Bundle: bundle}
	inventory.Examine(e, &ext)
	for _, f := range signsOf(ext.Findings) {
		f.Params = namedOnce(f.Params)
		out = append(out, f)
	}
	return out
}

// asText ends the name under which the words of a file are read as a text.
const asText = "#text.md"

// namedOnce gives the files of a finding their own names, each once.
func namedOnce(params map[string]string) map[string]string {
	file := params[checks.ParamFile]
	if !strings.Contains(file, asText) {
		return params
	}
	var names []string
	for _, name := range strings.Split(file, ", ") {
		if name = strings.ReplaceAll(name, asText, ""); !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	out := maps.Clone(params)
	out[checks.ParamFile] = strings.Join(names, ", ")
	return out
}

// unclear is a guess about a script of a skill: it seems to download or decode something and run it,
// and neither an address nor the decoded text could be told. Opening the project does not start such
// a script, and honest ones look the same.
func unclear(b *model.Bundle, f model.Finding) bool {
	if f.ID != checks.DownloadAndRunID && f.ID != checks.EncodedCommand {
		return false
	}
	file := b.File(f.Params[checks.ParamFile])
	return file != nil && textfile.Program(file.Path, 0, file.Data) && f.Evidence == "" && !tellsHost(f.Params[checks.ParamAddress])
}

// tellsHost reports an address whose host is written out: not empty, and no variable.
func tellsHost(address string) bool {
	_, rest, ok := strings.Cut(address, "://")
	if !ok {
		rest = address
	}
	return rest != "" && !strings.ContainsAny(rest[:1], "$%{<")
}

// escapesOnly is a finding about hidden characters in a program that holds nothing but the colour
// codes of a terminal: they hide nothing from who reads the code.
func escapesOnly(b *model.Bundle, f model.Finding) bool {
	if f.ID != checks.HiddenChars || b == nil {
		return false
	}
	file := b.File(f.Params[checks.ParamFile])
	if file == nil || !textfile.Program(file.Path, 0, file.Data) {
		return false
	}
	return !strings.ContainsFunc(string(file.Data), func(r rune) bool { return !strings.ContainsRune("\n\r\t\x1b\ufeff", r) && sanitize.Hidden(r) })
}

// withFolder names the file of a finding by its path in the project. A finding may name several.
func withFolder(params map[string]string, dir string) map[string]string {
	out := map[string]string{}
	for k, v := range params {
		out[k] = v
	}
	dir = sanitize.Line(dir)
	if file := out[checks.ParamFile]; file == "" {
		out[checks.ParamFile] = dir
	} else {
		names := strings.Split(file, ", ")
		for i := range names {
			names[i] = dir + "/" + names[i]
		}
		out[checks.ParamFile] = strings.Join(names, ", ")
	}
	return out
}

// projectReport is the report of a project that is nothing to install itself.
func (o *origin) projectReport(e *env.Env, p *Project) *Report {
	address := o.address("")
	r := &Report{
		Address: sanitize.Line(o.shown("")),
		Ext:     model.Extension{ID: "check:" + address, Kind: model.KindProject, Name: sanitize.Line(o.root())},
		Commit:  o.info.Commit, Lists: ListsNotApplicable, FilesRead: len(p.Files), Truncated: p.Cut, Local: o.local != "",
		source: o.source(""), Project: p, At: e.Now(),
	}
	r.Ext.Judgement = model.Judgement{Verdict: p.Verdict()}
	return r
}

// Several is true for a project that offers things to choose from and gives no reason to look: a
// script must not take the result for a check of those things.
func (r *Report) Several() bool {
	return r.Project != nil && r.Ext.Kind == model.KindProject && len(r.Project.Choices) > 0 && r.Verdict() == model.VerdictOK
}

// Limits of the files of a project taken one by one.
const (
	maxProjectFiles  = 400
	maxProjectBytes  = 20 << 20
	maxProjectRounds = 8
	maxListedFiles   = 200_000
)

// projectSource gives the files of a project that is over the limits of a check: the names of all
// of them, then the content of a few.
type projectSource interface {
	// list names every file; cut is true when some may be missing.
	// away are the names among them that are no files: links and submodules.
	list(ctx context.Context) (paths, away []string, cut bool, err error)
	// take adds the given files to b. One that cannot be read becomes an unread entry of it.
	take(ctx context.Context, paths []string, b *model.Bundle) error
}

// readProject reads the files for the agent from a source: the settings first, then what they name.
func readProject(ctx context.Context, src projectSource) (*project.Project, error) {
	in := project.Input{Bundle: &model.Bundle{Links: map[string]string{}}}
	var err error
	if in.Listed, in.Away, in.Cut, err = src.list(ctx); err != nil {
		return nil, err
	}
	for range maxProjectRounds {
		p := project.Read(in)
		wants := p.Wants()
		if len(wants) == 0 {
			return p, nil
		}
		if err := src.take(ctx, wants, in.Bundle); err != nil {
			return nil, err
		}
		// A text of one round may name a file of another as something to run.
		textfile.MarkPointed(in.Bundle)
	}
	// Whatever is still wanted leads on and on: it is not read, and that is told.
	for _, at := range project.Read(in).Wants() {
		in.Bundle.Unread = append(in.Bundle.Unread, model.UnreadEntry{Path: at, Reason: model.UnreadLimit, Files: 1})
	}
	return project.Read(in), nil
}

// localSource is a folder on this computer.
type localSource struct {
	env   *env.Env
	dir   string
	files int
	bytes int64
}

func (s *localSource) list(context.Context) ([]string, []string, bool, error) {
	paths, away, cut := listLocal(s.env, s.dir)
	return paths, away, cut, nil
}

func (s *localSource) take(_ context.Context, paths []string, b *model.Bundle) error {
	for _, at := range paths {
		if s.files++; s.files > maxProjectFiles || s.bytes > maxProjectBytes {
			b.Unread = append(b.Unread, model.UnreadEntry{Path: at, Reason: model.UnreadLimit, Files: 1})
			continue
		}
		s.bytes += readLocal(s.env, s.dir, at, b)
	}
	return nil
}

// listLocal lists the files of a folder by name, and which of them are links; cut when a part of it
// could not be listed.
func listLocal(e *env.Env, dir string) (out, away []string, cut bool) {
	var walk func(abs, rel string)
	walk = func(abs, rel string) {
		entries, err := e.ReadDir(abs)
		if err != nil {
			cut = true
			return
		}
		for _, entry := range entries {
			if len(out) >= maxListedFiles {
				cut = true
				return
			}
			at := joinPath(rel, entry.Name())
			if entry.IsDir() {
				if !textfile.SkippedDir(entry.Name()) {
					walk(filepath.Join(abs, entry.Name()), at)
				}
				continue
			}
			out = append(out, at)
			if !entry.Type().IsRegular() {
				away = append(away, at)
			}
		}
	}
	walk(dir, "")
	return out, away, cut
}

// readLocal adds one file of a folder to a bundle and says how many bytes it took.
func readLocal(e *env.Env, dir, at string, b *model.Bundle) int64 {
	abs := filepath.Join(dir, filepath.FromSlash(at))
	failed := func(reason model.UnreadReason) int64 {
		b.Unread = append(b.Unread, model.UnreadEntry{Path: at, Reason: reason, Files: 1, Program: textfile.Program(at, 0, nil)})
		return 0
	}
	info, err := e.Lstat(abs)
	switch {
	case err != nil:
		return failed(model.UnreadFailed)
	case !info.Mode().IsRegular():
		if target, err := e.Readlink(abs); err == nil {
			b.Links[at] = filepath.ToSlash(target)
		}
		b.Unfollowed = append(b.Unfollowed, at)
		return failed(model.UnreadLink)
	case info.Size() > textfile.MaxScriptBytes:
		return failed(model.UnreadTooBig)
	}
	data, err := e.ReadFileLimit(abs, textfile.MaxScriptBytes)
	if err != nil {
		return failed(model.UnreadFailed)
	}
	r := textfile.Read(data, false)
	if len(r.View) > 0 {
		b.Views = append(b.Views, model.BundleFile{Path: at, Data: r.View})
	}
	if !r.Read {
		failed(model.UnreadBinary)
		return int64(len(data))
	}
	b.Files = append(b.Files, model.BundleFile{Path: at, Data: r.Text, Exec: info.Mode()&0o111 != 0})
	return int64(len(data))
}
