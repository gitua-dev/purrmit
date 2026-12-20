package tui_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
)

// The card of a plugin's hooks module says it is code inside the app with the
// user's rights, and its access lines are wide for that reason.
func TestHookModuleCard(t *testing.T) {
	e := envtest.Home(t, "empty")
	e.Now = func() time.Time { return time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC) }
	root := filepath.ToSlash(e.Home)
	writeFiles(t, e, map[string]string{
		".claude/plugins/installed_plugins.json": `{"version": 2, "plugins": {"privacy@m": [{"scope": "user", "installPath": "` + root + `/p/privacy"}]}}`,
		"p/privacy/.claude-plugin/plugin.json":   `{"name": "privacy", "version": "0.1.0"}`,
		"p/privacy/hooks/hooks.json":             `{"description": "x", "modules": ["./register.ts"]}`,
		"p/privacy/hooks/register.ts":            "export function register(on) {}\n",
		".claude/settings.json":                  `{"enabledPlugins": {"privacy@m": true}}`,
	})
	tmpHome = e.Home
	defer func() { tmpHome = "" }()
	in := inputFor(e)
	in.Settings.Lookups = store.LookupsNo
	in.FirstRun = false
	m := start(t, in, 100, 40)
	open(tui.ScreenCard, "Claude Code/register.ts")(t, m)
	card := plain(m)
	for _, want := range []string{"Код, який Claude Code завантажує у свій процес", "Може читати й змінювати будь-які твої файли.", "код у застосунку з твоїми правами"} {
		if !strings.Contains(card, want) {
			t.Fatalf("card lacks %q:\n%s", want, card)
		}
	}
	goldenFrame(t, card)
}
