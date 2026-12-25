package env

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
)

// ErrView is returned when an Env that shows files as a planned change would leave them (WithFile,
// WithFolder) is asked to change one.
var ErrView = errors.New("env: a view of a planned change is read-only")

// view is what an Env shows in place of what is on the disk.
type view struct {
	// file holds data instead of its own bytes.
	file string
	data []byte
	// at shows the folder that lies at from.
	at, from string
}

// WithFile is a copy of e, for reading only, in which the file at path holds data: what a planned
// write would leave there. The file itself stays as it is and must exist.
func (e *Env) WithFile(path string, data []byte) *Env {
	c := *e
	c.view = &view{file: filepath.Clean(path), data: data}
	return &c
}

// WithFolder is a copy of e, for reading only, in which the folder at from is seen at path at: what
// a planned move would leave there. Both paths are absolute.
func (e *Env) WithFolder(at, from string) *Env {
	c := *e
	c.view = &view{at: filepath.Clean(at), from: filepath.Clean(from)}
	return &c
}

// shown is where the bytes of a clean path lie: the path itself outside a view's folder.
func (e *Env) shown(path string) string {
	if e.view == nil || e.view.at == "" || !within(path, e.view.at) {
		return path
	}
	return e.view.from + strings.TrimPrefix(path, e.view.at)
}

// planned is what a view holds for the file at a clean path.
func (e *Env) planned(path string) ([]byte, bool) {
	if e.view == nil || e.view.file == "" || path != e.view.file {
		return nil, false
	}
	return e.view.data, true
}

// placed adds the folder of a view to the entries of the folder it is seen in.
func (e *Env) placed(dir string, entries []fs.DirEntry) []fs.DirEntry {
	if e.view == nil || e.view.at == "" || dir != filepath.Dir(e.view.at) {
		return entries
	}
	info, err := e.Lstat(e.view.at)
	if err != nil {
		return entries
	}
	name := filepath.Base(e.view.at)
	i, there := slices.BinarySearchFunc(entries, name, func(d fs.DirEntry, name string) int { return strings.Compare(d.Name(), name) })
	if there {
		return entries
	}
	return slices.Insert(entries, i, fs.DirEntry(placedEntry{fs.FileInfoToDirEntry(info), name}))
}

// placedEntry is the entry of a folder under the name a view gives it.
type placedEntry struct {
	fs.DirEntry
	name string
}

func (d placedEntry) Name() string { return d.name }
