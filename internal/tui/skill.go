package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// The agent skill.
// While the offer is open (skillOffer), Overview ends with the group `ПОРАДА`, one row that opens
// the skill screen; the settings row `Скіл для агентів` opens it too and says where the skill is.
// The screen lists every app found with where it stands: the apps it can go into with a tick, the
// others with why not. «Додати скіл» plans the ticked rows through Writer.Skill and writes the
// plans one after another (Model.write: a scan after each); «Прибрати» and «Оновити» ask first,
// like a card before a folder moves. The screen never touches a file itself.

// skillTextW is the measure of the two paragraphs: the width they are broken at
// so the screen reads the same on every terminal wide enough.
const skillTextW = 67

// skillNameGap is the gap between an app's name and the note of a row without a tick.
const skillNameGap = 6

// skillFolder is the skill's name, said when no record of it is at hand (a folder gone since the
// scan).
const skillFolder = "purrmit-check"

// skillWriter is the seam of the agent skill; nil when this build does not offer it.
func (m *Model) skillWriter() *SkillWriter {
	if m.in.Write == nil || m.in.Write.Skill == nil || m.in.Write.Skill.Targets == nil {
		return nil
	}
	return m.in.Write.Skill
}

// skillCache keeps the targets of the scan on screen: they are read for every frame of Overview
// and the settings, and computed once per scan (dropped where twins are).
type skillCache struct {
	ok      bool
	targets []SkillTarget
}

// skillTargets are where every app on this computer stands with the skill, read from the scan on
// screen; nil without the seam.
func (m *Model) skillTargets() []SkillTarget {
	sw := m.skillWriter()
	if sw == nil {
		return nil
	}
	if !m.skills.ok {
		m.skills = skillCache{ok: true, targets: sw.Targets(m.inv.Apps)}
	}
	return m.skills.targets
}

// skillOffer is the rule of agentskill.Offer, read from the targets: not answered yet, no
// app has the skill, and an app it can go into is here.
func (m *Model) skillOffer() bool {
	if m.settings.SkillOffer || m.skillWriter() == nil {
		return false
	}
	can := false
	for _, t := range m.skillTargets() {
		switch t.State {
		case SkillAdded, SkillStale:
			return false
		case SkillMissing:
			can = true
		}
	}
	return can
}

// answerSkillOffer answers the offer for good: «Не зараз», or a skill written.
func (m *Model) answerSkillOffer() {
	if m.settings.SkillOffer {
		return
	}
	m.settings.SkillOffer = true
	m.saveSettings()
}

// openSkill opens the skill screen (the row of Overview, the settings row) and scans again: the
// rows are read from a fresh scan (SkillWriter). Without the seam it only says so.
func (m *Model) openSkill() tea.Cmd {
	if m.skillWriter() == nil {
		m.flash = Text(i18n.SkillNotOfferedFlash)
		return nil
	}
	m.open(ScreenSkill, nil)
	return m.refresh(func(*Model, error) {})
}

// skillStateIn is the value of the settings row: the apps with the skill, the apps with it gone
// stale, or none.
func (m *Model) skillStateIn() string {
	loc := m.loc
	if m.skillWriter() == nil {
		return loc.T(i18n.SkillNotOffered)
	}
	var added, stale []string
	for _, t := range m.skillTargets() {
		switch t.State {
		case SkillAdded:
			added = append(added, present.AppName(t.App))
		case SkillStale:
			stale = append(stale, present.AppName(t.App))
		}
	}
	var parts []string
	if len(added) > 0 {
		parts = append(parts, loc.T(i18n.SkillAddedIn, i18n.Args{"apps": strings.Join(added, ", ")}))
	}
	if len(stale) > 0 {
		parts = append(parts, loc.T(i18n.SkillStaleIn, i18n.Args{"apps": strings.Join(stale, ", ")}))
	}
	if len(parts) == 0 {
		return loc.T(i18n.SkillNone)
	}
	return strings.Join(parts, present.Sep)
}

// skillPreview is the pane of the row on Overview: what the skill does.
func (m *Model) skillPreview(w int) []string {
	loc, th := m.loc, m.th
	out := []string{th.paint(stBold, th.truncate(loc.T(i18n.SettingsSkill), w)), ""}
	out = append(out, wrap(loc.T(i18n.SkillAbout), w)...)
	return append(out, "", th.paint(stKey, keyEnter)+" "+th.paint(stDim, loc.T(i18n.KeyOpen)))
}

// skillRow is the one row of the group `ПОРАДА`.
func (m *Model) skillRow() row {
	return row{name: m.loc.T(i18n.SettingsSkill), text: m.loc.T(i18n.SkillRowNote), dim: true}
}

// skillOp is an action of the screen.
type skillOp uint8

const (
	skillOpAdd skillOp = iota + 1
	skillOpRemove
	// skillOpUpdate is «Оновити»: the stale folder removed, a scan, the skill added.
	skillOpUpdate
)

// skillJob is one write of an action, for one app.
type skillJob struct {
	app  model.ClientID
	op   skillOp
	plan *Plan
	err  error
	// half: the remove that starts an update; its success is said by the add after it.
	half bool
	// later: the add of an update, planned only once the remove before it is written and the
	// scan after it is on screen (the app then reads SkillMissing).
	later bool
}

// skillDone is an app an action reached.
type skillDone struct {
	app     model.ClientID
	restart restart
}

// skillFail is an app an action did not reach, with the lines that say why.
type skillFail struct {
	app   model.ClientID
	op    skillOp
	fail  WriteFail
	lines []Words
}

// retryable: the write can simply be tried again (changed, busy, held).
func (f skillFail) retryable() bool {
	return f.fail == FailChanged || f.fail == FailBusy || f.fail == FailHeld
}

// skillAsk is the question before a remove or an update, with the jobs a yes runs.
type skillAsk struct {
	op    skillOp
	lines []Words
	yes   *i18n.Msg
	jobs  []skillJob
}

type skillScreen struct {
	n nav
	// settings: opened from the settings; the last choice reads «Назад» there.
	settings bool
	targets  []SkillTarget
	// off are the apps the user unticked; every other SkillMissing row is ticked.
	off map[model.ClientID]bool
	// rows are the indexes of the targets that can be ticked, in the order of the items.
	rows []int

	ask  *skillAsk
	busy bool
	// op is the action whose result is on screen (0: none yet); pending the writes left of it.
	op      skillOp
	pending []skillJob
	done    []skillDone
	failed  []skillFail
	// name is the name of the skill as the records and the plans give it.
	name string
}

func newSkill(m *Model) *skillScreen {
	s := &skillScreen{settings: m.section == secSettings, off: map[model.ClientID]bool{}}
	s.read(m)
	// The first choice is selected: Enter adds the skill to the ticked apps.
	s.n.cursor = len(s.rows)
	return s
}

// read takes the targets of the scan on screen.
func (s *skillScreen) read(m *Model) {
	s.targets = slices.Clone(m.skillTargets())
	s.rows = s.rows[:0]
	for i, t := range s.targets {
		if t.State == SkillMissing {
			s.rows = append(s.rows, i)
		}
		// Only purrmit's own folder names the skill: a folder of the user's (SkillOccupied) may
		// carry any name in its text.
		if t.Record != nil && t.Record.Name != "" && (t.State == SkillAdded || t.State == SkillStale) {
			s.name = sanitize.Line(t.Record.Name)
		}
	}
}

// skillName is the skill's name for a sentence.
func (s *skillScreen) skillName() string {
	if s.name != "" {
		return s.name
	}
	return skillFolder
}

func (s *skillScreen) nav() *nav { return &s.n }

func (s *skillScreen) crumb(m *Model) string { return m.loc.T(i18n.SettingsSkill) }

// rebind reads the rows again from a new scan; the cursor stays on its row or its choice.
func (s *skillScreen) rebind(m *Model, _ inventory.Inventory) bool {
	var app model.ClientID
	choice := -1
	if s.ask == nil && !s.busy {
		if s.n.cursor >= 0 && s.n.cursor < len(s.rows) {
			app = s.targets[s.rows[s.n.cursor]].App
		} else {
			choice = s.n.cursor - len(s.rows)
		}
	}
	s.read(m)
	switch {
	case app != "":
		s.n.cursor = len(s.rows)
		for i, r := range s.rows {
			if s.targets[r].App == app {
				s.n.cursor = i
			}
		}
	case choice >= 0:
		s.n.cursor = len(s.rows) + min(choice, max(len(s.choices(m))-1, 0))
	}
	return true
}

// chosen are the ticked rows, in their order.
func (s *skillScreen) chosen() []SkillTarget {
	var out []SkillTarget
	for _, i := range s.rows {
		if !s.off[s.targets[i].App] {
			out = append(out, s.targets[i])
		}
	}
	return out
}

func (s *skillScreen) has(states ...SkillState) bool {
	return slices.ContainsFunc(s.targets, func(t SkillTarget) bool { return slices.Contains(states, t.State) })
}

// The choices of the screen.
const (
	skillChAdd = iota
	skillChUpdate
	skillChRemove
	skillChBack
	skillChRetry
	skillChYes
	skillChNo
)

type skillChoice struct {
	what int
	app  model.ClientID
	op   skillOp
}

// choices are the lines under the rows: the question's two answers while it is open; else the
// retries of what a held file stopped, «Додати скіл» while a tick is on, «Оновити» with a stale
// row, «Прибрати» with an added or stale one, and «Не зараз» (the offer open, from Overview) or
// «Назад».
func (s *skillScreen) choices(m *Model) []skillChoice {
	switch {
	case s.busy:
		return nil
	case s.ask != nil:
		return []skillChoice{{what: skillChYes}, {what: skillChNo}}
	}
	var out []skillChoice
	for _, f := range s.failed {
		if f.retryable() {
			out = append(out, skillChoice{what: skillChRetry, app: f.app, op: f.op})
		}
	}
	if len(s.chosen()) > 0 {
		out = append(out, skillChoice{what: skillChAdd})
	}
	if s.has(SkillStale) {
		out = append(out, skillChoice{what: skillChUpdate})
	}
	if s.has(SkillAdded, SkillStale) {
		out = append(out, skillChoice{what: skillChRemove})
	}
	return append(out, skillChoice{what: skillChBack})
}

// notNow: the last choice is «Не зараз», which answers the offer.
func (s *skillScreen) notNow(m *Model) bool { return !s.settings && m.skillOffer() }

func (s *skillScreen) label(m *Model, c skillChoice) string {
	loc := m.loc
	switch c.what {
	case skillChAdd:
		return loc.T(i18n.SkillAdd)
	case skillChUpdate:
		return loc.T(i18n.SkillUpdate)
	case skillChRemove:
		return loc.T(i18n.ActionRemove)
	case skillChRetry:
		return loc.T(i18n.InstallRetryFor, i18n.Args{"app": present.AppName(c.app)})
	case skillChYes:
		return loc.T(s.ask.yes)
	case skillChNo:
		return loc.T(i18n.GoCancel)
	}
	if s.notNow(m) {
		return loc.T(i18n.SkillNotNow)
	}
	return loc.T(i18n.AnswerBack)
}

// items is the number of rows that take the cursor before the choices: none while the question
// is open or a write runs.
func (s *skillScreen) items() int {
	if s.ask != nil || s.busy {
		return 0
	}
	return len(s.rows)
}

func (s *skillScreen) key(m *Model, k tea.KeyPressMsg) (bool, tea.Cmd) {
	if s.busy {
		// Keys wait while a write runs, as on a card.
		return true, nil
	}
	switch k.String() {
	case "esc", "left", "h", "backspace":
		if s.ask != nil {
			s.closeAsk()
			return true, nil
		}
	}
	return false, nil
}

func (s *skillScreen) activate(m *Model, i int) tea.Cmd {
	if s.busy || m.writing() {
		return nil
	}
	if i < s.items() {
		app := s.targets[s.rows[i]].App
		s.off[app] = !s.off[app]
		return nil
	}
	ch := s.choices(m)
	i -= s.items()
	if i < 0 || i >= len(ch) {
		return nil
	}
	switch c := ch[i]; c.what {
	case skillChAdd:
		return s.add(m)
	case skillChUpdate:
		return s.askFor(m, skillOpUpdate)
	case skillChRemove:
		return s.askFor(m, skillOpRemove)
	case skillChRetry:
		return s.retry(m, c.app, c.op)
	case skillChYes:
		return s.goOn(m)
	case skillChNo:
		s.closeAsk()
	case skillChBack:
		s.back(m)
	}
	return nil
}

// back is «Не зараз» (the offer is answered, Overview without the group) or «Назад».
func (s *skillScreen) back(m *Model) {
	if s.notNow(m) {
		m.answerSkillOffer()
		m.enter(secOverview)
		return
	}
	m.pop()
}

// start begins an action: the result of the one before is dropped.
func (s *skillScreen) start(op skillOp) {
	s.op, s.busy = op, true
	s.done, s.failed, s.pending = nil, nil, nil
}

// add is «Додати скіл»: the ticked rows planned, the plans written one after another.
func (s *skillScreen) add(m *Model) tea.Cmd {
	ticked := s.chosen()
	if len(ticked) == 0 {
		return nil
	}
	s.start(skillOpAdd)
	s.pending = s.prepare(m, ticked, skillOpAdd)
	return s.next(m)
}

// prepare plans the add into the rows, one job per app; an error of the whole fails each.
func (s *skillScreen) prepare(m *Model, rows []SkillTarget, op skillOp) []skillJob {
	inst, err := m.skillWriter().Prepare(rows)
	if err == nil && inst == nil {
		err = &WriteError{Fail: FailOther}
	}
	var jobs []skillJob
	if err != nil {
		for _, t := range rows {
			jobs = append(jobs, skillJob{app: t.App, op: op, err: err})
		}
		return jobs
	}
	for _, a := range inst.Apps {
		if a.Name != "" {
			s.name = sanitize.Line(a.Name)
		}
		jobs = append(jobs, skillJob{app: a.App, op: op, plan: a.Plan, err: a.Err})
	}
	return jobs
}

// askFor plans «Прибрати» of every added or stale row, or «Оновити» of every stale one, and asks
// the card's question before a folder moves. When nothing could be planned, the result says why
// at once.
func (s *skillScreen) askFor(m *Model, op skillOp) tea.Cmd {
	sw := m.skillWriter()
	var jobs []skillJob
	var apps []string
	team := false
	for _, t := range s.targets {
		if t.State != SkillStale && (op == skillOpUpdate || t.State != SkillAdded) {
			continue
		}
		plan, err := sw.Remove(t)
		if err == nil && plan == nil {
			err = &WriteError{Fail: FailOther}
		}
		jobs = append(jobs, skillJob{app: t.App, op: op, plan: plan, err: err, half: op == skillOpUpdate})
		if op == skillOpUpdate {
			jobs = append(jobs, skillJob{app: t.App, op: op, later: true})
		}
		if err == nil {
			apps = append(apps, present.AppName(t.App))
			team = team || plan.Team
		}
	}
	if len(apps) == 0 {
		s.start(op)
		s.pending = jobs
		return s.next(m)
	}
	var lines []Words
	if team {
		lines = append(lines, Text(i18n.AskTeam))
	}
	args := i18n.Args{"name": s.skillName()}
	if op == skillOpUpdate {
		s.ask = &skillAsk{op: op, jobs: jobs, yes: i18n.SkillUpdate}
		lines = append(lines, func(loc i18n.Loc) string {
			return loc.T(i18n.SkillAskUpdate, i18n.Args{"name": args["name"], "apps": present.JoinAnd(loc, apps)})
		})
	} else {
		s.ask = &skillAsk{op: op, jobs: jobs, yes: i18n.GoRemove}
		lines = append(lines, func(loc i18n.Loc) string {
			return loc.T(i18n.AskRemove, i18n.Args{"name": args["name"], "app": present.JoinAnd(loc, apps)})
		})
	}
	s.ask.lines = append(lines, Text(i18n.AskRemoveKeep))
	s.n.to(askCursor(s.ask.yes))
	return nil
}

// closeAsk is the no to the question: nothing is written.
func (s *skillScreen) closeAsk() {
	s.ask = nil
	s.n.to(len(s.rows))
}

// goOn is the yes to the question.
func (s *skillScreen) goOn(m *Model) tea.Cmd {
	ask := s.ask
	s.ask = nil
	s.start(ask.op)
	s.pending = ask.jobs
	return s.next(m)
}

// retry scans again and runs the action once more for one app, from where its row stands now.
func (s *skillScreen) retry(m *Model, app model.ClientID, op skillOp) tea.Cmd {
	s.failed = slices.DeleteFunc(s.failed, func(f skillFail) bool { return f.app == app })
	s.op, s.busy = op, true
	cmd := m.refresh(func(m *Model, _ error) {
		s.pending = s.again(m, app, op)
		m.then = s.next(m)
	})
	if cmd == nil {
		s.fail(app, op, &WriteError{Fail: FailBusy})
		s.finish(m)
	}
	return cmd
}

// again are the jobs of a retry, by where the app's row stands in the scan on screen.
func (s *skillScreen) again(m *Model, app model.ClientID, op skillOp) []skillJob {
	t, ok := s.target(m, app)
	switch {
	case !ok:
	case op == skillOpAdd && t.State == SkillMissing:
		return s.prepare(m, []SkillTarget{t}, op)
	case op == skillOpRemove && (t.State == SkillAdded || t.State == SkillStale):
		plan, err := m.skillWriter().Remove(t)
		return []skillJob{{app: app, op: op, plan: plan, err: err}}
	case op == skillOpUpdate && t.State == SkillStale:
		plan, err := m.skillWriter().Remove(t)
		return []skillJob{{app: app, op: op, plan: plan, err: err, half: true}, {app: app, op: op, later: true}}
	case op == skillOpUpdate && t.State == SkillMissing:
		// The remove went through before; the add is what is left.
		return []skillJob{{app: app, op: op, later: true}}
	}
	return []skillJob{{app: app, op: op, err: &WriteError{Fail: FailMoved}}}
}

// target is the row of app in the scan on screen.
func (s *skillScreen) target(m *Model, app model.ClientID) (SkillTarget, bool) {
	for _, t := range m.skillTargets() {
		if t.App == app {
			return t, true
		}
	}
	return SkillTarget{}, false
}

// next writes the next job; once none is left, the action is through.
func (s *skillScreen) next(m *Model) tea.Cmd {
	for len(s.pending) > 0 {
		job := s.pending[0]
		s.pending = s.pending[1:]
		if job.later {
			if slices.ContainsFunc(s.failed, func(f skillFail) bool { return f.app == job.app }) {
				// The remove before it failed: the old folder is still there.
				continue
			}
			job = s.laterAdd(m, job)
		}
		if job.err != nil || job.plan == nil {
			s.fail(job.app, job.op, job.err)
			continue
		}
		plan := job.plan
		cmd := m.write(plan, func(m *Model, err error) {
			switch {
			case err != nil:
				s.fail(job.app, job.op, err)
			case !job.half:
				r := restartOf(plan)
				if job.op == skillOpRemove {
					r = r.stopping()
				}
				s.ok(job.app, r)
			}
			m.then = s.next(m)
		})
		if cmd != nil {
			return cmd
		}
		s.fail(job.app, job.op, &WriteError{Fail: FailBusy})
	}
	s.finish(m)
	if slices.ContainsFunc(s.failed, func(f skillFail) bool { return f.fail == FailGone }) {
		// The folder is not where the scan saw it: the rows are read again, as the line says.
		return m.refresh(func(*Model, error) {})
	}
	return nil
}

// laterAdd plans the add of an update from the scan after its remove.
func (s *skillScreen) laterAdd(m *Model, job skillJob) skillJob {
	t, ok := s.target(m, job.app)
	switch {
	case !ok:
		job.err = &WriteError{Fail: FailMoved}
	case t.State != SkillMissing:
		job.err = &WriteError{Fail: FailExists}
	default:
		jobs := s.prepare(m, []SkillTarget{t}, job.op)
		if len(jobs) == 0 {
			job.err = &WriteError{Fail: FailOther}
			return job
		}
		job.plan, job.err = jobs[0].plan, jobs[0].err
	}
	return job
}

func (s *skillScreen) ok(app model.ClientID, restart restart) {
	s.failed = slices.DeleteFunc(s.failed, func(f skillFail) bool { return f.app == app })
	s.done = slices.DeleteFunc(s.done, func(d skillDone) bool { return d.app == app })
	s.done = append(s.done, skillDone{app: app, restart: restart})
}

func (s *skillScreen) fail(app model.ClientID, op skillOp, err error) {
	if err == nil {
		err = &WriteError{Fail: FailOther}
	}
	f, path := failOf(err)
	lines := writeFailLines(f, path, err)
	if f == FailGone {
		lines = []Words{Text(i18n.FailGone, i18n.Args{"name": s.skillName()})}
	}
	s.failed = slices.DeleteFunc(s.failed, func(x skillFail) bool { return x.app == app })
	s.failed = append(s.failed, skillFail{app: app, op: op, fail: f, lines: lines})
}

// finish ends the writes. An add that reached an app answers the offer.
func (s *skillScreen) finish(m *Model) {
	s.busy = false
	s.pending = nil
	if len(s.done) > 0 && (s.op == skillOpAdd || s.op == skillOpUpdate) {
		m.answerSkillOffer()
	}
	s.n.to(len(s.rows))
}

func (s *skillScreen) render(m *Model) page {
	loc, th := m.loc, m.th
	tw := min(m.contentWidth(), skillTextW)
	pg := page{keys: []hint{
		{loc.T(i18n.KeySpace), i18n.KeyTick}, {keyArrows, i18n.KeySelect}, {keyEnter, i18n.KeyConfirm}, {keyEsc, i18n.KeyBack},
	}}
	if len(s.rows) == 0 || s.ask != nil {
		pg.keys = pg.keys[1:]
	}
	pg.add(wrap(loc.T(i18n.SkillAbout), tw)...)
	pg.add("")
	pg.add(wrap(loc.T(i18n.SkillNotALock), tw)...)
	pg.add("")
	s.renderRows(m, &pg)
	pg.add("")

	start := len(pg.body)
	rw := min(m.contentWidth(), textWidthMax)
	switch {
	case s.busy:
		pg.keys = nil
		pg.add(th.paint(stDim, loc.T(i18n.SkillWriting)))
		pg.tail = len(pg.body) - start
		return pg
	case s.ask != nil:
		for _, l := range s.ask.lines {
			pg.add(wrap(th.paint(stBold, l(loc)), rw)...)
		}
	default:
		if lines := s.result(m); len(lines) > 0 {
			pg.add(lines...)
			pg.add("")
		}
	}
	for i, c := range s.choices(m) {
		pg.item(m.button(th.truncate(s.label(m, c), max(rw-2, 1)), s.items()+i == s.n.cursor))
	}
	pg.tail = len(pg.body) - start
	return pg
}

// renderRows draws one row per app: a box for an app the skill can go into, the note
// of why not for the others, aligned under the names.
func (s *skillScreen) renderRows(m *Model, pg *page) {
	loc, th := m.loc, m.th
	tw := min(m.contentWidth(), textWidthMax)
	nameW := 0
	for _, t := range s.targets {
		nameW = max(nameW, present.Width(present.AppName(t.App)))
	}
	const box = 4 // "[x] "
	noteX := 2 + box + nameW + skillNameGap
	item := 0
	for _, t := range s.targets {
		name := th.pad(present.AppName(t.App), nameW)
		if t.State == SkillMissing {
			mark := "[x] "
			if s.off[t.App] {
				mark = "[ ] "
			}
			line := mark + strings.TrimRight(name, " ")
			if s.items() > 0 {
				pg.item(m.button(line, item == s.n.cursor))
			} else {
				pg.add("  " + line)
			}
			item++
			continue
		}
		notes := wrap(skillNote(loc, t.State), max(tw-noteX, 10))
		first := spaces(2+box) + th.paint(stDim, name)
		if len(notes) > 0 {
			first += spaces(skillNameGap) + th.paint(stDim, notes[0])
		}
		pg.add(first)
		for _, l := range notes[min(1, len(notes)):] {
			pg.add(spaces(noteX) + th.paint(stDim, l))
		}
	}
}

// skillNote is what a row without a tick says.
func skillNote(loc i18n.Loc, st SkillState) string {
	switch st {
	case SkillAdded:
		return loc.T(i18n.SkillRowAdded)
	case SkillStale:
		return loc.T(i18n.SkillRowStale)
	case SkillOccupied:
		return loc.T(i18n.SkillRowOwn)
	case SkillAccountOnly:
		return loc.T(i18n.SkillRowAccountOnly)
	}
	return loc.T(i18n.SkillRowNotYet)
}

// result are the lines of the last action: what it did and the restart line of each app it
// reached, then every app it did not reach with why, and in the demo that nothing was written.
func (s *skillScreen) result(m *Model) []string {
	loc, th := m.loc, m.th
	if s.op == 0 {
		return nil
	}
	tw := min(m.contentWidth(), textWidthMax)
	var out []string
	if len(s.done) > 0 {
		msg := i18n.SkillAdded
		if s.op == skillOpRemove {
			msg = i18n.DoneRemoved
		}
		out = append(out, wrap(th.paint(stOK, loc.T(msg)), tw)...)
		var restarts []restart
		for _, d := range s.done {
			if d.restart.app != "" && !slices.Contains(restarts, d.restart) {
				restarts = append(restarts, d.restart)
			}
		}
		for _, a := range restarts {
			out = append(out, wrap(a.line()(loc), tw)...)
		}
	}
	for i, f := range s.failed {
		if i > 0 || len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, wrap(th.paint(stLook, loc.T(i18n.InstallFailedIn, i18n.Args{"app": present.AppName(f.app)})), tw)...)
		for _, l := range f.lines {
			out = append(out, wrap(l(loc), tw)...)
		}
	}
	if len(out) > 0 && m.in.Write.Demo {
		out = append(out, "", th.paint(stDim, loc.T(i18n.DoneDemo)))
	}
	return out
}
