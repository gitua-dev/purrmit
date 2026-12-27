package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
)

// The scans of one window share what was found in the folders of the scan before: an unchanged skill
// keeps the very bundle it had, a changed one is read as it is now.
func TestWindowScansAgainWithItsMemory(t *testing.T) {
	e := envtest.Home(t, "claude-code-skills")
	in := tuiInput(&invocation{env: e, stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}, settings: store.Defaults()})
	skills := func(inv inventory.Inventory) map[string]*model.Bundle {
		out := map[string]*model.Bundle{}
		for _, app := range inv.Apps {
			for _, x := range app.Extensions {
				if x.Kind == model.KindSkill && x.Bundle != nil {
					out[x.File] = x.Bundle
				}
			}
		}
		return out
	}
	none := func(clients.AppResult) {}
	first := skills(in.Load(none))
	if len(first) < 2 {
		t.Fatalf("%d skills", len(first))
	}
	changed := ""
	for dir := range first {
		if changed == "" || dir < changed {
			changed = dir
		}
	}
	if err := os.WriteFile(filepath.Join(changed, "more.md"), []byte("One more file.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for dir, b := range skills(in.Load(none)) {
		if same := b == first[dir]; same == (dir == changed) {
			t.Errorf("%s: the bundle of the scan before is used: %t", e.TildePath(dir), same)
		}
		if dir == changed && !reflect.DeepEqual(b, inventory.ReadBundle(e, dir)) {
			t.Errorf("%s is not read as it is now", e.TildePath(dir))
		}
	}
}
