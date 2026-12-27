package tui_test

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/demo"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/tui"
)

// The behaviour of the install screens with a made-up installer: what each choice leads to, what
// is handed to the installer, the order of the writes, the retry, the undo, and that a typed key
// shows in no frame and stays in no field of the model.

func flowModel(t *testing.T, f *fakeInstall) *tui.Model {
	t.Helper()
	return start(t, installInput(localeUK, f), 120, 36)
}

// «Не ставити» and Esc go home with the field cleared; nothing is planned.
func TestInstallStep1Leaves(t *testing.T) {
	for _, keys := range [][]string{{"down", "down", "enter"}, {"esc"}} {
		f := twoApps()
		m := flowModel(t, f)
		checkLink(m, demo.LinkOK)
		wantIn(t, m, "крок 1 з 2", "› Дозволити тільки одну папку", "Дозволити всю домашню папку", "Не ставити")
		act(m, keys...)
		if m.Screen() != "home" || m.Field() != "" || f.prepares != 0 {
			t.Errorf("%v: screen %q, field %q, prepared %d", keys, m.Screen(), m.Field(), f.prepares)
		}
	}
}

// The check's own choices when the thing is not installable; and without an installer the result stays the check's, line included.
func TestInstallNotAndNil(t *testing.T) {
	m := flowModel(t, newFake(tui.InstallOffer{Not: check.NotServer}))
	checkLink(m, demo.LinkOK)
	wantIn(t, m, "Немає ознак MCP-сервера, тож purrmit його не ставить.", "› На головну", "Перевірити інше посилання")
	if f := plain(m); strings.Contains(f, "крок 1 з 2") || strings.Contains(f, "Поставити") {
		t.Errorf("a check that offers no install reads as step 1:\n%s", f)
	}
	act(m, "down", "enter")
	if m.Screen() != "link" || !m.Typing() {
		t.Errorf("«Перевірити інше посилання»: %q", m.Screen())
	}

	in := installInput(localeUK, nil)
	in.Write.Install = nil
	m = start(t, in, 120, 36)
	checkLink(m, demo.LinkOK)
	wantIn(t, m, "Звідси це поки не поставити.")
	if strings.Contains(plain(m), "Поставити") || strings.Contains(plain(m), "крок 1") {
		t.Errorf("no installer, yet an install is offered:\n%s", plain(m))
	}
}

// The folder field, step 2 on a scan made when it opens, Esc back to step 1 with
// the folder kept, «Дозволити всю домашню папку» with Home.
func TestInstallFolderAndWhere(t *testing.T) {
	f := twoApps()
	in := installInput(localeUK, f)
	loads := 0
	load := in.Load
	in.Load = func(p func(clients.AppResult)) inventory.Inventory { loads++; return load(p) }
	var seen int
	inner := f.installer().Targets
	wr := *in.Write
	inst := *wr.Install
	inst.Targets = func(r *check.Report, c tui.InstallChoice, apps []clients.AppResult) []tui.InstallTarget {
		seen = loads
		return inner(r, c, apps)
	}
	wr.Install = &inst
	in.Write = &wr
	m := start(t, in, 120, 36)
	checkLink(m, demo.LinkOK)
	act(m, "enter")
	wantScreen(t, m, "install:folder")
	act(m, "~/Nope", "enter")
	wantScreen(t, m, "install:folder")
	wantIn(t, m, "Папки ~/Nope не існує.")
	act(m, "ctrl+u", "~/Notes")
	before := loads
	act(m, "enter")
	wantScreen(t, m, "install:where")
	if seen != before+1 {
		t.Errorf("step 2 read from scan %d, want a new scan after %d", seen, before)
	}
	wantIn(t, m, "notes-sync · налаштовано на папку ~/Notes · версія 1.4.2", "крок 2 з 2", "[ ] Claude Code", "[ ] Claude Desktop",
		"потім перезапусти його", "VS Code уже стоїть, та сама версія", "Пробіл позначити")
	act(m, "esc")
	wantScreen(t, m, "check:result")
	wantIn(t, m, "› Дозволити тільки папку ~/Notes")
	act(m, "enter")
	wantScreen(t, m, "install:folder")
	if !strings.Contains(plain(m), "~/Notes") {
		t.Errorf("the field is not pre-filled:\n%s", plain(m))
	}
	act(m, "esc", "down", "enter")
	wantScreen(t, m, "install:where")
	wantIn(t, m, "notes-sync · уся домашня папка · версія 1.4.2")
	act(m, "space", "down", "down", "enter", "down", "down", "enter")
	wantScreen(t, m, "install:done")
	if len(f.choices) != 1 || !f.choices[0].Home || f.choices[0].Folder != "" {
		t.Errorf("choices %+v, want the home folder", f.choices)
	}
	wantIn(t, m, "Доступ: уся домашня папка.")
}

// One row offered is ticked, and «Поставити» goes on at once; nothing ticked says so.
func TestInstallWhereTicks(t *testing.T) {
	f := newFake(tui.InstallOffer{Name: "notes-sync"}, can("claude-code"), tui.InstallTarget{App: "antigravity", State: tui.InstallReadOnly})
	m := flowModel(t, f)
	checkLink(m, demo.LinkOK)
	act(m, "enter")
	wantIn(t, m, "[x] Claude Code", "› Поставити")
	act(m, "up", "space", "down", "enter")
	wantIn(t, m, "Познач хоча б один застосунок.")
	if f.prepares != 0 {
		t.Fatal("planned with nothing ticked")
	}
	act(m, "up", "space", "down", "enter")
	wantScreen(t, m, "install:done")
	if len(f.ticked) != 1 || !slices.Equal(f.ticked[0], []model.ClientID{"claude-code"}) {
		t.Errorf("ticked %v", f.ticked)
	}
}

// Already installed everywhere opens the card of the first app that has it.
func TestInstallAlreadyOpensCard(t *testing.T) {
	m := flowModel(t, nil)
	checkLink(m, demo.LinkInstalled)
	act(m, "enter")
	wantIn(t, m, "memory уже стоїть у Claude Code, Claude Desktop, VS Code і Codex, та сама версія.", "› Відкрити його картку")
	act(m, "enter")
	wantScreen(t, m, "card:vscode:memory")
	act(m, "esc")
	wantScreen(t, m, "install:where")
	act(m, "down", "enter")
	wantScreen(t, m, "home")
}

// The release before a fresh one is checked first; its result is a step 1 of its own.
func TestInstallPreviousChecksFirst(t *testing.T) {
	in := installInput(localeUK, nil)
	var mu sync.Mutex
	var texts []string
	inner := in.Check
	in.Check = func(ctx context.Context, text string, lookups bool, progress func(check.Step)) (*check.Report, error) {
		mu.Lock()
		texts = append(texts, text)
		mu.Unlock()
		return inner(ctx, text, lookups, progress)
	}
	m := start(t, in, 120, 36)
	checkLink(m, demo.LinkLook)
	act(m, "down", "down", "enter")
	wantScreen(t, m, "check:result")
	if len(texts) != 2 || texts[1] != demo.LinkOK {
		t.Fatalf("checks %q, want the previous release checked", texts)
	}
	wantIn(t, m, "1.4.2 від 12 жовтня", "крок 1 з 2", "› Дозволити тільки одну папку")
	if strings.Contains(plain(m), "Поставити попередню") {
		t.Errorf("a release that is not fresh offers the one before it:\n%s", plain(m))
	}
}

// The plans are written one after another in the order of the rows; a failed
// app does not stop the others; Done lists it; «Спробувати ще для …» plans only that app under the
// same install and writes it; keys wait while a write runs.
func TestInstallOrderAndRetry(t *testing.T) {
	f := newFake(tui.InstallOffer{Name: "notes-sync"}, can("claude-code"), can("claude-desktop"), can("codex"))
	f.failOnce["claude-desktop"] = tui.FailHeld
	m := flowModel(t, f)
	checkLink(m, demo.LinkOK)
	act(m, "enter", "space", "down", "space", "down", "space", "down")
	// Enter on «Поставити», then a key while the first write is not through yet.
	cmd := m.Send(key("enter"))
	wantScreen(t, m, "install:done")
	wantIn(t, m, "Повторне читання налаштувань застосунків…")
	run(m, m.Send(key("esc")))
	wantScreen(t, m, "install:done")
	run(m, cmd)
	if got := strings.Join(f.applied, " "); got != "claude-code claude-desktop codex" {
		t.Errorf("applied %q", got)
	}
	wantIn(t, m, "notes-sync стоїть у Claude Code і Codex.", "У Claude Desktop не вдалося:",
		"Файл відкрито в іншій програмі", "~/.config/claude-desktop.json",
		"Спробувати ще для Claude Desktop", "Скасувати встановлення")
	choose(t, m, "Спробувати ще для Claude Desktop")
	act(m, "enter")
	if len(f.choices) != 2 || f.choices[1].ID != "inst-1" || !slices.Equal(f.ticked[1], []model.ClientID{"claude-desktop"}) {
		t.Errorf("retry planned %+v for %v, want inst-1 for Claude Desktop", f.choices, f.ticked)
	}
	if got := strings.Join(f.applied, " "); got != "claude-code claude-desktop codex claude-desktop" {
		t.Errorf("applied %q", got)
	}
	wantIn(t, m, "notes-sync стоїть у Claude Code, Codex і Claude Desktop.")
	if strings.Contains(plain(m), "не вдалося") || strings.Contains(plain(m), "Спробувати ще") {
		t.Errorf("Done keeps the failure after the retry:\n%s", plain(m))
	}
	// «Скасувати встановлення» undoes the three rows of the one install, newest first.
	choose(t, m, "Скасувати встановлення")
	act(m, "enter")
	if got := strings.Join(f.undone, " "); got != "inst-1-claude-desktop inst-1-codex inst-1-claude-code" {
		t.Errorf("undone %q", got)
	}
	wantIn(t, m, "Скасовано. Нічого не лишилось.")
}

// A row changed since asks before it is removed with the changes; yes forces it.
func TestInstallUndoForced(t *testing.T) {
	f := conflictDesktop()
	m := flowModel(t, f)
	checkLink(m, demo.LinkOK)
	act(m, withoutKey...)
	act(m, "down", "enter")
	wantSaid(t, m, "notes-sync змінився після встановлення. Прибрати його разом зі змінами? Копії не буде.", "Прибрати", "› Скасувати")
	act(m, "up", "enter")
	if len(f.forced) != 1 || f.forced[0] != "inst-1-claude-desktop" {
		t.Errorf("forced %v", f.forced)
	}
	wantIn(t, m, "Скасовано. Нічого не лишилось.")
	act(m, "enter")
	wantScreen(t, m, "home")
}

// The history reads an install row and «Повернути» undoes that one app.
func TestInstallHistoryRow(t *testing.T) {
	m := flowModel(t, nil)
	if err := m.Open(tui.ScreenHistory, ""); err != nil {
		t.Fatal(err)
	}
	wantIn(t, m, "поставлено memory у Claude Code")
	// Newest first: the install of three days ago is the third row.
	act(m, "down", "down", "enter")
	wantSaid(t, m, "Прибрано.", "Якщо Claude Code зараз відкритий, перезапусти його: до того розширення може ще працювати", "Це демо: насправді нічого не змінено.")
}

// secretKey is the key typed in the tests of the key step.
const secretKey = "sk-test-install-9f8e7d6c5b4a"

// A key typed with key presses and one pasted are in no frame of the run, the
// installer gets them, and once Done is left no field of the model holds them.
func TestInstallKeyNeverShown(t *testing.T) {
	for _, how := range []string{"typed", "pasted"} {
		t.Run(how, func(t *testing.T) {
			f := keysFake()
			f.failOnce["claude-desktop"] = tui.FailBusy
			var got []string
			inner := f.prepare
			in := installInput(localeUK, f)
			wr := *in.Write
			inst := *wr.Install
			inst.Prepare = func(r *check.Report, c tui.InstallChoice, ticked []tui.InstallTarget) (*tui.Install, error) {
				got = append(got, c.Values[keyNotes])
				return inner(r, c, ticked)
			}
			wr.Install = &inst
			in.Write = &wr
			tm := teatest.NewTestModel(t, tui.New(in), teatest.WithInitialTermSize(120, 36))
			out := watch(t, tm.Output(), 120, 36)
			out.wait(t, "Є погане", 0)
			tm.Send(key("3"))
			tm.Send(tea.PasteMsg{Content: demo.LinkOK})
			tm.Send(key("enter"))
			out.wait(t, "крок 1 з 2", 0)
			// «Поставити» scans first: keys wait for step 2 to be on screen.
			tm.Send(key("enter"))
			out.wait(t, "КУДИ ПОСТАВИТИ?", 0)
			for _, k := range keysSteps[1:] {
				tm.Send(key(k))
			}
			out.wait(t, "КЛЮЧ ДЛЯ", 0)
			if how == "typed" {
				for _, r := range secretKey {
					tm.Send(key(string(r)))
				}
			} else {
				tm.Send(tea.PasteMsg{Content: secretKey + "\n"})
			}
			tm.Send(key("down"))
			tm.Send(key("enter"))
			out.wait(t, "Спробувати ще для Claude Desktop", 0)
			// The retry plans with the same answers, the key included.
			mark := out.len()
			tm.Send(key("down"))
			tm.Send(key("down"))
			tm.Send(key("enter"))
			out.wait(t, "Claude Desktop.", mark)
			mark = out.len()
			tm.Send(key("esc"))
			out.wait(t, "Є погане", mark)
			tm.Send(key("q"))
			tm.WaitFinished(t, teatest.WithFinalTimeout(3*time.Second))
			if out.has(secretKey) || out.has(secretKey[:12]) {
				t.Fatal("the key is in a frame")
			}
			if len(got) != 2 || got[0] != secretKey || got[1] != secretKey {
				t.Fatalf("the installer got %d values, want the key twice", len(got))
			}
			final, ok := tm.FinalModel(t).(*tui.Model)
			if !ok {
				t.Fatal("final model")
			}
			if places := final.Holds(secretKey); len(places) > 0 {
				t.Errorf("the key stays in the model after Done: %v", places)
			}
			if final.InstallScreens() != 0 {
				t.Errorf("%d install screens left open", final.InstallScreens())
			}
		})
	}
}

// A key with a control character is refused by Prepare; the line says so and shows
// no value; Esc drops what was typed.
func TestInstallKeyChars(t *testing.T) {
	f := keysFake()
	m := flowModel(t, f)
	checkLink(m, demo.LinkOK)
	act(m, keysSteps...)
	act(m, "paste:"+secretKey+"\x07", "down", "enter")
	wantScreen(t, m, "install:keys")
	wantIn(t, m, "Ключ містить недопустимі символи.")
	if strings.Contains(m.Frame(), secretKey) {
		t.Fatal("the key is in the frame")
	}
	// The field keeps it while the screen is open (and the walk of the model finds it there).
	if len(m.Holds(secretKey)) == 0 {
		t.Fatal("the key is not in the field it was pasted into")
	}
	act(m, "esc")
	wantScreen(t, m, "install:where")
	if places := m.Holds(secretKey); len(places) > 0 {
		t.Errorf("the key stays in the model after Esc: %v", places)
	}
	// Step 2 keeps its ticks and its cursor on «Поставити».
	act(m, "enter")
	wantScreen(t, m, "install:keys")
	if strings.Contains(plain(m), "•") {
		t.Errorf("the field opens with a value:\n%s", plain(m))
	}
}

// Only VS Code ticked asks no key (it asks for it itself); a replace keeps its own.
func TestInstallKeyStepSkipped(t *testing.T) {
	for _, targets := range [][]tui.InstallTarget{
		{can("vscode")},
		{{App: "claude-code", State: tui.InstallReplace, Was: "1.3.0"}},
	} {
		f := newFake(notesOffer(tui.FolderAskNone), targets...)
		m := flowModel(t, f)
		checkLink(m, demo.LinkOK)
		act(m, "enter", "enter")
		wantScreen(t, m, "install:done")
		if strings.Contains(plain(m), "не задано") {
			t.Errorf("%v: a key that was not asked reads unset:\n%s", targets[0].App, plain(m))
		}
	}
}
