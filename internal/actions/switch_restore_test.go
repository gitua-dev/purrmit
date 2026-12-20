package actions_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/gitua-dev/purrmit/internal/actions"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/writer"
)

// Turning the plugin back on removes the override from the local file. Pinning "true"
// there would override a later "false" in the team's settings.
func TestPluginTurnedOnIsNotPinned(t *testing.T) {
	e := envtest.Home(t, "claude-code-plugin")
	team := filepath.Join(e.Home, "work", "app", ".claude", "settings.json")
	local := filepath.Join(e.Home, "work", "app", ".claude", "settings.local.json")
	off := do(t, e, plugin(t, e, "formatter"), actions.Off)
	if on := do(t, e, plugin(t, e, "formatter"), actions.On); on.ID != "" {
		t.Fatalf("a row of its own: %+v", on)
	}
	if got := plugin(t, e, "formatter").State; got != model.StateEnabled {
		t.Fatalf("formatter after on: %v", got)
	}
	if !sameTree(parse(t, readFile(t, local)), parse(t, `{}`)) {
		t.Fatalf("local settings after on:\n%s", readFile(t, local))
	}
	for _, r := range history(t, e) {
		if r.ID == off.ID && r.State != store.StateUndone {
			t.Fatalf("the turn-off is %q", r.State)
		}
	}
	if err := os.WriteFile(team, []byte("{\"enabledPlugins\": {\"formatter@acme-tools\": false}}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := plugin(t, e, "formatter").State; got != model.StateDisabled {
		t.Fatalf("the team's false does not win: %v", got)
	}
}

// Turning a Codex server off and on restores its exact table. Doing the same for a skill
// adds no second rule.
func TestCodexTurnedOnLeavesNoTrace(t *testing.T) {
	for _, tc := range []struct{ set, name string }{{"codex-basic", "context7"}, {"codex-skills-config", "folder-only"}} {
		t.Run(tc.name, func(t *testing.T) {
			e := envtest.Home(t, tc.set)
			path := codexUserConfig(e)
			orig := readFile(t, path)
			do(t, e, codexRecord(t, e, tc.name, model.ScopeUser), actions.Off)
			if readFile(t, path) == orig {
				t.Fatal("turning off wrote nothing")
			}
			if on := do(t, e, codexRecord(t, e, tc.name, model.ScopeUser), actions.On); on.ID != "" {
				t.Fatalf("a row of its own: %+v", on)
			}
			if got := readFile(t, path); got != orig {
				t.Fatalf("on after off left:\n%s", got)
			}
		})
	}
}

// More than one file can decide a change. When one of
// them changes between Prepare and Apply, nothing is written.
func TestChangedDecidingFileStopsTheWrite(t *testing.T) {
	t.Run("project server", func(t *testing.T) {
		e, _, _ := setup(t, claudeJSON)
		mcp := projectFile(t, e, ".mcp.json", mcpJSON)
		local := filepath.Join(e.Home, "work", "app", ".claude", "settings.local.json")
		c, err := actions.Prepare(e, find(t, e, "team-db", model.ScopeProject), actions.Off)
		if err != nil {
			t.Fatal(err)
		}
		// The team replaced the server under the same name meanwhile.
		if err := os.WriteFile(mcp, []byte(`{"mcpServers": {"team-db": {"command": "other-mcp"}}}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := c.Apply(e); !errors.Is(err, writer.ErrChanged) {
			t.Fatalf("apply after .mcp.json changed: %v", err)
		}
		if _, err := os.Stat(local); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("local settings written: %v", err)
		}
		if len(history(t, e)) != 0 {
			t.Fatal("a row was left")
		}
	})
	t.Run("plugin chain", func(t *testing.T) {
		e := envtest.Home(t, "claude-code-plugin")
		user := filepath.Join(e.Home, ".claude", "settings.json")
		local := filepath.Join(e.Home, "work", "app", ".claude", "settings.local.json")
		c, err := actions.Prepare(e, plugin(t, e, "formatter"), actions.Off)
		if err != nil {
			t.Fatal(err)
		}
		// Another file of the chain changed meanwhile.
		if err := os.WriteFile(user, []byte(`{"enabledPlugins": {"formatter@acme-tools": true}}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := c.Apply(e); !errors.Is(err, writer.ErrChanged) {
			t.Fatalf("apply after the chain changed: %v", err)
		}
		if _, err := os.Stat(local); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("local settings written: %v", err)
		}
	})
}
