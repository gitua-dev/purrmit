package writer

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/formats"
)

// Errors of writing. Each names a state a write can end in; the error text carries the path.
var (
	// ErrChanged: the file is not what the plan was made from (changed, appeared or vanished).
	ErrChanged = errors.New("writer: the settings file changed while purrmit was working")
	// ErrLink: the settings file, or a folder on the way to it, is a link to another place; purrmit
	// does not write through it.
	ErrLink = errors.New("writer: the settings file is a link")
	// ErrProtected: the file is read-only.
	ErrProtected = errors.New("writer: the settings file is protected from writing")
	// ErrHeld: the system refused the write of a file that is not read-only: another program
	// holds it open (on Windows an editor or the app itself does), or the user has no rights to
	// it or its folder. Trying again may work (it was once worded as read-only).
	ErrHeld = errors.New("writer: the settings file is held by another program or not writable for the user")
)

// Read reads a settings file for a plan: its bytes, or nil when it does not exist. A link is
// refused here already, so a plan is never made from a file the writer will not write.
func Read(e *env.Env, path string) ([]byte, error) {
	info, err := e.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, Refused(err, path)
	}
	if err := checkFile(info, path); err != nil {
		return nil, err
	}
	data, err := e.ReadFile(path)
	if err != nil {
		// A file another program holds with no sharing cannot even be read.
		return nil, Refused(err, path)
	}
	return data, nil
}

// PlanFile reads the file at path and plans the edits; see Make.
func PlanFile(e *env.Env, path string, format formats.Format, edits ...Edit) (*Plan, error) {
	before, err := Read(e, path)
	if err != nil {
		return nil, err
	}
	return Make(path, format, before, edits...)
}

func checkFile(info fs.FileInfo, path string) error {
	if info.Mode()&fs.ModeSymlink != 0 {
		return fmt.Errorf("%w: %s", ErrLink, path)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%w: not a regular file: %s", ErrUnsafe, path)
	}
	return nil
}

// Apply writes a plan. It checks again, right before writing, that the file is the one the plan
// was made from, and replaces it atomically keeping its permissions; a new file is created
// readable by the user alone, with its folder. Nothing is written when any check fails. A program
// that writes the file between that last read and the rename is not noticed: a window of
// milliseconds that no file API closes on every system.
func Apply(e *env.Env, p *Plan) error {
	path, err := WritablePath(e, p.Path)
	if err != nil {
		return err
	}
	mode := fs.FileMode(0o600)
	info, err := e.Lstat(path)
	switch {
	case err == nil:
		if err := checkFile(info, p.Path); err != nil {
			return err
		}
		if p.Before == nil {
			return fmt.Errorf("%w: %s", ErrChanged, p.Path)
		}
		if info.Mode().Perm()&0o200 == 0 {
			return fmt.Errorf("%w: %s", ErrProtected, p.Path)
		}
		now, err := e.ReadFile(path)
		if err != nil {
			return protected(err, p.Path)
		}
		if !bytes.Equal(now, p.Before) {
			return fmt.Errorf("%w: %s", ErrChanged, p.Path)
		}
		mode = info.Mode().Perm()
	case errors.Is(err, fs.ErrNotExist):
		if p.Before != nil {
			return fmt.Errorf("%w: %s", ErrChanged, p.Path)
		}
		if err := e.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return protected(err, p.Path)
		}
	default:
		return protected(err, p.Path)
	}
	if p.CheckBeforeApply != nil {
		if err := p.CheckBeforeApply(e); err != nil {
			return err
		}
	}
	if err := e.WriteFileAtomic(path, p.After, mode); err != nil {
		return protected(err, p.Path)
	}
	return nil
}

// WritablePath is the path through which a file at path is changed (replaced, created, moved or
// removed): its folder as the system reaches it, the file's own name not followed. A folder on the
// way that is a link to another place, or a link that does not resolve, is ErrLink: the file the
// user picked is not the one that would change. Every check and the change itself then go through
// the returned path, so a check and the system never see two different folders.
func WritablePath(e *env.Env, path string) (string, error) {
	dir, err := e.ResolveForWrite(filepath.Dir(path))
	var away *env.LinkAwayError
	if errors.As(err, &away) {
		return "", fmt.Errorf("%w: %s", ErrLink, away.Link)
	}
	if err != nil {
		return "", protected(err, path)
	}
	return filepath.Join(dir, filepath.Base(path)), nil
}

// Refused names a read or a write the system refused for want of rights or because another
// program holds the file (ErrHeld); other errors pass as they are. A read-only file is refused
// before any write (ErrProtected).
func Refused(err error, path string) error { return protected(err, path) }

func protected(err error, path string) error {
	if Held(err) {
		return fmt.Errorf("%w: %s: %w", ErrHeld, path, err)
	}
	return err
}

// Held reports whether the system refused a write or a move for want of rights or because
// another program holds the file.
func Held(err error) bool {
	return errors.Is(err, fs.ErrPermission) || env.IsLocked(err)
}
