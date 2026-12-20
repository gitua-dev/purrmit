package tui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

func writeFiles(t *testing.T, e *env.Env, files map[string]string) {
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

// checkedHome is a home where a skill was checked with purrmit and then copied in by other means
// after the first launch, and a server appeared that nobody checked.
func checkedHome(t *testing.T) *env.Env {
	t.Helper()
	e := envtest.Home(t, "empty")
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	e.Now = func() time.Time { return now }
	writeFiles(t, e, map[string]string{".claude.json": `{"mcpServers": {}}`, ".claude/settings.json": `{}`})
	verdict.Open(e).Judge(inventory.Load(e).Apps)

	writeFiles(t, e, map[string]string{
		".claude/skills/pdf/SKILL.md": "---\nname: pdf\ndescription: Fills PDF forms.\n---\nFill the form.\n",
		".claude.json":                `{"mcpServers": {"other": {"command": "npx", "args": ["-y", "other-server@1.0.0"]}}}`,
	})
	for _, app := range inventory.Load(e).Apps {
		for i := range app.Extensions {
			ext := &app.Extensions[i]
			if ext.Name != "pdf" {
				continue
			}
			// What `purrmit check ~/work/pdf` remembers of the same files (check.Remember).
			if err := store.RememberCheck(e, store.CheckedItem{
				At: now.Add(-time.Hour), Source: store.CheckedDigest("local:/work/pdf"), Kind: ext.Kind.Code(),
				Fingerprint: verdict.Fingerprint(e, ext), Verdict: model.VerdictOK.Code(),
			}); err != nil {
				t.Fatal(err)
			}
		}
	}
	return e
}

// Home shows the thing once in "Нове, перевірене" with no question; its
// card says when it was checked; once the card was opened, home no longer lists it.
func TestCheckedBeforeInstall(t *testing.T) {
	e := checkedHome(t)
	tmpHome = e.Home
	defer func() { tmpHome = "" }()
	in := secondLaunch(inputFor(e))
	in.Settings.Lookups = store.LookupsNo
	m := start(t, in, 100, 30)
	home := plain(m)
	for _, want := range []string{"НОВЕ, ПЕРЕВІРЕНЕ", "pdf: нове", "Перевірено перед встановленням сьогодні.", "other: з'явився сьогодні"} {
		if !strings.Contains(home, want) {
			t.Fatalf("home lacks %q:\n%s", want, home)
		}
	}
	t.Run("home", func(t *testing.T) { goldenFrame(t, home) })

	toLine("pdf: нове")(t, m)
	press(m, "enter")
	if !strings.HasPrefix(m.Screen(), "card:") {
		t.Fatalf("Enter did not open the card: %s\n%s", m.Screen(), plain(m))
	}
	card := plain(m)
	if !strings.Contains(card, "Перевірено перед встановленням сьогодні.") || strings.Contains(card, "Знаю, це моє") {
		t.Fatalf("card: want the line and no question:\n%s", card)
	}
	t.Run("card", func(t *testing.T) { goldenFrame(t, card) })

	press(m, "esc")
	if after := plain(m); strings.Contains(after, "НОВЕ, ПЕРЕВІРЕНЕ") || !strings.Contains(after, "other: з'явився сьогодні") {
		t.Fatalf("after the card, home still lists it:\n%s", after)
	}
}

// The card is seen however it opens: from the app's list, the same thing leaves
// "Нове, перевірене" too, and comes back under "У порядку".
func TestCheckedSeenFromAnyCard(t *testing.T) {
	e := checkedHome(t)
	tmpHome = e.Home
	defer func() { tmpHome = "" }()
	in := secondLaunch(inputFor(e))
	in.Settings.Lookups = store.LookupsNo
	m := start(t, in, 100, 30)
	if err := m.Open(tui.ScreenCard, "Claude Code/pdf"); err != nil {
		t.Fatal(err)
	}
	press(m, "esc")
	if home := plain(m); strings.Contains(home, "НОВЕ, ПЕРЕВІРЕНЕ") || !strings.Contains(home, "У ПОРЯДКУ") {
		t.Fatalf("after the card opened from elsewhere:\n%s", home)
	}
}
