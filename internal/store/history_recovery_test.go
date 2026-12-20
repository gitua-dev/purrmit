package store_test

import (
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/store"
)

// A row left pending by a window that stopped after writing the settings
// is listed as done once pendingSettle passed, keeps its copy and can be undone; a fresh pending
// row (a write in flight) stays out.
func TestHistoryPendingSettles(t *testing.T) {
	now := envtest.FixedNow
	e := historyClock(t, &now)
	row := addHistory(t, e, store.HistoryRow{Name: "left"}, []byte("copy"))
	if h := loadHistory(t, e); h.Rows[0].State != store.StatePending {
		t.Fatalf("a fresh pending row reads %q", h.Rows[0].State)
	}
	now = now.Add(2 * time.Minute)
	h := loadHistory(t, e)
	if len(h.Rows) != 1 || h.Rows[0].State != store.StateDone {
		t.Fatalf("a stale pending row reads %+v, want done", h.Rows)
	}
	checkHistoryCopy(t, e, row.ID, []byte("copy"))
	// A prune (and any change) keeps it and its copy.
	if err := store.Prune(e); err != nil {
		t.Fatal(err)
	}
	checkHistoryCopy(t, e, row.ID, []byte("copy"))
	// The window that stood still confirms late: accepted.
	if err := store.Confirm(e, row.ID); err != nil {
		t.Fatalf("a late confirm: %v", err)
	}
	if err := store.MarkUndone(e, row.ID); err != nil {
		t.Fatalf("undo of a settled row: %v", err)
	}
}
