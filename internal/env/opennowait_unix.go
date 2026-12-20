//go:build unix

package env

import (
	"os"
	"syscall"
)

// openNoWait opens a file for reading without blocking on a pipe or a device.
func openNoWait(p string) (*os.File, error) {
	return os.OpenFile(p, os.O_RDONLY|syscall.O_NONBLOCK, 0)
}
