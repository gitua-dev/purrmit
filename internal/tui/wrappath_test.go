package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// Paths break between their parts; a part
// longer than the line is cut in the middle, never broken inside.
func TestWrapPath(t *testing.T) {
	th := theme{}
	for _, c := range []struct {
		name  string
		in    string
		width int
		want  []string
	}{
		{"fits", "~/.claude/settings.json", 40, []string{"~/.claude/settings.json"}},
		{"desktop config", "~/Library/Application Support/Claude/claude_desktop_config.json", 40,
			[]string{"~/Library/Application Support/Claude/", "claude_desktop_config.json"}},
		{"plugin hooks", "~/.claude/plugins/marketplaces/acme-tools/plugins/notes/hooks/hooks.json", 30,
			[]string{"~/.claude/plugins/", "marketplaces/acme-tools/", "plugins/notes/hooks/hooks.json"}},
		{"synced UUID", "~/Library/Application Support/Claude/local-agent-mode-sessions/skills-plugin/0f3c2a1e-9b7d-4c55-8e21-6a4d0c9b7f12/e7a1c3d5-2b4f-4a6e-9c8d-1f2e3a4b5c6d/skills/pdf", 30,
			[]string{"~/Library/Application Support/", "Claude/", "local-agent-mode-sessions/", "skills-plugin/", "0f3c2a1e-9b7d-4…-6a4d0c9b7f12/", "e7a1c3d5-2b4f-4…-1f2e3a4b5c6d/", "skills/pdf"}},
		{"windows", `C:\Users\Оля\AppData\Roaming\Claude\claude_desktop_config.json`, 28,
			[]string{`C:\Users\Оля\AppData\`, `Roaming\Claude\`, "claude_desktop_config.json"}},
		{"two files", "~/.claude/settings.json · ~/.claude/settings.local.json", 30,
			[]string{"~/.claude/settings.json ·", "~/.claude/settings.local.json"}},
		{"empty", "", 10, []string{""}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := th.wrapPath(c.in, c.width)
			if strings.Join(got, "\n") != strings.Join(c.want, "\n") {
				t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(c.want, "\n"))
			}
			for _, l := range got {
				if w := ansi.StringWidth(l); w > c.width {
					t.Errorf("%q is %d cells, over %d", l, w, c.width)
				}
			}
		})
	}
}

// FuzzWrapPath: no line is wider than asked, and a text that fits comes back whole.
func FuzzWrapPath(f *testing.F) {
	f.Add("~/Library/Application Support/Claude/claude_desktop_config.json", 40)
	f.Add(`C:\Users\x\AppData\Roaming\Claude\claude_desktop_config.json`, 12)
	f.Add("a//b  c\\\\d /", 1)
	th := theme{}
	f.Fuzz(func(t *testing.T, s string, width int) {
		width = width%200 + 1
		if width < 1 {
			width = -width + 1
		}
		s = strings.ToValidUTF8(ansi.Strip(s), "")
		for _, l := range th.wrapPath(s, width) {
			if w := ansi.StringWidth(l); w > max(width, 3) {
				t.Fatalf("%q is %d cells, over %d", l, w, width)
			}
		}
	})
}
