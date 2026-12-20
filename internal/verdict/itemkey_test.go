package verdict

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/inventory"
)

// ItemKey is the key the memory keeps the item's first record under, in clear nowhere; an app
// whose settings cannot be read has a key of its own; a broken reference has none.
func TestItemKey(t *testing.T) {
	e := envtest.Home(t, "real-shapes")
	inv := inventory.Load(e)
	s := Memory(e, true)
	s.Judge(inv.Apps)
	items := Items(inv.Apps)
	if len(items) == 0 {
		t.Fatal("the mirror has items")
	}
	seen := map[string]bool{}
	for _, it := range items {
		k := ItemKey(e, inv.Apps, it)
		if s.seen.Items[k] == nil {
			t.Errorf("the key of an item is not a key of the memory: %q", k)
		}
		app := &inv.Apps[it.Refs[0].App]
		if name := app.Extensions[it.Refs[0].Ext].Name; strings.Contains(k, name) {
			t.Errorf("the key holds the name %q", name)
		}
		if seen[k] {
			t.Errorf("two items share the key %q", k)
		}
		seen[k] = true
	}
	broken := Item{Problem: &clients.Problem{File: e.Home + "/.claude.json"}, ProblemApp: 0}
	if k := ItemKey(e, inv.Apps, broken); !strings.HasPrefix(k, "problem:") || strings.Contains(k, "claude.json") {
		t.Errorf("the key of an unreadable file: %q", k)
	}
	if k := ItemKey(e, inv.Apps, Item{Refs: []Ref{{App: 99, Ext: 0}}}); k != "" {
		t.Errorf("a reference out of range: %q", k)
	}
}

// ItemKeys is ItemKey for many items with the index of each app built once: the same keys.
func TestItemKeysMatchItemKey(t *testing.T) {
	e := envtest.Home(t, "real-shapes")
	inv := inventory.Load(e)
	Memory(e, true).Judge(inv.Apps)
	items := append(Items(inv.Apps), Item{Refs: []Ref{{App: 99}}})
	var want []string
	for _, it := range items {
		if k := ItemKey(e, inv.Apps, it); k != "" {
			want = append(want, k)
		}
	}
	if got := ItemKeys(e, inv.Apps, items); strings.Join(got, ",") != strings.Join(want, ",") || len(got) != len(items)-1 {
		t.Errorf("ItemKeys %v, ItemKey one by one %v", got, want)
	}
}
