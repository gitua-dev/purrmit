package clients

import (
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
)

// TestShippedRootsAreMarked: the skills Codex keeps in
// skills/.system and the builtin skills of Antigravity are the apps' own; every other skill of
// the same apps is not.
func TestShippedRootsAreMarked(t *testing.T) {
	for _, tc := range []struct {
		home, app string
		shipped   map[string]bool
	}{
		{"codex-plugins", "codex", map[string]bool{"skill-creator": true, "skill-installer": true, "my-skill": false}},
		{"antigravity-builtin", "antigravity", map[string]bool{"code-review": true, "env-setup": true, "browser-check": true}},
		{"real-shapes", "antigravity", nil},
	} {
		e := envtest.Home(t, tc.home)
		app := discoverApp(t, e, model.ClientID(tc.app))
		seen := 0
		for _, ext := range app.Extensions {
			want, listed := tc.shipped[ext.Name]
			if ext.Kind != model.KindSkill || ext.Scope != model.ScopeUser {
				if ext.Shipped {
					t.Errorf("%s: %s %q marked shipped", tc.home, ext.Kind.Code(), ext.Name)
				}
				continue
			}
			if listed {
				seen++
			}
			if ext.Shipped != want {
				t.Errorf("%s: skill %q shipped=%v, want %v (%s)", tc.home, ext.Name, ext.Shipped, want, ext.File)
			}
		}
		if seen != len(tc.shipped) {
			t.Errorf("%s: %d of %d skills listed", tc.home, seen, len(tc.shipped))
		}
	}
}
