package store_test

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/store"
)

// putCopy writes a copy file by hand, as one a delete failed to take away, with the given time.
func putCopy(t *testing.T, path string, stamp time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("entry with FIXTURE-SECRET"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}
}

// The copy of a row that keeps none (an undone change whose delete failed) goes at the next
// cleanup, however young the file. A copy no row names (its row lost, or never written) is never
// deleted by a cleanup, however old: it is listed for the user instead.
func TestCopiesThatShouldBeGoneAreDeletedAtTheNextCleanup(t *testing.T) {
	now := envtest.FixedNow
	e := historyClock(t, &now)
	row := addHistory(t, e, store.HistoryRow{Action: store.ActionOff, How: store.HowTakeOut}, []byte("entry"))
	if err := store.Confirm(e, row.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.MarkUndone(e, row.ID); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(e.StateDir(), "copies")
	undone := filepath.Join(dir, row.ID)
	putCopy(t, undone, now)
	rowless := filepath.Join(dir, "lost-row")
	putCopy(t, rowless, now.Add(-400*24*time.Hour))
	inFlight := filepath.Join(dir, "in-flight")
	putCopy(t, inFlight, now)

	if n, err := store.Leftovers(e); err != nil || n != 1 {
		t.Fatalf("leftovers before the cleanup: %d, %v", n, err)
	}
	if err := store.Prune(e); err != nil {
		t.Fatal(err)
	}
	assertHistoryFileMissing(t, e, undone)
	for _, kept := range []string{rowless, inFlight} {
		if _, err := os.Stat(kept); err != nil {
			t.Fatalf("a copy no row names was deleted: %v", err)
		}
	}
	if n, err := store.Leftovers(e); err != nil || n != 0 {
		t.Fatalf("leftovers after the cleanup: %d, %v", n, err)
	}
	unnamed, err := store.UnnamedCopies(e)
	if err != nil || !slices.Equal(unnamed, []string{inFlight, rowless}) {
		t.Fatalf("copies no row names: %v, %v", unnamed, err)
	}
}

// A copy the system refuses to delete is counted until it goes, and its delete is tried again.
func TestACopyThatCannotBeDeletedIsCounted(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("folder permissions do not stop a delete here")
	}
	now := envtest.FixedNow
	e := historyClock(t, &now)
	row := addHistory(t, e, store.HistoryRow{Action: store.ActionRemove, How: store.HowTakeOut}, []byte("entry"))
	if err := store.Confirm(e, row.ID); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(e.StateDir(), "copies")
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if err := store.MarkUndone(e, row.ID); err != nil {
		t.Fatal(err)
	}
	if n, err := store.Leftovers(e); err != nil || n != 1 {
		t.Fatalf("leftovers: %d, %v", n, err)
	}
	if err := store.Prune(e); err == nil {
		t.Fatal("a failed delete is not reported")
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := store.Prune(e); err != nil {
		t.Fatal(err)
	}
	assertHistoryFileMissing(t, e, filepath.Join(dir, row.ID))
}

// Reconcile settles rows the actions package found out about: an undone row's copy that an older
// build kept goes, and a turn-off whose entry is back in its file by hand expires like any other
// row (back again unset when the entry is gone again).
func TestReconcileDropsCopiesAndEndsTurnOffs(t *testing.T) {
	now := envtest.FixedNow
	e := historyClock(t, &now)
	off := addHistory(t, e, store.HistoryRow{Action: store.ActionOff, How: store.HowTakeOut}, []byte("entry"))
	other := addHistory(t, e, store.HistoryRow{Action: store.ActionOff, How: store.HowTakeOut}, []byte("entry"))
	undone := addHistory(t, e, store.HistoryRow{Action: store.ActionOff, How: store.HowTakeOut}, []byte("entry"))
	for _, id := range []string{off.ID, other.ID, undone.ID} {
		if err := store.Confirm(e, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.MarkUndoneKeepingCopy(e, undone.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.Reconcile(e, map[string]bool{off.ID: true, other.ID: true}, nil, []string{undone.ID, off.ID}); err != nil {
		t.Fatal(err)
	}
	if err := store.Reconcile(e, map[string]bool{other.ID: false}, nil, nil); err != nil {
		t.Fatal(err)
	}
	h := loadHistory(t, e)
	if len(h.Rows) != 3 || !h.Rows[0].Back || h.Rows[1].Back || h.Rows[2].Copy || !h.Rows[0].Copy {
		t.Fatalf("rows: %+v", h.Rows)
	}
	assertHistoryFileMissing(t, e, filepath.Join(e.StateDir(), "copies", undone.ID))
	now = now.Add(31 * 24 * time.Hour)
	if err := store.Prune(e); err != nil {
		t.Fatal(err)
	}
	h = loadHistory(t, e)
	if len(h.Rows) != 1 || h.Rows[0].ID != other.ID {
		t.Fatalf("rows after 31 days: %+v", h.Rows)
	}
	assertHistoryFileMissing(t, e, filepath.Join(e.StateDir(), "copies", off.ID))
}

// An expired row whose copy cannot be deleted stays in history.json, out of every list, and names
// its copy until the delete succeeds: the copy is never one no row names.
func TestAnExpiredRowNamesItsCopyUntilItIsDeleted(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("folder permissions do not stop a delete here")
	}
	now := envtest.FixedNow
	e := historyClock(t, &now)
	row := addHistory(t, e, store.HistoryRow{Action: store.ActionRemove, How: store.HowTakeOut}, []byte("entry"))
	if err := store.Confirm(e, row.ID); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(e.StateDir(), "copies")
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	now = now.Add(store.HistoryRetention + time.Hour)
	if err := store.Prune(e); err == nil {
		t.Fatal("a failed delete is not reported")
	}
	if h := loadHistory(t, e); len(h.Rows) != 0 {
		t.Fatalf("an expired row is listed: %+v", h.Rows)
	}
	if n, err := store.Leftovers(e); err != nil || n != 1 {
		t.Fatalf("leftovers: %d, %v", n, err)
	}
	if unnamed, err := store.UnnamedCopies(e); err != nil || len(unnamed) != 0 {
		t.Fatalf("the copy of an expired row counts as one no row names: %v, %v", unnamed, err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := store.Prune(e); err != nil {
		t.Fatal(err)
	}
	assertHistoryFileMissing(t, e, filepath.Join(dir, row.ID))
	if h, err := store.LoadKeptHistory(e); err != nil || len(h.Gone) != 0 {
		t.Fatalf("the row stays after its copy went: %+v, %v", h, err)
	}
}

// A row that holds a folder (a skill moved away) keeps its copy past its expiry, whatever change
// lets it go, until the caller deleted the folder the copy names and calls ForgetGone.
func TestAnExpiredRowThatHoldsAFolderWaitsForItsFolder(t *testing.T) {
	now := envtest.FixedNow
	e := historyClock(t, &now)
	row := addHistory(t, e, store.HistoryRow{Action: store.ActionRemove, How: store.HowMove}, []byte("names a folder"))
	if err := store.Confirm(e, row.ID); err != nil {
		t.Fatal(err)
	}
	now = now.Add(store.HistoryRetention + time.Hour)
	// An unrelated change lets the row go.
	addHistory(t, e, store.HistoryRow{Action: store.ActionOff, How: store.HowTakeOut}, nil)
	if h := loadHistory(t, e); len(h.Rows) != 1 {
		t.Fatalf("rows: %+v", h.Rows)
	}
	gone, err := store.GoneRows(e)
	if err != nil || len(gone) != 1 || gone[0].ID != row.ID {
		t.Fatalf("rows let go of that hold a folder: %+v, %v", gone, err)
	}
	if data, err := store.ReadGoneCopy(e, row.ID); err != nil || string(data) != "names a folder" {
		t.Fatalf("copy: %q, %v", data, err)
	}
	if err := store.Prune(e); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ReadGoneCopy(e, row.ID); err != nil {
		t.Fatalf("a cleanup deleted the copy of a row that holds a folder: %v", err)
	}
	if err := store.ForgetGone(e, row.ID); err != nil {
		t.Fatal(err)
	}
	assertHistoryFileMissing(t, e, filepath.Join(e.StateDir(), "copies", row.ID))
	if gone, err := store.GoneRows(e); err != nil || len(gone) != 0 {
		t.Fatalf("after ForgetGone: %+v, %v", gone, err)
	}
}
