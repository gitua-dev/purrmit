package tui_test

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/tui"
)

// Where the arrows go is always visible: exactly one selection on the screen
// carries the focused mark, the blue bar on the selection colour (rich), "›" (16 colours, no
// colour) or ">" (ASCII); every other selection is a grey bar on the surface colour, "·" or "-".

// plainMark finds a focused mark of the plain modes: at the start of a row's region, before a
// space. The header row (crumbs "ОГЛЯД › HOOK") and the footer ("→ Enter") are left out.
var (
	plainMark = regexp.MustCompile(`(^|[ │])›[ 1-5]`)
	asciiMark = regexp.MustCompile(`(^|[ |])>[ 1-5]`)
	blurMark  = regexp.MustCompile(`(^|[ │|])[·-] `)
)

// selectedLine is the line of the frame with the focused mark, in any mode.
func selectedLine(m *tui.Model) string {
	lines := strings.Split(m.Frame(), "\n")
	for y, l := range lines {
		if y == 1 || y == len(lines)-1 {
			continue
		}
		for _, c := range sgrCells(l) {
			if c.r == '▌' && c.fg == blueFG && c.bg == selBG {
				return ansi.Strip(l)
			}
		}
		if s := ansi.Strip(l); plainMark.MatchString(s) || asciiMark.MatchString(s) {
			return s
		}
	}
	return ""
}

// isHeader reports a selected line that is the header of a group.
func isHeader(line string) bool {
	return strings.ContainsAny(line, "▾▸") || strings.Contains(line, "[-]") || strings.Contains(line, "[+]")
}

// toItem moves the cursor from the top of the list to its first thing that is not fine (a row
// with ✗ or ▲ that is not a group header).
func toItem(t *testing.T, m *tui.Model) {
	t.Helper()
	press(m, "home")
	for range 80 {
		if l := selectedLine(m); !isHeader(l) && strings.ContainsAny(l, "✗▲") {
			return
		}
		press(m, "down")
	}
	t.Fatalf("no item to select:\n%s", plain(m))
}

// sgrCell is a cell of a rich frame with the SGR parameters of its colours.
type sgrCell struct {
	r      rune
	fg, bg string
}

// sgrCells reads a line of a frame as the terminal would, keeping the colours of each cell. OSC
// sequences (hyperlinks) take no cell.
func sgrCells(line string) []sgrCell {
	var out []sgrCell
	fg, bg := "", ""
	for i := 0; i < len(line); {
		if line[i] == 0x1b && i+1 < len(line) && line[i+1] == ']' {
			j := i + 2
			for j < len(line) && line[j] != 0x07 && (line[j] != 0x1b || j+1 >= len(line) || line[j+1] != '\\') {
				j++
			}
			if j < len(line) && line[j] == 0x1b {
				j++
			}
			i = j + 1
			continue
		}
		if line[i] == 0x1b && i+1 < len(line) && line[i+1] == '[' {
			j := i + 2
			for j < len(line) && (line[j] < 0x40 || line[j] > 0x7e) {
				j++
			}
			if j < len(line) && line[j] == 'm' {
				ps := strings.Split(line[i+2:j], ";")
				for k := 0; k < len(ps); k++ {
					n, _ := strconv.Atoi(ps[k])
					switch {
					case ps[k] == "" || n == 0:
						fg, bg = "", ""
					case n == 39:
						fg = ""
					case n == 49:
						bg = ""
					case n == 38 || n == 48:
						end := min(k+5, len(ps))
						if k+1 < len(ps) && ps[k+1] == "5" {
							end = min(k+3, len(ps))
						}
						if n == 38 {
							fg = strings.Join(ps[k:end], ";")
						} else {
							bg = strings.Join(ps[k:end], ";")
						}
						k = end - 1
					case n >= 30 && n <= 37, n >= 90 && n <= 97:
						fg = ps[k]
					case n >= 40 && n <= 47, n >= 100 && n <= 107:
						bg = ps[k]
					}
				}
			}
			i = j + 1
			continue
		}
		r := []rune(line[i:])[0]
		for range max(ansi.StringWidth(string(r)), 1) {
			out = append(out, sgrCell{r: r, fg: fg, bg: bg})
		}
		i += len(string(r))
	}
	return out
}

// The rich mode's colours of the marks.
const (
	blueFG = "38;2;101;179;255"
	selBG  = "48;2;30;50;75"
	greyFG = "38;2;41;58;81"
	surfBG = "48;2;21;29;43"
)

// focusMarks counts the focused and the blurred selections of a frame in the mode it was drawn
// in. A bar that runs down two lines of one selection counts once.
func focusMarks(frame, mode string) (focused, blurred int) {
	lines := strings.Split(frame, "\n")
	type at struct{ x, y int }
	if mode == "rich" {
		seen := map[at]bool{}
		blur := map[at]bool{}
		for y, l := range lines {
			for x, c := range sgrCells(l) {
				if c.r != '▌' {
					continue
				}
				switch {
				case c.fg == blueFG && c.bg == selBG:
					if !seen[at{x, y - 1}] {
						focused++
					}
					seen[at{x, y}] = true
				case c.fg == blueFG && c.bg == surfBG && (strings.Contains(l, "▏") ||
					strings.Contains(l, "встав посилання на скіл") || strings.Contains(l, "paste a link to a skill")):
					// The bar of the check field while the focus is in its section: its line with the
					// cursor or the hint. The home invite callout has a blue
					// bar too, but it is not a selection and is not counted.
					focused++
				case c.fg == greyFG:
					if !blur[at{x, y - 1}] {
						blurred++
					}
					blur[at{x, y}] = true
				}
			}
		}
		return focused, blurred
	}
	re := plainMark
	if mode == "ascii" {
		re = asciiMark
	}
	for y, l := range lines {
		if y == 1 || y == len(lines)-1 {
			continue
		}
		l = ansi.Strip(l)
		focused += len(re.FindAllStringIndex(l, -1))
		blurred += len(blurMark.FindAllStringIndex(l, -1))
	}
	return focused, blurred
}

// modes are the four ways of drawing.
var modes = []struct {
	name string
	set  func(*tui.Input)
}{
	{"rich", func(in *tui.Input) { in.Depth = tui.DepthRich }},
	{"16", func(in *tui.Input) { in.Depth = tui.Depth16 }},
	{"none", func(in *tui.Input) { in.Color = false }},
	{"ascii", func(in *tui.Input) { in.ASCII = true; in.Color = false }},
}

// The rule: a frame never shows two focused marks. It shows exactly one wherever the
// focused place has something to choose, the check field while keys go into it included. It may
// show none only where nothing is selectable: the arrows scroll a static text (help, about), the
// search found
// nothing, the scan is running, there is nothing to list (no apps; an app with no extensions
// whose settings cannot be read), or a card has no actions.
var noSelection = map[string]bool{
	"help": true, "about": true, "home-no-apps": true, "search-nothing": true, "scan": true,
	"card-managed": true, "card-read-only-not-working": true, "app-broken": true,
}

// Every screen of the golden cases, in every mode, wide and narrow, against the rule above.
func TestOneFocusMark(t *testing.T) {
	envtest.SkipUnderRace(t)
	for _, mode := range modes {
		for _, size := range [][2]int{{134, 40}, {80, 24}} {
			for _, c := range frameCases {
				t.Run(mode.name+"/"+sizeName(size)+"/"+c.name, func(t *testing.T) {
					m := runCase(t, c, size[0], size[1], mode.set)
					focused, _ := focusMarks(m.Frame(), mode.name)
					want := 1
					if noSelection[c.name] {
						want = 0
					}
					if strings.HasPrefix(m.Screen(), "card:") && c.name != "card-confirm" {
						// A card as it opens has nothing chosen, and a
						// card without actions has nothing to choose.
						want = 0
					}
					if focused != want {
						t.Fatalf("%d focused marks, want %d:\n%s", focused, want, ansi.Strip(m.Frame()))
					}
				})
			}
		}
	}
}

// The marks move with the focus: with the right pane focused the list of apps and the
// menu keep their selection blurred; with the menu focused both lists are blurred.
func TestFocusMarksMove(t *testing.T) {
	for _, mode := range modes {
		for _, c := range []struct {
			name, menu, focused string
			blurred             []string
		}{
			{"apps-right", "2 Застосунки", "pdf-tools", []string{"Claude Code   ", "2 Застосунки"}},
			{"menu-focus", "2 Застосунки", "2 Застосунки", []string{"Claude Code   ", "pdf-tools"}},
			{"home-more", "1 Огляд", "pdf-tools", []string{"1 Огляд"}},
			{"menu-focus-home", "1 Огляд", "1 Огляд", []string{"pdf-tools"}},
		} {
			t.Run(mode.name+"/"+c.name, func(t *testing.T) {
				m := runCase(t, caseNamed(t, c.name), 134, 40, mode.set)
				frame := m.Frame()
				if focused, _ := focusMarks(frame, mode.name); focused != 1 {
					t.Fatalf("%d focused marks:\n%s", focused, ansi.Strip(frame))
				}
				if l := markedLine(frame, mode.name, true, c.focused); l == "" {
					t.Errorf("%q has no focused mark:\n%s", c.focused, ansi.Strip(frame))
				}
				for _, b := range c.blurred {
					if l := markedLine(frame, mode.name, false, b); l == "" {
						t.Errorf("%q has no blurred mark:\n%s", b, ansi.Strip(frame))
					}
				}
			})
		}
	}
}

// markedLine is the line with text whose selection mark is focused (or blurred); "" when none.
func markedLine(frame, mode string, focused bool, text string) string {
	for _, l := range strings.Split(frame, "\n") {
		plainLine := ansi.Strip(l)
		i := strings.Index(plainLine, text)
		if i < 0 {
			continue
		}
		before := []rune(plainLine[:i])
		if mode == "rich" {
			cs := sgrCells(l)
			for x := len(before) - 1; x >= 0 && x < len(cs); x-- {
				if cs[x].r == '▌' {
					if focused && cs[x].fg == blueFG && cs[x].bg == selBG || !focused && cs[x].fg == greyFG && cs[x].bg != selBG {
						return plainLine
					}
					break
				}
			}
			continue
		}
		want := map[string][2]string{"16": {"›", "·"}, "none": {"›", "·"}, "ascii": {">", "-"}}[mode]
		mark := want[1]
		if focused {
			mark = want[0]
		}
		// The mark is the last sign before the text, in the same region.
		seg := strings.TrimRight(string(before), " ")
		for _, sym := range []string{"✗", "▲", "✓", "[x]", "[!]", "[v]", "▾", "▸", "[-]", "[+]"} {
			seg = strings.TrimRight(strings.TrimSuffix(seg, sym), " ")
		}
		if strings.HasSuffix(seg, mark) {
			return plainLine
		}
	}
	return ""
}
