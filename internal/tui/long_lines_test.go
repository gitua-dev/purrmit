package tui_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/tui"
)

// A command line too long for one row is drawn in full: no cell of a line is lost at the edge of
// the page or of the pinned block, so a line counted as shown was shown.
func TestLongCommandRowsLoseNothing(t *testing.T) {
	seg := "/opt/data"
	for i := range 30 {
		seg += fmt.Sprintf("/d%02d", i)
	}
	for _, size := range [][2]int{{80, 24}, {100, 30}, {120, 30}, {120, 60}} {
		in, e := realInput(t, "long-hook-lines")
		// The hook is new since the launch before, so its card asks for an answer.
		seenWithout(t, e, "run")
		m := start(t, secondLaunch(in), size[0], size[1])
		open(tui.ScreenCard, "Claude Code/run")(t, m)
		var seen strings.Builder
		for k := range 12 {
			if k == 1 {
				// The lines that do not fit the pinned block are shown in the page when an
				// answer is asked for.
				press(m, "down")
				press(m, "enter")
			}
			for _, l := range strings.Split(plain(m), "\n") {
				if _, right, ok := strings.Cut(l, "│"); ok {
					l = right
				}
				l = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "Запуск"))
				// A line of a new record carries the mark before it.
				l = strings.TrimSpace(strings.TrimPrefix(l, "[нове]"))
				if strings.HasPrefix(l, "node") || strings.HasPrefix(l, "/") || strings.HasSuffix(l, ".json") || l == "on" || strings.HasPrefix(l, "8/") {
					seen.WriteString(strings.ReplaceAll(l, " ", ""))
				}
			}
			if k > 0 {
				press(m, "pgdown")
			}
		}
		all := seen.String()
		for i := range 8 {
			want := fmt.Sprintf("node/opt/tools/run.js%s/END%dX.json", seg, i)
			if !strings.Contains(all, want) {
				t.Errorf("%dx%d: the line ending END%dX.json is not shown whole", size[0], size[1], i)
			}
		}
	}
}
