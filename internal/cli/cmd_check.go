package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/fetch"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// Exit codes of `purrmit check`: the verdict, or ExitError when the check could not
// run.
const (
	ExitCheckLook = 1
	ExitCheckBad  = 2
)

// exitSeveral stands for a project that offers things to install which were not checked: it leaves
// with ExitError, so that no script takes the result for a check of them, and says so in words.
const exitSeveral = -1

// outcomeLine closes the plain output of `purrmit check`: the outcome and
// the exit code in words an agent reads, because the agent's shell tool may not show the code
// itself. Fixed in every language, like the keys of the JSON; on the stream of
// the message it closes, so it stays last when the two streams are shown together.
func outcomeLine(code int) string {
	if code == exitSeveral {
		return fmt.Sprintf("purrmit: outcome=several exit=%d", ExitError)
	}
	word := map[int]string{ExitOK: "nothing-bad", ExitCheckLook: "worth-a-look", ExitCheckBad: "bad"}[code]
	if word == "" {
		word, code = "failed", ExitError
	}
	return fmt.Sprintf("purrmit: outcome=%s exit=%d", word, code)
}

// checkDoc is the JSON of a finished check, schema 1.
type checkDoc struct {
	Schema  int    `json:"schema"`
	Address string `json:"address"`
	// Via is "skills.sh" or "npx-skills" when the link came from there, GitHub then the pinned
	// address the files came from.
	Via       string     `json:"via,omitempty"`
	GitHub    string     `json:"github,omitempty"`
	Verdict   string     `json:"verdict"`
	FilesRead int        `json:"files_read"`
	Truncated bool       `json:"truncated"`
	Facts     checkFacts `json:"facts"`
	// Package is set for an npm or PyPI package.
	Package *checkPackage `json:"package,omitempty"`
	// Server is set for a server found in a repository or a folder; Local for a folder on this
	// computer.
	Server *checkServer `json:"server,omitempty"`
	Local  bool         `json:"local,omitempty"`
	// Plugin is set for a plugin; Parts are its skills, hooks and servers, each in the shape of
	// an extension of `list --json`.
	Plugin *checkPlugin `json:"plugin,omitempty"`
	Parts  []listExt    `json:"parts,omitempty"`
	// Packages are the npm and PyPI packages the parts of a plugin start.
	Packages  []checkPartPackage `json:"packages,omitempty"`
	Missing   []checkMissing     `json:"missing"`
	Extension listExt            `json:"extension"`
	CheckedAt string             `json:"checked_at"`
	Keys      []checkKey         `json:"keys,omitempty"`
	// Unread are the entries of what was checked that were not read, or not read in full (all
	// of a plugin's); any of them makes the result incomplete, as truncated does.
	Unread []listUnread `json:"unread,omitempty"`
	// Project is what the repository or the folder does to an app it is opened in. The kind of the
	// document is "project" when that is the whole result.
	Kind    string        `json:"kind,omitempty"`
	Project *checkProject `json:"project,omitempty"`
}

type checkKey struct {
	Name     string `json:"name"`
	Secret   bool   `json:"secret"`
	Required bool   `json:"required"`
}

type checkFacts struct {
	// Publisher is null when it was not obtained (Missing says why).
	Publisher *checkPublisher `json:"publisher"`
	Commit    string          `json:"commit,omitempty"`
	Lists     string          `json:"lists"`
}

type checkPublisher struct {
	Owner             string `json:"owner"`
	OwnerType         string `json:"owner_type,omitempty"`
	RepositoryCreated string `json:"repository_created,omitempty"`
	Archived          bool   `json:"archived"`
	// The fields of a package: when it was made, its downloads of the last week, the CI that
	// published the version through trusted publishing.
	PackageCreated  string `json:"package_created,omitempty"`
	WeeklyDownloads *int64 `json:"weekly_downloads,omitempty"`
	CI              string `json:"ci,omitempty"`
}

type checkPackage struct {
	Registry           string        `json:"registry"`
	Name               string        `json:"name"`
	Version            string        `json:"version,omitempty"`
	Published          string        `json:"published,omitempty"`
	LooksLikeMCPServer bool          `json:"looks_like_mcp_server"`
	Removed            *checkRemoved `json:"removed,omitempty"`
}

type checkServer struct {
	Manifest string `json:"manifest"`
	Registry string `json:"registry,omitempty"`
	Package  string `json:"package,omitempty"`
	// Launch is "package" when the check reached what an app would start, else why not.
	Launch    string `json:"launch"`
	OtherRepo string `json:"other_repository,omitempty"`
}

type checkPlugin struct {
	App          string `json:"app"`
	AlsoApp      string `json:"also_app,omitempty"`
	Marketplace  string `json:"marketplace,omitempty"`
	Entry        string `json:"entry,omitempty"`
	PartsNotRead bool   `json:"parts_not_read,omitempty"`
}

// checkPartPackage is a package a plugin starts. State is "checked", else why it was not.
type checkPartPackage struct {
	Registry string `json:"registry"`
	// Name is "" when the launch names an address, a path or a repository instead of a package.
	Name      string   `json:"name"`
	Part      string   `json:"part"`
	State     string   `json:"state"`
	Version   string   `json:"version,omitempty"`
	Verdict   string   `json:"verdict"`
	Lists     string   `json:"lists,omitempty"`
	FilesRead int      `json:"files_read,omitempty"`
	Extension *listExt `json:"extension,omitempty"`
}

type checkRemoved struct {
	Placeholder bool   `json:"placeholder"`
	Unpublished string `json:"unpublished,omitempty"`
}

type checkMissing struct {
	Fact    string `json:"fact"`
	Why     string `json:"why"`
	Service string `json:"service"`
	Reset   string `json:"reset,omitempty"`
}

// checkFailureDoc is the JSON of a check that could not run.
type checkFailureDoc struct {
	Schema  int           `json:"schema"`
	State   string        `json:"state"`
	Message string        `json:"message"`
	Choices []checkChoice `json:"choices,omitempty"`
	// Registry is "npm" or "PyPI" for a package link; Placeholder is set when npm put its
	// placeholder for a malicious package in place of the package.
	Registry    string `json:"registry,omitempty"`
	Placeholder bool   `json:"placeholder,omitempty"`
	// Local is the folder of a check of a folder on this computer.
	Local string `json:"local,omitempty"`
}

type checkChoice struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	Link string `json:"link"`
}

func runCheck(inv *invocation) int {
	loc := inv.loc
	text := strings.TrimSpace(strings.Join(inv.args, " "))
	if text == "" {
		msg := loc.T(i18n.CheckNeedsLink)
		inv.errorln(msg)
		if !inv.json {
			inv.errorln(outcomeLine(ExitError))
			return ExitError
		}
		// A check that cannot run gives the same document with --json as any other that could not.
		if out, err := encodeJSON(checkFailureDoc{Schema: 1, State: check.StateNotALink.Code(), Message: msg}); err == nil {
			inv.println(string(out))
		}
		return ExitError
	}
	report, err := check.Run(context.Background(), inv.env, text, check.Options{
		Lookups: inv.settings.Lookups == store.LookupsYes,
		Version: Version,
	})
	if err != nil {
		return checkFailed(inv, err)
	}
	// What was checked is remembered. A memory that cannot be written does not undo
	// the check: the report stands.
	_ = check.Remember(inv.env, report)

	code := ExitOK
	switch report.Outcome() {
	case model.VerdictBad:
		code = ExitCheckBad
	case model.VerdictLook:
		code = ExitCheckLook
	}
	if report.Several() {
		code = exitSeveral
	}
	switch {
	case inv.json:
		if !checkJSON(inv, report) {
			return ExitError
		}
	case report.Ext.Kind == model.KindProject:
		projectText(inv, report)
	default:
		checkText(inv, report)
		if report.Project != nil {
			besideText(inv, report)
		}
	}
	if !inv.json {
		inv.println()
		inv.println(outcomeLine(code))
	}
	if code == exitSeveral {
		return ExitError
	}
	return code
}

// checkFailed prints the state of a check that could not run on stderr (and as JSON on stdout
// with --json) and returns ExitError.
func checkFailed(inv *invocation, err error) int {
	var f *check.Failure
	if !errors.As(err, &f) {
		f = &check.Failure{State: check.StateBroken, Err: err}
	}
	lines := present.CheckFailure(inv.loc, f, inv.env.Now())
	for _, l := range lines {
		inv.errorln(l)
	}
	if !inv.json {
		inv.errorln(outcomeLine(ExitError))
	}
	if inv.json {
		doc := checkFailureDoc{Schema: 1, State: f.State.Code(), Message: lines[0], Registry: f.Registry, Placeholder: f.Placeholder, Local: f.Local}
		for _, c := range f.Choices {
			doc.Choices = append(doc.Choices, checkChoice{Name: c.Name, Kind: c.Kind.Code(), Link: c.Link})
		}
		if out, err := encodeJSON(doc); err == nil {
			inv.println(string(out))
		}
	}
	return ExitError
}

// checkText prints a finished check, without the choices. In a
// terminal its lines wrap at the window's width and the marks are coloured; into a
// pipe the text is the same, unwrapped and plain.
func checkText(inv *invocation, r *check.Report) {
	loc, now := inv.loc, inv.env.Now()
	out := newTextOut(inv)
	out.para("", "", loc.T(i18n.CheckHeader, i18n.Args{"address": r.Address}))
	if from := present.CheckFrom(loc, r); from != "" {
		out.para("", "", from)
	}
	inv.println()
	v := r.Verdict()
	mark := present.Mark(v, false)
	out.para(out.paint(v, mark)+" ", strings.Repeat(" ", present.Width(mark)+1), present.CheckVerdict(loc, r))
	inv.println()
	rows := present.CheckRows(loc, r, now)
	width := 0
	for _, row := range rows {
		width = max(width, present.Width(row.Label))
	}
	indent := strings.Repeat(" ", 2+2+width+3)
	for _, row := range rows {
		for i, line := range row.Lines {
			if i == 0 {
				out.para("  "+out.paint(row.Verdict, present.CheckMark(row.Verdict, false))+" "+present.Pad(row.Label, width)+"   ", indent, line)
				continue
			}
			out.para(indent, indent, line)
		}
	}
	if line := present.CheckMissingLine(loc, r, now); line != "" {
		inv.println()
		out.para("", "", line)
	}
	if what := present.CheckWhat(loc, r); len(what) > 0 {
		inv.println()
		out.para("", "", loc.T(i18n.CheckWhatTitle))
		for _, line := range what {
			out.para("  ", "  ", line)
		}
	}
	if line := present.CheckClosing(loc, r); line != "" {
		inv.println()
		out.para("", "", line)
	}
}

// textOut prints plain text: wrapped at width when it is not 0, marks coloured when colour is on.
type textOut struct {
	inv    *invocation
	width  int
	colour bool
}

func newTextOut(inv *invocation) textOut {
	e := inv.env
	if !e.OutTerminal {
		return textOut{inv: inv}
	}
	return textOut{inv: inv, width: e.OutWidth, colour: inv.coloured()}
}

// paint colours a mark by its verdict, in the terminal's own red, yellow and green.
func (o textOut) paint(v model.Verdict, mark string) string {
	if !o.colour {
		return mark
	}
	switch v {
	case model.VerdictBad:
		return "\x1b[31m" + mark + "\x1b[39m"
	case model.VerdictLook:
		return "\x1b[33m" + mark + "\x1b[39m"
	case model.VerdictOK:
		return "\x1b[32m" + mark + "\x1b[39m"
	}
	return mark
}

// para prints text after first, its wrapped lines after cont (both may hold colour codes; their
// width is counted without them). A word longer than the room is broken; a window too narrow for
// the indent wraps at 20 columns anyway. A wrapped line always starts with blanks: a value in the
// text (a folder name, an address) that wraps must not begin a line, where it could read as the
// outcome line or as a line of the check itself.
func (o textOut) para(first, cont, text string) {
	if o.width <= 0 {
		o.inv.println(first, text)
		return
	}
	if cont == "" {
		cont = "  "
	}
	room := max(o.width-max(ansi.StringWidth(first), ansi.StringWidth(cont)), 20)
	for i, line := range strings.Split(ansi.Wrap(text, room, ""), "\n") {
		if i == 0 {
			o.inv.println(first, line)
			continue
		}
		o.inv.println(cont, line)
	}
}

// rolledUp is the record of what was checked as `list --json` gives it: a plugin carries the
// verdict and the reasons of its parts (each part keeps its own in "parts").
func rolledUp(r *check.Report) *model.Extension {
	ext := r.Ext
	parts := make([]*model.Extension, 0, len(r.Parts)+len(r.Packages))
	for i := range r.Parts {
		parts = append(parts, &r.Parts[i])
	}
	for i := range r.Packages {
		if rep := r.Packages[i].Report; rep != nil {
			parts = append(parts, &rep.Ext)
		}
	}
	ext.Judgement = verdict.RolledUp(&r.Ext, parts)
	// A package nobody could look into has no finding of its own and still counts.
	ext.Judgement.Verdict = max(ext.Judgement.Verdict, r.Verdict())
	return &ext
}

// checkJSON prints a finished check as JSON; false when it could not be encoded.
func checkJSON(inv *invocation, r *check.Report) bool {
	doc := checkDoc{
		Schema: 1, Address: r.Address, Verdict: r.Verdict().Code(), FilesRead: r.FilesRead,
		Truncated: r.Truncated, Missing: []checkMissing{}, Extension: extJSON(inv.env, rolledUp(r)),
		Facts: checkFacts{Commit: r.Commit, Lists: r.Lists.Code()}, GitHub: r.GitHub,
		CheckedAt: r.At.UTC().Format(time.RFC3339), Local: r.Local, Unread: unreadJSON(r.Unread),
	}
	if r.Ext.Kind == model.KindProject {
		// The signs of a project stand in its own part, not among the findings of the extension: its
		// outcome must not read as clean beside them.
		switch r.Verdict() {
		case model.VerdictBad:
			doc.Extension.Outcome = model.OutcomeBad.Code()
		case model.VerdictLook:
			doc.Extension.Outcome = model.OutcomeWorthALook.Code()
		}
	}
	if p := r.Plugin; p != nil {
		doc.Plugin = &checkPlugin{App: p.App, AlsoApp: p.AlsoApp, Marketplace: p.Marketplace, Entry: p.Entry, PartsNotRead: p.PartsNotRead}
		for i := range r.Parts {
			doc.Parts = append(doc.Parts, extJSON(inv.env, &r.Parts[i]))
		}
	}
	doc.Packages = packagesJSON(inv.env, r.Packages)
	if sv := r.Server; sv != nil {
		doc.Server = &checkServer{Manifest: sv.Manifest, Registry: sv.Registry, Package: sv.Package, Launch: sv.Launch.Code(), OtherRepo: sv.OtherRepo}
	}
	switch r.Via {
	case fetch.ViaSkillsSh:
		doc.Via = "skills.sh"
	case fetch.ViaNPXSkills:
		doc.Via = "npx-skills"
	}
	if p := r.Publisher; p != nil {
		cp := &checkPublisher{Owner: p.Owner, OwnerType: p.OwnerType, Archived: p.Archived, WeeklyDownloads: p.Downloads, CI: p.CI}
		if p.Created != nil {
			if r.Package != nil {
				cp.PackageCreated = p.Created.UTC().Format(time.RFC3339)
			} else {
				cp.RepositoryCreated = p.Created.UTC().Format(time.RFC3339)
			}
		}
		doc.Facts.Publisher = cp
	}
	if p := r.Package; p != nil {
		cp := &checkPackage{Registry: p.Registry, Name: p.Name, Version: p.Version, LooksLikeMCPServer: p.LooksLikeServer}
		if p.Published != nil {
			cp.Published = p.Published.UTC().Format(time.RFC3339)
		}
		if g := p.Removed; g != nil {
			cp.Removed = &checkRemoved{Placeholder: g.Placeholder}
			if g.Unpublished != nil {
				cp.Removed.Unpublished = g.Unpublished.UTC().Format(time.RFC3339)
			}
		}
		doc.Package = cp
	}
	for _, k := range r.Keys {
		doc.Keys = append(doc.Keys, checkKey{Name: k.Name, Secret: k.Secret, Required: k.Required})
	}
	if r.Project != nil {
		doc.Project = projectJSON(inv.env, inv.loc, r.Project)
		if r.Ext.Kind == model.KindProject {
			doc.Kind = "project"
		}
	}
	for _, m := range r.Missing {
		cm := checkMissing{Fact: m.Fact.Code(), Why: m.Why.Code(), Service: m.Service}
		if !m.Reset.IsZero() {
			cm.Reset = m.Reset.UTC().Format(time.RFC3339)
		}
		doc.Missing = append(doc.Missing, cm)
	}
	out, err := encodeJSON(doc)
	if err != nil {
		inv.errorln(err.Error())
		return false
	}
	inv.println(string(out))
	return true
}

// packagesJSON are the packages the parts of a plugin or the servers of a project start.
func packagesJSON(e *env.Env, packages []check.PartPackage) []checkPartPackage {
	var out []checkPartPackage
	for i := range packages {
		p := &packages[i]
		cp := checkPartPackage{Registry: p.Registry, Name: p.Name, Part: p.Part, State: p.State.Code(), Verdict: p.Verdict().Code()}
		if rep := p.Report; rep != nil {
			ext := extJSON(e, &rep.Ext)
			cp.Lists, cp.FilesRead, cp.Extension = rep.Lists.Code(), rep.FilesRead, &ext
			if rep.Package != nil {
				cp.Version = rep.Package.Version
			}
		}
		out = append(out, cp)
	}
	return out
}
