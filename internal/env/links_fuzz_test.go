//go:build !windows

package env

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// On POSIX systems filepath.EvalSymlinks follows links the way the system does. The resolver
// of this package (which also reads junctions on Windows) must reach the same place for any
// target a link can carry, or fail where the system fails.
func FuzzLinkResolutionMatchesTheSystem(f *testing.F) {
	for _, s := range []string{"alias/../settings", "b/../c", "../a/b", ".", "self", "b/./c/..", "alias/../../a", "c/x/.."} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, target string) {
		if target == "" || len(target) > 200 || strings.ContainsRune(target, 0) || strings.HasPrefix(target, "/") ||
			strings.Count(target, "..") > 2 {
			return
		}
		root, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		for _, dir := range []string{"a/b/c", "c/x", "settings"} {
			if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Symlink(filepath.Join(root, "c", "x"), filepath.Join(root, "a", "alias")); err != nil {
			t.Skip(err)
		}
		if err := os.Symlink(target, filepath.Join(root, "a", "self")); err != nil {
			return
		}
		path := filepath.Join(root, "a", "self")
		want, wantErr := filepath.EvalSymlinks(path)
		got, err := evalLinks(path)
		if (err != nil) != (wantErr != nil) || err == nil && got != want {
			t.Fatalf("target %q: got %q, %v; the system reaches %q, %v", target, got, err, want, wantErr)
		}
	})
}

// The folder ResolveForWrite returns is the one the system reaches through the path asked about,
// and a link that lies in the home (the deepest anchor) is followed only when it stays in the
// home, whatever its target; the home itself is a link, above the anchor, and is followed.
func FuzzResolveForWriteStaysInItsAnchor(f *testing.F) {
	for _, s := range []string{"a/b", "../other", "a/../a", "/", "a/alias/..", "alias/../a", ".."} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, target string) {
		if target == "" || len(target) > 200 || strings.ContainsRune(target, 0) || strings.Count(target, "..") > 3 {
			return
		}
		root, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		for _, dir := range []string{"data/home/a/b", "other/x", "homes"} {
			if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		home := filepath.Join(root, "homes", "home")
		if err := os.Symlink(filepath.Join(root, "data", "home"), home); err != nil {
			t.Skip(err)
		}
		if err := os.Symlink(filepath.Join(root, "other", "x"), filepath.Join(home, "a", "alias")); err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(target, "/") {
			target = filepath.Join(root, target)
		}
		if err := os.Symlink(target, filepath.Join(home, "self")); err != nil {
			return
		}
		e := New(Options{OS: "linux", Home: home, Cwd: home, Jail: root})
		path := filepath.Join(home, "self")
		got, err := e.ResolveForWrite(path)
		if err != nil {
			return
		}
		reached, err := filepath.EvalSymlinks(path)
		if err != nil {
			t.Fatalf("target %q: resolved to %q, but the system does not reach it: %v", target, got, err)
		}
		if again, err := filepath.EvalSymlinks(got); err != nil || again != reached {
			t.Fatalf("target %q: resolved to %q (%q), the system reaches %q", target, got, again, reached)
		}
		if !inside(reached, filepath.Join(root, "data", "home")) {
			t.Fatalf("target %q: a link in the home followed out of it, to %q", target, reached)
		}
	})
}
