package cli

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/sanitize"
	"github.com/gitua-dev/purrmit/internal/store"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// run drives one invocation and checks that nothing it printed carries a fixture secret.
func run(t *testing.T, e *env.Env, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = Run(args, e, &out, &errOut)
	envtest.AssertNoSecrets(t, "stdout of "+strings.Join(args, " "), out.String())
	envtest.AssertNoSecrets(t, "stderr of "+strings.Join(args, " "), errOut.String())
	return code, out.String(), errOut.String()
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run the test with -update to create it)", err)
	}
	if got != string(want) {
		t.Errorf("%s differs from the golden file.\n--- got\n%s\n--- want\n%s", name, got, want)
	}
}

func TestVersionAndHelp(t *testing.T) {
	e := envtest.Home(t, "empty")
	if code, out, _ := run(t, e, "--version"); code != ExitOK || out != "purrmit dev\n" {
		t.Errorf("--version: %d %q", code, out)
	}
	code, out, _ := run(t, e, "--help", "--lang", "uk")
	if code != ExitOK || !strings.Contains(out, "purrmit list [--json]") {
		t.Errorf("--help: %d %q", code, out)
	}
	if _, en, _ := run(t, e, "--help"); en == out || !strings.Contains(en, "permissions for AI extensions") {
		t.Errorf("--help must follow the language: %q", en)
	}
}

func TestBadArguments(t *testing.T) {
	e := envtest.Home(t, "empty")
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"nope"}, "purrmit: unknown command \"nope\". Try purrmit --help.\n"},
		{[]string{"--nope"}, "purrmit: unknown flag \"--nope\". Try purrmit --help.\n"},
		{[]string{"--lang", "uk", "list", "--bogus"}, "purrmit: невідомий прапорець «--bogus». Спробуй purrmit --help.\n"},
		{[]string{"list", "--lang", "fr"}, "purrmit: the language must be uk or en, not \"fr\".\n"},
		{[]string{"list", "--lang"}, "purrmit: the language must be uk or en, not \"\".\n"},
		{[]string{"--lang=uk", "wat\x1b[31m"}, "purrmit: невідома команда «wat». Спробуй purrmit --help.\n"},
		// A flag the command does not take is said.
		{[]string{"list", "--demo"}, "purrmit: list does not accept --demo. Try purrmit --help.\n"},
		{[]string{"doctor", "--demo"}, "purrmit: doctor does not accept --demo. Try purrmit --help.\n"},
		{[]string{"doctor", "--json"}, "purrmit: doctor does not accept --json. Try purrmit --help.\n"},
		{[]string{"nosuch", "--demo"}, "purrmit: unknown command \"nosuch\". Try purrmit --help.\n"},
		// `--demo --json` in a terminal once dropped --json in silence.
		{[]string{"--demo", "--json"}, "purrmit: --json is incompatible with --demo. Try purrmit --help.\n"},
		{[]string{"--json", "--demo", "--lang", "uk"}, "purrmit: --json несумісний із --demo. Спробуй purrmit --help.\n"},
		// An error found before --lang was read once came in the other language.
		{[]string{"list", "--bogus", "--lang", "uk"}, "purrmit: невідомий прапорець «--bogus». Спробуй purrmit --help.\n"},
		{[]string{"wat", "--lang=uk"}, "purrmit: невідома команда «wat». Спробуй purrmit --help.\n"},
		{[]string{"--nope", "--lang", "fr"}, "purrmit: the language must be uk or en, not \"fr\".\n"},
	}
	for _, tt := range tests {
		code, out, errOut := run(t, e, tt.args...)
		if code != ExitError || out != "" || errOut != tt.want {
			t.Errorf("%q: code %d, stdout %q, stderr %q; want stderr %q", tt.args, code, out, errOut, tt.want)
		}
	}
}

func TestListGolden(t *testing.T) {
	for _, set := range []string{
		"empty", "claude-code-basic", "claude-code-empty", "claude-code-broken", "claude-code-secrets",
		// One list per app, and the plugin rows.
		"claude-code-plugin", "claude-desktop-basic", "vscode-basic", "codex-basic", "readonly-apps",
	} {
		e := envtest.Home(t, set)
		for _, lang := range []string{"uk", "en"} {
			code, out, errOut := run(t, e, "list", "--lang", lang)
			if code != ExitOK || errOut != "" {
				t.Errorf("%s %s: code %d, stderr %q", set, lang, code, errOut)
			}
			// File paths are under a random temporary home; show them the way a user's would look.
			out = strings.ReplaceAll(out, e.Home, "/home/oleh")
			golden(t, fmt.Sprintf("list_%s.%s.golden", set, lang), out)
			if clean := sanitize.Block(out); strings.TrimRight(clean, "\n") != strings.TrimRight(collapse(out), "\n") {
				t.Errorf("%s %s: output carries characters the sanitizer would remove", set, lang)
			}
		}
		code, out, errOut := run(t, e, "list", "--json")
		if code != ExitOK || errOut != "" {
			t.Errorf("%s json: code %d, stderr %q", set, code, errOut)
		}
		var doc struct {
			Schema int `json:"schema"`
		}
		if err := json.Unmarshal([]byte(out), &doc); err != nil || doc.Schema != 1 {
			t.Errorf("%s json: schema %d, %v", set, doc.Schema, err)
		}
		if strings.Contains(out, e.Home) {
			t.Errorf("%s json: paths must be shown from ~, found the home directory", set)
		}
		golden(t, fmt.Sprintf("list_%s.json.golden", set), out)
	}
}

// collapse mirrors what sanitize.Block does to white space, so the comparison in TestListGolden
// only catches control and hidden characters.
func collapse(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.Join(strings.Fields(l), " ")
	}
	return strings.Join(lines, "\n")
}

// Plain `purrmit` prints the list (until the TUI lands, and always without a terminal).
func TestNoCommandPrintsTheList(t *testing.T) {
	e := envtest.Home(t, "claude-code-basic")
	_, list, _ := run(t, e, "list")
	code, bare, _ := run(t, e)
	if code != ExitOK || bare != list {
		t.Errorf("bare invocation differs from list:\n%s", bare)
	}
}

func TestLanguageSources(t *testing.T) {
	e := envtest.Home(t, "claude-code-empty", envtest.Var("LANG", "uk_UA.UTF-8"))
	if _, out, _ := run(t, e, "list"); !strings.Contains(out, "немає розширень") {
		t.Errorf("locale must select Ukrainian: %q", out)
	}
	if err := store.SaveSettings(e, store.Settings{Language: store.LanguageEN}); err != nil {
		t.Fatal(err)
	}
	if _, out, _ := run(t, e, "list"); !strings.Contains(out, "has no extensions") {
		t.Errorf("the saved setting must win over the locale: %q", out)
	}
	if _, out, _ := run(t, e, "list", "--lang=uk"); !strings.Contains(out, "немає розширень") {
		t.Errorf("--lang must win over the setting: %q", out)
	}
}

func TestListDoesNotCreateState(t *testing.T) {
	e := envtest.Home(t, "claude-code-basic")
	before := snapshot(t, e.Home)
	run(t, e, "list")
	run(t, e, "list", "--json")
	if after := snapshot(t, e.Home); after != before {
		t.Errorf("list changed the home directory:\nbefore %s\nafter  %s", before, after)
	}
}

func snapshot(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		fmt.Fprintf(&b, "%s %d %s\n", path, info.Size(), info.ModTime().Format(time.RFC3339Nano))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestRelocatedConfigDir(t *testing.T) {
	e := envtest.Home(t, "empty", envtest.Var("CLAUDE_CONFIG_DIR", "{home}/elsewhere"))
	dir := filepath.Join(e.Home, "elsewhere")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	body := `{"mcpServers": {"moved": {"command": "npx"}}}`
	if err := os.WriteFile(filepath.Join(dir, ".claude.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	// A file at the default place must be ignored once the variable is set.
	if err := os.WriteFile(filepath.Join(e.Home, ".claude.json"), []byte(`{"mcpServers": {"stale": {"command": "x"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, out, _ := run(t, e, "list")
	if !strings.Contains(out, "moved") || strings.Contains(out, "stale") {
		t.Errorf("CLAUDE_CONFIG_DIR not honoured:\n%s", out)
	}
}

func TestTwoHundredServers(t *testing.T) {
	e := envtest.Home(t, "empty")
	var b strings.Builder
	b.WriteString(`{"mcpServers": {`)
	for i := range 200 {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `"server-%03d": {"command": "npx", "args": ["-y", "pkg-%d", "--api-key", "%s-%d"], "env": {"API_TOKEN": "%s-%d"}}`, i, i, envtest.SecretMarker, i, envtest.SecretMarker, i)
	}
	b.WriteString(`}}`)
	if err := os.WriteFile(filepath.Join(e.Home, ".claude.json"), []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	code, out, _ := run(t, e, "list", "--lang", "uk")
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("list of 200 took %v, the budget for a first screen is 1 s", elapsed)
	}
	if code != ExitOK || !strings.HasPrefix(out, "purrmit · 200 розширень · 1 застосунок\n") {
		t.Errorf("header: %q", strings.SplitN(out, "\n", 2)[0])
	}
	// Every server is a row with its reason, and a thing of the verdict block above the apps.
	if got := strings.Count(out, "MCP-сервер   ключ записано відкритим текстом"); got != 200 {
		t.Errorf("rows with the reason = %d, want 200", got)
	}
	if !strings.Contains(out, "\n▲ Поганого не знайдено. Є 200 речей, на які варто глянути.\n") {
		t.Errorf("verdict line: %q", strings.SplitN(out, "\n", 4)[2])
	}
}

// A hook program with 26 events
// is one row, however its arguments differ from event to event. That it runs on every action is
// a note: the list stays calm, and the JSON carries the finding with the outcome "note" and
// counts nothing worth a look. The shape is the one of a real settings file
// (tests/fixtures/real/windows).
func TestHookProgramWithManyEventsIsOneRow(t *testing.T) {
	e := envtest.Home(t, "claude-code-empty")
	var b strings.Builder
	b.WriteString(`{"hooks": {`)
	for i := range 26 {
		if i > 0 {
			b.WriteString(",")
		}
		event := fmt.Sprintf("Event%02d", i)
		switch i {
		case 0:
			event = "PreToolUse"
		case 1:
			event = "SessionStart"
		}
		fmt.Fprintf(&b, `%q: [{"matcher": "*", "hooks": [{"type": "command", "command": "cmd /d /s /c \"\"%%APPDATA%%/hub/bin/1.0.23/agent-hub.cmd\" run --event \"%s\"\"", "timeout": 30}]}`, event, event)
		if i == 1 {
			b.WriteString(`, {"hooks": [{"type": "command", "command": "git pull"}]}`)
		}
		b.WriteString("]")
	}
	b.WriteString(`}}`)
	if err := os.MkdirAll(filepath.Join(e.Home, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.Home, ".claude", "settings.json"), []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	_, out, _ := run(t, e, "list", "--lang", "uk")
	for _, piece := range []string{
		"purrmit · 2 розширення · 1 застосунок\n",
		"\n✓ Усе спокійно. Поганого не знайдено, нового з минулого разу немає.\n",
		"\nClaude Code · 2 розширення · ✓ у порядку\n",
		"\n    agent-hub   хук   26 подій: перед кожною дією агента, початок сесії та ще 24\n",
		"\n    git pull    хук   1 подія: початок сесії\n",
	} {
		if !strings.Contains(out, piece) {
			t.Errorf("no %q in\n%s", piece, out)
		}
	}
	// The plain list names only what is not fine: a note is not in it.
	if strings.Contains(out, "Запускається на кожну дію агента") || strings.Contains(out, "▲") {
		t.Errorf("the note reached the plain list:\n%s", out)
	}
	_, raw, _ := run(t, e, "list", "--json")
	if got := strings.Count(raw, `"event": "`); got != 27 {
		t.Errorf("the JSON names %d events, want 26 of one hook and 1 of the other", got)
	}
	var doc listDoc
	if err := json.Unmarshal([]byte(raw), &doc); err != nil || len(doc.Apps) != 1 {
		t.Fatalf("JSON: %v\n%s", err, raw)
	}
	if doc.Verdict != "ok" || doc.WorthALook != 0 || doc.Bad != 0 {
		t.Errorf("verdict %q, worth a look %d, bad %d: want ok, 0, 0", doc.Verdict, doc.WorthALook, doc.Bad)
	}
	var hub *listExt
	for i := range doc.Apps[0].Extensions {
		if doc.Apps[0].Extensions[i].Name == "agent-hub" {
			hub = &doc.Apps[0].Extensions[i]
		}
	}
	if hub == nil {
		t.Fatalf("no agent-hub in the JSON:\n%s", raw)
	}
	want := []listFinding{{ID: "runs-on-every-action", Outcome: "note"}}
	if hub.Verdict != "ok" || hub.Outcome != "nothing-found" || len(hub.Reasons) != 0 || fmt.Sprint(hub.Findings) != fmt.Sprint(want) {
		t.Errorf("agent-hub: verdict %q, outcome %q, reasons %+v, findings %+v", hub.Verdict, hub.Outcome, hub.Reasons, hub.Findings)
	}
}

// `purrmit --json` in a terminal is the list as JSON, not the interface with the flag dropped
// (the flag is not dropped).
func TestJSONWithoutCommandInATerminal(t *testing.T) {
	e := envtest.Home(t, "claude-code-basic")
	_, want, _ := run(t, e, "list", "--json")
	e.Interactive = true
	code, got, errOut := run(t, e, "--json")
	if code != ExitOK || got != want || errOut != "" {
		t.Errorf("purrmit --json in a terminal: code %d, stderr %q, same as list --json: %v", code, errOut, got == want)
	}
}

// `--demo --json` is refused in a terminal too: neither the demo with --json dropped nor the
// real list.
func TestDemoWithJSONInATerminal(t *testing.T) {
	e := envtest.Home(t, "claude-code-basic")
	e.Interactive = true
	code, out, errOut := run(t, e, "--demo", "--json")
	if code != ExitError || out != "" || errOut != "purrmit: --json is incompatible with --demo. Try purrmit --help.\n" {
		t.Errorf("--demo --json in a terminal: code %d, stdout %q, stderr %q", code, out, errOut)
	}
}
