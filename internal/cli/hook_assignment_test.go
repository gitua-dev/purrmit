package cli

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/inventory"
)

func TestHookAssignmentList(t *testing.T) {
	e := envtest.Home(t, "hook-assignments")
	for _, app := range inventory.Load(e).Apps {
		for _, ext := range app.Extensions {
			envtest.AssertNoSecrets(t, "record", ext.Name+ext.Program)
		}
	}
	for _, args := range [][]string{{"list"}, {"list", "--json"}} {
		code, out, stderr := run(t, e, args...)
		envtest.AssertNoSecrets(t, "list", out+stderr)
		// tool-c follows a .NET call, syntax the reader does not model: its hook is named by its event.
		for _, name := range []string{"ntfy publish", "tool-a", "tool-b"} {
			if code == ExitError || !strings.Contains(out, name) {
				t.Errorf("missing hook %s", name)
			}
		}
	}
}
