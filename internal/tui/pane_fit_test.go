package tui_test

import (
	"strings"
	"testing"
)

// At 112×30 the last line of the preview of home ("Enter відкрити картку з
// діями") fell under the window. A preview that does not fit keeps that line and cuts above it.
func TestPreviewKeepsItsLastLine(t *testing.T) {
	for _, size := range [][2]int{{112, 30}, {134, 40}, {120, 26}} {
		m := start(t, secondLaunch(demoInput()), size[0], size[1])
		for range 7 {
			// A group header previews the group, its last line is "Enter згорнути", or
			// "Enter розгорнути" for a closed one.
			last := "відкрити картку з діями"
			if l := selectedLine(m); isHeader(l) {
				last = "Enter згорнути"
				if strings.Contains(l, "[+]") || strings.Contains(l, "▸") {
					last = "Enter розгорнути"
				}
			}
			if f := plain(m); !strings.Contains(f, last) {
				t.Fatalf("%dx%d: the preview lost its last line %q:\n%s", size[0], size[1], last, f)
			}
			press(m, "down")
		}
	}
}
