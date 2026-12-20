package inventory_test

import (
	"testing"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/inventory"
)

func TestLoad(t *testing.T) {
	e := envtest.Home(t, "claude-code-basic")
	var seen []string
	inv := inventory.LoadProgress(e, func(app clients.AppResult) { seen = append(seen, app.Spec.Name) })
	if len(seen) != len(clients.Registry) || len(inv.Apps) != len(clients.Registry) {
		t.Fatalf("progress calls %v, apps %d", seen, len(inv.Apps))
	}
	if inv.ExtensionCount() != 8 || len(inv.Present()) != 1 {
		t.Errorf("extensions %d, present apps %d", inv.ExtensionCount(), len(inv.Present()))
	}
	for _, app := range inv.Apps {
		for _, ext := range app.Extensions {
			if !ext.Access.Valid() {
				t.Errorf("%s: label breaks the level/source rule: %+v", ext.Name, ext.Access)
			}
		}
	}
	if empty := inventory.Load(envtest.Home(t, "empty")); len(empty.Present()) != 0 || empty.ExtensionCount() != 0 {
		t.Errorf("empty home: %+v", empty)
	}
}
