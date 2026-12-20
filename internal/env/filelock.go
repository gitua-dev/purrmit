package env

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// ErrLockBusy: another process, or another open of the same file in this one, holds the lock.
var ErrLockBusy = errors.New("env: the lock is held by another holder")

// errLockFileType: what is at a lock's place is not a plain file (a link, a folder).
var errLockFileType = errors.New("env: a lock file that is not a plain file")

// FileLock is an exclusive lock of the system on a file, held until Unlock or until the process
// ends: the system lets it go when its holder dies, so a lock is never left behind, and a holder
// that stands still (a stopped process, a long pause) keeps it for as long as it lives. Two opens
// of the same file conflict also inside one process (flock on Unix, LockFileEx on Windows: both
// lock per open file, not per process).
type FileLock struct {
	f *os.File
}

// TryLockFile takes the lock of the file at path without waiting, creating the file when it is
// not there. ErrLockBusy when another holder has it. The file is never removed: the lock lives on
// the open file, and a file removed and created again would let two holders lock two files of one
// name. A link or anything else that is not a plain file at path is refused, so the lock never
// creates or opens a file outside the place asked for.
func (e *Env) TryLockFile(path string) (*FileLock, error) {
	p, err := e.checkWrite(path)
	if err != nil {
		return nil, err
	}
	if info, err := os.Lstat(p); err == nil && !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: %s", errLockFileType, p)
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	f, err := openLockFile(p)
	if err != nil {
		return nil, err
	}
	// The file opened is the one looked at: not a link put in its place in between.
	opened, err := f.Stat()
	if err == nil {
		var here fs.FileInfo
		here, err = os.Lstat(p)
		if err == nil && (!here.Mode().IsRegular() || !os.SameFile(opened, here)) {
			err = fmt.Errorf("%w: %s", errLockFileType, p)
		}
	}
	if err == nil {
		err = lockFile(f)
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return &FileLock{f: f}, nil
}

// Unlock lets the lock go. A second call does nothing.
func (l *FileLock) Unlock() error {
	if l == nil || l.f == nil {
		return nil
	}
	f := l.f
	l.f = nil
	return errors.Join(unlockFile(f), f.Close())
}
