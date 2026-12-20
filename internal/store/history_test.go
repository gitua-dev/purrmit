package store_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/store"
)

func TestHistoryRoundTrip(t *testing.T) {
	for _, goos := range []string{"linux", "darwin", "windows"} {
		t.Run(goos, func(t *testing.T) {
			e := envtest.Home(t, "claude-code-secrets", envtest.OS(goos))
			if h := loadHistory(t, e); h.Schema != 1 || len(h.Rows) != 0 || e.Exists(e.StateDir()) {
				t.Fatal("loading fresh history must return an empty history without creating files")
			}
			path := filepath.Join(e.Home, ".claude.json")
			doc, err := formats.Parse(readHistoryTestFile(t, e, path), formats.JSON)
			if err != nil {
				t.Fatal("could not parse the Claude Code fixture")
			}
			entry := doc.Root.Path("mcpServers", "github")
			if entry == nil {
				t.Fatal("fixture is missing the GitHub server entry")
			}
			data := doc.Source[entry.Start:entry.End]
			if !bytes.Contains(data, []byte(envtest.SecretMarker)) {
				t.Fatal("fixture entry must contain a secret marker")
			}
			row := store.HistoryRow{
				App: "claude-code", Kind: "server", Name: "github", Scope: "user",
				Project: e.Home, File: path, Action: store.ActionOff, How: store.HowTakeOut,
				Digest: store.CheckedDigest("entry removed"),
			}
			pending := addHistory(t, e, row, data)
			row.ID, row.Time, row.State, row.Copy = pending.ID, e.Now(), store.StatePending, true
			if pending != row {
				t.Fatal("pending row did not preserve metadata or assign store fields")
			}
			checkHistoryCopy(t, e, pending.ID, data)
			if err := store.Confirm(e, pending.ID); err != nil {
				t.Fatal(err)
			}
			row.State = store.StateDone
			if h := loadHistory(t, e); !reflect.DeepEqual(h.Rows, []store.HistoryRow{row}) {
				t.Fatal("confirmed history did not round-trip")
			}
			historyPath := filepath.Join(e.StateDir(), "history.json")
			disk := readHistoryTestFile(t, e, historyPath)
			if strings.Contains(string(disk), envtest.SecretMarker) {
				t.Fatal("history.json contains copy bytes")
			}
			var envelope struct {
				Schema int
				Rows   []map[string]json.RawMessage
			}
			if err := json.Unmarshal(disk, &envelope); err != nil || envelope.Schema != 1 || len(envelope.Rows) != 1 {
				t.Fatal("history.json has the wrong envelope")
			}
			fields := []string{"id", "time", "app", "kind", "name", "scope", "project", "file", "action", "how", "digest", "copy", "state"}
			if len(envelope.Rows[0]) != len(fields) {
				t.Fatal("history row has the wrong number of fields")
			}
			for _, key := range fields {
				if _, ok := envelope.Rows[0][key]; !ok {
					t.Errorf("history row is missing %q", key)
				}
			}
			if runtime.GOOS != "windows" && goos != "windows" {
				copiesDir := filepath.Join(e.StateDir(), "copies")
				modes := map[string]fs.FileMode{
					e.StateDir(): 0o700, copiesDir: 0o700,
					historyPath: 0o600, filepath.Join(copiesDir, row.ID): 0o600,
				}
				for file, mode := range modes {
					info, err := e.Stat(file)
					if err != nil || info.Mode().Perm() != mode {
						t.Errorf("wrong permissions for %s, want %o (stat error %v)", filepath.Base(file), mode, err)
					}
				}
			}
		})
	}
}

func TestHistoryTransitions(t *testing.T) {
	now := envtest.FixedNow
	e := historyClock(t, &now)
	pending := addHistory(t, e, store.HistoryRow{}, []byte{})
	path := filepath.Join(e.StateDir(), "history.json")
	assertRejected := func(transition func(*env.Env, string) error, id string, want error) {
		t.Helper()
		before := readHistoryTestFile(t, e, path)
		if err := transition(e, id); err == nil || (want != nil && !errors.Is(err, want)) {
			t.Fatalf("rejected transition returned %v, want error %v", err, want)
		}
		if !bytes.Equal(readHistoryTestFile(t, e, path), before) {
			t.Fatal("rejected transition changed history.json")
		}
	}
	for _, change := range []func(*env.Env, string) error{store.Confirm, store.Drop, store.MarkUndone} {
		assertRejected(change, "missing", store.ErrNoSuchChange)
	}
	assertRejected(store.MarkUndone, pending.ID, nil)
	if err := store.Confirm(e, pending.ID); err != nil {
		t.Fatal(err)
	}
	// A second confirm finds the row done (a pending row may have settled meanwhile): accepted,
	// nothing changes.
	before := readHistoryTestFile(t, e, path)
	if err := store.Confirm(e, pending.ID); err != nil {
		t.Fatalf("confirm of a done row: %v", err)
	}
	if !bytes.Equal(readHistoryTestFile(t, e, path), before) {
		t.Fatal("a second confirm changed history.json")
	}
	now = now.Add(time.Minute)
	if err := store.MarkUndone(e, pending.ID); err != nil {
		t.Fatal(err)
	}
	h := loadHistory(t, e)
	if len(h.Rows) != 1 || h.Rows[0].State != store.StateUndone || h.Rows[0].UndoneAt == nil || !h.Rows[0].UndoneAt.Equal(now) {
		t.Fatal("undone change did not retain its row and time")
	}
	if !bytes.Contains(readHistoryTestFile(t, e, path), []byte(`"undone_at"`)) {
		t.Fatal("undone change did not persist undone_at")
	}
	// The copy served the undo: it is gone with it, the row stays.
	assertHistoryFileMissing(t, e, filepath.Join(e.StateDir(), "copies", pending.ID))
	if h.Rows[0].Copy {
		t.Fatal("an undone row still claims a copy")
	}
	assertRejected(store.MarkUndone, pending.ID, nil)

	failed := addHistory(t, e, store.HistoryRow{}, []byte("copy"))
	if err := store.Drop(e, failed.ID); err != nil {
		t.Fatal(err)
	}
	if h := loadHistory(t, e); len(h.Rows) != 1 || h.Rows[0].ID != pending.ID {
		t.Fatal("drop removed the wrong rows")
	}
	assertHistoryFileMissing(t, e, filepath.Join(e.StateDir(), "copies", failed.ID))
	if _, err := store.ReadCopy(e, failed.ID); !errors.Is(err, store.ErrNoSuchChange) {
		t.Fatalf("reading a dropped copy: %v", err)
	}
}

func TestHistoryPrune(t *testing.T) {
	for _, automatic := range []bool{false, true} {
		name := "explicit"
		if automatic {
			name = "on write"
		}
		t.Run(name, func(t *testing.T) {
			const day = 24 * time.Hour
			end := envtest.FixedNow
			now := end.Add(-29 * day)
			e := historyClock(t, &now)
			data := []byte("copy")
			retained := addHistory(t, e, store.HistoryRow{}, data)
			now = end.Add(-31 * day)
			expired := addHistory(t, e, store.HistoryRow{}, data)
			now = end.Add(-30 * day)
			boundary := addHistory(t, e, store.HistoryRow{}, nil)
			now = end
			dir := filepath.Join(e.StateDir(), "copies")
			oldOrphan, freshOrphan := filepath.Join(dir, "old-orphan"), filepath.Join(dir, "fresh-orphan")
			for path, stamp := range map[string]time.Time{oldOrphan: now.Add(-2 * time.Minute), freshOrphan: now} {
				if err := e.WriteFileAtomic(path, data, 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.Chtimes(path, stamp, stamp); err != nil {
					t.Fatal(err)
				}
			}
			h := loadHistory(t, e)
			if len(h.Rows) != 2 || h.Rows[0].ID != boundary.ID || h.Rows[1].ID != retained.ID {
				t.Fatal("load did not filter and sort history")
			}
			if _, err := store.ReadCopy(e, expired.ID); !errors.Is(err, store.ErrNoSuchChange) {
				t.Fatalf("reading an expired copy: %v", err)
			}
			expiredCopy := filepath.Join(dir, expired.ID)
			if !e.Exists(expiredCopy) {
				t.Fatal("read-only load removed a copy")
			}
			if automatic {
				if err := store.Confirm(e, retained.ID); err != nil {
					t.Fatal(err)
				}
			} else if err := store.Prune(e); err != nil {
				t.Fatal(err)
			}
			now = end.Add(-2 * day)
			if h := loadHistory(t, e); len(h.Rows) != 2 {
				t.Fatal("expired row remained on disk after pruning")
			}
			assertHistoryFileMissing(t, e, expiredCopy)
			checkHistoryCopy(t, e, retained.ID, data)
			// A copy no row names is never deleted by a cleanup, however old.
			for _, orphan := range []string{oldOrphan, freshOrphan} {
				if !bytes.Equal(readHistoryTestFile(t, e, orphan), data) {
					t.Fatalf("%s was changed", filepath.Base(orphan))
				}
			}
		})
	}
}

func TestHistoryRejectsUnreadableState(t *testing.T) {
	for _, tc := range []struct {
		name string
		data string
		want error
	}{
		{name: "damaged", data: `{"schema":1,"rows":[`},
		{name: "missing schema", data: `{"rows":[]}`},
		{name: "invalid row id", data: `{"schema":1,"rows":[{"id":"../other-file"}]}`},
		{name: "newer", data: `{"schema":2,"rows":{"changed-format":true}}`, want: store.ErrNewerState},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := envtest.Home(t, "")
			path := filepath.Join(e.StateDir(), "history.json")
			if err := e.MkdirAll(e.StateDir(), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := e.WriteFileAtomic(path, []byte(tc.data), 0o600); err != nil {
				t.Fatal(err)
			}
			_, loadErr := store.LoadHistory(e)
			_, addErr := store.AddPending(e, store.HistoryRow{}, []byte("copy"))
			for _, err := range []error{
				loadErr, addErr, store.Confirm(e, "missing"), store.MarkUndone(e, "missing"),
				store.Drop(e, "missing"), store.Prune(e),
			} {
				if err == nil || (tc.want != nil && !errors.Is(err, tc.want)) {
					t.Fatalf("expected a read error (%v), got %v", tc.want, err)
				}
			}
			if !bytes.Equal(readHistoryTestFile(t, e, path), []byte(tc.data)) || e.Exists(filepath.Join(e.StateDir(), "copies")) {
				t.Fatal("a failed history read changed state")
			}
		})
	}
}

func TestHistoryCopyWriteOrdering(t *testing.T) {
	now := envtest.FixedNow
	e := historyClock(t, &now)
	dir := filepath.Join(e.StateDir(), "copies")
	if err := e.MkdirAll(e.StateDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := e.WriteFileAtomic(dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	data := []byte("copy")
	if _, err := store.AddPending(e, store.HistoryRow{}, data); err == nil {
		t.Fatal("recorded a row whose copy could not be written")
	}
	path := filepath.Join(e.StateDir(), "history.json")
	assertHistoryFileMissing(t, e, path)
	if err := e.Remove(dir); err != nil {
		t.Fatal(err)
	}

	// time.Time cannot encode this year in JSON. The failed row write takes its copy away again:
	// no cleanup deletes a copy no row names.
	now = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := store.AddPending(e, store.HistoryRow{}, data); err == nil {
		t.Fatal("recorded a row with an unencodable time")
	}
	assertHistoryFileMissing(t, e, path)
	copies, err := e.ReadDir(dir)
	if err != nil || len(copies) != 0 {
		t.Fatalf("failed history write left %d copies, want none (error %v)", len(copies), err)
	}
}

func TestHistoryConcurrentAdds(t *testing.T) {
	e := envtest.Home(t, "")
	var wg sync.WaitGroup
	const count = 20
	errs := make(chan error, count)
	for range count {
		wg.Go(func() {
			_, err := store.AddPending(e, store.HistoryRow{}, nil)
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if h := loadHistory(t, e); len(h.Rows) != count {
		t.Fatalf("got %d rows after concurrent adds, want %d", len(h.Rows), count)
	}
}

func TestHistoryIDs(t *testing.T) {
	e := envtest.Home(t, "")
	pattern := regexp.MustCompile(`^[a-z0-9-]+$`)
	ids := map[string]bool{}
	for range 1000 {
		row := addHistory(t, e, store.HistoryRow{}, nil)
		if !pattern.MatchString(row.ID) || ids[row.ID] {
			t.Fatalf("invalid or repeated ID %q", row.ID)
		}
		ids[row.ID] = true
	}
	if h := loadHistory(t, e); len(h.Rows) != len(ids) {
		t.Fatalf("stored %d rows for %d IDs", len(h.Rows), len(ids))
	}
}

func historyClock(t *testing.T, now *time.Time) *env.Env {
	t.Helper()
	return envtest.Home(t, "", func(o *env.Options) { o.Now = func() time.Time { return *now } })
}

func addHistory(t *testing.T, e *env.Env, row store.HistoryRow, data []byte) store.HistoryRow {
	t.Helper()
	pending, err := store.AddPending(e, row, data)
	if err != nil {
		t.Fatal(err)
	}
	return pending
}

func loadHistory(t *testing.T, e *env.Env) *store.History {
	t.Helper()
	h, err := store.LoadHistory(e)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func checkHistoryCopy(t *testing.T, e *env.Env, id string, data []byte) {
	t.Helper()
	got, err := store.ReadCopy(e, id)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("copy did not round-trip (read error %v)", err)
	}
}

func readHistoryTestFile(t *testing.T, e *env.Env, path string) []byte {
	t.Helper()
	data, err := e.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func assertHistoryFileMissing(t *testing.T, e *env.Env, path string) {
	t.Helper()
	if _, err := e.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("expected %s to be absent, stat error %v", filepath.Base(path), err)
	}
}

// A turn-off still in effect keeps its row and copy past the retention: the copy is the only way
// back. A removal, and a turn-off that was undone, go after the retention.
func TestTurnOffOutlivesRetention(t *testing.T) {
	now := envtest.FixedNow
	e := historyClock(t, &now)
	off := addHistory(t, e, store.HistoryRow{Action: store.ActionOff, How: store.HowTakeOut}, []byte("entry"))
	removed := addHistory(t, e, store.HistoryRow{Action: store.ActionRemove, How: store.HowTakeOut}, []byte("entry"))
	offUndone := addHistory(t, e, store.HistoryRow{Action: store.ActionOff, How: store.HowMove}, []byte("folder"))
	for _, id := range []string{off.ID, removed.ID, offUndone.ID} {
		if err := store.Confirm(e, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.MarkUndone(e, offUndone.ID); err != nil {
		t.Fatal(err)
	}
	now = now.Add(31 * 24 * time.Hour)
	if err := store.Prune(e); err != nil {
		t.Fatal(err)
	}
	h := loadHistory(t, e)
	if len(h.Rows) != 1 || h.Rows[0].ID != off.ID {
		t.Fatalf("rows after 31 days: %+v", h.Rows)
	}
	checkHistoryCopy(t, e, off.ID, []byte("entry"))
	for _, id := range []string{removed.ID, offUndone.ID} {
		assertHistoryFileMissing(t, e, filepath.Join(e.StateDir(), "copies", id))
	}
}
