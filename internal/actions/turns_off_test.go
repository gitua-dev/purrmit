package actions_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/gitua-dev/purrmit/internal/actions"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
)

// TurnsOff is what the advice on a card promises: true only for a record purrmit can turn off.
func TestTurnsOff(t *testing.T) {
	server := model.Extension{Client: "claude-code", Kind: model.KindLocalServer, Scope: model.ScopeUser}
	managed, part, shown := server, server, server
	managed.Scope, part.Parent, shown.Client = model.ScopeManaged, "plugin", "antigravity"
	for _, c := range []struct {
		name string
		ext  model.Extension
		want bool
	}{
		{"a server of the user", server, true},
		{"an organization's", managed, false},
		{"a part of a plugin", part, false},
		{"an app purrmit only shows", shown, false},
		{"a switch of an app", model.Extension{Client: "claude-desktop", Kind: model.KindSetting, Scope: model.ScopeUser}, false},
	} {
		if got := actions.TurnsOff(&c.ext); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// In every fixture home the promise holds: what TurnsOff says can be turned off has the action on
// its card, and what has the action is promised.
func TestTurnsOffIsWhatTheCardOffers(t *testing.T) {
	homes, err := os.ReadDir(filepath.Join(envtest.RepoRoot(t), "tests", "fixtures", "homes"))
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, home := range homes {
		if !home.IsDir() {
			continue
		}
		e := envtest.Home(t, home.Name())
		for _, app := range inventory.Load(e).Apps {
			for i := range app.Extensions {
				ext := &app.Extensions[i]
				if ext.State != model.StateEnabled {
					continue
				}
				checked++
				if says, offers := actions.TurnsOff(ext), slices.Contains(actions.Offered(e, ext), actions.Off); says != offers {
					t.Errorf("%s: %s %s: TurnsOff %v, offered %v", home.Name(), ext.Kind.Code(), ext.ID, says, offers)
				}
			}
		}
	}
	if checked < 100 {
		t.Errorf("only %d records looked at", checked)
	}
}
