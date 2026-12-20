package envtest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env"
)

// Sysroot copies tests/fixtures/sysroots/<set> into the {sysroot} of the environment: the tree
// that stands for the system-wide paths ("/etc", "/proc", "/mnt/c") of a made-up machine.
func Sysroot(tb testing.TB, e *env.Env, set string) {
	tb.Helper()
	src := filepath.Join(RepoRoot(tb), "tests", "fixtures", "sysroots", set)
	if err := os.MkdirAll(e.SysRoot, 0o700); err != nil {
		tb.Fatal(err)
	}
	if err := copyTree(src, e.SysRoot); err != nil {
		tb.Fatalf("envtest: sysroot set %q: %v", set, err)
	}
}

// HomeNamed is Home with a chosen name for the home folder: the home is <root>/users/<name>.
// For tests that must prove a user name never reaches an output.
func HomeNamed(tb testing.TB, set, name string, opts ...Option) *env.Env {
	tb.Helper()
	root := tb.TempDir()
	home := filepath.Join(root, "users", name)
	if err := os.MkdirAll(home, 0o700); err != nil {
		tb.Fatal(err)
	}
	if set != "" {
		src := filepath.Join(RepoRoot(tb), "tests", "fixtures", "homes", set)
		if err := copyTree(src, home); err != nil {
			tb.Fatalf("envtest: fixture set %q: %v", set, err)
		}
	}
	return New(tb, root, home, opts...)
}

// InProject runs the program in <home>/<rel>, as a user would start it inside a project folder.
func InProject(rel string) Option {
	return func(o *env.Options) { o.Cwd = filepath.Join(o.Home, filepath.FromSlash(rel)) }
}
