package tui

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
)

// One layout for the rows of every list (home, the full list, an app, a plugin, search), so they
// all keep the same rule at a narrow width: the verdict symbol and the name always stay, the
// tail on the right goes first, and the text (the reason, or what the thing is) is cut last, with
// "…" (at 80 columns).

// row is one line of a list.
type row struct {
	// v is the verdict whose symbol leads the row; VerdictNone leaves the symbol cell empty.
	v    model.Verdict
	name string
	kind string
	// text is the reason or what the thing is; dim draws it dim, style (when set) in that style.
	text  string
	dim   bool
	style *lipgloss.Style
	// tail stands on the right: other apps, a state, the user's answer.
	tail string
	// keepTail: the tail is a state the row must not lose; the text is cut before it.
	keepTail bool
	// off: the thing is off, its mark is "○" whatever v says.
	off bool
	// update: an ordinary update, its mark is "↑" whatever v says.
	update bool
	// fact: something told and not judged, its mark is the neutral "·".
	fact bool
}

// columns are the widths shared by the rows of one block. mark is false for a block without the
// symbol column; nameW or kindW zero leave that column out.
type columns struct {
	mark         bool
	nameW, kindW int
}

// rowGap separates the columns of a row.
const rowGap = "  "

// minTail is the narrowest a cut tail is still worth showing; below it the tail is left out.
const minTail = 10

// fitColumns sizes the columns for a set of rows: the symbol column when one of them has a
// verdict to show, the name and kind as wide as the widest, the name at most nameColumnMax and at
// most a share of the width (nameShare), so that one long name (a hook "<group>: <program>", a
// skill "<name> (папка <folder>)") does not push the kind and the folder of every other row out
// (the folder of a twin must stay whole at 112 columns).
func (m *Model) fitColumns(rows []row) columns {
	var c columns
	for _, r := range rows {
		c.mark = c.mark || r.off || r.update || r.fact || r.v != model.VerdictNone
		c.nameW = max(c.nameW, present.Width(r.name))
		c.kindW = max(c.kindW, present.Width(r.kind))
	}
	c.nameW = min(c.nameW, m.nameCap(c))
	return c
}

// nameCap is the widest the name column of these columns may be.
func (m *Model) nameCap(c columns) int {
	return min(nameColumnMax, max((m.contentWidth()-m.rowIndent(c))*nameShare/100, nameColumnMin))
}

// nameShare is the most of a row's width, in percent, the name column takes; nameColumnMin is
// the narrowest it is cut to.
const (
	nameShare     = 40
	nameColumnMin = 12
)

// rowIndent is the width of what stands in front of the name: the selection marker and the
// symbol column.
func (m *Model) rowIndent(c columns) int {
	n := 2
	if c.mark {
		n += m.th.markWidth() + 1
	}
	return n
}

// drawRow draws one row inside the content width.
func (m *Model) drawRow(r row, c columns, selected bool) string {
	th := m.th
	lead := ""
	if c.nameW > 0 {
		lead = th.pad(r.name, c.nameW) + rowGap
	}
	kind := ""
	if c.kindW > 0 {
		kind = th.pad(r.kind, c.kindW) + rowGap
	}
	avail := m.contentWidth() - m.rowIndent(c) - present.Width(lead) - present.Width(kind)
	text, tail := r.text, r.tail
	textW, tailW := present.Width(text), present.Width(tail)
	// sep is the gap between the text and the tail; a row with no text (the first line of a row
	// drawn on two, drawRowTwo) gives its tail that room too.
	sep := len(rowGap)
	if textW == 0 {
		sep = 0
	}
	textCell := 0
	switch {
	case tail == "":
		text = th.truncate(text, max(avail, 1))
	case textW+sep+tailW <= avail:
		textCell = avail - tailW
	case r.keepTail && tailW+sep <= avail/2:
		text = th.truncate(text, avail-tailW-sep)
		textCell = avail - tailW
	case avail-textW-sep >= minTail:
		tail = th.truncate(tail, avail-textW-sep)
		textCell = avail - present.Width(tail)
	default:
		tail = ""
		text = th.truncate(text, max(avail, 1))
	}
	gap := ""
	if tail != "" {
		gap = strings.Repeat(" ", max(textCell-present.Width(text), sep))
	}

	marker := "  "
	if selected {
		marker = th.marker() + " "
	}
	symbol := ""
	if c.mark {
		symbol = strings.Repeat(" ", th.markWidth())
		if r.v != model.VerdictNone {
			symbol = present.Mark(r.v, th.ascii)
		}
		if r.off {
			symbol = present.StatusMark(present.Status{Off: true}, th.ascii)
		}
		if r.update {
			symbol = present.UpdateMark(th.ascii)
		}
		if r.fact {
			symbol = present.CheckMark(model.VerdictNone, th.ascii)
		}
		symbol += " "
	}
	if selected {
		before, v := marker, model.VerdictNone
		after := lead + kind + text
		if c.mark && r.update {
			return th.selectedMarked(before, th.updateMark(), " "+after) + gap + th.paint(stDim, tail)
		}
		if c.mark && !r.off && r.v != model.VerdictNone {
			v, after = r.v, " "+after
		} else {
			before += symbol
		}
		return th.selected(before, v, after) + gap + th.paint(stDim, tail)
	}
	switch {
	case c.mark && r.update:
		symbol = th.updateMark() + " "
	case c.mark && r.off:
		symbol = th.paint(stOff, strings.TrimSuffix(symbol, " ")) + " "
	case c.mark && r.fact:
		symbol = th.paint(stDim, strings.TrimSuffix(symbol, " ")) + " "
	case c.mark && r.v != model.VerdictNone:
		symbol = th.mark(r.v) + " "
	}
	switch {
	case r.style != nil:
		text = th.paint(*r.style, text)
	case r.dim:
		text = th.paint(stDim, text)
	}
	return marker + symbol + lead + th.paint(stDim, kind) + text + gap + th.paint(stDim, tail)
}

// textFits reports that the text of a row and its tail have their whole room next to the
// columns.
func (m *Model) textFits(r row, c columns) bool {
	used := m.rowIndent(c)
	if c.nameW > 0 {
		used += c.nameW + len(rowGap)
	}
	if c.kindW > 0 {
		used += c.kindW + len(rowGap)
	}
	need := present.Width(r.text)
	if r.tail != "" {
		// The tail («лише перегляд») is part of what the row says: on one line it would be cut or
		// dropped.
		need += len(rowGap) + present.Width(r.tail)
	}
	return need <= m.contentWidth()-used
}

// drawFact draws the row of a fact, which is read whole: one line when it fits, else the name and
// the sentences under it.
func (m *Model) drawFact(r row, c columns, selected bool) []string {
	if m.textFits(r, c) && present.Width(r.name) <= c.nameW {
		return []string{m.drawRow(r, c, selected)}
	}
	first := r
	first.text = ""
	under := m.rowIndent(c)
	c.nameW = m.contentWidth() - under - len(rowGap)
	lines := m.th.titleLines(r.text, max(m.contentWidth()-under, 1))
	return append([]string{m.drawRow(first, c, selected)}, m.th.underRow(lines, under, selected)...)
}

// drawRowTwo draws a row whose text does not fit beside its columns as two lines: the name, the
// kind and the tail, then the text under the kind column. The verdict of an app on home keeps its
// room this way and is never cut, while the columns stay aligned (at 112
// columns «▲ варто глянути…» was cut).
func (m *Model) drawRowTwo(r row, c columns, selected bool) []string {
	th := m.th
	first := r
	first.text = ""
	under := m.rowIndent(c)
	if c.nameW > 0 {
		under += c.nameW + len(rowGap)
	}
	text := th.truncate(r.text, max(m.contentWidth()-under, 1))
	switch {
	case r.style != nil:
		text = th.paint(*r.style, text)
	case r.dim:
		text = th.paint(stDim, text)
	}
	return append([]string{m.drawRow(first, c, selected)}, th.underRow([]string{text}, under, selected)...)
}

// drawRowWhole draws a row that is never cut in what it says: one line when everything fits, else
// the name with the kind and the apps, and on the lines below, under them, what changed or the
// state the thing is in. A row that says neither stays on its one line.
func (m *Model) drawRowWhole(r row, c columns, selected bool) []string {
	first, below := r, r.tail
	first.tail = ""
	if r.kind != "" {
		first.kind, first.text, first.dim = "", r.kind, true
		below = r.text
	}
	if below == "" || m.textFits(r, c) && present.Width(r.kind) <= c.kindW && (r.kind == "" || present.Width(r.name) <= c.nameW) {
		return []string{m.drawRow(r, c, selected)}
	}
	c.kindW = 0
	under := m.rowIndent(c) + c.nameW + len(rowGap)
	room := max(m.contentWidth()-under, 1)
	lines := m.th.titleLines(below, room)
	for i, l := range lines {
		if r.kind == "" {
			l = m.th.paint(stDim, l)
		}
		lines[i] = l
	}
	if r.kind != "" {
		// The kind and the apps are whole too, and so is the name: one wider than its column has
		// the first line to itself.
		about := m.th.titleLines(r.kind, room)
		first.text = about[0]
		if present.Width(r.name) > c.nameW {
			first.text, c.nameW = "", m.contentWidth()-m.rowIndent(c)-len(rowGap)
		} else {
			about = about[1:]
		}
		for i, l := range about {
			about[i] = m.th.paint(stDim, l)
		}
		lines = append(about, lines...)
	}
	return append([]string{m.drawRow(first, c, selected)}, m.th.underRow(lines, under, selected)...)
}

// underRow draws the further lines of an entry, painted already, in cells from its start; the bar
// of a selected entry runs down them.
func (t theme) underRow(lines []string, in int, selected bool) []string {
	out := make([]string, len(lines))
	edge := " "
	if selected && t.rich {
		edge = t.markerPainted()
	}
	for i, l := range lines {
		l = edge + strings.Repeat(" ", in-1) + l
		if selected {
			l = t.onLine(t.selBG(), l)
		}
		out[i] = l
	}
	return out
}
