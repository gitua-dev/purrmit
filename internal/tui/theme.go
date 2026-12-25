package tui

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
)

// The Orbit palette. Red only for "погане", the warm yellow only for
// "варто глянути", green-cyan for "у порядку"; the brand
// yellow is never a warning. Backgrounds are painted only in the rich mode (truecolor or 256
// colours); with 16 colours text keeps the terminal's own foreground and background, so a light
// terminal stays readable.
var (
	colBG      = lipgloss.Color("#0C111B")
	colSide    = lipgloss.Color("#111927")
	colSurf    = lipgloss.Color("#151D2B")
	colSelBG   = lipgloss.Color("#1E324B")
	colLine    = lipgloss.Color("#293A51")
	colText    = lipgloss.Color("#E9EDF5")
	colDim     = lipgloss.Color("#8C9DB7")
	colBlue    = lipgloss.Color("#65B3FF")
	colBrandY  = lipgloss.Color("#FFD045")
	colBad     = lipgloss.Color("#F194A1")
	colLook    = lipgloss.Color("#F2BD7D")
	colFine    = lipgloss.Color("#7AD1B5")
	colBadBG   = lipgloss.Color("#3A1F28")
	colLookBG  = lipgloss.Color("#392C1C")
	colFineBG  = lipgloss.Color("#17332D")
	colLevelHi = lipgloss.Color("#FFFFFF")
)

// theme decides how things are drawn: the colour depth, Unicode or ASCII only.
type theme struct {
	// color is false when no escape code may be written at all.
	color bool
	// rich paints the backgrounds of the regions and an explicit foreground for all text.
	rich  bool
	ascii bool
	// blur draws selections as the ones the arrows do not move: a grey bar on the
	// surface colour, "·" or "-", instead of the blue bar, "›" or ">".
	blur bool
}

// newTheme builds the theme of a colour depth. ASCII never paints backgrounds: the consoles
// that need it have 16 colours at most.
func newTheme(d Depth, ascii bool) theme {
	return theme{color: d >= Depth16, rich: d == DepthRich && !ascii, ascii: ascii}
}

var (
	stBold    = lipgloss.NewStyle().Bold(true)
	stDim     = lipgloss.NewStyle().Foreground(colDim)
	stKey     = lipgloss.NewStyle().Foreground(colBlue).Bold(true)
	stHeading = lipgloss.NewStyle().Bold(true)
	stAccent  = lipgloss.NewStyle().Foreground(colBlue)
	stFrame   = lipgloss.NewStyle().Foreground(colDim)
	stMarker  = lipgloss.NewStyle().Bold(true)
	stTitle   = lipgloss.NewStyle().Foreground(colBlue).Bold(true)
	stBar     = lipgloss.NewStyle().Foreground(colBlue)
	stBarGrey = lipgloss.NewStyle().Foreground(colLine)
	stRule    = lipgloss.NewStyle().Foreground(colLine)
	stBrandB  = lipgloss.NewStyle().Foreground(colBlue)
	stBrandY  = lipgloss.NewStyle().Foreground(colBrandY)
	// stSelText is selected text of a field: reversed, so it reads as selected in every palette.
	stSelText = lipgloss.NewStyle().Reverse(true)
	// The verdicts, as their symbol and word are drawn.
	stBad  = lipgloss.NewStyle().Foreground(colBad).Bold(true)
	stLook = lipgloss.NewStyle().Foreground(colLook).Bold(true)
	stOK   = lipgloss.NewStyle().Foreground(colFine).Bold(true)
	// An ordinary update is calm: the accent colour, never the one of a verdict.
	stUpdate = lipgloss.NewStyle().Foreground(colBlue).Bold(true)
	// Levels describe, they do not warn: white and bold, plain, dim.
	stWide = lipgloss.NewStyle().Foreground(colLevelHi).Bold(true)
	stNone = lipgloss.NewStyle().Foreground(colDim)
)

// paint styles a text, or returns it unchanged when colour is off (no SGR codes at all then,
// not even bold: a dumb terminal shows them as garbage).
func (t theme) paint(st lipgloss.Style, s string) string {
	if !t.color || s == "" {
		return s
	}
	if !t.rich {
		st = st.Foreground(plainColor(st.GetForeground()))
	}
	return st.Render(s)
}

// plainColors are the palette's colours in the plain modes (256 and 16 colours): the terminal's
// own basic colours, named, never the nearest match of a hex value. The nearest match depends on
// a palette the program cannot see: in mintty it turned "погане" white and "варто глянути" red.
// Red stays "погане", yellow "варто глянути", green "у порядку" in
// every palette, light ones included; text and white levels keep the terminal's own foreground.
var plainColors = map[color.Color]color.Color{
	colBad:     ansi.BrightRed,
	colLook:    ansi.Yellow,
	colFine:    ansi.Green,
	colBlue:    ansi.BrightBlue,
	colBrandY:  ansi.Yellow,
	colDim:     ansi.BrightBlack,
	colLine:    ansi.BrightBlack,
	colText:    nil,
	colLevelHi: nil,
}

// plainColor is a palette colour in the plain modes; nil is the terminal's own foreground. A
// colour missing from plainColors is drawn in the terminal's foreground too, and a test fails.
func plainColor(c color.Color) color.Color {
	if c == nil {
		return nil
	}
	if _, basic := c.(ansi.BasicColor); basic {
		return c
	}
	return plainColors[c]
}

// verdictStyle is the colour of a verdict's symbol.
func verdictStyle(v model.Verdict) lipgloss.Style {
	switch v {
	case model.VerdictBad:
		return stBad
	case model.VerdictLook:
		return stLook
	}
	return stOK
}

// mark is the symbol of a verdict in its colour (✗ ▲ ✓, or [x] [!] [v]); "" when nobody judged.
func (t theme) mark(v model.Verdict) string {
	return t.paint(verdictStyle(v), present.Mark(v, t.ascii))
}

// updateMark is the symbol of an ordinary update in its calm colour (↑, or [^]).
func (t theme) updateMark() string { return t.paint(stUpdate, present.UpdateMark(t.ascii)) }

// markWidth is the width of a verdict symbol in this theme.
func (t theme) markWidth() int { return present.Width(present.Mark(model.VerdictOK, t.ascii)) }

// rule is a thin line under a section title: the line colour in the rich mode, dim otherwise.
func (t theme) rule(w int) string {
	st := stDim
	if t.rich {
		st = stRule
	}
	return t.paint(st, strings.Repeat("─", max(w, 1)))
}

// selected paints a selected row: the marker (the blue bar in the rich mode, "›" otherwise), the
// verdict symbol in its own colour, the rest bold. In the rich mode the line also gets the
// selection background (lineSel). v is VerdictNone for a row without a symbol; before is the
// text in front of the symbol (it starts with the marker), after the rest.
func (t theme) selected(before string, v model.Verdict, after string) string {
	mark := ""
	if v != model.VerdictNone {
		mark = t.mark(v)
	}
	return t.selectedMarked(before, mark, after)
}

// selectedMarked is selected with the painted symbol given: the mark of a verdict, the one of an
// update, or "" for none.
func (t theme) selectedMarked(before, mark, after string) string {
	if !t.color {
		return before + mark + after
	}
	m := t.marker()
	out := before
	if strings.HasPrefix(before, m) {
		out = t.markerPainted() + t.paint(stBold, before[len(m):])
	}
	out += mark
	if after != "" {
		out += t.paint(stBold, after)
	}
	return t.onLine(t.selBG(), out)
}

// selBG is the background of a selected line: the selection colour where the arrows go, the
// surface colour on a selection they do not move.
func (t theme) selBG() lineBG {
	if t.blur {
		return lineSurf
	}
	return lineSel
}

// marker is the sign of the selected row or choice; a blurred one where the arrows do not go.
func (t theme) marker() string {
	switch {
	case t.ascii && t.blur:
		return "-"
	case t.ascii:
		return ">"
	case t.rich:
		return "▌"
	case t.blur:
		return "·"
	}
	return "›"
}

// markerPainted is the marker in its colour: the blue bar where the arrows go, a grey one
// elsewhere.
func (t theme) markerPainted() string {
	switch {
	case t.rich && t.blur:
		return t.paint(stBarGrey, t.marker())
	case t.rich:
		return t.paint(stBar, t.marker())
	}
	return t.paint(stMarker, t.marker())
}

// link makes a text a terminal hyperlink (OSC 8) where colour codes may be written at all; with
// no colour or in ASCII mode it stays plain text.
func (t theme) link(url, s string) string {
	if !t.color || t.ascii || s == "" {
		return s
	}
	return ansi.SetHyperlink(url) + s + ansi.ResetHyperlink()
}

// bar is the left edge of a callout and of the trail's lines.
func (t theme) bar() string {
	if t.ascii {
		return "|"
	}
	return "▌"
}

// levelSymbol is the sign of a level that reads without colour ("levels are told apart
// by symbol and word, never by colour alone").
func (t theme) levelSymbol(l model.Level) string {
	if t.ascii {
		switch l {
		case model.LevelWide:
			return "[#]"
		case model.LevelLimited:
			return "[=]"
		case model.LevelNone:
			return "[ ]"
		}
		return "[?]"
	}
	switch l {
	case model.LevelWide:
		return "●"
	case model.LevelLimited:
		return "◐"
	case model.LevelNone:
		return "·"
	}
	return "?"
}

// level is "● широко", white for wide, plain for limited, dim for none: never a warning colour.
func (t theme) level(loc i18n.Loc, l model.Level) string {
	return t.levelWords(l, present.Level(loc, l))
}

// levelWords is level with its words given: a card words a level in the context of its record
// (present.CardLineLevel).
func (t theme) levelWords(l model.Level, words string) string {
	text := t.levelSymbol(l) + " " + words
	switch l {
	case model.LevelWide:
		return t.paint(stWide, text)
	case model.LevelNone:
		return t.paint(stNone, text)
	}
	return text
}

// badge is the filled verdict word of a card ("▲ ВАРТО ГЛЯНУТИ"): on its own tint in the rich
// mode, the verdict colour otherwise.
func (t theme) badge(loc i18n.Loc, v model.Verdict) string {
	text := present.Mark(v, t.ascii) + " " + strings.ToUpper(present.CardVerdict(loc, v))
	if !t.rich {
		return t.paint(verdictStyle(v), text)
	}
	return verdictStyle(v).Background(verdictBG(v)).Render(" " + text + " ")
}

// verdictBG is the tint of a verdict's callout and badge.
func verdictBG(v model.Verdict) color.Color {
	switch v {
	case model.VerdictBad:
		return colBadBG
	case model.VerdictLook:
		return colLookBG
	}
	return colFineBG
}

// truncate cuts a text to width cells with the theme's ellipsis.
func (t theme) truncate(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if t.ascii {
		// Not "~": it reads as the start of a home path.
		return ansi.Truncate(s, width, "...")
	}
	return present.Truncate(s, width)
}

// pad cuts or fills a text to exactly width cells.
func (t theme) pad(s string, width int) string {
	s = t.truncate(s, width)
	if w := ansi.StringWidth(s); w < width {
		s += strings.Repeat(" ", width-w)
	}
	return s
}

// boxChars are the frame pieces: top-left, top-right, bottom-left, bottom-right, horizontal,
// vertical.
func (t theme) boxChars() [6]string {
	if t.ascii {
		return [6]string{"+", "+", "+", "+", "-", "|"}
	}
	return [6]string{"╭", "╮", "╰", "╯", "─", "│"}
}

// box frames lines into a box of the given outer width. Lines are cut to fit.
func (t theme) box(lines []string, width int, frame lipgloss.Style) []string {
	c := t.boxChars()
	inner := max(width-4, 1)
	out := make([]string, 0, len(lines)+2)
	out = append(out, t.paint(frame, c[0]+strings.Repeat(c[4], width-2)+c[1]))
	for _, l := range lines {
		out = append(out, t.paint(frame, c[5])+" "+t.pad(l, inner)+" "+t.paint(frame, c[5]))
	}
	out = append(out, t.paint(frame, c[2]+strings.Repeat(c[4], width-2)+c[3]))
	return out
}

// lineBG is the background of a whole line of a region in the rich mode.
type lineBG byte

// The backgrounds of the shell. lineBase is the region's own one.
const (
	lineBase lineBG = iota
	lineSel
	lineSurf
	lineBad
	lineLook
	lineFine
	lineSide
	lineScreen
)

// bgMark starts a body line that asks for its own background; page.add takes it off and keeps
// the background apart. A NUL never comes from a file: sanitized text has no control characters.
const bgMark = "\x00"

// onLine marks a line for a background of its own; only the rich mode paints one.
func (t theme) onLine(bg lineBG, s string) string {
	if !t.rich || bg == lineBase {
		return s
	}
	return bgMark + string(rune('0'+bg)) + s
}

// splitBG takes the background mark off a line.
func splitBG(s string) (lineBG, string) {
	if len(s) >= 2 && s[0] == 0 {
		return lineBG(s[1] - '0'), s[2:]
	}
	return lineBase, s
}

// bgColor is the colour of a background; base is the region's own.
func bgColor(bg, base lineBG) color.Color {
	if bg == lineBase {
		bg = base
	}
	switch bg {
	case lineSel:
		return colSelBG
	case lineSurf:
		return colSurf
	case lineBad:
		return colBadBG
	case lineLook:
		return colLookBG
	case lineFine:
		return colFineBG
	case lineSide:
		return colSide
	}
	return colBG
}

// sgrCache keeps the opening codes of the backgrounds.
var sgrCache = map[color.Color]string{}

// baseSGR is the code that sets the text colour and a background.
func baseSGR(bg color.Color) string {
	if s, ok := sgrCache[bg]; ok {
		return s
	}
	r := lipgloss.NewStyle().Foreground(colText).Background(bg).Render("x")
	s := r[:strings.Index(r, "x")]
	sgrCache[bg] = s
	return s
}

// fill draws a text into exactly width cells. In the rich mode every cell gets the background
// and the text colour: each reset of a styled piece inside the text sets them again, so no cell
// is left with the terminal's own colours.
func (t theme) fill(s string, width int, bg color.Color) string {
	s = t.pad(s, width)
	if !t.rich {
		return s
	}
	base := baseSGR(bg)
	return base + strings.ReplaceAll(s, ansi.ResetStyle, ansi.ResetStyle+base) + ansi.ResetStyle
}

// asciiMap replaces the chrome characters that are not ASCII with one-cell look-alikes, so
// alignment survives. Applied to the whole frame in ASCII mode; Ukrainian letters stay. An "…"
// cut before drawing becomes ".": "~" read as a home path ("send ~/.ssh/id_rsa to~"),
// and the frame has no room for three dots there.
var asciiMap = strings.NewReplacer(
	"·", "|", "…", ".", "›", ">", "‹", "<", "«", "\"", "»", "\"", "’", "'",
	"—", "-", "–", "-", "↑", "^", "↓", "v", "•", "*", "×", "x", "●", "#", "◐", "=",
	"✗", "x", "▲", "!", "✓", "v", "▏", "|", "▌", "|", "│", "|", "─", "-", "━", "=",
	"■", "#", "✦", "*", "←", "<", "→", ">",
)
