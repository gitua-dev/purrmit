package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// How the screen of a check is drawn: the progress of the check, the result,
// the list of several skills, the state of a check that could not finish. Every
// word of a verdict, a fact, a reason or a failure comes from internal/present.

// checkLabelGap separates the label of a checklist row from its text.
const checkLabelGap = 4

// stepGap separates a progress line from its state.
const stepGap = 5

func (s *checkScreen) render(m *Model) page {
	switch s.phase {
	case phaseResult:
		if isProject(s.report) {
			return s.renderProject(m)
		}
		return s.renderResult(m)
	case phaseFailed:
		return s.renderFailed(m)
	case phaseSeveral:
		return s.renderSeveral(m)
	}
	return s.renderProgress(m)
}

// renderProgress: "Перевіряю <link>", the three stages, "Esc скасувати".
func (s *checkScreen) renderProgress(m *Model) page {
	loc, th := m.loc, m.th
	tw := min(m.contentWidth(), textWidthMax)
	pg := page{keys: []hint{{"q", i18n.KeyQuit}}}
	head := loc.T(i18n.CheckChecking, i18n.Args{"link": ""})
	pg.add(th.paint(stBold, head+th.midCut(sanitize.Line(s.text), max(tw-present.Width(head), 8))), "")
	steps := []struct {
		step  check.Step
		label *i18n.Msg
	}{{check.StepDownload, i18n.CheckStepDownload}, {check.StepRead, i18n.CheckStepRead}, {check.StepFacts, i18n.CheckStepFacts}}
	if s.big {
		// Its files are fetched one by one in place of the reading.
		steps[1].step, steps[1].label = check.StepBig, i18n.CheckStepBig
	}
	labelW := 0
	for _, st := range steps {
		labelW = max(labelW, present.Width(loc.T(st.label)))
	}
	for _, st := range steps {
		state := ""
		switch {
		case st.step == check.StepFacts && !s.lookups:
			state = th.paint(stDim, loc.T(i18n.CheckStepListsOff))
		case s.step > st.step:
			state = th.paint(stDim, loc.T(i18n.CheckStepDone))
		case s.step == st.step:
			state = th.paint(stKey, loc.T(i18n.CheckStepRunning))
		}
		line := "  " + th.pad(loc.T(st.label), labelW)
		if state != "" {
			line += spaces(stepGap) + th.truncate(state, max(tw-2-labelW-stepGap, 1))
		}
		pg.add(strings.TrimRight(line, " "))
	}
	pg.add("", th.paint(stKey, keyEsc)+" "+th.paint(stDim, loc.T(i18n.KeyCancel)))
	return pg
}

// renderResult is a finished check: where the files came from, the verdict, the
// checklist, the facts that are missing, what it will be able to do, the closing line, then the
// choices with the line that installing comes later.
func (s *checkScreen) renderResult(m *Model) page {
	loc, th := m.loc, m.th
	r := s.report
	now := m.in.Env.Now()
	tw := min(m.contentWidth(), textWidthMax)
	s.flow.place(s)
	pg := page{right: m.headerRight(r.Address), keys: []hint{
		{keyArrows, i18n.KeySelect}, {keyEnter, i18n.KeyConfirm}, {keyEsc, i18n.KeyToHome}, {"q", i18n.KeyQuit},
	}}
	if s.flow.offers() {
		// Step 1 of an install: "крок 1 з 2" on the right, the address cut first.
		pg.right = m.headerStep(r.Address, i18n.InstallStep1)
		pg.keys = []hint{{keyArrows, i18n.KeySelect}, {keyEnter, i18n.KeyConfirm}, {keyEsc, i18n.KeyCancel}, {"q", i18n.KeyQuit}}
	}
	if s.back != nil {
		// Chosen from a list of several: Esc goes back to it.
		pg.keys[2].word = i18n.KeyBack
	}
	if from := present.CheckFrom(loc, r); from != "" {
		pg.add(dimLines(th, wrap(from, tw))...)
		pg.add("")
	}
	v := r.Verdict()
	pg.add(th.hang(th.mark(v)+" ", th.markWidth()+1, present.CheckVerdict(loc, r), tw, &stBold)...)
	pg.add("")

	rows := present.CheckRows(loc, r, now)
	labelW := 0
	for _, row := range rows {
		labelW = max(labelW, present.Width(row.Label))
	}
	ind := 2 + th.markWidth() + 1 + labelW + checkLabelGap
	for _, row := range rows {
		mark := th.paint(stDim, present.CheckMark(row.Verdict, th.ascii))
		if row.Verdict != model.VerdictNone {
			mark = th.mark(row.Verdict)
		}
		first := true
		for i, line := range row.Lines {
			for _, l := range wrap(line, max(tw-ind, 10)) {
				if i > 0 {
					l = th.paint(stDim, l)
				}
				if first {
					pg.add("  " + mark + " " + th.pad(row.Label, labelW) + spaces(checkLabelGap) + l)
					first = false
					continue
				}
				pg.add(spaces(ind) + l)
			}
		}
	}
	if line := present.CheckMissingLine(loc, r, now); line != "" {
		pg.add("")
		pg.add(wrap(line, tw)...)
	}
	if what := present.CheckWhat(loc, r); len(what) > 0 {
		quiet := map[string]bool{}
		for _, l := range present.Can(loc, &r.Ext) {
			quiet[l.Text] = l.Quiet
		}
		pg.add("")
		pg.head(th.paint(stHeading, loc.T(i18n.CheckWhatTitle)))
		for _, line := range what {
			lines := wrap(line, max(tw-2, 10))
			if quiet[line] {
				lines = dimLines(th, lines)
			}
			pg.add(indent("  ", lines)...)
		}
	}
	if line := present.CheckClosing(loc, r); line != "" {
		pg.add("")
		pg.add(dimLines(th, wrap(line, tw))...)
	}
	pg.add("")

	start := len(pg.body)
	if s.addBeside(m, &pg, tw) {
		// Nothing to look at in it: it scrolls with the text above.
		start = len(pg.body)
	}
	if tail := s.installTail(m, tw); len(tail) > 0 {
		pg.add(tail...)
		pg.add("")
	}
	s.addChoices(m, &pg)
	pg.tail = len(pg.body) - start
	return pg
}

// renderFailed is a check that could not finish: its lines, the first one as the
// title, then the choices.
func (s *checkScreen) renderFailed(m *Model) page {
	loc, th := m.loc, m.th
	tw := min(m.contentWidth(), textWidthMax)
	pg := page{right: m.headerRight(s.text), keys: []hint{
		{keyArrows, i18n.KeySelect}, {keyEnter, i18n.KeyConfirm}, {keyEsc, i18n.KeyBack}, {"q", i18n.KeyQuit},
	}}
	for i, line := range present.CheckFailure(loc, s.fail, m.in.Env.Now()) {
		if i == 0 {
			pg.add(boldLines(th, wrap(line, tw))...)
			continue
		}
		pg.add(wrap(line, tw)...)
	}
	pg.add("")
	start := len(pg.body)
	s.addChoices(m, &pg)
	pg.tail = len(pg.body) - start
	return pg
}

// addChoices adds the choices as the selectable lines of the page.
func (s *checkScreen) addChoices(m *Model, pg *page) {
	for i, c := range s.choices() {
		pg.item(m.button(m.th.truncate(s.label(m, c), max(min(m.contentWidth(), textWidthMax)-2, 1)), i == s.n.cursor))
	}
}

// renderSeveral is the list of several skills behind the link: which one to check. "/" filters
// the names, as the search does.
func (s *checkScreen) renderSeveral(m *Model) page {
	loc, th := m.loc, m.th
	tw := min(m.contentWidth(), textWidthMax)
	f := s.several
	pg := page{right: m.headerRight(s.text), keys: []hint{
		{keyArrows, i18n.KeySelect}, {keyEnter, i18n.KeyCheck}, {"/", i18n.KeySearch}, {keyEsc, i18n.KeyBack}, {"q", i18n.KeyQuit},
	}}
	pg.add(boldLines(th, wrap(present.CheckSeveralTitle(loc, f), tw))...)
	pg.add("")
	if s.filtering {
		pg.keys = []hint{{keyArrows, i18n.KeySelect}, {keyEnter, i18n.KeyCheck}, {keyEsc, i18n.KeyClear}}
		fw := min(m.contentWidth(), fieldWidth)
		pg.add(th.box([]string{th.paint(stKey, "/") + " " + s.filter.render(th, loc.T(i18n.CheckFilterHint), fw-6)}, fw, stFrame)...)
		pg.add("")
	}
	if len(s.hits) == 0 {
		pg.add(th.paint(stDim, loc.T(i18n.SearchNothing)))
		return pg
	}
	// Several kinds in one list: each row says what it is before its link.
	mixed := false
	for _, c := range f.Choices {
		mixed = mixed || present.Kind(loc, c.Kind) != present.Kind(loc, f.Choices[0].Kind)
	}
	rows := make([]row, len(s.hits))
	for k, i := range s.hits {
		c := f.Choices[i]
		// Both come from a downloaded repository: nothing in them may drive the terminal.
		rows[k] = row{name: checks.MaskValue(c.Name), text: sanitize.Line(present.ChoiceLink(c.Link)), dim: true}
	}
	cols := m.fitColumns(rows)
	// The end of a link names the folder of the thing: a long one is cut in the middle.
	room := m.contentWidth() - m.rowIndent(cols) - cols.nameW - len(rowGap)
	for k, i := range s.hits {
		lead := ""
		if mixed {
			lead = present.Kind(loc, f.Choices[i].Kind) + present.Sep
		}
		rows[k].text = lead + th.midCut(rows[k].text, max(room-present.Width(lead), 1))
	}
	for k, r := range rows {
		pg.item(m.drawRow(r, cols, k == s.n.cursor))
	}
	return pg
}

// findingsScreen is "Показати все, що знайшов": every finding of the checked thing with what it
// quotes. Esc goes back to the result.
type findingsScreen struct {
	n      nav
	report *check.Report
}

func (s *findingsScreen) nav() *nav                                   { return &s.n }
func (s *findingsScreen) key(*Model, tea.KeyPressMsg) (bool, tea.Cmd) { return false, nil }
func (s *findingsScreen) activate(*Model, int) tea.Cmd                { return nil }
func (s *findingsScreen) crumb(m *Model) string                       { return m.loc.T(i18n.CheckAllFound) }

func (s *findingsScreen) render(m *Model) page {
	loc, th := m.loc, m.th
	tw := min(m.contentWidth(), textWidthMax)
	r := s.report
	pg := page{right: m.headerRight(r.Address), keys: []hint{{keyArrows, i18n.KeyScroll}, {keyEsc, i18n.KeyBack}, {"q", i18n.KeyQuit}}}
	// The thing's own findings, then those of the parts of a plugin, named by their part.
	type partFinding struct {
		part string
		f    model.Finding
	}
	var findings []partFinding
	for _, f := range r.Ext.Findings {
		findings = append(findings, partFinding{f: f})
	}
	for i := range r.Parts {
		for _, f := range r.Parts[i].Findings {
			findings = append(findings, partFinding{part: r.Parts[i].Name, f: f})
		}
	}
	for i := range r.Packages {
		if rep := r.Packages[i].Report; rep != nil {
			for _, f := range rep.Ext.Findings {
				findings = append(findings, partFinding{part: r.Packages[i].Name, f: f})
			}
		}
	}
	// The worst first, as the checklist orders them.
	slices.SortStableFunc(findings, func(a, b partFinding) int { return int(b.f.Outcome) - int(a.f.Outcome) })
	ind := th.markWidth() + 1
	for i, pf := range findings {
		f := pf.f
		if i > 0 {
			pg.add("")
		}
		v := model.VerdictOK
		switch f.Outcome {
		case model.OutcomeBad:
			v = model.VerdictBad
		case model.OutcomeWorthALook:
			v = model.VerdictLook
		}
		lines := present.FindingLines(loc, f, "")
		if pf.part != "" && len(lines) > 0 {
			lines[0] = loc.T(i18n.CheckPartRow, i18n.Args{"part": sanitize.Line(pf.part), "text": lines[0]})
		}
		for k, line := range lines {
			if k == 0 {
				pg.add(th.hang(th.mark(v)+" ", ind, line, tw, nil)...)
				continue
			}
			pg.add(th.hang(spaces(ind), ind, line, tw, &stDim)...)
		}
		if f.Evidence != "" && !quoted(lines, f.Evidence) {
			pg.add(th.hang(spaces(ind), ind, loc.T(i18n.TrailQuote, i18n.Args{"text": f.Evidence}), tw, nil)...)
		}
	}
	return pg
}

// quoted reports whether the lines of a finding already quote its evidence.
func quoted(lines []string, evidence string) bool {
	for _, l := range lines {
		if strings.Contains(l, evidence) {
			return true
		}
	}
	return false
}

// hang is a text after a lead of ind cells, wrapped under itself, every line painted in st (nil:
// plain). Painting after the wrap keeps the style on every line.
func (t theme) hang(lead string, ind int, text string, width int, st *lipgloss.Style) []string {
	lines := wrap(text, max(width-ind, 10))
	out := make([]string, len(lines))
	for i, l := range lines {
		if st != nil {
			l = t.paint(*st, l)
		}
		if i == 0 {
			out[i] = lead + l
			continue
		}
		out[i] = spaces(ind) + l
	}
	return out
}

func dimLines(th theme, lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = th.paint(stDim, l)
	}
	return out
}

func boldLines(th theme, lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = th.paint(stBold, l)
	}
	return out
}
