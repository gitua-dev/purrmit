package actions_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/gitua-dev/purrmit/internal/actions"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
)

// relativeSkillLink makes <home>/my-skills/<name> with a SKILL.md and a link to it at link,
// written relative to the link's folder. It returns the target and the link's text.
func relativeSkillLink(t *testing.T, e *env.Env, name, link string) (string, string) {
	t.Helper()
	target := filepath.Join(e.Home, "my-skills", name)
	if err := os.MkdirAll(target, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "SKILL.md"), []byte(skillMD), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
		t.Fatal(err)
	}
	text, err := filepath.Rel(filepath.Dir(link), target)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(text, link); err != nil {
		t.Fatal(err)
	}
	return target, text
}

func linkText(t *testing.T, link string) string {
	t.Helper()
	got, err := os.Readlink(link)
	if err != nil {
		t.Fatalf("the link is not back: %v", err)
	}
	return got
}

// A Claude Code skill whose folder is a relative link, turned off, stays on the list as
// turned off by purrmit with «Увімкнути», read from where the link pointed; «Увімкнути» and
// «Повернути» put the link back with its own text.
func TestRelativeSkillLinkTurnedOffAndOn(t *testing.T) {
	e := envtest.Home(t, "")
	link := filepath.Join(e.Home, ".claude", "skills", "notes")
	target, text := relativeSkillLink(t, e, "notes", link)
	before := skill(t, e, "notes")
	if before == nil {
		t.Fatal("the linked skill is not listed")
	}
	do(t, e, before, actions.Off)
	off := skill(t, e, "notes")
	if off == nil || off.State != model.StateDisabledByPurrmit || off.ID != before.ID {
		t.Fatalf("turned off, listed as %+v", off)
	}
	if off.Description != before.Description || off.File != target {
		t.Fatalf("not read from where the link pointed: %q %q", off.Description, off.File)
	}
	if got := actions.Offered(e, off); !slices.Contains(got, actions.On) {
		t.Fatalf("offered %v", got)
	}
	do(t, e, off, actions.On)
	if got := linkText(t, link); got != text {
		t.Fatalf("link back as %q, was %q", got, text)
	}
	if back := skill(t, e, "notes"); back == nil || back.State != model.StateEnabled || back.File != link {
		t.Fatalf("back: %+v", back)
	}
	// Turned off again and back from the history.
	row := do(t, e, skill(t, e, "notes"), actions.Off)
	undo(t, e, row.ID, false)
	if got := linkText(t, link); got != text {
		t.Fatalf("link back from the history as %q, was %q", got, text)
	}
}

// When the folder the link pointed to lost its SKILL.md meanwhile, the turned-off skill is still
// listed by its name, and «Увімкнути» still puts the link back.
func TestRelativeSkillLinkWithoutSkillFile(t *testing.T) {
	e := envtest.Home(t, "")
	link := filepath.Join(e.Home, ".claude", "skills", "notes")
	target, text := relativeSkillLink(t, e, "notes", link)
	before := skill(t, e, "notes")
	do(t, e, before, actions.Off)
	if err := os.Remove(filepath.Join(target, "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	off := skill(t, e, "notes")
	if off == nil || off.State != model.StateDisabledByPurrmit || off.ID != before.ID {
		t.Fatalf("turned off, listed as %+v", off)
	}
	do(t, e, off, actions.On)
	if got := linkText(t, link); got != text {
		t.Fatalf("link back as %q, was %q", got, text)
	}
}

// A Codex skill folder that is a relative link: «Прибрати» moves the link (Codex turns a skill off
// by a rule, so only removal moves it), the copy reads back as the skill where the link pointed,
// and «Повернути» puts the link back with its own text.
func TestCodexRelativeSkillLinkRemovedAndBack(t *testing.T) {
	e := envtest.Home(t, "", envtest.InProject("work"))
	link := filepath.Join(e.Home, ".agents", "skills", "sample")
	target, text := relativeSkillLink(t, e, "sample", link)
	codexWrite(t, e, codexUserConfig(e), "model = \"example\"\n")
	ext := codexRecord(t, e, "sample", model.ScopeUser)
	row := do(t, e, ext, actions.Remove)
	moved, err := filepath.Glob(filepath.Join(e.StateDir(), "moved", "*", "sample"))
	if err != nil || len(moved) != 1 {
		t.Fatalf("moved: %v %v", moved, err)
	}
	rec, ok := clients.FromCopy(e, clients.Copied{App: "codex", Role: clients.RoleSkill, Scope: model.ScopeUser, File: link, Dir: moved[0]})
	if !ok || rec.ID != ext.ID || rec.File != target || rec.Description != ext.Description {
		t.Fatalf("copy reads as %+v", rec)
	}
	undo(t, e, row.ID, false)
	if got := linkText(t, link); got != text {
		t.Fatalf("link back as %q, was %q", got, text)
	}
	if back := codexRecord(t, e, "sample", model.ScopeUser); back.State != ext.State {
		t.Fatalf("back: %+v", back)
	}
}
