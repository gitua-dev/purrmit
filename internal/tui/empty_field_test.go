package tui_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/demo"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/tui"
)

// Enter in the empty field of the check says what to put there, starts nothing, and the line goes
// with the next character; spaces are an empty field too.
func TestEnterInTheEmptyCheckField(t *testing.T) {
	for lang, want := range map[string]string{"uk": "Встав посилання або шлях до папки.", "en": "Paste a link or a path to a folder."} {
		in := secondLaunch(demoInput())
		in.Language = lang
		m := start(t, in, 100, 30)
		says := func(step string, yes bool) {
			t.Helper()
			if f := plain(m); strings.Contains(f, want) != yes {
				t.Errorf("%s, %s: says it: %v, want %v:\n%s", lang, step, !yes, yes, f)
			}
		}
		press(m, "3", "enter")
		says("the field opened", false)
		press(m, "enter")
		says("Enter", true)
		press(m, "left")
		says("a move of the cursor", true)
		press(m, "x")
		says("a character", false)
		press(m, "backspace", "space", "enter")
		says("Enter after a space", true)
		press(m, "esc")
		says("Esc", false)
	}
}

// The same in the field of narrowing a server to a folder, where nothing is written.
func TestEnterInTheEmptyFolderField(t *testing.T) {
	const want = "Впиши шлях до папки, наприклад ~/Notes."
	in, e := writeInput(t, "claude-desktop-basic")
	before := read(t, desktopConfig(e))
	m := start(t, in, 100, 30)
	if err := m.Open(tui.ScreenCard, "Claude Desktop/filesystem"); err != nil {
		t.Fatal(err)
	}
	choose(t, m, "Звузити до папки")
	for _, step := range []struct {
		key string
		yes bool
	}{{"enter", false}, {"enter", true}, {"~", false}, {"backspace", false}, {"space", false}, {"enter", true}} {
		do(m, step.key)
		if f := plain(m); strings.Contains(f, want) != step.yes {
			t.Errorf("after %q: says it: %v, want %v:\n%s", step.key, !step.yes, step.yes, f)
		}
	}
	if read(t, desktopConfig(e)) != before {
		t.Error("an empty field wrote")
	}
}

// And in the field of an install into one folder.
func TestEnterInTheEmptyInstallFolderField(t *testing.T) {
	const want = "Впиши шлях до папки, наприклад ~/Notes."
	m := start(t, installInput(localeUK, twoApps()), 120, 36)
	checkLink(m, demo.LinkOK)
	act(m, "enter", "enter")
	wantScreen(t, m, "install:folder")
	wantIn(t, m, want)
	act(m, "~")
	if f := plain(m); strings.Contains(f, want) {
		t.Errorf("still there after a character:\n%s", f)
	}
}

// A plugin with hooks reads in the demo as a real one does.
func TestDemoPluginWithHooksReadsAsARealOne(t *testing.T) {
	real, _ := realInput(t, "claude-code-plugin")
	commands := func(in tui.Input, name string) model.AccessLine {
		inv := in.Load(func(clients.AppResult) {})
		for _, app := range inv.Apps {
			for _, ext := range app.Extensions {
				if ext.Kind == model.KindPlugin && ext.Name == name {
					return ext.Access[model.LineCommands]
				}
			}
		}
		t.Fatalf("no plugin %q", name)
		return model.AccessLine{}
	}
	got, want := commands(demoInput(), "superpowers"), commands(real, "formatter")
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the demo says %+v, the real program %+v", got, want)
	}
	m := start(t, secondLaunch(demoInput()), 134, 50)
	if err := m.Open(tui.ScreenCard, "Claude Code/superpowers"); err != nil {
		t.Fatal(err)
	}
	wantIn(t, m, "Може запускати будь-які команди.")
}
