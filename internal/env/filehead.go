package env

import (
	"io"
)

// ReadFileHead reads at most the first n bytes of a file. Only a regular file is read (links to
// one are followed); anything else is ErrNotRegular, without waiting on it.
func (e *Env) ReadFileHead(path string, n int64) ([]byte, error) {
	f, err := e.openRegular(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.LimitReader(f, n))
}
