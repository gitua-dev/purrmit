package actions_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/actions"
)

// A history.json lost and then started again by a new change names none of the folders moved
// before. However old such a folder is, no start deletes it: only a folder whose own row expired
// is deleted. It is listed as a leftover, and goes only when the user removes it.
func TestLostHistoryNeverMakesAMovedFolderDeletable(t *testing.T) {
	e, _ := skillHome(t)
	other := filepath.Join(e.Home, ".claude", "skills", "other")
	if err := os.MkdirAll(other, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "SKILL.md"), []byte(skillMD), 0o600); err != nil {
		t.Fatal(err)
	}
	do(t, e, skill(t, e, "notes"), actions.Off)
	moved := movedFolder(t, e, "notes")
	if err := os.Remove(filepath.Join(e.StateDir(), "history.json")); err != nil {
		t.Fatal(err)
	}
	// A new history: another change after the loss.
	do(t, e, skill(t, e, "other"), actions.Off)
	ageMoved(t, moved, 31*24*time.Hour)

	actions.Tidy(e)
	if _, err := os.Stat(filepath.Join(moved, "notes", "SKILL.md")); err != nil {
		t.Fatalf("a folder no row names was deleted: %v", err)
	}
	// Another change runs the same cleanup.
	do(t, e, skill(t, e, "other"), actions.On)
	if _, err := os.Stat(filepath.Join(moved, "notes", "SKILL.md")); err != nil {
		t.Fatalf("a folder no row names was deleted by a change: %v", err)
	}

	// The folder and the copy that named it: neither has a row any more.
	left := actions.Unnamed(e)
	if len(left) != 2 || left[0].Path != moved || !left[0].Folder || left[1].Folder {
		t.Fatalf("leftovers: %+v, want the folder %s and its copy", left, moved)
	}
	if err := actions.RemoveUnnamed(e, left); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(moved); !os.IsNotExist(err) {
		t.Fatalf("the leftover the user removed is still there: %v", err)
	}
	if left := actions.Unnamed(e); len(left) != 0 {
		t.Fatalf("leftovers after the removal: %+v", left)
	}
}
