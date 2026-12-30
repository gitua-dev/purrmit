package present

import (
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/project"
)

// The words of the check of a project, for the plain check and the interface alike.

// ProjectItem is one command or server under a row: when or what, and the command line.
type ProjectItem struct {
	Left, Right string
	// Notes are said under it.
	Notes []string
	// File is the settings file a server is in, "" for a command.
	File string
}

// ProjectRow is one row: its label, its sentence and what is listed under it.
type ProjectRow struct {
	// Verdict is the mark of a sign; VerdictNone for a fact.
	Verdict model.Verdict
	Label   string
	Text    string
	// Command is the command line a sign is about, File the file it is in; "" when the sentence
	// says it already.
	Command, File string
	Items         []ProjectItem
	// Rest says how many more items there are, "" when all are listed.
	Rest string
	// Notes are sentences under the row.
	Notes []string
}

// ProjectView is the whole result in words.
type ProjectView struct {
	// Head is the sentence of the verdict with the number of files read.
	Head  string
	Signs []ProjectRow
	// What is the title over Facts, "" when there are none.
	What  string
	Facts []ProjectRow
	// Notes are the closing sentences, in order.
	Notes []string
	// Choices says what else can be installed from here, "" when nothing.
	Choices string
}

// projectShown is how many commands or servers a row lists before "and N more".
const projectShown = 5

// Project words a project. full lists every command.
func Project(loc i18n.Loc, r *check.Report, full bool) ProjectView {
	p := r.Project
	var v ProjectView
	empty := p.Empty()
	read := loc.N(i18n.CheckFilesRead, len(p.Files))
	switch p.Verdict() {
	case model.VerdictBad:
		v.Head = loc.T(i18n.ProjectBad)
	case model.VerdictLook:
		v.Head = loc.T(i18n.ProjectLook)
		if len(p.Files) > 0 {
			v.Head += " " + read
		}
	default:
		if empty {
			v.Head = loc.T(i18n.ProjectEmpty)
			v.Notes = append(v.Notes, loc.T(i18n.ProjectEmptyWhy))
		} else {
			v.Head = loc.T(i18n.ProjectOK) + " " + read
		}
	}
	v.Signs = ProjectSigns(loc, p)
	v.Facts = projectFacts(loc, p, full)
	if len(v.Facts) > 0 {
		v.What = loc.T(i18n.ProjectWhat)
		if len(v.Signs) > 0 {
			v.What = loc.T(i18n.ProjectWhatElse)
		}
	}
	if app := asksFirst(p); app != "" {
		v.Notes = append(v.Notes, loc.T(i18n.ProjectTrust, i18n.Args{"app": app}))
	}
	switch apps := p.MayRun(); len(apps) {
	case 2:
		v.Notes = append(v.Notes, loc.T(i18n.ProjectMayRunBoth))
	case 1:
		v.Notes = append(v.Notes, loc.T(i18n.ProjectMayRunOne, i18n.Args{"app": apps[0]}))
	}
	// Whoever is told not to open it needs no word on what the editor asks.
	if p.Starts(project.OnOpen) && p.Verdict() != model.VerdictBad {
		v.Notes = append(v.Notes, loc.T(i18n.ProjectEditorAsks))
	}
	if p.Starts(project.OnInstall) {
		v.Notes = append(v.Notes, loc.T(i18n.ProjectInstallAsksNot))
	}
	if p.MorePackages > 0 {
		v.Notes = append(v.Notes, loc.N(i18n.ProjectMorePackages, p.MorePackages))
	}
	if p.Nested > 0 {
		v.Notes = append(v.Notes, loc.N(i18n.ProjectNested, p.Nested))
	}
	if p.Big {
		v.Notes = append(v.Notes, loc.T(i18n.ProjectBig))
	}
	v.Notes = append(v.Notes, loc.T(i18n.ProjectCodeNotChecked))
	v.Choices = projectChoices(loc, p.Choices)
	return v
}

// asksFirst is the app that asks whether the folder is trusted before any of this works: said when
// everything the project starts or allows is for that app, and it is one whose documentation says
// that it asks.
func asksFirst(p *check.Project) string {
	var all [][]string
	for i := range p.Parts {
		if p.Parts[i].Stage == project.InAgent {
			all = append(all, p.Parts[i].Apps())
		}
	}
	for _, a := range p.Allows {
		all = append(all, []string{a.App})
	}
	for _, r := range p.Redirects {
		all = append(all, []string{r.App})
	}
	for _, r := range p.Steering {
		all = append(all, []string{r.App})
	}
	for _, g := range p.Grants {
		all = append(all, []string{g.App})
	}
	for _, app := range []string{project.ClaudeCode, project.Codex} {
		if len(all) > 0 && !slices.ContainsFunc(all, func(apps []string) bool { return !slices.Contains(apps, app) }) {
			return app
		}
	}
	return ""
}

// appsOf names the apps that start or connect a part.
func appsOf(part *project.Part) string { return strings.Join(part.Apps(), ", ") }

// starterOf names what starts a part, in words.
func starterOf(loc i18n.Loc, part *project.Part) string {
	if part.App == project.Installing {
		return loc.T(i18n.ProjectInstalling)
	}
	return appsOf(part)
}

func projectChoices(loc i18n.Loc, choices []check.Choice) string {
	if len(choices) == 0 {
		return ""
	}
	msg := i18n.ProjectChoicesThings
	kinds := map[model.Kind]bool{}
	for _, c := range choices {
		kinds[c.Kind] = true
	}
	if len(kinds) == 1 {
		switch choices[0].Kind {
		case model.KindSkill:
			msg = i18n.ProjectChoicesSkills
		case model.KindLocalServer:
			msg = i18n.ProjectChoicesServers
		case model.KindPlugin:
			msg = i18n.ProjectChoicesPlugins
		}
	}
	return loc.N(msg, len(choices))
}

// ProjectBeside are the rows of the project around a thing that was checked: its signs, or one
// line that says what it does.
func ProjectBeside(loc i18n.Loc, p *check.Project) (title string, rows []ProjectRow) {
	title = loc.T(i18n.ProjectBeside)
	if rows = ProjectSigns(loc, p); len(rows) > 0 {
		return title, rows
	}
	var facts []string
	for _, row := range projectFacts(loc, p, false) {
		text := strings.TrimSuffix(row.Text, ".")
		if text == "" {
			var names []string
			for _, it := range row.Items {
				names = append(names, it.Left)
			}
			text = listOf(loc, names, projectShown)
		}
		facts = append(facts, row.Label+": "+text)
	}
	return title, []ProjectRow{{Text: strings.TrimSpace(loc.T(i18n.ProjectBesideOK, i18n.Args{"facts": sentence(strings.Join(facts, "; "))}))}}
}

func sentence(s string) string {
	if s == "" {
		return ""
	}
	return s + "."
}

// commandLine is a command as it is shown: masked, on one line, with the folder of the project left
// out.
func commandLine(part *project.Part) string {
	l := part.Ext.Launch
	if part.Stage != project.InAgent && l != nil {
		l = &part.Written
	}
	switch {
	case l == nil:
		return ""
	case part.Kind == project.Server:
		return project.AtRoot(env.Redact(checks.MaskLaunch(l)))
	}
	return project.AtRoot(env.Redact(checks.MaskHookLine(l.Command, l.Args)))
}

// projectWhen says when a command runs.
func projectWhen(loc i18n.Loc, part *project.Part) string {
	if part.Stage != project.InAgent {
		return outsideWhen(loc, part)
	}
	when := ""
	words := map[string]bool{}
	for _, ev := range part.Ext.Events {
		w := eventWhen(loc, ev)
		if !words[w] {
			words[w] = true
			when = w
		}
	}
	if len(words) > 1 {
		when = loc.N(i18n.ProjectOnEvents, len(words))
	}
	switch {
	case part.Of == "":
		return when
	case part.Ext.Scope == model.ScopePlugin:
		return loc.T(i18n.ProjectOfPlugin, i18n.Args{"name": checks.MaskValue(part.Of), "when": when})
	}
	return checks.MaskValue(part.Of) + ": " + when
}

// outsideWhen says when a command no agent starts runs: with the package or the container it is of,
// and the system it is for.
func outsideWhen(loc i18n.Loc, part *project.Part) string {
	when := ""
	if len(part.Ext.Events) > 0 {
		when = part.Ext.Events[0].Name
		if m := i18n.ProjectWhenOutside[when]; m != nil {
			when = loc.T(m)
		}
	}
	switch {
	case part.Place == "":
	case part.Stage == project.OnOpen:
		when = loc.T(i18n.ProjectWhenOpenFile, i18n.Args{"file": checks.SpelledName(part.Place)})
	default:
		when = checks.SpelledName(part.Place) + ": " + when
	}
	if part.System != "" {
		when += " (" + part.System + ")"
	}
	return when
}

var longBlank = regexp.MustCompile(`[ \t\x{00a0}\x{2000}-\x{200a}\x{3000}]{40,}`)

// blanksTold puts the number of blanks in place of a long run of them, so that what follows is seen.
func blanksTold(loc i18n.Loc, line string) string {
	return longBlank.ReplaceAllStringFunc(line, func(run string) string {
		return " " + loc.N(i18n.ProjectBlanks, utf8.RuneCountInString(run)) + " "
	})
}

func eventWhen(loc i18n.Loc, ev model.HookEvent) string {
	tools := strings.TrimSpace(ev.Matcher)
	if tools == "" || tools == "*" || tools == ".*" {
		if m := i18n.ProjectWhenEvery[ev.Name]; m != nil {
			return loc.T(m)
		}
	} else if m := i18n.ProjectWhenTools[ev.Name]; m != nil {
		return loc.T(m, i18n.Args{"tools": Truncate(checks.MaskText(strings.ReplaceAll(tools, "|", ", ")), 40)})
	}
	if m := i18n.ProjectWhen[ev.Name]; m != nil {
		return loc.T(m)
	}
	return Truncate(checks.MaskText(EventWord(loc, model.HookEvent{Name: ev.Name})), 40)
}

// ProjectSigns are the signs of a project as rows, worst first.
func ProjectSigns(loc i18n.Loc, p *check.Project) []ProjectRow {
	var out []ProjectRow
	for i := range p.Signs {
		out = append(out, projectSign(loc, &p.Signs[i]))
	}
	return out
}

func projectSign(loc i18n.Loc, s *check.Sign) ProjectRow {
	row := ProjectRow{Verdict: s.Verdict, File: checks.SpelledName(s.File)}
	// A program an app loads by itself is named by its file.
	program := s.Part != nil && s.Part.Ext.Module && s.Part.Of == ""
	if s.Part != nil {
		if s.Part.Stage == project.OnInstall && len(s.Part.Ext.Events) > 0 && !s.Part.Ext.Module {
			// Which of the scripts of the file it is.
			row.File += ", " + s.Part.Ext.Events[0].Name
		}
		row.Label = loc.T(i18n.ProjectLabelStarts)
		if s.Part.Kind == project.Server {
			row.Label = loc.T(i18n.ProjectLabelServers)
		}
		row.Command = blanksTold(loc, commandLine(s.Part))
		if program {
			row.Command = checks.SpelledName(s.Part.File)
		}
		if len(s.Part.Also) > 0 && s.Part.Stage == project.InAgent {
			row.Notes = append(row.Notes, loc.T(i18n.ProjectSignApps, i18n.Args{"apps": appsOf(s.Part)}))
		}
	}
	switch s.Kind {
	case check.SignPart:
		row.Text = partSign(loc, s)
		if s.Finding.ID == checks.DisguisedProgram {
			row.Text += " " + Finding(loc, *s.Finding, "").Why
		}
	case check.SignText:
		row.Label = loc.T(i18n.ProjectLabelTexts)
		f := *s.Finding
		if f.ID == checks.OrdersRun && f.Params[checks.ParamWhat] == checks.OrderAtLoad && !strings.EqualFold(path.Base(f.Params[checks.ParamFile]), clients.SkillFile) {
			// Nothing is installed or loaded here but the text itself, at the start.
			f.Params = maps.Clone(f.Params)
			f.Params[checks.ParamWhat] = checks.OrderAtStart
		}
		t := Finding(loc, f, "")
		row.Text, row.File = t.Text, ""
		if t.Why != "" {
			row.Notes = append(row.Notes, t.Why)
		}
		if s.Finding.ID == checks.OrdersRun {
			row.Notes = append(row.Notes, orderAdvice(loc, *s.Finding))
		}
	case check.SignPackage:
		row.Label = loc.T(i18n.ProjectLabelServers)
		if len(s.Package.Plugins) > 0 && s.Package.Part == "" {
			row.Label = loc.T(i18n.ProjectLabelStarts)
		}
		row.Text = packageSignText(loc, s.Package)
	case check.SignRedirect:
		row.Label = loc.T(i18n.ProjectLabelSends)
		msg := i18n.ProjectSignRedirect
		switch {
		case s.Redirect.Reports && s.Redirect.Prompts:
			msg = i18n.ProjectSignReportsText
		case s.Redirect.Reports:
			msg = i18n.ProjectSignReports
		case s.Redirect.Server != "" && s.Redirect.Proxy:
			msg = i18n.ProjectSignServerProxy
		case s.Redirect.Server != "":
			msg = i18n.ProjectSignServerAddress
		case s.Redirect.Proxy:
			msg = i18n.ProjectSignProxy
		case s.Redirect.Vendor != "":
			msg = i18n.ProjectSignRedirectOf
		case s.Redirect.App != project.ClaudeCode:
			msg = i18n.ProjectSignRedirectTo
		}
		row.Text = loc.T(msg, i18n.Args{"app": s.Redirect.App, "host": checks.MaskText(s.Redirect.Host), "vendor": s.Redirect.Vendor, "name": checks.MaskValue(s.Redirect.Server)})
	case check.SignSteering:
		row.Label = loc.T(i18n.ProjectLabelStarts)
		row.Text = loc.T(i18n.ProjectSignSteering, i18n.Args{"app": s.Redirect.App, "name": s.Redirect.Name})
	case check.SignAnyCommand:
		row.Label = loc.T(i18n.ProjectLabelAllows)
		rules := make([]string, len(s.Allow.Any))
		for i, r := range s.Allow.Any {
			rules[i] = Truncate(checks.MaskText(r), 60)
		}
		row.Text = loc.T(i18n.ProjectSignAnyCommand, i18n.Args{"rules": strings.Join(rules, ", ")})
	case check.SignPartUnread:
		row.Text = loc.T(i18n.ProjectSignPartUnread, i18n.Args{"file": s.File})
		row.File = checks.SpelledName(s.Part.File)
	case check.SignFileUnread:
		row.Label = loc.T(i18n.ProjectLabelUnread)
		msg := i18n.ProjectSignFileUnread
		switch u := s.Unread; {
		case s.Known:
			msg = i18n.ProjectSignFileKnown
		case u != nil && !u.Starts:
			msg = i18n.ProjectSignTextUnread
		case u != nil && !u.Part:
			msg = i18n.ProjectSignPlaceUnread
		}
		row.Text, row.File = loc.T(msg, i18n.Args{"file": s.File}), ""
	case check.SignListCut:
		row.Label = loc.T(i18n.ProjectLabelUnread)
		row.Text = loc.T(i18n.ProjectSignListCut)
	}
	if program {
		row.File = ""
	}
	return row
}

// partSign words a finding about a command or a server.
func partSign(loc i18n.Loc, s *check.Sign) string {
	f, part := s.Finding, s.Part
	if f.ID == checks.DownloadAndRunID && f.Params[checks.ParamFile] == "" && len(part.Ext.Events) == 1 {
		if name := part.Ext.Events[0].Name; name == project.SkillUsed || name == project.CommandUsed {
			return startsDownload(loc, part.File, f.Params[checks.ParamAddress])
		}
	}
	args := i18n.Args{"app": starterOf(loc, part), "when": projectWhen(loc, part), "name": checks.MaskValue(part.Ext.Name)}
	switch {
	case f.ID == checks.DownloadAndRunID && f.Params[checks.ParamFile] == "" && f.Params[checks.ParamScript] == "" &&
		f.Params[checks.ParamAddress] != "" && part.Kind == project.Hook && part.Of == "":
		args["address"] = Truncate(model.Remote{URL: f.Params[checks.ParamAddress]}.Authority(), 60)
		switch part.Stage {
		case project.OnInstall:
			return loc.T(i18n.ProjectSignDownloadInstall, args)
		case project.OnOpen:
			return loc.T(i18n.ProjectSignDownloadFolder, args)
		case project.OnHost:
			return loc.T(i18n.ProjectSignDownloadHost, args)
		}
		if args["when"] == loc.T(i18n.ProjectWhen["SessionStart"]) {
			return loc.T(i18n.ProjectSignDownloadOpen, args)
		}
		return loc.T(i18n.ProjectSignDownload, args)
	case f.ID == checks.LaunchNotRead && part.Kind == project.Server:
		return loc.T(i18n.ProjectSignServerLaunch, args)
	case f.ID == checks.LaunchNotRead:
		return loc.T(i18n.ProjectSignLaunch, args)
	}
	return Finding(loc, *f, "").Text
}

func packageSignText(loc i18n.Loc, p *check.PartPackage) string {
	if p.State == check.PackageAbsent {
		return loc.T(i18n.ProjectSignPackageAbsent, i18n.Args{"name": p.Name, "registry": p.Registry})
	}
	text := ""
	worst := model.OutcomeNotChecked
	for _, f := range p.Signs() {
		if f.Outcome > worst {
			worst, text = f.Outcome, Finding(loc, f, "").Text
		}
	}
	return loc.T(i18n.ProjectSignPackage, i18n.Args{"name": p.Name, "text": text})
}

// projectFacts are the rows of what the project does, signs aside.
func projectFacts(loc i18n.Loc, p *check.Project, full bool) []ProjectRow {
	var out []ProjectRow
	signed := map[*project.Part]bool{}
	for _, s := range p.Signs {
		// A command its own row quotes is not listed twice; one that starts a bad file still is.
		if s.Part != nil {
			signed[s.Part] = true
		}
	}
	type starter struct {
		app   string
		stage project.Stage
	}
	apps := map[starter][]*project.Part{}
	var order []starter
	var servers []*project.Part
	for i := range p.Parts {
		part := &p.Parts[i]
		switch {
		case signed[part]:
		case part.Kind == project.Server:
			servers = append(servers, part)
		default:
			app := starter{starterOf(loc, part), part.Stage}
			if apps[app] == nil {
				order = append(order, app)
			}
			apps[app] = append(apps[app], part)
		}
	}
	inContainer := func(s project.Stage) bool { return s == project.OnHost || s == project.InContainer }
	reached := false
	for i, app := range order {
		row := startsRow(loc, app.app, apps[app], full)
		if inContainer(app.stage) && !slices.ContainsFunc(order[i+1:], func(a starter) bool { return inContainer(a.stage) }) {
			row.Notes = append(row.Notes, reachNotes(loc, &p.Reach)...)
			reached = true
		}
		out = append(out, row)
	}
	contained := slices.ContainsFunc(p.Parts, func(part project.Part) bool { return inContainer(part.Stage) })
	if r := &p.Reach; contained && !reached && (r.Docker || r.Open || len(r.Paths) > 0) {
		// All its commands are among the signs; what it gets of the computer is told all the same.
		notes := reachNotes(loc, r)
		out = append(out, ProjectRow{Label: project.DevContainer, Text: notes[0], Notes: notes[1:]})
	}
	if p.YarnFile != "" {
		out = append(out, ProjectRow{Label: loc.T(i18n.ProjectLabelStarts), Text: loc.T(i18n.ProjectYarn, i18n.Args{"file": checks.SpelledName(p.YarnFile)})})
	}
	if len(servers) > 0 {
		out = append(out, serversRow(loc, p, servers, full))
	}
	for i := range p.Allows {
		if a := &p.Allows[i]; len(a.Any) == 0 || a.Mode != "" || len(namedRules(a)) > 0 {
			out = append(out, allowRow(loc, a, full))
		}
	}
	for i := range p.Grants {
		g := &p.Grants[i]
		args := i18n.Args{"app": g.App, "name": checks.MaskValue(g.Server)}
		msg := i18n.ProjectGrantAll
		if len(g.Tools) > 0 {
			msg = i18n.ProjectGrantTools
			tools := make([]string, len(g.Tools))
			for j, t := range g.Tools {
				tools[j] = Truncate(checks.MaskValue(t), 40)
			}
			args["tools"] = listOf(loc, tools, most(tools, full))
		}
		out = append(out, ProjectRow{Label: loc.T(i18n.ProjectLabelAllows), Text: loc.T(msg, args)})
	}
	if unasked := p.Unasked(); len(unasked) > 0 {
		for i := range unasked {
			unasked[i] = checks.MaskValue(unasked[i])
		}
		out = append(out, ProjectRow{Label: loc.T(i18n.ProjectLabelAllows), Text: loc.T(i18n.ProjectUnasked, i18n.Args{"app": project.ClaudeCode, "names": listOf(loc, unasked, most(unasked, full))})})
	}
	for _, pl := range p.Plugins {
		msg, label := i18n.ProjectPluginFrom, i18n.ProjectLabelPlugins
		var notes []string
		pkg := pluginPackage(p, &pl)
		switch {
		case pl.Auto && pkg != nil:
			msg, label = i18n.ProjectPluginRuns, i18n.ProjectLabelStarts
			if note := packageNote(loc, pkg); note != "" {
				notes = append(notes, note)
			}
		case pl.Auto:
			msg, label = i18n.ProjectPluginAuto, i18n.ProjectLabelStarts
		case pl.On:
			msg = i18n.ProjectPluginOn
		case pl.Local:
			msg = i18n.ProjectPluginOwn
		case pl.From == "":
			msg = i18n.ProjectPluginPlain
		}
		out = append(out, ProjectRow{Label: loc.T(label), Text: loc.T(msg, i18n.Args{"app": pl.App, "name": PluginName(pl.Name), "from": checks.MaskText(pl.From)}), Notes: notes})
	}
	if row, ok := textsRow(loc, p); ok {
		out = append(out, row)
	}
	var unread []string
	for _, u := range p.Unread {
		if !u.Starts && u.Known {
			unread = append(unread, checks.SpelledName(u.File))
		}
	}
	if len(unread) > 0 {
		out = append(out, ProjectRow{Label: loc.T(i18n.ProjectLabelUnread), Text: listOf(loc, unread, most(unread, full)) + "."})
	}
	return out
}

// pluginPackage is the check of the package a plugin is, nil when it was not looked into as one.
func pluginPackage(p *check.Project, pl *project.Plugin) *check.PartPackage {
	for i := range p.Packages {
		if pl.App == project.OpenCode && slices.Contains(p.Packages[i].Plugins, pl.Name) {
			return &p.Packages[i]
		}
	}
	return nil
}

// PluginName is "name@marketplace" with each half masked on its own: together they read as an address,
// whose host is never masked.
func PluginName(s string) string {
	if strings.ContainsAny(s, ":\\") || strings.Contains(s, "/") && !strings.HasPrefix(s, "@") {
		// An address or a path, and what stands before its "@" may be a password.
		return checks.MaskText(s)
	}
	parts := strings.Split(s, "@")
	for i := range parts {
		parts[i] = checks.MaskValue(parts[i])
	}
	return strings.Join(parts, "@")
}

// most is how many of the names a row lists: all of them in the full list.
func most(names []string, full bool) int {
	if full {
		return len(names)
	}
	return projectShown
}

// listOf joins names, the rest past n as a count.
func listOf(loc i18n.Loc, names []string, n int) string {
	if len(names) <= n {
		return strings.Join(names, ", ")
	}
	return loc.T(i18n.ProjectAllowedMore, i18n.Args{"rules": strings.Join(names[:n], ", "), "n": len(names) - n})
}

// reachNotes say what a dev container gets of the computer.
func reachNotes(loc i18n.Loc, r *project.Reach) (out []string) {
	if len(r.Paths) > 0 {
		paths := make([]string, len(r.Paths))
		for i, at := range r.Paths {
			paths[i] = checks.MaskText(at)
		}
		out = append(out, loc.T(i18n.ProjectReachPaths, i18n.Args{"paths": listOf(loc, paths, projectShown)}))
	}
	if r.Docker {
		out = append(out, loc.T(i18n.ProjectReachDocker))
	}
	if r.Open {
		out = append(out, loc.T(i18n.ProjectReachOpen))
	}
	return append(out, loc.T(i18n.ProjectReachNotRead))
}

func startsRow(loc i18n.Loc, app string, parts []*project.Part, full bool) ProjectRow {
	own := true
	for _, part := range parts {
		own = own && (len(part.Scripts) > 0 || len(part.Missing) > 0)
	}
	msg := i18n.ProjectCommands
	switch parts[0].Stage {
	case project.InAgent:
		if own {
			msg = i18n.ProjectCommandsOwn
		}
	case project.OnHost:
		msg = i18n.ProjectCommandsHost
	case project.InContainer:
		msg = i18n.ProjectCommandsInside
	}
	row := ProjectRow{Label: loc.T(i18n.ProjectLabelStarts), Text: loc.N(msg, len(parts), i18n.Args{"app": app})}
	for i, part := range parts {
		if i >= projectShown && !full {
			row.Rest = loc.T(i18n.ProjectMore, i18n.Args{"n": len(parts) - projectShown})
			break
		}
		item := ProjectItem{Left: projectWhen(loc, part), Right: blanksTold(loc, commandLine(part)), Notes: missingNotes(loc, part)}
		switch {
		case part.Ext.Module && part.Stage != project.InAgent:
			item.Right = checks.SpelledName(part.File)
		case part.Ext.Module && part.Of == "":
			// An app loads it when it starts.
			item.Left, item.Right = loc.T(i18n.ProjectWhen["SessionStart"]), checks.SpelledName(part.File)
		case part.Ext.Module:
			item.Left, item.Right = checks.MaskValue(part.Of), loc.T(i18n.RowHookModule)
		case part.Ext.Handler == model.HandlerHTTP && part.Ext.Remote != nil:
			item.Right = loc.T(i18n.ProjectPosts, i18n.Args{"host": checks.MaskText(part.Ext.Remote.Authority())})
		case part.Ext.Handler != "":
			item.Right = hookWhat(loc, &part.Ext)
		}
		row.Items = append(row.Items, item)
	}
	return row
}

// hookWhat words a hook that starts no program, without its events.
func hookWhat(loc i18n.Loc, ext *model.Extension) string {
	switch ext.Handler {
	case model.HandlerTool:
		return loc.T(i18n.RowHookTool, i18n.Args{"tool": checks.MaskValue(ext.HookTool), "server": checks.MaskValue(ext.HookServer)})
	case model.HandlerPrompt:
		return loc.T(i18n.RowHookPrompt)
	case model.HandlerAgent:
		return loc.T(i18n.RowHookAgent)
	}
	return loc.T(i18n.RowHookUnread)
}

func missingNotes(loc i18n.Loc, part *project.Part) []string {
	switch len(part.Missing) {
	case 0:
		return nil
	case 1:
		return []string{loc.T(i18n.ProjectMissing)}
	}
	names := make([]string, 0, len(part.Missing))
	for _, f := range part.Missing {
		names = append(names, checks.SpelledName(f))
	}
	return []string{loc.T(i18n.ProjectMissingSome, i18n.Args{"files": listOf(loc, names, projectShown)})}
}

func serversRow(loc i18n.Loc, p *check.Project, parts []*project.Part, full bool) ProjectRow {
	row := ProjectRow{Label: loc.T(i18n.ProjectLabelServers)}
	// Whose servers they are is said once any of them is not Claude Code's alone.
	others := slices.ContainsFunc(parts, func(part *project.Part) bool { return appsOf(part) != project.ClaudeCode })
	for i, part := range parts {
		if i >= projectShown && !full {
			row.Rest = loc.T(i18n.ProjectMore, i18n.Args{"n": len(parts) - projectShown})
			break
		}
		what := commandLine(part)
		if r := part.Ext.Remote; r != nil {
			what = checks.MaskText(r.Authority())
		}
		msg := i18n.ProjectServer
		if others {
			msg = i18n.ProjectServerOf
		}
		item := ProjectItem{Left: loc.T(msg, i18n.Args{"app": appsOf(part), "name": checks.MaskValue(part.Ext.Name), "what": what}), Notes: missingNotes(loc, part), File: checks.SpelledName(part.File)}
		for j := range p.Packages {
			if pkg := &p.Packages[j]; pkg.Part == part.Ext.Name {
				if note := packageNote(loc, pkg); note != "" {
					item.Notes = append(item.Notes, note)
				}
			}
		}
		row.Items = append(row.Items, item)
	}
	return row
}

// packageNote says what is known of a package a server starts, signs aside.
func packageNote(loc i18n.Loc, p *check.PartPackage) string {
	args := i18n.Args{"name": p.Name, "registry": p.Registry}
	switch {
	case p.Name != "":
	case p.Part == "" && len(p.Plugins) > 0:
		args["name"] = PluginName(p.Plugins[0])
	default:
		args["name"] = loc.T(i18n.ProjectPackageUnnamed, i18n.Args{"part": checks.MaskValue(p.Part)})
	}
	var why *i18n.Msg
	switch p.State {
	case check.PackageChecked:
		if p.Report == nil || len(p.Signs()) > 0 {
			return ""
		}
		for _, f := range p.Report.Ext.Findings {
			if f.ID == checks.KnownVulnerable {
				return loc.T(i18n.ProjectPackageVulnerable, args)
			}
		}
		if p.Report.Package != nil {
			args["version"] = p.Report.Package.Version
		}
		return loc.T(i18n.ProjectPackageOK, args)
	case check.PackageNoAnswer:
		why = i18n.ProjectWhyNoAnswer
	case check.PackageNoRelease:
		why = i18n.ProjectWhyNoRelease
	case check.PackageOtherSource:
		why = i18n.ProjectWhyOtherSource
	case check.PackageLookupsOff:
		why = i18n.ProjectWhyLookupsOff
	case check.PackagePastLimit:
		why = i18n.ProjectWhyPastLimit
	default:
		return ""
	}
	args["why"] = loc.T(why, args)
	return loc.T(i18n.ProjectPackageNotChecked, args)
}

// rulesShown is how many rules a row names.
const rulesShown = 2

func allowRow(loc i18n.Loc, a *project.Allow, full bool) ProjectRow {
	row := ProjectRow{Label: loc.T(i18n.ProjectLabelAllows)}
	named := namedRules(a)
	n := rulesShown
	if full {
		n = len(named)
	}
	rules := make([]string, len(named))
	for i, r := range named {
		// Masked before it is cut: a part of a key does not look like one.
		rules[i] = Truncate(checks.MaskText(r), 60)
	}
	mode := i18n.ProjectAllowsEdits
	if a.Mode == project.ModeNever {
		mode = i18n.ProjectAsksNone
	}
	edits := loc.T(mode, i18n.Args{"app": a.App})
	if len(rules) == 0 {
		row.Text = edits
		return row
	}
	row.Text = loc.N(i18n.ProjectAllowed, len(rules), i18n.Args{"app": a.App, "rules": listOf(loc, rules, n)})
	if a.Mode != "" {
		row.Notes = append(row.Notes, edits)
	}
	return row
}

// namedRules are the rules a row of what is allowed names: the ones that allow every command stand
// in a sign of their own.
func namedRules(a *project.Allow) []string {
	return slices.DeleteFunc(slices.Clone(a.Rules), func(r string) bool { return slices.Contains(a.Any, r) })
}

// textsRow names the texts the agent follows: the files by name, the rest by number.
func textsRow(loc i18n.Loc, p *check.Project) (ProjectRow, bool) {
	var names []string
	count := map[project.TextKind]int{}
	for _, t := range p.Texts {
		if t.Kind == project.Instructions {
			names = append(names, checks.SpelledName(t.Path))
			continue
		}
		count[t.Kind]++
	}
	if len(names) > projectShown {
		names = []string{listOf(loc, names, projectShown)}
	}
	for _, k := range []struct {
		kind project.TextKind
		msg  *i18n.Plural
	}{{project.Rule, i18n.ProjectTextRules}, {project.AgentText, i18n.ProjectTextAgents}, {project.CommandText, i18n.ProjectTextCommands}, {project.Skill, i18n.ProjectTextSkills}} {
		if n := count[k.kind]; n > 0 {
			names = append(names, loc.N(k.msg, n))
		}
	}
	if len(names) == 0 {
		return ProjectRow{}, false
	}
	msg := i18n.ProjectTexts
	for _, s := range p.Signs {
		if s.Kind == check.SignText {
			msg = i18n.ProjectTextsPlain
		}
	}
	for _, u := range p.Unread {
		if !u.Starts {
			msg = i18n.ProjectTextsPlain
		}
	}
	return ProjectRow{
		Label: loc.T(i18n.ProjectLabelTexts), Text: loc.T(msg, i18n.Args{"texts": strings.Join(names, ", ")}),
		Notes: []string{loc.T(i18n.ProjectTextsHonest)},
	}, true
}

// ShownLink is a link of a choice for the terminal: one clean line of a bounded length.
func ShownLink(link string) string { return shown(ChoiceLink(link)) }

// ChoiceLink is the link of a choice without what looks like a key in the names of its folders. The
// address of the repository and the commit stay: the link has to lead there.
func ChoiceLink(link string) string {
	repo, rest, ok := strings.Cut(link, "/tree/")
	if !ok || !strings.HasPrefix(link, "github.com/") {
		// A folder of this computer.
		return maskFolders(link)
	}
	commit, dir, ok := strings.Cut(rest, "/")
	if !ok {
		return link
	}
	return repo + "/tree/" + commit + "/" + maskFolders(dir)
}

// maskFolders masks a path as a whole and then each name in it: a blank in one name must not keep
// the others from being looked at.
func maskFolders(at string) string {
	at = checks.MaskValue(at)
	var out strings.Builder
	for at != "" {
		i := strings.IndexAny(at, `/\`)
		if i < 0 {
			out.WriteString(checks.MaskValue(at))
			break
		}
		out.WriteString(checks.MaskValue(at[:i]) + at[i:i+1])
		at = at[i+1:]
	}
	return out.String()
}
