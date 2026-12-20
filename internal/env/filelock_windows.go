//go:build windows

package env

import (
	"errors"
	"os"
	"syscall"
	"unsafe"
)

// The lock calls come from kernel32 through syscall: golang.org/x/sys/windows links the net
// package, and the sample-scrubbing helper is built without any network code.
var (
	kernel32         = syscall.NewLazyDLL("kernel32.dll")
	procLockFileEx   = kernel32.NewProc("LockFileEx")
	procUnlockFileEx = kernel32.NewProc("UnlockFileEx")
)

const (
	lockfileFailImmediately = 0x1
	lockfileExclusiveLock   = 0x2
	errorLockViolation      = syscall.Errno(33)
	errorIOPending          = syscall.Errno(997)
)

// lockCall runs LockFileEx or UnlockFileEx over the first byte of f.
func lockCall(proc *syscall.LazyProc, f *os.File, args ...uintptr) error {
	var o syscall.Overlapped
	all := append([]uintptr{f.Fd()}, args...)
	all = append(all, 1, 0, uintptr(unsafe.Pointer(&o)))
	r, _, err := proc.Call(all...)
	if r != 0 {
		return nil
	}
	return err
}

// openLockFile opens or creates a lock file for reading and writing. TryLockFile refuses a link
// at its place before and after the open.
func openLockFile(p string) (*os.File, error) {
	return os.OpenFile(p, os.O_RDWR|os.O_CREATE, 0o600)
}

// lockFile takes an exclusive LockFileEx lock of the first byte of f without waiting. The byte
// may lie past the end of the file: Windows locks a range, not the data in it.
func lockFile(f *os.File) error {
	err := lockCall(procLockFileEx, f, lockfileExclusiveLock|lockfileFailImmediately, 0)
	if errors.Is(err, errorLockViolation) || errors.Is(err, errorIOPending) {
		return ErrLockBusy
	}
	return err
}

// unlockFile lets the lock of f go.
func unlockFile(f *os.File) error {
	return lockCall(procUnlockFileEx, f, 0)
}
