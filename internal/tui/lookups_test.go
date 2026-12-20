package tui_test

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// A build without the lookups never says it checks online (an earlier build said the lookups
// were on and asked about them while no code of it used the network): no first-run question,
// "онлайн: вимкнено" in the sidebar and the narrow header whatever was answered, and the
// setting reads "у демо вимкнене" and does not change.
func TestNoLookupsNoOnlineClaim(t *testing.T) {
	first := demoInput()
	first.Lookups = false
	var firstSaves []store.Settings
	first.Save = func(s store.Settings) error { firstSaves = append(firstSaves, s); return nil }
	m := start(t, first, 134, 40)
	if len(firstSaves) != 1 || firstSaves[0].Lookups != store.LookupsAsk {
		t.Errorf("a first run without the question saves the settings once, unanswered: %+v", firstSaves)
	}
	if m.Asking() || strings.Contains(plain(m), "Перевіряти пакети онлайн") {
		t.Errorf("the first run asks about lookups the build does not do:\n%s", plain(m))
	}

	for _, answered := range []string{store.LookupsYes, store.LookupsNo, ""} {
		in := secondLaunch(demoInput())
		in.Lookups = false
		in.Settings.Lookups = answered
		for _, size := range [][2]int{{134, 40}, {100, 30}, {80, 24}} {
			m := start(t, in, size[0], size[1])
			f := plain(m)
			if strings.Contains(f, "онлайн: увімкнено") || !strings.Contains(f, "онлайн: вимкнено") {
				t.Errorf("answer %q at %dx%d: the network state:\n%s", answered, size[0], size[1], f)
			}
		}
	}

	in := secondLaunch(demoInput())
	in.Lookups = false
	var saved []store.Settings
	in.Save = func(s store.Settings) error { saved = append(saved, s); return nil }
	m = start(t, in, 134, 40)
	press(m, "4", "down")
	if l := selectedLine(m); !strings.Contains(l, "у демо вимкнене") || strings.Contains(l, "Так") {
		t.Errorf("the lookups row: %q", l)
	}
	press(m, "enter")
	if f := plain(m); !strings.Contains(f, "У демо онлайн-перевірка вимкнена") {
		t.Errorf("Enter on the row says nothing:\n%s", f)
	}
	press(m, "4", "down", "right", "4", "down", "left", "4", "down", "enter")
	if m.Settings().Lookups != store.LookupsYes || len(saved) != 0 {
		t.Errorf("the lookups setting changed in a build without them: %q, saves %d", m.Settings().Lookups, len(saved))
	}
}

// With the user's yes the lookups run once the scan is on screen; while they run the sidebar
// says so, their answers turn the rows in place, and a round that lacked answers says that.
func TestLookupsRunAndTurnTheRows(t *testing.T) {
	for _, missing := range []int{0, 1} {
		in := secondLaunch(demoInput())
		var asked [][]check.Target
		var consent []bool
		in.Lookup = func(_ context.Context, targets []check.Target, lookups bool) *check.Lookups {
			asked = append(asked, targets)
			consent = append(consent, lookups)
			l := &check.Lookups{Of: map[string]check.Lookup{}, Packages: len(targets), Missing: missing}
			l.Of[targets[0].Key] = check.Lookup{Findings: checks.RegistryFindings(checks.RegistryFacts{Malicious: []string{"MAL-2025-4242"}, Now: in.Env.Now()})}
			return l
		}
		session := verdict.Memory(in.Env, true)
		judged := 0
		in.Rejudge = func(apps []clients.AppResult) { judged++; session.Judge(apps) }
		m := tui.New(in)
		m.Send(tea.WindowSizeMsg{Width: 134, Height: 40})
		cmd := m.LoadNowCmd()
		if f := plain(m); !strings.Contains(f, "онлайн: перевіряю…") || strings.Contains(f, "MAL-2025-4242") {
			t.Fatalf("while the lookups run:\n%s", f)
		}
		drive(m, cmd, 10)
		if len(asked) != 1 || len(asked[0]) == 0 || !consent[0] || judged != 1 {
			t.Fatalf("asked %d rounds, consent %v, judged %d", len(asked), consent, judged)
		}
		f := plain(m)
		if strings.Contains(f, "онлайн: перевіряю…") {
			t.Errorf("still running:\n%s", f)
		}
		want := "онлайн: увімкнено"
		if missing > 0 {
			want = "онлайн: не все"
		}
		if !strings.Contains(f, want) || !strings.Contains(f, "шкідлив") {
			t.Errorf("missing %d: want %q and the malicious row:\n%s", missing, want, f)
		}
		// Nothing more is asked in this launch.
		press(m, "2", "1")
		if len(asked) != 1 {
			t.Errorf("asked again: %d rounds", len(asked))
		}
	}
}

// Without a yes nothing is asked; the first-run question's «Так, перевіряти онлайн» starts the round, and turning
// the lookups off in the settings cancels a running one, whose late answer is dropped.
func TestLookupsFollowTheAnswer(t *testing.T) {
	in := demoInput()
	in.FirstRun = true
	calls := 0
	var ctxs []context.Context
	in.Lookup = func(ctx context.Context, targets []check.Target, _ bool) *check.Lookups {
		calls++
		ctxs = append(ctxs, ctx)
		return &check.Lookups{Of: map[string]check.Lookup{targets[0].Key: {Findings: checks.RegistryFindings(checks.RegistryFacts{Malicious: []string{"MAL-1"}, Now: in.Env.Now()})}}}
	}
	in.Rejudge = func(apps []clients.AppResult) { verdict.Memory(in.Env, true).Judge(apps) }
	m := tui.New(in)
	m.Send(tea.WindowSizeMsg{Width: 134, Height: 40})
	if cmd := m.LoadNowCmd(); !m.Asking() {
		t.Fatal("no question on the first run")
	} else {
		drive(m, cmd, 10)
	}
	if calls != 0 {
		t.Fatalf("asked before the answer: %d", calls)
	}
	// «Так, перевіряти онлайн» is the first choice, and the cursor starts on it.
	cmd := m.Send(key("enter"))
	if f := plain(m); !strings.Contains(f, "онлайн: перевіряю…") {
		t.Fatalf("after «Так, перевіряти онлайн»:\n%s", f)
	}
	// Turned off before the answer came back: cancelled, and the answer is dropped.
	press(m, "4", "down", "right")
	if m.Settings().Lookups != store.LookupsNo {
		t.Fatalf("setting %q", m.Settings().Lookups)
	}
	drive(m, cmd, 10)
	if calls != 1 || ctxs[0].Err() == nil {
		t.Fatalf("calls %d, cancelled %v", calls, ctxs[0].Err())
	}
	if f := plain(m); strings.Contains(f, "шкідлив") || !strings.Contains(f, "онлайн: вимкнено") {
		t.Errorf("a cancelled round's answer was shown:\n%s", f)
	}
}
