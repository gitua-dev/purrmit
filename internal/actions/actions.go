// Package actions carries out what the user asks on a card: turn off, turn on, remove, and undo
// from the history of changes. Every action takes one path:
//
//  1. Prepare finds the entry again with the app's own reader and makes a verified plan of the
//     file (internal/writer); nothing is written yet, so the interface can ask first.
//  2. Apply, holding the actions lock: the copy and the history row as pending
//     (store.AddPending), the write (writer.Apply, which checks the file did not change since the
//     plan), then the row confirmed; a failed write drops the row and its copy.
//
// Which key of which file an action changes is decided here, one function per app and kind
// (claudecode.go); the writer knows formats only, the clients package reads only.
package actions

import (
	"bytes"
	"errors"
	"fmt"
	"slices"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/writer"
)

// Action is what the user asked for on a card.
type Action uint8

// Actions of a card.
const (
	// Off is «Вимкнути».
	Off Action = iota + 1
	// Remove is «Прибрати».
	Remove
	// On is «Увімкнути»: puts back what purrmit turned off.
	On
	// Narrow is «Звузити до папки»: prepared with PrepareNarrow, which takes the folder.
	Narrow
)

// Errors of preparing. The errors of writing are the writer's (ErrChanged, ErrLink,
// ErrProtected, ErrUnsafe), passed on as they are.
var (
	// ErrNotOffered: purrmit does not do this action for this entry in this version.
	ErrNotOffered = errors.New("actions: not offered for this entry")
	// ErrGone: the entry is not in the file any more (changed since the scan).
	ErrGone = errors.New("actions: the entry is not in the file any more")
	// ErrConflict: an undo would put a copy back where an entry with the same name is now, or
	// where the entry changed since purrmit left it. The interface asks «Замінити його
	// збереженою копією?» and prepares again with replace.
	ErrConflict = errors.New("actions: the entry changed since purrmit left it")
	// ErrArgsChanged is the ErrConflict of narrowed arguments changed since: they go back as one
	// array, so the undo would also take away what the user changed in them.
	ErrArgsChanged = fmt.Errorf("%w: its arguments", ErrConflict)
	// ErrNoFile: the settings file a copy goes back into is gone. purrmit does not create an
	// app's main settings file from one entry.
	ErrNoFile = errors.New("actions: the settings file is gone")
	// ErrUndone: the change was already undone, or is not finished.
	ErrUndone = errors.New("actions: the change cannot be undone")
	// ErrNoCopy: the copy a history row needs is gone, damaged or cannot be read: that row can
	// never be put back.
	ErrNoCopy = errors.New("actions: the copy of the change is gone or damaged")
)

// lockName is the lock that makes the steps of one action one step for other windows of purrmit.
// The history has its own lock inside, so this one has another name.
const lockName = "actions"

// Change is one prepared action: verified, nothing written yet.
type Change struct {
	plan             *writer.Plan // nil: no settings file changes (removing what purrmit already took out)
	hookSource       string       // a separate file whose handler indexes the plan uses
	hookSourceBefore []byte
	move             *moveOp     // a folder moved in place of a file write (skills)
	skill            *skillWrite // a skill folder written by an install
	installed        *Installed  // what an install plans, for the screens
	// add is the history row to record, with its copy; nil: none (an undo).
	add  *store.HistoryRow
	copy []byte
	// undo is the row this change undoes, drop the row it replaces.
	undo, drop string
	// wider: a narrowing to a folder outside the ones the server has (describe.go).
	wider bool
	// anchor is the project folder of the change an undo undoes, settled from the file it wrote
	// and the app's layout (undoAnchor); "" outside any project.
	anchor string
	// deps are files besides the plan's own that decided the change; any change of one since
	// Prepare is ErrChanged.
	deps []fileDep
}

// Restart reports whether the app reads the changed file only at startup. The result then says
// to restart it. Every app of v0.1 does.
func (c *Change) Restart() bool { return c.plan != nil || c.move != nil || c.skill != nil }

// RestartToSee reports a change that wrote only to folders the app reads, such as a
// skill install. No settings file changed, so the app cannot undo it by saving old
// settings. The app sees the folder change on restart.
func (c *Change) RestartToSee() bool { return c.plan == nil && (c.move != nil || c.skill != nil) }

// Apply carries out a prepared change and returns its history row (zero for an undo). Nothing is
// written when the file changed since Prepare; then prepare again.
func (c *Change) Apply(e *env.Env) (row store.HistoryRow, err error) {
	err = store.LockedStrict(e, lockName, func() error {
		if err := c.rowsStill(e); err != nil {
			return err
		}
		for _, d := range c.deps {
			now, err := writer.Read(e, d.path)
			if errors.Is(err, writer.ErrHeld) {
				return err
			}
			if err != nil || (now == nil) != (d.data == nil) || !bytes.Equal(now, d.data) {
				return writer.ErrChanged
			}
		}
		if c.hookSource != "" {
			got, err := e.ReadFile(c.hookSource)
			if writer.Held(err) {
				return writer.Refused(err, c.hookSource)
			}
			if err != nil || !bytes.Equal(got, c.hookSourceBefore) {
				return writer.ErrChanged
			}
		}
		if c.add != nil {
			if row, err = store.AddPending(e, *c.add, c.copy); err != nil {
				return err
			}
		}
		// Links above the project the change is made in are the user's own way to it, as links
		// above the home are (env.ResolveForWrite).
		we := e.WithProject(c.project())
		write := func() error { return nil }
		switch {
		case c.plan != nil:
			write = func() error { return writer.Apply(we, c.plan) }
		case c.move != nil:
			write = func() error { return c.move.do(we) }
		case c.skill != nil:
			write = func() error { return c.skill.do(we) }
		}
		if err := write(); err != nil {
			var other *errMovedOther
			if c.add != nil && errors.As(err, &other) {
				// What moved lies where the row's copy names it: the row stays, so the history can
				// put it back.
				return errors.Join(err, store.Confirm(e, row.ID))
			}
			if c.add != nil {
				err = errors.Join(err, store.Drop(e, row.ID))
			}
			return err
		}
		if c.add != nil {
			if err := store.Confirm(e, row.ID); err != nil {
				return err
			}
			row.State = store.StateDone
		}
		if c.undo != "" {
			mark := store.MarkUndone
			if c.move != nil && within(c.move.to, movedDir(e)) {
				mark = store.MarkUndoneKeepingCopy
			}
			if err := mark(e, c.undo); err != nil {
				return err
			}
		}
		if c.drop != "" {
			if err := store.Drop(e, c.drop); err != nil {
				return err
			}
		}
		// Moved folders whose rows are gone go with them; a failure here leaves them for the
		// next change and does not fail this one.
		_ = sweepMoved(e)
		return nil
	})
	return row, err
}

// project is the project folder of the change: for an undo the one settled when it was prepared
// (never a field of the history read again), else that of the record the change was found in by
// discovery; "" for a change outside any project.
func (c *Change) project() string {
	if c.undo != "" {
		return c.anchor
	}
	if c.add != nil {
		return c.add.Project
	}
	return ""
}

// undoOwnTurnOff plans «Увімкнути» of a record purrmit itself turned off with a switch or a rule
// as the undo of that turn-off: the key or rule purrmit added goes away and a value it
// changed gets its old one back, instead of a second write of the opposite value (a pinned `true`
// in a file that outranks the team's, a second appended rule). Only when the newest row of the
// record is that turn-off, still done, and the undo plans without a conflict; otherwise the usual
// «Увімкнути» runs.
func undoOwnTurnOff(e *env.Env, ext *model.Extension) (*Change, bool) {
	h, err := store.LoadHistory(e)
	if err != nil {
		return nil, false
	}
	if ext.ID == "" {
		return nil, false
	}
	for i := len(h.Rows) - 1; i >= 0; i-- {
		row := h.Rows[i]
		if row.Ext != ext.ID || row.State == store.StateUndone {
			continue
		}
		if row.State != store.StateDone || row.Action != store.ActionOff || (row.How != store.HowSwitch && row.How != store.HowRule) {
			return nil, false
		}
		c, err := PrepareUndo(e, row.ID, false)
		if err != nil {
			return nil, false
		}
		return c, true
	}
	return nil, false
}

// rowsStill checks, under the lock of actions, that the history rows this change undoes or
// replaces are still done: another window may have put them back, removed them or let them
// expire since Prepare. Nothing is written otherwise.
func (c *Change) rowsStill(e *env.Env) error {
	if c.undo == "" && c.drop == "" {
		return nil
	}
	h, err := store.LoadHistory(e)
	if err != nil {
		return err
	}
	for _, id := range []string{c.undo, c.drop} {
		if id == "" {
			continue
		}
		row, ok := findRow(h, id)
		if !ok {
			return store.ErrNoSuchChange
		}
		if row.State != store.StateDone {
			return ErrUndone
		}
	}
	return nil
}

// Offered lists the actions purrmit can do for a record now, in the order of the card: those its
// row has for the record's state and that Prepare does not refuse as not offered. Whether an action
// can be done depends on the files (which settings file rejects a server, which rule turns a skill
// off), so the card never offers what would only answer «not offered». Nothing is written.
func Offered(e *env.Env, ext *model.Extension) []Action {
	var out []Action
	for _, act := range candidates(ext) {
		if act == Narrow {
			if _, err := narrowTarget(e, ext); err == nil {
				out = append(out, act)
			}
			continue
		}
		if _, err := Prepare(e, ext, act); !errors.Is(err, ErrNotOffered) && !errors.Is(err, ErrUndone) {
			out = append(out, act)
		}
	}
	return out
}

// TurnsOff reports whether a record has a way to be turned off at all, before looking at the files.
func TurnsOff(ext *model.Extension) bool {
	r, ok := rule(ext)
	return ok && r.off != ""
}

// candidates are the actions a record's row has for its state, before looking at the files.
func candidates(ext *model.Extension) []Action {
	if ext.State == model.StateDisabledByPurrmit {
		if ext.TakenOut == "" {
			return nil
		}
		return []Action{On, Remove}
	}
	r, ok := rule(ext)
	if !ok {
		return nil
	}
	var out []Action
	switch {
	case (r.off == store.HowSwitch || r.off == store.HowRule) && ext.State == model.StateDisabled:
		out = append(out, On)
	case r.off != "" && ext.State != model.StateDisabled:
		out = append(out, Off)
	}
	if r.remove != "" {
		out = append(out, Remove)
	}
	if r.narrow {
		out = append(out, Narrow)
	}
	return out
}

// Prepare plans an action on a record found by the last scan.
func Prepare(e *env.Env, ext *model.Extension, act Action) (*Change, error) {
	return writable(e)(prepare(e, ext, act))
}

func prepare(e *env.Env, ext *model.Extension, act Action) (*Change, error) {
	if ext.State == model.StateDisabledByPurrmit {
		switch act {
		case On:
			return PrepareUndo(e, ext.TakenOut, false)
		case Remove:
			return prepareRemoveCopy(e, ext)
		}
		return nil, ErrNotOffered
	}
	if act == Narrow || !slices.Contains(candidates(ext), act) {
		// Narrowing needs the folder: PrepareNarrow.
		return nil, ErrNotOffered
	}
	if act == On {
		if c, ok := undoOwnTurnOff(e, ext); ok {
			return c, nil
		}
	}
	r, _ := rule(ext)
	how := r.off
	if act == Remove {
		how = r.remove
	}
	if how == store.HowMove {
		return prepareMove(e, ext, act)
	}
	if r.prepare != nil {
		return r.prepare(e, ext, act, how)
	}
	loc, err := r.locate(e, ext)
	if err != nil {
		return nil, err
	}
	switch how {
	case store.HowTakeOut:
		return takeOut(e, ext, act, loc)
	case store.HowSwitch:
		return flip(e, ext, act, loc)
	}
	return nil, ErrNotOffered
}
