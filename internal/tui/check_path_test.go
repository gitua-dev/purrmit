package tui_test

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
)

// A folder name chosen from a list (it came from a download or a folder) reaches the
// terminal clean on the progress screen and on the failure screen, not as it is.
func TestChosenPathReachesTheTerminalClean(t *testing.T) {
	const rlo = "\u202e"
	wd := newWorld(t, "2026-12-06T10:00:00Z")
	wd.file("work/two/notes/SKILL.md", "---\nname: notes\n---\nx\n")
	wd.file("work/two/pdf"+rlo+"forms/SKILL.md", "---\nname: pdf\n---\nx\n")
	for _, fail := range []bool{false, true} {
		in := secondLaunch(demoInput())
		in.Env = wd.env
		in.Settings.Lookups = store.LookupsNo
		in.Check = func(ctx context.Context, text string, lookups bool, progress func(check.Step)) (*check.Report, error) {
			if !strings.Contains(text, rlo) {
				return wd.run(ctx, text, lookups, progress)
			}
			if fail {
				return nil, &check.Failure{State: check.StateNothing, Local: text}
			}
			return midway(ctx, text, lookups, progress)
		}
		m := tui.New(in)
		m.Send(tea.WindowSizeMsg{Width: 120, Height: 30})
		drive(m, m.LoadNowCmd(), 10)
		enterLink(m, "~/work/two", 10)
		if !strings.HasPrefix(m.Screen(), "check:several") {
			t.Fatalf("screen %s:\n%s", m.Screen(), plain(m))
		}
		press(m, "down")
		cmd := m.Send(key("enter"))
		if fail {
			// The progress case blocks until cancelled: its frame is the one drawn now.
			drive(m, cmd, 3)
		}
		frame := plain(m)
		if strings.Contains(frame, rlo) || !strings.Contains(frame, "forms") {
			t.Errorf("fail %v, screen %s: the chosen path is not clean:\n%q", fail, m.Screen(), frame)
		}
	}
}
