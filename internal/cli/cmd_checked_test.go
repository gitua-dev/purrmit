package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
)

func writeHome(t *testing.T, e *env.Env, files map[string]string) {
	t.Helper()
	for rel, data := range files {
		p := filepath.Join(e.Home, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// A thing checked before install is not new, end to end: a skill folder and a PyPI package checked with `purrmit check`, then installed
// by other means (the files copied, the server written into the settings by hand). The list of
// the next launch names both once as checked before install: the skill as new with no question,
// the server with its own finding, something like a key in its line (a check is not an answer). After
// a launch that remembers them, nothing is said.
func TestCheckedThenInstalled(t *testing.T) {
	start := kyiv("2026-12-06T10:00:00Z")
	e, _ := pkgWorld(t, start, false)
	now := start
	e.Now = func() time.Time { return now }
	pdf := map[string]string{
		"SKILL.md":        "---\nname: pdf\ndescription: Fills PDF forms.\n---\nRun scripts/fill.py.\n",
		"scripts/fill.py": "print(1)\n",
	}
	work := map[string]string{".claude.json": `{"mcpServers": {}}`, ".claude/settings.json": `{}`}
	for rel, data := range pdf {
		work["work/pdf/"+rel] = data
	}
	writeHome(t, e, work)

	// The first launch of the interface: what is there is the baseline.
	if _, s, _ := scan(e, true, false, nil, nil); s == nil {
		t.Fatal("no session")
	}

	now = start.Add(time.Hour)
	for _, link := range []string{"~/work/pdf", "pypi.org/project/mcp-server-fetch"} {
		if code, _, errOut := run(t, e, "check", link, "--lang", "uk"); code != ExitOK || errOut != "" {
			t.Fatalf("check %s: code %d, stderr %q", link, code, errOut)
		}
	}

	// Installed by other means: the agent copies the folder and writes the server.
	now = start.Add(2 * time.Hour)
	installed := map[string]string{
		".claude.json": `{"mcpServers": {"fetch": {"command": "uvx", "args": ["mcp-server-fetch", "--api-key", "` + envtest.SecretMarker + `-fetch"]}, "other": {"command": "npx", "args": ["-y", "other-server@1.0.0"]}}}`,
	}
	for rel, data := range pdf {
		installed[".claude/skills/pdf/"+rel] = data
	}
	writeHome(t, e, installed)

	code, out, errOut := run(t, e, "list", "--lang", "uk")
	if code == ExitError || errOut != "" {
		t.Fatalf("list: code %d, stderr %q", code, errOut)
	}
	for _, want := range []string{"pdf: нове", "fetch: у налаштуваннях є щось схоже на ключ", "Перевірено перед встановленням сьогодні.", "other: з'явився сьогодні"} {
		if !strings.Contains(out, want) {
			t.Errorf("list lacks %q:\n%s", want, out)
		}
	}
	if n := strings.Count(out, "Перевірено перед встановленням"); n != 2 {
		t.Errorf("list says it %d times, want 2:\n%s", n, out)
	}

	_, out, _ = run(t, e, "list", "--json")
	var doc struct {
		Apps []struct {
			Extensions []struct {
				Name    string `json:"name"`
				Verdict string `json:"verdict"`
				Checked string `json:"checked_before_install"`
				Reasons []struct {
					ID string `json:"id"`
				} `json:"reasons"`
			} `json:"extensions"`
		} `json:"apps"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, app := range doc.Apps {
		for _, x := range app.Extensions {
			got[x.Name] = x.Verdict + "|" + x.Checked
		}
	}
	checkedAt := start.Add(time.Hour).UTC().Format(time.RFC3339)
	for name, want := range map[string]string{"pdf": "ok|" + checkedAt, "fetch": "worth-a-look|" + checkedAt, "other": "worth-a-look|"} {
		if got[name] != want {
			t.Errorf("json %s = %q, want %q", name, got[name], want)
		}
	}

	// A launch of the interface remembers them; the next one says nothing.
	scan(e, true, false, nil, nil)
	now = start.Add(3 * time.Hour)
	_, out, _ = run(t, e, "list", "--lang", "uk")
	if strings.Contains(out, "Перевірено перед встановленням") || strings.Contains(out, "pdf: нове") {
		t.Errorf("the next launch must be silent:\n%s", out)
	}
}
