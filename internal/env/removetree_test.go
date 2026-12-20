package env_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
)

func TestRemoveTree(t *testing.T) {
	e := envtest.Home(t, "")
	state := filepath.Join(e.Home, "state")
	outside := filepath.Join(e.Home, "keep")
	for _, dir := range []string{filepath.Join(state, "moved", "a", "skill", "sub"), outside} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(outside, "f"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A link inside the tree to a folder outside it: removed as a link, the target stays.
	if err := os.Symlink(outside, filepath.Join(state, "moved", "a", "skill", "link")); err != nil {
		t.Fatal(err)
	}
	// A link that is the path itself: refused.
	linked := filepath.Join(state, "moved", "b")
	if err := os.Symlink(outside, linked); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(state, "moved")
	for _, bad := range []string{moved, state, outside, linked, filepath.Join(state, "..", "keep")} {
		if err := e.RemoveTree(bad, moved); err == nil {
			t.Fatalf("removed %s", bad)
		}
	}
	if err := e.RemoveTree(filepath.Join(moved, "a"), moved); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(moved, "a")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("still there: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outside, "f")); err != nil {
		t.Fatalf("the target of a link inside was touched: %v", err)
	}
}

// The folder RemoveTree may delete in must be a real folder purrmit owns. When
// it is a link (put there by something else), nothing under it is deleted.
func TestRemoveTreeRootIsALink(t *testing.T) {
	e := envtest.Home(t, "")
	other := filepath.Join(e.Home, "other", "x")
	if err := os.MkdirAll(other, 0o700); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(e.Home, "state")
	if err := os.MkdirAll(state, 0o700); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(state, "moved")
	if err := os.Symlink(filepath.Join(e.Home, "other"), moved); err != nil {
		t.Fatal(err)
	}
	if err := e.RemoveTree(filepath.Join(moved, "x"), moved); !errors.Is(err, env.ErrNotInside) {
		t.Fatalf("removed under a linked root: %v", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatalf("the folder the link points at lost its content: %v", err)
	}
}
