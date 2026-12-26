package tui

import (
	"context"
	"errors"
	"github.com/gitua-dev/purrmit/internal/sanitize"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
)

// The check of a link:
// Enter in the link field starts Input.Check off the interface's goroutine and opens this screen
// on top of the section "Перевірка". It shows the progress (Esc cancels), then the result, the
// list of several skills to choose from, or the state of a check that could not finish. The words
// are the ones of the plain `purrmit check` (internal/present); this file only lays them out.

// checkPhase is what the screen of a check shows.
type checkPhase uint8

const (
	phaseRunning checkPhase = iota
	phaseResult
	phaseFailed
	phaseSeveral
)

// checkScreen is one check: its progress, then what came of it.
type checkScreen struct {
	n nav
	// text is what is checked now: the text of the field, or the link of one of several skills.
	text  string
	phase checkPhase
	// run tags the check this screen waits for; a message of any other run is not its own.
	run  int
	step check.Step
	// lookups is whether the check may ask the open lists (the saved setting when it started).
	lookups bool
	report  *check.Report
	fail    *check.Failure
	// several is the list of things behind the link; hits are the indexes of its choices that
	// the filter keeps.
	several   *check.Failure
	filter    field
	filtering bool
	hits      []int
	// flow is the install a finished check offers (install.go); nil without Writer.Install.
	flow *installFlow
	// back is where this was opened from, as it was left: the list of several things a check was
	// chosen from (its filter and cursor), or the project whose list this is. Esc goes back to it,
	// not home.
	back *checkScreen
	// big: the project is over the limits, and only its files for the agent are taken.
	big bool
	// more: the result of a project leaves something to «Показати все».
	more bool
}

func newCheck(m *Model, arg any) screen {
	text, _ := arg.(string)
	if m.in.Check == nil || strings.TrimSpace(text) == "" {
		return nil
	}
	return &checkScreen{text: strings.TrimSpace(text)}
}

func (s *checkScreen) nav() *nav { return &s.n }

// Messages of a running check.
type (
	checkStepMsg struct {
		run  int
		step check.Step
		ch   <-chan tea.Msg
	}
	checkDoneMsg struct {
		run    int
		report *check.Report
		err    error
	}
)

// openCheck opens the check of text on top of the section "Перевірка" and starts it.
func (m *Model) openCheck(text string) tea.Cmd {
	m.open(ScreenCheck, text)
	s, ok := m.top().(*checkScreen)
	if !ok {
		return nil
	}
	return m.startCheck(s)
}

// startCheck runs the check of s.text with a new tag; a check still running is cancelled first.
func (m *Model) startCheck(s *checkScreen) tea.Cmd {
	m.stopCheck()
	m.checkSeq++
	run := m.checkSeq
	ctx, cancel := context.WithCancel(context.Background())
	m.checkRun, m.checkCancel = run, cancel
	*s = checkScreen{text: s.text, run: run, lookups: m.settings.Lookups == store.LookupsYes, back: s.back}
	ch := make(chan tea.Msg, 8)
	do, text, lookups := m.in.Check, s.text, s.lookups
	go func() {
		defer close(ch)
		defer func() {
			// A seam that panics must not take the terminal down with it: the check reads as one
			// whose answer could not be read.
			if p := recover(); p != nil {
				ch <- checkDoneMsg{run: run, err: &check.Failure{State: check.StateBroken}}
			}
		}()
		r, err := do(ctx, text, lookups, func(st check.Step) { ch <- checkStepMsg{run: run, step: st} })
		ch <- checkDoneMsg{run: run, report: r, err: err}
	}()
	return waitCheck(ch)
}

// waitCheck waits for the next message of a running check. The messages of a check nobody waits
// for any more are still read to the end, so the check never blocks on a full channel.
func waitCheck(ch <-chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return nil
		}
		if s, isStep := msg.(checkStepMsg); isStep {
			s.ch = ch
			return s
		}
		return msg
	}
}

// stopCheck cancels the running check, if any.
func (m *Model) stopCheck() {
	if m.checkCancel != nil {
		m.checkCancel()
		m.checkCancel = nil
	}
}

// checkOf is the open screen that waits for the check run; nil when it was left.
func (m *Model) checkOf(run int) *checkScreen {
	for _, sc := range m.stack {
		if s, ok := sc.(*checkScreen); ok && s.run == run && s.phase == phaseRunning {
			return s
		}
	}
	return nil
}

// onCheck handles a message of a check: progress moves the lines, the end shows what came of
// it. A message of a check that was cancelled or replaced is dropped.
func (m *Model) onCheck(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case checkStepMsg:
		if s := m.checkOf(msg.run); s != nil && msg.step > s.step {
			s.step = msg.step
			s.big = s.big || msg.step == check.StepBig
		}
		return waitCheck(msg.ch)
	case checkDoneMsg:
		s := m.checkOf(msg.run)
		if msg.run == m.checkRun {
			m.stopCheck()
		}
		if s != nil {
			if msg.err == nil && msg.report != nil && m.in.Remember != nil {
				m.in.Remember(msg.report)
			}
			s.finish(m, msg)
			if l, ok := m.roots[secCheck].(*linkScreen); ok {
				// The checked link stays in the field selected: back there with "3", a paste or a
				// key replaces it (else a paste was added to the old link).
				l.field.selectAll()
			}
		}
	}
	return nil
}

// dropLeftCheck cancels the running check once its screen is gone (Esc, a section switched with a
// digit or a click): its result would never be shown, so it must not be remembered either.
func (m *Model) dropLeftCheck() {
	if m.checkCancel != nil && m.checkOf(m.checkRun) == nil {
		m.stopCheck()
	}
}

// finish shows what came of the check.
func (s *checkScreen) finish(m *Model, msg checkDoneMsg) {
	s.n = nav{}
	if msg.err == nil && msg.report != nil {
		s.phase, s.report = phaseResult, msg.report
		if isProject(msg.report) {
			// Nothing in it is installed from here: it has no flow at all.
			s.more = projectCuts(m.loc, msg.report)
			return
		}
		s.flow = newInstallFlow(m, msg.report)
		return
	}
	var f *check.Failure
	switch {
	case errors.As(msg.err, &f):
	case errors.Is(msg.err, context.Canceled):
		f = &check.Failure{State: check.StateCancelled}
	default:
		f = &check.Failure{State: check.StateBroken, Err: msg.err}
	}
	switch f.State {
	case check.StateCancelled:
		// Never drawn: a cancel comes from Esc, which already went back to the field.
		m.backToField(false)
	case check.StateSeveral:
		s.phase, s.several = phaseSeveral, f
		s.filter.clear()
		s.filtering = false
		s.filterChoices()
	default:
		s.phase, s.fail = phaseFailed, f
	}
}

// backToField goes back to the section "Перевірка" with the focus in its field: the link still in
// it, or the field emptied for another link.
func (m *Model) backToField(clear bool) {
	m.enter(secCheck)
	if l, ok := m.top().(*linkScreen); ok {
		if clear {
			l.field.clear()
		}
		// «Назад» edits the link: the cursor after it, nothing selected.
		l.field.end()
		l.field.sel = false
		l.focus = true
	}
}

// toHome is "На головну": Overview, with the link field emptied.
func (m *Model) toHome() {
	if l, ok := m.roots[secCheck].(*linkScreen); ok {
		l.field.clear()
		l.focus = false
	}
	m.enter(secOverview)
}

// The choices of a result and of a check that could not finish.
type checkChoice uint8

const (
	checkChoiceHome checkChoice = iota + 1
	checkChoiceAll
	checkChoiceOther
	checkChoiceRetry
	checkChoiceBack
	checkChoicePick
	checkChoiceWhole
)

// choices are the lines at the bottom of the screen: the check's own, or the choices of step 1 of an install
// when the check offers one (install.go).
func (s *checkScreen) choices() []checkChoice {
	switch s.phase {
	case phaseResult:
		if isProject(s.report) {
			return s.projectChoices()
		}
		if s.flow.offers() {
			return s.flow.choices(s.report.Verdict())
		}
		if s.report.Verdict() == model.VerdictBad {
			return []checkChoice{checkChoiceHome, checkChoiceAll, checkChoiceOther}
		}
		return []checkChoice{checkChoiceHome, checkChoiceOther}
	case phaseFailed:
		if s.fail.State == check.StateNoConnection || s.fail.State == check.StateBroken {
			return []checkChoice{checkChoiceRetry, checkChoiceBack}
		}
		return []checkChoice{checkChoiceBack}
	}
	return nil
}

func choiceLabel(loc i18n.Loc, c checkChoice) string {
	switch c {
	case checkChoiceHome:
		return loc.T(i18n.CheckToHome)
	case checkChoiceAll:
		return loc.T(i18n.CheckShowAll)
	case checkChoiceOther:
		return loc.T(i18n.CheckOtherLink)
	case checkChoiceRetry:
		return loc.T(i18n.CheckRetry)
	case checkChoicePick:
		return loc.T(i18n.ProjectPick)
	case checkChoiceWhole:
		return loc.T(i18n.ProjectShowWhole)
	}
	return loc.T(i18n.AnswerBack)
}

func (s *checkScreen) activate(m *Model, i int) tea.Cmd {
	if s.phase == phaseSeveral {
		if i < 0 || i >= len(s.hits) {
			return nil
		}
		list := *s
		s.text = s.several.Choices[s.hits[i]].Link
		cmd := m.startCheck(s)
		s.back = &list
		return cmd
	}
	choices := s.choices()
	if i < 0 || i >= len(choices) || m.writing() {
		return nil
	}
	if s.flow.offers() {
		if handled, cmd := s.installActivate(m, choices[i]); handled {
			return cmd
		}
	}
	switch choices[i] {
	case checkChoiceHome:
		m.toHome()
	case checkChoiceAll:
		m.push(&findingsScreen{report: s.report})
	case checkChoiceOther:
		m.backToField(true)
	case checkChoiceRetry:
		return m.startCheck(s)
	case checkChoiceBack:
		m.backToField(false)
	case checkChoicePick:
		s.pick()
	case checkChoiceWhole:
		m.push(&projectWhole{report: s.report})
	}
	return nil
}

func (s *checkScreen) key(m *Model, k tea.KeyPressMsg) (bool, tea.Cmd) {
	out := k.String()
	back := out == "esc" || out == "left" || out == "h" || out == "backspace"
	switch s.phase {
	case phaseRunning:
		switch out {
		case "esc":
			// Cancelled at once; the download lived only in memory and is dropped with it.
			m.stopCheck()
			if !s.toList() {
				m.backToField(false)
			}
		case "q":
			m.stopCheck()
			return true, tea.Quit
		}
		// Nothing else acts while the check runs: a digit would leave it running unseen.
		return true, nil
	case phaseResult:
		if m.writing() {
			// The scan before step 2 runs: nothing else acts until it is through.
			return true, nil
		}
		if back && s.flow.offers() && s.flow.sure {
			// Esc on «Точно поставити?» is «Ні».
			s.flow.sure = false
			s.n.to(0)
			return true, nil
		}
		if back && !s.toList() {
			m.toHome()
		}
		if back {
			return true, nil
		}
	case phaseFailed:
		if back && !s.toList() {
			m.backToField(false)
		}
		if back {
			return true, nil
		}
	case phaseSeveral:
		return s.severalKey(m, k)
	}
	return false, nil
}

// toList goes back to where the check was opened from (back), as it was left; false when it was
// opened from the field.
func (s *checkScreen) toList() bool {
	if s.back == nil {
		return false
	}
	*s = *s.back
	return true
}

// severalKey: "/" opens the filter, typing then filters the names, Esc clears it, then closes
// it, then goes back to the field.
func (s *checkScreen) severalKey(m *Model, k tea.KeyPressMsg) (bool, tea.Cmd) {
	out := k.String()
	if !s.filtering {
		switch out {
		case "/":
			s.filtering = true
			return true, nil
		case "esc", "left", "h", "backspace":
			if !s.toList() {
				m.backToField(false)
			}
			return true, nil
		}
		return false, nil
	}
	switch out {
	case "esc":
		if s.filter.text != "" {
			s.filter.clear()
		} else {
			s.filtering = false
		}
		s.filterChoices()
		return true, nil
	case "space":
		s.filter.typeText(" ")
		s.filterChoices()
		return true, nil
	}
	if s.filter.edit(k) {
		s.filterChoices()
		return true, nil
	}
	return false, nil
}

func (s *checkScreen) paste(_ *Model, text string) {
	if s.phase == phaseSeveral {
		s.filtering = true
		s.filter.insert(text)
		s.filterChoices()
	}
}

// filterChoices keeps the choices whose name holds the filter, ignoring case.
func (s *checkScreen) filterChoices() {
	q := strings.ToLower(strings.TrimSpace(s.filter.text))
	s.hits = s.hits[:0]
	for i, c := range s.several.Choices {
		if q == "" || strings.Contains(strings.ToLower(c.Name), q) {
			s.hits = append(s.hits, i)
		}
	}
	s.n.to(0)
}

// midCut cuts a text to width cells in the middle, so both the site and the end of an address
// stay readable.
func (t theme) midCut(s string, width int) string {
	w := ansi.StringWidth(s)
	if w <= width {
		return s
	}
	dots := "…"
	if t.ascii {
		dots = "..."
	}
	room := width - ansi.StringWidth(dots)
	if room < 2 {
		return t.truncate(s, width)
	}
	head := (room + 1) / 2
	return ansi.Truncate(s, head, "") + dots + ansi.TruncateLeft(s, w-(room-head), "")
}

// headerRight is an address on the right of the header, cut in the middle to the room left by
// the crumbs.
// The address is what the user typed or chose (a link or a folder from a download): it is made
// one clean line before it reaches the terminal.
func (m *Model) headerRight(address string) string {
	room := m.contentWidth() - ansi.StringWidth(m.crumbs(page{})) - 2
	return m.th.paint(stDim, m.th.midCut(sanitize.Line(address), max(room, 1)))
}
