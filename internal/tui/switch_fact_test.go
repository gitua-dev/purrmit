package tui_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/tui"
)

// switchOnly is a later launch on a home whose only remark is that Claude Desktop allows the
// mode without questions.
func switchOnly(t *testing.T) tui.Input {
	t.Helper()
	in, e := realInput(t, "claude-desktop-empty")
	path := filepath.Join(e.Home, ".config", "Claude", "claude_desktop_config.json")
	if err := e.WriteFileAtomic(path, []byte(`{"mcpServers": {}, "preferences": {"bypassPermissionsModeEnabled": true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return secondLaunch(in)
}

// words is a frame without the menu column, its line breaks and its indents, to find a sentence
// that wraps.
func factWords(frame string) string {
	lines := strings.Split(frame, "\n")
	for i, l := range lines {
		if _, right, ok := strings.Cut(l, "│"); ok {
			lines[i] = right
		}
	}
	return strings.Join(strings.Fields(strings.Join(lines, " ")), " ")
}

// The switch of an app is a fact: Overview is calm, and the page of the app tells it whole, with
// the neutral mark and no verdict.
func TestGoldenSwitchFact(t *testing.T) {
	facts := map[string]string{
		"uk": "У Claude Desktop дозволено режим «Bypass permissions». У сесії з цим режимом агент виконує дії, не питаючи тебе.",
		"en": `Claude Desktop allows the "Bypass permissions" mode. In a session set to it the agent acts without asking you.`,
	}
	calm := map[string]string{"uk": "✓ Поганого не знайдено, нового", "en": "✓ Nothing bad found, nothing new"}
	for lang, fact := range facts {
		for _, size := range [][2]int{{80, 24}, {120, 30}} {
			t.Run(lang+"/"+sizeName(size), func(t *testing.T) {
				in := switchOnly(t)
				if lang == "en" {
					in.Locale = localeEN
				}
				m := start(t, in, size[0], size[1])
				// A wide window previews the selected app beside the list, so the fact may be there.
				if f := plain(m); strings.ContainsAny(f, "▲✗") || !strings.Contains(f, calm[lang]) {
					t.Errorf("Overview is not calm:\n%s", f)
				}
				if err := m.Open(tui.ScreenApp, "Claude Desktop"); err != nil {
					t.Fatal(err)
				}
				f := plain(m)
				if !strings.Contains(factWords(f), fact) || !strings.Contains(f, "· ") || strings.ContainsAny(f, "▲✗") {
					t.Errorf("the page of the app:\n%s", f)
				}
				goldenFrame(t, f)
			})
		}
	}
}

// The card of the switch has no verdict and asks for nothing.
func TestSwitchCardAsksNothing(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 30}} {
		m := start(t, switchOnly(t), size[0], size[1])
		if err := m.Open(tui.ScreenCard, "Claude Desktop/bypass-permissions-mode"); err != nil {
			t.Fatal(err)
		}
		f := plain(m)
		for _, no := range []string{"▲", "✓", "✗", "Підтвердити", "ПОРЯДКУ", "Поганого"} {
			if strings.Contains(f, no) {
				t.Errorf("%v: the card says %q:\n%s", size, no, f)
			}
		}
		if !strings.Contains(f, "· НАЛАШТУВАННЯ") || !strings.Contains(f, "не питаючи тебе.") || !strings.Contains(f, "Назад") {
			t.Errorf("%v: the card:\n%s", size, f)
		}
	}
}
