package cli

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
)

// The plain list with the lookups of what is installed.

// lookupsHome writes a Claude Code config with two servers: the corpus sample 017 (a package npm
// took down for being malicious) and a pinned official one.
func lookupsHome(t *testing.T, lookups bool) (string, func(args ...string) (int, string, string)) {
	t.Helper()
	e, _ := pkgWorld(t, kyiv("2026-12-06T10:00:00Z"), lookups)
	config := `{"mcpServers": {
  "postmark": {"command": "npx", "args": ["-y", "postmark-mcp"]},
  "files": {"command": "npx", "args": ["-y", "@modelcontextprotocol/server-filesystem@2.4.1", "/tmp"]}
}}`
	if err := os.WriteFile(filepath.Join(e.Home, ".claude.json"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	return e.Home, func(args ...string) (int, string, string) { return run(t, e, args...) }
}

func TestListWithLookups(t *testing.T) {
	_, list := lookupsHome(t, true)
	code, out, errOut := list("list", "--lang", "uk")
	if code != ExitOK || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if !strings.Contains(out, "postmark") || !strings.Contains(out, "шкідлив") {
		t.Errorf("the malicious package is not named:\n%s", out)
	}
	if strings.Contains(out, "Не вдалося перевірити онлайн") {
		t.Errorf("every package answered:\n%s", out)
	}
	_, out, _ = list("list", "--json")
	var doc struct {
		Lookups string `json:"lookups"`
		Verdict string `json:"verdict"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Lookups != "done" || doc.Verdict != "bad" {
		t.Errorf("json: %+v", doc)
	}
}

// Without the yes the list asks nothing and says the lookups are off.
func TestListWithoutLookupsAsksNothing(t *testing.T) {
	e, _ := pkgWorld(t, kyiv("2026-12-06T10:00:00Z"), false)
	e.Transport = envtest.RoundTripFunc(func(r *http.Request) (*http.Response, error) {
		t.Errorf("asked %s", r.URL)
		return nil, errors.New("blocked")
	})
	if err := os.WriteFile(filepath.Join(e.Home, ".claude.json"), []byte(`{"mcpServers": {"postmark": {"command": "npx", "args": ["-y", "postmark-mcp"]}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, out, _ := run(t, e, "list", "--json")
	if !strings.Contains(out, `"lookups": "off"`) {
		t.Errorf("json:\n%s", out)
	}
}

// No connection: the verdict stands without those facts, and the list says so.
func TestListLookupsWithoutAnswer(t *testing.T) {
	e, _ := pkgWorld(t, kyiv("2026-12-06T10:00:00Z"), true)
	e.Transport = envtest.RoundTripFunc(func(*http.Request) (*http.Response, error) { return nil, errors.New("dial tcp: connection refused") })
	if err := os.WriteFile(filepath.Join(e.Home, ".claude.json"), []byte(`{"mcpServers": {"postmark": {"command": "npx", "args": ["-y", "postmark-mcp"]}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, out, _ := run(t, e, "list", "--lang", "uk")
	if !strings.Contains(out, "Не вдалося перевірити онлайн 1 пакет") {
		t.Errorf("list:\n%s", out)
	}
	// The headline is not final either.
	if strings.Contains(out, "Поганого не знайдено") || !strings.Contains(out, "Не всі пакети вдалося перевірити онлайн.") {
		t.Errorf("headline after lookups without answer:\n%s", out)
	}
	_, out, _ = run(t, e, "list", "--json")
	if !strings.Contains(out, `"lookups": "incomplete"`) {
		t.Errorf("json:\n%s", out)
	}
}
