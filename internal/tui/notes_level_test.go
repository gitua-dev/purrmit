package tui_test

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/demo"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
)

// Facts worth knowing (notes) on the card, and the line about packages not checked online.

const (
	everyActionNote = "Запускається на кожну дію агента, тож бачить усе, що він робить."
	lookupsOffLine  = "не перевірено за базами шкідливих: онлайн-перевірка вимкнена."
)

// A hook program whose only finding is that it runs on every action is fine: home lists it
// under "У порядку", not worth a look, and its card shows the note under the verdict with no
// question to answer.
func TestHookWithOnlyTheNoteIsFine(t *testing.T) {
	in, _ := realInput(t, "real-shapes")
	m := start(t, secondLaunch(in), 120, 60)
	home := plain(m)
	if strings.Contains(home, "agent-hub") {
		t.Errorf("the hook is listed above the fine things:\n%s", home)
	}
	toLine("У ПОРЯДКУ")(t, m)
	press(m, "enter")
	if row := lineWith(t, m, "agent-hub"); !strings.Contains(row, "✓") {
		t.Errorf("the hook's row under «У порядку»: %q", row)
	}

	if err := m.Open(tui.ScreenCard, "Claude Code/agent-hub"); err != nil {
		t.Fatal(err)
	}
	card := plain(m)
	verdictAt, notesAt := strings.Index(card, "✓ У ПОРЯДКУ\n"), strings.Index(card, "ВАРТО ЗНАТИ")
	if verdictAt < 0 || notesAt < verdictAt || !strings.Contains(card, "- "+everyActionNote) {
		t.Errorf("the card: the verdict, then the note:\n%s", card)
	}
	if strings.Contains(card, "Знаю, це моє") || strings.Contains(card, "ЧОМУ ВАРТО ГЛЯНУТИ") {
		t.Errorf("a note asks for an answer:\n%s", card)
	}
}

// A hook that runs on every action and starts a program from a temporary folder is bad by
// that; the card shows the bad reason first and keeps the note below it.
func TestBadHookCardKeepsItsNote(t *testing.T) {
	e := envtest.Home(t, "empty")
	writeFiles(t, e, map[string]string{".claude/settings.json": `{"hooks": {"PreToolUse": [{"matcher": "*", "hooks": [{"type": "command", "command": "/tmp/agent-hook.sh"}]}]}}`})
	m := start(t, secondLaunch(inputFor(e)), 120, 50)
	toItem(t, m)
	if l := selectedLine(m); !strings.Contains(l, "✗") {
		t.Fatalf("the hook is not bad: %q\n%s", l, plain(m))
	}
	press(m, "enter")
	card := plain(m)
	badAt, notesAt := strings.Index(card, "▌ ✗ ПОГАНЕ"), strings.Index(card, "ВАРТО ЗНАТИ")
	if badAt < 0 || notesAt < badAt || !strings.Contains(card, "- "+everyActionNote) {
		t.Errorf("the card: the bad reason, then the note:\n%s", card)
	}
}

// Overview says how many packages turning the online check on would cover while it is off; it
// says nothing of it with the check on, in a build without the check, or in the demo.
func TestOverviewSaysPackagesNotCheckedOnline(t *testing.T) {
	// Without the sidebar, so that the line reads as one text.
	off := start(t, homeInput(packagesHome(t), store.LookupsNo, false), 100, 30)
	if f := strings.Join(strings.Fields(plain(off)), " "); !strings.Contains(f, "2 пакети "+lookupsOffLine+" Увімкнути: 4 Налаштування.") {
		t.Errorf("off: no line:\n%s", plain(off))
	}
	on := start(t, homeInput(packagesHome(t), store.LookupsYes, false), 100, 30)
	if f := plain(on); strings.Contains(f, "онлайн-перевірка вимкнена") {
		t.Errorf("on: the line is shown:\n%s", f)
	}
	noBuild := homeInput(packagesHome(t), store.LookupsNo, false)
	noBuild.Lookups = false
	if f := plain(start(t, noBuild, 120, 36)); strings.Contains(f, "не перевірено за базами") {
		t.Errorf("a build without the check: the line is shown:\n%s", f)
	}
	shipped := tui.Input{Locale: localeUK, Version: "test", Color: true, Settings: store.Defaults()}
	demo.Fill(&shipped)
	d := start(t, shipped, 120, 36)
	press(d, "esc")
	if f := plain(d); strings.Contains(f, "не перевірено за базами") {
		t.Errorf("the demo: the line is shown:\n%s", f)
	}
}

// The first-run question opens with the cursor on its recommended answer.
func TestQuestionOpensOnYes(t *testing.T) {
	m := start(t, demoInput(), 100, 30)
	if !m.Asking() {
		t.Fatal("no question")
	}
	f := plain(m)
	if !strings.Contains(f, "› Так, перевіряти онлайн") || strings.Contains(f, "› Ні, тільки на комп'ютері") {
		t.Errorf("the cursor is not on yes:\n%s", f)
	}
}
