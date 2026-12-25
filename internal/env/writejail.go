package env

import (
	"fmt"
	"os"
	"path/filepath"
)

// checkWrite is check for an operation that changes the file system. Besides the jail it
// enforces the write jail, and both against the real place of the path's folder: a link inside
// the tree that points out of it must not carry a write out (the throwaway home of
// scripts/sandbox.sh is a copy of a fixture, and fixtures hold links on purpose).
func (e *Env) checkWrite(path string) (string, error) {
	if e.view != nil {
		return "", ErrView
	}
	p, err := e.check(path)
	if err != nil {
		return "", err
	}
	for _, root := range []string{e.jail, e.writeJail} {
		if root == "" {
			continue
		}
		if !within(p, root) || !e.resolvedWithin(p, root) {
			if e.onEscape != nil {
				e.onEscape(p)
			}
			return "", fmt.Errorf("%w: %s", ErrOutsideJail, p)
		}
	}
	return p, nil
}

// resolvedWithin reports whether the folder that holds p, with its links resolved, is inside
// root (also resolved). The folder may not exist yet (MkdirAll): its nearest existing ancestor
// is resolved instead. The last element of p itself is not followed: every write replaces or
// removes the name, never the target of a link (WriteFileAtomic renames over it).
func (e *Env) resolvedWithin(p, root string) bool {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	if filepath.Clean(p) == filepath.Clean(root) {
		return true
	}
	dir := filepath.Dir(p)
	for {
		if _, err := os.Lstat(dir); err == nil {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return false
	}
	return within(filepath.Clean(realDir), filepath.Clean(realRoot))
}
