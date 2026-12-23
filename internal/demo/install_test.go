package demo

import (
	"context"
	"errors"
	"testing"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
)

// The demo links offer installs for a server with a folder argument
// and a key (four apps, one with the same release, one only shown, one where the name is taken),
// its fresh release with the one before it, a skill with a file that is not text, a server in
// every app already, and a bad skill that can be installed only «попри це». Nothing is written.
func TestDemoInstall(t *testing.T) {
	var in tui.Input
	Fill(&in)
	inst := in.Write.Install
	if inst == nil {
		t.Fatal("the demo offers no install")
	}
	apps := in.Load(nil).Apps
	report := func(link string) *check.Report {
		t.Helper()
		r, err := Checker(Env(), 0)(context.Background(), link, true, nil)
		if err != nil {
			t.Fatalf("%s: %v", link, err)
		}
		return r
	}
	states := func(r *check.Report) map[model.ClientID]tui.InstallTarget {
		out := map[model.ClientID]tui.InstallTarget{}
		for _, tg := range inst.Targets(r, tui.InstallChoice{}, apps) {
			out[tg.App] = tg
		}
		return out
	}

	ok := report(LinkOK)
	o := inst.Offer(ok)
	if o.Not != 0 || o.Folders != tui.FolderAskOneOrHome || len(o.Keys) != 1 || !o.Keys[0].Secret || o.Previous != "" {
		t.Errorf("notes-sync 1.4.2 offers %+v", o)
	}
	st := states(ok)
	if len(st) != 5 || st["vscode"].State != tui.InstallSame || st["antigravity"].State != tui.InstallReadOnly ||
		st["codex"].Name != "notes-sync-2" || !st["claude-code"].Tickable() || !st["claude-desktop"].Tickable() {
		t.Errorf("notes-sync 1.4.2 step 2 %+v", st)
	}

	look := report(LinkLook)
	if o := inst.Offer(look); o.Previous != LinkOK {
		t.Errorf("the fresh release offers %q before it", o.Previous)
	}
	if st := states(look); st["vscode"].State != tui.InstallReplace || st["vscode"].Was != "1.4.2" || st["vscode"].Record == nil {
		t.Errorf("the fresh release in VS Code %+v", st["vscode"])
	}

	_, err := Checker(Env(), 0)(context.Background(), LinkSeveral, true, nil)
	var several *check.Failure
	if !errors.As(err, &several) {
		t.Fatal("several")
	}
	f := report(several.Choices[0].Link)
	if o := inst.Offer(f); o.Not != 0 || o.Unread != "" {
		t.Errorf("a skill of the list offers %+v", o)
	}
	if st := states(f); st["claude-desktop"].State != tui.InstallNoSkills || !st["codex"].Tickable() {
		t.Errorf("a skill's step 2 %+v", st)
	}

	mem := report(LinkInstalled)
	for app, tg := range states(mem) {
		if app != "antigravity" && (tg.State != tui.InstallSame || tg.Record == nil) {
			t.Errorf("memory in %s: %+v", app, tg)
		}
	}

	bad := report(LinkBad)
	if bad.Verdict() != model.VerdictBad || inst.Offer(bad).Not != 0 {
		t.Errorf("the bad skill: verdict %v, offer %+v", bad.Verdict(), inst.Offer(bad))
	}
	if st := states(bad); st["claude-code"].State != tui.InstallOccupied {
		t.Errorf("pdf-tools in Claude Code %+v", st["claude-code"])
	}

	// A plan writes nothing; the rows of the install are what the undo finds, once.
	var ticked []tui.InstallTarget
	for _, tg := range inst.Targets(ok, tui.InstallChoice{}, apps) {
		if tg.Tickable() {
			ticked = append(ticked, tg)
		}
	}
	plan, err := inst.Prepare(ok, tui.InstallChoice{Folder: Home + "/Notes", Values: map[string]string{"NOTES_TOKEN": "x"}}, ticked)
	if err != nil || len(plan.Apps) != 3 {
		t.Fatalf("prepare %+v %v", plan, err)
	}
	for _, a := range plan.Apps {
		if a.Plan.Apply != nil {
			t.Errorf("%s: the demo writes", a.App)
		}
	}
	rows, _ := inst.Rows(plan.ID)
	if len(rows) != 3 || rows[0].App != "codex" || rows[0].Action != store.ActionInstall {
		t.Errorf("rows %+v", rows)
	}
	for _, row := range rows {
		if p, err := in.Write.Undo(row.ID, false); err != nil || p.Restart != model.ClientID(row.App) {
			t.Errorf("undo of %s: %+v %v", row.App, p, err)
		}
	}
	if _, err := inst.Prepare(ok, tui.InstallChoice{Values: map[string]string{"NOTES_TOKEN": "a\x07b"}}, ticked); err == nil {
		t.Error("a key with a control character is planned")
	}
	if _, err := inst.Folder("~/Notez"); err == nil {
		t.Error("a folder that is not there is taken")
	}
	if f, err := inst.Folder("~/Notes"); err != nil || f != Home+"/Notes" {
		t.Errorf("~/Notes: %q %v", f, err)
	}
	// The history shows one made-up install.
	hist, _ := in.Write.History()
	n := 0
	for _, row := range hist {
		if row.Action == store.ActionInstall {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d install rows in the history", n)
	}
}
