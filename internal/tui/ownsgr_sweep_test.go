package tui_test

import (
	"testing"

	"github.com/gitua-dev/purrmit/internal/tui"
)

// Every sequence the interface itself writes passes the last step of a frame: its home, every app,
// every card on both tabs and the help, in each colour depth and in ASCII.
func TestEveryColourOfTheThemeSurvivesTheFrame(t *testing.T) {
	for _, depth := range []tui.Depth{tui.DepthRich, tui.Depth16} {
		restore := tui.KeepAndRecordSequences()
		m := start(t, secondLaunch(demoInput()), 120, 40)
		m.SetDepth(depth)
		look := func(string) { _ = m.Frame() }
		look("home")
		m.EachApp(look)
		m.EachCard(func(name string) {
			look(name)
			press(m, "tab")
			look(name)
		})
		press(m, "?")
		look("help")
		total, foreign := restore()
		if total < 1000 {
			t.Errorf("depth %d: only %d sequences were looked at", depth, total)
		}
		if len(foreign) > 0 {
			t.Errorf("depth %d: the interface writes sequences its own filter does not know: %q", depth, foreign[:min(5, len(foreign))])
		}
	}
}
