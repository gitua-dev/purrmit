package actions

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/writer"
)

// located is an entry found again in its file by the app's own reader.
type located struct {
	file   string
	format formats.Format
	// role is what the entry is for clients.FromCopy (clients.RoleServer).
	role string
	// entry is the path of the entry from the root of the file.
	entry writer.Path
	// key is the path of the key a switch sets (HowSwitch); empty for a take-out.
	key writer.Path
	// on is the value of the key that turns the entry on (most apps: true).
	on bool
	// before is the file as the locator read it when read is set (nil: it was missing): the plan
	// is made from these bytes, so an entry replaced between the locator's read and the plan's
	// is caught by the plan's own check at Apply.
	before []byte
	read   bool
	// deps are the other files whose content decided the target (a settings chain, a team's
	// .mcp.json): Apply writes nothing when one of them changed since.
	deps []fileDep
}

// fileDep is a file as it was read while planning; data nil: it was missing.
type fileDep struct {
	path string
	data []byte
}

// readDep reads a file for a dependency: nil when it is missing.
func readDep(e *env.Env, path string) (fileDep, error) {
	data, err := writer.Read(e, path)
	if err != nil {
		return fileDep{}, err
	}
	return fileDep{path: path, data: data}, nil
}

// undoOf starts the undo file of a change of ext at loc.
func undoOf(ext *model.Extension, loc located) undoFile {
	return undoFile{
		Version: undoVersion, App: string(ext.Client), Role: loc.role, Scope: ext.Scope.Code(),
		File: loc.file, Project: ext.Project, Format: formatName(loc.format), Entry: pathOf(loc.entry),
	}
}

// rowOf fills the history row of a change of ext.
func rowOf(e *env.Env, ext *model.Extension, action, how, digest string) store.HistoryRow {
	return store.HistoryRow{
		App: string(ext.Client), Kind: ext.Kind.Code(), Name: ext.Name, Scope: ext.Scope.Code(),
		Project: ext.Project, File: e.TildePath(ext.File), Action: action, How: how, Digest: digest,
		Ext: ext.ID,
	}
}

func actionOf(act Action) string {
	switch act {
	case Off:
		return store.ActionOff
	case Remove:
		return store.ActionRemove
	}
	return store.ActionOn
}

// readDoc reads and parses the file of a located entry for a plan.
func readDoc(e *env.Env, loc located) ([]byte, *formats.Doc, error) {
	before, err := loc.before, error(nil)
	if !loc.read {
		before, err = writer.Read(e, loc.file)
	}
	if err != nil {
		return nil, nil, err
	}
	if before == nil {
		return nil, nil, ErrGone
	}
	doc, err := formats.Parse(before, loc.format)
	if err != nil {
		return nil, nil, ErrGone
	}
	return before, doc, nil
}

// takeOut plans taking a located entry out of its file, keeping its exact text as the copy.
func takeOut(e *env.Env, ext *model.Extension, act Action, loc located) (*Change, error) {
	before, doc, err := readDoc(e, loc)
	if err != nil {
		return nil, err
	}
	plan, err := writer.Make(loc.file, loc.format, before, writer.Delete(loc.entry))
	if errors.Is(err, writer.ErrNotFound) {
		return nil, ErrGone
	}
	if err != nil {
		return nil, err
	}
	u := undoOf(ext, loc)
	u.Text = plan.Removed[0]
	if made := madeFor(e, loc.file, loc.entry); len(made) > 0 && onlyHolds(at(doc.Root, made), loc.entry[len(made):]) {
		if plan, err = writer.Make(loc.file, loc.format, before, writer.Delete(made)); err != nil {
			return nil, err
		}
	}
	data, err := json.Marshal(u)
	if err != nil {
		return nil, err
	}
	row := rowOf(e, ext, actionOf(act), store.HowTakeOut, digest(u.Text))
	return &Change{plan: plan, add: &row, copy: data, deps: loc.deps}, nil
}

// madeFor is the map purrmit made in file to put entry into, as the last install of the entry
// remembers it (undoFile.Created); empty when the map was there before, when purrmit did not
// install the entry or no longer remembers that it did. The entry that leaves such a map empty
// takes it along, whichever way it leaves: the file is then as it was before the install.
func madeFor(e *env.Env, file string, entry writer.Path) writer.Path {
	h, err := store.LoadHistory(e)
	if err != nil {
		return nil
	}
	for _, row := range slices.Backward(h.Rows) {
		if row.How != store.HowAdd || row.State != store.StateDone || !row.Copy {
			continue
		}
		u, err := readUndo(e, row.ID)
		if err != nil || u.File != file || !slices.Equal(u.entry(), entry) {
			continue
		}
		made, _ := u.Created.writer()
		if len(made) >= len(entry) || !slices.Equal(made, entry[:len(made)]) {
			return nil
		}
		return made
	}
	return nil
}

// allMadeFor reports a map of file that purrmit made and that holds only what it installed there:
// one more server put into it shares it.
func allMadeFor(e *env.Env, file string, servers *formats.Node, key writer.Path) bool {
	if servers == nil || len(servers.Members) == 0 {
		return false
	}
	for _, m := range servers.Members {
		if len(madeFor(e, file, append(slices.Clone(key), writer.K(m.Key)))) == 0 {
			return false
		}
	}
	return true
}

// prepareRemoveCopy is «Прибрати» on a record purrmit turned off: the app's file does not change,
// the row of the turn-off is replaced by one of a removal with the same copy, kept 30 days from
// now, and the record leaves the list.
func prepareRemoveCopy(e *env.Env, ext *model.Extension) (*Change, error) {
	h, err := store.LoadHistory(e)
	if err != nil {
		return nil, err
	}
	old, ok := findRow(h, ext.TakenOut)
	if !ok || old.State != store.StateDone || old.Action != store.ActionOff || (old.How != store.HowTakeOut && old.How != store.HowMove) || !old.Copy {
		return nil, ErrUndone
	}
	data, err := store.ReadCopy(e, old.ID)
	if err != nil {
		return nil, err
	}
	row := old
	row.ID, row.Action, row.FromOff = "", store.ActionRemove, true
	return &Change{add: &row, copy: data, drop: old.ID}, nil
}

func findRow(h *store.History, id string) (store.HistoryRow, bool) {
	for _, row := range h.Rows {
		if row.ID == id {
			return row, true
		}
	}
	return store.HistoryRow{}, false
}

// AddTakenOut adds to the apps the records of the entries purrmit took out of their files and
// still keeps copies of (turned off, not removed): rebuilt by the app's own entry reader, with
// StateDisabledByPurrmit. A record whose entry is in the file again (the user added it
// back) is not added twice: the live one is shown, and the history still offers the copy.
// A damaged history or copy adds nothing; the history screen says so.
func AddTakenOut(e *env.Env, apps []clients.AppResult) {
	h, err := store.LoadHistory(e)
	if err != nil {
		return
	}
	for _, row := range h.Rows {
		if row.State != store.StateDone || row.Action != store.ActionOff || (row.How != store.HowTakeOut && row.How != store.HowMove) || !row.Copy {
			continue
		}
		u, err := readUndo(e, row.ID)
		if err != nil {
			continue
		}
		c, err := u.copied()
		if err != nil {
			continue
		}
		ext, ok := clients.FromCopy(e, c)
		if !ok {
			continue
		}
		ext.TakenOut = row.ID
		for i := range apps {
			app := &apps[i]
			if app.Spec.ID != ext.Client || hasID(app, ext.ID) {
				continue
			}
			// A hook's name may be taken meanwhile by another program of its file (the names
			// of one file are numbered in file order): two rows of one file never share it.
			for n, first := 2, ext.Name; hasName(app, &ext); n++ {
				ext.Name = first + " #" + strconv.Itoa(n)
			}
			app.Extensions = append(app.Extensions, ext)
			app.Present = true
		}
	}
}

// hasName reports another record of the same kind in the same file with ext's name.
func hasName(app *clients.AppResult, ext *model.Extension) bool {
	for i := range app.Extensions {
		if x := &app.Extensions[i]; x.Kind == ext.Kind && x.File == ext.File && x.Name == ext.Name && x.Parent == "" {
			return true
		}
	}
	return false
}

func hasID(app *clients.AppResult, id string) bool {
	for i := range app.Extensions {
		if app.Extensions[i].ID == id {
			return true
		}
	}
	return false
}
