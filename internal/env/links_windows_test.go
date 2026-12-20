//go:build windows

package env

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The usual Windows setup: ~/.claude/skills/<name> is an NTFS junction to
// ~/.agents/skills/<name>. Both names must resolve to one path. Junctions need no admin rights,
// so this runs on any Windows machine and in CI. The log lines say what Go reports for a
// junction, to settle it by fact if the test ever fails.
func TestJunctionResolves(t *testing.T) {
	root := realTemp(t)
	target := filepath.Join(root, ".agents", "skills", "demo-skill")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "SKILL.md"), []byte("# demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	junction := filepath.Join(root, ".claude", "skills", "demo-skill")
	if err := os.MkdirAll(filepath.Dir(junction), 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", junction, target).CombinedOutput(); err != nil {
		t.Fatalf("mklink /J: %v: %s", err, out)
	}

	if info, err := os.Lstat(junction); err == nil {
		t.Logf("Lstat mode of the junction: %v (dir %v)", info.Mode(), info.IsDir())
	}
	link, err := os.Readlink(junction)
	t.Logf("Readlink: %q, %v", strings.Replace(link, root, "<root>", 1), err)
	plain, err := filepath.EvalSymlinks(junction)
	t.Logf("filepath.EvalSymlinks alone: %q, %v", strings.Replace(plain, root, "<root>", 1), err)
	a, errA := os.Stat(junction)
	b, errB := os.Stat(target)
	if errA == nil && errB == nil {
		t.Logf("os.SameFile through Stat: %v", os.SameFile(a, b))
	}

	e := New(Options{OS: "windows", Home: root, Cwd: root})
	want := e.RealPath(target)
	for _, path := range []string{junction, filepath.Join(junction, "SKILL.md")} {
		wantHere := want
		if strings.HasSuffix(path, "SKILL.md") {
			wantHere = filepath.Join(want, "SKILL.md")
		}
		if got := e.RealPath(path); !strings.EqualFold(got, wantHere) {
			t.Errorf("RealPath(%s) = %q, want %q", strings.Replace(path, root, "<root>", 1), strings.Replace(got, root, "<root>", 1), strings.Replace(wantHere, root, "<root>", 1))
		}
	}
}
