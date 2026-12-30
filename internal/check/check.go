// Package check inspects the target of a link without running it. It downloads the target
// into memory, applies the same checks as an installed scan and collects facts for the report,
// such as the publisher and version.
//
// It words nothing: the report and the failures are plain values that internal/present turns
// into the lines of the plain check and of the interface. A fact that could not be obtained is
// absent and listed in Missing, never guessed.
package check

import (
	"context"
	"errors"
	"net/url"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/fetch"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/project"
	"github.com/gitua-dev/purrmit/internal/sanitize"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/textfile"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// Step is a stage of a check, for the progress of the interface.
type Step uint8

// The stages, in order.
const (
	StepDownload Step = iota + 1
	// StepBig: the repository is over the limits, and only its files for the agent are fetched.
	StepBig
	StepRead
	StepFacts
)

// Options of one check.
type Options struct {
	// Lookups is the saved setting: whether purrmit may ask the open lists. The download and
	// the document of the pasted thing itself are made either way (the user asked for them).
	Lookups bool
	// Version goes into the User-Agent.
	Version string
	// Progress, when set, is told when each stage starts.
	Progress func(Step)
}

// Fact is one fact of the checklist of a report.
type Fact uint8

// Facts a report can show.
const (
	FactPublisher Fact = iota + 1
	FactVersion
	FactLists
	// FactDownloads: how many times a package was downloaded last week.
	FactDownloads
	// FactKeys: which variables the package author declares.
	FactKeys
)

// Code is the stable name of a fact in JSON.
func (f Fact) Code() string {
	switch f {
	case FactPublisher:
		return "publisher"
	case FactVersion:
		return "version"
	case FactLists:
		return "lists"
	case FactDownloads:
		return "downloads"
	case FactKeys:
		return "keys"
	}
	return ""
}

// Why says why a fact is missing.
type Why uint8

// Reasons a fact is missing.
const (
	// WhyNoAnswer: the service answered with an error or with something unreadable.
	WhyNoAnswer Why = iota + 1
	// WhyNoConnection: the service could not be reached.
	WhyNoConnection
	// WhyRateLimited: the service refused for now (Reset says until when, when it said).
	WhyRateLimited
	// WhyIncomplete: the answer was longer than purrmit reads, and what was read found nothing.
	WhyIncomplete
)

// Code is the stable name of a reason in JSON.
func (w Why) Code() string {
	switch w {
	case WhyNoAnswer:
		return "no-answer"
	case WhyNoConnection:
		return "no-connection"
	case WhyRateLimited:
		return "rate-limited"
	case WhyIncomplete:
		return "incomplete"
	}
	return ""
}

// Missing is a fact that was asked for and not obtained.
type Missing struct {
	Fact Fact
	Why  Why
	// Service is the name of the service asked ("GitHub", "npm").
	Service string
	Reset   time.Time
}

// Lists says what the comparison with the open lists gave.
type Lists uint8

// Outcomes of the lists. The zero value is a comparison asked for and not obtained (Missing
// names why).
const (
	// ListsNotApplicable: no open list covers this kind of thing (a skill).
	ListsNotApplicable Lists = iota + 1
	// ListsClean: the lists know nothing bad about this version.
	ListsClean
	// ListsFound: the lists name it (the findings known-malicious and known-vulnerable say how).
	ListsFound
	// ListsOff: no comparison with the lists was made because the user chose to work
	// without lookups.
	ListsOff
)

// Code is the stable name of a lists outcome in JSON.
func (l Lists) Code() string {
	switch l {
	case ListsNotApplicable:
		return "not-applicable"
	case ListsClean:
		return "clean"
	case ListsFound:
		return "found"
	case ListsOff:
		return "off"
	}
	return "unknown"
}

// Publisher is who put the thing online, as far as the service says.
type Publisher struct {
	// Owner is the GitHub owner; for a package the npm scope, the account that published it,
	// its first maintainer, or the PyPI organization or first owner ("" when none is named).
	Owner string
	// OwnerType is "User" or "Organization" ("" when not said).
	OwnerType string
	// Created is when the repository, or the package, was made; nil when the service did not say.
	Created  *time.Time
	Archived bool
	// Downloads is the npm download count of the last week; nil when not obtained or not asked.
	Downloads *int64
	// CI names the service that published the version through npm's trusted publishing
	// ("github"); "" for a person's upload or when not said.
	CI string
}

// Package is what a registry said about the version of a package that was checked.
type Package struct {
	// Registry is "npm" or "PyPI".
	Registry string
	Name     string
	Version  string
	// Published is when the version came out; nil when the registry did not say.
	Published *time.Time
	// LooksLikeServer is true when the package shows a sign of an MCP server: an MCP SDK among
	// its dependencies, or an MCP registry name (npm "mcpName").
	LooksLikeServer bool
	// Removed is set when the registry serves nothing of the package any more: then nothing was
	// downloaded, and the report stands only because the lists name it as malicious.
	Removed *fetch.RemovedError
	// Previous and PreviousPublished describe the prior release when the registry names one.
	Previous          string
	PreviousPublished *time.Time
	// PureWheel reports whether the checked PyPI archive is a platform-independent wheel.
	PureWheel bool
	// Dependencies is how many other packages the registry says this version needs directly.
	Dependencies int
}

// Report is the result of a finished check.
type Report struct {
	// Address is the link as purrmit understood it, for the header ("github.com/o/r/tree/x/y",
	// "skills.sh/o/r/pdf", "npx skills add o/r --skill pdf").
	Address string
	// Via says the link came from skills.sh or an `npx skills add` command; GitHub is then the
	// address the files came from, pinned to the commit ("" for a GitHub link itself).
	Via    fetch.Via
	GitHub string
	// Ext is the one record checked: its kind, name, description, bundle, access label,
	// findings and verdict (Ext.Judgement).
	Ext model.Extension
	// Publisher is nil when it was not obtained (then Missing names it).
	Publisher *Publisher
	// Commit is the full commit hash of what was downloaded; "" when unknown or a package.
	Commit string
	// Package is set for a check of an npm or PyPI package.
	Package *Package
	Lists   Lists
	// Missing lists the facts asked for and not obtained.
	Missing []Missing
	// FilesRead is the number of text files of the thing that were read.
	FilesRead int
	// Truncated is true when the limits cut the reading short.
	Truncated bool
	// Local is true for a folder on this computer: nothing was asked online about it.
	Local bool
	// Server is set when the thing checked is a server found in a repository or a folder: how it
	// was recognised and whether the check reached what an app would start.
	Server *Server
	// Plugin is set for a plugin: the app it is made for and how that app installs it; Parts are
	// its skills, hooks and servers, each checked as a record of its own (Ext holds the files no
	// part holds).
	Plugin *Plugin
	Parts  []model.Extension
	// Packages are the npm and PyPI packages the parts of a plugin start, each checked like its
	// own link where that was possible.
	Packages []PartPackage
	At       time.Time

	// source identifies what was checked, for the memory of checks; newest is set when the
	// newest release of a package was checked by its name (launch.PackageSource without a
	// version).
	source, newest string
	// programs are the programs the checked package release brings, as launch.ProgramSource.
	programs []string
	// Command is the program and arguments an app starts the checked package with, version
	// pinned; nil when purrmit cannot say which command of the package to run (NoCommand).
	Command   *model.Launch
	NoCommand NoCommand
	// Program is the program Command starts when it is not named like the package and Command does
	// not name it: an entry written by hand or by an older purrmit may (`npx -p <package> <program>`).
	Program string
	// Keys are the variables the author says the server needs, from its server.json and the
	// MCP registry entry of the package; nil when neither says. Never a value.
	Keys []Key
	// SkillTitle is the local skill's frontmatter name when it differs from Ext.Name.
	SkillTitle string
	// Unread are the entries of what was checked that were not read, or not read in full (all
	// of a plugin's, its parts' included). Any of them makes the result incomplete.
	Unread []model.UnreadEntry
	// HiddenNames holds raw manifest or frontmatter names that held hidden or control characters
	// and had to be cleaned before display.
	HiddenNames []string
	// Project is what the repository or the folder does to an app it is opened in: the whole result
	// when Ext is a project, else a block beside the check of the thing; nil when there is nothing
	// for an app in it.
	Project *Project
}

// Outcome is the worst of the check and of the project around the thing that was checked: what a
// script is told.
func (r *Report) Outcome() model.Verdict { return max(r.Verdict(), r.Project.Verdict()) }

// Verdict is the verdict of the check: of the thing, and for a plugin the worst of it, its parts
// and the packages they start.
func (r *Report) Verdict() model.Verdict {
	v := r.Ext.Judgement.Verdict
	for i := range r.Parts {
		v = max(v, r.Parts[i].Judgement.Verdict)
	}
	for i := range r.Packages {
		v = max(v, r.Packages[i].Verdict())
	}
	if r.Server != nil && r.Server.Launch == LaunchOtherRepo {
		// Installing it by its name runs other code than these files.
		v = max(v, model.VerdictLook)
	}
	return v
}

// Run checks what text points to. A check that cannot finish returns a *Failure (or the
// context's error when ctx was cancelled before any failure was known).
func Run(ctx context.Context, e *env.Env, text string, o Options) (*Report, error) {
	progress := steps(o.Progress)
	link, err := Parse(e, text)
	if err != nil {
		return nil, failure(err)
	}
	c := fetch.New(e, fetch.Options{Lookups: o.Lookups, Version: o.Version})
	switch link.Kind {
	case fetch.KindGitHub:
		return runGitHub(ctx, e, c, link, progress)
	case fetch.KindLocal:
		return runLocal(ctx, e, c, link, progress)
	case fetch.KindNPM, fetch.KindPyPI:
		return runPackage(ctx, e, c, link, o.Lookups, progress)
	}
	return nil, &Failure{State: StateNotYet, LinkKind: link.Kind}
}

// Parse reads what the user gave the check: a link, or a file or folder on this computer. A bare
// relative name ("summarize-changes") is a folder of the startup directory when one is there
// and otherwise is parsed as a link, which fails for a bare name.
func Parse(e *env.Env, text string) (fetch.Link, error) {
	link, err := fetch.ParseLink(text)
	if err == nil {
		return link, nil
	}
	if t := strings.TrimSpace(text); t != "" && !strings.Contains(t, "://") && e.Exists(filepath.Join(e.Cwd, filepath.FromSlash(t))) {
		return fetch.ParseLink("./" + t)
	}
	return link, err
}

// steps tells each stage once and never after a later one: a server found in a repository goes on
// to the check of its package, which starts its own stages again.
func steps(fn func(Step)) func(Step) {
	if fn == nil {
		return func(Step) {}
	}
	var last Step
	return func(s Step) {
		if s > last {
			last = s
			fn(s)
		}
	}
}

// origin is where the files of a check came from: a GitHub repository at a commit, or a folder on
// this computer.
type origin struct {
	// GitHub: the link as pasted, the split of it that was downloaded, and the commit (or ref).
	link fetch.Link
	used fetch.Link
	info fetch.ArchiveInfo
	pin  string
	// local is the folder of a local check; "" for GitHub.
	local string
	e     *env.Env
	// cut is set when the search of a local folder did not see all of it: it stopped at a limit, or
	// a folder could not be opened. away are the findings that say so, for a thing in a folder of
	// it, whose report does not cover what the search did not reach.
	cut  bool
	away []model.Finding
}

func (o *origin) repoAddr() string { return "github.com/" + o.link.Owner + "/" + o.link.Repo }

// full is the path of folder dir of the bundle inside the repository or the folder.
func (o *origin) full(dir string) string { return joinPath(o.used.Path, dir) }

// pinned is the address of folder full at the commit that was looked at.
func (o *origin) pinned(full string) string {
	if o.local != "" {
		return o.e.TildePath(filepath.Join(o.local, filepath.FromSlash(full)))
	}
	if full == "" {
		return o.repoAddr() + "/tree/" + o.pin
	}
	return o.repoAddr() + "/tree/" + o.pin + "/" + escapePath(full)
}

// escapePath escapes each folder name of a path for a link (a space, "#", "?"), so the link
// parser reads back the same folder.
func escapePath(p string) string {
	parts := strings.Split(p, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

// address is the address of folder full as the link named it: the ref as typed, else the commit.
func (o *origin) address(full string) string {
	if o.local != "" {
		return o.pinned(full)
	}
	address := o.repoAddr()
	if o.used.Ref != "" || full != "" {
		ref := o.used.Ref
		if ref == "" {
			ref = o.pin
		}
		address += "/tree/" + ref
		if full != "" {
			address += "/" + full
		}
	}
	return address
}

// shown is the address of the header: the GitHub one, or the skills.sh page or the install line
// the user pasted.
func (o *origin) shown(full string) string {
	address := o.address(full)
	link := o.link
	switch link.Via {
	case fetch.ViaSkillsSh:
		shown := "skills.sh/" + link.Owner + "/" + link.Repo
		if link.Skill != "" {
			shown += "/" + link.Skill
		}
		return shown
	case fetch.ViaNPXSkills:
		shown := "npx skills add " + link.Owner + "/" + link.Repo
		if o.used.Ref != "" || o.used.Path != "" {
			shown = "npx skills add " + address
		}
		if link.Skill != "" {
			shown += " --skill " + link.Skill
		}
		return shown
	}
	return address
}

// source identifies folder full for the memory of checks.
func (o *origin) source(full string) string {
	if o.local != "" {
		return "local:" + filepath.Join(o.local, filepath.FromSlash(full))
	}
	return "github.com/" + strings.ToLower(o.link.Owner+"/"+o.link.Repo) + "@" + o.pin + ":" + full
}

// root is the name of the folder the bundle starts at: the repository's, or the local folder's.
func (o *origin) root() string {
	if o.local != "" {
		return filepath.Base(o.local)
	}
	if o.used.Path != "" {
		return path.Base(o.used.Path)
	}
	return o.link.Repo
}

func runGitHub(ctx context.Context, e *env.Env, c *fetch.Client, link fetch.Link, progress func(Step)) (*Report, error) {
	progress(StepDownload)
	bundle, info, used, err := download(ctx, c, link)
	if tooBigForThings(link, used, err) {
		return bigProject(ctx, e, c, link, used, progress)
	}
	if err != nil {
		f := failure(err)
		if f.Host == "" {
			f.Host = "github.com"
		}
		return nil, f
	}
	if used.Path != "" && len(bundle.Files) == 0 && len(bundle.Unread) == 0 && len(info.BinaryFiles) == 0 {
		// The folder the link names is not in the repository.
		return nil, &Failure{State: StateNotFound, Host: "github.com"}
	}

	progress(StepRead)
	pin := info.Commit
	if pin == "" {
		pin = used.Ref
	}
	if pin == "" {
		pin = "HEAD"
	}
	o := &origin{link: link, used: used, info: info, pin: pin, e: e}
	if link.Skill == "" {
		if used.Path == "" && link.Via == fetch.ViaNone {
			return fromRoot(ctx, e, c, o, bundle, progress)
		}
		return fromThings(ctx, e, c, o, bundle, things(bundle), progress)
	}
	// A skills.sh page or a --skill option names the skill: found as the skills CLI finds it.
	folders := MatchSkill(bundle, link.Skill, used.Path, link)
	if len(folders) == 0 {
		if p := unreadSkill(bundle, link.Skill, o.root()); p != "" {
			return nil, &Failure{State: StateNothing, Unread: p}
		}
		return nil, &Failure{State: StateSkillNotFound, Repo: o.repoAddr(), Skill: sanitize.Line(link.Skill)}
	}
	ts := make([]thing, len(folders))
	for i, dir := range folders {
		ts[i] = thing{dir: dir}
	}
	return fromThings(ctx, e, c, o, bundle, ts, progress)
}

// runLocal checks a folder on this computer (a file names its folder), read with the limits of a
// link check. Nothing is asked online: a local folder has no publisher, no version and no
// registry entry the check could vouch for. A search of the folder cut at a limit is said
// (origin.cut): there may be more in it than was found.
func runLocal(ctx context.Context, e *env.Env, c *fetch.Client, link fetch.Link, progress func(Step)) (*Report, error) {
	dir := localPath(e, link.Text)
	info, err := e.Stat(dir)
	if err != nil {
		return nil, &Failure{State: StateNotFound, Local: e.TildePath(dir)}
	}
	if !info.IsDir() {
		dir = filepath.Dir(dir)
	}
	progress(StepRead)
	// The limits of a link check: what a folder holds past the limits of an installed skill is
	// still found.
	bundle := inventory.ReadBundle(e, dir, inventory.BundleOptions{KeepBinary: true})
	if bundle == nil {
		return nil, &Failure{State: StateNotFound, Local: e.TildePath(dir)}
	}
	o := &origin{local: dir, e: e, cut: searchCut(bundle)}
	return fromRoot(ctx, e, c, o, bundle, progress)
}

// fromRoot checks a whole repository or folder: as a project somebody opens in an app, and as a
// place with something to install in it.
func fromRoot(ctx context.Context, e *env.Env, c *fetch.Client, o *origin, bundle *model.Bundle, progress func(Step)) (*Report, error) {
	read := project.Read(project.Input{Bundle: bundle})
	if o.cut {
		var err error
		if read, err = readProject(ctx, &localSource{env: e, dir: o.local}); err != nil {
			return nil, failure(err)
		}
	}
	// What lies in the folder of an app belongs to the project, and is no thing on offer.
	ts := slices.DeleteFunc(things(bundle), func(t thing) bool { return project.AgentFolder(t.dir) })
	if read.Empty() && (len(ts) > 0 || unreadManifest(bundle) != "") {
		return fromThings(ctx, e, c, o, bundle, ts, progress)
	}
	p, err := judgeProject(ctx, e, c, read, o.local != "", progress)
	if err != nil {
		return nil, err
	}
	p.Big = o.cut
	switch len(ts) {
	case 0:
		return o.projectReport(e, p), nil
	case 1:
		r, err := fromThings(ctx, e, c, o, bundle, ts, progress)
		if err != nil {
			return nil, err
		}
		r.Project = p
		return r, nil
	}
	_, err = fromThings(ctx, e, c, o, bundle, ts, progress)
	var several *Failure
	if !errors.As(err, &several) || several.State != StateSeveral {
		return nil, err
	}
	p.Choices = several.Choices
	return o.projectReport(e, p), nil
}

// localPath is the absolute path a typed local path names: "~" is the home folder, a relative
// path starts at the folder purrmit was started in.
func localPath(e *env.Env, text string) string {
	switch {
	case text == "~":
		return e.Home
	case strings.HasPrefix(text, "~/"), strings.HasPrefix(text, `~\`):
		return filepath.Join(e.Home, filepath.FromSlash(text[2:]))
	case filepath.IsAbs(text), strings.HasPrefix(text, `\\`):
		return filepath.Clean(text)
	}
	return filepath.Join(e.Cwd, filepath.FromSlash(text))
}

// fromThings checks the one thing a bundle holds, or lists them when there are several.
func fromThings(ctx context.Context, e *env.Env, c *fetch.Client, o *origin, bundle *model.Bundle, ts []thing, progress func(Step)) (*Report, error) {
	switch len(ts) {
	case 0:
		return nil, &Failure{State: StateNothing, Local: localName(o), Cut: stoppedAtLimit(bundle), Unread: unreadManifest(bundle), Unopened: unopened(bundle)}
	case 1:
	default:
		f := &Failure{State: StateSeveral, Local: localName(o), Cut: stoppedAtLimit(bundle), Unopened: unopened(bundle)}
		if o.local == "" {
			f.Repo = o.repoAddr()
		}
		if o.link.Skill != "" {
			f.SameName = sanitize.Line(o.link.Skill)
		}
		// Plugins and servers first: a repository's own helper skills (often under .claude/) are
		// rarely what its link is about.
		sort.SliceStable(ts, func(i, j int) bool { return kindRank(ts[i]) < kindRank(ts[j]) })
		for _, t := range ts {
			full := o.full(t.dir)
			ch := Choice{Name: thingName(t, o.root(), full), Link: o.pinned(full), Kind: t.kind()}
			if o.link.Via != fetch.ViaNone && o.link.Skill == "" && t.kind() == model.KindSkill {
				// Back to the site the user came from, by the name its pages use (spaces as "-", which
				// the match reads back).
				ch.Link = "skills.sh/" + o.link.Owner + "/" + o.link.Repo + "/" + normalizeSkillName(DisplayName(bundle, t.dir, o.link.Repo))
			}
			f.Choices = append(f.Choices, ch)
		}
		return nil, f
	}
	t := ts[0]
	if o.cut && t.dir != "" {
		o.away = checks.NotListed(outside(bundle.Unread, t.dir))
	}
	switch {
	case t.plugin != nil:
		bundle.Binary = nil
		return pluginCheck(ctx, e, c, o, bundle, t, progress)
	case t.server != nil:
		bundle.Binary = nil
		return serverCheck(ctx, e, c, o, bundle, t, progress)
	}
	full := o.full(t.dir)
	var sub *model.Bundle
	if o.local != "" {
		sub = inventory.ReadBundle(e, filepath.Join(o.local, filepath.FromSlash(t.dir)), inventory.BundleOptions{KeepBinary: true})
		if sub.File(clients.SkillFile) == nil {
			return nil, &Failure{State: StateNotFound, Local: o.pinned(full)}
		}
	} else {
		sub = partOf(bundle, t.dir)
	}
	meta, _, _ := clients.ParseSkill(sub.File(clients.SkillFile).Data)
	r := o.report(e, full, model.Extension{
		Kind: model.KindSkill, Name: thingName(t, o.root(), full), Description: meta.Description, Bundle: sub,
	})
	if sanitize.HasHidden(meta.RawName) {
		r.HiddenNames = append(r.HiddenNames, meta.RawName)
		addHiddenCharsFinding(&r.Ext, clients.SkillFile)
		r.Ext.Judgement = verdict.Check(&r.Ext)
	}
	if o.local != "" && meta.Name != r.Ext.Name {
		r.SkillTitle = checks.MaskText(meta.Name)
	}
	if o.link.Via != fetch.ViaNone {
		r.GitHub = sanitize.Line(o.pinned(full))
	}
	return o.finish(ctx, e, c, r, progress)
}

// kindRank orders a list of several things: plugins, servers, skills.
func kindRank(t thing) int {
	switch {
	case t.plugin != nil:
		return 0
	case t.server != nil:
		return 1
	}
	return 2
}

// localName is the folder of a local check for the words of a failure; "" for GitHub.
func localName(o *origin) string {
	if o.local == "" {
		return ""
	}
	return o.e.TildePath(o.local)
}

// report starts the report of the files of folder full: the record checked the way a scan checks
// an installed one, judged as a thing not installed.
func (o *origin) report(e *env.Env, full string, ext model.Extension) *Report {
	address := o.address(full)
	ext.ID = "check:" + address
	r := &Report{
		Address:   sanitize.Line(o.shown(full)),
		Via:       o.link.Via,
		Ext:       ext,
		Commit:    o.info.Commit,
		Lists:     ListsNotApplicable,
		FilesRead: len(ext.Bundle.Files),
		Truncated: ext.Bundle.Truncated,
		Unread:    ext.Bundle.Unread,
		Local:     o.local != "",
		source:    o.source(full),
	}
	inventory.Examine(e, &r.Ext)
	for _, f := range o.away {
		// The search did not see all of the folder: whatever lies past it is unknown.
		r.Ext.Findings = append(r.Ext.Findings, f)
		r.Truncated = r.Truncated || f.Params[checks.ParamHow] != checks.HowFailed
	}
	r.Ext.Judgement = verdict.Check(&r.Ext)
	return r
}

// addHiddenCharsFinding says that a name written in file held hidden characters, unless a
// finding about hidden text in that file already says so.
func addHiddenCharsFinding(ext *model.Extension, file string) {
	for _, f := range ext.Findings {
		if f.Params[checks.ParamFile] == file &&
			(f.ID == checks.HiddenChars || f.ID == checks.HiddenTags || f.ID == checks.HiddenInstruction) {
			return
		}
	}
	params := map[string]string{}
	if file != "" {
		params[checks.ParamFile] = sanitize.Line(file)
	}
	ext.Findings = append(ext.Findings, model.Finding{ID: checks.HiddenChars, Outcome: model.OutcomeWorthALook, Params: params})
}

// searchCut reports a bundle whose listing did not see all of the folder (checks.ListingStopped).
func searchCut(b *model.Bundle) bool {
	for _, u := range b.Unread {
		if checks.ListingStopped(u) {
			return true
		}
	}
	return false
}

// stoppedAtLimit reports a bundle whose listing stopped at a limit.
func stoppedAtLimit(b *model.Bundle) bool {
	return slices.ContainsFunc(b.Unread, func(u model.UnreadEntry) bool {
		return u.Reason == model.UnreadLimit && checks.ListingStopped(u)
	})
}

// unopened is the first folder of a bundle that could not be opened, spelled for display; "" when
// all were.
func unopened(b *model.Bundle) string {
	for _, u := range b.Unread {
		if u.Reason == model.UnreadFailed && checks.ListingStopped(u) {
			return checks.SpelledName(u.Path)
		}
	}
	return ""
}

// outside are the entries that do not lie in folder dir.
func outside(unread []model.UnreadEntry, dir string) []model.UnreadEntry {
	var out []model.UnreadEntry
	for _, u := range unread {
		if !strings.HasPrefix(u.Path, dir+"/") {
			out = append(out, u)
		}
	}
	return out
}

// finish adds the facts of a repository (who published it, how old it is) to a report of its
// files. A local folder has none to ask for.
func (o *origin) finish(ctx context.Context, e *env.Env, c *fetch.Client, r *Report, progress func(Step)) (*Report, error) {
	if o.local != "" {
		r.At = e.Now()
		return r, nil
	}
	progress(StepFacts)
	link := o.link
	repo, err := c.GitHubRepository(ctx, fetch.UserCheck, link.Owner, link.Repo)
	switch {
	case err == nil:
		owner := link.Owner
		if ow, _, ok := strings.Cut(repo.FullName, "/"); ok && strings.EqualFold(ow, link.Owner) {
			owner = ow
		}
		r.Publisher = &Publisher{Owner: sanitize.Line(owner), OwnerType: repo.OwnerType, Created: repo.Created, Archived: repo.Archived}
	case ctx.Err() != nil:
		return nil, &Failure{State: StateCancelled, Err: ctx.Err()}
	default:
		r.Missing = append(r.Missing, missing(FactPublisher, "GitHub", err))
	}
	if r.Commit == "" {
		r.Missing = append(r.Missing, Missing{Fact: FactVersion, Why: WhyNoAnswer, Service: "GitHub"})
	}
	r.At = e.Now()
	return r, nil
}

// download fetches the archive of a GitHub link. A link whose ref may hold slashes is tried with
// each split of RefCandidates, the next one on "not found".
func download(ctx context.Context, c *fetch.Client, link fetch.Link) (*model.Bundle, fetch.ArchiveInfo, fetch.Link, error) {
	// The archive reveals what the link points to. Retain its binary bytes until that
	// decision so a skill uses the same download as its text.
	opts := fetch.ArchiveOptions{KeepBinary: true}
	splits := link.RefCandidates()
	if len(splits) == 0 {
		b, info, err := c.Archive(ctx, fetch.UserCheck, link, opts)
		return b, info, link, err
	}
	var last error
	for _, s := range splits {
		l := link
		l.Ref, l.Path = s.Ref, s.Path
		b, info, err := c.Archive(ctx, fetch.UserCheck, l, opts)
		if errors.Is(err, fetch.ErrNotFound) {
			last = err
			continue
		}
		return b, info, l, err
	}
	return nil, fetch.ArchiveInfo{}, link, last
}

// SkillFolders lists the folders of a bundle that are skills (hold a SKILL.md), outermost only:
// a SKILL.md inside the folder of another skill is part of that skill. "" is the root. Sorted.
func SkillFolders(b *model.Bundle) []string {
	all := allSkillFolders(b)
	set := map[string]bool{}
	for _, dir := range all {
		set[dir] = true
	}
	var out []string
	for _, dir := range all {
		inside := false
		for parent := dir; parent != "" && !inside; {
			parent = path.Dir(parent)
			if parent == "." {
				parent = ""
			}
			inside = set[parent]
		}
		if !inside {
			out = append(out, dir)
		}
	}
	return out
}

// allSkillFolders lists every folder of a bundle that holds a SKILL.md, sorted.
func allSkillFolders(b *model.Bundle) []string {
	set := map[string]bool{}
	for _, f := range b.Files {
		if path.Base(f.Path) != clients.SkillFile {
			continue
		}
		dir := path.Dir(f.Path)
		if dir == "." {
			dir = ""
		}
		set[dir] = true
	}
	out := make([]string, 0, len(set))
	for dir := range set {
		out = append(out, dir)
	}
	sort.Strings(out)
	return out
}

// DisplayName is the name the skills CLI and skills.sh know a skill by: the name of its SKILL.md
// header, else its folder's name (the repository's for a skill at the root).
func DisplayName(b *model.Bundle, dir, repo string) string {
	if f := b.File(joinPath(dir, clients.SkillFile)); f != nil {
		if meta, _, _ := clients.ParseSkill(f.Data); strings.TrimSpace(meta.Name) != "" {
			return strings.TrimSpace(meta.Name)
		}
	}
	if dir == "" {
		return sanitize.Line(repo)
	}
	return path.Base(dir)
}

// normalizeSkillName is the second match of the skills CLI: lower case, runs of spaces and "_"
// as one "-" (vercel-labs/skills, src/skills/discovery.ts).
func normalizeSkillName(s string) string {
	var b strings.Builder
	gap := false
	for _, r := range strings.ToLower(s) {
		if r == ' ' || r == '\t' || r == '\n' || r == '_' {
			gap = true
			continue
		}
		if gap {
			b.WriteByte('-')
			gap = false
		}
		b.WriteRune(r)
	}
	if gap {
		b.WriteByte('-')
	}
	return b.String()
}

// MatchSkill finds the folders of the skill named name, as the skills CLI does: among every
// folder with a SKILL.md, the display name equal to name ignoring case, else equal after
// normalizeSkillName. More than one is a name used twice. sub and link name the folder the bundle
// was narrowed to, for the name of a skill at its root.
func MatchSkill(b *model.Bundle, name, sub string, link fetch.Link) []string {
	repo := link.Repo
	if sub != "" {
		repo = path.Base(sub)
	}
	all := allSkillFolders(b)
	var exact, loose []string
	for _, dir := range all {
		dn := DisplayName(b, dir, repo)
		switch {
		case strings.EqualFold(dn, name):
			exact = append(exact, dir)
		case normalizeSkillName(dn) == normalizeSkillName(name):
			loose = append(loose, dir)
		}
	}
	if len(exact) > 0 {
		return exact
	}
	return loose
}

// partOf is Narrow for a thing that is checked by itself: what its texts start is told from its own
// folder, as when that folder alone is checked.
func partOf(b *model.Bundle, dir string) *model.Bundle {
	out := Narrow(b, dir)
	if dir != "" {
		textfile.MarkPointed(out)
	}
	return out
}

// Narrow returns the part of a bundle inside dir, with paths relative to it ("" is the whole). A
// reading cut short elsewhere does not make the part incomplete (cutInside), nor does an entry
// outside it that was not read.
func Narrow(b *model.Bundle, dir string) *model.Bundle {
	if dir == "" {
		return b
	}
	out := &model.Bundle{Truncated: b.Truncated && cutInside(b, dir)}
	out.Files = narrowFiles(b.Files, dir)
	out.Binary = narrowFiles(b.Binary, dir)
	out.Views = narrowFiles(b.Views, dir)
	out.Dependencies = narrowFiles(b.Dependencies, dir)
	for _, u := range b.Unfollowed {
		if rest, ok := strings.CutPrefix(u, dir+"/"); ok {
			out.Unfollowed = append(out.Unfollowed, rest)
		}
	}
	for _, u := range b.Unread {
		if rest, ok := strings.CutPrefix(u.Path, dir+"/"); ok && rest != "" {
			u.Path = rest
			out.Unread = append(out.Unread, u)
		}
	}
	for _, p := range b.CutViews {
		if rest, ok := strings.CutPrefix(p, dir+"/"); ok {
			out.CutViews = append(out.CutViews, rest)
		}
	}
	out.Skipped = b.Skipped && (len(out.Unread) > 0 || len(out.Unfollowed) > 0 || len(b.Unread) == 0)
	return out
}

// cutInside reports a bundle cut short whose cut touches folder dir: at an entry inside it, at the
// folder itself or a folder that holds it, or at a place the bundle does not name.
func cutInside(b *model.Bundle, dir string) bool {
	named := false
	touches := func(p string) bool {
		named = true
		p = strings.TrimSuffix(p, "/")
		return p == dir || strings.HasPrefix(p, dir+"/") || strings.HasPrefix(dir, p+"/")
	}
	for _, u := range b.Unread {
		// A file kept whole for a copy is searched only in part, and nothing of it is cut.
		if u.Cuts() && (u.Reason != model.UnreadBinary || !hasBinary(b, u.Path)) && touches(u.Path) {
			return true
		}
	}
	return slices.ContainsFunc(b.CutViews, touches) || !named
}

func narrowFiles(files []model.BundleFile, dir string) []model.BundleFile {
	var out []model.BundleFile
	for _, f := range files {
		if rest, ok := strings.CutPrefix(f.Path, dir+"/"); ok {
			f.Path = rest
			out = append(out, f)
		}
	}
	return out
}

func joinPath(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	return a + "/" + b
}

// missing turns the error of a fact's request into the reason it is missing.
func missing(fact Fact, service string, err error) Missing {
	m := Missing{Fact: fact, Why: WhyNoAnswer, Service: service}
	var limited *fetch.RateLimitedError
	switch {
	case errors.As(err, &limited):
		m.Why, m.Reset = WhyRateLimited, limited.Reset
	case errors.Is(err, fetch.ErrNoConnection):
		m.Why = WhyNoConnection
	}
	return m
}

// lookupsOff reports a request that was not made because lookups are switched off.
func lookupsOff(err error) bool { return errors.Is(err, fetch.ErrLookupsOff) }

func programDigests(sources []string) []string {
	var out []string
	for _, s := range sources {
		out = append(out, store.CheckedDigest(s))
	}
	return out
}

// Remember saves a finished check as digests of the target and record, plus the verdict and time.
// Nothing from the checked target is kept in clear text.
func Remember(e *env.Env, r *Report) error {
	if r.Ext.Kind == model.KindProject {
		// A project is never installed: nothing would look for it.
		return nil
	}
	var newest string
	if r.newest != "" {
		newest = store.CheckedDigest(r.newest)
	}
	return store.RememberCheck(e, store.CheckedItem{
		At:          r.At,
		Source:      store.CheckedDigest(r.source),
		Newest:      newest,
		Kind:        r.Ext.Kind.Code(),
		Fingerprint: verdict.Fingerprint(e, &r.Ext),
		Verdict:     r.Verdict().Code(),
		Partial:     r.Ext.Bundle != nil && !r.Ext.Bundle.Complete(),
		Programs:    programDigests(r.programs),
	})
}
