package demo

import (
	"github.com/gitua-dev/purrmit/internal/agentskill"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
)

// The demo's skill screen shows the same app statuses as a real install, with plans that write nothing.

var demoSkillStates = map[agentskill.State]tui.SkillState{
	agentskill.Missing:     tui.SkillMissing,
	agentskill.Added:       tui.SkillAdded,
	agentskill.Stale:       tui.SkillStale,
	agentskill.Occupied:    tui.SkillOccupied,
	agentskill.AccountOnly: tui.SkillAccountOnly,
	agentskill.NotYet:      tui.SkillNotYet,
}

// SkillWriter is the demo's agent skill: the screens of every step, no file touched.
func SkillWriter() *tui.SkillWriter {
	return &tui.SkillWriter{
		Targets: func(apps []clients.AppResult) []tui.SkillTarget {
			var out []tui.SkillTarget
			for _, s := range agentskill.States(apps) {
				out = append(out, tui.SkillTarget{App: s.App, State: demoSkillStates[s.State], Record: s.Record})
			}
			return out
		},
		Prepare: func(ticked []tui.SkillTarget) (*tui.Install, error) {
			inst := &tui.Install{ID: "demo-skill"}
			for _, t := range ticked {
				inst.Apps = append(inst.Apps, tui.InstallApp{App: t.App, Name: agentskill.Name, Plan: &tui.Plan{
					How: store.HowAdd, Restart: t.App, RestartToSee: true,
				}})
			}
			return inst, nil
		},
		Remove: func(t tui.SkillTarget) (*tui.Plan, error) {
			return &tui.Plan{How: store.HowMove, Restart: t.App, RestartToSee: true}, nil
		},
	}
}
