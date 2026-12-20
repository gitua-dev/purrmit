package actions

import (
	"errors"
	"io/fs"
	"slices"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/writer"
)

// Tidy drops what has outlived its time: copies no undo needs any more, expired history rows with
// their copies, and the moved folders of rows that expired. It runs at every start, so a copy does
// not wait for the history to be opened, and a delete that failed is tried again. It holds the lock
// of a change for the whole run, so no change of another window falls between what it reads and
// what it deletes; when another window holds it, nothing is deleted this time. What no history row
// names is never deleted here (Unnamed).
func Tidy(e *env.Env) {
	if _, err := e.Lstat(e.StateDir()); err != nil {
		return // nothing kept yet, and nothing is created for it
	}
	_ = store.LockedStrict(e, lockName, func() error {
		reconcile(e)
		_ = store.Prune(e)
		_ = sweepMoved(e)
		return nil
	})
}

// Leftovers counts what the next start still has to delete: copies of changes that no row keeps
// any more and folders of rows that expired, whose delete failed so far (or whose row has just
// expired). It changes nothing.
func Leftovers(e *env.Env) int {
	n, _ := store.Leftovers(e)
	gone, _ := store.GoneRows(e)
	return n + len(gone)
}

// Leftover is a thing in purrmit's state folder that no row of the history names: a saved copy, or
// a folder a skill was moved into. Its row was lost (history.json deleted, or put back from an older
// copy) or never written. purrmit never deletes one on its own; the user removes it (RemoveUnnamed).
type Leftover struct {
	// Path is where it lies.
	Path string
	// Folder: a folder of moved skills; otherwise a saved copy.
	Folder bool
}

// Unnamed lists the leftovers no history row names, folders first. Nothing changes. A history that
// cannot be read lists nothing.
func Unnamed(e *env.Env) []Leftover {
	var out []Leftover
	for _, dir := range unnamedMoved(e) {
		out = append(out, Leftover{Path: dir, Folder: true})
	}
	copies, _ := store.UnnamedCopies(e)
	for _, p := range copies {
		out = append(out, Leftover{Path: p})
	}
	return out
}

// RemoveUnnamed deletes the leftovers the user asked to remove (as Unnamed listed them), each only
// while no history row names it: under the lock of a change, so no change of another window gives
// one a row meanwhile. ErrBusy (store) when another window holds that lock.
func RemoveUnnamed(e *env.Env, items []Leftover) error {
	return store.LockedStrict(e, lockName, func() error {
		folders := unnamedMoved(e)
		var copies []string
		var errs error
		for _, it := range items {
			switch {
			case it.Folder && slices.Contains(folders, it.Path):
				errs = errors.Join(errs, e.RemoveTree(it.Path, movedDir(e)))
			case !it.Folder:
				copies = append(copies, it.Path)
			}
		}
		if len(copies) > 0 {
			errs = errors.Join(errs, store.RemoveUnnamedCopies(e, copies))
		}
		return errs
	})
}

// reconcile records in the history what happened to its rows without purrmit: an undone row's
// copy that an older build kept although no undo needs it, a turn-off whose entry the user put
// back by hand (or took out again), and a turn-off whose settings file is gone (or back). A row
// whose copy or file does not read is left as it is.
func reconcile(e *env.Env) {
	h, err := store.LoadHistory(e)
	if err != nil {
		return
	}
	back, gone := map[string]bool{}, map[string]bool{}
	var drop []string
	for _, row := range h.Rows {
		switch {
		case row.State == store.StateUndone && row.Copy:
			if !keepsMovedFolder(e, row) {
				drop = append(drop, row.ID)
			}
		case row.State == store.StateDone && row.Action == store.ActionOff && row.How == store.HowTakeOut && row.Copy:
			if b, ok := entryBack(e, row); ok && b != row.Back {
				back[row.ID] = b
			}
			if g, ok := fileGone(e, row); ok && g != row.FileGone {
				gone[row.ID] = g
			}
		}
	}
	if len(back) > 0 || len(gone) > 0 || len(drop) > 0 {
		_ = store.Reconcile(e, back, gone, drop)
	}
}

// fileGone reports whether the settings file a turn-off took its entry out of is not there any
// more. ok is false when that cannot be told: the copy does not read, or the file's place cannot
// be looked at (no rights, a drive not answering): only a file known to be gone counts.
func fileGone(e *env.Env, row store.HistoryRow) (gone, ok bool) {
	u, err := readUndo(e, row.ID)
	if err != nil || u.File == "" {
		return false, false
	}
	switch _, err := e.Lstat(u.File); {
	case err == nil:
		return false, true
	case errors.Is(err, fs.ErrNotExist):
		return true, true
	}
	return false, false
}

// keepsMovedFolder reports an undone row whose copy names a folder of the user's that its undo
// moved into purrmit's folder (a skill an install added, edited since): the copy is kept until the
// row expires. A copy that does not read may name one, and is kept too.
func keepsMovedFolder(e *env.Env, row store.HistoryRow) bool {
	if row.How != store.HowAdd {
		return false
	}
	u, err := readUndo(e, row.ID)
	if err != nil {
		return true
	}
	if u.Moved == "" {
		return false
	}
	_, err = e.Lstat(u.Moved)
	return !errors.Is(err, fs.ErrNotExist)
}

// entryBack reports whether the entry a turn-off took out of its file is in that file again,
// exactly as taken out (the same tree at the same place, whatever the formatting). ok is false
// when that cannot be told: the copy or the file does not read or parse, or the copy is of hooks
// (several handlers, put back one by one) or of a folder.
func entryBack(e *env.Env, row store.HistoryRow) (back, ok bool) {
	u, err := readUndo(e, row.ID)
	if err != nil || len(u.Hooks) > 0 || u.Moved != "" || u.Text == "" {
		return false, false
	}
	format, known := u.format()
	if !known {
		return false, false
	}
	taken, err := u.takenOut()
	if err != nil {
		return false, false
	}
	data, err := writer.Read(e, u.File)
	if err != nil {
		return false, false
	}
	if data == nil {
		return false, true
	}
	doc, err := formats.Parse(data, format)
	if err != nil {
		return false, false
	}
	now := at(doc.Root, u.entry())
	if now == nil {
		return false, true
	}
	return treeDigest(now) == treeDigest(taken), true
}
