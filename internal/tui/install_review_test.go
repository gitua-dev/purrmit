package tui_test

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/demo"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/tui"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// Tests of the interface fixes that came out of the review of the install.

// The install is bound to the rows of step 2. A row that reads otherwise in the scan before
// the write, or before a retry, is not written and says so; the other apps go on.
func TestInstallBoundToStepTwo(t *testing.T) {
	f := newFake(tui.InstallOffer{Name: "notes-sync"}, can("claude-code"), can("claude-desktop"))
	m := flowModel(t, f)
	checkLink(m, demo.LinkOK)
	act(m, "enter")
	wantScreen(t, m, "install:where")
	// While step 2 is open, another release lands in Claude Desktop by hand.
	f.mu.Lock()
	f.targets[1] = tui.InstallTarget{App: "claude-desktop", State: tui.InstallReplace, Was: "1.0.0", Name: "notes-sync"}
	f.mu.Unlock()
	act(m, "space", "down", "space", "down", "enter")
	wantScreen(t, m, "install:done")
	if len(f.ticked) != 1 || len(f.ticked[0]) != 1 || f.ticked[0][0] != "claude-code" {
		t.Fatalf("planned %v, want Claude Code alone", f.ticked)
	}
	wantIn(t, m, "notes-sync стоїть у Claude Code.", "У Claude Desktop не вдалося:",
		"Налаштування змінилися. Нічого не записано. Почни встановлення заново.")
	if strings.Contains(plain(m), "Спробувати ще") {
		t.Errorf("a changed row offers a retry:\n%s", plain(m))
	}

	// The retry: the file was held; by the retry the row changed: nothing planned.
	f = newFake(tui.InstallOffer{Name: "notes-sync"}, can("claude-code"), can("claude-desktop"))
	f.failOnce["claude-desktop"] = tui.FailHeld
	m = flowModel(t, f)
	checkLink(m, demo.LinkOK)
	act(m, "enter", "space", "down", "space", "down", "enter")
	wantIn(t, m, "Спробувати ще для Claude Desktop")
	f.mu.Lock()
	f.targets[1] = tui.InstallTarget{App: "claude-desktop", State: tui.InstallSame, Name: "notes-sync"}
	f.mu.Unlock()
	choose(t, m, "Спробувати ще для Claude Desktop")
	act(m, "enter")
	if f.prepares != 1 {
		t.Errorf("the retry planned again over a changed row: %d plans", f.prepares)
	}
	wantIn(t, m, "Налаштування змінилися.")
	if strings.Contains(plain(m), "стоїть у Claude Code і Claude Desktop") {
		t.Errorf("a row someone else filled reads as this install's:\n%s", plain(m))
	}
}

// plainVarOffer asks a required plain variable.
func plainVarOffer() tui.InstallOffer {
	return tui.InstallOffer{Name: "notes-sync", Keys: []check.Key{{Name: "NOTES_LABEL", Required: true}}}
}

// Wide characters in a narrow field do not break the key screen; the end stays in view.
func TestInstallKeyFieldWideCharacters(t *testing.T) {
	f := newFake(plainVarOffer(), can("claude-desktop"))
	in := installInput(localeUK, f)
	m := start(t, in, 80, 24)
	checkLink(m, demo.LinkOK)
	// One row: it is ticked already and the cursor is on «Поставити».
	act(m, "enter", "enter")
	wantScreen(t, m, "install:keys")
	act(m, "paste:"+strings.Repeat("数据", 20)+"末")
	if !strings.Contains(plain(m), "据末") {
		t.Errorf("the end of the value is not in view:\n%s", plain(m))
	}
}

// What surrounds a typed value is cut before anything sees it; a value of spaces
// alone is no value, and Done says the variable is not set.
func TestInstallKeyValueTrimmed(t *testing.T) {
	for _, tc := range []struct {
		typed, want string
	}{
		// want is what the value must read once cut; the test sees only whether one was handed.
		{"   ", ""},
		{"  my label\t", "my label"},
	} {
		f := newFake(plainVarOffer(), can("claude-desktop"))
		m := flowModel(t, f)
		checkLink(m, demo.LinkOK)
		act(m, "enter", "enter")
		wantScreen(t, m, "install:keys")
		act(m, "paste:"+tc.typed, "down", "enter")
		wantScreen(t, m, "install:done")
		if len(f.choices) != 1 {
			t.Fatalf("%q: planned %d times", tc.typed, len(f.choices))
		}
		handed := len(f.names[0]) == 1 && f.names[0][0] == "NOTES_LABEL"
		if handed != (tc.want != "") || !f.trimmed[0] {
			t.Errorf("%q: handed %v %v, trimmed %v", tc.typed, handed, f.names[0], f.trimmed[0])
		}
		unset := strings.Contains(plain(m), "NOTES_LABEL не задано")
		if unset != (tc.want == "") {
			t.Errorf("%q: Done says unset %v:\n%s", tc.typed, unset, plain(m))
		}
	}
}

// A replace keeps its entry's folders; step 2 says so, and Done names the apps that got the
// chosen folder.
func TestInstallReplaceKeepsFolders(t *testing.T) {
	offer := tui.InstallOffer{Name: "notes-sync", Folders: tui.FolderAskOneOrHome}
	f := newFake(offer, can("claude-code"), tui.InstallTarget{App: "claude-desktop", State: tui.InstallReplace, Was: "1.0.0", Name: "notes-sync"})
	m := flowModel(t, f)
	checkLink(m, demo.LinkOK)
	act(m, "enter", "~/Notes", "enter")
	wantScreen(t, m, "install:where")
	wantIn(t, m, "замінить версію 1.0.0 · папки лишаться як були")
	act(m, "space", "down", "space", "down", "enter")
	wantScreen(t, m, "install:done")
	wantSaid(t, m, "У налаштуваннях Claude Code вказано одну папку: ~/Notes. Дотримується цього сам сервер, purrmit його не обмежує.",
		"У Claude Desktop доступ як був.")
	if strings.Contains(said(m), "У налаштуваннях вказано") {
		t.Errorf("Done gives the folder to every app:\n%s", plain(m))
	}
}

// A record the app turned off reads so in step 2.
func TestInstallSameButOff(t *testing.T) {
	f := newFake(tui.InstallOffer{Name: "notes-sync"}, can("claude-code"),
		tui.InstallTarget{App: "codex", State: tui.InstallSame, Off: true, Record: &model.Extension{ID: "x"}})
	m := flowModel(t, f)
	checkLink(m, demo.LinkOK)
	act(m, "enter")
	wantIn(t, m, "уже стоїть, та сама версія, вимкнений")
}

// In the form itself: a key of spaces alone is an empty key, «Далі» asks for it again.
func TestInstallKeyOfSpacesIsEmpty(t *testing.T) {
	f := keysFake()
	m := flowModel(t, f)
	checkLink(m, demo.LinkOK)
	act(m, keysSteps...)
	act(m, "paste:   \t", "down", "enter")
	wantScreen(t, m, "install:keys")
	if f.prepares != 0 {
		t.Errorf("a key of spaces was planned")
	}
}

// «Скасувати встановлення» over a file another program holds says so and
// offers «Спробувати ще» for that app, as a card and the history do; the retry undoes it.
func TestInstallUndoOfAHeldFileOffersRetry(t *testing.T) {
	f := twoApps()
	f.undoFailOnce["claude-desktop"] = tui.FailHeld
	m := flowModel(t, f)
	checkLink(m, demo.LinkOK)
	act(m, withoutKey...)
	wantScreen(t, m, "install:done")
	choose(t, m, "Скасувати встановлення")
	act(m, "enter")
	wantIn(t, m, "У Claude Desktop лишилось:", "Спробувати ще для Claude Desktop")
	choose(t, m, "Спробувати ще для Claude Desktop")
	act(m, "enter")
	wantIn(t, m, "Скасовано. Нічого не лишилось.")
	if len(f.undone) != 2 {
		t.Errorf("undone %v, want both apps", f.undone)
	}
	if strings.Contains(plain(m), "Спробувати ще") {
		t.Errorf("a retry is still offered:\n%s", plain(m))
	}
}

// Right after an install the home said «Усе спокійно», `purrmit list` and the
// next start said the new server's release was just out. The round of lookups of this launch did not
// know the package the install brought; it is asked about after the write, it alone, once.
func TestInstallBringsALookupOfItsPackage(t *testing.T) {
	f := twoApps()
	in := installInput(localeUK, f)
	installed := false
	base := in.Load
	in.Load = func(progress func(clients.AppResult)) inventory.Inventory {
		inv := base(progress)
		if installed {
			app := &inv.Apps[0]
			app.Extensions = append(app.Extensions, model.Extension{
				ID: "new-notes", Client: app.Spec.ID, Kind: model.KindLocalServer, Scope: model.ScopeUser, Name: "notes-sync", State: model.StateEnabled,
				Launch: &model.Launch{Command: "npx", Args: []string{"-y", "notes-sync@9.9.9"}},
			})
		}
		return inv
	}
	var asked [][]check.Target
	in.Lookup = func(_ context.Context, targets []check.Target, _ bool) *check.Lookups {
		asked = append(asked, targets)
		l := &check.Lookups{Of: map[string]check.Lookup{}, Packages: len(targets)}
		for _, tg := range targets {
			if strings.Contains(strings.Join(tg.Launch.Args, " "), "notes-sync@9.9.9") {
				published := in.Env.Now().Add(-5 * time.Hour)
				l.Of[tg.Key] = check.Lookup{Registry: true, Findings: checks.RegistryFindings(checks.RegistryFacts{Published: &published, Now: in.Env.Now()})}
			}
		}
		return l
	}
	session := verdict.Memory(in.Env, true)
	in.Rejudge = func(apps []clients.AppResult) { session.Judge(apps) }
	m := tui.New(in)
	m.Send(tea.WindowSizeMsg{Width: 120, Height: 36})
	drive(m, m.LoadNowCmd(), 10)
	first := len(asked)
	if first != 1 {
		t.Fatalf("lookups at start: %d rounds", first)
	}
	checkLink(m, demo.LinkOK)
	installed = true
	act(m, withoutKey...)
	wantScreen(t, m, "install:done")
	choose(t, m, "На головну")
	act(m, "enter")
	if len(asked) != 2 || len(asked[1]) != 1 || !strings.Contains(strings.Join(asked[1][0].Launch.Args, " "), "notes-sync@9.9.9") {
		t.Fatalf("after the install asked %d rounds, the last %v", len(asked), asked[len(asked)-1])
	}
	// The row leads with «з'явився сьогодні» (this fake's plan acknowledges nothing); the card
	// lists every reason.
	act(m, "/", "paste:notes-sync", "enter", "enter")
	wantIn(t, m, "Цій версії")
	act(m, "esc", "esc", "2", "1")
	if len(asked) != 2 {
		t.Errorf("asked again: %d rounds", len(asked))
	}
}
