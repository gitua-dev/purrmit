package env_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
)

// A view of a planned write holds the planned bytes, whole and in part, and leaves the file and
// every other file as they are.
func TestWithFile(t *testing.T) {
	e := envtest.Home(t, "empty")
	path, other := filepath.Join(e.Home, "settings.json"), filepath.Join(e.Home, "other.json")
	for _, p := range []string{path, other} {
		if err := e.WriteFileAtomic(p, []byte("now"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	v := e.WithFile(path, []byte("planned"))
	if got, err := v.ReadFile(path); err != nil || string(got) != "planned" {
		t.Errorf("the planned file: %q, %v", got, err)
	}
	if got, err := v.ReadFileHead(path, 4); err != nil || string(got) != "plan" {
		t.Errorf("its head: %q, %v", got, err)
	}
	if _, err := v.ReadFileLimit(path, 3); !errors.Is(err, env.ErrTooLarge) {
		t.Errorf("over the limit: %v", err)
	}
	if got, _ := v.ReadFile(other); string(got) != "now" {
		t.Errorf("another file: %q", got)
	}
	if got, _ := e.ReadFile(path); string(got) != "now" {
		t.Errorf("the environment itself: %q", got)
	}
}

// A view of a planned move shows the folder at its new place, in the listing too, under its new
// name; nothing can be changed through a view.
func TestWithFolder(t *testing.T) {
	e := envtest.Home(t, "empty")
	from, at := filepath.Join(e.Home, "state", "kept"), filepath.Join(e.Home, "skills", "mine")
	for path, text := range map[string]string{
		filepath.Join(from, "sub", "a.md"):                  "text",
		filepath.Join(e.Home, "skills", "able", "a.md"):     "",
		filepath.Join(e.Home, "skills", "mine-too", "a.md"): "too",
		filepath.Join(e.Home, "skills", "zeal", "a.md"):     "",
	} {
		if err := e.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := e.WriteFileAtomic(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	v := e.WithFolder(at, from)
	if got, err := v.ReadFile(filepath.Join(at, "sub", "a.md")); err != nil || string(got) != "text" {
		t.Errorf("a file of the folder: %q, %v", got, err)
	}
	if got, _ := v.ReadFile(filepath.Join(at+"-too", "a.md")); string(got) != "too" {
		t.Errorf("a folder whose name starts the same: %q", got)
	}
	entries, err := v.ReadDir(filepath.Dir(at))
	var names []string
	for _, d := range entries {
		names = append(names, d.Name())
	}
	if want := []string{"able", "mine", "mine-too", "zeal"}; err != nil || !slices.Equal(names, want) || !entries[1].IsDir() {
		t.Errorf("listing %v, want %v, %v", names, want, err)
	}
	if e.Exists(at) {
		t.Error("the folder is there without the view")
	}
	for name, err := range map[string]error{
		"write":  v.WriteFileAtomic(filepath.Join(at, "b.md"), nil, 0o600),
		"mkdir":  v.MkdirAll(filepath.Join(e.Home, "new"), 0o700),
		"remove": v.Remove(filepath.Join(at, "sub", "a.md")),
		"rename": v.Rename(at, at+"2"),
	} {
		if !errors.Is(err, env.ErrView) {
			t.Errorf("%s through a view: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(from, "sub", "a.md")); errors.Is(err, fs.ErrNotExist) {
		t.Error("the folder changed")
	}
}
