package env

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// maxLinkHops bounds a chain of links (and stops a link that leads to itself).
const maxLinkHops = 32

// errLinkUnresolved: a link the system cannot follow (a loop, a chain longer than maxLinkHops, a
// target that is not there or cannot be read).
var errLinkUnresolved = errors.New("env: a link that does not resolve")

// LinkAwayError is the answer of ResolveForWrite for a way that leads through a link out of the
// folder that holds the link, or through a link that does not resolve. Link is that link, spelled
// as on the way asked about.
type LinkAwayError struct{ Link string }

func (e *LinkAwayError) Error() string { return fmt.Sprintf("env: a link leads away: %s", e.Link) }

// evalLinks resolves the links in a path: symbolic links everywhere, and junctions on Windows.
//
// filepath.EvalSymlinks alone misses junctions, the kind of link Windows tools make by default
// (no admin rights needed): since Go 1.23 a junction is not a symbolic link for Lstat, so
// EvalSymlinks walks over it as over a plain folder (one skill folder reached under two names
// would stay two). os.Readlink reads both kinds, so every piece of the path is asked for its
// target, front to back, the way the system walks it (resolver). EvalSymlinks then only tidies
// the result, which holds no link any more (the spelling of names on Windows).
func evalLinks(path string) (string, error) {
	p := filepath.Clean(path)
	if !filepath.IsAbs(p) {
		return "", fmt.Errorf("%w: not an absolute path: %s", fs.ErrInvalid, path)
	}
	r := &resolver{}
	real, err := r.walk(rootOf(p), pieces(p[len(filepath.VolumeName(p)):]))
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(real)
}

// resolver follows links the way the system does: piece by piece, front to back, a link replaced
// by its target before the pieces after it are read, and a parent step taken from the real folder
// reached so far. A target is never cleaned as text first: in `alias/../settings` the parent step
// applies to where alias leads, not to the folder that holds alias.
type resolver struct{ hops int }

// walk resolves pieces starting at base, a real folder (no link in it). Every piece must exist.
func (r *resolver) walk(base string, parts []string) (string, error) {
	for _, part := range parts {
		var err error
		if base, err = r.step(base, part); err != nil {
			return "", err
		}
	}
	return base, nil
}

// step goes from the real folder base to its piece part: the real path it reaches.
func (r *resolver) step(base, part string) (string, error) {
	switch part {
	case "", ".":
		return base, nil
	case "..":
		// The parent of what the walk stands on; the system refuses it below a file.
		if info, err := os.Stat(base); err != nil || !info.IsDir() {
			return "", fmt.Errorf("%w: not a folder: %s", fs.ErrInvalid, base)
		}
		return parentOf(base), nil
	}
	next := filepath.Join(base, part)
	info, err := os.Lstat(next)
	if err != nil {
		return "", err
	}
	target, isLink, err := readLink(next, info)
	if err != nil {
		return "", err
	}
	if !isLink {
		return next, nil
	}
	return r.follow(base, target)
}

// follow resolves the target of a link that lies in the real folder holder.
func (r *resolver) follow(holder, target string) (string, error) {
	r.hops++
	if r.hops > maxLinkHops {
		return "", errLinkUnresolved
	}
	start := holder
	switch vol := filepath.VolumeName(target); {
	case filepath.IsAbs(target):
		start, target = vol+string(filepath.Separator), target[len(vol):]
	case vol != "" || strings.HasPrefix(target, string(filepath.Separator)) || strings.HasPrefix(target, "/"):
		// Relative to a drive's current folder or rooted without a drive (Windows): its place
		// depends on more than the path, so it is not followed.
		return "", fmt.Errorf("%w: %q", errLinkUnresolved, target)
	}
	real, err := r.walk(start, pieces(target))
	if err != nil {
		return "", fmt.Errorf("%w: %w", errLinkUnresolved, err)
	}
	return real, nil
}

// readLink reports whether the entry at path (its Lstat info) is a link (a symbolic link, or a
// junction on Windows) and its target. A symbolic link whose target cannot be read is an error.
func readLink(path string, info fs.FileInfo) (string, bool, error) {
	target, err := os.Readlink(path)
	if err == nil && target != "" {
		return target, true, nil
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return "", false, fmt.Errorf("%w: %s", errLinkUnresolved, path)
	}
	return "", false, nil
}

// LinkLeadsAway reports the first link on the way to path (a symbolic link, or a junction on
// Windows) that leads outside the folder that holds it, or that does not resolve, and that link.
// See ResolveForWrite.
func (e *Env) LinkLeadsAway(path string) (string, bool) {
	_, err := e.ResolveForWrite(path)
	var away *LinkAwayError
	if errors.As(err, &away) {
		return away.Link, true
	}
	return "", false
}

// ResolveForWrite returns the path through which a change to path (a folder, or a file to be
// replaced) is made: the place the system reaches, with every link on the way resolved the way the
// system follows it (resolver).
//
// A link inside one's own folders (dotfiles kept in a folder of the home and linked into place)
// is followed; one whose target lies outside the folder that holds the link (a project's `.claude`
// pointing at another project, or at a folder elsewhere on the disk), or that does not resolve,
// is a *LinkAwayError: a write through it would change a file the user did not pick. Only links
// that lie in the deepest anchor the path is spelled under (the home, a project of WithProject,
// the jails), or below it, are judged so: a link above it (a home kept on another drive,
// `~/work` linked to a bigger disk above a project) is the user's own way to that folder, and is
// followed as long as it resolves. Pieces of the path that do not exist yet end the walk: they are
// created as real folders. Any other error of the walk is returned as it is. The last piece of
// path is followed too when it is a link; a caller replacing a file checks that the file itself is
// not one.
//
// The result is spelled under the deepest of the anchors the way passes, with the rest resolved
// below it: the folders above it are the system's own (/var on macOS is a link) or the user's, and
// every check of a jailed environment holds for the result.
func (e *Env) ResolveForWrite(path string) (string, error) {
	p, err := e.check(path)
	if err != nil {
		return "", err
	}
	vol := filepath.VolumeName(p)
	parts := pieces(p[len(vol):])
	anchors := e.anchors()
	judgedFrom := deepestAnchor(anchors, p)
	r := &resolver{}
	shown := vol + string(filepath.Separator)
	real := shown
	anchorShown, anchorReal := "", ""
	for i, part := range parts {
		if slices.Contains(anchors, shown) {
			anchorShown, anchorReal = shown, real
		}
		next := filepath.Join(real, part)
		info, err := os.Lstat(next)
		if errors.Is(err, fs.ErrNotExist) {
			real = filepath.Join(append([]string{real}, parts[i:]...)...)
			shown = p
			break
		}
		if err != nil {
			return "", err
		}
		holder := shown
		shown = filepath.Join(shown, part)
		target, isLink, err := readLink(next, info)
		if err != nil {
			return "", &LinkAwayError{Link: shown}
		}
		if !isLink {
			real = next
			continue
		}
		t, err := r.follow(real, target)
		judged := judgedFrom == "" || within(holder, judgedFrom)
		if err != nil || (judged && !inside(t, real)) {
			return "", &LinkAwayError{Link: shown}
		}
		real = t
	}
	if slices.Contains(anchors, shown) {
		anchorShown, anchorReal = shown, real
	}
	if anchorShown == "" {
		return real, nil
	}
	rel, err := filepath.Rel(anchorReal, real)
	if err != nil || !filepath.IsLocal(rel) {
		return "", fmt.Errorf("%w: %s", ErrOutsideJail, p)
	}
	return filepath.Join(anchorShown, rel), nil
}

// anchors are the folders ResolveForWrite spells its result under.
func (e *Env) anchors() []string {
	var out []string
	for _, a := range append([]string{e.jail, e.writeJail, e.Home}, e.projects...) {
		if a != "" && filepath.IsAbs(a) {
			out = append(out, filepath.Clean(a))
		}
	}
	return out
}

// deepestAnchor is the longest of anchors that path is spelled under, "" when none is.
func deepestAnchor(anchors []string, path string) string {
	best := ""
	for _, a := range anchors {
		if within(path, a) && len(a) > len(best) {
			best = a
		}
	}
	return best
}

// WithProject returns a copy of e for a change made in the project folder root (as the project is
// spelled in the app's records): ResolveForWrite takes it as an anchor, so links above it are the
// user's own way to the project, and links in it and below it are judged. An empty or relative
// root returns e itself.
func (e *Env) WithProject(root string) *Env {
	if root == "" || !filepath.IsAbs(root) {
		return e
	}
	c := *e
	c.projects = append(slices.Clone(e.projects), filepath.Clean(root))
	return &c
}

// pieces splits a path into its names, on either separator.
func pieces(p string) []string {
	return strings.FieldsFunc(p, func(c rune) bool { return c == filepath.Separator || c == '/' })
}

// rootOf is the root of an absolute path: its volume and a separator.
func rootOf(p string) string { return filepath.VolumeName(p) + string(filepath.Separator) }

// parentOf is the folder that holds a real path; the root is its own parent.
func parentOf(p string) string {
	if p == rootOf(p) {
		return p
	}
	return filepath.Dir(p)
}

// inside reports whether path is dir or lies below it.
func inside(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
