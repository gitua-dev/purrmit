package tui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/actions"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/tui"
)

// The undo of a switch or of a narrowing puts back only what purrmit changed, and says so: the
// user's own edits of the same entry stay. The undo of a removal still asks to replace the entry
// that took the removed one's place.

// scanned is the record named name of the app, as a scan finds it now.
func scanned(t *testing.T, e *env.Env, app model.ClientID, name string) *model.Extension {
	t.Helper()
	for _, a := range inventory.Load(e).Apps {
		for i := range a.Extensions {
			if a.Spec.ID == app && a.Extensions[i].Name == name {
				return &a.Extensions[i]
			}
		}
	}
	t.Fatalf("no %s in %s", name, app)
	return nil
}

func applyChange(t *testing.T, e *env.Env, c *actions.Change, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if _, err := c.Apply(e); err != nil {
		t.Fatalf("apply: %v", err)
	}
}

// edit replaces old with new in the file, as the user does with an editor.
func edit(t *testing.T, path, old, new string) {
	t.Helper()
	data := read(t, path)
	if !strings.Contains(data, old) {
		t.Fatalf("no %q in:\n%s", old, data)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(data, old, new, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestUndoPutsBackOnlyWhatPurrmitChanged(t *testing.T) {
	codex := func(e *env.Env) string { return filepath.Join(e.Home, ".codex", "config.toml") }
	desktop := func(e *env.Env) string {
		return filepath.Join(e.Home, ".config", "Claude", "claude_desktop_config.json")
	}
	for _, c := range []struct {
		name, set, row string
		app            model.ClientID
		entry          string
		file           func(e *env.Env) string
		change         func(t *testing.T, e *env.Env, ext *model.Extension)
		// old and new are the user's edit of a field purrmit did not touch.
		old, new string
		// kept stays after the undo, gone is purrmit's change, back is what it replaced.
		kept, gone, back string
	}{
		{
			name: "switched off", set: "codex-basic", row: "вимкнено chrome_devtools у Codex",
			app: "codex", entry: "chrome_devtools", file: codex,
			change: func(t *testing.T, e *env.Env, ext *model.Extension) {
				c, err := actions.Prepare(e, ext, actions.Off)
				applyChange(t, e, c, err)
			},
			old: "tool_timeout_sec = 45", new: "tool_timeout_sec = 90",
			kept: "tool_timeout_sec = 90", gone: "90\nenabled = false", back: "90\nenabled = true",
		},
		{
			name: "narrowed", set: "claude-desktop-basic", row: "filesystem: доступ у Claude Desktop звужено",
			app: "claude-desktop", entry: "filesystem", file: desktop,
			change: func(t *testing.T, e *env.Env, ext *model.Extension) {
				if err := os.MkdirAll(filepath.Join(e.Home, "Projects"), 0o700); err != nil {
					t.Fatal(err)
				}
				c, err := actions.PrepareNarrow(e, ext, "~/Projects")
				applyChange(t, e, c, err)
			},
			old: `"command": "npx",`, new: `"command": "bunx",`,
			kept: `"command": "bunx",`, gone: "/Projects", back: "/Users/username/Downloads",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			in, e := writeInput(t, c.set)
			c.change(t, e, scanned(t, e, c.app, c.entry))
			edit(t, c.file(e), c.old, c.new)
			m := start(t, in, 120, 36)
			if err := m.Open(tui.ScreenHistory, ""); err != nil {
				t.Fatal(err)
			}
			toLine(c.row)(t, m)
			do(m, "enter")
			wantSaid(t, m, c.entry+" з того часу змінився. Повернути лише те, що змінив purrmit?")
			lineOf(t, m, "› Скасувати")
			if frame := plain(m); strings.Contains(frame, "Замінити") || !strings.Contains(frame, "  Повернути\n") {
				t.Fatalf("answers:\n%s", frame)
			}
			m.SetLanguage("en")
			wantSaid(t, m, c.entry+" has changed since then. Put back only what purrmit changed?")
			if frame := plain(m); !strings.Contains(frame, "Put back") || !strings.Contains(frame, "Cancel") {
				t.Fatalf("answers:\n%s", frame)
			}
			m.SetLanguage("uk")
			do(m, "up", "enter")
			wantSaid(t, m, "Повернуто.")
			after := read(t, c.file(e))
			if !strings.Contains(after, c.kept) {
				t.Errorf("the user's edit %q is lost:\n%s", c.kept, after)
			}
			if strings.Contains(after, c.gone) {
				t.Errorf("purrmit's change %q is still there:\n%s", c.gone, after)
			}
			if !strings.Contains(after, c.back) {
				t.Errorf("%q is not back:\n%s", c.back, after)
			}
		})
	}
}

// A server turned off by taking its entry out: a new entry under the name makes the undo replace
// it, so the question says so.
func TestUndoOfTakenOutEntryStillAsksToReplace(t *testing.T) {
	in, e := writeInput(t, "claude-desktop-basic")
	c, err := actions.Prepare(e, scanned(t, e, "claude-desktop", "quick-notes"), actions.Off)
	applyChange(t, e, c, err)
	file := filepath.Join(e.Home, ".config", "Claude", "claude_desktop_config.json")
	edit(t, file, `"mcpServers": {`, `"mcpServers": { "quick-notes": {"command": "other"},`)
	m := start(t, in, 120, 36)
	if err := m.Open(tui.ScreenHistory, ""); err != nil {
		t.Fatal(err)
	}
	toLine("вимкнено quick-notes")(t, m)
	do(m, "enter")
	wantSaid(t, m, "quick-notes з того часу змінився. Замінити його збереженою копією?")
}

// Narrowed arguments go back as one array: an argument the user added since would go with it, so
// the question says that the saved copy replaces what is there.
func TestUndoOfNarrowingAsksToReplaceChangedArguments(t *testing.T) {
	in, e := writeInput(t, "claude-desktop-basic")
	if err := os.MkdirAll(filepath.Join(e.Home, "Projects"), 0o700); err != nil {
		t.Fatal(err)
	}
	c, err := actions.PrepareNarrow(e, scanned(t, e, "claude-desktop", "filesystem"), "~/Projects")
	applyChange(t, e, c, err)
	file := filepath.Join(e.Home, ".config", "Claude", "claude_desktop_config.json")
	edit(t, file, `/Projects"`, `/Projects", "--mine"`)
	m := start(t, in, 120, 36)
	if err := m.Open(tui.ScreenHistory, ""); err != nil {
		t.Fatal(err)
	}
	toLine("filesystem: доступ у Claude Desktop звужено")(t, m)
	do(m, "enter")
	wantSaid(t, m, "filesystem з того часу змінився. Замінити його збереженою копією?")
	do(m, "enter")
	if after := read(t, file); !strings.Contains(after, "--mine") {
		t.Errorf("cancelled, yet the user's argument is gone:\n%s", after)
	}
}

// The user edits the arguments while the question about purrmit's own change is open: the answer
// was about the entry as it was, so nothing is written and the other question is asked.
func TestUndoAsksAgainWhenArgumentsChangeUnderTheQuestion(t *testing.T) {
	in, e := writeInput(t, "claude-desktop-basic")
	if err := os.MkdirAll(filepath.Join(e.Home, "Projects"), 0o700); err != nil {
		t.Fatal(err)
	}
	c, err := actions.PrepareNarrow(e, scanned(t, e, "claude-desktop", "filesystem"), "~/Projects")
	applyChange(t, e, c, err)
	file := filepath.Join(e.Home, ".config", "Claude", "claude_desktop_config.json")
	edit(t, file, `"command": "npx",`, `"command": "bunx",`)
	m := start(t, in, 120, 36)
	if err := m.Open(tui.ScreenHistory, ""); err != nil {
		t.Fatal(err)
	}
	toLine("filesystem: доступ у Claude Desktop звужено")(t, m)
	do(m, "enter")
	wantSaid(t, m, "filesystem з того часу змінився. Повернути лише те, що змінив purrmit?")
	edit(t, file, `/Projects"`, `/Projects", "--mine"`)
	do(m, "up", "enter")
	wantSaid(t, m, "filesystem з того часу змінився. Замінити його збереженою копією?")
	if after := read(t, file); !strings.Contains(after, "--mine") {
		t.Errorf("the user's argument is gone without the question:\n%s", after)
	}
}
