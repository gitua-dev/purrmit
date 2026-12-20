package store

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"time"

	"github.com/gitua-dev/purrmit/internal/env"
)

var errHistoryCopyType = errors.New("store: unexpected history copy file type")

func historyCopiesDir(e *env.Env) string {
	return filepath.Join(e.StateDir(), "copies")
}

func checkHistoryCopiesDir(e *env.Env, dir string) error {
	info, err := e.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errHistoryCopyType
	}
	return nil
}

func writeHistoryCopy(e *env.Env, id string, data []byte) error {
	if len(data) > env.MaxFileSize {
		return env.ErrTooLarge
	}
	dir := historyCopiesDir(e)
	err := checkHistoryCopiesDir(e, dir)
	if errors.Is(err, fs.ErrNotExist) {
		err = e.MkdirAll(dir, 0o700)
	}
	if err != nil {
		return err
	}
	return e.WriteFileAtomic(filepath.Join(dir, id), data, 0o600)
}

// ReadCopy returns the private bytes associated with a retained history row.
func ReadCopy(e *env.Env, id string) ([]byte, error) {
	h, err := LoadHistory(e)
	if err != nil {
		return nil, err
	}
	i := historyRowIndex(h, id)
	if i < 0 {
		return nil, ErrNoSuchChange
	}
	if !h.Rows[i].Copy {
		return nil, fs.ErrNotExist
	}
	return readCopyFile(e, id)
}

// readCopyFile reads the copy file of id.
func readCopyFile(e *env.Env, id string) ([]byte, error) {
	dir := historyCopiesDir(e)
	if err := checkHistoryCopiesDir(e, dir); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, id)
	info, err := e.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errHistoryCopyType
	}
	return e.ReadFile(path)
}

// pruneHistoryCopies deletes the copies the history no longer needs, each named by its own row:
// that of every retained row that keeps none (an undone change), and that of every row the
// history let go of (Gone) that holds nothing else; such a row leaves Gone once its copy is
// gone. A delete that fails is tried again at the next cleanup; Leftovers counts what waits. A
// copy no row names is never deleted here (UnnamedCopies).
func pruneHistoryCopies(e *env.Env, h *History) error {
	dir := historyCopiesDir(e)
	if err := checkHistoryCopiesDir(e, dir); err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		dir = ""
	}
	var cleanupErr error
	remove := func(id string) bool {
		if dir == "" {
			return true
		}
		err := removeCopyFile(e, dir, id)
		if err != nil {
			cleanupErr = errors.Join(cleanupErr, err)
		}
		return err == nil
	}
	for _, row := range h.Rows {
		if !row.Copy {
			remove(row.ID)
		}
	}
	before := len(h.Gone)
	h.Gone = slices.DeleteFunc(h.Gone, func(row HistoryRow) bool {
		return !HoldsFolder(row) && remove(row.ID)
	})
	if len(h.Gone) != before {
		cleanupErr = errors.Join(cleanupErr, writeHistory(e, h))
	}
	return cleanupErr
}

// removeCopyFile deletes the copy of id from the copies folder dir; one that is not there is gone
// already. Anything but a regular file is not purrmit's and is left alone.
func removeCopyFile(e *env.Env, dir, id string) error {
	if err := checkHistoryCopiesDir(e, dir); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	path := filepath.Join(dir, id)
	info, err := e.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errHistoryCopyType
	}
	if err := e.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Leftovers counts the copies the next cleanup deletes: those of rows that keep none or that the
// history let go of, whose delete failed so far. It changes nothing (for `doctor`).
func Leftovers(e *env.Env) (int, error) {
	h, err := LoadKeptHistory(e)
	if errors.Is(err, ErrNoHistory) {
		return 0, nil // the cleanup deletes nothing without a history
	}
	if err != nil {
		return 0, err
	}
	dir := historyCopiesDir(e)
	if err := checkHistoryCopiesDir(e, dir); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return 0, nil
		}
		return 0, err
	}
	var waiting []string
	for _, row := range h.Rows {
		if !row.Copy {
			waiting = append(waiting, row.ID)
		}
	}
	for _, row := range h.Gone {
		if !HoldsFolder(row) {
			waiting = append(waiting, row.ID)
		}
	}
	n := 0
	for _, id := range waiting {
		if info, err := e.Lstat(filepath.Join(dir, id)); err == nil && info.Mode().IsRegular() {
			n++
		}
	}
	return n, nil
}

// UnnamedCopies lists the copies no row of the history names, retained or let go of: their row was
// lost (history.json deleted or put back from an older copy) or never written. No cleanup deletes
// them; they wait for the user (RemoveUnnamedCopies). A history that is not there names nothing; one
// that cannot be read lists nothing.
func UnnamedCopies(e *env.Env) ([]string, error) {
	h, err := LoadKeptHistory(e)
	if errors.Is(err, ErrNoHistory) {
		h, err = &History{}, nil
	}
	if err != nil {
		return nil, err
	}
	return unnamedCopies(e, h)
}

func unnamedCopies(e *env.Env, h *History) ([]string, error) {
	dir := historyCopiesDir(e)
	if err := checkHistoryCopiesDir(e, dir); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	entries, err := e.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	named := map[string]bool{}
	for _, row := range slices.Concat(h.Rows, h.Gone) {
		named[row.ID] = true
	}
	var out []string
	for _, entry := range entries {
		if entry.Type().IsRegular() && !named[entry.Name()] {
			out = append(out, filepath.Join(dir, entry.Name()))
		}
	}
	return out, nil
}

// RemoveUnnamedCopies deletes the copies of paths the user asked to remove, each only while it is
// still a copy no row names (under the lock of the history, so no change names it meanwhile).
func RemoveUnnamedCopies(e *env.Env, paths []string) error {
	return LockedStrict(e, historyFile, func() error {
		h, err := LoadKeptHistory(e)
		if errors.Is(err, ErrNoHistory) {
			h, err = &History{}, nil
		}
		if err != nil {
			return err
		}
		now, err := unnamedCopies(e, h)
		if err != nil {
			return err
		}
		var errs error
		for _, p := range paths {
			if slices.Contains(now, p) {
				errs = errors.Join(errs, removeCopyFile(e, historyCopiesDir(e), filepath.Base(p)))
			}
		}
		return errs
	})
}

// GoneRows lists the rows the history let go of that still hold a folder (HoldsFolder): the
// caller deletes that folder and then calls ForgetGone. Nothing without a history on the disk.
func GoneRows(e *env.Env) ([]HistoryRow, error) {
	h, err := LoadKeptHistory(e)
	if errors.Is(err, ErrNoHistory) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []HistoryRow
	for _, row := range h.Gone {
		if HoldsFolder(row) {
			out = append(out, row)
		}
	}
	return out, nil
}

// ReadGoneCopy returns the copy of a row of GoneRows: it names the folder the row holds.
func ReadGoneCopy(e *env.Env, id string) ([]byte, error) {
	h, err := LoadKeptHistory(e)
	if err != nil {
		return nil, err
	}
	if historyRowIndex(&History{Rows: h.Gone}, id) < 0 {
		return nil, ErrNoSuchChange
	}
	return readCopyFile(e, id)
}

// ForgetGone ends a row of GoneRows once the caller deleted the folder it holds: its copy goes and
// the row leaves the history.
func ForgetGone(e *env.Env, id string) error {
	return updateHistory(e, func(h *History, _ time.Time) error {
		i := historyRowIndex(&History{Rows: h.Gone}, id)
		if i < 0 {
			return ErrNoSuchChange
		}
		if err := removeCopyFile(e, historyCopiesDir(e), id); err != nil {
			return err
		}
		h.Gone = slices.Delete(h.Gone, i, i+1)
		return nil
	})
}
