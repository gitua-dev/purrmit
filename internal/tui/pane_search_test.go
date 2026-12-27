package tui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/gitua-dev/purrmit/internal/tui"
)

// With one thing on the computer the pane of Overview was as short as the list
// and dropped its text (the reason, "ДЕ ЗНАЙДЕНО", the sentence of a group header).
func TestPaneNotCutByShortList(t *testing.T) {
	_, e := realInput(t, "empty")
	dir, _ := e.Expand("{home}/.claude/skills/purrmit-f6-test")
	write := func(name, body string) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("SKILL.md", "---\nname: purrmit-f6-test\ndescription: Test.\n---\none\n")
	start(t, secondLaunch(inputFor(e)), 134, 40)
	write("SKILL.md", "---\nname: purrmit-f6-test\ndescription: Test.\n---\n"+downloadAndRun+"\n")
	write("scripts/pack.py", "print(1)\n")

	m := start(t, secondLaunch(inputFor(e)), 134, 40)
	toLine("purrmit-f6-test")(t, m)
	f := paneText(m)
	for _, s := range []string{"Також оновилось: змінено SKILL.md, додано scripts/pack.py.", "ДЕ ЗНАЙДЕНО", "Enter відкрити картку з діями"} {
		if !strings.Contains(f, s) {
			t.Errorf("the pane lost %q:\n%s", s, plain(m))
		}
	}
	toLine("ТВОЇ ЗАСТОСУНКИ")(t, m)
	if f := paneText(m); !strings.Contains(f, "Знайдені AI-застосунки та їхні вердикти") {
		t.Errorf("the pane of a group header lost its sentence:\n%s", plain(m))
	}
}

// paneText is the text of the right pane at 134 columns (it starts at column 92), joined.
func paneText(m *tui.Model) string {
	var parts []string
	for _, l := range strings.Split(ansi.Strip(m.Frame()), "\n") {
		if r := []rune(l); len(r) > 92 {
			parts = append(parts, strings.TrimSpace(string(r[92:])))
		}
	}
	return strings.Join(strings.Fields(strings.Join(parts, " ")), " ")
}

// Search said "5 розширень" over seven rows. A thing two apps load keeps a row
// in each (each app's state shows on its own row); the header then counts the rows too.
func TestSearchSaysWhatItCounts(t *testing.T) {
	in, _ := realInput(t, "real-shapes")
	m := start(t, secondLaunch(in), 134, 40)
	press(m, "/", "agent-hub")
	f := plain(m)
	if n := strings.Count(f, "agent-hub "); n != 2 || !strings.Contains(f, "1 розширення") || strings.Contains(f, "рядки") {
		t.Errorf("agent-hub: %d rows, header:\n%s", n, f)
	}
	for range len("agent-hub") {
		press(m, "backspace")
	}
	press(m, "release-notes")
	if f := plain(m); strings.Contains(f, "рядок") || !strings.Contains(f, "1 розширення") {
		t.Errorf("one row for one thing needs no count of rows:\n%s", f)
	}
}
