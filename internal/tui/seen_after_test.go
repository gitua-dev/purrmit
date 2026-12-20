package tui

import (
	"testing"

	"github.com/gitua-dev/purrmit/internal/clients"
)

// What Acknowledge is given after a write: Seen read after the write (an Apply may fill it in)
// and a nil entry for every record the plan added, without overwriting a fingerprint.
func TestSeenAfter(t *testing.T) {
	if seenAfter(nil, nil) != nil {
		t.Fatal("no plan, something seen")
	}
	p := &Plan{Seen: map[string]map[string]string{"a": {"command": "x"}}}
	p.Added = func([]clients.AppResult) []string { return []string{"b", "a"} }
	p.Seen["c"] = map[string]string{"files": "y"} // filled in by Apply
	got := seenAfter(p, nil)
	if len(got) != 3 || got["a"]["command"] != "x" || got["b"] != nil || got["c"]["files"] != "y" {
		t.Fatalf("seen %v", got)
	}
	if _, ok := got["b"]; !ok {
		t.Fatal("the added record is not in it")
	}
	if p.Seen["b"] != nil || len(p.Seen) != 2 {
		t.Fatalf("the plan's own map changed: %v", p.Seen)
	}
	added := &Plan{Added: func([]clients.AppResult) []string { return []string{"n"} }}
	if got := seenAfter(added, nil); len(got) != 1 {
		t.Fatalf("seen of an install %v", got)
	}
}
