// Package writeui wires the interface's actions (tui.Writer) to internal/actions on this computer:
// the interface plans, asks, and applies through these functions only, and every
// error comes back as a *tui.WriteError that names what the user is told.
package writeui

import (
	"errors"
	"strings"

	"github.com/gitua-dev/purrmit/internal/actions"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
	"github.com/gitua-dev/purrmit/internal/verdict"
	"github.com/gitua-dev/purrmit/internal/writer"
)

// New is the writer of the interface on the computer of e.
func New(e *env.Env) *tui.Writer {
	return &tui.Writer{
		Offer:    func(_ *clients.AppResult, ext *model.Extension) tui.CardActions { return offer(e, ext) },
		TurnsOff: actions.TurnsOff,
		Prepare: func(_ *clients.AppResult, ext *model.Extension, a tui.Action) (*tui.Plan, error) {
			c, err := actions.Prepare(e, ext, actionOf(a))
			if err != nil {
				return nil, writeError(e, err, ext.File)
			}
			return seenBy(planOf(e, c, ext.Client), e, ext), nil
		},
		Folders: func(_ *clients.AppResult, ext *model.Extension) []string {
			folders, _ := actions.NarrowFolders(e, ext)
			return folders
		},
		Narrow: func(_ *clients.AppResult, ext *model.Extension, folder string) (*tui.Plan, error) {
			c, err := actions.PrepareNarrow(e, ext, folder)
			if err != nil {
				we := writeError(e, err, ext.File)
				if we.Fail == tui.FailNoFolder {
					we.Path = folder
				}
				return nil, we
			}
			return seenBy(planOf(e, c, ext.Client), e, ext), nil
		},
		History: func() ([]store.HistoryRow, error) {
			// Opening the history is where expired rows lose their copies for a user who changes
			// nothing more; a busy or failing cleanup waits for next time.
			_ = store.Prune(e)
			h, err := store.LoadHistory(e)
			if err != nil {
				return nil, &tui.WriteError{Fail: tui.FailHistory, Err: err}
			}
			return h.Rows, nil
		},
		Undo:    func(id string, replace bool) (*tui.Plan, error) { return undo(e, id, replace) },
		Back:    func(row store.HistoryRow) *model.Extension { return back(e, row) },
		Install: newInstaller(e),
		Skill:   newSkillWriter(e),
	}
}

// The order of a card's actions: narrow, turn off or on, remove.
var cardOrder = []actions.Action{actions.Narrow, actions.Off, actions.On, actions.Remove}

func offer(e *env.Env, ext *model.Extension) tui.CardActions {
	offered := actions.Offered(e, ext)
	var ca tui.CardActions
	for _, a := range cardOrder {
		for _, o := range offered {
			if o == a {
				ca.List = append(ca.List, tuiAction(a))
			}
		}
	}
	active := ext.State != model.StateDisabled && ext.State != model.StateDisabledByPurrmit
	if ext.Kind == model.KindLocalServer && active && len(ca.List) > 0 && ca.List[0] != tui.ActionNarrow {
		ca.CannotNarrow = true
	}
	for _, l := range actions.Limits(ext) {
		ca.Notes = append(ca.Notes, limitWords(ext, l))
	}
	return ca
}

func limitWords(ext *model.Extension, l actions.Limit) tui.Words {
	switch l {
	case actions.LimitTeamServer:
		return tui.Text(i18n.NoteTeamServer)
	case actions.LimitSharedFolder, actions.LimitSharedFolderRemove:
		names := ""
		for i, id := range ext.AlsoIn {
			if i > 0 {
				names += ", "
			}
			names += present.AppName(id)
		}
		if l == actions.LimitSharedFolderRemove {
			return tui.Text(i18n.NoteSharedFolderRemove, i18n.Args{"apps": names})
		}
		return tui.Text(i18n.NoteSharedFolder, i18n.Args{"apps": names})
	case actions.LimitSynced:
		return tui.Text(i18n.NoteSynced)
	case actions.LimitPluginRemove:
		return tui.Text(i18n.NotePluginRemove)
	case actions.LimitPluginRemoveCodex:
		return tui.Text(i18n.NotePluginRemoveCodex)
	}
	return tui.Text(i18n.NoteReview)
}

// undo plans «Повернути». A conflict is told apart: one «Замінити» resolves (FailConflict), and
// one it does not (FailBlocked: a TOML table, a hook's program back with other handlers, a folder
// of the same name), found by planning the replace too; nothing is written either way.
func undo(e *env.Env, id string, replace bool) (*tui.Plan, error) {
	h, err := store.LoadHistory(e)
	if err != nil {
		return nil, &tui.WriteError{Fail: tui.FailHistory, Err: err}
	}
	var row store.HistoryRow
	for _, r := range h.Rows {
		if r.ID == id {
			row = r
		}
	}
	file := row.File
	if file == "~" || strings.HasPrefix(file, "~/") || strings.HasPrefix(file, `~\`) {
		file = e.Home + file[1:]
	}
	c, err := actions.PrepareUndo(e, id, replace)
	if errors.Is(err, actions.ErrConflict) && !replace {
		if _, again := actions.PrepareUndo(e, id, true); errors.Is(again, actions.ErrConflict) {
			return nil, &tui.WriteError{Fail: tui.FailBlocked, Err: err}
		}
	}
	if err != nil {
		return nil, writeError(e, err, file)
	}
	return planOf(e, c, model.ClientID(row.App)), nil
}

// back is the record an undo of row leaves in its app, as a scan would find and check it then; nil
// when the undo cannot be planned or brings nothing back. An entry the undo would replace is not
// it: the saved copy is.
func back(e *env.Env, row store.HistoryRow) *model.Extension {
	c, err := actions.PrepareUndo(e, row.ID, false)
	if errors.Is(err, actions.ErrConflict) {
		c, err = actions.PrepareUndo(e, row.ID, true)
	}
	if err != nil {
		return nil
	}
	after := c.After(e)
	if after == nil {
		return nil
	}
	if row.Project != "" {
		// The app reads a project's settings when it runs there.
		after.Cwd = row.Project
	}
	return inventory.Find(after, model.ClientID(row.App), func(ext *model.Extension) bool { return ext.ID == row.Ext })
}

func planOf(e *env.Env, c *actions.Change, app model.ClientID) *tui.Plan {
	p := &tui.Plan{How: c.How(), Team: c.Team(), Wider: c.Wider(), AlreadyBack: c.AlreadyBack()}
	if c.Restart() {
		p.Restart = app
		p.RestartToSee = c.RestartToSee()
	}
	file := c.File()
	if in := c.Installed(); file == "" && in != nil {
		file = in.File
	}
	p.Apply = func() error {
		_, err := c.Apply(e)
		if err != nil {
			return writeError(e, err, file)
		}
		return nil
	}
	return p
}

// seenBy adds to a plan what its record looks like now, so the change is remembered as seen
// once it is written.
func seenBy(p *tui.Plan, e *env.Env, ext *model.Extension) *tui.Plan {
	p.Seen = map[string]map[string]string{ext.ID: verdict.Fingerprint(e, ext)}
	return p
}

// writeError names what the user is told for an error of internal/actions or the writer.
func writeError(e *env.Env, err error, file string) *tui.WriteError {
	fail := tui.FailOther
	switch {
	case errors.Is(err, writer.ErrChanged):
		fail = tui.FailChanged
	case errors.Is(err, store.ErrBusy):
		fail = tui.FailBusy
	case errors.Is(err, actions.ErrNoCopy):
		fail = tui.FailNoCopy
	case errors.Is(err, writer.ErrProtected):
		fail = tui.FailProtected
	case errors.Is(err, writer.ErrHeld):
		fail = tui.FailHeld
	case errors.Is(err, writer.ErrLink):
		fail = tui.FailLink
	case errors.Is(err, writer.ErrUnsafe):
		fail = tui.FailUnsafe
	case errors.Is(err, actions.ErrGone), errors.Is(err, writer.ErrNotFound), errors.Is(err, actions.ErrNotOffered):
		fail = tui.FailGone
	case errors.Is(err, actions.ErrNoFile):
		fail = tui.FailNoFile
	case errors.Is(err, actions.ErrConflict):
		fail = tui.FailConflict
	case errors.Is(err, actions.ErrNoFolder):
		fail = tui.FailNoFolder
	case errors.Is(err, actions.ErrSame):
		fail = tui.FailSame
	case errors.Is(err, actions.ErrUndone), errors.Is(err, store.ErrNoSuchChange):
		fail = tui.FailUndone
	case writer.Held(err):
		// A refusal of the system a reader on the way did not name.
		fail = tui.FailHeld
	}
	we := &tui.WriteError{Fail: fail, Err: err, Replaces: errors.Is(err, actions.ErrArgsChanged)}
	if fail == tui.FailProtected || fail == tui.FailHeld || fail == tui.FailLink {
		we.Path = e.TildePath(file)
	}
	return we
}

func actionOf(a tui.Action) actions.Action {
	switch a {
	case tui.ActionNarrow:
		return actions.Narrow
	case tui.ActionTurnOff:
		return actions.Off
	case tui.ActionTurnOn:
		return actions.On
	}
	return actions.Remove
}

func tuiAction(a actions.Action) tui.Action {
	switch a {
	case actions.Narrow:
		return tui.ActionNarrow
	case actions.Off:
		return tui.ActionTurnOff
	case actions.On:
		return tui.ActionTurnOn
	}
	return tui.ActionRemove
}
