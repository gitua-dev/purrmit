package env

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// The write jail keeps sandbox runs from modifying files in the user's real home.
func TestWriteJail(t *testing.T) {
	jail := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "real.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(jail, "link")); err != nil {
		t.Fatal(err)
	}
	e := New(Options{Home: jail, WriteJail: jail})

	if err := e.WriteFileAtomic(filepath.Join(jail, "ok.json"), []byte("1"), 0o600); err != nil {
		t.Fatalf("write inside: %v", err)
	}
	if err := e.MkdirAll(filepath.Join(jail, "a", "b"), 0o700); err != nil {
		t.Fatalf("mkdir inside: %v", err)
	}
	refused := map[string]error{
		"write outside":       e.WriteFileAtomic(filepath.Join(outside, "real.json"), []byte("x"), 0o600),
		"write through link":  e.WriteFileAtomic(filepath.Join(jail, "link", "real.json"), []byte("x"), 0o600),
		"create through link": e.CreateExclusive(filepath.Join(jail, "link", "new"), 0o600),
		"mkdir through link":  e.MkdirAll(filepath.Join(jail, "link", "x", "y"), 0o700),
		"remove outside":      e.Remove(filepath.Join(outside, "real.json")),
		"rename out":          e.Rename(filepath.Join(jail, "ok.json"), filepath.Join(outside, "ok.json")),
		"rename in":           e.Rename(filepath.Join(outside, "real.json"), filepath.Join(jail, "real.json")),
		"rename through link": e.Rename(filepath.Join(jail, "link", "real.json"), filepath.Join(jail, "r.json")),
	}
	for name, err := range refused {
		if !errors.Is(err, ErrOutsideJail) {
			t.Errorf("%s: got %v, want ErrOutsideJail", name, err)
		}
	}
	if b, err := os.ReadFile(filepath.Join(outside, "real.json")); err != nil || string(b) != "{}" {
		t.Fatalf("the file outside changed: %q %v", b, err)
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 1 {
		t.Fatalf("something was created outside: %v", entries)
	}
	// The link itself is a name inside the tree: removing it changes nothing outside.
	if err := e.Remove(filepath.Join(jail, "link")); err != nil {
		t.Fatalf("remove the link itself: %v", err)
	}
	// Reads stay free.
	if _, err := e.ReadFile(filepath.Join(outside, "real.json")); err != nil {
		t.Fatalf("read outside: %v", err)
	}
}

func TestRealTakesTheWriteJail(t *testing.T) {
	jail := t.TempDir()
	t.Setenv(WriteJailVar, jail)
	e, err := Real()
	if err != nil {
		t.Fatal(err)
	}
	if err := e.WriteFileAtomic(filepath.Join(t.TempDir(), "x"), nil, 0o600); !errors.Is(err, ErrOutsideJail) {
		t.Fatalf("real Env with %s wrote outside: %v", WriteJailVar, err)
	}
	if err := e.WriteFileAtomic(filepath.Join(jail, "x"), nil, 0o600); err != nil {
		t.Fatalf("write inside: %v", err)
	}
	t.Setenv(WriteJailVar, "relative/dir")
	if _, err := Real(); err == nil {
		t.Fatal("a relative write jail was accepted")
	}
}
