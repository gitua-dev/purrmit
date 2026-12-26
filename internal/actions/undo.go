package actions

import (
	"errors"
	"fmt"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/writer"
)

// PrepareUndo plans «Повернути» of a history row (and «Увімкнути» of a record purrmit took out).
// When the entry changed since purrmit left it, or a new entry took its name where a copy goes
// back, it is ErrConflict unless replace is true (the user said «Замінити»).
func PrepareUndo(e *env.Env, id string, replace bool) (*Change, error) {
	return writable(e)(prepareUndo(e, id, replace))
}

func prepareUndo(e *env.Env, id string, replace bool) (*Change, error) {
	h, err := store.LoadHistory(e)
	if err != nil {
		return nil, err
	}
	row, ok := findRow(h, id)
	if !ok {
		return nil, store.ErrNoSuchChange
	}
	if row.State != store.StateDone || !row.Copy {
		return nil, ErrUndone
	}
	u, err := readUndo(e, id)
	if err != nil {
		return nil, err
	}
	// The project is settled before anything of the change is read through a link.
	anchor, err := undoAnchor(e, row, u)
	if err != nil {
		return nil, err
	}
	c, err := prepareUndoOf(e, id, row, u, replace)
	if c != nil {
		c.anchor = anchor
	}
	return c, err
}

// prepareUndoOf plans the undo of row, whose copy u is read and whose project is settled.
func prepareUndoOf(e *env.Env, id string, row store.HistoryRow, u *undoFile, replace bool) (*Change, error) {
	if row.Action == store.ActionRemove && row.FromOff {
		return undoRemoveCopy(e, row)
	}
	if row.How == store.HowAdd {
		return undoAdd(e, id, row, u, replace)
	}
	if row.How == store.HowMove {
		move, err := moveBack(e, u)
		if err != nil {
			return nil, err
		}
		return &Change{move: move, undo: id}, nil
	}
	format, _ := u.format()
	before, err := writer.Read(e, u.File)
	if err != nil {
		return nil, err
	}
	if before == nil {
		return nil, ErrNoFile
	}
	doc, err := formats.Parse(before, format)
	if err != nil {
		return nil, fmt.Errorf("%w: the file does not parse: %w", writer.ErrUnsafe, err)
	}
	var edit writer.Edit
	var more []writer.Edit
	switch row.How {
	case store.HowTakeOut:
		if len(u.Hooks) > 0 {
			edit, more, err = hooksBack(u, doc)
			break
		}
		edit, err = putBack(u, doc, replace)
	case store.HowSwitch:
		if len(u.HookSwitches) > 0 {
			return undoHookSwitches(e, id, u, before, doc, replace)
		}
		edit, err = switchBack(u, row, doc, replace)
	case store.HowArgs:
		edit, err = argsBack(u, row, doc, replace)
	case store.HowRule:
		if len(u.List) > 0 {
			edit, err = listBack(u, doc)
			break
		}
		fallthrough
	default:
		if undo := undoers[row.How]; undo != nil {
			edit, err = undo(u, row, doc, replace)
		} else {
			err = ErrUndone
		}
	}
	if errors.Is(err, errAlreadyBack) {
		return &Change{undo: id}, nil
	}
	if err != nil {
		return nil, err
	}
	plan, err := writer.Make(u.File, format, before, append([]writer.Edit{edit}, more...)...)
	if err != nil {
		return nil, err
	}
	return &Change{plan: plan, undo: id}, nil
}

// undoRemoveCopy undoes «Прибрати» of a record purrmit had turned off. That removal wrote
// nothing to the app, so neither does its undo. The record is turned off by purrmit again, under a
// new row with the same copy, and the removal is marked as put back.
func undoRemoveCopy(e *env.Env, row store.HistoryRow) (*Change, error) {
	data, err := store.ReadCopy(e, row.ID)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoCopy, err)
	}
	off := row
	off.ID, off.Action, off.FromOff, off.UndoneAt = "", store.ActionOff, false, nil
	return &Change{add: &off, copy: data, undo: row.ID}, nil
}

// AlreadyBack tells that an undo writes nothing: what the change did is gone already (the entry or
// the folder an add wrote was removed another way, or the file was put back by hand). Applying it
// only marks the row undone, and the screens report that no write was needed.
func (c *Change) AlreadyBack() bool {
	return c.undo != "" && c.plan == nil && c.move == nil && c.skill == nil && c.add == nil
}

// Before is e with the settings file of the change as it was read for the plan, for reading only: with
// After it tells what the change itself does to a record, whatever else happens to the file. nil when
// the change writes no settings file that was there.
func (c *Change) Before(e *env.Env) *env.Env {
	if c.plan == nil || c.plan.Before == nil {
		return nil
	}
	return e.WithFile(c.plan.Path, c.plan.Before)
}

// After is e as the undo of a removal, a turn-off or a rewriting would leave it, for reading only:
// the app's own reader finds in it what comes back. nil when the undo changes nothing the app reads.
func (c *Change) After(e *env.Env) *env.Env {
	switch {
	case c.plan != nil:
		return e.WithFile(c.plan.Path, c.plan.After)
	case c.move != nil:
		if info, err := e.Lstat(c.move.from); err == nil {
			return e.WithFolder(c.move.to, clients.MovedFolder(e, info, c.move.from, c.move.to))
		}
	}
	return nil
}

// errAlreadyBack: the file is already as it was before the change (the user did it by hand); the
// undo only marks the row.
var errAlreadyBack = errors.New("actions: already as before")

// undoers are the undo functions of the ways an app's own rule file adds (HowRule): one per app,
// registered by its file of rules.
var undoers = map[string]func(u *undoFile, row store.HistoryRow, doc *formats.Doc, replace bool) (writer.Edit, error){}

// putBack puts a taken-out entry back where it was: in JSON its value under its key (the key
// goes to the end of its object), in TOML its tables at the end of the file.
func putBack(u *undoFile, doc *formats.Doc, replace bool) (writer.Edit, error) {
	if at(doc.Root, u.entry()) != nil {
		if !replace {
			return writer.Edit{}, ErrConflict
		}
		if doc.Format == formats.TOML {
			// A table cannot be replaced by appending another of the same name; the user
			// removes the new one first. Not offered by the interface for TOML.
			return writer.Edit{}, ErrConflict
		}
	}
	if doc.Format == formats.TOML {
		return writer.AppendText(u.Text), nil
	}
	value, err := writer.RawJSON(u.Text)
	if err != nil {
		return writer.Edit{}, fmt.Errorf("%w: %w", errBadUndo, err)
	}
	return writer.Set(u.entry(), value), nil
}

// switchBack sets a switch back to what it was before purrmit set it: the value it had, or no
// key at all. An entry changed since (its digest differs from what purrmit left) is a conflict.
func switchBack(u *undoFile, row store.HistoryRow, doc *formats.Doc, replace bool) (writer.Edit, error) {
	entry := at(doc.Root, u.entry())
	if entry == nil {
		return writer.Edit{}, ErrGone
	}
	if treeDigest(entry) != row.Digest && !replace {
		return writer.Edit{}, ErrConflict
	}
	key, _ := u.Switch.writer()
	if len(key) == 0 {
		return writer.Edit{}, errBadUndo
	}
	if u.Was == nil {
		if at(doc.Root, key) == nil {
			return writer.Edit{}, ErrConflict
		}
		if created, _ := u.Created.writer(); len(created) > 0 && onlyHolds(at(doc.Root, created), key[len(created):]) {
			return writer.Delete(created), nil
		}
		return writer.Delete(key), nil
	}
	return writer.Set(key, writer.Bool(*u.Was)), nil
}

// listBack undoes a change of a list of strings: takes out the item purrmit added (the last
// occurrence of its value, wherever it moved), or adds back the item purrmit took out.
func listBack(u *undoFile, doc *formats.Doc) (writer.Edit, error) {
	list, _ := u.List.writer()
	i := listIndex(at(doc.Root, list), u.Item)
	if u.Taken {
		if i >= 0 {
			return writer.Edit{}, errAlreadyBack
		}
		return writer.Append(list, writer.String(u.Item)), nil
	}
	if i < 0 {
		return writer.Edit{}, errAlreadyBack
	}
	if n := at(doc.Root, list); u.ListNew && len(n.Items) == 1 {
		return writer.Delete(list), nil
	}
	return writer.Delete(append(list, writer.I(i))), nil
}

// listIndex is the index of the last string item equal to item, -1 when there is none.
func listIndex(list *formats.Node, item string) int {
	if list == nil || list.Kind != formats.Array {
		return -1
	}
	for i := len(list.Items) - 1; i >= 0; i-- {
		if s, ok := list.Items[i].Str(); ok && s == item {
			return i
		}
	}
	return -1
}

// onlyHolds reports an object that holds nothing but the chain of keys rest (and its value).
func onlyHolds(n *formats.Node, rest writer.Path) bool {
	for _, st := range rest {
		if n == nil || n.Kind != formats.Object || len(n.Members) != 1 || st.Index >= 0 || n.Members[0].Key != st.Key {
			return false
		}
		n = n.Members[0].Value
	}
	return true
}
