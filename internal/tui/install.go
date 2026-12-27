package tui

import (
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// Installing what a check read.
// Step 1 ("Allow?") is the result screen of the check itself: with
// Writer.Install set, its choices become the choices of an install (this file). The folder field
// (install_folder.go), step 2 "where" (install_where.go), the key step (install_keys.go) and Done
// with «Скасувати встановлення» (install_done.go) are screens pushed over it. The interface only
// shows and asks: every plan, write, undo and word of a write state comes through
// Writer.Install, Writer.Undo and Model.write.

// installFlow is one install from a finished check: what step 1 offers and the answers given so
// far. It never holds a typed value: those live in the key step's fields and, from Prepare on, in
// Done (install_done.go).
type installFlow struct {
	report *check.Report
	offer  InstallOffer
	// folder is the folder Installer.Folder returned for «тільки одну папку» / «Вибрати папку»;
	// home is «Дозволити всю домашню папку». Neither: no folder argument.
	folder string
	home   bool
	// anyway: the user said «Так, поставити» to a thing with something bad; sure: that second
	// question is open.
	anyway, sure bool
	// placed: the cursor of step 1 was put where it starts (place).
	placed bool
	// ticks are the apps ticked in step 2, kept across «Назад» to step 1;
	// nil until step 2 was open once.
	ticks map[model.ClientID]bool
}

// newInstallFlow is the flow of a finished check when this build installs; nil otherwise (the
// result stays as the check left it, with the line that installing comes later).
func newInstallFlow(m *Model, r *check.Report) *installFlow {
	w := m.in.Write
	if w == nil || w.Install == nil || w.Install.Offer == nil || r == nil {
		return nil
	}
	return &installFlow{report: r, offer: w.Install.Offer(r)}
}

// choice are the answers of step 1, without any value.
func (f *installFlow) choice() InstallChoice { return InstallChoice{Folder: f.folder, Home: f.home} }

// offers reports that step 1 offers an install.
func (f *installFlow) offers() bool { return f != nil && f.offer.Not == 0 }

// place puts the cursor of step 1 the first time it is drawn: on «Не ставити» where something
// has to be read first (present.ReadFirst), so that Enter pressed twice out of habit installs
// nothing. The page stays at its top (nav.follow is not set): in a window too small for both,
// the first Enter only brings the choice into view.
func (f *installFlow) place(s *checkScreen) {
	if !f.offers() || f.placed {
		return
	}
	f.placed = true
	if present.ReadFirst(s.report) {
		s.n.cursor = max(slices.Index(s.choices(), choiceDont), 0)
	}
}

// The choices of step 1 (they extend checkChoice).
const (
	choiceInstall checkChoice = iota + 32
	choiceOneFolder
	choiceHome
	choiceChoose
	choicePrevious
	choiceDont
	choiceAnyway
	choiceSureNo
	choiceSureYes
)

// choices are the choices of step 1.
func (f *installFlow) choices(v model.Verdict) []checkChoice {
	switch {
	case f.sure:
		return []checkChoice{choiceSureNo, choiceSureYes}
	case v == model.VerdictBad && !f.anyway:
		return []checkChoice{choiceDont, checkChoiceAll, choiceAnyway}
	}
	var out []checkChoice
	switch f.offer.Folders {
	case FolderAskOneOrHome:
		out = append(out, choiceOneFolder, choiceHome)
	case FolderAskRequired:
		out = append(out, choiceChoose)
	default:
		out = append(out, choiceInstall)
	}
	if f.offer.Previous != "" && !f.anyway {
		out = append(out, choicePrevious)
	}
	return append(out, choiceDont)
}

// label words a choice of step 1, and every choice of the check as the check does.
func (s *checkScreen) label(m *Model, c checkChoice) string {
	loc := m.loc
	f := s.flow
	switch c {
	case choiceInstall:
		return loc.T(i18n.InstallGo)
	case choiceOneFolder, choiceChoose:
		if f.folder != "" {
			return loc.T(i18n.InstallOnlyFolder, i18n.Args{"folder": m.tilde(f.folder)})
		}
		if c == choiceChoose {
			return loc.T(i18n.InstallChooseFolder)
		}
		return loc.T(i18n.InstallOneFolder)
	case choiceHome:
		return loc.T(i18n.InstallHome)
	case choicePrevious:
		return previousLabel(m, f.report)
	case choiceDont:
		return loc.T(i18n.InstallDont)
	case choiceAnyway:
		return loc.T(i18n.InstallAnyway)
	case choiceSureNo:
		return loc.T(i18n.InstallSureNo)
	case choiceSureYes:
		return loc.T(i18n.InstallSureYes)
	}
	return choiceLabel(loc, c)
}

// previousLabel is «Поставити попередню, 1.4.1 від 3 серпня»: the release before, dated as the
// check's rows date a release (the registry's facts, else the fresh-release finding's).
func previousLabel(m *Model, r *check.Report) string {
	var version string
	var at *time.Time
	if p := r.Package; p != nil {
		version, at = p.Previous, p.PreviousPublished
	}
	for _, f := range r.Ext.Findings {
		if f.ID != checks.FreshRelease || version != "" {
			continue
		}
		version = f.Params[checks.ParamPrevious]
		if t, err := time.Parse(time.RFC3339, f.Params[checks.ParamPreviousDate]); err == nil {
			at = &t
		}
	}
	version = sanitize.Line(version)
	if at == nil {
		return m.loc.T(i18n.InstallPreviousBare, i18n.Args{"version": version})
	}
	date := present.CalendarDay(m.loc, *at, m.in.Env.Now())
	return m.loc.T(i18n.InstallPrevious, i18n.Args{"version": version, "date": date})
}

// tilde words a folder as the user reads it ("~/Notes").
func (m *Model) tilde(folder string) string {
	if m.in.Env != nil {
		folder = m.in.Env.TildePath(folder)
	}
	return sanitize.Line(folder)
}

// installActivate runs a choice of step 1; handled is false for the choices of the check itself.
func (s *checkScreen) installActivate(m *Model, c checkChoice) (handled bool, cmd tea.Cmd) {
	f := s.flow
	switch c {
	case choiceDont, choiceSureNo:
		if c == choiceSureNo {
			f.sure = false
			s.n.to(0)
			return true, nil
		}
		m.toHome()
	case choiceAnyway:
		f.sure = true
		s.n.to(0)
	case choiceSureYes:
		f.sure, f.anyway = false, true
		s.n.to(0)
		if f.offer.Folders == FolderAskNone {
			// The user said yes twice: no third question before "where".
			return true, m.installWhere(s)
		}
	case choiceInstall:
		f.folder, f.home = "", false
		return true, m.installWhere(s)
	case choiceHome:
		f.folder, f.home = "", true
		return true, m.installWhere(s)
	case choiceOneFolder, choiceChoose:
		m.push(newFolderField(m, s))
	case choicePrevious:
		// The release before is checked first; its result is a step 1 of its own.
		s.text = f.offer.Previous
		return true, m.startCheck(s)
	default:
		return false, nil
	}
	return true, nil
}

// installTail are the lines above the choices of step 1: why nothing is installed, the files of
// a skill that were not read, the second question of a bad thing; that the settings are read again
// while step 2 is on its way; for an input without an installer, the line that installing comes later.
func (s *checkScreen) installTail(m *Model, tw int) []string {
	loc, th := m.loc, m.th
	f := s.flow
	r := s.report
	switch {
	case f.offers() && m.writing():
		// The computer is scanned again before step 2 opens.
		return dimLines(th, wrap(m.waitLine(nil), tw))
	case f == nil:
		return dimLines(th, wrap(loc.T(i18n.CheckInstallLater), tw))
	case f.offer.Not != 0:
		var out []string
		for _, l := range notInstalledLines(m, r, f.offer.Not) {
			out = append(out, wrap(l, tw)...)
		}
		return out
	case f.sure:
		reason := firstBadReason(m, r)
		return boldLines(th, wrap(th.paint(stBad, loc.T(i18n.InstallSure, i18n.Args{"reason": reason})), tw))
	case f.offer.Unread != "" && r.Ext.Kind == model.KindSkill:
		return wrap(loc.T(i18n.InstallUnread, i18n.Args{"files": f.offer.Unread}), tw)
	}
	return nil
}

// notInstalledLines say why a check offers no install (check.NotInstallable).
func notInstalledLines(m *Model, r *check.Report, not check.NotInstallable) []string {
	loc := m.loc
	switch not {
	case check.NotServer:
		return []string{loc.T(i18n.InstallNotServer)}
	case check.NotIncomplete:
		return []string{loc.T(i18n.InstallNotIncomplete)}
	case check.NotPlatformBuild:
		return []string{loc.T(i18n.InstallNotPlatform)}
	case check.NotSourceOnly:
		return []string{loc.T(i18n.InstallNotSourceOnly)}
	case check.NotSkillPaths:
		return []string{loc.T(i18n.InstallNotSkillPaths)}
	case check.NotMalicious:
		return []string{loc.T(i18n.InstallNotMalicious)}
	case check.NotRemoved:
		return []string{loc.T(i18n.InstallNotRemoved)}
	case check.NotLocalServer:
		return []string{loc.T(i18n.InstallNotLocal)}
	case check.NotLaunch:
		var out []string
		if r.NoCommand != 0 {
			out = append(out, loc.T(i18n.InstallNoCommand))
		}
		if !saysLaunch(loc, r) {
			out = append(out, loc.T(i18n.InstallNotLaunch))
		}
		if r.Verdict() != model.VerdictBad {
			out = append(out, loc.T(i18n.InstallNotLaunchFiles))
		}
		return out
	}
	// A plugin: the lines above already name the app's own command.
	return nil
}

// saysLaunch reports that "Що воно зможе" already says the launch was not understood (a server
// found in a repository, present's own line with its reason): the line is not said twice.
func saysLaunch(loc i18n.Loc, r *check.Report) bool {
	head := strings.TrimSuffix(loc.T(i18n.InstallNotLaunch), ".")
	return slices.ContainsFunc(present.CheckWhat(loc, r), func(l string) bool { return strings.HasPrefix(l, head) })
}

// firstBadReason is the first bad reason of the thing, short, as present words it.
func firstBadReason(m *Model, r *check.Report) string {
	now := m.in.Env.Now()
	for _, rs := range r.Ext.Judgement.Reasons {
		if rs.Verdict == model.VerdictBad {
			if t := present.Reason(m.loc, rs, "", now).Short; t != "" {
				return t
			}
		}
	}
	for i := range r.Parts {
		for _, rs := range r.Parts[i].Judgement.Reasons {
			if rs.Verdict == model.VerdictBad {
				if t := present.Reason(m.loc, rs, "", now).Short; t != "" {
					return t
				}
			}
		}
	}
	return present.VerdictWord(m.loc, model.VerdictBad)
}

// headerStep is the right of the header of an install's screen: the address, cut first, then
// "крок 1 з 2".
func (m *Model) headerStep(address string, step *i18n.Msg) string {
	st := m.loc.T(step)
	room := m.contentWidth() - ansi.StringWidth(m.crumbs(page{})) - 2 - present.Width(st) - 2
	if address == "" || room < 4 {
		return m.th.paint(stDim, st)
	}
	return m.th.paint(stDim, m.th.midCut(sanitize.Line(address), room)) + "  " + st
}

// installWhere scans the computer again (step 2 is read from what is there now), then opens
// step 2 over step 1.
func (m *Model) installWhere(s *checkScreen) tea.Cmd {
	f := s.flow
	return m.refresh(func(m *Model, _ error) {
		if !m.onStack(s) || s.flow != f {
			return
		}
		targets := m.in.Write.Install.Targets(f.report, f.choice(), m.inv.Apps)
		m.popTo(s)
		m.push(newWhere(s, targets))
	})
}

// onStack reports that a screen is still open.
func (m *Model) onStack(s screen) bool { return slices.Contains(m.stack, s) }

// popTo closes every screen above s.
func (m *Model) popTo(s screen) {
	if i := slices.Index(m.stack, s); i >= 0 {
		m.stack = m.stack[:i+1]
	}
}

// keysAsked are the variables the key step asks for the ticked apps: a key when an
// app that is not VS Code gets a new entry, a required plain variable when any app gets one. A
// replace keeps the entry's own variables.
func keysAsked(o InstallOffer, ticked []InstallTarget) []check.Key {
	var keyApp, plainApp bool
	for _, t := range ticked {
		if t.State == InstallReplace {
			continue
		}
		plainApp = true
		keyApp = keyApp || t.App != appVSCode
	}
	var out []check.Key
	for _, k := range o.Keys {
		if k.Secret && keyApp || !k.Secret && k.Required && plainApp {
			out = append(out, k)
		}
	}
	return out
}

// The apps the install screens name by their ID.
const (
	appVSCode  model.ClientID = "vscode"
	appDesktop model.ClientID = "claude-desktop"
)

// installPrepare opens Done for the ticked apps with the values typed. Done scans again, plans
// only the apps whose row still reads as in step 2 and writes the plans one after another.
// A value with a character that cannot be in it plans nothing: FailKeyChars, the caller's to say.
func (m *Model) installPrepare(s *checkScreen, ticked []InstallTarget, values map[string]string) (tea.Cmd, error) {
	f := s.flow
	values, ok := cleanValues(values)
	if !ok {
		return nil, &WriteError{Fail: FailKeyChars}
	}
	c := f.choice()
	c.Values = values
	d := newDone(s, c, ticked, nil)
	m.popTo(s)
	m.push(d)
	return d.bind(m), nil
}
