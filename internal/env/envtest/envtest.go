// Package envtest builds jailed environments for tests: a throwaway home copied from a fixture
// set, where any file access outside it fails the test.
package envtest

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/env"
)

// FixedNow is the clock of every test environment, fixed so that dates in golden output never move.
var FixedNow = time.Date(2026, 12, 4, 14, 5, 0, 0, time.UTC)

// SecretMarker is part of every made-up secret value in the fixtures. No output of purrmit may
// ever contain it.
const SecretMarker = "FIXTURE-SECRET"

// AssertNoSecrets fails the test if an output carries a fixture secret.
func AssertNoSecrets(tb testing.TB, what, output string) {
	tb.Helper()
	if i := strings.Index(output, SecretMarker); i >= 0 {
		end := min(i+len(SecretMarker)+8, len(output))
		tb.Errorf("%s leaks a secret value: ...%s...", what, output[max(i-40, 0):end])
	}
}

// Option adjusts the environment before it is built.
type Option func(*env.Options)

// OS sets the operating system whose path rules apply.
func OS(goos string) Option { return func(o *env.Options) { o.OS = goos } }

// Var sets one environment variable. The placeholder {home} in the value is replaced by the
// sandbox home.
func Var(key, value string) Option {
	return func(o *env.Options) { o.Vars[key] = value }
}

// RepoRoot returns the repository root (the directory holding go.mod).
func RepoRoot(tb testing.TB) string {
	tb.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		tb.Fatal("envtest: cannot locate the repository")
	}
	return filepath.Join(filepath.Dir(file), "..", "..", "..")
}

// Home builds an environment whose home is a copy of tests/fixtures/homes/<set>.
// An empty set name gives an empty home.
func Home(tb testing.TB, set string, opts ...Option) *env.Env {
	tb.Helper()
	root := tb.TempDir()
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(home, 0o700); err != nil {
		tb.Fatal(err)
	}
	if set != "" {
		src := filepath.Join(RepoRoot(tb), "tests", "fixtures", "homes", set)
		if err := copyTree(src, home); err != nil {
			tb.Fatalf("envtest: fixture set %q: %v", set, err)
		}
		expandHomeToken(tb, home)
	}
	return New(tb, root, home, opts...)
}

// New builds a jailed environment over an existing directory tree: root is the jail, home the
// user's home inside it.
func New(tb testing.TB, root, home string, opts ...Option) *env.Env {
	tb.Helper()
	o := env.Options{
		OS:   "linux",
		Home: home,
		Vars: map[string]string{},
		Now:  func() time.Time { return FixedNow },
		Jail: root,
		OnEscape: func(path string) {
			tb.Helper()
			tb.Errorf("file access outside the sandbox: %s", path)
		},
	}
	for _, opt := range opts {
		opt(&o)
	}
	// A Linux or macOS layout over a Windows home path ("C:\Users\...\home") mixes two sets of path
	// rules that never meet on a real machine; those layouts run on the Linux and macOS runners.
	if runtime.GOOS == "windows" && o.OS != "windows" {
		tb.Skipf("envtest: a %s layout needs a POSIX host", o.OS)
	}
	for k, v := range o.Vars {
		o.Vars[k] = filepath.FromSlash(replaceHome(v, home))
	}
	return env.New(o)
}

func replaceHome(v, home string) string {
	const token = "{home}"
	for i := 0; i+len(token) <= len(v); i++ {
		if v[i:i+len(token)] == token {
			return v[:i] + filepath.ToSlash(home) + replaceHome(v[i+len(token):], home)
		}
	}
	return v
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		if d.Name() == ".gitkeep" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o600)
	})
}
