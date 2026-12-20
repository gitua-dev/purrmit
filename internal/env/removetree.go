package env

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// ErrNotInside: RemoveTree was asked to delete something that is not a folder strictly inside the
// folder it may delete in.
var ErrNotInside = errors.New("env: not a folder inside the allowed one")

// RemoveTree deletes a folder and everything in it. purrmit deletes only what it moved into its own
// state folder itself (a skill turned off 30 days ago), so the call names that folder as inside:
// path must lie strictly inside it, both with their links resolved, and path itself must be a real
// folder, not a link, and so must the folder it may delete in. Links inside the tree are removed
// as links, never followed. The jails apply as to every write. A parent swapped for a link between
// the check and the delete needs a process of the same user, which could change the configs
// directly; that process is outside the threat model.
func (e *Env) RemoveTree(path, inside string) error {
	p, err := e.checkWrite(path)
	if err != nil {
		return err
	}
	root, err := e.check(inside)
	if err != nil {
		return err
	}
	if filepath.Clean(p) == filepath.Clean(root) || !within(p, root) {
		return fmt.Errorf("%w: %s", ErrNotInside, p)
	}
	// purrmit makes the folder it deletes in itself, as a real folder: one that is a link now was
	// put there by something else, and what it points at is not purrmit's.
	if info, err := os.Lstat(root); err != nil {
		return err
	} else if info.Mode()&fs.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("%w: %s", ErrNotInside, root)
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	realParent, err := filepath.EvalSymlinks(filepath.Dir(p))
	if err != nil {
		return err
	}
	if !within(realParent, realRoot) {
		return fmt.Errorf("%w: %s", ErrNotInside, p)
	}
	info, err := os.Lstat(p)
	if err != nil {
		return err
	}
	if info.Mode()&fs.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("%w: %s", ErrNotInside, p)
	}
	return os.RemoveAll(p)
}
