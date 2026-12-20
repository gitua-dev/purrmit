package actions

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/writer"
)

// A skill has no switch in any file of Claude Code, so «Вимкнути» and «Прибрати» move its folder
// into purrmit's state folder, <state>/moved/<token>/<name>, and «Увімкнути» / «Повернути» move it
// back. A skill entry that is a link moves as the link: its target stays for whoever else
// reads it. A real folder another app reads too is not moved at all (Offered leaves it out). A
// moved folder is kept while the skill stays off, and deleted when its own history row expires (30
// days after a removal) or when it is moved back. A folder no history row names (its row was lost)
// is never deleted on its own: it is listed for the user (Unnamed).

// movedDir is where moved skills are kept.
func movedDir(e *env.Env) string { return filepath.Join(e.StateDir(), "moved") }

// moveOp is a rename the change makes in place of a file write.
type moveOp struct {
	from, to string
	// verify, when set, checks that the object at a path is the one the plan was made from: right
	// before the move at from, and right after it at to.
	verify func(e *env.Env, at string) error
}

// errNotMovable: what is at a skill's place is neither a folder nor a link to one.
var errNotMovable = errors.New("actions: not a folder or a link")

// errListingCapped: a folder holds more entries than folderListing reads, so a change to it
// could go unseen.
var errListingCapped = fmt.Errorf("%w: the folder holds too many entries to check", writer.ErrUnsafe)

// prepareMove plans moving a skill folder out (Off, Remove).
func prepareMove(e *env.Env, ext *model.Extension, act Action) (*Change, error) {
	if ext.Kind != model.KindSkill || len(ext.AlsoIn) > 0 {
		return nil, ErrNotOffered
	}
	from := ext.File
	// The move is bound to what the question was asked about: the same folder or link, not
	// another one an app put at that path meanwhile (a sync that replaced the folder).
	verify, err := bindTo(e, from)
	switch {
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, errNotMovable):
		return nil, ErrGone
	case errors.Is(err, errListingCapped):
		return nil, ErrNotOffered
	case err != nil:
		return nil, err
	}
	token := strings.ToLower(rand.Text())[:16]
	to := filepath.Join(movedDir(e), token, filepath.Base(from))
	u := undoFile{
		Version: undoVersion, App: string(ext.Client), Role: clients.RoleSkill, Scope: ext.Scope.Code(),
		File: from, Project: ext.Project, Moved: to,
	}
	data, err := json.Marshal(u)
	if err != nil {
		return nil, err
	}
	row := rowOf(e, ext, actionOf(act), store.HowMove, digest(from))
	return &Change{move: &moveOp{from: from, to: to, verify: verify}, add: &row, copy: data}, nil
}

// bindTo captures the object at path that a move takes: a folder or a link (nothing else moves),
// the target of the link, and the listing of the folder. The returned check tells whether the
// object at a path is that one; a moved object keeps all three.
func bindTo(e *env.Env, path string) (func(e *env.Env, at string) error, error) {
	info, err := e.Lstat(path)
	if err != nil {
		return nil, err
	}
	kind := info.Mode().Type()
	if !info.IsDir() && kind&fs.ModeSymlink == 0 {
		return nil, errNotMovable
	}
	target := ""
	if kind&fs.ModeSymlink != 0 {
		if target, err = e.Readlink(path); err != nil {
			return nil, err
		}
	}
	listing, complete := folderListing(e, path, info)
	if !complete {
		return nil, errListingCapped
	}
	return func(e *env.Env, at string) error {
		now, err := e.Lstat(at)
		if err != nil || !os.SameFile(info, now) || now.Mode().Type() != kind {
			return fmt.Errorf("%w: %s", writer.ErrChanged, path)
		}
		if target != "" {
			if t, err := e.Readlink(at); err != nil || t != target {
				return fmt.Errorf("%w: %s", writer.ErrChanged, path)
			}
		}
		// A file system may give a new folder the number of one just deleted: what is inside
		// tells them apart.
		if l, complete := folderListing(e, at, now); !complete || l != listing {
			return fmt.Errorf("%w: %s", writer.ErrChanged, path)
		}
		return nil
	}, nil
}

// maxListed bounds the entries folderListing reads of a skill folder.
const maxListed = 5000

// folderListing is the digest of what a folder holds: the path relative to the folder, kind, size
// and time of each entry. A link is not followed (its target is compared on its own). complete is
// false for a folder of more than maxListed entries: the digest does not cover it.
func folderListing(e *env.Env, dir string, info fs.FileInfo) (digestOf string, complete bool) {
	if info.Mode()&fs.ModeSymlink != 0 || !info.IsDir() {
		return "", true
	}
	var lines []string
	complete = true
	var walk func(rel string)
	walk = func(rel string) {
		entries, err := e.ReadDir(filepath.Join(dir, rel))
		if err != nil {
			lines = append(lines, rel+"\x00unreadable")
			return
		}
		for _, entry := range entries {
			if len(lines) >= maxListed {
				complete = false
				return
			}
			name := filepath.Join(rel, entry.Name())
			line := name + "\x00" + entry.Type().String()
			if i, err := entry.Info(); err == nil {
				line += fmt.Sprintf("\x00%d\x00%d", i.Size(), i.ModTime().UnixNano())
			}
			lines = append(lines, line)
			if entry.IsDir() {
				walk(name)
			}
		}
	}
	walk("")
	return digest(strings.Join(lines, "\n")), complete
}

// moveBack plans the undo of a move: the folder goes back where it was. It is checked the way a
// move out is: purrmit's folders it lies in are its own, and what lies there is a folder or a
// link, bound to the question like a move out. A folder of that name in the app's place again is a
// conflict that no answer resolves: purrmit does not merge folders.
func moveBack(e *env.Env, u *undoFile) (*moveOp, error) {
	if err := checkStateSide(e, u.Moved); err != nil {
		return nil, err
	}
	verify, err := bindTo(e, u.Moved)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, ErrGone
	case errors.Is(err, errNotMovable):
		return nil, fmt.Errorf("%w: %s", ErrNoCopy, u.Moved)
	case err != nil:
		return nil, err
	}
	switch _, err := e.Lstat(u.File); {
	case err == nil:
		return nil, ErrConflict
	case !errors.Is(err, fs.ErrNotExist):
		return nil, err
	}
	return &moveOp{from: u.Moved, to: u.File, verify: verify}, nil
}

// checkStateSide checks the side of a move that lies in purrmit's own folder,
// <state>/moved/<token>/<name>, by what is on the disk and not by the text of the path: moved and
// the token folder are real folders (not links), readable by the user alone. A folder not there
// yet is fine: the move creates it so.
func checkStateSide(e *env.Env, p string) error {
	rel, err := filepath.Rel(movedDir(e), p)
	if err != nil || !filepath.IsLocal(rel) || len(strings.Split(filepath.ToSlash(rel), "/")) != 2 {
		return fmt.Errorf("%w: %s", writer.ErrUnsafe, p)
	}
	for _, dir := range []string{movedDir(e), filepath.Dir(p)} {
		info, err := e.Lstat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return writer.Refused(err, dir)
		}
		if t, _ := e.Readlink(dir); t != "" || info.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			return fmt.Errorf("%w: %s", writer.ErrLink, dir)
		}
		if !info.IsDir() {
			return fmt.Errorf("%w: not a folder: %s", writer.ErrUnsafe, dir)
		}
		if e.OS != "windows" && info.Mode().Perm()&0o077 != 0 {
			return fmt.Errorf("%w: open to other users: %s", writer.ErrUnsafe, dir)
		}
	}
	return nil
}

// movePath checks one side of a move and returns the path the move goes through: purrmit's own
// side (checkStateSide) as it is, the app's side with its folder as the system reaches it, which
// must not lead through a link to another place (writer.WritablePath).
func movePath(e *env.Env, p string) (string, error) {
	if within(p, movedDir(e)) {
		return p, checkStateSide(e, p)
	}
	return writer.WritablePath(e, p)
}

// refused is the error a refused move is told as: held by a program or no rights (a retry may
// work), or protected for any other refusal of the system.
func refused(err error) error {
	if writer.Held(err) {
		return writer.ErrHeld
	}
	return writer.ErrProtected
}

// errMovedOther is a move that took another object than the one checked (replaced in the instant
// between the last check and the rename) and could not put it back: it lies at the move's
// destination, and the change's row is kept so that the history can put it back.
type errMovedOther struct{ err error }

func (e *errMovedOther) Error() string { return e.err.Error() }
func (e *errMovedOther) Unwrap() error { return e.err }

// do carries out a move. The folder it goes into is created readable by the user alone, before the
// last check of what moves. A rename the system refuses (another drive, a folder held by a
// program, no rights) moves nothing. What arrives is checked again before the change is recorded.
func (m *moveOp) do(e *env.Env) error {
	from, err := movePath(e, m.from)
	if err != nil {
		return err
	}
	to, err := movePath(e, m.to)
	if err != nil {
		return err
	}
	if _, err := e.Lstat(from); err != nil {
		return fmt.Errorf("%w: %s", writer.ErrChanged, m.from)
	}
	if _, err := e.Lstat(to); !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w: %s", writer.ErrChanged, m.to)
	}
	_, err = e.Lstat(filepath.Dir(to))
	created := errors.Is(err, fs.ErrNotExist)
	if err := e.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return fmt.Errorf("%w: %s: %w", refused(err), m.to, err)
	}
	// Nothing moved: the folder made for it goes (Remove takes only an empty one).
	unmade := func(err error) error {
		if created {
			_ = e.Remove(filepath.Dir(to))
		}
		return err
	}
	// The destination's folders exist now; they are checked as they are on the disk.
	if again, err := movePath(e, m.to); err != nil || again != to {
		return unmade(errors.Join(fmt.Errorf("%w: %s", writer.ErrChanged, m.to), err))
	}
	if m.verify != nil {
		if err := m.verify(e, from); err != nil {
			return unmade(err)
		}
	}
	if err := e.Rename(from, to); err != nil {
		return unmade(fmt.Errorf("%w: %s: %w", refused(err), m.from, err))
	}
	if m.verify != nil {
		if err := m.verify(e, to); err != nil {
			// Another object went: back where it was when nothing took its place meanwhile.
			if _, lerr := e.Lstat(from); errors.Is(lerr, fs.ErrNotExist) && e.Rename(to, from) == nil {
				return err
			}
			return &errMovedOther{err}
		}
	}
	// Back from purrmit's folder: its token folder is empty now (Remove takes only an empty one).
	if within(m.from, movedDir(e)) {
		_ = e.Remove(filepath.Dir(from))
	}
	return nil
}

// sweepPause, when set (tests), runs between reading the history and deleting the moved folders.
var sweepPause func()

// sweepMoved deletes the moved folders whose own history row expired (or was dropped): the rows
// the history let go of that hold a folder (store.GoneRows). A row whose folder is gone leaves
// the history (store.ForgetGone); one whose delete failed stays, so the delete is tried again. A
// folder no row names is never deleted here, whatever its age: a history lost or put back from an
// older copy names none of the folders before it, and those are the user's skills (Unnamed lists
// them). It runs under the lock of a change (lockName).
func sweepMoved(e *env.Env) error {
	gone, err := store.GoneRows(e)
	if err != nil {
		return err
	}
	if sweepPause != nil {
		sweepPause()
	}
	named := namedMoved(e, false)
	if named == nil {
		return nil // what the retained rows name cannot be told: nothing is deleted on a guess
	}
	var errs error
	for _, row := range gone {
		dir, ok := goneFolder(e, row.ID)
		if ok && !named[filepath.Base(dir)] {
			if err := e.RemoveTree(dir, movedDir(e)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				errs = errors.Join(errs, err)
				continue
			}
		}
		errs = errors.Join(errs, store.ForgetGone(e, row.ID))
	}
	return errs
}

// goneFolder is the folder of <state>/moved a row the history let go of holds: the token folder
// its copy names. ok is false when the copy does not read or names no folder there; the row then
// holds nothing that can be found, and whatever folder it held is one no row names.
func goneFolder(e *env.Env, id string) (string, bool) {
	data, err := store.ReadGoneCopy(e, id)
	if err != nil {
		return "", false
	}
	var u undoFile
	if json.Unmarshal(data, &u) != nil || u.Moved == "" || !filepath.IsAbs(u.Moved) || !within(u.Moved, movedDir(e)) {
		return "", false
	}
	return movedToken(e, u.Moved)
}

// movedToken is the token folder of <state>/moved that a moved path lies in.
func movedToken(e *env.Env, moved string) (string, bool) {
	rel, err := filepath.Rel(movedDir(e), moved)
	if err != nil {
		return "", false
	}
	token := strings.SplitN(filepath.ToSlash(rel), "/", 2)[0]
	if token == "" || token == "." || token == ".." {
		return "", false
	}
	return filepath.Join(movedDir(e), token), true
}

// namedMoved is the set of token folders of <state>/moved that a retained history row names (a
// skill turned off or removed, a skill an install added), and with gone also those the rows the
// history let go of still hold; nil when that cannot be told: the history is damaged, or the copy
// of a retained row that may name one does not read. A history that is not there names none.
func namedMoved(e *env.Env, gone bool) map[string]bool {
	h, err := store.LoadKeptHistory(e)
	if errors.Is(err, store.ErrNoHistory) {
		return map[string]bool{}
	}
	if err != nil {
		return nil
	}
	keep := map[string]bool{}
	for _, row := range h.Rows {
		if !store.HoldsFolder(row) {
			continue
		}
		u, err := readUndo(e, row.ID)
		if err != nil {
			return nil
		}
		if u.Moved == "" {
			continue
		}
		dir, ok := movedToken(e, u.Moved)
		if !ok {
			return nil
		}
		keep[filepath.Base(dir)] = true
	}
	for _, row := range h.Gone {
		if gone && store.HoldsFolder(row) {
			if dir, ok := goneFolder(e, row.ID); ok {
				keep[filepath.Base(dir)] = true
			}
		}
	}
	return keep
}

// unnamedMoved lists the folders of <state>/moved that no history row names, retained or let go
// of: their row was lost (history.json deleted, or put back from an older copy). Nothing deletes
// them on its own; they are listed for the user (Unnamed). A history that cannot be read lists
// nothing.
func unnamedMoved(e *env.Env) []string {
	named := namedMoved(e, true)
	if named == nil {
		return nil
	}
	entries, err := e.ReadDir(movedDir(e))
	if err != nil {
		return nil
	}
	var out []string
	for _, entry := range entries {
		if entry.IsDir() && !named[entry.Name()] {
			out = append(out, filepath.Join(movedDir(e), entry.Name()))
		}
	}
	return out
}
