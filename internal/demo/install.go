package demo

import (
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
)

// The demo links show every kind of installation choice after a check.
// notes-sync (LinkOK) is a server with a folder argument and a key that four apps can
// take: VS Code has the same release already, Codex has another notes-sync (the name is taken),
// Antigravity is only shown. Its newest release (LinkLook) is fresh, so the release before it is
// offered, and VS Code's entry is replaced. The skills of LinkSeveral carry a picture that is not
// text; the bad skill (LinkBad) can be installed only after «Поставити попри це», and Claude Code
// holds another pdf-tools. The memory server (LinkInstalled) is in every app already. Every plan's
// Apply is nil: nothing is written, and Done says so.

// installDescription is what the made-up author says about the key.
const installDescription = "Create it at notes.example/settings/tokens"

// installer remembers the made-up installs of this run, so «Скасувати встановлення» finds their rows.
type installer struct {
	mu   sync.Mutex
	seq  int
	rows map[string][]store.HistoryRow
}

// Installer is the demo's install: the texts of every step, no file touched.
func Installer() *tui.Installer {
	in := &installer{rows: map[string][]store.HistoryRow{}}
	return &tui.Installer{
		Offer:   installOffer,
		Folder:  installFolder,
		Targets: installTargets,
		Prepare: in.prepare,
		Rows:    in.history,
	}
}

func installOffer(r *check.Report) tui.InstallOffer {
	o := tui.InstallOffer{Not: r.Installable()}
	if o.Not != 0 {
		return o
	}
	if r.Ext.Kind == model.KindSkill {
		o.Name = r.Ext.Name
		o.Unread = present.UnreadInstalled(r.Ext.Bundle)
		return o
	}
	o.Name = r.Ext.Name
	if r.Ext.Name == "notes-sync" {
		o.Folders = tui.FolderAskOneOrHome
		o.Keys = []check.Key{{Name: "NOTES_TOKEN", Description: installDescription, Secret: true, Required: true}}
		if r.Package != nil && r.Package.Version == "1.5.0" {
			o.Previous = LinkOK
		}
	}
	return o
}

// folders are the folders of the made-up home.
var folders = []string{"Documents", "Notes", "Projects", "Work", "Work/notes"}

// installFolder takes a folder of the made-up home, written with "~" or in full, as the real
// check of a folder does; any other is not there.
func installFolder(typed string) (string, error) {
	f := strings.TrimSuffix(strings.TrimSpace(typed), "/")
	switch {
	case f == "~" || f == Home:
		return Home, nil
	case strings.HasPrefix(f, "~/"):
		f = Home + f[1:]
	}
	for _, known := range folders {
		if f == Home+"/"+known {
			return f, nil
		}
	}
	return "", &tui.WriteError{Fail: tui.FailNoFolder, Path: strings.TrimSpace(typed)}
}

// installTargets is step 2 of the demo, by the thing checked.
func installTargets(r *check.Report, _ tui.InstallChoice, apps []clients.AppResult) []tui.InstallTarget {
	name := r.Ext.Name
	state := map[model.ClientID]tui.InstallState{}
	var was string
	taken := map[model.ClientID]string{}
	switch {
	case r.Ext.Kind == model.KindSkill:
		state[claudeDesktop], state[vscode] = tui.InstallNoSkills, tui.InstallNoSkills
		if name == BadSkill {
			state[claudeCode] = tui.InstallOccupied
		}
	case name == "memory":
		for _, id := range []model.ClientID{claudeCode, claudeDesktop, vscode, codex} {
			state[id] = tui.InstallSame
		}
	case name == "notes-sync":
		state[vscode] = tui.InstallSame
		if r.Package != nil && r.Package.Version != "1.4.2" {
			state[vscode], was = tui.InstallReplace, "1.4.2"
		}
		taken[codex] = "notes-sync-2"
	}
	var out []tui.InstallTarget
	for _, id := range []model.ClientID{claudeCode, claudeDesktop, vscode, codex, antigravity} {
		t := tui.InstallTarget{App: id, State: tui.InstallCan, Name: name}
		if s, ok := state[id]; ok {
			t.State = s
		}
		if id == antigravity {
			t.State = tui.InstallReadOnly
		}
		if n, ok := taken[id]; ok {
			t.Name = n
		}
		switch t.State {
		case tui.InstallReplace:
			t.Was = was
			t.Record = record(apps, id, name)
		case tui.InstallSame, tui.InstallOccupied:
			t.Record = record(apps, id, name)
			if t.Record == nil {
				// The made-up memory server is listed once, in VS Code.
				t.Record = record(apps, vscode, name)
			}
		}
		if t.State != tui.InstallCan && t.State != tui.InstallReplace {
			t.Name = ""
		}
		out = append(out, t)
	}
	return out
}

// record is the record of the name in an app of the scan on screen.
func record(apps []clients.AppResult, app model.ClientID, name string) *model.Extension {
	for a := range apps {
		if apps[a].Spec.ID != app {
			continue
		}
		for i := range apps[a].Extensions {
			if e := &apps[a].Extensions[i]; e.Name == name && e.Parent == "" {
				return e
			}
		}
	}
	return nil
}

// prepare plans the made-up install: a plan per app that writes nothing, and the rows the undo
// will find. A value with a control character is refused as the real seam refuses it.
func (in *installer) prepare(r *check.Report, c tui.InstallChoice, ticked []tui.InstallTarget) (*tui.Install, error) {
	for _, v := range c.Values {
		for _, ch := range strings.TrimFunc(v, unicode.IsSpace) {
			if unicode.IsControl(ch) {
				return nil, &tui.WriteError{Fail: tui.FailKeyChars}
			}
		}
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	id := c.ID
	if id == "" {
		in.seq++
		id = installRow + strconv.Itoa(in.seq)
		if r.Ext.Kind == model.KindSkill {
			id = skillRow + strconv.Itoa(in.seq)
		}
	}
	inst := &tui.Install{ID: id}
	for _, t := range ticked {
		name := t.Name
		if name == "" {
			name = r.Ext.Name
		}
		inst.Apps = append(inst.Apps, tui.InstallApp{App: t.App, Name: name, Plan: &tui.Plan{
			How: store.HowAdd, Restart: t.App, RestartToSee: r.Ext.Kind == model.KindSkill,
		}})
		row := store.HistoryRow{
			ID: id + "-" + string(t.App), Time: Now, App: string(t.App), Kind: r.Ext.Kind.Code(), Name: name,
			Scope: "user", Action: store.ActionInstall, How: store.HowAdd, Copy: true, State: store.StateDone, Install: id,
		}
		// Newest first, as the real rows come.
		in.rows[id] = append([]store.HistoryRow{row}, in.rows[id]...)
	}
	return inst, nil
}

// history are the rows of a made-up install; the undo takes them away.
func (in *installer) history(id string) ([]store.HistoryRow, error) {
	in.mu.Lock()
	defer in.mu.Unlock()
	rows := in.rows[id]
	delete(in.rows, id)
	return rows, nil
}
