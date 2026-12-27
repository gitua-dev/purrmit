package demo

import (
	"slices"
	"testing"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

func demoRecord(t *testing.T, apps []clients.AppResult, app model.ClientID, name string) *model.Extension {
	t.Helper()
	ref, ok := find(apps, app, name)
	if !ok {
		t.Fatalf("no %s in %s", name, app)
	}
	return &apps[ref.App].Extensions[ref.Ext]
}

// What is off is turned on, whoever turned it off: the app or purrmit.
func TestDemoOffersToTurnOnWhatIsOff(t *testing.T) {
	var in tui.Input
	Fill(&in)
	for _, app := range in.Load(nil).Apps {
		for i := range app.Extensions {
			e := &app.Extensions[i]
			if e.Parent != "" {
				continue
			}
			off := e.State == model.StateDisabled || e.State == model.StateDisabledByPurrmit
			list := in.Write.Offer(&app, e).List
			if off && (!slices.Contains(list, tui.ActionTurnOn) || slices.Contains(list, tui.ActionTurnOff) || slices.Contains(list, tui.ActionNarrow)) {
				t.Errorf("%s is off and offers %v", e.Name, list)
			}
			if !off && slices.Contains(list, tui.ActionTurnOn) {
				t.Errorf("%s is on and offers %v", e.Name, list)
			}
		}
	}
}

// A change of a skill touches folders only: the app is restarted to see it, and has no old settings
// to write over it. The settings of a server it has.
func TestDemoSkillRestartsToSee(t *testing.T) {
	var in tui.Input
	Fill(&in)
	apps := in.Load(nil).Apps
	skill := demoRecord(t, apps, claudeCode, BadSkill)
	for _, a := range []tui.Action{tui.ActionTurnOff, tui.ActionRemove} {
		if p, err := in.Write.Prepare(nil, skill, a); err != nil || !p.RestartToSee {
			t.Errorf("action %v of a skill: %+v %v", a, p, err)
		}
	}
	for _, kind := range []model.Kind{model.KindSkill, model.KindLocalServer} {
		r := &check.Report{Ext: model.Extension{Kind: kind, Name: "thing"}}
		inst, err := in.Write.Install.Prepare(r, tui.InstallChoice{}, []tui.InstallTarget{{App: claudeCode, Name: "thing"}})
		if err != nil {
			t.Fatal(err)
		}
		want := kind == model.KindSkill
		if got := inst.Apps[0].Plan.RestartToSee; got != want {
			t.Errorf("install of a %s: restart to see %v", kind.Code(), got)
		}
		rows, err := in.Write.Install.Rows(inst.ID)
		if err != nil || len(rows) != 1 {
			t.Fatalf("rows %+v %v", rows, err)
		}
		p, err := in.Write.Undo(rows[0].ID, false)
		if err != nil || p.RestartToSee != want || p.Restart != claudeCode {
			t.Errorf("undo of a %s: %+v %v", kind.Code(), p, err)
		}
	}
	plan, err := in.Write.Skill.Prepare([]tui.SkillTarget{{App: claudeCode}})
	if err != nil || !plan.Apps[0].Plan.RestartToSee {
		t.Errorf("the skill for agents: %+v %v", plan, err)
	}
	if p, err := in.Write.Skill.Remove(tui.SkillTarget{App: claudeCode}); err != nil || !p.RestartToSee {
		t.Errorf("the skill for agents taken away: %+v %v", p, err)
	}
}

// Every action is followed by a new scan, and the answers given before it stay.
func TestDemoAnswersOutliveAScan(t *testing.T) {
	var in tui.Input
	Fill(&in)
	inv := in.Load(nil)
	bad, _ := find(inv.Apps, claudeCode, BadSkill)
	hub, _ := find(inv.Apps, codex, EveryActionHook)
	if err := in.Answer(inv.Apps, []verdict.Ref{bad}, store.AnswerKeep); err != nil {
		t.Fatal(err)
	}
	if err := in.Answer(inv.Apps, []verdict.Ref{hub}, store.AnswerMine); err != nil {
		t.Fatal(err)
	}
	var refs []verdict.Ref
	for _, th := range verdict.UpdatedThings(inv.Apps) {
		refs = append(refs, th.Refs...)
	}
	if err := in.AcceptUpdates(inv.Apps, refs); err != nil {
		t.Fatal(err)
	}
	before := verdict.Machine(inv.Apps)
	if after := verdict.Machine(in.Load(nil).Apps); after != before {
		t.Errorf("before the scan %+v, after it %+v", before, after)
	}
}
