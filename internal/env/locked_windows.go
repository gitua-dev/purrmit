package env

import (
	"errors"
	"syscall"
)

// Windows errors of a file another program holds open: ERROR_SHARING_VIOLATION and
// ERROR_LOCK_VIOLATION.
const (
	errSharingViolation syscall.Errno = 32
	errLockViolation    syscall.Errno = 33
)

// IsLocked reports whether err says another program holds the file open so that it cannot be
// replaced.
func IsLocked(err error) bool {
	var errno syscall.Errno
	return errors.As(err, &errno) && (errno == errSharingViolation || errno == errLockViolation)
}
