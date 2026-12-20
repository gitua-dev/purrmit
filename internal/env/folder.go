package env

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

// ResolveFolder returns an existing directory's resolved path or a filesystem error. It checks
// containment before statting the destination of a link in a jailed environment.
func (e *Env) ResolveFolder(path string) (string, error) {
	path = e.HostPath(path)
	if e.jail != "" && !within(filepath.Clean(path), e.jail) {
		// An external path recorded in a config is out of scope for this lookup.
		return "", ErrOutsideJail
	}
	p, err := e.check(path)
	if err != nil {
		return "", err
	}
	resolve := evalLinks
	if runtime.GOOS != "windows" {
		// On Unix, a parent component after a symlink applies to the link's destination.
		resolve = filepath.EvalSymlinks
		if filepath.IsAbs(path) {
			p = path
		}
	}
	resolved, err := resolve(p)
	if err != nil {
		return "", err
	}
	if e.jail != "" {
		root, err := evalLinks(e.jail)
		if err != nil {
			return "", err
		}
		if !within(resolved, root) {
			return "", ErrOutsideJail
		}
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%w: not a directory", fs.ErrInvalid)
	}
	return resolved, nil
}
