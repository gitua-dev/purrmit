package tui_test

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// frameLine is the first line of the frame that holds s; "" when none does.
func frameLine(f, s string) string {
	for _, l := range strings.Split(f, "\n") {
		if strings.Contains(l, s) {
			return l
		}
	}
	return ""
}

func judgementOf(t *testing.T, m *tui.Model, name string) model.Judgement {
	t.Helper()
	j, ok := m.Judgement(name)
	if !ok {
		t.Fatalf("no record %q", name)
	}
	return j
}

// The answer for all accepts exactly the things of the group: the one that also asks to download
// and run something stays worth a look, the group is gone, the cursor is on the next group, and a
// later launch shows nothing until a thing is updated again.
func TestAllGoodAcceptsTheGroup(t *testing.T) {
	e := updatedShapes(t, false, true)
	in := secondLaunch(inputFor(e))
	in.Write = switchable()
	tm := teatest.NewTestModel(t, tui.New(in), teatest.WithInitialTermSize(100, 40))
	wait := func(s string) {
		t.Helper()
		teatest.WaitFor(t, tm.Output(), func(b []byte) bool { return bytes.Contains(b, []byte(s)) },
			teatest.WithDuration(3*time.Second), teatest.WithCheckInterval(5*time.Millisecond))
	}
	wait("Оновилось: 5.")
	// From the first thing worth a look down to the header of the updates, then into them.
	for range 2 {
		tm.Send(key("down"))
	}
	tm.Send(key("enter"))
	wait("Усе гаразд")
	tm.Send(key("down"))
	tm.Send(key("enter"))
	wait("Запам'ятано 5 оновлень.")
	tm.Send(key("q"))
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))
	m, ok := tm.FinalModel(t).(*tui.Model)
	if !ok {
		t.Fatal("final model")
	}

	f := plain(m)
	if strings.Contains(f, "Оновилось") || strings.Contains(f, "ОНОВИЛОСЬ") {
		t.Errorf("the updates are still told:\n%s", f)
	}
	if sel := selectedLine(m); !strings.Contains(sel, "У ПОРЯДКУ") {
		t.Errorf("the cursor is not on the next group: %q\n%s", sel, f)
	}
	for _, name := range []string{"Claude Code/release-notes", "Claude Code/docx", "Claude Code/pdf", "Codex/review-kit"} {
		if j := judgementOf(t, m, name); j.Update != nil || j.Verdict != model.VerdictOK {
			t.Errorf("%s was not accepted: %+v", name, j)
		}
	}
	if j := judgementOf(t, m, "Codex/changelog"); j.Verdict != model.VerdictLook || j.Update == nil || j.Kept {
		t.Errorf("the thing worth a look changed: %+v", j)
	}

	again := startShapes(t, e, localeUK, 100, 40)
	if f := plain(again); strings.Contains(f, "ОНОВИЛОСЬ") || !strings.Contains(f, "Решта 23 у порядку.") {
		t.Errorf("a relaunch:\n%s", f)
	}
	toLine("changelog")(t, again)
	press(again, "enter")
	if f := plain(again); !strings.Contains(f, "Також оновилось: змінено SKILL.md.") || strings.Contains(f, "Гаразд") {
		t.Errorf("the card of the thing worth a look:\n%s", f)
	}

	writeUnder(t, e, ".claude/skills/release-notes/SKILL.md", skillText("release-notes", "Newer."))
	later := startShapes(t, e, localeUK, 100, 40)
	if f := plain(later); !strings.Contains(f, "Оновилось: 1.") || !strings.Contains(f, "ОНОВИЛОСЬ") {
		t.Errorf("a later update is not told:\n%s", f)
	}
}

// "Гаразд" on a card accepts that one thing: the others stay updated.
func TestCardOKAcceptsOne(t *testing.T) {
	e := updatedShapes(t, false, false)
	m := startShapes(t, e, localeUK, 100, 40)
	openUpdates(t, m)
	toLine("↑ pdf")(t, m)
	press(m, "enter")
	if f := plain(m); strings.Contains(f, "Підтвердити") || !strings.Contains(f, "  Гаразд") {
		t.Fatalf("the card of an update:\n%s", f)
	}
	press(m, "down", "enter")
	wantScreen(t, m, "home")
	f := plain(m)
	if !strings.Contains(f, "Запам'ятано 1 оновлення.") || !strings.Contains(f, "Оновилось: 5.") || frameLine(f, "↑ pdf") != "" {
		t.Errorf("after the answer:\n%s", f)
	}
	// The next thing of the group is selected.
	if sel := selectedLine(m); !strings.Contains(sel, "↑ changelog") {
		t.Errorf("selected %q", sel)
	}
	if j := judgementOf(t, m, "Claude Code/pdf"); j.Update != nil {
		t.Errorf("pdf: %+v", j)
	}
	for _, name := range []string{"Claude Code/docx", "Codex/changelog", "Codex/review-kit"} {
		if j := judgementOf(t, m, name); !j.Updated() {
			t.Errorf("%s was accepted with it: %+v", name, j)
		}
	}
}

// launchKeeping is a launch that reads and writes the state of the groups in view, so that what
// one launch saves is what the next one starts with.
func launchKeeping(t *testing.T, e *env.Env, view *store.View) *tui.Model {
	t.Helper()
	in := secondLaunch(inputFor(e))
	in.View = *view
	in.SaveView = func(v store.View) error { *view = v; return nil }
	return start(t, in, 100, 40)
}

// The group is folded at first; the choice is kept for later launches, and a new update never
// opens a group the user folded.
func TestUpdatesFoldIsKept(t *testing.T) {
	e := updatedShapes(t, false, false)
	var view store.View
	open := func(m *tui.Model) bool { return strings.Contains(plain(m), "Усе гаразд") }
	m := launchKeeping(t, e, &view)
	if open(m) {
		t.Fatalf("open at first:\n%s", plain(m))
	}
	toLine("ОНОВИЛОСЬ")(t, m)
	press(m, "enter")
	if !open(m) || !view.Groups["home/updated"].Open {
		t.Fatalf("not opened: %+v\n%s", view.Groups, plain(m))
	}
	m = launchKeeping(t, e, &view)
	if !open(m) {
		t.Fatalf("a relaunch forgot it was open:\n%s", plain(m))
	}
	toLine("ОНОВИЛОСЬ")(t, m)
	press(m, "enter")
	writeUnder(t, e, ".claude/skills/release-notes/SKILL.md", skillText("release-notes", "Newer."))
	m = launchKeeping(t, e, &view)
	if open(m) {
		t.Errorf("a new update opened the folded group:\n%s", plain(m))
	}
}

// The same through the store of the program.
func TestUpdatesFoldSurvivesTheStore(t *testing.T) {
	if !store.ValidGroupKey("home/updated") {
		t.Skip("the store drops the key of the group of updates")
	}
	e := updatedShapes(t, false, false)
	m := startShapes(t, e, localeUK, 100, 40)
	toLine("ОНОВИЛОСЬ")(t, m)
	press(m, "enter")
	m = startShapes(t, e, localeUK, 100, 40)
	if !strings.Contains(plain(m), "Усе гаразд") {
		t.Errorf("a relaunch forgot it was open:\n%s", plain(m))
	}
}

// Moving right and an Enter pressed once after launch never accept anything.
func TestUpdatesAreNotAcceptedByAccident(t *testing.T) {
	e := updatedShapes(t, true, false)
	var view store.View
	m := launchKeeping(t, e, &view)
	openUpdates(t, m)
	press(m, "right", "right")
	if j := judgementOf(t, m, "Claude Code/pdf"); !j.Updated() {
		t.Fatalf("→ accepted: %+v", j)
	}
	// The group stays open for the next launch and stands first: the cursor starts on a thing.
	m = launchKeeping(t, e, &view)
	if sel := selectedLine(m); !strings.Contains(sel, "↑ release-notes") {
		t.Fatalf("the cursor starts on %q\n%s", sel, plain(m))
	}
	press(m, "enter")
	if !strings.HasPrefix(m.Screen(), "card:") {
		t.Errorf("Enter after launch: %s", m.Screen())
	}
}

// manyUpdated is a home of n skills of Claude Code, each seen and then updated.
func manyUpdated(t *testing.T, n int) *env.Env {
	t.Helper()
	_, e := realInput(t, "empty")
	write := func(body string) {
		for i := range n {
			name := fmt.Sprintf("skill-%03d", i)
			writeUnder(t, e, ".claude/skills/"+name+"/SKILL.md", skillText(name, body))
		}
	}
	write("one")
	start(t, secondLaunch(inputFor(e)), 100, 30)
	write("two")
	return e
}

// Hundreds of updates scroll like any long group: the answer for all first, every line inside the
// window.
func TestManyUpdatesScroll(t *testing.T) {
	e := manyUpdated(t, 200)
	for _, size := range [][2]int{{80, 24}, {134, 40}} {
		t.Run(sizeName(size), func(t *testing.T) {
			m := startShapes(t, e, localeUK, size[0], size[1])
			fits := func() {
				t.Helper()
				lines := strings.Split(m.Frame(), "\n")
				for _, l := range lines {
					if ansi.StringWidth(l) > size[0] {
						t.Fatalf("a line of %d cells: %q", ansi.StringWidth(l), ansi.Strip(l))
					}
				}
				if len(lines) > size[1] {
					t.Fatalf("%d lines in a window of %d", len(lines), size[1])
				}
			}
			toLine("ОНОВИЛОСЬ")(t, m)
			if !strings.Contains(selectedLine(m), "200") {
				t.Fatalf("the header: %q", selectedLine(m))
			}
			if !strings.Contains(plain(m), "Усе гаразд") {
				press(m, "enter")
			}
			press(m, "down")
			if !strings.Contains(selectedLine(m), "Усе гаразд") {
				t.Fatalf("the first row of the group: %q", selectedLine(m))
			}
			fits()
			for range 200 {
				press(m, "down")
			}
			if !strings.Contains(selectedLine(m), "skill-199") {
				t.Fatalf("the last row: %q\n%s", selectedLine(m), plain(m))
			}
			fits()
		})
	}
}

// The flash counts what was remembered, in the Ukrainian plural forms.
func TestAcceptFlashPlurals(t *testing.T) {
	for n, want := range map[int]string{
		1:  "Запам'ятано 1 оновлення.",
		2:  "Запам'ятано 2 оновлення.",
		5:  "Запам'ятано 5 оновлень.",
		21: "Запам'ятано 21 оновлення.",
	} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			m := startShapes(t, manyUpdated(t, n), localeUK, 100, 30)
			openUpdates(t, m)
			press(m, "enter")
			if f := plain(m); !strings.Contains(f, want) || strings.Contains(f, "ОНОВИЛОСЬ") {
				t.Errorf("after the answer, want %q:\n%s", want, f)
			}
		})
	}
}

// An updated plugin is one row, without its parts; a skill two apps read is one row that names
// both, and one answer covers it in both.
func TestUpdatedPluginAndSharedSkillAreOneRow(t *testing.T) {
	e := updatedShapes(t, false, false)
	m := startShapes(t, e, localeUK, 134, 60)
	openUpdates(t, m)
	rows := 0
	for _, l := range strings.Split(plain(m), "\n") {
		if strings.Contains(l, "↑ review") {
			rows++
		}
	}
	if rows != 1 {
		t.Errorf("%d rows for the plugin:\n%s", rows, plain(m))
	}

	_, e = realInput(t, "empty")
	writeUnder(t, e, ".codex/config.toml", "")
	writeUnder(t, e, ".config/opencode/opencode.json", "{}\n")
	writeUnder(t, e, ".agents/skills/duo/SKILL.md", skillText("duo", "one"))
	start(t, secondLaunch(inputFor(e)), 134, 40)
	writeUnder(t, e, ".agents/skills/duo/SKILL.md", skillText("duo", "two"))
	m = startShapes(t, e, localeUK, 134, 40)
	openUpdates(t, m)
	line := frameLine(plain(m), "↑ duo")
	if !strings.Contains(line, "Codex") || !strings.Contains(line, "OpenCode") || !strings.Contains(plain(m), "Оновилось: 1.") {
		t.Fatalf("the shared skill: %q\n%s", line, plain(m))
	}
	toLine("Усе гаразд")(t, m)
	press(m, "enter")
	for _, name := range []string{"Codex/duo", "OpenCode/duo"} {
		if j := judgementOf(t, m, name); j.Update != nil {
			t.Errorf("%s still updated: %+v", name, j)
		}
	}
}

// A thing that is off is told as off and is not among the updates.
func TestUpdatedThingThatIsOffIsNotInTheGroup(t *testing.T) {
	_, e := realInput(t, "real-shapes")
	config, _ := e.Expand("{home}/.codex/config.toml")
	old, err := e.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	writeUnder(t, e, ".codex/config.toml", string(old)+"\n[[skills.config]]\npath = \"~/.codex/skills/changelog/SKILL.md\"\nenabled = false\n")
	start(t, secondLaunch(inputFor(e)), 134, 40)
	writeUnder(t, e, ".codex/skills/changelog/SKILL.md", skillText("changelog", "Grouped."))
	m := startShapes(t, e, localeUK, 134, 60)
	if f := plain(m); strings.Contains(f, "ОНОВИЛОСЬ") || strings.Contains(f, "Оновилось") {
		t.Errorf("an off thing is told as updated:\n%s", f)
	}
	if !judgementOf(t, m, "Codex/changelog").Off {
		t.Fatal("the fixture did not turn the skill off")
	}
	toLine("ВИМКНЕНО")(t, m)
	press(m, "enter")
	if l := frameLine(plain(m), "changelog"); !strings.Contains(l, "○") {
		t.Errorf("the row among the turned off: %q\n%s", l, plain(m))
	}
}

// The page of an app marks the updated rows and has no answer for all.
func TestAppPageMarksUpdates(t *testing.T) {
	m := startShapes(t, updatedShapes(t, false, true), localeUK, 134, 60)
	if err := m.Open(tui.ScreenApp, "Claude Code"); err != nil {
		t.Fatal(err)
	}
	if l := lineWith(t, m, "pdf"); !strings.Contains(l, "↑ pdf") || !strings.Contains(l, "оновилось: змінено SKILL.md, додано EXAMPLES.md") {
		t.Errorf("the row: %q", l)
	}
	if f := plain(m); strings.Contains(f, "Усе гаразд") || strings.Contains(f, "ОНОВИЛОСЬ") {
		t.Errorf("an app's page has no group of updates:\n%s", f)
	}
}

// A memory that cannot be written is said, as for any answer.
func TestUpdatesWriteFailureIsSaid(t *testing.T) {
	in := secondLaunch(inputFor(updatedShapes(t, false, false)))
	accept := in.AcceptUpdates
	in.AcceptUpdates = func(apps []clients.AppResult, refs []verdict.Ref) error {
		_ = accept(apps, refs)
		return errors.New("disk full")
	}
	m := start(t, in, 100, 40)
	openUpdates(t, m)
	press(m, "enter")
	want := i18n.Loc{Lang: i18n.UK}.T(i18n.RememberFailed)
	if f := plain(m); !strings.Contains(f, want) {
		t.Errorf("want %q:\n%s", want, f)
	}
}

// Without a way to remember it, no answer to an update is offered.
func TestUpdatesWithoutSeamOfferNoAnswer(t *testing.T) {
	in := secondLaunch(inputFor(updatedShapes(t, false, false)))
	in.AcceptUpdates = nil
	in.Write = switchable()
	m := start(t, in, 100, 40)
	toLine("ОНОВИЛОСЬ")(t, m)
	press(m, "enter")
	if f := plain(m); strings.Contains(f, "Усе гаразд") {
		t.Fatalf("the answer for all:\n%s", f)
	}
	press(m, "down", "enter")
	if f := plain(m); strings.Contains(f, "  Гаразд") || !strings.Contains(f, "Вимкнути") {
		t.Errorf("the card:\n%s", f)
	}
}

// With nothing but updates the computer reads calm and the greeting counts nothing to look at.
func TestOnlyUpdatesIsCalm(t *testing.T) {
	in := secondLaunch(inputFor(updatedShapes(t, true, false)))
	in.FirstRun = true
	in.Settings.Lookups = "no"
	m := start(t, in, 100, 40)
	f := plain(m)
	for _, want := range []string{"Знайдено 25 розширень у 4 застосунках.", "✓ Поганого не знайдено, нового", "↑ Оновилось: 6. Підозрілого в оновленнях не знайдено."} {
		if !strings.Contains(f, want) {
			t.Errorf("no %q:\n%s", want, f)
		}
	}
	if strings.Contains(f, "Решта") || strings.Contains(f, "▲") {
		t.Errorf("something is left to look at:\n%s", f)
	}
}

// The mark of an update is told apart without colour and without Unicode, and is never drawn in
// the colour of a verdict.
func TestUpdateMarkModes(t *testing.T) {
	e := updatedShapes(t, false, false)
	mode := func(set func(*tui.Input)) string {
		in := secondLaunch(inputFor(e))
		set(&in)
		m := start(t, in, 100, 40)
		return m.Frame()
	}
	ascii := mode(func(in *tui.Input) { in.ASCII, in.Color = true, false })
	if !strings.Contains(ascii, "[^] ОНОВИЛОСЬ") || !strings.Contains(ascii, "[^] Оновилось: 6.") {
		t.Errorf("ascii:\n%s", ascii)
	}
	for _, r := range ascii {
		if r > unicode.MaxASCII && !unicode.Is(unicode.Cyrillic, r) {
			t.Fatalf("non-ASCII %q:\n%s", r, ascii)
		}
	}
	none := mode(func(in *tui.Input) { in.Color = false })
	if strings.Contains(none, "\x1b") || !strings.Contains(none, "↑ ОНОВИЛОСЬ") {
		t.Errorf("no colour:\n%q", none)
	}
	const blue, red, yellow = "38;2;101;179;255", "38;2;241;148;161", "38;2;242;189;125"
	rich := mode(func(in *tui.Input) { in.Depth = tui.DepthRich })
	lines := slices.DeleteFunc(strings.Split(rich, "\n"), func(l string) bool { return !strings.Contains(ansi.Strip(l), "↑ ") })
	if len(lines) < 2 {
		t.Fatalf("the line and the header:\n%s", ansi.Strip(rich))
	}
	for _, l := range lines {
		if !strings.Contains(l, blue) || strings.Contains(l, red) || strings.Contains(l, yellow) {
			t.Errorf("colour of %q: %q", ansi.Strip(l), l)
		}
	}
}
