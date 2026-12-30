package cli

import (
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/project"
)

// checkProject is a project in the JSON of a check.
type checkProject struct {
	Verdict string           `json:"verdict"`
	Signs   []projectSign    `json:"signs"`
	Starts  []projectStart   `json:"starts"`
	Servers []projectServer  `json:"servers"`
	Allows  []projectAllow   `json:"allows"`
	Plugins []projectPlugin  `json:"plugins"`
	Texts   []projectDocText `json:"texts"`
	Unread  []string         `json:"unread"`
	Choices []checkChoice    `json:"choices"`
	// Nested is how many folders deeper down have settings of their own; TooBig a project whose
	// things to install were not looked for.
	Nested   int                `json:"nested"`
	TooBig   bool               `json:"too_big"`
	Packages []checkPartPackage `json:"packages,omitempty"`
	// ServerGrants are the servers whose tools a file lets run without a question; AllServers and
	// Approved the servers Claude Code connects without a question about each.
	ServerGrants []projectGrant `json:"server_grants,omitempty"`
	AllServers   bool           `json:"all_servers,omitempty"`
	Approved     []string       `json:"approved_servers,omitempty"`
}

type projectGrant struct {
	App    string `json:"app"`
	File   string `json:"file"`
	Server string `json:"server"`
	// Tools are the ones named; none: every tool of the server.
	Tools []string `json:"tools,omitempty"`
}

type projectSign struct {
	// ID is the finding behind the sign, or the sign's own name.
	ID      string `json:"id"`
	Verdict string `json:"verdict"`
	File    string `json:"file,omitempty"`
	Text    string `json:"text"`
	Command string `json:"command,omitempty"`
	// Vendor is who the address of a redirect takes the place of, when that is another than
	// Anthropic for Claude Code.
	Vendor string `json:"vendor,omitempty"`
}

type projectStart struct {
	App string `json:"app"`
	// Also are the other apps that start the same.
	Also   []string `json:"also,omitempty"`
	File   string   `json:"file"`
	Of     string   `json:"of,omitempty"`
	Events []string `json:"events"`
	// When is set for what no agent starts: "folder-open", "worktree", "install", "container-host",
	// "container". Place is the package, the container or the workspace file it is of, System the
	// system it is for.
	When    string   `json:"when,omitempty"`
	Place   string   `json:"place,omitempty"`
	System  string   `json:"system,omitempty"`
	Command string   `json:"command,omitempty"`
	Host    string   `json:"host,omitempty"`
	Scripts []string `json:"scripts,omitempty"`
	Missing []string `json:"missing,omitempty"`
	Unread  []string `json:"unread,omitempty"`
	// Handler is the kind of a hook that runs no command ("http", "mcp_tool", "prompt", "agent");
	// Server and Tool what it calls.
	Handler string `json:"handler,omitempty"`
	Server  string `json:"server,omitempty"`
	Tool    string `json:"tool,omitempty"`
	// MayAlso are apps that would start it too and that the project has no files of.
	MayAlso []string `json:"may_also,omitempty"`
}

type projectServer struct {
	App     string   `json:"app"`
	Also    []string `json:"also,omitempty"`
	File    string   `json:"file"`
	Of      string   `json:"of,omitempty"`
	Name    string   `json:"name"`
	Command string   `json:"command,omitempty"`
	Host    string   `json:"host,omitempty"`
	Scripts []string `json:"scripts,omitempty"`
	Missing []string `json:"missing,omitempty"`
	Unread  []string `json:"unread,omitempty"`
}

type projectAllow struct {
	App   string   `json:"app"`
	File  string   `json:"file"`
	Rules []string `json:"rules"`
	Any   bool     `json:"any_command"`
	Mode  string   `json:"mode,omitempty"`
}

type projectPlugin struct {
	App  string `json:"app"`
	File string `json:"file"`
	Name string `json:"name"`
	From string `json:"from,omitempty"`
	Own  bool   `json:"own"`
	// Auto: the app installs and runs it by itself; On: the project switches it on. Package is the
	// name it was looked into by, in "packages".
	Auto    bool   `json:"auto,omitempty"`
	On      bool   `json:"on,omitempty"`
	Package string `json:"package,omitempty"`
}

type projectDocText struct {
	Kind string `json:"kind"`
	Path string `json:"path"`
}

var signNames = map[check.SignKind]string{
	check.SignRedirect: "redirect", check.SignSteering: "launch-steering", check.SignAnyCommand: "any-command",
	check.SignPartUnread: "started-file-not-read", check.SignFileUnread: "settings-not-read", check.SignListCut: "list-cut",
	check.SignPackage: "package",
}

var textNames = map[project.TextKind]string{
	project.Instructions: "instructions", project.Rule: "rule", project.AgentText: "agent", project.CommandText: "command", project.Skill: "skill",
}

// projectJSON is a project as the check found it. Commands and rules go out masked, as on screen.
func projectJSON(e *env.Env, loc i18n.Loc, p *check.Project) *checkProject {
	doc := &checkProject{
		Verdict: p.Verdict().Code(), Signs: []projectSign{}, Starts: []projectStart{}, Servers: []projectServer{}, Allows: []projectAllow{},
		Plugins: []projectPlugin{}, Texts: []projectDocText{}, Unread: []string{}, Choices: []checkChoice{}, Nested: p.Nested, TooBig: p.Big,
	}
	rows := present.ProjectSigns(loc, p)
	for i := range p.Signs {
		s := &p.Signs[i]
		id := signNames[s.Kind]
		if s.Finding != nil {
			id = s.Finding.ID
		}
		vendor := ""
		if s.Kind == check.SignRedirect {
			vendor = s.Redirect.Vendor
		}
		doc.Signs = append(doc.Signs, projectSign{ID: id, Verdict: s.Verdict.Code(), File: checks.SpelledName(s.File), Text: rows[i].Text, Command: rows[i].Command, Vendor: vendor})
	}
	for i := range p.Parts {
		part := &p.Parts[i]
		command, host := "", ""
		if l := part.Ext.Launch; l != nil {
			command = env.Redact(checks.MaskLaunch(l))
			if part.Stage != project.InAgent {
				l = &part.Written
			}
			if part.Kind != project.Server {
				command = env.Redact(checks.MaskHookLine(l.Command, l.Args))
			}
		}
		if part.Ext.Remote != nil {
			host = checks.MaskText(part.Ext.Remote.Authority())
		}
		scripts, missing, unread := spelled(part.Scripts), spelled(part.Missing), spelled(part.Unread)
		if part.Kind == project.Server {
			doc.Servers = append(doc.Servers, projectServer{App: part.App, Also: part.Also, File: checks.SpelledName(part.File), Of: checks.MaskValue(part.Of), Name: checks.MaskValue(part.Ext.Name), Command: command, Host: host, Scripts: scripts, Missing: missing, Unread: unread})
			continue
		}
		start := projectStart{App: part.App, Also: part.Also, File: checks.SpelledName(part.File), Of: checks.MaskValue(part.Of), Events: []string{}, Command: command, Host: host, Scripts: scripts, Missing: missing, Unread: unread,
			Handler: part.Ext.Handler, Server: checks.MaskValue(part.Ext.HookServer), Tool: checks.MaskValue(part.Ext.HookTool), MayAlso: part.May,
			When: startWhen(part), Place: checks.SpelledName(part.Place), System: part.System}
		for _, ev := range part.Ext.Events {
			start.Events = append(start.Events, checks.MaskText(ev.Name))
		}
		doc.Starts = append(doc.Starts, start)
	}
	for _, a := range p.Allows {
		rules := make([]string, 0, len(a.Rules))
		for _, r := range a.Rules {
			rules = append(rules, checks.MaskText(r))
		}
		doc.Allows = append(doc.Allows, projectAllow{App: a.App, File: checks.SpelledName(a.File), Rules: rules, Any: len(a.Any) > 0, Mode: a.Mode})
	}
	for _, pl := range p.Plugins {
		name := ""
		for i := range p.Packages {
			if pl.App == project.OpenCode && slices.Contains(p.Packages[i].Plugins, pl.Name) {
				name = p.Packages[i].Name
			}
		}
		doc.Plugins = append(doc.Plugins, projectPlugin{App: pl.App, File: checks.SpelledName(pl.File), Name: present.PluginName(pl.Name), From: checks.MaskText(pl.From), Own: pl.Local, Auto: pl.Auto, On: pl.On, Package: name})
	}
	for _, t := range p.Texts {
		doc.Texts = append(doc.Texts, projectDocText{Kind: textNames[t.Kind], Path: checks.SpelledName(t.Path)})
	}
	for _, u := range p.Unread {
		doc.Unread = append(doc.Unread, checks.SpelledName(u.File))
	}
	for _, c := range p.Choices {
		doc.Choices = append(doc.Choices, checkChoice{Name: checks.MaskValue(c.Name), Kind: c.Kind.Code(), Link: present.ChoiceLink(c.Link)})
	}
	doc.Packages = packagesJSON(e, p.Packages)
	for _, g := range p.Grants {
		grant := projectGrant{App: g.App, File: checks.SpelledName(g.File), Server: checks.MaskValue(g.Server)}
		for _, t := range g.Tools {
			grant.Tools = append(grant.Tools, checks.MaskValue(t))
		}
		doc.ServerGrants = append(doc.ServerGrants, grant)
	}
	for _, name := range p.Unasked() {
		doc.Approved = append(doc.Approved, checks.MaskValue(name))
	}
	doc.AllServers = p.AllServers && len(doc.Approved) > 0
	return doc
}

// startWhen is what starts a part that no agent does.
func startWhen(part *project.Part) string {
	if part.Stage == project.OnOpen && len(part.Ext.Events) > 0 && part.Ext.Events[0].Name == "worktreeCreated" {
		return "worktree"
	}
	return map[project.Stage]string{project.OnOpen: "folder-open", project.OnInstall: "install", project.OnHost: "container-host", project.InContainer: "container"}[part.Stage]
}

func spelled(paths []string) []string {
	var out []string
	for _, p := range paths {
		out = append(out, checks.SpelledName(p))
	}
	return out
}

// projectText prints the check of a project.
func projectText(inv *invocation, r *check.Report) {
	loc := inv.loc
	out := newTextOut(inv)
	// There is nothing to open here: the whole list at once.
	view := present.Project(loc, r, true)
	out.para("", "", loc.T(i18n.CheckHeader, i18n.Args{"address": r.Address}))
	inv.println()
	v := r.Project.Verdict()
	mark := present.Mark(v, false)
	out.para(out.paint(v, mark)+" ", strings.Repeat(" ", present.Width(mark)+1), view.Head)
	width := 0
	for _, row := range append(append([]present.ProjectRow{}, view.Signs...), view.Facts...) {
		width = max(width, present.Width(row.Label))
	}
	if len(view.Signs) > 0 {
		inv.println()
		projectRows(out, view.Signs, width)
	}
	if view.What != "" {
		inv.println()
		out.para("", "", view.What)
		projectRows(out, view.Facts, width)
	}
	if len(view.Notes) > 0 {
		inv.println()
		for _, n := range view.Notes {
			out.para("", "", n)
		}
	}
	if view.Choices != "" {
		inv.println()
		out.para("", "", view.Choices)
		for _, c := range r.Project.Choices {
			out.para("  ", "    ", loc.T(i18n.CheckSeveralChoice, i18n.Args{"link": present.ShownLink(c.Link)}))
		}
	}
}

// besideText prints what the repository around a checked thing does to an app it is opened in.
func besideText(inv *invocation, r *check.Report) {
	out := newTextOut(inv)
	title, rows := present.ProjectBeside(inv.loc, r.Project)
	width := 0
	for _, row := range rows {
		width = max(width, present.Width(row.Label))
	}
	inv.println()
	out.para("", "", title)
	projectRows(out, rows, width)
}

// projectRows prints rows: a mark for a sign, the label, the text, and what is listed under it.
func projectRows(out textOut, rows []present.ProjectRow, width int) {
	for _, row := range rows {
		first := "  "
		if row.Verdict != model.VerdictNone {
			first = "  " + out.paint(row.Verdict, present.CheckMark(row.Verdict, false)) + " "
		}
		indent := "  "
		if row.Verdict != model.VerdictNone {
			indent = "    "
		}
		if width > 0 {
			first += present.Pad(row.Label, width) + "   "
			indent += strings.Repeat(" ", width+3)
		}
		if row.Text != "" {
			out.para(first, indent, row.Text)
			first = indent
		}
		if row.Command != "" {
			line := row.Command
			if row.File != "" {
				line += "   (" + row.File + ")"
			}
			out.para(indent+"  ", indent+"  ", line)
		}
		left := 0
		for _, it := range row.Items {
			if it.Right != "" {
				left = max(left, present.Width(it.Left))
			}
		}
		for _, it := range row.Items {
			in := indent
			if row.Text != "" {
				in += "  "
				first = in
			}
			if it.Right == "" {
				out.para(first, in+"  ", it.Left)
			} else {
				out.para(first+present.Pad(it.Left, left)+"   ", in+"  ", it.Right)
			}
			first = indent
			for _, n := range it.Notes {
				out.para(in+"  ", in+"  ", n)
			}
		}
		if row.Rest != "" {
			out.para(indent, indent, row.Rest)
		}
		for _, n := range row.Notes {
			out.para(indent, indent, n)
		}
	}
}
