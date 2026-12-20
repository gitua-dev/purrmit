package actions_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/actions"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/writer"
)

// movedFolder is where a turned-off skill lies now.
func movedFolder(t *testing.T, e *env.Env, name string) string {
	t.Helper()
	x := skill(t, e, name)
	if x == nil || x.State != model.StateDisabledByPurrmit {
		t.Fatalf("not turned off: %+v", x)
	}
	return filepath.Dir(x.File)
}

// The start-up cleanup holds the lock a change takes for its whole run: a skill another window
// turns off while the cleanup is between reading the history and listing the moved folders is
// not deleted as a folder no row names.
func TestTidyDoesNotDeleteASkillTurnedOffMeanwhile(t *testing.T) {
	e, _ := skillHome(t)
	// The state folder and its history exist, as after any earlier change.
	if err := os.MkdirAll(filepath.Join(e.StateDir(), "moved"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeEmptyHistory(t, e)
	c, err := actions.Prepare(e, skill(t, e, "notes"), actions.Off)
	if err != nil {
		t.Fatal(err)
	}
	applied := make(chan error, 1)
	var first atomic.Bool
	restore := actions.PauseSweep(func() {
		if !first.CompareAndSwap(false, true) {
			return
		}
		go func() {
			_, err := c.Apply(e)
			applied <- err
		}()
		// The other window gets its chance; with the lock held it waits for the cleanup.
		select {
		case err := <-applied:
			applied <- err
		case <-time.After(300 * time.Millisecond):
		}
	})
	defer restore()
	actions.Tidy(e)
	if err := <-applied; err != nil {
		t.Fatalf("turning off next to the cleanup: %v", err)
	}
	x := skill(t, e, "notes")
	if x == nil || x.State != model.StateDisabledByPurrmit {
		t.Fatalf("turned off: %+v", x)
	}
	if _, err := os.Stat(filepath.Join(x.File)); err != nil {
		t.Fatalf("the moved skill was deleted: %v", err)
	}
}

// A cleanup that cannot have the lock (another window is changing something) deletes nothing,
// also not the folder of a removal whose row expired; the next one deletes it.
func TestTidyWithTheLockBusyDeletesNothing(t *testing.T) {
	e, _ := skillHome(t)
	do(t, e, skill(t, e, "notes"), actions.Remove)
	entries, err := os.ReadDir(filepath.Join(e.StateDir(), "moved"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("moved: %v, %v", entries, err)
	}
	moved := filepath.Join(e.StateDir(), "moved", entries[0].Name())
	e.Now = func() time.Time { return envtest.FixedNow.Add(31 * 24 * time.Hour) }
	other, err := e.TryLockFile(filepath.Join(e.StateDir(), ".actions.lock"))
	if err != nil {
		t.Fatal(err)
	}
	actions.Tidy(e)
	if _, err := os.Stat(moved); err != nil {
		t.Fatalf("deleted under another window's lock: %v", err)
	}
	if err := other.Unlock(); err != nil {
		t.Fatal(err)
	}
	actions.Tidy(e)
	if _, err := os.Stat(moved); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the folder of an expired removal is kept: %v", err)
	}
	if n := actions.Leftovers(e); n != 0 {
		t.Fatalf("leftovers: %d", n)
	}
}

// Putting a skill back checks what it moves the way turning it off does: the stored folder
// replaced by a file (a sync of the state folder) is not moved into the app, whether it changed
// before the question or while it was open.
func TestRestoreRefusesAStoredFolderThatBecameAFile(t *testing.T) {
	for _, when := range []string{"before", "during"} {
		t.Run(when, func(t *testing.T) {
			e, dir := skillHome(t)
			row := do(t, e, skill(t, e, "notes"), actions.Off)
			stored := filepath.Join(movedFolder(t, e, "notes"), "notes")
			replace := func() {
				t.Helper()
				if err := os.RemoveAll(stored); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(stored, []byte("not a skill"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if when == "before" {
				replace()
				if _, err := actions.PrepareUndo(e, row.ID, false); !errors.Is(err, actions.ErrNoCopy) {
					t.Fatalf("prepare: %v", err)
				}
			} else {
				c, err := actions.PrepareUndo(e, row.ID, false)
				if err != nil {
					t.Fatal(err)
				}
				replace()
				if _, err := c.Apply(e); !errors.Is(err, writer.ErrChanged) {
					t.Fatalf("apply: %v", err)
				}
			}
			if _, err := os.Lstat(dir); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("something was put in the app's folder: %v", err)
			}
		})
	}
}

// purrmit's folder of moved skills that is a link, or a token folder in it that is one, leads a
// move somewhere else: neither turning off nor putting back goes through it.
func TestMoveRefusesARedirectedStateFolder(t *testing.T) {
	for _, which := range []string{"moved", "token"} {
		t.Run(which, func(t *testing.T) {
			e, dir := skillHome(t)
			row := do(t, e, skill(t, e, "notes"), actions.Off)
			token := movedFolder(t, e, "notes")
			redirected := token
			if which == "moved" {
				redirected = filepath.Dir(token)
			}
			// The same content elsewhere, and the state folder pointing there.
			elsewhere := filepath.Join(e.Home, "elsewhere")
			if err := os.Rename(redirected, elsewhere); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(elsewhere, redirected); err != nil {
				t.Skip("no symbolic links here:", err)
			}
			if c, err := actions.PrepareUndo(e, row.ID, false); err == nil {
				if _, err := c.Apply(e); !errors.Is(err, writer.ErrLink) {
					t.Fatalf("put back through a redirected state folder: %v", err)
				}
			} else if !errors.Is(err, writer.ErrLink) {
				t.Fatalf("prepare: %v", err)
			}
			if _, err := os.Lstat(dir); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("put back from a redirected folder: %v", err)
			}
			if which != "moved" {
				return
			}
			// A second skill is not turned off into the redirected folder.
			other := filepath.Join(e.Home, ".claude", "skills", "other")
			if err := os.MkdirAll(other, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(other, "SKILL.md"), []byte(skillMD), 0o600); err != nil {
				t.Fatal(err)
			}
			if c, err := actions.Prepare(e, skill(t, e, "other"), actions.Off); err == nil {
				if _, err := c.Apply(e); !errors.Is(err, writer.ErrLink) {
					t.Fatalf("turned off into a redirected folder: %v", err)
				}
			}
			if _, err := os.Stat(filepath.Join(other, "SKILL.md")); err != nil {
				t.Fatalf("the skill left its folder: %v", err)
			}
		})
	}
}

// The folder of moved skills is readable by the user alone; one opened to others is not used.
func TestMoveRefusesAStateFolderOpenToOthers(t *testing.T) {
	e, dir := skillHome(t)
	row := do(t, e, skill(t, e, "notes"), actions.Off)
	if err := os.Chmod(filepath.Join(e.StateDir(), "moved"), 0o755); err != nil {
		t.Fatal(err)
	}
	if c, err := actions.PrepareUndo(e, row.ID, false); err == nil {
		if _, err := c.Apply(e); !errors.Is(err, writer.ErrUnsafe) {
			t.Fatalf("put back from a folder open to others: %v", err)
		}
	} else if !errors.Is(err, writer.ErrUnsafe) {
		t.Fatalf("prepare: %v", err)
	}
	if _, err := os.Lstat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("put back: %v", err)
	}
}

// A skill folder with more entries than purrmit lists cannot be bound to what the question was
// about (a change past the limit would go unseen): it is not moved.
func TestSkillWithTooManyEntriesIsNotMoved(t *testing.T) {
	e, dir := skillHome(t)
	many := filepath.Join(dir, "many")
	if err := os.MkdirAll(many, 0o700); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for w := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := w; i < 5001; i += 8 {
				if err := os.WriteFile(filepath.Join(many, fmt.Sprintf("f%04d", i)), nil, 0o600); err != nil {
					errs <- err
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	x := skill(t, e, "notes")
	if _, err := actions.Prepare(e, x, actions.Off); !errors.Is(err, actions.ErrNotOffered) {
		t.Fatalf("prepare: %v", err)
	}
	for _, a := range actions.Offered(e, x) {
		if a == actions.Off || a == actions.Remove {
			t.Fatalf("offered %v", a)
		}
	}
	if !strings.HasPrefix(x.File, e.Home) {
		t.Fatalf("listed at %s", x.File)
	}
	if h := history(t, e); len(h) != 0 {
		t.Fatalf("history: %+v", h)
	}
}
