package store

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gitua-dev/purrmit/internal/env"
)

// History action values.
const (
	ActionOff    = "off"
	ActionRemove = "remove"
	ActionNarrow = "narrow"
	ActionOn     = "on"
	// ActionInstall: a thing installed from a checked link.
	ActionInstall = "install"
)

// History method values.
const (
	HowSwitch  = "switch"
	HowTakeOut = "take-out"
	HowMove    = "move"
	HowRule    = "rule"
	// HowArgs: the arguments of a server rewritten (narrowing to a folder).
	HowArgs = "args"
	// HowAdd: an entry or a skill folder purrmit added (an install); its undo takes it away.
	HowAdd = "add"
)

// History state values.
const (
	StatePending = "pending"
	StateDone    = "done"
	StateUndone  = "undone"
)

const (
	historyFile      = "history.json"
	historyRetention = 30 * 24 * time.Hour
)

// History holds change metadata. The bytes needed for undo live in separate files.
type History struct {
	Schema int          `json:"schema"`
	Rows   []HistoryRow `json:"rows"`
	// Gone are rows the history let go of (expired, or dropped after a failed write) whose files
	// are not deleted yet: their copy, and for a row that holds a folder (HoldsFolder) that folder.
	// They are in no list; they name their files until those are gone, so a delete that failed is
	// tried again and nothing the history never named is ever deleted.
	Gone []HistoryRow `json:"gone,omitempty"`
}

// HistoryRow describes one change. The caller supplies display metadata and the digest.
type HistoryRow struct {
	ID       string     `json:"id"`
	Time     time.Time  `json:"time"`
	App      string     `json:"app"`
	Kind     string     `json:"kind"`
	Name     string     `json:"name"`
	Scope    string     `json:"scope"`
	Project  string     `json:"project"`
	File     string     `json:"file"`
	Action   string     `json:"action"`
	How      string     `json:"how"`
	Digest   string     `json:"digest"`
	Copy     bool       `json:"copy"`
	State    string     `json:"state"`
	UndoneAt *time.Time `json:"undone_at,omitempty"`
	// Ext is the ID of the record the change was made to (model.MakeID: no secret in it), so
	// «Увімкнути» finds the turn-off purrmit made to that very record; empty in older rows.
	Ext string `json:"ext,omitempty"`
	// FromOff marks a removal of a record purrmit had turned off. It wrote nothing to the
	// app, so its undo writes nothing either and the record is turned off again.
	FromOff bool `json:"from_off,omitempty"`
	// Install is the ID of the install the row belongs to: «Скасувати встановлення» undoes
	// every row with that ID.
	Install string `json:"install,omitempty"`
	// Folder is the folder a narrowing left the server (with "~" for the home folder), so that
	// the history distinguishes multiple narrowings of the same server. Empty
	// in older rows and for other actions.
	Folder string `json:"folder,omitempty"`
	// Back marks a turn-off whose entry is in its file again, put back by hand exactly as purrmit
	// took it out: the turn-off is no longer in effect, so its row and copy expire like any other.
	// Unset again when the entry is gone again.
	Back bool `json:"back,omitempty"`
	// BackAt is when Back was set: a turn-off that stayed in effect past the retention and was
	// then put back is kept for the retention from that moment, not from the turn-off. Empty while
	// Back is unset.
	BackAt *time.Time `json:"back_at,omitempty"`
	// FileGone marks a take-out turn-off whose settings file is not there any more (the app
	// removed, the file deleted): the entry cannot be put back, and purrmit does not create an
	// app's settings file from one entry, so the turn-off is no longer in effect and its row and
	// copy expire the retention after FileGoneAt, when the file was first seen gone. Unset again
	// when the file is back.
	FileGone   bool       `json:"file_gone,omitempty"`
	FileGoneAt *time.Time `json:"file_gone_at,omitempty"`
}

// ErrNoSuchChange means the history has no retained row with that ID.
var ErrNoSuchChange = errors.New("store: no such change")

var (
	errDamagedHistory = errors.New("store: damaged history")
	errHistoryState   = errors.New("store: invalid history state transition")
	historyID         = regexp.MustCompile(`^[a-z0-9-]+$`)
)

// pendingSettle: a pending row older than this was left by a window that stopped between
// writing the settings and recording it, or could not record it. The write most likely happened,
// and only the row's copy can put the entry back: the row counts as done (it is listed, its copy
// is kept, «Повернути» works). An undo checks the file anyway, so a write that did not happen
// reads as a conflict or as already back, never as a second change.
const pendingSettle = time.Minute

// expired reports a row past its time. A row lives for historyRetention, except a turn-off that is
// still in effect: its copy (the entry taken out, the folder moved away) is the only way back, so
// it stays for as long as the thing stays off. Turning it on again or undoing it ends that, and so
// does the entry put back by hand (Back) or its settings file gone (FileGone); the retention of
// such a row counts from when that was first seen (BackAt, FileGoneAt), not from the turn-off.
func expired(row HistoryRow, cutoff time.Time) bool {
	if row.State == StateDone && row.Action == ActionOff {
		switch {
		case row.Back && row.BackAt != nil:
			return row.BackAt.Before(cutoff)
		case row.Back:
			// Seen back by a build that kept no time: from the turn-off.
		case row.FileGone && row.FileGoneAt != nil:
			return row.FileGoneAt.Before(cutoff)
		default:
			return false
		}
	}
	return row.Time.Before(cutoff)
}

// settle turns pending rows older than pendingSettle into done ones.
func settle(h *History, now time.Time) {
	for i := range h.Rows {
		if h.Rows[i].State == StatePending && now.Sub(h.Rows[i].Time) > pendingSettle {
			h.Rows[i].State = StateDone
		}
	}
}

// HistoryRetention is how long a history row is kept (see expired).
const HistoryRetention = historyRetention

// ErrNoHistory: history.json is not there. LoadHistory reads that as an empty history; a caller
// about to delete what no row names asks LoadKeptHistory, so a history deleted, or a state folder
// copied without it, never reads as "no row names this".
var ErrNoHistory = errors.New("store: no history file")

// LoadHistory returns retained rows in chronological order.
func LoadHistory(e *env.Env) (*History, error) {
	h, err := LoadKeptHistory(e)
	if errors.Is(err, ErrNoHistory) {
		return &History{Schema: SchemaVersion, Rows: []HistoryRow{}}, nil
	}
	return h, err
}

// LoadKeptHistory is LoadHistory for a history that is on the disk and was read: ErrNoHistory when
// history.json is not there.
func LoadKeptHistory(e *env.Env) (*History, error) {
	h, err := readKeptHistory(e)
	if err != nil {
		return nil, err
	}
	settle(h, e.Now())
	cutoff := e.Now().Add(-historyRetention)
	h.Rows = slices.DeleteFunc(h.Rows, func(row HistoryRow) bool { return expired(row, cutoff) })
	slices.SortStableFunc(h.Rows, func(a, b HistoryRow) int { return a.Time.Compare(b.Time) })
	return h, nil
}

func readKeptHistory(e *env.Env) (*History, error) {
	path := filepath.Join(e.StateDir(), historyFile)
	info, err := e.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNoHistory
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errDamagedHistory
	}
	data, err := e.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return decodeHistory(data)
}

func decodeHistory(data []byte) (*History, error) {
	var disk struct {
		Schema int             `json:"schema"`
		Rows   json.RawMessage `json:"rows"`
		Gone   json.RawMessage `json:"gone"`
	}
	if json.Unmarshal(data, &disk) != nil || disk.Schema < 1 {
		return nil, errDamagedHistory
	}
	if disk.Schema > SchemaVersion {
		return nil, ErrNewerState
	}
	h := &History{Schema: disk.Schema}
	if json.Unmarshal(disk.Rows, &h.Rows) != nil || h.Rows == nil {
		return nil, errDamagedHistory
	}
	if len(disk.Gone) > 0 && json.Unmarshal(disk.Gone, &h.Gone) != nil {
		return nil, errDamagedHistory
	}
	ids := make(map[string]bool, len(h.Rows)+len(h.Gone))
	for _, row := range slices.Concat(h.Rows, h.Gone) {
		if !historyID.MatchString(row.ID) || !filepath.IsLocal(row.ID) || ids[row.ID] {
			return nil, errDamagedHistory
		}
		ids[row.ID] = true
	}
	return h, nil
}

// AddPending saves any copy before recording the change. A record that fails after its copy was
// written takes the copy away again; only a window that stops between the two leaves a copy no row
// names (UnnamedCopies).
func AddPending(e *env.Env, row HistoryRow, data []byte) (HistoryRow, error) {
	wrote := false
	err := updateHistory(e, func(h *History, now time.Time) error {
		for {
			row.ID = strconv.FormatInt(now.Unix(), 36) + "-" + strings.ToLower(rand.Text())
			if historyRowIndex(h, row.ID) < 0 {
				break
			}
		}
		row.Time, row.State, row.UndoneAt = now, StatePending, nil
		row.Copy = data != nil
		if row.Copy {
			wrote = true
			if err := writeHistoryCopy(e, row.ID, data); err != nil {
				return err
			}
		}
		h.Rows = append(h.Rows, row)
		return nil
	})
	if err != nil {
		if wrote {
			_ = removeCopyFile(e, historyCopiesDir(e), row.ID)
		}
		return HistoryRow{}, err
	}
	return row, nil
}

// Confirm records that a pending change applied.
func Confirm(e *env.Env, id string) error {
	return changeHistoryState(e, id, StatePending, StateDone, false)
}

// Drop removes a change and its copy.
func Drop(e *env.Env, id string) error {
	return updateHistory(e, func(h *History, _ time.Time) error {
		i := historyRowIndex(h, id)
		if i < 0 {
			return ErrNoSuchChange
		}
		letGo(h, h.Rows[i])
		h.Rows = slices.Delete(h.Rows, i, i+1)
		return nil
	})
}

// letGo keeps a row the history drops in Gone while it names a file: its copy.
func letGo(h *History, row HistoryRow) {
	if row.Copy {
		h.Gone = append(h.Gone, row)
	}
}

// HoldsFolder reports a row whose copy names a folder of purrmit's besides the copy itself (a
// skill moved away, or the place an install's undo moves a skill to). When such a row is let go
// of, it stays in Gone with its copy until the caller deleted that folder and calls ForgetGone.
func HoldsFolder(row HistoryRow) bool {
	return row.Copy && (row.How == HowMove || row.How == HowAdd)
}

// MarkUndone records that a completed change was undone. Its copy goes: the entry is back, and a
// copy may hold a key of its own.
func MarkUndone(e *env.Env, id string) error {
	return changeHistoryState(e, id, StateDone, StateUndone, false)
}

// MarkUndoneKeepingCopy is MarkUndone for an undo that moved something of the user's into
// purrmit's folder (a skill an install added, edited since): the copy names it, and it is kept until
// the row expires.
func MarkUndoneKeepingCopy(e *env.Env, id string) error {
	return changeHistoryState(e, id, StateDone, StateUndone, true)
}

// Reconcile records what the caller found the rows' changes to be now. back sets Back of done
// turn-offs (true: the entry is in its file again, exactly as taken out), gone sets FileGone
// (true: the settings file is not there); each takes the time of this update when it becomes
// true. dropCopy names undone rows whose copy no undo needs any more (an older build kept it);
// their copies go with this update. Rows of another state and IDs not retained are left as they
// are.
func Reconcile(e *env.Env, back, gone map[string]bool, dropCopy []string) error {
	return updateHistory(e, func(h *History, now time.Time) error {
		for i := range h.Rows {
			row := &h.Rows[i]
			off := row.State == StateDone && row.Action == ActionOff
			if b, ok := back[row.ID]; ok && off && b != row.Back {
				row.Back, row.BackAt = b, nil
				if b {
					row.BackAt = &now
				}
			}
			if g, ok := gone[row.ID]; ok && off && g != row.FileGone {
				row.FileGone, row.FileGoneAt = g, nil
				if g {
					row.FileGoneAt = &now
				}
			}
			if row.State == StateUndone && slices.Contains(dropCopy, row.ID) {
				row.Copy = false
			}
		}
		return nil
	})
}

func changeHistoryState(e *env.Env, id, from, to string, keepCopy bool) error {
	return updateHistory(e, func(h *History, now time.Time) error {
		i := historyRowIndex(h, id)
		if i < 0 {
			return ErrNoSuchChange
		}
		row := &h.Rows[i]
		if from == StatePending && to == StateDone && row.State == StateDone {
			return nil // settled meanwhile (a window that stood still for pendingSettle)
		}
		if row.State != from {
			return errHistoryState
		}
		row.State = to
		if to == StateUndone {
			row.UndoneAt = &now
			row.Copy = row.Copy && keepCopy
		}
		return nil
	})
}

func historyRowIndex(h *History, id string) int {
	return slices.IndexFunc(h.Rows, func(row HistoryRow) bool { return row.ID == id })
}

// Prune drops expired rows and deletes the copies the history no longer needs (pruneHistoryCopies).
func Prune(e *env.Env) error { return updateHistory(e, nil) }

// historyReadPause, when set (tests), runs between reading the history and writing it back.
var historyReadPause func()

func updateHistory(e *env.Env, edit func(*History, time.Time) error) error {
	return LockedStrict(e, historyFile, func() error {
		h, err := readKeptHistory(e)
		if historyReadPause != nil {
			historyReadPause()
		}
		missing := errors.Is(err, ErrNoHistory)
		if missing {
			h, err = &History{Schema: SchemaVersion, Rows: []HistoryRow{}}, nil
		}
		if err != nil {
			return err
		}
		now := e.Now()
		cutoff := now.Add(-historyRetention)
		settle(h, now)
		before, gone := len(h.Rows), len(h.Gone)
		h.Rows = slices.DeleteFunc(h.Rows, func(row HistoryRow) bool {
			if expired(row, cutoff) {
				letGo(h, row)
				return true
			}
			return false
		})
		if edit != nil {
			if err := edit(h, now); err != nil {
				return err
			}
		}
		if edit != nil || len(h.Rows) != before || len(h.Gone) != gone {
			if err := writeHistory(e, h); err != nil {
				return err
			}
		}
		if missing {
			// No history was read, so nothing it named is let go of now, and the files there
			// are not this history's to delete (history.json deleted, a state folder copied
			// without it).
			return nil
		}
		// The rows are committed before their copies go: a copy is deleted only once no row
		// that could be listed names it. Explicit pruning reports cleanup failures; a committed
		// edit can still be used on success.
		err = pruneHistoryCopies(e, h)
		if edit == nil {
			return err
		}
		return nil
	})
}

// writeHistory replaces history.json with h.
func writeHistory(e *env.Env, h *History) error {
	data, err := json.MarshalIndent(h, "", "  ")
	if err != nil {
		return errDamagedHistory
	}
	if len(data)+1 > env.MaxFileSize {
		return env.ErrTooLarge
	}
	return e.WriteFileAtomic(filepath.Join(e.StateDir(), historyFile), append(data, '\n'), 0o600)
}
