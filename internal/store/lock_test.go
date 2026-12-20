package store

import (
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
)

// fakeLockClock replaces the lock's clock with the real one plus an offset the test moves; a wait
// moves it by the step instead of sleeping.
func fakeLockClock(t *testing.T) *atomic.Int64 {
	t.Helper()
	var offset atomic.Int64
	realNow, realSleep := wallNow, sleep
	wallNow = func() time.Time { return realNow().Add(time.Duration(offset.Load())) }
	sleep = func(d time.Duration) { offset.Add(int64(d)) }
	t.Cleanup(func() { wallNow, sleep = realNow, realSleep })
	return &offset
}

// A window that read the history and then stood still for a long time (a stopped process, a
// machine asleep) still holds the lock when it goes on. Another window that tries to write
// meanwhile gets ErrBusy and writes nothing, so the first one's write never replaces a newer
// history: every write that reported success is in the history at the end.
func TestStaleHolderNeverCommitsOverANewerWrite(t *testing.T) {
	e := envtest.Home(t, "")
	offset := fakeLockClock(t)
	var second error
	var secondRow HistoryRow
	paused := false
	historyReadPause = func() {
		if paused {
			return
		}
		paused = true
		// The first writer stands still past any age a lock could be judged by.
		offset.Add(int64(time.Hour))
		done := make(chan struct{})
		go func() {
			defer close(done)
			secondRow, second = AddPending(e, HistoryRow{Action: ActionOff, How: HowTakeOut, Name: "second"}, nil)
		}()
		<-done
	}
	t.Cleanup(func() { historyReadPause = nil })

	firstRow, first := AddPending(e, HistoryRow{Action: ActionOff, How: HowTakeOut, Name: "first"}, nil)
	historyReadPause = nil
	h, err := LoadHistory(e)
	if err != nil {
		t.Fatal(err)
	}
	for name, w := range map[string]struct {
		row HistoryRow
		err error
	}{"first": {firstRow, first}, "second": {secondRow, second}} {
		if w.err != nil {
			continue
		}
		if historyRowIndex(h, w.row.ID) < 0 {
			t.Errorf("the %s write reported success and is not in the history", name)
		}
	}
	if first != nil {
		t.Fatalf("the holder of the lock failed: %v", first)
	}
	if !errors.Is(second, ErrBusy) {
		t.Fatalf("a window under another's lock: %v, want ErrBusy", second)
	}
}

// The lock is let go when its holder ends; the lock file stays (a file removed and created again
// would let two holders lock two files of one name), and the next window takes the lock at once.
func TestLockIsFreeOnceItsHolderLetsGo(t *testing.T) {
	e := envtest.Home(t, "")
	fakeLockClock(t)
	if err := LockedStrict(e, "history.json", func() error {
		if err := LockedStrict(e, "history.json", func() error { return nil }); !errors.Is(err, ErrBusy) {
			t.Errorf("a second holder: %v, want ErrBusy", err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(lockPath(e, "history.json")); err != nil {
		t.Fatalf("the lock file went: %v", err)
	}
	if err := LockedStrict(e, "history.json", func() error { return nil }); err != nil {
		t.Fatalf("after the holder let go: %v", err)
	}
}

// A lock file an older build or a window that died left behind, whatever its age and content, is
// no lock: only a living holder of the system's lock is.
func TestLockFileLeftBehindIsNoLock(t *testing.T) {
	e := envtest.Home(t, "")
	fakeLockClock(t)
	if err := e.MkdirAll(e.StateDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lockPath(e, "history.json"), []byte("token-of-a-dead-window"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := LockedStrict(e, "history.json", func() error { return nil }); err != nil {
		t.Fatalf("a lock file nobody holds: %v", err)
	}
}

// A link at the lock's place is refused, not followed: the lock never creates or opens a file
// elsewhere. Locked still runs its write; LockedStrict does not.
func TestLockRefusesALinkAtItsPlace(t *testing.T) {
	e := envtest.Home(t, "")
	fakeLockClock(t)
	if err := e.MkdirAll(e.StateDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(e.Home, "elsewhere")
	if err := os.Symlink(target, lockPath(e, "history.json")); err != nil {
		t.Skipf("no links here: %v", err)
	}
	ran := false
	if err := LockedStrict(e, "history.json", func() error { ran = true; return nil }); err == nil || ran {
		t.Fatalf("a strict write under a linked lock: ran %v, %v", ran, err)
	}
	if _, err := os.Lstat(target); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the lock created a file through the link: %v", err)
	}
	if err := Locked(e, "seen.json", func() error { ran = true; return nil }); err != nil || !ran {
		t.Fatalf("a plain write: ran %v, %v", ran, err)
	}
}

// A change to history always takes the lock. Under another window's lock it fails as busy and
// writes nothing; the soft lock of what was seen still runs.
func TestHistoryLockIsStrict(t *testing.T) {
	e := envtest.Home(t, "")
	fakeLockClock(t)
	first, err := AddPending(e, HistoryRow{Name: "first"}, []byte("copy"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(e.StateDir(), historyFile)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	other, err := e.TryLockFile(lockPath(e, historyFile))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AddPending(e, HistoryRow{Name: "second"}, []byte("other")); !errors.Is(err, ErrBusy) {
		t.Fatalf("add under another window's lock: %v, want ErrBusy", err)
	}
	if err := Confirm(e, first.ID); !errors.Is(err, ErrBusy) {
		t.Fatalf("confirm under another window's lock: %v, want ErrBusy", err)
	}
	if got, _ := os.ReadFile(path); string(got) != string(before) {
		t.Fatal("a busy change wrote history.json")
	}
	ran := false
	if err := Locked(e, historyFile, func() error { ran = true; return nil }); err != nil || !ran {
		t.Fatalf("the soft lock did not run: %v", err)
	}
	if err := other.Unlock(); err != nil {
		t.Fatal(err)
	}
	if err := Confirm(e, first.ID); err != nil {
		t.Fatalf("confirm once the lock is free: %v", err)
	}
}
