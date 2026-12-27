package cli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
)

// homeWithOnlyTheSwitch is a home whose only remark is that Claude Desktop allows the mode
// without questions.
func homeWithOnlyTheSwitch(t *testing.T) *env.Env {
	t.Helper()
	e := envtest.Home(t, "claude-desktop-empty")
	path := filepath.Join(e.Home, ".config", "Claude", "claude_desktop_config.json")
	if err := e.WriteFileAtomic(path, []byte(`{"mcpServers": {}, "preferences": {"bypassPermissionsModeEnabled": true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestListTellsTheSwitchAsAFact(t *testing.T) {
	cases := map[string]struct{ calm, fact string }{
		"uk": {
			calm: "✓ ",
			fact: "У Claude Desktop дозволено режим «Bypass permissions». У сесії з цим режимом агент виконує дії, не питаючи тебе.",
		},
		"en": {
			calm: "✓ ",
			fact: `Claude Desktop allows the "Bypass permissions" mode. In a session set to it the agent acts without asking you.`,
		},
	}
	for lang, want := range cases {
		code, out, errOut := run(t, homeWithOnlyTheSwitch(t), "list", "--lang", lang)
		if code != ExitOK || errOut != "" {
			t.Fatalf("%s: code %d stderr %q", lang, code, errOut)
		}
		var row string
		for _, line := range strings.Split(out, "\n") {
			if strings.Contains(line, "Bypass") {
				row = line
			}
		}
		if !strings.HasPrefix(row, "  · ") || !strings.HasSuffix(row, want.fact) {
			t.Errorf("%s: row %q", lang, row)
		}
		if strings.Contains(out, "▲") || strings.Contains(out, "✗") || !strings.Contains(out, "\n"+want.calm) {
			t.Errorf("%s: not calm:\n%s", lang, out)
		}
	}
}

func TestListJSONKeepsTheSwitchWithNoVerdict(t *testing.T) {
	code, out, errOut := run(t, homeWithOnlyTheSwitch(t), "list", "--json")
	if code != ExitOK || errOut != "" {
		t.Fatalf("code %d stderr %q", code, errOut)
	}
	var doc listDoc
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Verdict != "ok" || doc.WorthALook != 0 || doc.Bad != 0 || len(doc.Apps) != 1 || doc.Apps[0].Verdict != "ok" {
		t.Fatalf("doc: %s", out)
	}
	ext := doc.Apps[0].Extensions
	if len(ext) != 1 || ext[0].Kind != "app-setting" || ext[0].Verdict != "not-judged" || len(ext[0].Reasons) != 0 ||
		len(ext[0].Findings) != 0 || ext[0].Outcome != "nothing-found" {
		t.Errorf("record: %s", out)
	}
}

// An app whose only record is the switch has nothing to judge: its header gives no verdict.
func TestListGivesNoAppVerdictForASwitchAlone(t *testing.T) {
	_, out, _ := run(t, homeWithOnlyTheSwitch(t), "list", "--lang", "en")
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "Claude Desktop") && strings.Contains(line, "✓") {
			t.Errorf("header %q", line)
		}
	}
}
