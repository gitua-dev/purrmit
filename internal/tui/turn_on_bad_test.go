package tui_test

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/actions"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/tui"
)

// «Увімкнути» of a thing that is off and has something bad asks first, whoever turned it off, and
// writes nothing before the yes. The question opens on «Скасувати».
func TestTurnOnBadAsks(t *testing.T) {
	for _, tc := range []struct {
		name, set, card string
		app             model.ClientID
		add             func(t *testing.T, e *env.Env)
		config          func(e *env.Env) string
		on              func(text string) bool
	}{
		{"taken out by purrmit", "claude-desktop-basic", "Claude Desktop/setup", "claude-desktop", badServer, desktopConfig,
			func(text string) bool { return strings.Contains(text, `"setup"`) }},
		{"its own switch", "codex-basic", "Codex/setup", "codex", badCodexServer, codexConfig,
			func(text string) bool {
				_, setup, _ := strings.Cut(text, "[mcp_servers.setup]")
				return !strings.Contains(setup, "enabled = false")
			}},
	} {
		for _, lang := range []string{"uk", "en"} {
			t.Run(tc.name+" "+lang, func(t *testing.T) {
				in, e := writeInput(t, tc.set)
				tc.add(t, e)
				change(t, e, tc.app, "setup", actions.Off)
				if lang == "en" {
					in.Locale = localeEN
				}
				off := read(t, tc.config(e))
				if tc.on(off) {
					t.Fatalf("not off:\n%s", off)
				}
				ask := byLang{"Увімкнути попри це? Знайдено погане: " + openShell.uk + ".", "Turn it on anyway? Found something bad: " + openShell.en + "."}.in(lang)
				turnOn := byLang{"Увімкнути", "Turn on"}.in(lang)
				m := start(t, in, 120, 36)
				if err := m.Open(tui.ScreenCard, tc.card); err != nil {
					t.Fatal(err)
				}
				choose(t, m, turnOn)
				do(m, "enter")
				wantSaid(t, m, ask)
				wantIn(t, m, byLang{"› Скасувати", "› Cancel"}.in(lang))
				do(m, "enter")
				if strings.Contains(strings.Join(strings.Fields(plain(m)), " "), ask) || read(t, tc.config(e)) != off {
					t.Fatalf("a cancelled question wrote or stayed open:\n%s", plain(m))
				}
				choose(t, m, turnOn)
				do(m, "enter", "up", "enter")
				if got := read(t, tc.config(e)); !tc.on(got) {
					t.Fatalf("still off after the yes:\n%s", got)
				}
				wantIn(t, m, byLang{"Увімкнено.", "Turned on."}.in(lang))
			})
		}
	}
}

// The demo asks the same.
func TestDemoTurnOnBadAsks(t *testing.T) {
	m := start(t, secondLaunch(demoInput()), 120, 36)
	if err := m.Open(tui.ScreenCard, "Codex/runner"); err != nil {
		t.Fatal(err)
	}
	choose(t, m, "Увімкнути")
	do(m, "enter")
	wantIn(t, m, "Увімкнути попри це? Знайдено погане: запускається з тимчасової папки або із завантажень.", "› Скасувати")
}

// Before the first launch there was no other: the calm line does not speak of it.
func TestFirstScanHasNoLastTime(t *testing.T) {
	for _, first := range []bool{true, false} {
		in, _ := realInput(t, "claude-code-hooks")
		in = secondLaunch(in)
		in.FirstScan = func() bool { return first }
		f := plain(start(t, in, 120, 36))
		if !strings.Contains(f, "оганого не знайдено") || strings.Contains(f, "нового з минулого разу немає") == first {
			t.Errorf("first launch %v:\n%s", first, f)
		}
	}
}
