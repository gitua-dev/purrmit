package present

import (
	"github.com/gitua-dev/purrmit/internal/sanitize"
	"slices"
	"strings"
	"time"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// Verdict text includes verdict lines, what a row says by kind, and the
// reasons. The interface and the plain list both call these, so they cannot say different things.

// Mark is the symbol of a verdict, so that nothing is told by colour alone: ✗ ▲ ✓, and
// [x] [!] [v] for a console without Unicode. "" when nobody judged.
func Mark(v model.Verdict, ascii bool) string {
	i := 0
	if ascii {
		i = 1
	}
	switch v {
	case model.VerdictBad:
		return [2]string{"✗", "[x]"}[i]
	case model.VerdictLook:
		return [2]string{"▲", "[!]"}[i]
	case model.VerdictOK:
		return [2]string{"✓", "[v]"}[i]
	}
	return ""
}

// UpdateMark is the symbol of an ordinary update (model.Judgement.Updated): ↑, and [^] for a
// console without Unicode. It stands where a verdict mark would, in a calm colour.
func UpdateMark(ascii bool) string {
	if ascii {
		return "[^]"
	}
	return "↑"
}

// VerdictWord is the name of a verdict ("у порядку", "варто глянути", "погане").
func VerdictWord(loc i18n.Loc, v model.Verdict) string {
	switch v {
	case model.VerdictBad:
		return loc.T(i18n.VerdictBad)
	case model.VerdictLook:
		return loc.T(i18n.VerdictLook)
	case model.VerdictOK:
		return loc.T(i18n.VerdictOK)
	}
	return ""
}

// HomeLine is the one verdict line of the whole computer. It never says "safe", and when not all
// could be read it says so before anything calm.
func HomeLine(loc i18n.Loc, s verdict.Summary) string {
	calm, look := i18n.HomeCalm, i18n.HomeLook
	if s.First {
		calm = i18n.HomeFirst
	}
	pending, incomplete, read := i18n.HomeCalmPending, i18n.HomeCalmIncomplete, i18n.HomeReadCalm
	if s.OffBad > 0 {
		// Something bad is among the turned off: "nothing bad" is said only of what is on.
		calm, look = i18n.HomeCalmOn, i18n.HomeLookOn
		if s.First {
			calm = i18n.HomeFirstOn
		}
		pending, incomplete, read = i18n.HomeCalmPendingOn, i18n.HomeCalmIncompleteOn, i18n.HomeReadCalmOn
	}
	if s.ListPart && s.Bad+s.Kept == 0 {
		rest := loc.T(read)
		if s.Pending || s.Incomplete {
			// The lookups are not over either: their own sentence says what is known so far.
			s.ListPart = false
			rest = HomeLine(loc, s)
		}
		return loc.T(i18n.HomeListPart) + " " + rest
	}
	var parts []string
	switch {
	case s.Bad > 0:
		parts = append(parts, loc.T(i18n.HomeBad, i18n.Args{"n": s.Bad}))
		if s.Kept > 0 {
			parts = append(parts, loc.T(i18n.HomeBadKept, i18n.Args{"n": s.Kept}))
		}
	case s.Kept > 0:
		parts = append(parts, loc.T(i18n.HomeBadKept, i18n.Args{"n": s.Kept}))
	case s.Look > 0 && s.Pending:
		return loc.N(i18n.HomeLookPending, s.Look)
	case s.Look > 0 && s.Incomplete:
		return loc.N(i18n.HomeLookIncomplete, s.Look)
	case s.Look > 0:
		return loc.N(look, s.Look)
	case s.Pending:
		return loc.T(pending)
	case s.Incomplete:
		return loc.T(incomplete)
	default:
		return loc.T(calm)
	}
	if s.Look > 0 {
		parts = append(parts, loc.N(i18n.HomeAndLook, s.Look))
	}
	return strings.Join(parts, " ")
}

// HomeRest is the line under the items ("Решта 57 у порядку.", with the number of what is off); "" when there are no items or
// nothing else is there.
func HomeRest(loc i18n.Loc, s verdict.Summary) string {
	if s.Bad+s.Look+s.Kept == 0 || s.Fine == 0 {
		return ""
	}
	if s.Off > 0 {
		return loc.T(i18n.HomeRestOff, i18n.Args{"n": s.Fine, "off": s.Off})
	}
	return loc.T(i18n.HomeRest, i18n.Args{"n": s.Fine})
}

// HomeLast says what the user last answered about, for the calm home; "" when nothing.
func HomeLast(loc i18n.Loc, s verdict.Summary, now time.Time) string {
	if s.LastAnswered.IsZero() {
		return ""
	}
	return loc.T(i18n.HomeLastLooked, i18n.Args{"name": s.LastName, "date": Day(loc, s.LastAnswered, now)})
}

// AppVerdict is the verdict of an app next to its name ("варто глянути: 3", "у порядку"). ok is
// false for an app with nothing to judge: no extensions and nothing to look at. A switch of the
// app is told and not judged, so it is nothing to judge either.
func AppVerdict(loc i18n.Loc, app *clients.AppResult) (text string, v model.Verdict, ok bool) {
	s := verdict.App(app)
	switch {
	case s.Bad > 0:
		return loc.T(i18n.VerdictBadCount, i18n.Args{"n": s.Bad}), model.VerdictBad, true
	case s.Kept > 0:
		return loc.T(i18n.VerdictKeptCount, i18n.Args{"n": s.Kept}), model.VerdictBad, true
	case s.Look > 0:
		return loc.T(i18n.VerdictLookCount, i18n.Args{"n": s.Look}), model.VerdictLook, true
	case TopLevelCount(app) == 0:
		return "", model.VerdictOK, false
	case s.OffBad > 0:
		return loc.T(i18n.VerdictOKButOff), model.VerdictOK, true
	}
	return loc.T(i18n.VerdictOK), model.VerdictOK, true
}

// Day words a date without the time of day: "сьогодні", "вчора", "4 грудня".
func Day(loc i18n.Loc, t, now time.Time) string {
	t = t.In(now.Location())
	y, m, d := t.Date()
	ny, nm, nd := now.Date()
	today := time.Date(ny, nm, nd, 0, 0, 0, 0, now.Location())
	day := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	switch {
	case day.Equal(today):
		return loc.T(i18n.DateTodayOnly)
	case day.Equal(today.AddDate(0, 0, -1)):
		return loc.T(i18n.DateYesterdayOnly)
	}
	args := i18n.Args{"day": d, "month": loc.T(i18n.Months[m-1]), "year": y}
	if y == ny {
		return loc.T(i18n.DateDay, args)
	}
	return loc.T(i18n.DateDayYear, args)
}

// ReasonText is the wording of one reason behind a verdict.
type ReasonText struct {
	// Short follows the name in a row and on home: no capital, no full stop.
	Short string
	// Lines are the full sentences: what it is, then why it matters or why it may be fine.
	Lines []string
	// repeats is how many of the first lines say no more than Short.
	repeats int
}

// Under are the sentences that stand under Short: those that add to it.
func (t ReasonText) Under() []string { return t.Lines[min(t.repeats, len(t.Lines)):] }

// Reason formats the accompanying reason. A verdict always carries its reason. app is the display name
// of the app the extension belongs to.
func Reason(loc i18n.Loc, r model.Reason, app string, now time.Time) ReasonText {
	switch r.ID {
	case model.ReasonNew:
		return ReasonText{
			Short: loc.T(i18n.ShortNew, i18n.Args{"date": Day(loc, r.Since, now)}),
			Lines: []string{loc.T(i18n.ReasonNew)},
		}
	case model.ReasonChanged:
		return changedText(loc, r)
	}
	if r.Finding == nil {
		return ReasonText{}
	}
	t := Finding(loc, *r.Finding, app)
	return ReasonText{Short: t.Short, Lines: FindingLines(loc, *r.Finding, app)}
}

// NextStep is whether a verdict is followed by what to do about it, and where a thing is turned
// off.
type NextStep uint8

// NextNone adds no step: a trail says it. NextHere is for a thing purrmit can turn off, NextInApp
// for one it cannot, NextBelow for one whose card says how to do it by hand (HowOffHook).
const (
	NextNone NextStep = iota
	NextHere
	NextInApp
	NextBelow
)

// Next says what to do about a verdict; "" for "fine" and for NextNone.
func Next(loc i18n.Loc, v model.Verdict, step NextStep) string {
	if step == NextNone {
		return ""
	}
	switch v {
	case model.VerdictBad:
		return loc.T(i18n.NextBad)
	case model.VerdictLook:
		switch step {
		case NextInApp:
			return loc.T(i18n.NextLookInApp)
		case NextBelow:
			return loc.T(i18n.NextLookBelow)
		}
		return loc.T(i18n.NextLook)
	}
	return ""
}

// eventsShown is how many events a row names before "та ще N".
const eventsShown = 2

// EventWord is one hook event in words; an event nobody described keeps its own name. A tool
// event without a matcher fires for every action and says so.
func EventWord(loc i18n.Loc, ev model.HookEvent) string {
	switch strings.TrimSpace(ev.Matcher) {
	case "", "*", ".*":
		if m := i18n.HookEventEvery[ev.Name]; m != nil {
			return loc.T(m)
		}
	}
	word := ev.Name
	if m := i18n.HookEvents[ev.Name]; m != nil {
		word = loc.T(m)
	}
	// A matcher narrows the event to some tools: say which, in the app's own words.
	if m := strings.TrimSpace(ev.Matcher); m != "" && m != "*" && m != ".*" {
		word += " (" + m + ")"
	}
	return word
}

// EventWords lists the events of a hook in words, each once, in file order.
func EventWords(loc i18n.Loc, events []model.HookEvent) []string {
	var out []string
	seen := map[string]bool{}
	for _, ev := range events {
		w := EventWord(loc, ev)
		if !seen[w] {
			seen[w] = true
			out = append(out, w)
		}
	}
	return out
}

// HookEvents words the events of a hook for a row: "2 події: агент чекає на тебе, агент
// закінчив", and "26 подій: початок сесії, кінець сесії та ще 24" when there are many.
func HookEvents(loc i18n.Loc, events []model.HookEvent) string {
	words := EventWords(loc, events)
	if len(words) == 0 {
		return ""
	}
	shown := strings.Join(words, ", ")
	if len(words) > eventsShown {
		shown = loc.T(i18n.RowEventsMore, i18n.Args{"events": strings.Join(words[:eventsShown], ", "), "n": len(words) - eventsShown})
	}
	return loc.N(i18n.RowHookEvents, len(words), i18n.Args{"events": shown})
}

// hookAction adds the same event summary command-hook rows use.
func hookAction(loc i18n.Loc, ext *model.Extension, action string) string {
	if events := HookEvents(loc, ext.Events); events != "" {
		return loc.T(i18n.RowHookWithEvents, i18n.Args{"action": action, "events": events})
	}
	return action
}

// What describes an extension by its kind: a skill by its text and
// scripts, a server by what it gives or runs, a remote server by its host, a hook by its events,
// a plugin by what it brings, an allow rule by what it allows. Access levels are never part of it.
func What(loc i18n.Loc, e *env.Env, app *clients.AppResult, ext *model.Extension) string {
	switch ext.Kind {
	case model.KindSkill:
		n := 0
		for _, line := range ext.Access {
			if line.Detail.Kind == model.DetailScripts {
				n = len(line.Detail.Values)
			}
		}
		if s := skillUnreadWhat(loc, ext.Bundle, n); s != "" {
			return skillStartsWhat(loc, ext.Starts, s)
		}
		if n == 0 {
			return skillStartsWhat(loc, ext.Starts, loc.T(i18n.RowSkillText))
		}
		return skillStartsWhat(loc, ext.Starts, loc.N(i18n.RowSkillScripts, n))
	case model.KindLocalServer, model.KindDesktopExtension:
		if s := ReferenceSentence(loc, ext); s != "" {
			return strings.TrimSuffix(s, ".")
		}
		if ext.Launch != nil {
			return loc.T(i18n.RowRuns, i18n.Args{"command": LaunchLine(e, ext.Launch)})
		}
		return strings.TrimSpace(ext.Description)
	case model.KindRemoteServer:
		if ext.Remote == nil {
			return ""
		}
		if host := ext.Remote.Host(); host != "" {
			return host
		}
		return Address(ext.Remote)
	case model.KindHook:
		switch {
		case ext.Module:
			return loc.T(i18n.RowHookModule)
		case ext.Handler == model.HandlerHTTP && ext.Remote != nil:
			host := ext.Remote.Host()
			if host == "" {
				host = Address(ext.Remote)
			}
			return hookAction(loc, ext, loc.T(i18n.RowHookHTTP, i18n.Args{"host": host}))
		case ext.Handler == model.HandlerTool:
			return hookAction(loc, ext, loc.T(i18n.RowHookTool, i18n.Args{"tool": ext.HookTool, "server": ext.HookServer}))
		case ext.Handler == model.HandlerPrompt:
			return hookAction(loc, ext, loc.T(i18n.RowHookPrompt))
		case ext.Handler == model.HandlerAgent:
			return hookAction(loc, ext, loc.T(i18n.RowHookAgent))
		case ext.Handler == model.HandlerUnread:
			return loc.T(i18n.RowHookUnread)
		}
		return HookEvents(loc, ext.Events)
	case model.KindPlugin:
		if app != nil {
			if children := Children(app, ext.ID); len(children) > 0 {
				return PluginContents(loc, children)
			}
		}
		// The row omits the raw description even when no plugin parts were found.
		if ext.Client == "opencode" {
			// An OpenCode plugin is a script the app runs itself, with no parts.
			return loc.T(i18n.RowPluginCode)
		}
		return loc.T(i18n.RowPluginNoParts)
	case model.KindAllowRule:
		return loc.T(i18n.RowAllowRule, i18n.Args{"server": ext.Name})
	case model.KindSetting:
		if app != nil {
			if fact := SettingFact(loc, ext, app.Spec.Name); fact != "" {
				return fact
			}
		}
		return loc.T(i18n.RowSetting)
	}
	return ""
}

// RowText is the middle of a list row: the worst open reason when the extension is not fine
// ("запускається при кожній дії агента"), what an ordinary update changed ("оновилось: змінено
// SKILL.md"), else what it is.
func RowText(loc i18n.Loc, e *env.Env, app *clients.AppResult, ext *model.Extension) string {
	j := ext.Judgement
	if j.Updated() {
		return loc.T(i18n.ShortUpdated, i18n.Args{"what": Update(loc, j.Update).What})
	}
	if j.Verdict > model.VerdictOK && len(j.Reasons) > 0 {
		name := ""
		if app != nil {
			name = app.Spec.Name
		}
		if short := Reason(loc, j.Reasons[0], name, e.Now()).Short; short != "" {
			return short
		}
	}
	return What(loc, e, app, ext)
}

// ProjectsSwitched lists, as the user reads them, the projects whose own settings switch a
// record to on (on true) or to off (model.Extension.ProjectSwitches), at most two named and the
// rest counted; "" when there are none.
func ProjectsSwitched(loc i18n.Loc, e *env.Env, ext *model.Extension, on bool) string {
	var list []string
	for _, p := range ext.ProjectSwitches {
		if p.On == on {
			shown := p.Project
			if e != nil {
				shown = e.TildePath(shown)
			}
			list = append(list, sanitize.Line(shown))
		}
	}
	return names(loc, list, 2)
}

// isOn: the record's own state is on (or not known, which the app treats as on).
func isOn(ext *model.Extension) bool {
	return ext.State == model.StateEnabled || ext.State == model.StateUnknown
}

// ProjectsAgainst lists the projects whose own settings switch a record the other way than its
// state (ProjectsSwitched), and whether they turn it on.
func ProjectsAgainst(loc i18n.Loc, e *env.Env, ext *model.Extension) (projects string, on bool) {
	on = !isOn(ext)
	return ProjectsSwitched(loc, e, ext, on), on
}

// RowTail is the right end of a list row, each part only when it applies: the other apps that
// load the same thing, a state that is not "on", and the user's own answer.
func RowTail(loc i18n.Loc, e *env.Env, ext *model.Extension) string {
	var parts []string
	if len(ext.AlsoIn) > 0 {
		names := make([]string, 0, len(ext.AlsoIn))
		for _, id := range ext.AlsoIn {
			names = append(names, AppName(id))
		}
		parts = append(parts, loc.T(i18n.AlsoIn, i18n.Args{"apps": strings.Join(names, ", ")}))
	}
	if len(ext.Copies) > 0 {
		parts = append(parts, loc.T(i18n.CopyIn, i18n.Args{"folders": sanitize.Shown(env.Redact(strings.Join(ext.Copies, ", ")))}))
	}
	bad := ext.Judgement.Off && len(ext.Judgement.Reasons) > 0 && ext.Judgement.Reasons[0].Verdict == model.VerdictBad
	if state := StateTail(loc, ext, bad); state != "" {
		parts = append(parts, state)
	}
	if projects, on := ProjectsAgainst(loc, e, ext); projects != "" {
		msg := i18n.OffInProjects
		if on {
			msg = i18n.OnInProjects
		}
		parts = append(parts, loc.T(msg, i18n.Args{"projects": projects}))
	}
	switch j := ext.Judgement; {
	case j.Kept:
		parts = append(parts, loc.T(i18n.VerdictKept))
	case j.Verdict == model.VerdictOK && !j.Answered.IsZero() && !j.Off:
		parts = append(parts, loc.T(i18n.VerdictConfirmed, i18n.Args{"date": Day(loc, j.Answered, e.Now())}))
	}
	return strings.Join(parts, Sep)
}

// PartOf says which plugin a record is a part of; "" when it stands by itself.
func PartOf(loc i18n.Loc, app *clients.AppResult, ext *model.Extension) string {
	if ext.Parent == "" {
		return ""
	}
	for i := range app.Extensions {
		if owner := &app.Extensions[i]; owner.ID == ext.Parent {
			return loc.T(i18n.RowPartOf, i18n.Args{"plugin": Name(loc, owner)})
		}
	}
	return ""
}

// Name is the name of a record as a screen shows it. A switch of an app has no name of its own
// in any file: its record carries a code, and the words come from the catalog.
func Name(loc i18n.Loc, ext *model.Extension) string {
	if ext.Kind == model.KindSetting && ext.Name == model.SettingBypassMode {
		return loc.T(i18n.SettingBypassTitle)
	}
	if ext.Title != "" {
		// Skills display the name from SKILL.md when it differs from the folder name.
		return loc.T(i18n.CheckSkillTitleFolder, i18n.Args{"name": ext.Title, "folder": ext.Name})
	}
	return ext.Name
}

// ItemName is the name an item is called by on home and at the top of the plain list: the
// extension's name, and for a switch of an app the app itself.
func ItemName(app *clients.AppResult, ext *model.Extension) string {
	if ext.Kind == model.KindSetting {
		return app.Spec.Name
	}
	return ext.Name
}

// changedText formats a changed reason. With per-file digests it names the changed
// files in the reason line and in the short text if only files changed.
func changedText(loc i18n.Loc, r model.Reason) ReasonText {
	var short, what []string
	for _, f := range r.Changed {
		m := i18n.ChangedFields[f]
		if m == nil {
			continue
		}
		short = append(short, loc.T(i18n.ShortChangedFields[f]))
		if f != "files" || r.Files == nil {
			what = append(what, loc.T(m))
		}
	}
	out := ReasonText{Short: strings.Join(short, ", "), repeats: 1}
	if len(what) > 0 {
		out.Lines = append(out.Lines, loc.T(i18n.ReasonChanged, i18n.Args{"what": strings.Join(what, ", ")}))
	}
	if fc := r.Files; fc != nil {
		files, line := fileParts(loc, fc, 5), i18n.ReasonFilesAlso
		if len(what) == 0 {
			line = i18n.ReasonFilesOnly
			if named := append(slices.Clone(fc.Changed), fc.Added...); len(named) > 0 {
				out.Short = loc.N(i18n.ShortFilesChanged, len(named), i18n.Args{"names": names(loc, named, 3)})
			} else {
				out.Short = loc.N(i18n.ShortFilesRemoved, fc.Removed)
			}
		}
		out.Lines = append(out.Lines, loc.T(line, i18n.Args{"parts": files}))
	}
	if r.Unread {
		out.Lines = append(out.Lines, loc.T(i18n.ReasonUpdateNotRead))
	}
	return out
}

// HomeUpdated is the line of the ordinary updates under the verdict of the computer; "" when
// there are none.
func HomeUpdated(loc i18n.Loc, s verdict.Summary) string {
	if s.Updated == 0 {
		return ""
	}
	return loc.T(i18n.HomeUpdated, i18n.Args{"n": s.Updated})
}

// UpdateText is the wording of an ordinary update (model.Judgement.Update).
type UpdateText struct {
	// What names what changed, for a row: no capital, no full stop ("нова версія, змінено
	// SKILL.md"). At most three file names per kind of change.
	What string
	// Lines are the full sentences of the card: the new version and the files, up to five names
	// per kind of change.
	Lines []string
}

// Update formats an ordinary update. Files without a digest per file in the memory are told
// without their names.
func Update(loc i18n.Loc, r *model.Reason) UpdateText {
	if r == nil {
		return UpdateText{}
	}
	var what, line []string
	if slices.Contains(r.Changed, "version") {
		what = append(what, loc.T(i18n.UpdateNewVersion))
		line = append(line, loc.T(i18n.UpdateVersionLine))
	}
	if slices.Contains(r.Changed, "files") {
		if short, long := fileParts(loc, r.Files, 3), fileParts(loc, r.Files, 5); short != "" {
			what = append(what, short)
			line = append(line, loc.T(i18n.ReasonFilesOnly, i18n.Args{"parts": long}))
		} else {
			what = append(what, loc.T(i18n.UpdateFilesUnnamed))
			line = append(line, loc.T(i18n.UpdateFilesUnnamedLine))
		}
	}
	return UpdateText{What: strings.Join(what, ", "), Lines: []string{strings.Join(line, " ")}}
}

// fileParts names what changed among the files ("змінено a.md, додано b.md, прибрано 1 файл"),
// at most limit names per kind of change; "" when nothing can be named.
func fileParts(loc i18n.Loc, fc *model.FileChange, limit int) string {
	if fc == nil {
		return ""
	}
	var parts []string
	if len(fc.Changed) > 0 {
		parts = append(parts, loc.T(i18n.FilesPartChanged, i18n.Args{"names": names(loc, fc.Changed, limit)}))
	}
	if len(fc.Added) > 0 {
		parts = append(parts, loc.T(i18n.FilesPartAdded, i18n.Args{"names": names(loc, fc.Added, limit)}))
	}
	if fc.Removed > 0 {
		parts = append(parts, loc.N(i18n.FilesPartRemoved, fc.Removed))
	}
	return strings.Join(parts, ", ")
}

// names joins file names, at most limit of them, the rest counted ("SKILL.md, a.md і ще 2").
func names(loc i18n.Loc, list []string, limit int) string {
	if len(list) <= limit {
		return strings.Join(list, ", ")
	}
	return loc.T(i18n.NamesAndMore, i18n.Args{"names": strings.Join(list[:limit], ", "), "n": len(list) - limit})
}
