package inventory_test

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
)

// The hooks a desktop agent app writes into Claude Code settings hand a short script to
// PowerShell through -EncodedCommand on Windows. The script runs the app's own hook file and
// nothing else: the hook is worth a look with the decoded script on its card, never bad.
func TestAppHookWithEncodedPowerShell(t *testing.T) {
	inv := inventory.Load(envtest.Home(t, "hooks-orca"))
	encoded := 0
	for _, app := range inv.Apps {
		for _, ext := range app.Extensions {
			if ext.Kind != model.KindHook {
				continue
			}
			for _, f := range ext.Findings {
				if f.Outcome == model.OutcomeBad {
					t.Errorf("%s: bad finding %s %q", ext.Name, f.ID, f.Evidence)
				}
				if f.ID == checks.EncodedCommand {
					encoded++
					if f.Outcome != model.OutcomeWorthALook || !strings.Contains(f.Evidence, "Set-ExecutionPolicy -Scope Process") {
						t.Errorf("%s: encoded command %v %q", ext.Name, f.Outcome, f.Evidence)
					}
				}
			}
		}
	}
	if encoded == 0 {
		t.Error("the encoded PowerShell branch is not said")
	}
}
