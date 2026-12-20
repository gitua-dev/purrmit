package writer

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/formats"
)

const settings = "{\n  \"enabledPlugins\": {\n    \"a@m\": true\n  }\n}\n"

func jailed(t *testing.T) (*env.Env, string) {
	t.Helper()
	e := envtest.Home(t, "")
	return e, e.Home
}

func write(t *testing.T, path, data string, mode fs.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), mode); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

var flip = Set(Keys("enabledPlugins", "a@m"), Bool(false))

func TestApplyKeepsMode(t *testing.T) {
	e, home := jailed(t)
	path := filepath.Join(home, ".claude", "settings.json")
	write(t, path, settings, 0o640)
	p, err := PlanFile(e, path, formats.JSON, flip)
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(e, p); err != nil {
		t.Fatal(err)
	}
	if got := read(t, path); !strings.Contains(got, `"a@m": false`) {
		t.Errorf("not written: %s", got)
	}
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(path)
		if info.Mode().Perm() != 0o640 {
			t.Errorf("mode %v, want 0640", info.Mode().Perm())
		}
	}
}

func TestApplyCreatesFile(t *testing.T) {
	e, home := jailed(t)
	path := filepath.Join(home, "proj", ".claude", "settings.local.json")
	p, err := PlanFile(e, path, formats.JSON, Append(Keys("disabledMcpjsonServers"), String("x")))
	if err != nil {
		t.Fatal(err)
	}
	if p.Before != nil {
		t.Fatal("a missing file planned as existing")
	}
	if err := Apply(e, p); err != nil {
		t.Fatal(err)
	}
	if got := read(t, path); got != "{\n  \"disabledMcpjsonServers\": [\n    \"x\"\n  ]\n}\n" {
		t.Errorf("created %q", got)
	}
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(path)
		if info.Mode().Perm() != 0o600 {
			t.Errorf("mode %v, want 0600", info.Mode().Perm())
		}
	}
}

func TestApplyRefusesChangedFile(t *testing.T) {
	e, home := jailed(t)
	path := filepath.Join(home, "settings.json")
	write(t, path, settings, 0o600)
	p, err := PlanFile(e, path, formats.JSON, flip)
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(settings, "true", "true ", 1)
	write(t, path, changed, 0o600)
	if err := Apply(e, p); !errors.Is(err, ErrChanged) {
		t.Fatalf("err = %v, want ErrChanged", err)
	}
	if read(t, path) != changed {
		t.Error("a changed file was overwritten")
	}

	// Vanished, and appeared where the plan expected none.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := Apply(e, p); !errors.Is(err, ErrChanged) {
		t.Fatalf("vanished: err = %v, want ErrChanged", err)
	}
	create, err := PlanFile(e, path, formats.JSON, flip)
	if err != nil {
		t.Fatal(err)
	}
	write(t, path, "{}", 0o600)
	if err := Apply(e, create); !errors.Is(err, ErrChanged) {
		t.Fatalf("appeared: err = %v, want ErrChanged", err)
	}
}

func TestApplyRefusesReadOnly(t *testing.T) {
	e, home := jailed(t)
	path := filepath.Join(home, "settings.json")
	write(t, path, settings, 0o444)
	p, err := PlanFile(e, path, formats.JSON, flip)
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(e, p); !errors.Is(err, ErrProtected) {
		t.Fatalf("err = %v, want ErrProtected", err)
	}
	if read(t, path) != settings {
		t.Error("a read-only file was replaced")
	}
}

func TestApplyProtectedFolder(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("folder permissions do not bind here")
	}
	e, home := jailed(t)
	dir := filepath.Join(home, "locked")
	path := filepath.Join(dir, "settings.json")
	write(t, path, settings, 0o600)
	p, err := PlanFile(e, path, formats.JSON, flip)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	// The file itself is writable: the system refused the write for another reason (here no
	// rights to its folder; on Windows mostly a program holding it), which a retry may get past.
	if err := Apply(e, p); !errors.Is(err, ErrHeld) || errors.Is(err, ErrProtected) {
		t.Fatalf("err = %v, want ErrHeld", err)
	}
}

// A settings file the system will not let purrmit read for a plan is held, like one it will not
// let it write («Повернути» once showed the system's error).
func TestReadRefusedIsHeld(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("file permissions do not bind here")
	}
	e, home := jailed(t)
	path := filepath.Join(home, "settings.json")
	write(t, path, settings, 0o000)
	if _, err := PlanFile(e, path, formats.JSON, flip); !errors.Is(err, ErrHeld) {
		t.Fatalf("err = %v, want ErrHeld", err)
	}
}

func TestRefusesLink(t *testing.T) {
	e, home := jailed(t)
	real := filepath.Join(home, "dotfiles", "settings.json")
	write(t, real, settings, 0o600)
	link := filepath.Join(home, "settings.json")
	if err := os.Symlink(real, link); err != nil {
		t.Skip("no symbolic links here:", err)
	}
	if _, err := PlanFile(e, link, formats.JSON, flip); !errors.Is(err, ErrLink) {
		t.Fatalf("plan: err = %v, want ErrLink", err)
	}
	// A plan made before the file became a link is refused when applied.
	p, err := PlanFile(e, real, formats.JSON, flip)
	if err != nil {
		t.Fatal(err)
	}
	p.Path = link
	if err := Apply(e, p); !errors.Is(err, ErrLink) {
		t.Fatalf("apply: err = %v, want ErrLink", err)
	}
	if read(t, real) != settings {
		t.Error("written through a link")
	}
}

// A folder on the way that is a link is fine (a dotfiles checkout): the file itself is real.
func TestWritesThroughLinkedFolder(t *testing.T) {
	e, home := jailed(t)
	real := filepath.Join(home, "dotfiles", "claude")
	write(t, filepath.Join(real, "settings.json"), settings, 0o600)
	if err := os.Symlink(real, filepath.Join(home, ".claude")); err != nil {
		t.Skip("no symbolic links here:", err)
	}
	path := filepath.Join(home, ".claude", "settings.json")
	p, err := PlanFile(e, path, formats.JSON, flip)
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(e, p); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read(t, filepath.Join(real, "settings.json")), "false") {
		t.Error("not written")
	}
}

func TestCyrillicAndLongPaths(t *testing.T) {
	e, home := jailed(t)
	long := home
	for i := 0; i < 6; i++ {
		long = filepath.Join(long, strings.Repeat("довга-тека-", 4)+string(rune('а'+i)))
	}
	for _, path := range []string{
		filepath.Join(home, "Користувач", "Мої проєкти", ".mcp.json"),
		filepath.Join(long, "settings.json"),
	} {
		write(t, path, settings, 0o600)
		p, err := PlanFile(e, path, formats.JSON, flip)
		if err != nil {
			t.Fatal(err)
		}
		if err := Apply(e, p); err != nil {
			t.Fatalf("%d bytes: %v", len(path), err)
		}
		if !strings.Contains(read(t, path), "false") {
			t.Errorf("not written: %s", path)
		}
	}
}

// The write jail of scripts/sandbox.sh holds for the writer too: a plan for a file outside the
// throwaway home is never written.
func TestApplyRespectsWriteJail(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	outside := filepath.Join(root, "outside", "settings.json")
	write(t, outside, settings, 0o600)
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	e := env.New(env.Options{OS: runtime.GOOS, Home: home, Jail: root, WriteJail: home})
	p, err := PlanFile(e, outside, formats.JSON, flip)
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(e, p); !errors.Is(err, env.ErrOutsideJail) {
		t.Fatalf("err = %v, want ErrOutsideJail", err)
	}
	if read(t, outside) != settings {
		t.Error("written outside the write jail")
	}
}

// A folder on the way that is a link out of its own folder: nothing is written or created through
// it. A link that stays inside its folder (dotfiles kept in the home and linked into place) is
// written through.
func TestApplyThroughALinkedFolder(t *testing.T) {
	e, home := jailed(t)
	other := filepath.Join(home, "other-project", ".claude")
	if err := os.MkdirAll(other, 0o700); err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(home, "work", "project")
	if err := os.MkdirAll(project, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, filepath.Join(project, ".claude")); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(project, ".claude", "settings.local.json")
	p, err := Make(target, formats.JSON, nil, Set(Path{K("disabledMcpjsonServers")}, Strings("team-db")))
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(e, p); !errors.Is(err, ErrLink) {
		t.Fatalf("apply through a linked folder: %v", err)
	}
	if entries, _ := os.ReadDir(other); len(entries) != 0 {
		t.Fatalf("written in the other project: %v", entries)
	}

	dotfiles := filepath.Join(home, "dotfiles", "claude")
	if err := os.MkdirAll(dotfiles, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dotfiles, filepath.Join(home, ".claude")); err != nil {
		t.Fatal(err)
	}
	own := filepath.Join(home, ".claude", "settings.json")
	p, err = Make(own, formats.JSON, nil, Set(Path{K("x")}, Bool(true)))
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(e, p); err != nil {
		t.Fatalf("apply through a link inside the home: %v", err)
	}
	if read(t, filepath.Join(dotfiles, "settings.json")) == "" {
		t.Fatal("not written")
	}
}

// A project's settings folder that is a link to `alias/../settings`, where alias leads into
// another project: the system reaches the other project's settings, so nothing is written there,
// even when the file there holds the same bytes the plan was made from.
func TestApplyFollowsLinkTargetsAsTheSystemDoes(t *testing.T) {
	e, home := jailed(t)
	a, b := filepath.Join(home, "a"), filepath.Join(home, "b")
	write(t, filepath.Join(a, "settings", "settings.json"), settings, 0o600)
	write(t, filepath.Join(b, "settings", "settings.json"), settings, 0o600)
	if err := os.MkdirAll(filepath.Join(b, "child"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(b, "child"), filepath.Join(a, "alias")); err != nil {
		t.Skip("no symbolic links here:", err)
	}
	if err := os.Symlink("alias/../settings", filepath.Join(a, ".claude")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(a, ".claude", "settings.json")
	p, err := PlanFile(e, path, formats.JSON, flip)
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(e, p); !errors.Is(err, ErrLink) {
		t.Fatalf("apply: err = %v, want ErrLink", err)
	}
	for _, dir := range []string{a, b} {
		if read(t, filepath.Join(dir, "settings", "settings.json")) != settings {
			t.Errorf("written in %s", dir)
		}
	}
}
