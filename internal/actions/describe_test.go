package actions_test

import (
	"slices"
	"testing"

	"github.com/gitua-dev/purrmit/internal/actions"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
)

// The confirmation describes the change, whether the team sees
// it, whether a narrowing widens.
func TestChangeDescribesItself(t *testing.T) {
	e, _, _ := setup(t, claudeJSON)
	projectFile(t, e, ".mcp.json", mcpJSON)
	projectFile(t, e, ".claude/settings.json", `{"hooks": {"Stop": [{"hooks": [{"type": "command", "command": "team-hook --stop"}]}]}}`)

	// A .mcp.json server is turned off in the user's own settings.local.json: not the team's.
	c, err := actions.Prepare(e, find(t, e, "team-db", model.ScopeProject), actions.Off)
	if err != nil {
		t.Fatal(err)
	}
	if c.How() != store.HowRule || c.Team() {
		t.Errorf(".mcp.json server: how %q, team %v", c.How(), c.Team())
	}
	// A hook of the project's settings.json is taken out of the team's file.
	var hook *model.Extension
	for _, app := range inventory.Load(e).Apps {
		for i := range app.Extensions {
			if x := &app.Extensions[i]; app.Spec.ID == "claude-code" && x.Kind == model.KindHook && x.Scope == model.ScopeProject {
				hook = x
			}
		}
	}
	if hook == nil {
		t.Fatal("no project hook found")
	}
	c, err = actions.Prepare(e, hook, actions.Off)
	if err != nil {
		t.Fatal(err)
	}
	if c.How() != store.HowTakeOut || !c.Team() {
		t.Errorf("project hook: how %q, team %v", c.How(), c.Team())
	}
	// A server of the user's ~/.claude.json is the user's own.
	c, err = actions.Prepare(e, mustFind(t, e, "notes"), actions.Off)
	if err != nil {
		t.Fatal(err)
	}
	if c.Team() {
		t.Error("a server of ~/.claude.json is not the team's")
	}
}

// A narrowing is wider when the new folder is outside all current folders.
func TestNarrowWider(t *testing.T) {
	e, _, _ := narrowHome(t)
	for _, tc := range []struct {
		server, folder string
		wider          bool
	}{
		{"fs", "~/Notes", false},        // inside HOME/
		{"git-short", "~/src/a", false}, // one of the two
		{"git-short", "~/Notes", true},  // outside both
		{"git-sep", "~/src", true},      // the parent of the one it has
	} {
		c, err := actions.PrepareNarrow(e, mustFind(t, e, tc.server), tc.folder)
		if err != nil {
			t.Fatalf("%s to %s: %v", tc.server, tc.folder, err)
		}
		if c.Wider() != tc.wider {
			t.Errorf("%s to %s: wider %v, want %v", tc.server, tc.folder, c.Wider(), tc.wider)
		}
	}
}

// The limits a card says follow from the record alone.
func TestLimits(t *testing.T) {
	for _, tc := range []struct {
		name string
		ext  model.Extension
		want []actions.Limit
	}{
		{"team server", model.Extension{Client: "claude-code", Kind: model.KindLocalServer, Scope: model.ScopeProject}, []actions.Limit{actions.LimitTeamServer}},
		{"shared skill", model.Extension{Client: "claude-code", Kind: model.KindSkill, Scope: model.ScopeUser, AlsoIn: []model.ClientID{"codex"}}, []actions.Limit{actions.LimitSharedFolder}},
		{"shared codex skill", model.Extension{Client: "codex", Kind: model.KindSkill, Scope: model.ScopeUser, AlsoIn: []model.ClientID{"claude-code"}}, []actions.Limit{actions.LimitSharedFolderRemove}},
		{"synced", model.Extension{Client: "claude-code", Kind: model.KindPlugin, Scope: model.ScopeUser, Synced: &model.SyncedInfo{}}, []actions.Limit{actions.LimitSynced}},
		{"plugin", model.Extension{Client: "claude-code", Kind: model.KindPlugin, Scope: model.ScopeUser}, []actions.Limit{actions.LimitPluginRemove}},
		{"codex plugin", model.Extension{Client: "codex", Kind: model.KindPlugin, Scope: model.ScopeUser}, []actions.Limit{actions.LimitPluginRemoveCodex}},
		{"codex hook in review", model.Extension{Client: "codex", Kind: model.KindHook, Scope: model.ScopeUser, State: model.StateNotApproved}, []actions.Limit{actions.LimitReview}},
		{"user server", model.Extension{Client: "claude-code", Kind: model.KindLocalServer, Scope: model.ScopeUser}, nil},
		{"managed", model.Extension{Client: "claude-code", Kind: model.KindPlugin, Scope: model.ScopeManaged}, nil},
		{"part of a plugin", model.Extension{Client: "claude-code", Kind: model.KindSkill, Parent: "p", AlsoIn: []model.ClientID{"codex"}}, nil},
	} {
		if got := actions.Limits(&tc.ext); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}
