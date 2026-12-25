package env

import (
	"errors"
	"fmt"
	"io"
	"os"
)

// ErrNotRegular: the path names something other than a regular file (a pipe, a device, a socket),
// which purrmit never reads: opening a pipe with no writer waits forever, and a link to a terminal
// or to standard input reads what the user types.
var ErrNotRegular = errors.New("env: not a regular file")

// ReadFileLimit reads a whole file with a caller-supplied byte limit. Only a regular file is read
// (links to one are followed); anything else is ErrNotRegular, without waiting on it.
func (e *Env) ReadFileLimit(path string, limit int64) ([]byte, error) {
	f, err := e.openRegular(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, planned := e.planned(f.Name())
	if !planned {
		if data, err = io.ReadAll(io.LimitReader(f, limit+1)); err != nil {
			return nil, err
		}
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%w: %s", ErrTooLarge, f.Name())
	}
	return data, nil
}

// openRegular opens a regular file for reading, links to one followed. Anything else is
// ErrNotRegular, refused without waiting on it: the path is looked at first, opened without
// waiting, and the open descriptor is checked again, because the path may have been swapped for
// a pipe or a link to one after the first look. Every read of a file's bytes goes through it.
func (e *Env) openRegular(path string) (*os.File, error) {
	p, err := e.check(path)
	if err != nil {
		return nil, err
	}
	if info, err := os.Stat(p); err != nil {
		return nil, err
	} else if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: %s", ErrNotRegular, p)
	}
	f, err := openNoWait(p)
	if err != nil {
		return nil, err
	}
	if info, err := f.Stat(); err != nil {
		_ = f.Close()
		return nil, err
	} else if !info.Mode().IsRegular() {
		_ = f.Close()
		return nil, fmt.Errorf("%w: %s", ErrNotRegular, p)
	}
	return f, nil
}
