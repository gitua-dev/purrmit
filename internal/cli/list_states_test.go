package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
)

// The plain list names the same states Overview does: settings that could not be read, something
// bad among what is off. The exit code and the JSON form keep what they said.
func TestListNamesHiddenStates(t *testing.T) {
	const offBad = "[mcp_servers.runner]\ncommand = \"/tmp/run.sh\"\nenabled = false\n"
	for _, tc := range []struct {
		name, set, codex string
		want, never      []string
		verdict          string
		looks            int
	}{
		{"nothing read", "codex-broken", "",
			[]string{"purrmit · розширення невідомі · 1 застосунок", "▲ Не все вдалося прочитати, тож список неповний. У прочитаному поганого не знайдено.", "Codex · розширення невідомі · ▲", "Не вдалося прочитати налаштування Codex: помилка в рядку"},
			[]string{"0 розширень"}, "worth-a-look", 1},
		{"a part read", "claude-code-broken-settings", "",
			[]string{"purrmit · 3 розширення, список неповний · 1 застосунок", "Claude Code · 3 розширення, список неповний"}, nil, "worth-a-look", 2},
		{"one app of two", "claude-code-basic", "[mcp_servers.x\n",
			[]string{"purrmit · 8 розширень, список неповний · 2 застосунки", "Claude Code · 8 розширень · ▲", "Codex · розширення невідомі · ▲"},
			[]string{"0 розширень"}, "worth-a-look", 2},
		{"bad and off", "empty", offBad,
			[]string{"✓ Серед увімкнених поганого не знайдено, нового з минулого разу немає.", "Codex · 1 розширення · ✓ у порядку, крім вимкненого", "Серед вимкнених є погане: 1. Перш ніж вмикати, глянь у картку.", "вимкнено"},
			[]string{"список неповний", "Усе спокійно"}, "ok", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := envtest.Home(t, tc.set)
			if tc.codex != "" {
				p := filepath.Join(e.Home, ".codex", "config.toml")
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(tc.codex), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			code, out, _ := run(t, e, "list", "--lang", "uk")
			if code != ExitOK {
				t.Errorf("exit code %d", code)
			}
			for _, w := range tc.want {
				if !strings.Contains(out, w) {
					t.Errorf("no %q in\n%s", w, out)
				}
			}
			for _, w := range tc.never {
				if strings.Contains(out, w) {
					t.Errorf("%q in\n%s", w, out)
				}
			}
			code, out, _ = run(t, e, "list", "--json")
			var doc struct {
				Verdict string `json:"verdict"`
				Look    int    `json:"worth_a_look"`
				Bad     int    `json:"bad"`
			}
			if err := json.Unmarshal([]byte(out), &doc); err != nil {
				t.Fatal(err)
			}
			if code != ExitOK || doc.Verdict != tc.verdict || doc.Look != tc.looks || doc.Bad != 0 {
				t.Errorf("JSON: exit %d, %+v", code, doc)
			}
		})
	}
}
