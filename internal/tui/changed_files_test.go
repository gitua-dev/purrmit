package tui_test

import (
	"os"
	"path/filepath"
	"testing"
)

// A changed skill names its files in the row, the pane and the card.
func TestGoldenChangedFiles(t *testing.T) {
	for _, loc := range []string{localeUK, localeEN} {
		t.Run(loc[:2], func(t *testing.T) {
			_, e := realInput(t, "real-shapes")
			start(t, secondLaunch(inputFor(e)), 134, 40) // the first look remembers the files
			dir, _ := e.Expand("{home}/.claude/skills/release-notes")
			body := "---\nname: release-notes\ndescription: Writes release notes.\n---\nchanged\n"
			if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Join(dir, "scripts"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "scripts", "pack.py"), []byte("print(1)\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			in := secondLaunch(inputFor(e))
			in.Locale = loc
			m := start(t, in, 134, 40)
			toLine("release-notes")(t, m)
			t.Run("home", func(t *testing.T) { goldenFrame(t, plain(m)) })
			press(m, "enter")
			t.Run("card", func(t *testing.T) { goldenFrame(t, plain(m)) })
		})
	}
}
