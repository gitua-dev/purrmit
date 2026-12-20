package env

import (
	"os"
	"path/filepath"
	"testing"
)

// realTemp is a temp folder by its real name (the temp folder itself may stand behind a link).
func realTemp(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// One folder under several names resolves to one path: a link at the end, a link in the middle,
// a link written relative to its own folder, a chain of links. A link to itself and a path
// that is not there do not hang and report an error.
func TestEvalLinks(t *testing.T) {
	root := realTemp(t)
	target := filepath.Join(root, "agents", "skills", "tool")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "SKILL.md"), []byte("# a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := func(to, from string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(from), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(to, from); err != nil {
			t.Skipf("no links here: %v", err)
		}
	}
	link(target, filepath.Join(root, "claude", "skills", "tool"))
	link(filepath.Join(root, "agents"), filepath.Join(root, "other"))
	link(filepath.Join("..", "..", "agents", "skills", "tool"), filepath.Join(root, "rel", "skills", "tool"))
	link(filepath.Join(root, "claude", "skills", "tool"), filepath.Join(root, "chain"))
	link(filepath.Join(root, "loop"), filepath.Join(root, "loop"))

	for _, path := range []string{
		target,
		filepath.Join(root, "claude", "skills", "tool"),
		filepath.Join(root, "other", "skills", "tool"),
		filepath.Join(root, "rel", "skills", "tool"),
		filepath.Join(root, "chain"),
	} {
		got, err := evalLinks(path)
		if err != nil || got != target {
			t.Errorf("evalLinks(%s) = %q, %v; want %q", path, got, err, target)
		}
		got, err = evalLinks(filepath.Join(path, "SKILL.md"))
		if want := filepath.Join(target, "SKILL.md"); err != nil || got != want {
			t.Errorf("evalLinks(%s/SKILL.md) = %q, %v; want %q", path, got, err, want)
		}
	}
	for _, path := range []string{filepath.Join(root, "loop"), filepath.Join(root, "nothing", "here")} {
		if got, err := evalLinks(path); err == nil {
			t.Errorf("evalLinks(%s) = %q, want an error", path, got)
		}
	}
}

// physicalTree builds two projects side by side, each with an ordinary settings folder, and
// returns the root. alias in project a is a link into project b.
func physicalTree(t *testing.T) string {
	t.Helper()
	root := realTemp(t)
	for _, dir := range []string{"a/settings", "a/dotfiles/claude", "a/plain", "b/child", "b/settings"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(root, "b", "child"), filepath.Join(root, "a", "alias")); err != nil {
		t.Skipf("no links here: %v", err)
	}
	return root
}

// A link's target is followed the way the system follows it: in `alias/../settings` the parent
// step applies to where alias leads (the other project), never cancelled against the name alias.
// A link through another link that does the same is caught too. A link that stays in its own
// folder, also through a parent step, is not reported, and the folder the system reaches is the
// one returned.
func TestLinkTargetsResolveInFilesystemOrder(t *testing.T) {
	root := physicalTree(t)
	a := filepath.Join(root, "a")
	link := func(to, from string) {
		t.Helper()
		if err := os.Symlink(to, filepath.Join(a, from)); err != nil {
			t.Fatal(err)
		}
	}
	link("alias/../settings", ".claude")
	link("alias/..", "deep")
	link(filepath.Join("deep", "settings"), ".nested")
	link(filepath.Join("dotfiles", "claude"), ".dots")
	link("plain/../dotfiles/claude", ".dots-up")
	e := New(Options{OS: "linux", Home: a, Cwd: a, Jail: root})

	for _, from := range []string{".claude", ".nested"} {
		got, err := evalLinks(filepath.Join(a, from))
		if want := filepath.Join(root, "b", "settings"); err != nil || got != want {
			t.Errorf("evalLinks(a/%s) = %q, %v; want %q", from, got, err, want)
		}
		if l, away := e.LinkLeadsAway(filepath.Join(a, from, "deeper")); !away || l != filepath.Join(a, from) {
			t.Errorf("a/%s: away %v at %q, want the link itself", from, away, l)
		}
		if _, err := e.ResolveForWrite(filepath.Join(a, from)); err == nil {
			t.Errorf("a/%s resolved for a write", from)
		}
	}
	for _, from := range []string{".dots", ".dots-up"} {
		if l, away := e.LinkLeadsAway(filepath.Join(a, from)); away {
			t.Errorf("a/%s: away at %q", from, l)
		}
		got, err := e.ResolveForWrite(filepath.Join(a, from, "new", "folder"))
		if want := filepath.Join(a, "dotfiles", "claude", "new", "folder"); err != nil || got != want {
			t.Errorf("ResolveForWrite(a/%s/new/folder) = %q, %v; want %q", from, got, err, want)
		}
	}
}

// A link the system cannot follow (a loop, a target that is not there) is never taken as a
// folder of one's own: the walk fails closed.
func TestLinkThatDoesNotResolveFailsClosed(t *testing.T) {
	root := physicalTree(t)
	a := filepath.Join(root, "a")
	for from, to := range map[string]string{".loop": ".loop", ".dangling": "nothing/here"} {
		if err := os.Symlink(to, filepath.Join(a, from)); err != nil {
			t.Fatal(err)
		}
	}
	e := New(Options{OS: "linux", Home: a, Cwd: a, Jail: root})
	for _, from := range []string{".loop", ".dangling"} {
		if _, away := e.LinkLeadsAway(filepath.Join(a, from, "settings")); !away {
			t.Errorf("a/%s: not reported", from)
		}
	}
}

// Links above the deepest anchor a path is spelled under are the user's own way to that folder:
// a home that is a link (kept on another drive), and a folder holding projects that is a link,
// above a project the write is made in. Links in the anchor and below it are judged as before.
func TestLinksAboveTheAnchorAreFollowed(t *testing.T) {
	root := realTemp(t)
	for _, dir := range []string{"homes", "data/bob/.claude", "big/work/app", "big/work/other/.claude"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	home := filepath.Join(root, "homes", "bob")
	link := func(to, at string) {
		t.Helper()
		if err := os.Symlink(to, at); err != nil {
			t.Skipf("no links here: %v", err)
		}
	}
	link(filepath.Join(root, "data", "bob"), home)
	link(filepath.Join(root, "big", "work"), filepath.Join(home, "work"))
	link(filepath.Join(root, "big", "work", "other", ".claude"), filepath.Join(root, "big", "work", "app", ".claude"))
	e := New(Options{OS: "linux", Home: home, Cwd: home, Jail: root})

	// The home itself is a link: its own folders are written through it.
	settings := filepath.Join(home, ".claude", "new")
	if got, err := e.ResolveForWrite(settings); err != nil || got != settings {
		t.Errorf("ResolveForWrite(~/.claude/new) = %q, %v; want %q", got, err, settings)
	}
	// ~/work leads out of the home: judged where the home is the deepest anchor.
	app := filepath.Join(home, "work", "app")
	if l, away := e.LinkLeadsAway(filepath.Join(app, "notes")); !away || l != filepath.Join(home, "work") {
		t.Errorf("~/work/app/notes without a project: away %v at %q", away, l)
	}
	// In the project ~/work/app the link lies above the anchor: followed.
	p := e.WithProject(app)
	if got, err := p.ResolveForWrite(filepath.Join(app, "notes")); err != nil || got != filepath.Join(app, "notes") {
		t.Errorf("ResolveForWrite(~/work/app/notes) in the project = %q, %v", got, err)
	}
	// The project's own settings folder linked into another project stays refused.
	if l, away := p.LinkLeadsAway(filepath.Join(app, ".claude", "settings")); !away || l != filepath.Join(app, ".claude") {
		t.Errorf("~/work/app/.claude in the project: away %v at %q, want the link", away, l)
	}
	// The copy leaves e as it was.
	if _, away := e.LinkLeadsAway(filepath.Join(app, "notes")); !away {
		t.Error("WithProject changed the environment it was made from")
	}
	if e.WithProject("") != e || e.WithProject("relative/app") != e {
		t.Error("an empty or relative project made a copy")
	}
}
