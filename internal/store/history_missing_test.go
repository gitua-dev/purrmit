package store_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/store"
)

// A history.json that is not there is not an empty history for deletion: the copies of turned-off
// entries (the only way back to them) stay when it is gone, through a prune and through a new
// change, and are not counted as waiting for deletion. Listing still reads it as empty.
func TestMissingHistoryDeletesNoCopy(t *testing.T) {
	now := envtest.FixedNow
	e := historyClock(t, &now)
	row := addHistory(t, e, store.HistoryRow{Action: store.ActionOff, How: store.HowTakeOut}, []byte("entry"))
	if err := store.Confirm(e, row.ID); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(e.StateDir(), "history.json")); err != nil {
		t.Fatal(err)
	}
	now = now.Add(400 * 24 * time.Hour)
	copyPath := filepath.Join(e.StateDir(), "copies", row.ID)

	if h := loadHistory(t, e); len(h.Rows) != 0 {
		t.Fatalf("rows of a missing history: %+v", h.Rows)
	}
	if _, err := store.LoadKeptHistory(e); !errors.Is(err, store.ErrNoHistory) {
		t.Fatalf("LoadKeptHistory of a missing history: %v", err)
	}
	if n, err := store.Leftovers(e); err != nil || n != 0 {
		t.Fatalf("leftovers of a missing history: %d, %v", n, err)
	}
	if err := store.Prune(e); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(copyPath); err != nil {
		t.Fatalf("a prune of a missing history deleted a copy: %v", err)
	}
	addHistory(t, e, store.HistoryRow{Action: store.ActionOff, How: store.HowTakeOut}, []byte("other"))
	if _, err := os.Stat(copyPath); err != nil {
		t.Fatalf("the first change after a missing history deleted a copy: %v", err)
	}
	// The new history names none of the copies before it: no later cleanup deletes them either.
	now = now.Add(time.Hour)
	if err := store.Prune(e); err != nil {
		t.Fatal(err)
	}
	addHistory(t, e, store.HistoryRow{Action: store.ActionOff, How: store.HowTakeOut}, []byte("third"))
	if _, err := os.Stat(copyPath); err != nil {
		t.Fatalf("a cleanup under the new history deleted a copy it does not name: %v", err)
	}
	if n, err := store.Leftovers(e); err != nil || n != 0 {
		t.Fatalf("a copy no row names counted as waiting for deletion: %d, %v", n, err)
	}
	unnamed, err := store.UnnamedCopies(e)
	if err != nil || len(unnamed) != 1 || unnamed[0] != copyPath {
		t.Fatalf("copies no row names: %v, %v", unnamed, err)
	}
	if err := store.RemoveUnnamedCopies(e, unnamed); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(copyPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the copy the user removed is still there: %v", err)
	}
}
