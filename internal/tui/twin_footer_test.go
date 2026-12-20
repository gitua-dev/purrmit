package tui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
)

// sameNamesHome is real-shapes with one more skill called "api-docs" in ~/.claude/skills and in
// ~/.agents/skills, as on a real machine: two things, one name, one kind.
func sameNamesHome(t *testing.T) *env.Env {
	t.Helper()
	_, e := realInput(t, "real-shapes")
	for _, dir := range []string{"{home}/.claude/skills/api-docs", "{home}/.agents/skills/api-docs"} {
		p, ok := e.Expand(dir)
		if !ok {
			t.Fatal(dir)
		}
		if err := os.MkdirAll(p, 0o700); err != nil {
			t.Fatal(err)
		}
		body := "---\nname: api-docs\ndescription: Adapts the answer to the reader.\n---\n\n# api-docs\n"
		if err := os.WriteFile(filepath.Join(p, "SKILL.md"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

func fineOpen(in tui.Input) tui.Input {
	in = secondLaunch(in)
	in.View = store.View{Groups: map[string]store.GroupState{"home/fine": {Open: true}}}
	return in
}

// At 134 columns the folder of a twin came last in the row, so it was the first
// thing cut, and the pane did not show it. It now stands before the apps, in the row and in the
// pane; at the narrowest wide layout it is still whole.
func TestTwinFolderStaysWhenCut(t *testing.T) {
	e := sameNamesHome(t)
	for _, w := range []int{134, 112} {
		m := start(t, fineOpen(inputFor(e)), w, 60)
		f := plain(m)
		for _, want := range []string{"скіл · .claude · ", "скіл · .agents · ", "скіл · config · ", "скіл · antigravity · "} {
			if !strings.Contains(f, want) {
				t.Errorf("%d: no row %q:\n%s", w, want, f)
			}
		}
		// One thing loaded by two apps from two folders is one thing, not a twin.
		if l := lineText(f, "agent-hub"); strings.Contains(l, ".claude") {
			t.Errorf("%d: agent-hub got a folder: %q", w, l)
		}
		toLine("api-docs  ")(t, m)
		press(m, "down")
		for range 30 {
			if strings.Contains(selectedLine(m), "api-docs") && strings.Contains(selectedLine(m), ".agents") {
				break
			}
			press(m, "down")
		}
		if n := strings.Count(plain(m), ".agents"); n < 2 {
			t.Errorf("%d: the pane of the second api-docs does not name its folder:\n%s", w, plain(m))
		}
	}
}

// The other lists that name a thing tell twins apart the same way: search.
func TestTwinFolderInSearch(t *testing.T) {
	m := start(t, secondLaunch(inputFor(sameNamesHome(t))), 134, 40)
	press(m, "/", "summarize")
	f := plain(m)
	if !strings.Contains(f, "config") || !strings.Contains(f, "antigravity") {
		t.Errorf("search does not tell the two summarize apart:\n%s", f)
	}
}

// On Overview after PgDn the preview went up with the list and lost its first
// lines (on a long list it was gone). The preview starts at the top of the window instead.
func TestPreviewStaysAfterPgDn(t *testing.T) {
	m := start(t, fineOpen(inputFor(sameNamesHome(t))), 134, 40)
	press(m, "down")
	for i := range 4 {
		press(m, "pgdown")
		line := selectedLine(m)
		line = line[strings.Index(line, "│")+len("│"):]
		sel := strings.Fields(strings.NewReplacer("›", " ", "▌", " ", "✓", " ", "▲", " ", "✗", " ").Replace(line))
		if len(sel) == 0 {
			t.Fatalf("no selection:\n%s", plain(m))
		}
		name := sel[0]
		if isHeader(selectedLine(m)) {
			continue
		}
		seen := false
		for _, l := range strings.Split(ansi.Strip(m.Frame()), "\n") {
			r := []rune(l)
			// At 134 columns the text of the pane starts at column 92, the list ends before 90.
			if len(r) > 92 && strings.HasPrefix(string(r[92:]), name) {
				seen = true
			}
		}
		if !seen {
			t.Errorf("PgDn %d: the preview of %q does not start with its name:\n%s", i+1, name, plain(m))
		}
	}
}

// At 80 columns the footer ended after "/ пошук"; help and quit were gone. They
// stay on every screen, in both languages.
func TestFooterKeepsHelpAndQuit(t *testing.T) {
	for _, loc := range []string{localeUK, localeEN} {
		in := secondLaunch(demoInput())
		in.Locale = loc
		m := start(t, in, 80, 24)
		// What the footer of a screen offers on a wide window it still offers at 80 columns.
		foot := func(w int) string {
			m.Send(tea.WindowSizeMsg{Width: w, Height: 24})
			lines := strings.Split(ansi.Strip(m.Frame()), "\n")
			return lines[len(lines)-1]
		}
		check := func(where string) {
			t.Helper()
			wide, narrow := foot(200), foot(80)
			for _, k := range []string{"  ? ", "  q "} {
				if strings.Contains(wide, k) && !strings.Contains(narrow, k) {
					t.Errorf("%s %s: %q lost at 80 columns: %q (wide: %q)", loc, where, strings.TrimSpace(k), narrow, wide)
				}
			}
		}
		check("home")
		press(m, "2")
		check("apps")
		press(m, "1")
		toItem(t, m)
		press(m, "enter")
		check("card")
	}
}
