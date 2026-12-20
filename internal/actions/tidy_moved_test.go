package actions_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/actions"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/store"
)

// writeEmptyHistory writes a history.json with no rows, as one whose rows all expired.
func writeEmptyHistory(t *testing.T, e *env.Env) {
	t.Helper()
	data := fmt.Sprintf("{\"schema\": %d, \"rows\": []}\n", store.SchemaVersion)
	if err := os.MkdirAll(e.StateDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.StateDir(), "history.json"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

// ageMoved sets the time of a folder of <state>/moved to the test clock minus age.
func ageMoved(t *testing.T, dir string, age time.Duration) {
	t.Helper()
	at := envtest.FixedNow.Add(-age)
	if err := os.Chtimes(dir, at, at); err != nil {
		t.Fatal(err)
	}
}

// A missing history is not an empty one: a skill turned off whose history.json is gone (deleted,
// or a state folder copied without it) is not deleted at the next start, however old its folder.
func TestTidyWithoutHistoryKeepsMovedFolders(t *testing.T) {
	e, _ := skillHome(t)
	do(t, e, skill(t, e, "notes"), actions.Off)
	moved := movedFolder(t, e, "notes")
	ageMoved(t, moved, 400*24*time.Hour)
	if err := os.Remove(filepath.Join(e.StateDir(), "history.json")); err != nil {
		t.Fatal(err)
	}
	actions.Tidy(e)
	if _, err := os.Stat(filepath.Join(moved, "notes", "SKILL.md")); err != nil {
		t.Fatalf("the turned-off skill was deleted: %v", err)
	}
	if n := actions.Leftovers(e); n != 0 {
		t.Fatalf("leftovers without a history: %d", n)
	}
	// Listed for the user: no row names it any more.
	if left := actions.Unnamed(e); len(left) == 0 || left[0].Path != moved {
		t.Fatalf("leftovers without a history: %+v", left)
	}
}

// A folder no row names is never deleted by a start or a change, however old: it is listed for the
// user, and it is not counted as waiting for a delete.
func TestTidyNeverDeletesAnUnnamedFolder(t *testing.T) {
	e, _ := skillHome(t)
	do(t, e, skill(t, e, "notes"), actions.Off) // the history exists
	orphan := filepath.Join(e.StateDir(), "moved", "abandoned")
	if err := os.MkdirAll(filepath.Join(orphan, "notes"), 0o700); err != nil {
		t.Fatal(err)
	}
	ageMoved(t, orphan, 400*24*time.Hour)
	actions.Tidy(e)
	if _, err := os.Stat(filepath.Join(orphan, "notes")); err != nil {
		t.Fatalf("an unnamed folder was deleted: %v", err)
	}
	if n := actions.Leftovers(e); n != 0 {
		t.Fatalf("an unnamed folder counted as waiting for a delete: %d", n)
	}
	if left := actions.Unnamed(e); len(left) != 1 || left[0].Path != orphan || !left[0].Folder {
		t.Fatalf("leftovers: %+v", left)
	}
	if _, err := os.Stat(filepath.Join(movedFolder(t, e, "notes"), "notes")); err != nil {
		t.Fatalf("the turned-off skill was deleted: %v", err)
	}
}

// The leftover list never offers a folder a kept row names, and RemoveUnnamed deletes only what is
// still unnamed when the user confirms: a folder a row names is not removed, whatever it is given.
func TestRemoveUnnamedKeepsWhatARowNames(t *testing.T) {
	e, _ := skillHome(t)
	do(t, e, skill(t, e, "notes"), actions.Off)
	named := movedFolder(t, e, "notes")
	if left := actions.Unnamed(e); len(left) != 0 {
		t.Fatalf("leftovers: %+v", left)
	}
	if err := actions.RemoveUnnamed(e, []actions.Leftover{{Path: named, Folder: true}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(named, "notes", "SKILL.md")); err != nil {
		t.Fatalf("a folder a row names was removed: %v", err)
	}
}
