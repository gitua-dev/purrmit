package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/store"
)

// `doctor` says how many saved copies wait for a delete the cleanup could not do yet, and says
// nothing when none wait. What no history row names (a moved folder whose row was lost) is not
// waiting for a delete: doctor says how many such leftovers there are and where they lie. It
// deletes nothing itself.
func TestDoctorCountsCopiesWaitingForDeletion(t *testing.T) {
	e := envtest.Home(t, "empty")
	if out := doctorOut(t, e, "en"); strings.Contains(out, "not deleted yet") || strings.Contains(out, "names:") {
		t.Fatalf("a line with nothing waiting:\n%s", out)
	}
	// A moved folder no row of a history on the disk names, older than a row is kept.
	orphan := filepath.Join(e.StateDir(), "moved", "abandoned", "notes")
	if err := os.MkdirAll(orphan, 0o700); err != nil {
		t.Fatal(err)
	}
	history := fmt.Sprintf("{\"schema\": %d, \"rows\": []}\n", store.SchemaVersion)
	if err := os.WriteFile(filepath.Join(e.StateDir(), "history.json"), []byte(history), 0o600); err != nil {
		t.Fatal(err)
	}
	old := envtest.FixedNow.Add(-store.HistoryRetention - time.Hour)
	if err := os.Chtimes(filepath.Dir(orphan), old, old); err != nil {
		t.Fatal(err)
	}
	en := doctorOut(t, e, "en")
	if strings.Contains(en, "not deleted yet") {
		t.Fatalf("a folder no row names counted as waiting for a delete:\n%s", en)
	}
	state := "~/.local/state/purrmit"
	if !strings.Contains(en, "Saved copies and moved folders that no row of the history of changes names: 1. purrmit does not delete them by itself; they are in "+state+".") {
		t.Fatalf("no leftovers line:\n%s", en)
	}
	if uk := doctorOut(t, e, "uk"); !strings.Contains(uk, "жоден запис історії змін: 1. purrmit сам їх не видаляє, вони лежать у "+state+".") {
		t.Fatalf("no leftovers line:\n%s", uk)
	}
	if _, err := os.Stat(orphan); err != nil {
		t.Fatalf("doctor deleted something: %v", err)
	}
}

// A copy a cleanup failed to delete is counted as waiting for the next start.
func TestDoctorCountsACopyWaitingForTheNextStart(t *testing.T) {
	e := envtest.Home(t, "empty")
	row, err := store.AddPending(e, store.HistoryRow{Action: store.ActionOff, How: store.HowTakeOut}, []byte("entry"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Confirm(e, row.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.MarkUndone(e, row.ID); err != nil {
		t.Fatal(err)
	}
	// The delete of the undone change's copy failed: it is there again.
	if err := os.WriteFile(filepath.Join(e.StateDir(), "copies", row.ID), []byte("entry"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out := doctorOut(t, e, "en"); !strings.Contains(out, "Saved copies no longer needed, not deleted yet: 1.") {
		t.Fatalf("no count:\n%s", out)
	}
	if out := doctorOut(t, e, "uk"); !strings.Contains(out, "ще не видалено: 1.") {
		t.Fatalf("no count:\n%s", out)
	}
}
