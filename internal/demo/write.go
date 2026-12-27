package demo

import (
	"strings"
	"time"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
)

// The demo actions write nothing: every plan's Apply is nil, so the interface
// shows the questions and the results of the real apps (with the line that nothing was changed)
// and the made-up computer stays as it was. The ways mirror internal/actions: an app without a
// switch takes the entry out (asked first), a skill's folder is moved, Codex flips its switch.

// narrowable are the demo servers with a known folder argument, and the folders they have.
var narrowable = map[string][]string{
	"filesystem": {Home + "/Documents"},
	"notes-sync": {Home + "/Notes", Home + "/Work/notes"},
}

// Writer is the demo's way to the actions: the texts of every step, no file touched.
func Writer() *tui.Writer {
	return &tui.Writer{
		Offer:    offer,
		TurnsOff: func(e *model.Extension) bool { return e.Synced == nil && e.Kind != model.KindSetting },
		Prepare:  prepare,
		Folders:  func(_ *clients.AppResult, e *model.Extension) []string { return narrowable[e.Name] },
		Narrow:   narrow,
		History:  func() ([]store.HistoryRow, error) { return history(), nil },
		Undo:     undo,
		Demo:     true,
		Install:  Installer(),
		Skill:    SkillWriter(),
	}
}

// The rows of a made-up install begin with installRow, and those of a skill with skillRow: the undo
// of a skill, as any change of one, touches folders only.
const (
	installRow = "demo-inst-"
	skillRow   = installRow + "skill-"
)

// undo puts a made-up row back: an install's row takes the thing out of its own app, any other row
// puts Claude Desktop's entry back.
func undo(id string, _ bool) (*tui.Plan, error) {
	rest, skill := strings.CutPrefix(id, skillRow)
	rest, install := strings.CutPrefix(rest, installRow)
	if skill || install {
		if _, app, ok := strings.Cut(rest, "-"); ok {
			return &tui.Plan{How: store.HowAdd, Restart: model.ClientID(app), RestartToSee: skill}, nil
		}
	}
	return &tui.Plan{How: store.HowTakeOut, Restart: claudeDesktop}, nil
}

// offer: narrow where a folder argument is known, turn off, remove; turn on and remove for what is
// off, by the app's own switch or by purrmit.
func offer(_ *clients.AppResult, e *model.Extension) tui.CardActions {
	if e.State == model.StateDisabled || e.State == model.StateDisabledByPurrmit {
		return tui.CardActions{List: []tui.Action{tui.ActionTurnOn, tui.ActionRemove}}
	}
	ca := tui.CardActions{}
	if e.Synced != nil {
		// Account extensions cannot be changed here.
		return tui.CardActions{Notes: []tui.Words{tui.Text(i18n.NoteSynced)}}
	}
	if _, ok := narrowable[e.Name]; ok {
		ca.List = append(ca.List, tui.ActionNarrow)
	} else if e.Kind == model.KindLocalServer {
		ca.CannotNarrow = true
	}
	ca.List = append(ca.List, tui.ActionTurnOff)
	// The app handles plugin uninstalls. purrmit can toggle a Codex hook but never removes it.
	switch {
	case e.Kind == model.KindPlugin && e.Client == codex:
		ca.Notes = append(ca.Notes, tui.Text(i18n.NotePluginRemoveCodex))
	case e.Kind == model.KindPlugin:
		ca.Notes = append(ca.Notes, tui.Text(i18n.NotePluginRemove))
	case e.Kind == model.KindHook && e.Client == codex:
	default:
		ca.List = append(ca.List, tui.ActionRemove)
	}
	return ca
}

func prepare(_ *clients.AppResult, e *model.Extension, a tui.Action) (*tui.Plan, error) {
	p := &tui.Plan{How: store.HowTakeOut, Restart: e.Client, RestartToSee: e.Kind == model.KindSkill}
	switch {
	case a == tui.ActionTurnOn:
		p.How = store.HowSwitch
	case e.Kind == model.KindSkill:
		p.How = store.HowMove
	case e.Client == codex || e.Kind == model.KindPlugin:
		p.How = store.HowSwitch
	}
	return p, nil
}

// narrow accepts a folder under the home folder; "~" and "/" are wider than any server has.
func narrow(_ *clients.AppResult, e *model.Extension, folder string) (*tui.Plan, error) {
	f := strings.TrimSpace(folder)
	if f != "~" && f != "/" && !strings.HasPrefix(f, "~/") && !strings.HasPrefix(f, Home+"/") {
		return nil, &tui.WriteError{Fail: tui.FailNoFolder, Path: f}
	}
	if now := narrowable[e.Name]; len(now) == 1 && (f == now[0] || strings.Replace(f, "~", Home, 1) == now[0]) {
		return nil, &tui.WriteError{Fail: tui.FailSame}
	}
	return &tui.Plan{How: store.HowArgs, Wider: f == "~" || f == "/", Restart: e.Client}, nil
}

// history is a made-up history of changes: a server installed three days ago, one entry taken out
// today, one turned off and put back yesterday.
func history() []store.HistoryRow {
	undone := Now.Add(-20 * time.Hour)
	return []store.HistoryRow{
		{
			ID: "demo-inst-0-claude-code", Time: Now.Add(-72 * time.Hour), App: string(claudeCode), Kind: model.KindLocalServer.Code(),
			Name: "memory", Scope: "user", File: fileClaudeCode, Action: store.ActionInstall,
			How: store.HowAdd, Copy: true, State: store.StateDone, Install: "demo-inst-0",
		},
		{
			ID: "demo-1", Time: Now.Add(-26 * time.Hour), App: string(codex), Kind: model.KindLocalServer.Code(),
			Name: "github", Scope: "user", File: "~/.codex/config.toml", Action: store.ActionOff,
			How: store.HowSwitch, Copy: true, State: store.StateUndone, UndoneAt: &undone,
		},
		{
			ID: "demo-2", Time: Now.Add(-time.Hour), App: string(claudeDesktop), Kind: model.KindLocalServer.Code(),
			Name: "filesystem", Scope: "user", File: "~/Library/Application Support/Claude/claude_desktop_config.json",
			Action: store.ActionRemove, How: store.HowTakeOut, Copy: true, State: store.StateDone,
		},
	}
}
