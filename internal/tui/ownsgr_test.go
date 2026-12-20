package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// A sequence that is well formed and sets a style or colour the theme never writes is not the
// theme's: it would conceal text, blink, change the font or paint over the background.
func TestFrameKeepsOnlyTheThemesSGR(t *testing.T) {
	own := []string{
		"\x1b[m", "\x1b[0m", "\x1b[1m", "\x1b[7m", "\x1b[39m", "\x1b[49m",
		"\x1b[38;2;101;179;255m", "\x1b[1;38;2;241;148;161m", "\x1b[90m", "\x1b[93m", "\x1b[34m",
		"\x1b[38;2;233;237;245;48;2;12;17;27m",
	}
	for _, seq := range own {
		if !ownSequence(seq) {
			t.Errorf("the theme's own %q is dropped", seq)
		}
	}
	foreign := []string{
		"\x1b[8m", "\x1b[5m", "\x1b[6m", "\x1b[11m", "\x1b[9m", "\x1b[53m", "\x1b[3m", "\x1b[4m",
		"\x1b[1;8m", "\x1b[38;2;1;2;3m", "\x1b[48;2;12;17;26m", "\x1b[38;5;196m", "\x1b[31;5m",
		"\x1b[38:2::101:179:255m", "\x1b[38;9m", "\x1b[38;2;1m", "\x1b[58;5;1m", "\x1b[999m",
	}
	for _, seq := range foreign {
		if ownSequence(seq) {
			t.Errorf("the foreign %q is kept", seq)
		}
	}
}

// A value that carries a sequence of another colour or style reaches the last step of a frame
// and stops there, whatever call site let it through: the text stays, the sequence goes.
func TestFrameDropsASequenceCarriedByAValue(t *testing.T) {
	m := &Model{w: 60, h: 3}
	for _, v := range []string{"\x1b[8m", "\x1b[5m", "\x1b[38;2;1;2;3m", "\x1b[31;5m"} {
		rows := make([][]piece, m.h)
		rows[0] = []piece{{"name " + v + "secret" + ansi.ResetStyle, m.w, lineBase}}
		got := m.finish(rows, nil)
		if strings.Contains(strings.ReplaceAll(got, ansi.ResetStyle, ""), "\x1b") || !strings.Contains(got, "name secret") {
			t.Errorf("%q: the frame is %q", v, got)
		}
	}
}

// Whatever sequence a value carries, deciding on it neither panics nor lets through a setting the
// theme does not write.
func FuzzThemeOwns(f *testing.F) {
	for _, s := range []string{"\x1b[m", "\x1b[38;2;1;2;3m", "\x1b[1;8m", "\x1b[38;5m", "\x1b[38:2::1:2:3m", "\x1b[;;;m", "\x1b[99999999999m"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, seq string) {
		if !themeOwns(seq) {
			return
		}
		params, ok := sgrParams(seq)
		if !ok {
			t.Fatalf("%q is kept and cannot be read", seq)
		}
		for _, p := range params {
			if !themeSGR()[p] {
				t.Fatalf("%q is kept with the setting %q the theme does not write", seq, p)
			}
		}
	})
}
