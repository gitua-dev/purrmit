package present

import (
	"github.com/gitua-dev/purrmit/internal/sanitize"
	"strconv"
	"strings"
	"time"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/fetch"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
)

// The plain check and the interface share the same link check wording.

// CheckRow is one line of the checklist of a check: a mark, the label, and the text (the first
// line next to the label, the rest under it).
type CheckRow struct {
	// Verdict is the mark: VerdictOK is a fact obtained ("✓"), VerdictLook and VerdictBad a
	// finding; VerdictNone is the neutral mark of a fact that does not apply.
	Verdict model.Verdict
	Label   string
	Lines   []string
}

// CheckMark is the mark of a checklist row: a verdict mark, or "·" for a fact that does not
// apply.
func CheckMark(v model.Verdict, ascii bool) string {
	if v == model.VerdictNone {
		if ascii {
			return "[-]"
		}
		return "·"
	}
	return Mark(v, ascii)
}

// CheckFrom is the line under the header of a check that came through skills.sh or an
// `npx skills add` command: where the files really came from, pinned; for a server found in a
// repository, the package that was checked in its place. "" otherwise.
func CheckFrom(loc i18n.Loc, r *check.Report) string {
	if sv := r.Server; sv != nil && sv.Launch.Understood() && r.Package != nil {
		return loc.T(i18n.CheckFromPackage, i18n.Args{"name": r.Package.Name, "registry": r.Package.Registry})
	}
	if r.GitHub == "" {
		return ""
	}
	address := r.GitHub
	if r.Commit != "" {
		address = strings.Replace(address, "/tree/"+r.Commit, "/tree/"+shortCommit(r.Commit), 1)
	}
	return loc.T(i18n.CheckFromGitHub, i18n.Args{"address": address})
}

// CheckVerdict is the verdict line of a check: the verdict and, unless it is bad, how many files
// were read. A bad one names its reason when it is hidden code: the count would only distract.
// A finding about the text the agent will follow (ReadFirst) asks to read it before anything
// else; a skill's line says only what was looked for, because whether its text is honest is not
// judged. The unread files of a skill are named after the count, those of anything else have a
// row of their own.
func CheckVerdict(loc i18n.Loc, r *check.Report) string {
	var head string
	switch v := r.Verdict(); v {
	case model.VerdictBad:
		head = loc.T(i18n.CheckVerdictBad)
		if hiddenCode(r) {
			head = loc.T(i18n.CheckVerdictBadHiddenCode)
		}
		if r.Package == nil || r.Package.Removed == nil {
			return head
		}
	case model.VerdictLook:
		switch {
		case ReadFirst(r):
			head = loc.T(i18n.CheckVerdictReadFirst)
		case !onlyUnchecked(r):
			head = loc.T(i18n.CheckVerdictLook)
		case holdsAgentText(r):
			head = loc.T(i18n.CheckVerdictNoCommandsRead)
		default:
			head = loc.T(i18n.CheckVerdictUnchecked)
		}
	default:
		switch {
		case !holdsAgentText(r):
			head = loc.T(i18n.CheckVerdictOK)
		case CheckIncomplete(r):
			head = loc.T(i18n.CheckVerdictNoCommandsRead)
		default:
			head = loc.T(i18n.CheckVerdictNoCommands)
		}
	}
	read := i18n.CheckFilesRead
	switch {
	case r.Package != nil:
		read = i18n.CheckPackageFilesRead
	}
	whole := max(r.FilesRead-ReadInPart(r.Unread), 0)
	files := loc.N(read, whole)
	if s := packagesRead(loc, r); s != "" {
		files = loc.N(i18n.CheckPluginFilesRead, whole, i18n.Args{"packages": s})
	}
	if p := r.Package; p != nil && p.Removed != nil {
		files = loc.T(i18n.CheckRemovedFiles, i18n.Args{"registry": p.Registry})
	}
	if line := NotRead(loc, r.Unread); line != "" && !unreadHasRow(r) {
		files += " " + line
	}
	return head + " " + files
}

// CheckRows is the checklist of a check, worst first: the findings, then the facts obtained,
// then the facts that do not apply. A fact not obtained has no row (CheckMissingLine names it).
func CheckRows(loc i18n.Loc, r *check.Report, now time.Time) []CheckRow {
	var bad, look, ok, none []CheckRow
	inside := false
	pkg := r.Package
	// The version the check looked at: a finding about it (fresh, deprecated) opens with it, and
	// then there is no separate "✓" row for the same version.
	var version string
	switch {
	case r.Commit != "":
		version = loc.T(i18n.CheckCommit, i18n.Args{"commit": shortCommit(r.Commit)})
	case pkg != nil && pkg.Removed == nil && pkg.Version != "":
		version = pkg.Version
		if pkg.Published != nil {
			version = loc.T(i18n.CheckVersionOn, i18n.Args{"version": pkg.Version, "date": CalendarDay(loc, *pkg.Published, now)})
		}
	}
	versionShown := false
	type partReason struct {
		part   string
		reason model.Reason
	}
	var reasons []partReason
	for _, reason := range r.Ext.Judgement.Reasons {
		reasons = append(reasons, partReason{reason: reason})
	}
	for i := range r.Parts {
		for _, reason := range r.Parts[i].Judgement.Reasons {
			reasons = append(reasons, partReason{part: r.Parts[i].Name, reason: reason})
		}
	}
	for _, pr := range reasons {
		reason := pr.reason
		if reason.Finding == nil {
			continue
		}
		row := CheckRow{Verdict: reason.Verdict, Label: loc.T(findingLabel(*reason.Finding)), Lines: FindingLines(loc, *reason.Finding, "")}
		if pr.part != "" && len(row.Lines) > 0 {
			// Which part of a plugin it is about.
			row.Lines[0] = loc.T(i18n.CheckPartRow, i18n.Args{"part": pr.part, "text": row.Lines[0]})
		}
		if line := previousLine(loc, *reason.Finding, now); line != "" {
			row.Lines = append(row.Lines, line)
		}
		if findingLabel(*reason.Finding) == i18n.CheckLabelVersion && version != "" && !versionShown {
			row.Lines = append([]string{version}, row.Lines...)
			versionShown = true
		}
		switch findingLabel(*reason.Finding) {
		case i18n.CheckLabelLists, i18n.CheckLabelVersion:
		default:
			// Said to be clean only where nothing was found in the files or left unchecked.
			inside = true
		}
		if reason.Verdict == model.VerdictBad {
			bad = append(bad, row)
		} else {
			look = append(look, row)
		}
	}
	for i := range r.Packages {
		row := packageRow(loc, &r.Packages[i], now)
		switch row.Verdict {
		case model.VerdictBad:
			bad = append(bad, row)
		case model.VerdictLook:
			look = append(look, row)
		case model.VerdictOK:
			ok = append(ok, row)
		default:
			none = append(none, row)
		}
	}
	other := ""
	if sv := r.Server; sv != nil && sv.Launch == check.LaunchOtherRepo {
		other = loc.T(i18n.CheckLaunchOtherRepo, i18n.Args{"name": sv.Package, "registry": sv.Registry, "repo": sv.OtherRepo})
		if r.Publisher == nil {
			look = append(look, CheckRow{Verdict: model.VerdictLook, Label: loc.T(i18n.CheckLabelPublisher), Lines: []string{other}})
		}
	}
	if p := r.Publisher; p != nil {
		var text string
		if pkg != nil {
			text = packagePublisher(loc, p, now)
		} else {
			text = loc.T(i18n.CheckRepoNoAge, i18n.Args{"owner": p.Owner})
			if p.Created != nil {
				text = loc.T(i18n.CheckRepoAge, i18n.Args{"owner": p.Owner, "age": Age(loc, *p.Created, now)})
			}
		}
		if p.Archived {
			text = loc.T(i18n.CheckRepoArchived, i18n.Args{"text": text})
		}
		switch {
		case other != "":
			look = append(look, CheckRow{Verdict: model.VerdictLook, Label: loc.T(i18n.CheckLabelPublisher), Lines: []string{text, other}})
		case text != "":
			ok = append(ok, CheckRow{Verdict: model.VerdictOK, Label: loc.T(i18n.CheckLabelPublisher), Lines: []string{text}})
		}
	}
	if version != "" && !versionShown {
		ok = append(ok, CheckRow{Verdict: model.VerdictOK, Label: loc.T(i18n.CheckLabelVersion), Lines: []string{version}})
	}
	if row, ok := notReadRow(loc, r); ok {
		none = append(none, row)
	}
	if judgesNoText(r) {
		none = append(none, instructionsRow(loc, r))
	}
	switch r.Lists {
	case check.ListsNotApplicable:
		if r.Plugin != nil {
			// The packages it starts have rows of their own.
			break
		}
		text := loc.T(i18n.CheckListsNone)
		if r.Ext.Kind != model.KindSkill {
			text = loc.T(i18n.CheckListsNoPackage)
		}
		none = append(none, CheckRow{Verdict: model.VerdictNone, Label: loc.T(i18n.CheckLabelLists), Lines: []string{text}})
	case check.ListsOff:
		enable := loc.T(i18n.CheckEnableLookups, i18n.Args{
			"settings": loc.T(i18n.SettingsTitle), "lookups": loc.T(i18n.SettingsLookups),
		})
		none = append(none, CheckRow{Verdict: model.VerdictNone, Label: loc.T(i18n.CheckLabelLists), Lines: []string{loc.T(i18n.CheckListsOff), enable}})
	case check.ListsClean:
		ok = append(ok, CheckRow{Verdict: model.VerdictOK, Label: loc.T(i18n.CheckLabelLists), Lines: []string{loc.T(i18n.CheckListsClean)}})
	}
	// Nothing read, nothing to vouch for: a package the registry took down has no "inside" row.
	// A reading that left something out vouches only for what it read.
	names := CheckNameLines(loc, r)
	if len(names) > 0 {
		none = append(none, CheckRow{Verdict: model.VerdictNone, Label: loc.T(i18n.CheckLabelInside), Lines: names})
	}
	// A skill has no clean row: the headline says it, and the row about its text says what was
	// not judged.
	if !inside && len(names) == 0 && !holdsAgentText(r) && (pkg == nil || pkg.Removed == nil) {
		clean := i18n.CheckInsideClean
		if CheckIncomplete(r) {
			clean = i18n.CheckInsideCleanRead
		}
		ok = append(ok, CheckRow{Verdict: model.VerdictOK, Label: loc.T(i18n.CheckLabelInside), Lines: []string{loc.T(clean)}})
	}
	out := append(bad, look...)
	out = append(out, ok...)
	return append(out, none...)
}

// CheckIncomplete reports a check whose reading stopped at a limit or left out something that
// could matter (model.UnreadEntry.CouldChange): what it found nothing in is less than all.
func CheckIncomplete(r *check.Report) bool {
	if r.Truncated {
		return true
	}
	for _, u := range r.Unread {
		if u.CouldChange() {
			return true
		}
	}
	return false
}

// packagePublisher is the line of who published a package: the owner, the age of the package,
// the downloads of the last week and the CI it came through, each when known. "" when none is.
func packagePublisher(loc i18n.Loc, p *check.Publisher, now time.Time) string {
	var parts []string
	if p.Owner != "" {
		parts = append(parts, p.Owner)
	}
	if p.Created != nil {
		parts = append(parts, loc.T(i18n.CheckPackageAge, i18n.Args{"age": Age(loc, *p.Created, now)}))
	}
	if p.Downloads != nil {
		parts = append(parts, Downloads(loc, *p.Downloads))
	}
	if p.CI != "" {
		ci := p.CI
		if ci == "github" {
			ci = "GitHub Actions"
		}
		parts = append(parts, loc.T(i18n.CheckViaCI, i18n.Args{"ci": ci}))
	}
	return strings.Join(parts, " · ")
}

// Downloads words a weekly download count: exact under a thousand, then in thousands and
// millions ("12 тис.", "1,2 млн").
func Downloads(loc i18n.Loc, n int64) string {
	switch {
	case n < 1000:
		return loc.N(i18n.CheckDownloads, int(n))
	case n < 1_000_000:
		return loc.T(i18n.CheckDownloadsK, i18n.Args{"n": n / 1000})
	case n < 10_000_000:
		tenths := n / 100_000
		sep := ","
		if loc.Lang == i18n.EN {
			sep = "."
		}
		v := strconv.FormatInt(tenths/10, 10)
		if tenths%10 != 0 {
			v += sep + strconv.FormatInt(tenths%10, 10)
		}
		return loc.T(i18n.CheckDownloadsM, i18n.Args{"n": v})
	}
	return loc.T(i18n.CheckDownloadsM, i18n.Args{"n": n / 1_000_000})
}

// CalendarDay words a date as "12 жовтня", with the year when it is not the current one, never
// as "сьогодні" (a version "від сьогодні" reads oddly).
func CalendarDay(loc i18n.Loc, t, now time.Time) string {
	t = t.In(now.Location())
	y, m, d := t.Date()
	args := i18n.Args{"day": d, "month": loc.T(i18n.Months[m-1]), "year": y}
	if y == now.Year() {
		return loc.T(i18n.DateDay, args)
	}
	return loc.T(i18n.DateDayYear, args)
}

// previousLine is the line under a fresh-release finding that names the version before it; "" for
// other findings and when the registry named none.
func previousLine(loc i18n.Loc, f model.Finding, now time.Time) string {
	prev := f.Params[checks.ParamPrevious]
	if f.ID != checks.FreshRelease || prev == "" {
		return ""
	}
	if at, err := time.Parse(time.RFC3339, f.Params[checks.ParamPreviousDate]); err == nil {
		return loc.T(i18n.CheckPreviousOn, i18n.Args{"version": prev, "date": CalendarDay(loc, at, now)})
	}
	return loc.T(i18n.CheckPrevious, i18n.Args{"version": prev})
}

// findingLabel is the row a finding belongs to: what the lists say, what the version is, or what
// is inside the files.
func findingLabel(f model.Finding) *i18n.Msg {
	switch f.ID {
	case "known-malicious", "known-vulnerable":
		return i18n.CheckLabelLists
	case "fresh-release", "deprecated", checks.Unpinned:
		return i18n.CheckLabelVersion
	}
	return CheckLabel(f)
}

// CheckMissingLine names the facts that were asked for and not obtained, with why; "" when none.
func CheckMissingLine(loc i18n.Loc, r *check.Report, now time.Time) string {
	if len(r.Missing) == 0 {
		return ""
	}
	parts := make([]string, 0, len(r.Missing))
	var keys string
	for _, m := range r.Missing {
		var fact *i18n.Msg
		switch m.Fact {
		case check.FactKeys:
			keys = loc.T(i18n.CheckMissingKeys)
			continue
		case check.FactPublisher:
			fact = i18n.CheckMissingPublisher
		case check.FactVersion:
			fact = i18n.CheckMissingVersion
		case check.FactDownloads:
			fact = i18n.CheckMissingDownloads
		default:
			fact = i18n.CheckMissingLists
		}
		args := i18n.Args{"service": m.Service}
		var why string
		switch {
		case m.Why == check.WhyRateLimited && !m.Reset.IsZero():
			args["time"] = m.Reset.In(now.Location()).Format("15:04")
			why = loc.T(i18n.CheckWhyLimitedUntil, args)
		case m.Why == check.WhyRateLimited:
			why = loc.T(i18n.CheckWhyLimited, args)
		case m.Why == check.WhyNoConnection:
			why = loc.T(i18n.CheckWhyNoConnection, args)
		case m.Why == check.WhyIncomplete:
			why = loc.T(i18n.CheckWhyIncomplete, args)
		default:
			why = loc.T(i18n.CheckWhyNoAnswer, args)
		}
		parts = append(parts, loc.T(i18n.CheckMissingWhy, i18n.Args{"fact": loc.T(fact), "why": why}))
	}
	if len(parts) == 0 {
		return keys
	}
	line := loc.T(i18n.CheckMissing, i18n.Args{"facts": strings.Join(parts, ", ")})
	if keys != "" {
		line += " " + keys
	}
	return line
}

// CheckWhat is the section "what it will be able to do": what the thing is, what the author says,
// and the sentences of Can.
func CheckWhat(loc i18n.Loc, r *check.Report) []string {
	ext := &r.Ext
	var out []string
	switch p := r.Package; {
	case p != nil && p.Removed != nil:
		// Nothing was downloaded: nothing to say about what it could do.
		return nil
	case p != nil && p.LooksLikeServer:
		out = []string{loc.T(i18n.CheckWhatServer, i18n.Args{"name": ext.Name})}
	case p != nil:
		out = []string{loc.T(i18n.CheckWhatPackage, i18n.Args{"name": ext.Name, "registry": p.Registry})}
	case r.Plugin != nil:
		return pluginWhat(loc, r)
	case r.Server != nil:
		out = []string{loc.T(i18n.CheckWhatServer, i18n.Args{"name": ext.Name})}
		if line := serverLaunchLine(loc, r.Server); line != "" {
			out = append(out, line)
		}
	default:
		// A skill: the sentences of Can say what it is. Its name is said only when it calls
		// itself otherwise than its folder.
		if r.SkillTitle != "" {
			out = []string{loc.T(i18n.CheckSkillTitleFolder, i18n.Args{"name": r.SkillTitle, "folder": ext.Name})}
		}
	}
	if s := AuthorSays(loc, ext.Description); s != "" {
		out = append(out, s)
	}
	if s := dependenciesLine(loc, r.Package); s != "" {
		out = append(out, s)
	}
	for _, l := range Can(loc, ext) {
		if judgesNoText(r) && l.Text == loc.T(i18n.CanSkillText) {
			// The checklist has a row that says it.
			continue
		}
		out = append(out, l.Text)
	}
	return out
}

// pluginWhat is "what it will be able to do" of a plugin: what it brings, each part in a line,
// what the author says, and how the app installs it.
func pluginWhat(loc i18n.Loc, r *check.Report) []string {
	p := r.Plugin
	args := i18n.Args{"name": r.Ext.Name, "app": p.App, "contents": PluginContents(loc, r.Parts)}
	if p.AlsoApp != "" {
		args["app"] = loc.T(i18n.CheckPluginBothApps, i18n.Args{"app": p.App, "other": p.AlsoApp})
	}
	var out []string
	switch {
	case args["contents"] != "":
		out = []string{loc.T(i18n.CheckWhatPlugin, args)}
	case p.HooksNotRead || partsUnknown(r):
		// Hooks or parts purrmit could not read are not "no hooks" or "no parts".
		out = []string{loc.T(i18n.CheckWhatPluginHooks, args)}
	default:
		out = []string{loc.T(i18n.CheckWhatPluginEmpty, args)}
	}
	if s := AuthorSays(loc, r.Ext.Description); s != "" {
		out = append(out, s)
	}
	for i := range r.Parts {
		part := &r.Parts[i]
		what := What(loc, nil, nil, part)
		if part.Kind == model.KindLocalServer && part.Launch != nil {
			what = loc.T(i18n.RowRuns, i18n.Args{"command": env.Redact(checks.MaskLaunch(part.Launch))})
		}
		if what != "" {
			out = append(out, "  "+loc.T(i18n.CheckPluginPart, i18n.Args{"name": part.Name, "what": what})+onlyIn(loc, p, part.ID))
		}
	}
	out = append(out, startSentences(loc, &r.Ext)...)
	if r.Verdict() == model.VerdictBad {
		// No recipe for installing what is advised against.
		return out
	}
	args["app"] = p.App
	source := p.Repo
	if r.Local {
		source = r.Address
	}
	switch {
	case p.Marketplace == "" || source == "":
		out = append(out, loc.T(i18n.CheckPluginNoCatalog, args))
	case p.App == check.PluginCodex:
		out = append(out, loc.T(i18n.CheckPluginCodexInstall, i18n.Args{"source": source}))
	default:
		out = append(out, loc.T(i18n.CheckPluginInstall, i18n.Args{"source": source, "entry": p.Entry, "marketplace": p.Marketplace}))
	}
	return out
}

// onlyIn says that just one of the two apps a plugin is made for takes a part; "" otherwise.
func onlyIn(loc i18n.Loc, p *check.Plugin, id string) string {
	if app := p.Only[id]; app != "" {
		return " " + loc.T(i18n.CheckPluginPartOnly, i18n.Args{"app": app})
	}
	return ""
}

// partsUnknown reports a plugin some of whose files that could be parts were not read: then
// finding no parts in what was read is not finding none.
func partsUnknown(r *check.Report) bool {
	for _, f := range r.Ext.Findings {
		switch f.ID {
		case checks.PartsNotRead, checks.InstructionsNotRead, checks.FileNotRead, checks.ReadCut, checks.ProgramNotRead:
			return true
		}
	}
	return false
}

// serverLaunchLine says why a server found in a repository or a folder was checked by its files and
// not as the package an app would start. A package of another repository is said in the checklist.
func serverLaunchLine(loc i18n.Loc, sv *check.Server) string {
	args := i18n.Args{"name": sv.Package, "registry": sv.Registry, "manifest": sv.Manifest}
	var why string
	switch sv.Launch {
	case check.LaunchRegistryDown:
		return loc.T(i18n.CheckLaunchRegistryDown, args)
	case check.LaunchNoPackage:
		why = loc.T(i18n.CheckLaunchNoPackage, args)
	case check.LaunchUnpublished:
		why = loc.T(i18n.CheckLaunchUnpublished, args)
	case check.LaunchNoRepo:
		why = loc.T(i18n.CheckLaunchNoRepo, args)
	case check.LaunchLocal:
		why = loc.T(i18n.CheckLaunchLocal, args)
	default:
		return ""
	}
	return loc.T(i18n.CheckLaunchUnknown, i18n.Args{"why": why})
}

// CheckClosing supplies the last line for "nothing bad found" and "worth a look".
// It never calls a result "safe" and returns "" when the bad result's choices suffice.
func CheckClosing(loc i18n.Loc, r *check.Report) string {
	switch {
	case r.Verdict() == model.VerdictBad:
		return ""
	case holdsAgentText(r) || ReadFirst(r):
		// The other line quotes a headline that these do not have.
		return loc.T(i18n.CheckClosingRead)
	}
	return loc.T(i18n.CheckClosing)
}

// CheckFailure describes why a check could not finish, with a line per choice for
// a check of several things. now gives the time zone of a reset time.
func CheckFailure(loc i18n.Loc, f *check.Failure, now time.Time) []string {
	f = displayed(f)
	switch f.State {
	case check.StateNotALink:
		return []string{loc.T(i18n.CheckNotALink)}
	case check.StateUnsupported:
		if f.SkillSource {
			return []string{loc.T(i18n.CheckSkillSourceOnly)}
		}
		return []string{loc.T(i18n.CheckUnsupported)}
	case check.StateNotASkillPage:
		return []string{loc.T(i18n.CheckNotASkillPage)}
	case check.StateSkillNotFound:
		return []string{loc.T(i18n.CheckSkillNotFound, i18n.Args{"repo": f.Repo, "skill": f.Skill})}
	case check.StateDemo:
		return []string{loc.T(i18n.CheckDemoOnly), loc.T(i18n.CheckDemoOwn)}
	case check.StateNotYet:
		return []string{loc.T(i18n.CheckKindNotYet)}
	case check.StateNotFound:
		if f.Local != "" {
			return []string{loc.T(i18n.CheckNotFoundFolder, i18n.Args{"path": f.Local})}
		}
		if f.Version != "" {
			return []string{loc.T(i18n.CheckNotFoundVersion, i18n.Args{"registry": f.Registry, "version": f.Version})}
		}
		if f.Registry != "" {
			return []string{loc.T(i18n.CheckNotFoundPackage, i18n.Args{"registry": f.Registry})}
		}
		return []string{loc.T(i18n.CheckNotFound)}
	case check.StateRemoved:
		line := loc.T(i18n.CheckRemoved, i18n.Args{"registry": f.Registry})
		if f.Placeholder {
			line = loc.T(i18n.CheckRemovedPlaceholder)
		}
		if f.ListsOff {
			return []string{line, loc.T(i18n.CheckRemovedListsOff)}
		}
		return []string{line}
	case check.StateNoConnection:
		return []string{loc.T(i18n.CheckNoConnection, i18n.Args{"host": f.Host})}
	case check.StateRateLimited:
		if f.Reset.IsZero() {
			return []string{loc.T(i18n.CheckRateLimitedLater)}
		}
		return []string{loc.T(i18n.CheckRateLimited, i18n.Args{"time": f.Reset.In(now.Location()).Format("15:04")})}
	case check.StateTooLarge:
		if f.Limit == fetch.LimitEntries {
			return []string{loc.T(i18n.CheckTooLargeFiles, i18n.Args{"n": fetch.MaxEntries})}
		}
		return []string{loc.T(i18n.CheckTooLargeBytes, i18n.Args{"n": fetch.MaxUnpackedBytes >> 20})}
	case check.StateNothing:
		if line := NothingUnread(loc, f); line != "" {
			return []string{line}
		}
		if f.Local != "" {
			return []string{withSearchCut(loc, f, loc.T(i18n.CheckNothingFolder, i18n.Args{"path": f.Local})) + after(Unopened(loc, f))}
		}
		return []string{loc.T(i18n.CheckNothing)}
	case check.StateSeveral:
		out := []string{CheckSeveralTitle(loc, f)}
		for _, c := range f.Choices {
			out = append(out, "  "+loc.T(i18n.CheckSeveralChoice, i18n.Args{"link": c.Link}))
		}
		if line := Unopened(loc, f); line != "" {
			out = append(out, line)
		}
		return out
	case check.StateCancelled:
		return []string{loc.T(i18n.CheckCancelled)}
	}
	host := f.Host
	if host == "" {
		host = "github.com"
	}
	return []string{loc.T(i18n.CheckBroken, i18n.Args{"host": host})}
}

// maxShownCells bounds a path, a link or a name a failed check shows: a folder or an archive may
// name things of any length.
const maxShownCells = 160

// shown is a value that came from a link, a folder or an archive, made fit for the terminal:
// one clean line (no control or bidi characters) of at most maxShownCells cells.
func shown(s string) string { return Truncate(sanitize.Line(s), maxShownCells) }

// displayed is a copy of a failure with all visible text sanitized for the terminal:
// the one boundary for the plain output and the interface. The links of its choices stay the
// values to check in f itself; only this copy is for the eye.
func displayed(f *check.Failure) *check.Failure {
	d := *f
	d.Local, d.Repo, d.Skill, d.SameName = shown(f.Local), shown(f.Repo), shown(f.Skill), shown(f.SameName)
	d.Version, d.Registry, d.Host = shown(f.Version), shown(f.Registry), shown(f.Host)
	d.Choices = make([]check.Choice, len(f.Choices))
	for i, c := range f.Choices {
		c.Name, c.Link = shown(c.Name), shown(c.Link)
		d.Choices[i] = c
	}
	return &d
}

// CheckSeveralTitle is the first line of several things: where they are, how many, of which kind;
// or that one name is used several times.
func CheckSeveralTitle(loc i18n.Loc, f *check.Failure) string {
	f = displayed(f)
	line := severalLine(loc, f)
	if f.SameName != "" {
		line = loc.T(i18n.CheckSameName, i18n.Args{"repo": f.Repo, "skill": f.SameName})
	}
	if f.Cut {
		// Before the list the line leads to.
		return loc.N(i18n.CheckSearchCut, fetch.MaxEntries) + " " + line
	}
	return line
}

// after is a sentence that follows another one; "" stays "".
func after(s string) string {
	if s == "" {
		return ""
	}
	return " " + s
}

// withSearchCut adds to the words of a folder whose search stopped at a limit that there may be
// more in it (check.Failure.Cut).
func withSearchCut(loc i18n.Loc, f *check.Failure, line string) string {
	if !f.Cut {
		return line
	}
	return line + " " + loc.N(i18n.CheckSearchCut, fetch.MaxEntries)
}

// severalLine words several things of one place.
func severalLine(loc i18n.Loc, f *check.Failure) string {
	place := loc.T(i18n.CheckPlaceRepo)
	if f.Local != "" {
		place = loc.T(i18n.CheckPlaceFolder)
	}
	msg := i18n.CheckSeveral
	kinds := map[model.Kind]bool{}
	for _, c := range f.Choices {
		kinds[c.Kind] = true
	}
	switch {
	case len(kinds) > 1:
		msg = i18n.CheckSeveralThings
	case kinds[model.KindLocalServer]:
		msg = i18n.CheckSeveralServers
	case kinds[model.KindPlugin]:
		msg = i18n.CheckSeveralPlugins
	}
	return loc.N(msg, len(f.Choices), i18n.Args{"place": place})
}

// Age words how long ago t was, in the largest whole unit: "5 годин", "3 дні", "4 місяці",
// "2 роки".
func Age(loc i18n.Loc, t, now time.Time) string {
	if d := now.Sub(t); d < 60*24*time.Hour {
		return AgeOf(loc, d)
	}
	months := (now.Year()-t.Year())*12 + int(now.Month()-t.Month())
	if now.Day() < t.Day() {
		months--
	}
	if months < 24 {
		return loc.N(i18n.AgeMonths, months)
	}
	return loc.N(i18n.AgeYears, months/12)
}

// AgeOf words a duration under two months: "менше години", "5 годин", "3 дні".
func AgeOf(loc i18n.Loc, d time.Duration) string {
	switch {
	case d < time.Hour:
		return loc.T(i18n.AgeUnderHour)
	case d < checks.FreshReleaseWindow:
		return loc.N(i18n.AgeHours, int(d/time.Hour))
	}
	return loc.N(i18n.AgeDays, int(d/(24*time.Hour)))
}

func shortCommit(c string) string {
	if len(c) > 7 {
		return c[:7]
	}
	return c
}
