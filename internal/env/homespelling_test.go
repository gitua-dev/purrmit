package env

import (
	"os"
	"path/filepath"
	"testing"
)

// A real macOS path can spell the same folder as /tmp/h in HOME and /private/tmp/h
// in the working directory. Discovery must use the same spelling for both.
func TestHomeSpellingFollowsLinks(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "private", "h")
	if err := os.MkdirAll(filepath.Join(real, "work", "app"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "h")
	if err := os.Symlink(real, link); err != nil {
		t.Skip("no symlinks here:", err)
	}
	other := filepath.Join(root, "other")
	if err := os.Mkdir(other, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ home, cwd, want string }{
		{link, real, link},
		{link, filepath.Join(real, "work", "app"), filepath.Join(link, "work", "app")},
		{real, filepath.Join(link, "work"), filepath.Join(real, "work")},
		{link, filepath.Join(link, "work"), filepath.Join(link, "work")},
		{link, other, other},
		{link, filepath.Join(root, "missing"), filepath.Join(root, "missing")},
	} {
		if got := homeSpelling(tc.home, tc.cwd); got != tc.want {
			t.Errorf("homeSpelling(%q, %q) = %q, want %q", tc.home, tc.cwd, got, tc.want)
		}
	}
}
