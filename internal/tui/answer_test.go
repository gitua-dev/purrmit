package tui_test

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/demo"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/tui"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// homeVerdict is the verdict line of home: the line under the link field with a verdict symbol.
func homeVerdict(t *testing.T, m *tui.Model) string {
	t.Helper()
	// The verdict is the top of the page: a cursor down in a long list scrolls it away.
	press(m, "home")
	for _, l := range strings.Split(plain(m), "\n") {
		l = strings.TrimSpace(l)
		for _, mark := range []string{"✓ ", "▲ ", "✗ "} {
			if strings.HasPrefix(l, mark) && !strings.Contains(l, "Решта") {
				return l
			}
		}
	}
	t.Fatalf("no verdict line:\n%s", plain(m))
	return ""
}

// The flow on a real home and the real memory: home lists the things to
// look at; the answer on each; home reads calm; a second program started on the same
// home still reads it. real-shapes is built after the shapes of the files of a real machine.
func TestAnswerFlowConverges(t *testing.T) {
	// On real-shapes the hook program agent-hub is new since the launch before, so the flow
	// answers a hook too. The window holds the dozen command lines of that hook above the answer,
	// so no answer waits for a line to be read (the held-back answer has its own test).
	for _, c := range []struct {
		set      string
		items, h int
		count    string
		newHook  bool
	}{{"readonly-apps", 6, 30, "Є 6 речей", false}, {"real-shapes", 2, 50, "Є 2 речі", true}} {
		t.Run(c.set, func(t *testing.T) {
			in, e := realInput(t, c.set)
			if c.newHook {
				seenWithout(t, e, "agent-hub")
			}
			in = secondLaunch(in)
			first := start(t, in, 100, c.h)
			count := c.count
			if line := homeVerdict(t, first); !strings.HasPrefix(line, "▲ Поганого не знайдено. "+count) {
				t.Fatalf("home: %q", line)
			}

			tm := teatest.NewTestModel(t, tui.New(in), teatest.WithInitialTermSize(100, c.h))
			wait := func(s string) {
				t.Helper()
				teatest.WaitFor(t, tm.Output(), func(b []byte) bool { return bytes.Contains(b, []byte(s)) },
					teatest.WithDuration(3*time.Second), teatest.WithCheckInterval(5*time.Millisecond))
			}
			wait(count)
			for range c.items {
				// The top row is the header of the group "Варто глянути", its first thing below it.
				tm.Send(key("home"))
				tm.Send(key("down"))
				tm.Send(key("enter"))
				// Nothing is chosen as a card opens: ↓ chooses "Підтвердити".
				tm.Send(key("down"))
				wait("› Підтвердити")
				tm.Send(key("enter"))
				wait("Підтверджено.")
			}
			tm.Send(key("q"))
			tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))
			final, ok := tm.FinalModel(t).(*tui.Model)
			if !ok {
				t.Fatal("final model")
			}
			calm := "✓ " + i18n.Loc{Lang: i18n.UK}.T(i18n.HomeCalm)
			if line := homeVerdict(t, final); line != calm {
				t.Fatalf("after %d answers: %q\n%s", c.items, line, plain(final))
			}

			again := start(t, secondLaunch(inputFor(e)), 100, c.h)
			if line := homeVerdict(t, again); !strings.HasPrefix(line, "✓ Поганого не знайдено, нового") {
				t.Fatalf("a relaunch forgot the answers: %q", line)
			}
			if !strings.Contains(plain(again), "Останнє підтвердження:") {
				t.Errorf("the calm home names the last answer:\n%s", plain(again))
			}
		})
	}
}

// What the real-shapes home lists, by name and first reason: every item is one the real
// machine has a shape for, and nothing else is worth a look there. Hooks that run on every action
// and the plugin synced from the account are fine there, with their notes.
func TestRealShapesItems(t *testing.T) {
	e := envtest.Home(t, "real-shapes")
	inv := inventory.Load(e)
	verdict.Peek(e).Judge(inv.Apps)
	var got []string
	for _, it := range verdict.Items(inv.Apps) {
		if it.Problem != nil {
			t.Fatalf("a settings file of the mirror cannot be read: %+v", it.Problem)
		}
		app := &inv.Apps[it.Refs[0].App]
		ext := &app.Extensions[it.Refs[0].Ext]
		var apps []string
		for _, r := range it.Refs {
			apps = append(apps, string(inv.Apps[r.App].Spec.ID))
		}
		got = append(got, fmt.Sprintf("%s | %s | %s", present.ItemName(app, ext), it.Reasons[0].ID, strings.Join(apps, "+")))
	}
	want := []string{
		"flow-mcp | allow-without-server | claude-code",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("items of the mirror:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if s := verdict.Machine(inv.Apps); s.Bad != 0 || s.Look != len(want) {
		t.Errorf("the computer: %+v", s)
	}
	// The things that were worth a look only for how much they see keep it as a note.
	notes := map[string]string{}
	for _, app := range inv.Apps {
		for i := range app.Extensions {
			ext := &app.Extensions[i]
			for _, n := range ext.Judgement.Notes {
				notes[present.ItemName(&app, ext)+" | "+n.ID] = string(app.Spec.ID)
			}
		}
	}
	for _, n := range []string{
		"agent-hub | runs-on-every-action", "notes-hook | runs-on-every-action", "team-tools | synced-remote",
		"notes-codex | runs-on-every-action", "agy-pre-tool (notes companion) | runs-on-every-action",
		"agy-post-tool (notes companion) | runs-on-every-action",
	} {
		if _, ok := notes[n]; !ok {
			t.Errorf("no note %q among %v", n, notes)
		}
	}
}

// "Підтвердити" changes the counts and the rows at once: home has one item less, the row on the
// app's screen reads "ти підтвердив", in both apps of a hook program.
func TestAnswerShowsAtOnce(t *testing.T) {
	m := start(t, secondLaunch(demoInput()), 160, 40)
	if err := m.Open(tui.ScreenCard, "Claude Code/"+demo.EveryActionHook); err != nil {
		t.Fatal(err)
	}
	press(m, "down", "enter")
	wantScreen(t, m, "home")
	if f := plain(m); !strings.Contains(f, "Підтверджено.") || !strings.Contains(f, "І ще 2 речі") || strings.Contains(f, "agent-hub:") {
		t.Fatalf("home after the answer:\n%s", f)
	}
	for _, app := range []string{"Claude Code", "Codex"} {
		if err := m.Open(tui.ScreenApp, app); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(lineWith(t, m, "agent-hub"), "підтверджено сьогодні") {
			t.Errorf("%s: the row does not say it was confirmed:\n%s", app, plain(m))
		}
		press(m, "esc")
	}
	press(m, "j")
	if strings.Contains(plain(m), "Підтверджено.") {
		t.Error("the line goes with the next key")
	}
}

// The same program in two apps, with one more reason in the second app: the answer given on the
// first app's card is about what that card showed, and the second app's record stays open.
func TestAnswerCoversOnlyWhatTheCardShowed(t *testing.T) {
	in := demoWith(func(inv *inventory.Inventory) {
		for a := range inv.Apps {
			if inv.Apps[a].Spec.Name != "Codex" {
				continue
			}
			for i := range inv.Apps[a].Extensions {
				if ext := &inv.Apps[a].Extensions[i]; ext.Name == demo.EveryActionHook {
					ext.Findings = append(ext.Findings, model.Finding{ID: checks.ConfigReadable, Outcome: model.OutcomeWorthALook})
				}
			}
		}
	})
	m := start(t, secondLaunch(in), 160, 40)
	if err := m.Open(tui.ScreenCard, "Claude Code/"+demo.EveryActionHook); err != nil {
		t.Fatal(err)
	}
	press(m, "down", "enter")
	wantScreen(t, m, "home")
	// Three things were worth a look and three still are: the thing stays, for the app that was
	// not answered about.
	if f := plain(m); !strings.Contains(f, "І ще 3 речі") {
		t.Fatalf("the thing is still counted on home:\n%s", f)
	}
	for app, confirmed := range map[string]bool{"Claude Code": true, "Codex": false} {
		if err := m.Open(tui.ScreenApp, app); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(lineWith(t, m, "agent-hub"), "підтверджено сьогодні"); got != confirmed {
			t.Errorf("%s: confirmed %v, want %v:\n%s", app, got, confirmed, plain(m))
		}
		press(m, "esc")
	}
}

// lineWith is the line of the screen that holds s. When the screen does not show it, the cursor
// walks the list from its top and opens the closed groups on its way.
func lineWith(t *testing.T, m *tui.Model, s string) string {
	t.Helper()
	find := func() string {
		for _, l := range strings.Split(plain(m), "\n") {
			if strings.Contains(l, s) {
				return l
			}
		}
		return ""
	}
	if l := find(); l != "" {
		return l
	}
	press(m, "home")
	for range 150 {
		if l := find(); l != "" {
			return l
		}
		if sel := selectedLine(m); strings.Contains(sel, "▸") || strings.Contains(sel, "[+]") {
			press(m, "enter")
			if l := find(); l != "" {
				return l
			}
		}
		press(m, "down")
	}
	t.Fatalf("no line with %q:\n%s", s, plain(m))
	return ""
}

// "Лишити попри це" takes two presses; after it the verdict still says there is something bad
// that was kept, and no key sequence makes it read "у порядку".
func TestKeepNeedsTwoPressesAndStaysBad(t *testing.T) {
	m := start(t, secondLaunch(demoInput()), 100, 30)
	name := "Claude Code/" + demo.BadSkill
	if err := m.Open(tui.ScreenCard, name); err != nil {
		t.Fatal(err)
	}
	f := plain(m)
	if strings.Contains(f, "Підтвердити") || !strings.Contains(f, "Лишити попри це") || strings.Contains(f, "› Лишити попри це") {
		t.Fatalf("a bad thing offers only to keep it, nothing chosen yet:\n%s", f)
	}
	press(m, "enter")
	if strings.Contains(plain(m), "Точно лишити?") {
		t.Fatal("Enter with nothing chosen asked to keep it")
	}
	// "Лишити попри це" is the last choice.
	press(m, "down", "down", "down", "enter")
	if f := plain(m); !strings.Contains(f, "Лишити попри це? Знайдено погане: є прихований текст із вказівками для агента.") ||
		!strings.Contains(f, "› Ні") || !strings.Contains(f, "Так, лишити") {
		t.Fatalf("the question:\n%s", f)
	}
	if j, _ := m.Judgement(name); j.Kept {
		t.Fatal("one press kept it")
	}
	press(m, "enter") // "Ні"
	if j, _ := m.Judgement(name); j.Kept || m.Screen() != "card:claude-code:"+demo.BadSkill {
		t.Fatal("Ні keeps nothing and stays on the card")
	}
	press(m, "enter", "esc") // the question again, Esc closes it
	wantScreen(t, m, "card:claude-code:"+demo.BadSkill)
	press(m, "enter", "down", "enter")
	wantScreen(t, m, "home")
	if f := plain(m); !strings.Contains(f, "Лишено.") || strings.Contains(f, "Підтверджено.") {
		t.Errorf("what is said after keeping:\n%s", f)
	}
	j, _ := m.Judgement(name)
	if !j.Kept || j.Verdict != model.VerdictBad {
		t.Fatalf("kept: %+v", j)
	}
	if line := homeVerdict(t, m); !strings.HasPrefix(line, "✗ Лишено попри погане: 1.") {
		t.Fatalf("verdict after keeping: %q", line)
	}

	// Walk the screens with every key that answers or moves, many times over.
	rng := rand.New(rand.NewPCG(1, 2))
	keys := []string{"enter", "enter", "down", "up", "esc", "tab", "home", "end", "left", "right", "h", "l", "space"}
	for i := range 3000 {
		press(m, keys[rng.IntN(len(keys))])
		if j, _ := m.Judgement(name); j.Verdict != model.VerdictBad {
			t.Fatalf("step %d made it %v", i, j.Verdict)
		}
		if m.Screen() == "home" {
			if line := homeVerdict(t, m); !strings.HasPrefix(line, "✗") {
				t.Fatalf("step %d: home reads %q", i, line)
			}
		}
	}
	if err := m.Open(tui.ScreenCard, name); err != nil {
		t.Fatal(err)
	}
	if f := plain(m); strings.Contains(f, "Підтвердити") || strings.Contains(f, "Лишити попри це") || !strings.Contains(f, "Лишено сьогодні попри погане") {
		t.Errorf("the card of a kept bad thing:\n%s", f)
	}
}

// A hook card names the first six events and "та ще N" on its tab "Суть"; Tab opens "Джерело",
// which names every one of the 26.
func TestHookCardNamesEveryEvent(t *testing.T) {
	m := start(t, secondLaunch(demoInput()), 100, 60)
	if err := m.Open(tui.ScreenCard, "Claude Code/"+demo.EveryActionHook); err != nil {
		t.Fatal(err)
	}
	if f := plain(m); !strings.Contains(f, "Спрацьовує на 26 подій:") || !strings.Contains(f, "та ще 20.") || !strings.Contains(f, "Tab інша вкладка") {
		t.Fatalf("the short form:\n%s", f)
	}
	press(m, "tab")
	text := strings.Join(strings.Fields(plain(m)), " ")
	inv := demo.Inventory()
	words := present.EventWords(i18n.Loc{Lang: i18n.UK}, inv.Apps[0].Extensions[0].Events)
	if len(words) != 26 {
		t.Fatalf("the demo hook has %d events", len(words))
	}
	for _, w := range words {
		if !strings.Contains(text, w) {
			t.Errorf("event %q not named:\n%s", w, plain(m))
		}
	}
	if strings.Contains(text, "та ще") {
		t.Error("all of them, no \"та ще\"")
	}
	press(m, "tab")
	if !strings.Contains(plain(m), "та ще 20.") {
		t.Error("Tab again shows fewer")
	}
}

// Answers need the seam; a read-only app still offers them (they write only purrmit's state).
func TestAnswersOffered(t *testing.T) {
	in := secondLaunch(demoInput())
	in.Answer = nil
	m := start(t, in, 100, 30)
	if err := m.Open(tui.ScreenCard, "Claude Code/"+demo.EveryActionHook); err != nil {
		t.Fatal(err)
	}
	if f := plain(m); strings.Contains(f, "Підтвердити") || !strings.Contains(f, "  Вимкнути") {
		t.Errorf("without Input.Answer no answer is offered:\n%s", f)
	}

	ro, _ := realInput(t, "readonly-apps")
	m = start(t, secondLaunch(ro), 100, 60)
	press(m, "enter")
	if !strings.HasPrefix(m.Screen(), "card:") {
		t.Fatalf("the first item opens a card: %s", m.Screen())
	}
	if f := plain(m); !strings.Contains(f, "  Підтвердити") || !strings.Contains(f, "Змінити це можна лише в самому застосунку") {
		t.Errorf("a read-only app still offers the answer:\n%s", f)
	}

	// The switch of an app is a fact: it asks for no answer and offers only "Назад".
	m = start(t, secondLaunch(demoInput()), 100, 40)
	if err := m.Open(tui.ScreenCard, "Claude Desktop/bypass-permissions-mode"); err != nil {
		t.Fatal(err)
	}
	f := plain(m)
	if strings.Contains(f, "Підтвердити") || !strings.Contains(f, "  Назад") || strings.ContainsAny(f, "▲✓✗") {
		t.Errorf("the switch:\n%s", f)
	}
	press(m, "down", "enter")
	wantScreen(t, m, "home")
	if j, _ := m.Judgement("Claude Desktop/bypass-permissions-mode"); j.Verdict != model.VerdictNone {
		t.Errorf("the switch is judged: %+v", j)
	}
}

// Footer keys that do nothing are not shown.
func TestFooterShowsOnlyLiveKeys(t *testing.T) {
	m := start(t, secondLaunch(demoInput()), 100, 60)
	footer := func() string {
		lines := strings.Split(strings.TrimRight(plain(m), "\n"), "\n")
		return lines[len(lines)-1]
	}
	if err := m.Open(tui.ScreenCard, "Claude Code/company-wiki"); err != nil {
		t.Fatal(err)
	}
	if f := footer(); strings.Contains(f, "Enter") || strings.Contains(f, "↑↓") || !strings.Contains(f, "Esc назад") {
		t.Errorf("a card with nothing to choose: %q", f)
	}
	if err := m.Open(tui.ScreenCard, "Claude Code/"+demo.EveryActionHook); err != nil {
		t.Fatal(err)
	}
	// Nothing is chosen as the card opens: Enter would do nothing.
	// The footer says how to reach them.
	if f := footer(); strings.Contains(f, "Enter") || !strings.Contains(f, "↓ дії") {
		t.Errorf("a card with choices, nothing chosen: %q", f)
	}
	press(m, "down")
	if f := footer(); !strings.Contains(f, "Enter виконати") || !strings.Contains(f, "↑↓ вибір") {
		t.Errorf("a card with a choice made: %q", f)
	}
	if err := m.Open(tui.ScreenAbout, ""); err != nil {
		t.Fatal(err)
	}
	if f := strings.TrimSpace(footer()); f != "Esc назад" {
		t.Errorf("about: %q", f)
	}
}

// In a narrow terminal the name and the verdict symbol stay on the first line and the reason goes on
// below, whole. The rows of an app's page sit in a group of their kind and do not repeat the kind,
// so the row of flow-mcp fits 80 columns on one line; two lines are checked at 66.
func TestNarrowRowsKeepNameAndMark(t *testing.T) {
	cut := start(t, secondLaunch(demoInput()), 66, 24)
	if err := cut.Open(tui.ScreenApp, "Claude Code"); err != nil {
		t.Fatal(err)
	}
	row := lineWith(t, cut, "flow-mcp")
	if !strings.Contains(row, "▲ flow-mcp") || strings.Contains(row, "…") || ansi.StringWidth(row) > 66 {
		t.Errorf("a long reason at 66 columns: %q", row)
	}
	wantIn(t, cut, "▲ flow-mcp сервера вже немає, а дозвіл без запитань лишився")
	m := start(t, secondLaunch(demoInput()), 80, 24)
	if err := m.Open(tui.ScreenApp, "Claude Code"); err != nil {
		t.Fatal(err)
	}
	row = lineWith(t, m, "flow-mcp")
	if !strings.Contains(row, "▲ flow-mcp") || ansi.StringWidth(row) > 80 {
		t.Errorf("a long reason at 80 columns: %q", row)
	}
	row = lineWith(t, m, "agent-hub")
	if !strings.Contains(row, "з'явився вчора, ставив не purrmit") {
		t.Errorf("the reason is whole while it fits: %q", row)
	}
	press(m, "esc")
	row = lineWith(t, m, "pdf-tools")
	if !strings.Contains(row, "✗ pdf-tools: є прихований текст") {
		t.Errorf("home at 80 columns: %q", row)
	}
}

// Colours: red only on lines of something bad, yellow only on lines of something worth
// a look, and the selected row on a neutral background, never yellow.
func TestColourRule(t *testing.T) {
	const red, yellow, yellowBG = "38;2;255;95;86", "38;2;255;194;26", "48;2;255;194;26"
	check := func(where string, m *tui.Model) {
		t.Helper()
		for _, l := range strings.Split(m.Frame(), "\n") {
			text := ansi.Strip(l)
			if strings.Contains(l, red) && !strings.Contains(text, "✗") {
				t.Errorf("%s: red without ✗: %q", where, text)
			}
			if strings.Contains(l, yellow) && !strings.Contains(text, "▲") && !strings.ContainsAny(text, "▀▄█") {
				t.Errorf("%s: yellow without ▲: %q", where, text)
			}
			if strings.Contains(l, yellowBG) {
				t.Errorf("%s: a yellow background: %q", where, text)
			}
		}
	}
	m := start(t, secondLaunch(demoInput()), 100, 30)
	check("home", m)
	for _, name := range []string{"Claude Code", "Codex", "Claude Desktop"} {
		if err := m.Open(tui.ScreenApp, name); err != nil {
			t.Fatal(err)
		}
		check(name, m)
	}
	for _, name := range []string{"Claude Code/" + demo.EveryActionHook, "Codex/github", "Claude Code/" + demo.BadSkill, "Claude Desktop/github"} {
		if err := m.Open(tui.ScreenCard, name); err != nil {
			t.Fatal(err)
		}
		check(name, m)
	}
}

// One program started with other arguments in two places is one row, and its card shows every
// command line of its records: an answer given there covers what the person saw, and a command
// line added later has another fingerprint and is new again.
func TestCardShowsEveryCommandItAnswersFor(t *testing.T) {
	in, _ := realInput(t, "real-shapes")
	m := start(t, secondLaunch(in), 220, 60)
	if err := m.Open(tui.ScreenCard, "Claude Code/agent-hub"); err != nil {
		t.Fatal(err)
	}
	press(m, "home", "tab")
	f := plain(m)
	for _, app := range []string{`hook claude`, `hook "codex"`} {
		if !strings.Contains(f, app) {
			t.Errorf("the card does not show the command line with %s:\n%s", app, f)
		}
	}
}

// The answer is offered on the first tab as well: every command line it accepts stands there
// too, so a later command added under the same program is seen before it is answered.
func TestCardShowsTheCommandsWhereTheAnswerIsOffered(t *testing.T) {
	in, e := realInput(t, "real-shapes")
	seenWithout(t, e, "agent-hub")
	m := start(t, secondLaunch(in), 220, 80)
	if err := m.Open(tui.ScreenCard, "Claude Code/agent-hub"); err != nil {
		t.Fatal(err)
	}
	press(m, "home")
	f := plain(m)
	if !strings.Contains(f, "Підтвердити") {
		t.Fatalf("the card offers no answer:\n%s", f)
	}
	// A line may wrap anywhere between two words.
	for _, app := range []string{`claude --event`, `hook "codex"`} {
		if !strings.Contains(said(m), app) {
			t.Errorf("the first tab offers the answer without the command line with %s:\n%s", app, f)
		}
	}
}
