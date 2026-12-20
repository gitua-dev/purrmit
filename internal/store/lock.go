package store

import (
	"errors"
	"path/filepath"
	"time"

	"github.com/gitua-dev/purrmit/internal/env"
)

// Two windows of purrmit may write the same state file at once. A write that reads the file,
// merges and replaces it holds a lock next to it for that whole time, so the other window's merge
// starts from this one's result.
//
// The lock is the system's own lock of an open file (env.TryLockFile: flock on Unix, LockFileEx
// on Windows), held from before the read to after the replace. The system lets it go when its
// holder ends, so a window that died leaves no lock behind and nothing is ever taken over: a
// window that stands still while holding it (a stopped process, a long pause) keeps it, and the
// other windows wait or give up. No holder can lose its lock while it writes, so a write never
// commits over a newer one.
const (
	lockWait = 2 * time.Second
	lockStep = 5 * time.Millisecond
)

// sleep and wallNow are the real clock: the lock is about other processes, never about the
// environment's own (possibly fixed) time.
var (
	sleep   = time.Sleep
	wallNow = time.Now
)

// ErrBusy: another window of purrmit holds the lock of a change and did not let it go within
// lockWait. Nothing was written; the user tries again.
var ErrBusy = errors.New("store: another purrmit window is writing")

// Locked runs fn holding the lock of the state file name ("seen.json"). When the lock cannot be
// had within lockWait, fn runs anyway: a write of what was seen is never given up for a lock, at
// the worst it is the plain replace it was before.
func Locked(e *env.Env, name string, fn func() error) error {
	held, _, err := acquire(e, name)
	if err != nil {
		return err
	}
	if held != nil {
		defer func() { _ = held.Unlock() }()
	}
	return fn()
}

// LockedStrict runs fn only while it holds the lock: a change of a user's settings and the
// history of changes never run side by side with another window's (a lost history row is a copy
// nobody can put back). ErrBusy when the lock cannot be had.
func LockedStrict(e *env.Env, name string, fn func() error) error {
	held, cause, err := acquire(e, name)
	if err != nil {
		return err
	}
	if held == nil {
		if cause != nil {
			return cause
		}
		return ErrBusy
	}
	defer func() { _ = held.Unlock() }()
	return fn()
}

// lockPath is the file whose system lock guards the state file name.
func lockPath(e *env.Env, name string) string {
	return filepath.Join(e.StateDir(), "."+name+".lock")
}

// acquire takes the lock of name, or returns nil when it was not had: in time, or because the
// lock file could not be opened (cause).
func acquire(e *env.Env, name string) (held *env.FileLock, cause, err error) {
	if err := e.MkdirAll(e.StateDir(), 0o700); err != nil {
		return nil, nil, err
	}
	lock := lockPath(e, name)
	for deadline := wallNow().Add(lockWait); ; {
		l, err := e.TryLockFile(lock)
		if err == nil {
			return l, nil, nil
		}
		if !errors.Is(err, env.ErrLockBusy) {
			return nil, err, nil
		}
		if !wallNow().Before(deadline) {
			return nil, nil, nil
		}
		sleep(lockStep)
	}
}
