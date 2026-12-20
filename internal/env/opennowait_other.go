//go:build !unix

package env

import "os"

// openNoWait opens a file for reading; Windows has no named pipes in the file system to wait on.
func openNoWait(p string) (*os.File, error) {
	return os.Open(p)
}
