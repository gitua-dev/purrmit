package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// Step 2 of an install, "where": one row per app on this computer, as
// Installer.Targets read them from a scan made when the step opened. A row that can take it has a
// box; the others say why not, dim, aligned under the names. Nothing is ticked unless one row is
// all there is to tick. When no row can take it, the step is the state "already installed"
// (every app that can has the same release) or "nowhere to install".

type whereScreen struct {
	n       nav
	check   *checkScreen
	targets []InstallTarget
	ticked  []bool
	// rows are the indexes of the targets that can be ticked, in the order of the items.
	rows []int
	note Words
}

// whereState is which of its states step 2 is in.
type whereState uint8

const (
	whereTick whereState = iota
	whereAlready
	whereNowhere
)

// The choices of step 2 that follow the rows.
const (
	whereGo = iota
	whereBack
)

func newWhere(s *checkScreen, targets []InstallTarget) *whereScreen {
	w := &whereScreen{check: s, targets: targets, ticked: make([]bool, len(targets))}
	for i, t := range targets {
		if t.Tickable() {
			w.rows = append(w.rows, i)
		}
	}
	if f := s.flow; f != nil && f.ticks != nil {
		// Back in step 2: the apps ticked before stay ticked.
		for _, i := range w.rows {
			w.ticked[i] = f.ticks[targets[i].App]
		}
		if len(w.rows) == 1 && w.ticked[w.rows[0]] {
			w.n.to(1)
		}
		return w
	}
	if len(w.rows) == 1 {
		// One app is offered: it is ticked, and Enter installs.
		w.ticked[w.rows[0]] = true
		w.n.to(1)
	}
	w.keepTicks()
	return w
}

// keepTicks remembers the ticks in the flow of the install.
func (w *whereScreen) keepTicks() {
	f := w.check.flow
	if f == nil {
		return
	}
	f.ticks = map[model.ClientID]bool{}
	for _, i := range w.rows {
		f.ticks[w.targets[i].App] = w.ticked[i]
	}
}

func (w *whereScreen) nav() *nav { return &w.n }

func (w *whereScreen) crumb(m *Model) string { return m.loc.T(i18n.InstallWhereTitle) }

func (w *whereScreen) state() whereState {
	if len(w.rows) > 0 {
		return whereTick
	}
	for _, t := range w.targets {
		if t.State == InstallSame {
			return whereAlready
		}
	}
	return whereNowhere
}

// chosen are the ticked targets, in the order of the rows.
func (w *whereScreen) chosen() []InstallTarget {
	var out []InstallTarget
	for _, i := range w.rows {
		if w.ticked[i] {
			out = append(out, w.targets[i])
		}
	}
	return out
}

func (w *whereScreen) key(m *Model, k tea.KeyPressMsg) (bool, tea.Cmd) {
	if m.writing() {
		return true, nil
	}
	return false, nil
}

func (w *whereScreen) activate(m *Model, i int) tea.Cmd {
	if m.writing() {
		return nil
	}
	switch w.state() {
	case whereAlready:
		if i == 0 {
			w.openCard(m)
			return nil
		}
		m.toHome()
		return nil
	case whereNowhere:
		m.pop()
		return nil
	}
	switch {
	case i < len(w.rows):
		w.ticked[w.rows[i]] = !w.ticked[w.rows[i]]
		w.keepTicks()
		w.note = nil
	case i-len(w.rows) == whereGo:
		ticked := w.chosen()
		if len(ticked) == 0 {
			w.note = Text(i18n.InstallTickOne)
			return nil
		}
		if keys := keysAsked(w.check.flow.offer, ticked); len(keys) > 0 {
			m.push(newKeys(w.check, ticked, keys))
			return nil
		}
		cmd, err := m.installPrepare(w.check, ticked, nil)
		if err != nil {
			fail, path := failOf(err)
			w.note = joinWords(writeFailLines(fail, path, err))
		}
		return cmd
	case i-len(w.rows) == whereBack:
		m.pop()
	}
	return nil
}

// openCard opens the card of the first app that has the same release, as search opens a card.
func (w *whereScreen) openCard(m *Model) {
	for _, t := range w.targets {
		if t.State != InstallSame || t.Record == nil {
			continue
		}
		if ref, ok := m.refOf(t.Record); ok {
			m.open(ScreenCard, ref)
			return
		}
	}
}

// refOf is where a record of the scan on screen is: the same record, or the record of the same app
// with its ID.
func (m *Model) refOf(rec *model.Extension) (extRef, bool) {
	for a := range m.inv.Apps {
		for i := range m.inv.Apps[a].Extensions {
			if e := &m.inv.Apps[a].Extensions[i]; e == rec {
				return extRef{app: a, ext: i}, true
			}
		}
	}
	for a := range m.inv.Apps {
		for i := range m.inv.Apps[a].Extensions {
			if e := &m.inv.Apps[a].Extensions[i]; e.ID == rec.ID && e.Client == rec.Client {
				return extRef{app: a, ext: i}, true
			}
		}
	}
	return extRef{}, false
}

// joinWords is several lines said as one.
func joinWords(lines []Words) Words {
	return func(loc i18n.Loc) string {
		out := make([]string, 0, len(lines))
		for _, l := range lines {
			out = append(out, l(loc))
		}
		return strings.Join(out, " ")
	}
}

// what is the line under the header: the name, the access given, the release.
func (w *whereScreen) what(m *Model) string {
	return installWhat(m, w.check)
}

// installWhat is «notes-sync · тільки папка ~/Notes · версія 1.4.2» (a skill: «коміт 4f2a91c»).
func installWhat(m *Model, s *checkScreen) string {
	loc := m.loc
	f := s.flow
	parts := []string{sanitize.Line(f.offer.Name)}
	switch {
	case f.folder != "":
		parts = append(parts, loc.T(i18n.InstallFolderShort, i18n.Args{"folder": m.tilde(f.folder)}))
	case f.home:
		parts = append(parts, loc.T(i18n.NarrowHome))
	}
	if r := f.report; r.Package != nil && r.Package.Version != "" {
		parts = append(parts, loc.T(i18n.InstallVersion, i18n.Args{"version": sanitize.Line(r.Package.Version)}))
	} else if c := shortCommit(r.Commit); c != "" {
		parts = append(parts, loc.T(i18n.InstallCommit, i18n.Args{"commit": c}))
	}
	return strings.Join(parts, present.Sep)
}

// shortCommit is the seven first characters of a commit, as the check's rows show it.
func shortCommit(c string) string {
	c = sanitize.Line(c)
	if len(c) > 7 {
		return c[:7]
	}
	return c
}

// skill reports that the thing installed is a skill.
func (w *whereScreen) skill() bool { return w.check.report.Ext.Kind == model.KindSkill }

// rowNote is what a row says after the app's name.
func (w *whereScreen) rowNote(m *Model, t InstallTarget) string {
	loc := m.loc
	if t.Fail != nil {
		if t.Fail.Fail == FailLink && w.skill() {
			return loc.T(i18n.InstallRowLinkSkill)
		}
		return failShort(loc, t.Fail.Fail)
	}
	switch t.State {
	case InstallSame:
		switch {
		case w.skill() && t.Off:
			return loc.T(i18n.InstallSameSkillOff)
		case w.skill():
			return loc.T(i18n.InstallSameSkill)
		case t.Off:
			return loc.T(i18n.InstallSameOff)
		}
		return loc.T(i18n.InstallSame)
	case InstallOtherSource:
		return loc.T(i18n.InstallOtherSource)
	case InstallOddForm:
		return loc.T(i18n.InstallOddForm)
	case InstallOccupied:
		return loc.T(i18n.InstallOccupied, i18n.Args{"name": sanitize.Line(w.check.flow.offer.Name)})
	case InstallNoSkills:
		return loc.T(i18n.InstallNoSkills)
	case InstallReadOnly:
		return loc.T(i18n.InstallReadOnly)
	}
	var notes []string
	if t.State == InstallReplace {
		if t.Was != "" {
			notes = append(notes, loc.T(i18n.InstallReplaces, i18n.Args{"version": sanitize.Line(t.Was)}))
		} else {
			notes = append(notes, loc.T(i18n.InstallReplacesUnpinned))
		}
		if f := w.check.flow; f.folder != "" || f.home {
			// A replace keeps the folders of its entry.
			notes = append(notes, loc.T(i18n.InstallFoldersKept))
		}
	}
	if t.Name != "" && t.Name != w.check.flow.offer.Name {
		notes = append(notes, loc.T(i18n.InstallTaken, i18n.Args{"name": sanitize.Line(t.Name), "wanted": sanitize.Line(w.check.flow.offer.Name)}))
	}
	if t.App == appDesktop {
		// Claude Desktop reads its file only at its start.
		notes = append(notes, loc.T(i18n.InstallRestartHint))
	}
	return strings.Join(notes, present.Sep)
}

// failShort is a write state, short, for a row of step 2.
func failShort(loc i18n.Loc, f WriteFail) string {
	switch f {
	case FailProtected:
		return loc.T(i18n.InstallRowProtected)
	case FailLink:
		return loc.T(i18n.InstallRowLink)
	case FailHeld:
		return loc.T(i18n.InstallRowHeld)
	case FailBusy:
		return loc.T(i18n.InstallRowBusy)
	case FailChanged:
		return loc.T(i18n.InstallRowChanged)
	case FailUnsafe:
		return loc.T(i18n.InstallRowUnsafe)
	case FailCmdChars:
		return loc.T(i18n.InstallRowCmdChars)
	}
	return loc.T(i18n.InstallRowOther)
}

func (w *whereScreen) render(m *Model) page {
	loc, th := m.loc, m.th
	tw := min(m.contentWidth(), textWidthMax)
	pg := page{right: m.headerStep("", i18n.InstallStep2), keys: []hint{
		{loc.T(i18n.KeySpace), i18n.KeyTick}, {keyEnter, i18n.KeyConfirm}, {keyEsc, i18n.KeyBack},
	}}
	pg.add(wrap(th.paint(stBold, w.what(m)), tw)...)
	pg.add("")

	st := w.state()
	switch st {
	case whereAlready:
		var apps []string
		for _, t := range w.targets {
			if t.State == InstallSame {
				apps = append(apps, present.AppName(t.App))
			}
		}
		msg := i18n.InstallAlready
		if w.skill() {
			msg = i18n.InstallAlreadySkill
		}
		pg.add(wrap(loc.T(msg, i18n.Args{"name": sanitize.Line(w.check.flow.offer.Name), "apps": present.JoinAnd(loc, apps)}), tw)...)
		pg.add("")
		pg.keys = []hint{{keyArrows, i18n.KeySelect}, {keyEnter, i18n.KeyConfirm}, {keyEsc, i18n.KeyBack}}
	case whereNowhere:
		msg := i18n.InstallNowhere
		if len(w.targets) == 0 {
			msg = i18n.InstallNoApps
		}
		pg.add(wrap(loc.T(msg), tw)...)
		pg.add("")
		pg.keys = []hint{{keyEnter, i18n.KeyConfirm}, {keyEsc, i18n.KeyBack}}
	}

	nameW := 0
	for _, t := range w.targets {
		nameW = max(nameW, present.Width(present.AppName(t.App)))
	}
	const gap = 4
	box := 4 // "[x] "
	noteX := 2 + box + nameW + gap
	item := 0
	for i, t := range w.targets {
		name := th.pad(present.AppName(t.App), nameW)
		note := w.rowNote(m, t)
		notes := wrap(note, max(tw-noteX, 10))
		if note == "" {
			notes = nil
		}
		if t.Tickable() && st == whereTick {
			mark := "[ ] "
			if w.ticked[i] {
				mark = "[x] "
			}
			first := mark + name
			if len(notes) > 0 {
				first += spaces(gap) + th.paint(stDim, notes[0])
			}
			lines := []string{m.button(first, item == w.n.cursor)}
			for _, l := range notes[min(1, len(notes)):] {
				lines = append(lines, spaces(noteX)+th.paint(stDim, l))
			}
			pg.item(lines...)
			item++
			continue
		}
		first := spaces(2+box) + th.paint(stDim, name)
		if len(notes) > 0 {
			first += spaces(gap) + th.paint(stDim, notes[0])
		}
		pg.add(first)
		for _, l := range notes[min(1, len(notes)):] {
			pg.add(spaces(noteX) + th.paint(stDim, l))
		}
	}
	pg.add("")

	start := len(pg.body)
	if w.note != nil {
		pg.add(wrap(th.paint(stLook, w.note(loc)), tw)...)
		pg.add("")
	}
	switch st {
	case whereAlready:
		pg.item(m.button(loc.T(i18n.InstallOpenCard), w.n.cursor == 0))
		pg.item(m.button(loc.T(i18n.CheckToHome), w.n.cursor == 1))
	case whereNowhere:
		pg.item(m.button(loc.T(i18n.AnswerBack), w.n.cursor == 0))
	default:
		label := loc.T(i18n.InstallGo)
		if len(w.chosen()) == 0 {
			label = th.paint(stDim, label)
		}
		pg.item(m.button(label, w.n.cursor == len(w.rows)+whereGo))
		pg.item(m.button(loc.T(i18n.AnswerBack), w.n.cursor == len(w.rows)+whereBack))
	}
	pg.tail = len(pg.body) - start
	return pg
}
