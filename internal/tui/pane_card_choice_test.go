package tui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/gitua-dev/purrmit/internal/tui"
)

// changedSkillModel is a throwaway home: one skill seen once, then changed so that it asks to
// download and run something: worth a look, and updated too.
func changedSkillModel(t *testing.T, w, h int) *tui.Model {
	t.Helper()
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
	start(t, secondLaunch(inputFor(e)), w, h)
	write("SKILL.md", "---\nname: purrmit-f6-test\ndescription: Test.\n---\n"+downloadAndRun+"\n")
	write("scripts/pack.py", "print(1)\n")
	m := start(t, secondLaunch(inputFor(e)), w, h)
	toLine("purrmit-f6-test")(t, m)
	return m
}

// The pane of the skill needs more rows than the list beside it. In a window where they are
// there only without the tip about links under the list, the tip gives them to the pane: it
// repeats the sidebar, the pane says what the thing is. (112×39 here: the sandbox has no line about
// WSL.)
func TestPaneTakesTheTipsRows(t *testing.T) {
	const tip = "Збираєшся щось поставити агенту? Спершу покажи мені."
	m := changedSkillModel(t, 112, 39)
	f := ansi.Strip(m.Frame())
	if !strings.Contains(f, "застосунку.") || !strings.Contains(f, "Enter відкрити картку з діями") {
		t.Errorf("the pane is still cut at 112×39:\n%s", f)
	}
	if strings.Contains(f, tip) {
		t.Errorf("the tip kept rows the pane needs:\n%s", f)
	}
	// A window where both fit keeps the tip.
	m = changedSkillModel(t, 134, 40)
	if f := ansi.Strip(m.Frame()); !strings.Contains(f, tip) {
		t.Errorf("the tip is gone where there is room:\n%s", f)
	}
}

// The class: a pane that cannot fit even then says that it goes on ("…") instead of ending
// on half a sentence; what Enter does stays its last line.
func TestPaneCutSaysSo(t *testing.T) {
	m := changedSkillModel(t, 112, 22)
	f := ansi.Strip(m.Frame())
	if !strings.Contains(f, "Enter відкрити картку з діями") {
		t.Fatalf("the pane lost its last line:\n%s", f)
	}
	lines := strings.Split(f, "\n")
	for i, l := range lines {
		if strings.Contains(l, "Enter відкрити картку з діями") {
			if i < 2 || !strings.Contains(lines[i-1], "…") {
				t.Errorf("no mark of the cut above the last line:\n%s", f)
			}
			break
		}
	}
}

// Backspace on an empty search left the search, so the next typed text went to
// the check of a link. An empty field keeps its screen; Esc is the way out.
func TestBackspaceStaysInEmptyField(t *testing.T) {
	m := start(t, secondLaunch(demoInput()), 134, 40)
	press(m, "/", "ab", "backspace", "backspace", "backspace", "backspace")
	if f := plain(m); !strings.Contains(f, "27 розширень") || !strings.Contains(f, "ПОШУК") {
		t.Errorf("Backspace on an empty search left it:\n%s", f)
	}
	press(m, "esc")
	if f := plain(m); strings.Contains(f, "ПОШУК") {
		t.Errorf("Esc on an empty search should leave it:\n%s", f)
	}
}

// A search for a skill inside a plugin said "0 розширень · 1 частина плагіна".
// A part that counts zero is left out.
func TestSearchLeavesOutZero(t *testing.T) {
	m := start(t, secondLaunch(demoInput()), 134, 40)
	press(m, "/", "brainstorming")
	f := plain(m)
	if strings.Contains(f, "0 розширень") || !strings.Contains(f, "1 частина плагіна") {
		t.Errorf("search header:\n%s", f)
	}
}

// On the card of something bad the first ↓ chose "Лишити попри це", the least
// safe answer. The safe actions come first; keeping it is the last line.
func TestBadCardSafeChoiceFirst(t *testing.T) {
	m := start(t, secondLaunch(demoInput()), 134, 40)
	toLine("pdf-tools")(t, m)
	press(m, "enter", "down")
	if sel := chosenLine(m); sel == "" || strings.Contains(sel, "Лишити попри це") {
		t.Errorf("first ↓ on a bad card chose %q:\n%s", sel, plain(m))
	}
	press(m, "end")
	for range 5 {
		press(m, "down")
	}
	if sel := chosenLine(m); !strings.Contains(sel, "Лишити попри це") {
		t.Errorf("«Лишити попри це» is not the last choice, last is %q", sel)
	}
	// Something worth a look still offers its answer first.
	m = start(t, secondLaunch(demoInput()), 134, 40)
	toLine("agent-hub")(t, m)
	press(m, "enter", "down")
	if sel := chosenLine(m); !strings.Contains(sel, "Підтвердити") {
		t.Errorf("first ↓ on a card worth a look chose %q", sel)
	}
}

// A card opens with nothing chosen and its footer did not say how to reach the
// actions. Until one is chosen the footer says "↓ дії"; after that the usual keys.
func TestCardFooterSaysHowToChoose(t *testing.T) {
	m := changedSkillModel(t, 134, 40)
	press(m, "enter")
	foot := lastLine(m)
	if !strings.Contains(foot, "↓ дії") || strings.Contains(foot, "Enter виконати") {
		t.Errorf("footer of a card with nothing chosen: %q", foot)
	}
	press(m, "down")
	foot = lastLine(m)
	if strings.Contains(foot, "↓ дії") || !strings.Contains(foot, "Enter виконати") {
		t.Errorf("footer after ↓: %q", foot)
	}
}

// chosenLine is the line of the card's choices that carries the marker.
func chosenLine(m *tui.Model) string {
	for _, l := range strings.Split(plain(m), "\n") {
		if _, body, ok := strings.Cut(l, "│"); ok && strings.HasPrefix(strings.TrimSpace(body), "›") {
			return strings.TrimSpace(body)
		}
	}
	return ""
}

func lastLine(m *tui.Model) string {
	lines := strings.Split(strings.TrimRight(plain(m), "\n"), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
