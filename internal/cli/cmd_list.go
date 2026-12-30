package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/sanitize"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// Column limits of the plain list. Names longer than the column are cut with "…".
const (
	listNameMax = 32
	listTextMax = 72
	listGap     = "   "
)

// printable makes user-typed text safe to echo back.
func printable(s string) string { return sanitize.Line(s) }

// scan finds what is on this computer and judges it: the one entry of the list, of JSON and of
// the interface, so the three cannot disagree on a verdict. Only the interface remembers what it
// saw (remember): the plain list and JSON change nothing on the computer, state included.
//
// lookups runs the lookups of what is installed before judging (the plain list, with the user's
// yes); the interface runs them itself, after the scan is on screen. The answers are nil without.
//
// slow is called once when the lookups take long (the plain list says it is waiting); may be nil.
func scan(e *env.Env, remember, lookups bool, progress func(clients.AppResult), slow func()) (inventory.Inventory, *verdict.Session, *check.Lookups) {
	return scanAgain(e, &inventory.Memory{}, remember, lookups, progress, slow)
}

// scanAgain is scan for a launch that scans more than once: a folder that is the same as in the scan
// before is not searched again (inventory.Memory).
func scanAgain(e *env.Env, memory *inventory.Memory, remember, lookups bool, progress func(clients.AppResult), slow func()) (inventory.Inventory, *verdict.Session, *check.Lookups) {
	found := memory.Load(e, progress)
	var l *check.Lookups
	if lookups {
		l = lookupScan(e, found.Apps, slow)
	}
	session := verdict.Peek(e)
	if remember {
		session = verdict.Open(e)
	}
	session.Judge(found.Apps)
	return found, session, l
}

func runList(inv *invocation) int {
	found, session, lookups := scan(inv.env, false, lookupsOn(inv.settings), nil, func() {
		inv.errorln(inv.loc.T(i18n.ListLookupsWaiting, i18n.Args{"seconds": fmt.Sprint(int(lookupsTimeout / time.Second))}))
	})
	if inv.json {
		return listJSON(inv, found, lookups)
	}
	loc := inv.loc
	apps := found.Present()
	if len(apps) == 0 {
		listSystemNote(inv)
		inv.println(loc.T(i18n.ListNoApps))
		inv.println(loc.T(i18n.ListLookedFor, i18n.Args{"apps": strings.Join(clients.Names(), ", ")}))
		inv.println(loc.T(i18n.ListRunDoctor))
		return ExitOK
	}
	// A plugin counts once, as in the interface, and so does a thing two apps load.
	total := verdict.Things(apps)
	inv.println(loc.T(i18n.ListHeader, i18n.Args{
		"extensions": present.ExtensionCount(loc, total, present.ListPart(apps)),
		"apps":       present.Apps(loc, len(apps)),
	}))
	listSystemNote(inv)
	listVerdict(inv, apps, lookups != nil && lookups.Missing > 0, session.First())
	if lookups != nil && lookups.Missing > 0 {
		inv.println(loc.N(i18n.ListLookupsMissing, lookups.Missing))
	}
	online := present.OnlineNone
	switch {
	case lookupsOn(inv.settings):
		online = present.OnlineOn
	case lookupsReady:
		online = present.OnlineOff
	}
	for _, line := range present.NotAskedLines(loc, apps, online, i18n.LookupsOffWhereCLI) {
		inv.println(line)
	}
	for i := range apps {
		app := &apps[i]
		inv.println()
		header := i18n.Args{"app": app.Spec.Name, "extensions": present.AppCount(loc, app)}
		if text, v, ok := present.AppVerdict(loc, app); ok {
			header["verdict"] = present.Mark(v, false) + " " + text
			inv.println(loc.T(i18n.ListAppVerdict, header))
		} else {
			inv.println(loc.T(i18n.ListAppHeader, header))
		}
		if line := present.AppNoProgram(loc, app); line != "" {
			inv.println("  ", line)
		}
		for _, p := range app.Problems {
			inv.println("  ", present.ProblemLine(loc, app.Spec.Name, p))
			inv.println("  ", inv.env.ShowPath(p.File))
		}
		if !app.Spec.Writable {
			inv.println("  ", loc.T(i18n.ListReadOnlyApp, i18n.Args{"app": app.Spec.Name}))
		}
		if text := present.ClaudeHooksToo(loc, inv.env, apps, app); text != "" {
			inv.println("  ", text)
		}
		if len(app.Extensions) == 0 {
			if len(app.Problems) == 0 {
				inv.println("  ", loc.T(i18n.ListAppEmpty, i18n.Args{"app": app.Spec.Name}))
			}
			continue
		}
		listRows(inv, app)
	}
	return ExitOK
}

// listVerdict prints the verdict of the whole computer and the things behind it, before any
// app: what is bad, what is worth a look, each with its reason and where it is. incomplete: the
// lookups lacked some answers, so the line never says nothing bad was found. first: nothing was
// remembered before (verdict.Session.First).
func listVerdict(inv *invocation, apps []clients.AppResult, incomplete, first bool) {
	loc := inv.loc
	sum := verdict.Machine(apps)
	sum.Incomplete, sum.First = incomplete, first
	inv.println()
	inv.println(present.Mark(sum.Verdict, false), " ", present.HomeLine(loc, sum))
	if last := present.HomeLast(loc, sum, inv.env.Now()); last != "" && sum.Verdict == model.VerdictOK && !incomplete {
		inv.println("  ", last)
	}
	items := verdict.Items(apps)
	for _, it := range items {
		inv.println()
		if it.Problem != nil {
			app := &apps[it.ProblemApp]
			inv.println("  ", present.Mark(it.Verdict, false), " ", loc.T(i18n.ListItemHead, i18n.Args{"name": app.Spec.Name, "short": present.ProblemShort(loc, *it.Problem)}))
			inv.println("    ", inv.env.ShowPath(it.Problem.File))
			continue
		}
		app, ext := &apps[it.Refs[0].App], &apps[it.Refs[0].App].Extensions[it.Refs[0].Ext]
		names := make([]string, 0, len(it.Refs))
		for _, r := range it.Refs {
			names = append(names, apps[r.App].Spec.Name)
		}
		head := present.Truncate(present.ItemName(app, ext), listNameMax)
		var short string
		var lines []string
		switch {
		case len(it.Reasons) > 0:
			reason := present.Reason(loc, it.Reasons[0], app.Spec.Name, inv.env.Now())
			short, lines = reason.Short, reason.Under()
		case !it.Checked.IsZero():
			short = loc.T(i18n.ShortCheckedNew)
		}
		if !it.Checked.IsZero() {
			// Checked before it was installed: said in the launch that found it, no question.
			lines = append(lines, present.CheckedLine(loc, it.Checked, inv.env.Now()))
		}
		if short != "" {
			head = loc.T(i18n.ListItemHead, i18n.Args{"name": head, "short": short})
			inv.println("  ", present.Mark(it.Verdict, false), " ", head)
			inv.println("    ", loc.T(i18n.ListItemWhere, i18n.Args{"kind": present.Kind(loc, ext.Kind), "apps": strings.Join(names, ", ")}))
			for _, l := range lines {
				inv.println("    ", l)
			}
		} else {
			inv.println("  ", present.Mark(it.Verdict, false), " ", head)
		}
		if it.Kept {
			inv.println("    ", loc.T(i18n.VerdictKept))
		}
	}
	// The ordinary updates stand between what to look at and the rest: told, not asked about.
	updated := present.HomeUpdated(loc, sum)
	if updated != "" {
		if len(items) > 0 {
			inv.println()
		}
		inv.println(present.UpdateMark(false), " ", updated)
	}
	if rest := present.HomeRest(loc, sum); rest != "" {
		if updated == "" {
			inv.println()
		}
		inv.println(present.Mark(model.VerdictOK, false), " ", rest)
	}
	if line := present.OffBadLine(loc, apps); line != "" {
		inv.println(line)
	}
}

// systemNote is the line for the two systems where an app may live out of sight: WSL
// (the Windows side is read through /mnt/c) and Windows (WSL distros are not read). nil
// elsewhere. The interface shows only the first: its help names the second.
func systemNote(e *env.Env) *i18n.Msg {
	switch {
	case e.IsWSL():
		return i18n.ListNoteWSL
	case e.OS == "windows":
		return i18n.ListNoteWindows
	}
	return nil
}

func listSystemNote(inv *invocation) {
	if note := systemNote(inv.env); note != nil {
		inv.println(inv.loc.T(note))
	}
}

// listRows prints the rows of one app in aligned columns: the verdict mark, name, kind, what the
// thing is or why it is not fine, and what else applies (other apps, a state that is not "on",
// the user's answer). Access levels are not part of a row. The parts of a plugin stand
// under it, moved in by two spaces.
func listRows(inv *invocation, app *clients.AppResult) {
	loc := inv.loc
	type row struct {
		mark, name, kind, text, tail string
		// fact: a sentence told whole, which no column is sized for.
		fact bool
	}
	order, nested := present.Rows(app)
	rows := make([]row, 0, len(order))
	var nameW, kindW, textW int
	for k, i := range order {
		ext := &app.Extensions[i]
		r := row{
			mark: " ",
			name: present.Truncate(present.Name(loc, ext), listNameMax),
			kind: present.Kind(loc, ext.Kind),
			text: present.Truncate(present.RowText(loc, inv.env, app, ext), listTextMax),
			tail: present.RowTail(loc, inv.env, ext),
		}
		switch {
		case ext.Kind == model.KindSetting:
			r.mark = present.CheckMark(model.VerdictNone, false)
			r.text, r.fact = present.RowText(loc, inv.env, app, ext), true
		case ext.Judgement.Verdict > model.VerdictOK:
			r.mark = present.Mark(ext.Judgement.Verdict, false)
		case ext.Judgement.Updated():
			r.mark = present.UpdateMark(false)
		}
		if nested[k] {
			r.name = listNest + r.name
		}
		nameW = max(nameW, present.Width(r.name))
		kindW = max(kindW, present.Width(r.kind))
		if !r.fact {
			textW = max(textW, present.Width(r.text))
		}
		rows = append(rows, r)
	}
	for _, r := range rows {
		text := r.text
		if !r.fact {
			text = present.Pad(text, textW)
		}
		line := "  " + r.mark + " " + present.Pad(r.name, nameW) + listGap + present.Pad(r.kind, kindW) + listGap + text
		if r.tail != "" {
			line += listGap + r.tail
		}
		inv.println(strings.TrimRight(line, " "))
	}
}

// listNest moves the parts of a plugin in under it.
const listNest = "  "

// The JSON form of the list. Field names and codes are a public contract: "schema" grows when
// they change. No secret value is ever part of it; keys are given by name only.
type listDoc struct {
	Schema int `json:"schema"`
	// Verdict is "ok", "worth-a-look" or "bad" for the whole computer; the counts say how many
	// things are behind it (one thing in two apps counts once).
	Verdict    string `json:"verdict"`
	Bad        int    `json:"bad"`
	WorthALook int    `json:"worth_a_look"`
	BadKept    int    `json:"bad_kept"`
	// Updated counts the things with an ordinary update nobody answered yet: their files or
	// version changed, nothing else did, and nothing bad or worth a look is open in them. They
	// are "ok" and not among worth_a_look (schema 2; schema 1 counted them there).
	Updated int `json:"updated"`
	// Lookups is "off" (not asked: no yes, or a build without them), "done", or "incomplete"
	// (some package lacks a fact: no connection, a service that did not answer).
	Lookups string    `json:"lookups"`
	Apps    []listApp `json:"apps"`
}

// lookupsCode is the JSON state of the lookups of a scan.
func lookupsCode(l *check.Lookups) string {
	switch {
	case l == nil:
		return "off"
	case l.Missing > 0:
		return "incomplete"
	}
	return "done"
}

// listReason is one reason behind a verdict: a finding by its ID, "new" or "changed".
type listReason struct {
	ID      string `json:"id"`
	Verdict string `json:"verdict"`
	// Extension is the ID of the part of a plugin the reason is about, when it is not the
	// extension itself.
	Extension string   `json:"extension,omitempty"`
	Changed   []string `json:"changed,omitempty"`
	// Files names the changed files when the memory can tell.
	Files *listFiles `json:"files,omitempty"`
	Since string     `json:"since,omitempty"`
}

// listUpdate is an update of an extension since it was last accepted: only "files" and
// "version" can be in Changed. Told beside the verdict, never a reason of it.
type listUpdate struct {
	Changed []string `json:"changed"`
	// Files names the changed files when the memory can tell.
	Files *listFiles `json:"files,omitempty"`
}

// listFiles is what changed among the files of an extension: paths inside its folder; a removed
// file is only counted.
type listFiles struct {
	Changed []string `json:"changed"`
	Added   []string `json:"added"`
	Removed int      `json:"removed"`
}

type listEvent struct {
	Event   string `json:"event"`
	Matcher string `json:"matcher,omitempty"`
}

type listApp struct {
	ID         string        `json:"id"`
	Name       string        `json:"name"`
	Writable   bool          `json:"writable"`
	Verdict    string        `json:"verdict"`
	Reasons    []listReason  `json:"reasons"`
	Problems   []listProblem `json:"problems,omitempty"`
	Extensions []listExt     `json:"extensions"`
}

type listProblem struct {
	File string `json:"file"`
	Line int    `json:"line,omitempty"`
}

type listExt struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	State   string `json:"state"`
	Scope   string `json:"scope"`
	Project string `json:"project,omitempty"`
	File    string `json:"file"`
	// Parent is the ID of the plugin this extension is a part of.
	Parent string `json:"parent,omitempty"`
	// AlsoIn holds the IDs of the other apps that load this extension from the same file.
	AlsoIn []string `json:"also_in,omitempty"`
	// Copies holds the other folders of the same app with a skill of this name.
	Copies []string `json:"copies,omitempty"`
	// AutoApprove is true when the app runs the tools of this extension without asking.
	AutoApprove bool                `json:"auto_approve,omitempty"`
	Access      map[string]listLine `json:"access"`
	// Outcome is "nothing-found", "worth-a-look" or "bad"; Findings are what the checks found.
	Outcome  string        `json:"outcome"`
	Findings []listFinding `json:"findings"`
	// Verdict is "ok", "worth-a-look" or "bad"; Reasons are what is behind it and not answered
	// by the user. Answered is when the user last said "this is mine"; Kept marks something bad
	// the user chose to keep (the verdict stays "bad").
	Verdict string       `json:"verdict"`
	Reasons []listReason `json:"reasons"`
	// Updated is set when only the files or the version changed since the extension was last
	// accepted. With the verdict "ok" it is an ordinary update; with another verdict the
	// findings in reasons decide, and the update is told beside them.
	Updated  *listUpdate `json:"updated,omitempty"`
	Answered string      `json:"answered,omitempty"`
	Kept     bool        `json:"kept,omitempty"`
	// CheckedBeforeInstall is when the thing was checked with purrmit before it was installed,
	// in the launch that first found it only.
	CheckedBeforeInstall string `json:"checked_before_install,omitempty"`
	// Events are the moments a hook is started at.
	Events []listEvent `json:"events,omitempty"`
	// Handler is what a hook does: "command", "module" (a plugin's hooks module), "http",
	// "mcp_tool", "prompt", "agent" or "unread"; a tool hook names its server
	// and tool.
	Handler string `json:"handler,omitempty"`
	// Title is a skill's own name from its SKILL.md when it differs from name, its folder's.
	Title  string `json:"title,omitempty"`
	Server string `json:"server,omitempty"`
	Tool   string `json:"tool,omitempty"`
	// Unread are the entries of the extension's own files that were not read, or not read in
	// full, with why; any of them makes what its files say incomplete.
	Unread []listUnread `json:"unread,omitempty"`
	// Starts is what Claude Code runs by itself from a skill, or from the commands of a plugin.
	Starts *listStarts `json:"starts,omitempty"`
}

type listStarts struct {
	// Commands run as the text is loaded, Hooks from then on until the conversation ends.
	Commands []listStart     `json:"commands,omitempty"`
	Hooks    []listStartHook `json:"hooks,omitempty"`
	// Allowed are the rules that let the agent run commands without a question meanwhile.
	Allowed []string `json:"allowed,omitempty"`
}

type listStart struct {
	File    string `json:"file"`
	Command string `json:"command"`
}

type listStartHook struct {
	Name   string      `json:"name"`
	Events []listEvent `json:"events"`
}

type listFinding struct {
	ID       string            `json:"id"`
	Outcome  string            `json:"outcome"`
	Evidence string            `json:"evidence,omitempty"`
	Params   map[string]string `json:"params,omitempty"`
}

type listLine struct {
	Level  string   `json:"level"`
	Source string   `json:"source,omitempty"`
	Keys   []string `json:"keys,omitempty"`
	Host   string   `json:"host,omitempty"`
	// Folders, Hosts, Accounts and Scripts are the names behind the level, when there are any.
	Folders  []string `json:"folders,omitempty"`
	Hosts    []string `json:"hosts,omitempty"`
	Accounts []string `json:"accounts,omitempty"`
	Scripts  []string `json:"scripts,omitempty"`
}

func listJSON(inv *invocation, found inventory.Inventory, lookups *check.Lookups) int {
	apps := found.Present()
	sum := verdict.Machine(apps)
	doc := listDoc{Schema: 2, Verdict: sum.Verdict.Code(), Bad: sum.Bad, WorthALook: sum.Look, BadKept: sum.Kept, Updated: sum.Updated,
		Lookups: lookupsCode(lookups), Apps: []listApp{}}
	for n := range apps {
		app := apps[n]
		a := listApp{ID: string(app.Spec.ID), Name: app.Spec.Name, Writable: app.Spec.Writable, Extensions: []listExt{},
			Verdict: verdict.App(&apps[n]).Verdict.Code(), Reasons: []listReason{}}
		for _, p := range app.Problems {
			a.Reasons = append(a.Reasons, listReason{ID: p.Code(), Verdict: model.VerdictLook.Code()})
		}
		for _, p := range app.Problems {
			a.Problems = append(a.Problems, listProblem{File: inv.env.ShowPath(p.File), Line: p.Line})
		}
		for i := range app.Extensions {
			a.Extensions = append(a.Extensions, extJSON(inv.env, &app.Extensions[i]))
		}
		doc.Apps = append(doc.Apps, a)
	}
	out, err := encodeJSON(doc)
	if err != nil {
		inv.errorln(err.Error())
		return ExitError
	}
	inv.println(string(out))
	return ExitOK
}

func startsJSON(s *model.Starts) *listStarts {
	if s.Empty() {
		return nil
	}
	out := &listStarts{}
	for _, c := range s.Commands {
		out.Commands = append(out.Commands, listStart{File: checks.SpelledName(c.File), Command: env.Redact(checks.MaskHookLine(c.Command, nil))})
	}
	for i := range s.Hooks {
		h := listStartHook{Name: checks.MaskValue(s.Hooks[i].Name), Events: []listEvent{}}
		for _, ev := range s.Hooks[i].Events {
			h.Events = append(h.Events, listEvent{Event: ev.Name, Matcher: ev.Matcher})
		}
		out.Hooks = append(out.Hooks, h)
	}
	for _, rule := range s.Allowed {
		out.Allowed = append(out.Allowed, checks.MaskText(rule))
	}
	return out
}

// extJSON is the JSON record of one extension: the same for `list --json` and `check --json`.
func extJSON(ev *env.Env, ext *model.Extension) listExt {
	e := listExt{
		ID: env.ShowID(ext.ID), Name: ext.Name, Title: ext.Title, Kind: ext.Kind.Code(), State: ext.State.Code(),
		Scope: ext.Scope.Code(), Project: ev.ShowPath(ext.Project),
		File: ev.ShowPath(ext.File), Parent: env.ShowID(ext.Parent), Access: map[string]listLine{},
		Outcome: model.OutcomeOf(ext.Findings).Code(), Findings: []listFinding{},
	}
	for _, id := range ext.AlsoIn {
		e.AlsoIn = append(e.AlsoIn, string(id))
	}
	e.Copies = redactAll(ext.Copies)
	e.AutoApprove = ext.AutoApprove
	for _, f := range ext.Findings {
		e.Findings = append(e.Findings, listFinding{ID: f.ID, Outcome: f.Outcome.Code(), Evidence: f.Evidence, Params: f.Params})
	}
	for _, line := range model.Lines {
		al := ext.Access[line]
		l := listLine{Level: al.Level.Code(), Source: al.Source.Code()}
		// Every value comes from a user's file: the masker's display value, as on screen.
		values := make([]string, len(al.Detail.Values))
		for i, v := range al.Detail.Values {
			values[i] = checks.MaskValue(v)
		}
		switch al.Detail.Kind {
		case model.DetailKeys:
			l.Keys = values
		case model.DetailHost:
			if len(values) > 0 {
				l.Host = values[0]
			}
		case model.DetailRoot, model.DetailFolders:
			l.Folders = values
		case model.DetailHome:
			l.Folders = []string{"~"}
		case model.DetailHosts:
			l.Hosts = values
		case model.DetailAccounts:
			l.Accounts = values
		case model.DetailScripts:
			l.Scripts = values
		}
		e.Access[line.Code()] = l
	}
	j := ext.Judgement
	e.Verdict, e.Kept, e.Reasons = j.Verdict.Code(), j.Kept, []listReason{}
	if !j.Answered.IsZero() {
		e.Answered = j.Answered.UTC().Format(time.RFC3339)
	}
	if !j.Checked.IsZero() {
		e.CheckedBeforeInstall = j.Checked.UTC().Format(time.RFC3339)
	}
	if u := j.Update; u != nil && !j.Off {
		e.Updated = &listUpdate{Changed: u.Changed}
		if fc := u.Files; fc != nil {
			e.Updated.Files = &listFiles{Changed: nonNil(fc.Changed), Added: nonNil(fc.Added), Removed: fc.Removed}
		}
	}
	for _, r := range j.Reasons {
		lr := listReason{ID: r.ID, Verdict: r.Verdict.Code(), Changed: r.Changed}
		if fc := r.Files; fc != nil {
			lr.Files = &listFiles{Changed: nonNil(fc.Changed), Added: nonNil(fc.Added), Removed: fc.Removed}
		}
		if r.ExtID != ext.ID {
			// The same redacted form as "id" and "parent": a synced plugin's part carries the
			// account identifiers in its ID.
			lr.Extension = env.ShowID(r.ExtID)
		}
		if !r.Since.IsZero() {
			lr.Since = r.Since.UTC().Format(time.RFC3339)
		}
		e.Reasons = append(e.Reasons, lr)
	}
	for _, ev := range ext.Events {
		e.Events = append(e.Events, listEvent{Event: ev.Name, Matcher: ev.Matcher})
	}
	e.Starts = startsJSON(ext.Starts)
	e.Handler, e.Server, e.Tool = ext.Handler, ext.HookServer, ext.HookTool
	if ext.Kind == model.KindHook && e.Handler == "" {
		// Every hook names its handler, a command one too; a plugin's hooks
		// module is code the app loads, not a command it starts.
		e.Handler = "command"
		if ext.Module {
			e.Handler = "module"
		}
	}
	if ext.Bundle != nil {
		e.Unread = unreadJSON(ext.Bundle.Unread)
	}
	return e
}

// nonNil keeps an empty list a list in JSON, not null.
func nonNil(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

// redactAll is env.Redact over a list (the folders of other copies).
func redactAll(in []string) []string {
	if len(in) == 0 {
		return in
	}
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = env.Redact(s)
	}
	return out
}
