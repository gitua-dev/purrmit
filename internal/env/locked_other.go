//go:build !windows

package env

// IsLocked reports whether err says another program holds the file open so that it cannot be
// replaced. Only Windows refuses that; elsewhere a file in use can always be replaced.
func IsLocked(err error) bool { return false }
