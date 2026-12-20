package inventory_test

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
)

// The real-shapes home covers hook discovery, Codex plugins and skills, and duplicate skill names.
func TestInventoryRealShapes(t *testing.T) {
	inv := inventory.Load(envtest.Home(t, "real-shapes"))
	type rec = model.Extension
	find := func(app model.ClientID, kind model.Kind, name string) []rec {
		var out []rec
		for _, a := range inv.Apps {
			if a.Spec.ID != app {
				continue
			}
			for _, ext := range a.Extensions {
				if ext.Kind == kind && ext.Name == name {
					out = append(out, ext)
				}
			}
		}
		return out
	}
	one := func(app model.ClientID, kind model.Kind, name string) rec {
		t.Helper()
		got := find(app, kind, name)
		if len(got) != 1 {
			t.Fatalf("%s: %d records named %q, want 1", app, len(got), name)
		}
		return got[0]
	}

	// `cmd /d /v:off /c 2>nul <program> ...`: the row is named after the program.
	hook := one("claude-code", model.KindHook, "notes-hook")
	if !strings.HasSuffix(hook.Program, "/.notes/agent-hooks/notes-hook.exe") {
		t.Errorf("program of the hook: %q", hook.Program)
	}
	for _, a := range inv.Apps {
		for _, ext := range a.Extensions {
			if strings.ContainsAny(ext.Name, "<>") {
				t.Errorf("%s: a redirection became a name: %q", a.Spec.ID, ext.Name)
			}
			// Programs under a dot-folder of the home folder are not "bad", in any app, and
			// the three apps agree.
			for _, f := range ext.Findings {
				if f.ID == checks.LaunchSuspiciousPath || f.ID == checks.LaunchHiddenPath {
					t.Errorf("%s/%s: %s for %s", a.Spec.ID, ext.Name, f.ID, f.Params[checks.ParamPath])
				}
				if f.Outcome == model.OutcomeBad {
					t.Errorf("%s/%s: bad on a clean machine: %s", a.Spec.ID, ext.Name, f.ID)
				}
			}
		}
	}

	// Hooks never reviewed in Codex wait for approval; the reviewed program is on.
	if got := one("codex", model.KindHook, "agent-hub").State; got != model.StateNotApproved {
		t.Errorf("agent-hub in Codex: %s, want not-approved", got.Code())
	}
	if got := one("codex", model.KindHook, "notes-codex").State; got != model.StateEnabled {
		t.Errorf("notes-codex in Codex: %s, want enabled", got.Code())
	}
	if got := one("claude-code", model.KindHook, "agent-hub").State; got != model.StateEnabled {
		t.Errorf("agent-hub in Claude Code: %s, want enabled", got.Code())
	}

	// Discover Codex account plugins, shipped skills and the notify program.
	plugin := one("codex", model.KindPlugin, "calendar-kit")
	if plugin.Synced == nil || plugin.State != model.StateEnabled {
		t.Errorf("calendar-kit: synced %v, state %s", plugin.Synced, plugin.State.Code())
	}
	if part := one("codex", model.KindSkill, "agenda"); part.Parent != plugin.ID {
		t.Errorf("agenda is a part of %q", part.Parent)
	}
	if local := one("codex", model.KindPlugin, "review-kit"); local.Synced != nil {
		t.Error("review-kit is installed on this computer, not synced")
	}
	one("codex", model.KindSkill, "planner")
	notify := one("codex", model.KindHook, "deck-notify")
	if len(notify.Events) != 1 || notify.Events[0].Name != "Notify" || notify.State != model.StateEnabled {
		t.Errorf("notify: %+v, state %s", notify.Events, notify.State.Code())
	}

	// Two folders of Antigravity hold a skill of one name: two rows, each names the other.
	copies := find("antigravity", model.KindSkill, "summarize")
	if len(copies) != 2 {
		t.Fatalf("summarize in Antigravity: %d rows, want 2", len(copies))
	}
	if got := copies[0].Copies; len(got) != 1 || got[0] != "~/.gemini/antigravity/skills" {
		t.Errorf("first copy points at %q", got)
	}
	if got := copies[1].Copies; len(got) != 1 || got[0] != "~/.gemini/config/skills" {
		t.Errorf("second copy points at %q", got)
	}
	for _, a := range inv.Apps {
		for _, ext := range a.Extensions {
			if ext.Name != "summarize" && len(ext.Copies) > 0 {
				t.Errorf("%s/%s: copies %q", a.Spec.ID, ext.Name, ext.Copies)
			}
		}
	}
}

// A parallel scan produces the same result as a single worker, run after run. Each
// skill folder is read once per scan, even if multiple apps load it.
func TestScanIsTheSameInParallel(t *testing.T) {
	render := func(inv inventory.Inventory) string {
		var b strings.Builder
		for _, a := range inv.Apps {
			for _, ext := range a.Extensions {
				b.WriteString(ext.ID)
				for _, f := range ext.Findings {
					b.WriteString(" " + f.ID + "=" + f.Evidence)
				}
				b.WriteString("\n")
			}
		}
		return b.String()
	}
	for _, set := range []string{"real-shapes", "agents-skills", "claude-code-synced", "codex-plugins"} {
		first := render(inventory.Load(envtest.Home(t, set)))
		for range 5 {
			if again := render(inventory.Load(envtest.Home(t, set))); again != first {
				t.Fatalf("%s: two scans differ", set)
			}
		}
	}
	shared := 0
	for _, set := range []string{"agents-skills", "skills-basic", "readonly-apps", "real-shapes"} {
		inv := inventory.Load(envtest.Home(t, set))
		bundles := map[string]*model.Bundle{}
		for _, a := range inv.Apps {
			for _, ext := range a.Extensions {
				if ext.Kind != model.KindSkill || ext.Bundle == nil {
					continue
				}
				if b, ok := bundles[ext.File]; ok {
					shared++
					if b != ext.Bundle {
						t.Errorf("%s: %s was read twice", set, ext.File)
					}
				}
				bundles[ext.File] = ext.Bundle
			}
		}
	}
	if shared == 0 {
		t.Error("the fixture has no folder two apps load: the test checks nothing")
	}
}
