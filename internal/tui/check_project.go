package tui

import (
	"reflect"
	"slices"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// The check of a project: what it does to an agent it is opened in. The result has a screen of its
// own, from which nothing is installed; beside a thing to install the project is one block above the
// choices. Every word comes from internal/present; this file only lays them out.

const (
	// projectLabelGap separates the label of a row from its text, projectItemGap when a command
	// runs from the command, fileGap a line from the name of its file on the right.
	projectLabelGap = 3
	projectItemGap  = 5
	fileGap         = 3
	// commandCells is the longest command the result shows in full; a longer one is cut there and
	// whole in «Показати все».
	commandCells = 120
	// commandRoom is the least room for commands that do not fit on one line beside when they run;
	// with less they stand under it.
	commandRoom = 40
)

// isProject reports a result that is a project and nothing to install.
func isProject(r *check.Report) bool {
	return r != nil && r.Ext.Kind == model.KindProject && r.Project != nil
}

// projectChoices are the choices under a project.
func (s *checkScreen) projectChoices() []checkChoice {
	var out []checkChoice
	if len(s.report.Project.Choices) > 0 {
		out = append(out, checkChoicePick)
	}
	out = append(out, checkChoiceHome)
	if s.more {
		out = append(out, checkChoiceWhole)
	}
	return append(out, checkChoiceOther)
}

// projectCuts reports that the result of a project leaves something out or cuts a command.
func projectCuts(loc i18n.Loc, r *check.Report) bool {
	short, all := present.Project(loc, r, false), present.Project(loc, r, true)
	if !reflect.DeepEqual(short, all) {
		return true
	}
	long := func(s string) bool { return present.Width(sanitize.Line(s)) > commandCells }
	return slices.ContainsFunc(append(slices.Clone(all.Signs), all.Facts...), func(row present.ProjectRow) bool {
		return long(row.Command) || slices.ContainsFunc(row.Items, func(it present.ProjectItem) bool { return long(commandOf(it)) })
	})
}

// commandOf is the part of an item that is cut when it is long.
func commandOf(it present.ProjectItem) string {
	if it.Right == "" {
		return it.Left
	}
	return it.Right
}

// pick opens the list of the things the project offers to install.
func (s *checkScreen) pick() {
	project := *s
	f := &check.Failure{State: check.StateSeveral, Repo: s.report.Address, Choices: s.report.Project.Choices}
	if s.report.Local {
		f.Repo, f.Local = "", s.report.Address
	}
	*s = checkScreen{text: s.text, phase: phaseSeveral, several: f, back: &project}
	s.filterChoices()
	s.n = nav{}
}

// renderProject is the result of a project: the verdict, the signs, what else it does, the notes,
// then the choices.
func (s *checkScreen) renderProject(m *Model) page {
	loc := m.loc
	tw := min(m.contentWidth(), textWidthMax)
	pg := page{right: m.headerRight(s.report.Address), keys: []hint{
		{keyArrows, i18n.KeySelect}, {keyEnter, i18n.KeyConfirm}, {keyEsc, i18n.KeyToHome}, {"q", i18n.KeyQuit},
	}}
	view := present.Project(loc, s.report, false)
	m.addProject(&pg, s.report, view, tw, false)
	pg.add("")
	start := len(pg.body)
	if view.Choices != "" {
		pg.add(wrap(view.Choices, tw)...)
	}
	s.addChoices(m, &pg)
	pg.tail = len(pg.body) - start
	return pg
}

// addProject adds what a project does. whole shows every command in full.
func (m *Model) addProject(pg *page, r *check.Report, view present.ProjectView, tw int, whole bool) {
	th := m.th
	pg.add(th.hang(th.mark(r.Project.Verdict())+" ", th.markWidth()+1, view.Head, tw, &stBold)...)
	b := projectBlock{th: th, tw: tw, label: labelWidth(view.Signs, view.Facts), whole: whole}
	if len(view.Signs) > 0 {
		pg.add("")
		pg.add(b.draw(view.Signs)...)
	}
	if view.What != "" {
		pg.add("")
		pg.head(th.paint(stHeading, view.What))
		pg.add(b.draw(view.Facts)...)
	}
	if len(view.Notes) > 0 {
		pg.add("")
		for _, n := range view.Notes {
			pg.add(wrap(sanitize.Line(n), tw)...)
		}
	}
}

// addBeside adds what the repository around a checked thing does to an agent it is opened in.
// calm is false when there is a sign: the block then has to stay in the window with the choices, or
// they would be read without it.
func (s *checkScreen) addBeside(m *Model, pg *page, tw int) (calm bool) {
	p := s.report.Project
	if p == nil {
		return true
	}
	title, rows := present.ProjectBeside(m.loc, p)
	pg.head(m.th.paint(stHeading, m.th.truncate(title, tw)))
	b := projectBlock{th: m.th, tw: tw, label: labelWidth(rows), dots: true}
	pg.add(b.draw(rows)...)
	pg.add("")
	return p.Verdict() == model.VerdictOK
}

func labelWidth(blocks ...[]present.ProjectRow) int {
	w := 0
	for _, rows := range blocks {
		for _, row := range rows {
			w = max(w, present.Width(row.Label))
		}
	}
	return w
}

// projectBlock draws rows of a project: the mark of a sign, the label, and beside it the text with
// what is listed under it.
type projectBlock struct {
	th    theme
	tw    int
	label int
	// whole: no command is cut. dots: a row without a sign has the neutral mark.
	whole, dots bool
}

func (b projectBlock) draw(rows []present.ProjectRow) []string {
	var out []string
	for _, row := range rows {
		out = append(out, b.row(row)...)
	}
	return out
}

func (b projectBlock) row(row present.ProjectRow) []string {
	th := b.th
	lead, ind := "  ", 2
	if row.Verdict != model.VerdictNone || b.dots {
		mark := th.paint(stDim, present.CheckMark(row.Verdict, th.ascii))
		if row.Verdict != model.VerdictNone {
			mark = th.mark(row.Verdict)
		}
		lead += mark + " "
		ind += th.markWidth() + 1
		if gap := ind - ansi.StringWidth(lead); gap > 0 {
			lead += spaces(gap)
		}
	}
	if b.label > 0 {
		lead += th.pad(row.Label, b.label) + spaces(projectLabelGap)
		ind += b.label + projectLabelGap
	}
	var out []string
	// put adds lines in cells from the left; the first line of the row carries its label.
	put := func(in int, st *lipgloss.Style, lines ...string) {
		for _, l := range lines {
			if st != nil {
				l = th.paint(*st, l)
			}
			if len(out) == 0 {
				out = append(out, lead+spaces(in-ind)+l)
				continue
			}
			out = append(out, spaces(in)+l)
		}
	}
	// file names the file of the last line: on its right where there is room, else under it.
	file := func(in int, name string) {
		name = sanitize.Line(name)
		if name == "" || len(out) == 0 {
			return
		}
		last := len(out) - 1
		if gap := b.tw - ansi.StringWidth(out[last]) - present.Width(name); gap >= fileGap {
			out[last] += spaces(gap) + th.paint(stDim, name)
			return
		}
		put(in, &stDim, wrapWords(name, b.room(in))...)
	}
	text := func(in int, st *lipgloss.Style, s string) { put(in, st, wrap(sanitize.Line(s), b.room(in))...) }

	in := ind
	if row.Text != "" {
		text(ind, nil, row.Text)
		in += 2
	}
	if row.Command != "" {
		put(in, nil, wrapWords(b.command(row.Command), b.room(in))...)
	}
	file(in, row.File)
	beside, left := b.beside(row.Items, in)
	for _, it := range row.Items {
		switch {
		case it.Right == "":
			put(in, nil, wrapWords(b.command(it.Left), b.room(in))...)
		case beside:
			at := in + left + projectItemGap
			lines := wrapWords(b.command(it.Right), b.room(at))
			put(in, nil, th.pad(sanitize.Line(it.Left), left+projectItemGap)+lines[0])
			put(at, nil, lines[1:]...)
		default:
			text(in, nil, it.Left)
			put(in+2, nil, wrapWords(b.command(it.Right), b.room(in+2))...)
		}
		file(in, it.File)
		for _, n := range it.Notes {
			text(in+2, &stDim, n)
		}
	}
	if row.Rest != "" {
		text(in, &stDim, row.Rest)
	}
	for _, n := range row.Notes {
		text(ind, &stDim, n)
	}
	return out
}

// room is the width of a line that starts in cells from the left.
func (b projectBlock) room(in int) int { return max(b.tw-in, 10) }

// command is a command as this block shows it: whole, or cut at its end.
func (b projectBlock) command(s string) string {
	s = sanitize.Line(s)
	if b.whole {
		return s
	}
	return b.th.truncate(s, commandCells)
}

// beside says whether the commands of a row stand beside when they run, and how wide that column
// is.
func (b projectBlock) beside(items []present.ProjectItem, in int) (ok bool, left int) {
	right := 0
	for _, it := range items {
		if it.Right != "" {
			left = max(left, present.Width(sanitize.Line(it.Left)))
			right = max(right, present.Width(b.command(it.Right)))
		}
	}
	room := b.tw - in - left - projectItemGap
	return room >= min(right, commandRoom), left
}

// projectWhole is «Показати все»: everything a project does, every command in full. Esc goes back
// to the result.
type projectWhole struct {
	n      nav
	report *check.Report
}

func (s *projectWhole) nav() *nav                                   { return &s.n }
func (s *projectWhole) key(*Model, tea.KeyPressMsg) (bool, tea.Cmd) { return false, nil }
func (s *projectWhole) activate(*Model, int) tea.Cmd                { return nil }
func (s *projectWhole) crumb(m *Model) string                       { return m.loc.T(i18n.ProjectWhole) }

func (s *projectWhole) render(m *Model) page {
	pg := page{right: m.headerRight(s.report.Address), keys: []hint{{keyArrows, i18n.KeyScroll}, {keyEsc, i18n.KeyBack}, {"q", i18n.KeyQuit}}}
	m.addProject(&pg, s.report, present.Project(m.loc, s.report, true), min(m.contentWidth(), textWidthMax), true)
	return pg
}
