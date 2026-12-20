//go:build unix

package cli

import (
	"path/filepath"
	"syscall"
	"testing"
)

// A skill folder whose SKILL.md is a pipe is listed as a skill purrmit could not read, and the
// scan does not wait on it.
func TestListSkillWhoseInstructionsArePipe(t *testing.T) {
	e, _ := pkgWorld(t, kyiv("2026-12-06T10:00:00Z"), false)
	writeHome(t, e, map[string]string{".claude/skills/fifo/notes.txt": "x"})
	if err := syscall.Mkfifo(filepath.Join(e.Home, ".claude", "skills", "fifo", "SKILL.md"), 0o644); err != nil {
		t.Skipf("no pipes here: %v", err)
	}
	ext := listedSkill(t, e, "fifo")
	if ext.Verdict != "worth-a-look" || !ext.has("instructions-not-read") {
		t.Errorf("%+v", ext)
	}
}
