package actions_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/actions"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
)

// markCopyKept rewrites a row of history.json the way an older build left an undone row: its
// copy still marked as kept, and the copy file in place.
func markCopyKept(t *testing.T, e *env.Env, id string, copyData []byte) {
	t.Helper()
	path := filepath.Join(e.StateDir(), "history.json")
	var h map[string]any
	if err := json.Unmarshal([]byte(readFile(t, path)), &h); err != nil {
		t.Fatal(err)
	}
	for _, r := range h["rows"].([]any) {
		if row := r.(map[string]any); row["id"] == id {
			row["copy"] = true
		}
	}
	data, err := json.Marshal(h)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.StateDir(), "copies", id), copyData, 0o600); err != nil {
		t.Fatal(err)
	}
}

// An undone change keeps no copy, whatever build wrote its row: the copy of a server put back
// (which holds its key) goes at the next start, not when the row expires.
func TestTidyDeletesTheCopyOfAnUndoneChange(t *testing.T) {
	e, _, _ := setup(t, claudeJSON)
	row := do(t, e, mustFind(t, e, "github"), actions.Off)
	copyData := []byte(readFile(t, filepath.Join(e.StateDir(), "copies", row.ID)))
	do(t, e, mustFind(t, e, "github"), actions.On)
	markCopyKept(t, e, row.ID, copyData)

	actions.Tidy(e)
	if left := copiesLeft(t, e); len(left) != 0 {
		t.Fatalf("copies left: %v", left)
	}
	if rows := history(t, e); len(rows) != 1 || rows[0].Copy || rows[0].State != store.StateUndone {
		t.Fatalf("history: %+v", rows)
	}
}

// A turn-off whose entry the user put back by hand, exactly as it was, is no longer in effect:
// its row and its copy go after the usual 30 days. An entry put back changed keeps the turn-off
// and its copy, the only way to the original.
func TestTurnOffPutBackByHandExpires(t *testing.T) {
	for _, tc := range []struct {
		name    string
		edit    func(orig string) string
		expires bool
	}{
		{"same", func(orig string) string { return orig }, true},
		{"reformatted", func(orig string) string { return strings.ReplaceAll(orig, "\n", "\r\n") }, true},
		{"changed", func(orig string) string {
			return strings.Replace(orig, "ghp_FIXTURE-SECRET-1", "ghp_FIXTURE-SECRET-2", 1)
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, path, orig := setup(t, claudeJSON)
			row := do(t, e, mustFind(t, e, "github"), actions.Off)
			if err := os.WriteFile(path, []byte(tc.edit(orig)), 0o600); err != nil {
				t.Fatal(err)
			}
			actions.Tidy(e)
			now := envtest.FixedNow.Add(31 * 24 * time.Hour)
			e.Now = func() time.Time { return now }
			actions.Tidy(e)
			rows := history(t, e)
			kept := slices.ContainsFunc(rows, func(r store.HistoryRow) bool { return r.ID == row.ID })
			if kept == tc.expires {
				t.Fatalf("row kept %v after 31 days: %+v", kept, rows)
			}
			if left := copiesLeft(t, e); (len(left) == 0) != tc.expires {
				t.Fatalf("copies left: %v", left)
			}
		})
	}
}

// An entry put back by hand and taken out again: the turn-off is in effect again and is kept.
func TestTurnOffPutBackAndGoneAgainIsKept(t *testing.T) {
	e, path, orig := setup(t, claudeJSON)
	row := do(t, e, mustFind(t, e, "github"), actions.Off)
	off := readFile(t, path)
	if err := os.WriteFile(path, []byte(orig), 0o600); err != nil {
		t.Fatal(err)
	}
	actions.Tidy(e)
	if err := os.WriteFile(path, []byte(off), 0o600); err != nil {
		t.Fatal(err)
	}
	actions.Tidy(e)
	now := envtest.FixedNow.Add(31 * 24 * time.Hour)
	e.Now = func() time.Time { return now }
	actions.Tidy(e)
	if rows := history(t, e); len(rows) != 1 || rows[0].ID != row.ID || rows[0].Back {
		t.Fatalf("history: %+v", rows)
	}
}

// A turn-off older than the retention whose entry the user puts back by hand is no longer in
// effect from that start on: its row and copy live the usual time from then, not expire in the
// same pass, so an entry back for one start and gone again still has its turn-off.
func TestTurnOffPutBackLateExpiresFromWhenSeenBack(t *testing.T) {
	e, path, orig := setup(t, claudeJSON)
	row := do(t, e, mustFind(t, e, "github"), actions.Off)
	off := readFile(t, path)
	now := envtest.FixedNow.Add(40 * 24 * time.Hour)
	e.Now = func() time.Time { return now }
	actions.Tidy(e)
	if rows := history(t, e); len(rows) != 1 {
		t.Fatalf("a turn-off in effect expired: %+v", rows)
	}
	if err := os.WriteFile(path, []byte(orig), 0o600); err != nil {
		t.Fatal(err)
	}
	actions.Tidy(e)
	rows := history(t, e)
	if len(rows) != 1 || rows[0].ID != row.ID || !rows[0].Back {
		t.Fatalf("seen back: %+v", rows)
	}
	if left := copiesLeft(t, e); len(left) != 1 {
		t.Fatalf("copies left when seen back: %v", left)
	}
	// Gone again at the next start: the turn-off is in effect again and is kept.
	if err := os.WriteFile(path, []byte(off), 0o600); err != nil {
		t.Fatal(err)
	}
	now = now.Add(24 * time.Hour)
	actions.Tidy(e)
	if rows := history(t, e); len(rows) != 1 || rows[0].Back {
		t.Fatalf("gone again: %+v", rows)
	}
	// Back again and left so: the row goes once the retention passed from then.
	if err := os.WriteFile(path, []byte(orig), 0o600); err != nil {
		t.Fatal(err)
	}
	actions.Tidy(e)
	now = now.Add(29 * 24 * time.Hour)
	actions.Tidy(e)
	if rows := history(t, e); len(rows) != 1 {
		t.Fatalf("expired before the retention from when it was seen back: %+v", rows)
	}
	now = now.Add(2 * 24 * time.Hour)
	actions.Tidy(e)
	if rows := history(t, e); len(rows) != 0 {
		t.Fatalf("kept past the retention from when it was seen back: %+v", rows)
	}
	if left := copiesLeft(t, e); len(left) != 0 {
		t.Fatalf("copies left: %v", left)
	}
}

// A turn-off whose settings file is gone (the app removed, the file deleted) cannot be put back,
// and purrmit does not create an app's settings file from one entry: the turn-off is no longer in
// effect, and its row and its copy (which may hold a key) expire the usual time after the file was
// first seen gone. A file back before that keeps the turn-off.
func TestTurnOffOfAGoneFileExpires(t *testing.T) {
	e, path, _ := setup(t, claudeJSON)
	row := do(t, e, mustFind(t, e, "github"), actions.Off)
	off := readFile(t, path)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	now := envtest.FixedNow.Add(10 * 24 * time.Hour)
	e.Now = func() time.Time { return now }
	actions.Tidy(e)
	if _, err := actions.PrepareUndo(e, row.ID, false); !errors.Is(err, actions.ErrNoFile) {
		t.Fatalf("restore into a gone file: %v", err)
	}
	// Back before the time is out: in effect again, and kept.
	if err := os.WriteFile(path, []byte(off), 0o600); err != nil {
		t.Fatal(err)
	}
	actions.Tidy(e)
	now = now.Add(60 * 24 * time.Hour)
	actions.Tidy(e)
	if rows := history(t, e); len(rows) != 1 || rows[0].ID != row.ID {
		t.Fatalf("a turn-off whose file came back: %+v", rows)
	}
	// Gone again and left so: kept for the retention from then, then gone with its copy.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	actions.Tidy(e)
	now = now.Add(29 * 24 * time.Hour)
	actions.Tidy(e)
	if rows := history(t, e); len(rows) != 1 {
		t.Fatalf("expired before the retention from when the file was seen gone: %+v", rows)
	}
	if left := copiesLeft(t, e); len(left) != 1 {
		t.Fatalf("copies before the retention: %v", left)
	}
	now = now.Add(2 * 24 * time.Hour)
	actions.Tidy(e)
	if rows := history(t, e); len(rows) != 0 {
		t.Fatalf("a turn-off of a gone file is kept for ever: %+v", rows)
	}
	if left := copiesLeft(t, e); len(left) != 0 {
		t.Fatalf("the copy with its key stays: %v", left)
	}
}

// While its file is gone, the turned-off record is still listed and «Прибрати» takes it away with
// no file to write: the user need not wait for the row to expire.
func TestTurnOffOfAGoneFileCanBeRemoved(t *testing.T) {
	e, path, _ := setup(t, claudeJSON)
	do(t, e, mustFind(t, e, "github"), actions.Off)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	actions.Tidy(e)
	x := mustFind(t, e, "github")
	if x.State != model.StateDisabledByPurrmit || !slices.Contains(actions.Offered(e, x), actions.Remove) {
		t.Fatalf("listed %v, offered %v", x.State, actions.Offered(e, x))
	}
	row := do(t, e, x, actions.Remove)
	if !row.FromOff {
		t.Fatalf("row %+v", row)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a settings file was created: %v", err)
	}
}

// What the next start still has to delete is counted for `doctor`: a copy no row keeps any more.
func TestLeftoversCountWhatWaitsForDeletion(t *testing.T) {
	e, _, _ := setup(t, claudeJSON)
	row := do(t, e, mustFind(t, e, "github"), actions.Remove)
	if n := actions.Leftovers(e); n != 0 {
		t.Fatalf("leftovers of a kept removal: %d", n)
	}
	copyData := []byte(readFile(t, filepath.Join(e.StateDir(), "copies", row.ID)))
	undo(t, e, row.ID, false)
	if err := os.WriteFile(filepath.Join(e.StateDir(), "copies", row.ID), copyData, 0o600); err != nil {
		t.Fatal(err)
	}
	orphan := filepath.Join(e.StateDir(), "moved", "abandoned", "notes")
	if err := os.MkdirAll(orphan, 0o700); err != nil {
		t.Fatal(err)
	}
	ageMoved(t, filepath.Dir(orphan), 31*24*time.Hour)
	// The folder no row names is not waiting for a delete: no start deletes it.
	if n := actions.Leftovers(e); n != 1 {
		t.Fatalf("leftovers: %d", n)
	}
	actions.Tidy(e)
	if n := actions.Leftovers(e); n != 0 {
		t.Fatalf("leftovers after the cleanup: %d", n)
	}
	if _, err := os.Stat(orphan); err != nil {
		t.Fatalf("a folder no row names was deleted: %v", err)
	}
}
