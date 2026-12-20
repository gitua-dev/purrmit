package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/store"
)

// The one-time question about lookups, a card over home. «Так, перевіряти онлайн» turns
// lookups on, «Ні, тільки на комп'ютері» or Esc turns them off; either answer is saved and the
// question is not asked again.

// questionWidth is the widest the card gets.
const questionWidth = 76

func (m *Model) askKey(k tea.KeyPressMsg) tea.Cmd {
	switch k.String() {
	case "up", "k", "shift+tab":
		m.askCursor = 0
	case "down", "j", "tab":
		m.askCursor = 1
	case "enter", "space":
		m.answer(m.askCursor == 0)
	case "esc":
		m.answer(false)
	case "q":
		return tea.Quit
	}
	return nil
}

func (m *Model) answer(yes bool) {
	m.ask = false
	m.settings.Lookups = store.LookupsNo
	if yes {
		m.settings.Lookups = store.LookupsYes
	}
	m.saveSettings()
}

// questionLines is the card's content and the line index of its first choice.
func (m *Model) questionLines(inner int) (lines []string, firstChoice int) {
	loc, th := m.loc, m.th
	lines = append(lines, th.paint(stBold, loc.T(i18n.LookupsTitle)), "")
	for i, msg := range []*i18n.Msg{i18n.LookupsWhy, i18n.LookupsWhat} {
		if i > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, wrap(loc.T(msg), inner)...)
	}
	lines = append(lines, "")
	firstChoice = len(lines)
	for i, msg := range []*i18n.Msg{i18n.LookupsYes, i18n.LookupsNo} {
		// The card has its own background: the mark of the selection's is not wanted here.
		_, b := splitBG(m.button(loc.T(msg), i == m.askCursor))
		lines = append(lines, b)
	}
	lines = append(lines, "", th.paint(stDim, loc.T(i18n.LookupsLater)))
	return lines, firstChoice
}

// questionBox places the card: its lines, top row and left column on the screen.
func (m *Model) questionBox() (box []string, top, left, firstChoice int) {
	width := min(m.w-4, questionWidth)
	lines, first := m.questionLines(width - 4)
	framed := m.th.box(lines, width, stFrame)
	// A blank cell around the card keeps it apart from the screen under it; in the rich mode the
	// card is on the surface colour.
	box = append(box, m.th.fill("", width+2, colSurf))
	for _, l := range framed {
		box = append(box, m.th.fill(" "+l+" ", width+2, colSurf))
	}
	box = append(box, m.th.fill("", width+2, colSurf))
	if m.th.rich {
		// The chosen answer on the selection colour, inside the frame: where the arrows go.
		edge := m.th.fill(" "+m.th.paint(stFrame, m.th.boxChars()[5])+" ", 3, colSurf)
		_, line := splitBG(m.button(m.loc.T([]*i18n.Msg{i18n.LookupsYes, i18n.LookupsNo}[m.askCursor]), true))
		box[2+first+m.askCursor] = edge + m.th.fill(line, width-4, colSelBG) + edge
	}
	// Centred, but below the header, so the greeting stays readable.
	top = max((m.h-len(box))/2, 0)
	if m.bodyTop()+len(box) <= m.h {
		top = max(top, m.bodyTop())
	}
	left = max((m.w-width-2)/2, 0)
	return box, top, left, first + 2
}

// overlayQuestion lays the card over the finished screen lines.
func (m *Model) overlayQuestion(out []string) {
	box, top, left, _ := m.questionBox()
	for i, b := range box {
		y := top + i
		if y >= len(out) {
			break
		}
		line := out[y]
		w := ansi.StringWidth(line)
		if w < left {
			line += strings.Repeat(" ", left-w)
			w = left
		}
		bw := ansi.StringWidth(b)
		rest := ""
		if w > left+bw {
			rest = ansi.TruncateLeft(line, left+bw, "")
		}
		reset := ""
		if m.th.color {
			// A style cut open on the left must not run into the card.
			reset = ansi.ResetStyle
		}
		out[y] = ansi.Truncate(line, left, "") + reset + b + reset + rest
	}
}

func (m *Model) askClick(ms tea.Mouse) tea.Cmd {
	box, top, left, first := m.questionBox()
	if ms.X < left || ms.X >= left+ansi.StringWidth(box[0]) {
		return nil
	}
	switch ms.Y - top {
	case first:
		m.answer(true)
	case first + 1:
		m.answer(false)
	}
	return nil
}
