package tui

import (
	"image/color"
	"strings"
	"sync"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// The frame keeps the colour and style sequences the theme writes and no others. A sequence that
// came with a value is dropped, however well formed: a complete SGR sequence of a value could
// conceal text, blink, change the font or paint the text in the colour of its background.

// sgrSet is the parameters of the SGR sequences the theme writes: single style codes ("1", "7",
// "39") and colour forms with their own parameters ("38;2;101;179;255", "90").
type sgrSet map[string]bool

// themeSGR is what the theme can write, found by drawing with every colour of its palette in each
// way it draws them. The resets are the ones lipgloss and the theme write after a piece.
var themeSGR = sync.OnceValue(func() sgrSet {
	set := sgrSet{"": true, "0": true, "22": true, "27": true, "39": true, "49": true}
	palette := []color.Color{
		colBG, colSide, colSurf, colSelBG, colLine, colText, colDim, colBlue, colBrandY, colBad, colLook,
		colFine, colBadBG, colLookBG, colFineBG, colLevelHi,
	}
	// The plain modes use the terminal's own basic colours.
	for i := range 16 {
		palette = append(palette, ansi.BasicColor(i))
	}
	for _, c := range palette {
		for _, st := range []lipgloss.Style{
			lipgloss.NewStyle().Foreground(c),
			lipgloss.NewStyle().Background(c),
			lipgloss.NewStyle().Foreground(c).Bold(true),
			lipgloss.NewStyle().Bold(true),
			lipgloss.NewStyle().Reverse(true),
		} {
			r := st.Render("x")
			seq, _, _ := strings.Cut(r, "x")
			for _, one := range strings.Split(strings.ReplaceAll(seq, "\x1b[", "\x00"), "\x00") {
				if params, ok := sgrParams(one); ok {
					for _, p := range params {
						set[p] = true
					}
				}
			}
		}
	}
	return set
})

// sgrParams splits an SGR sequence (ESC [ ... m) into its settings: a colour setting (38 or 48
// with its parameters) is one entry. ok is false for anything that is not a plain list of
// numbers separated by ";".
func sgrParams(seq string) (params []string, ok bool) {
	seq = strings.TrimPrefix(seq, "\x1b[")
	body, found := strings.CutSuffix(seq, "m")
	if !found || strings.ContainsFunc(body, func(r rune) bool { return (r < '0' || r > '9') && r != ';' }) {
		return nil, false
	}
	if body == "" {
		return []string{""}, true
	}
	parts := strings.Split(body, ";")
	for i := 0; i < len(parts); i++ {
		n := 0
		switch parts[i] {
		case "38", "48":
			switch {
			case i+1 < len(parts) && parts[i+1] == "5":
				n = 2
			case i+1 < len(parts) && parts[i+1] == "2":
				n = 4
			default:
				return nil, false
			}
		}
		if i+n >= len(parts) {
			return nil, false
		}
		params = append(params, strings.Join(parts[i:i+n+1], ";"))
		i += n
	}
	return params, true
}

// themeOwns reports an SGR sequence made only of settings the theme writes.
func themeOwns(seq string) bool {
	if !sanitize.IsSGR(seq) {
		return false
	}
	params, ok := sgrParams(seq)
	if !ok {
		return false
	}
	set := themeSGR()
	for _, p := range params {
		if !set[p] {
			return false
		}
	}
	return true
}
