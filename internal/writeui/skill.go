package writeui

import (
	"crypto/rand"
	"strings"

	"github.com/gitua-dev/purrmit/internal/actions"
	"github.com/gitua-dev/purrmit/internal/agentskill"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/tui"
)

// The agent skill: written by the install, removed by the card's
// «Прибрати» of its record. Both leave history rows that «Повернути» undoes.

func newSkillWriter(e *env.Env) *tui.SkillWriter {
	return &tui.SkillWriter{
		Targets: skillTargets,
		Prepare: func(ticked []tui.SkillTarget) (*tui.Install, error) { return prepareSkill(e, ticked) },
		Remove:  func(t tui.SkillTarget) (*tui.Plan, error) { return removeSkill(e, t) },
	}
}

var skillStates = map[agentskill.State]tui.SkillState{
	agentskill.Missing:     tui.SkillMissing,
	agentskill.Added:       tui.SkillAdded,
	agentskill.Stale:       tui.SkillStale,
	agentskill.Occupied:    tui.SkillOccupied,
	agentskill.AccountOnly: tui.SkillAccountOnly,
	agentskill.NotYet:      tui.SkillNotYet,
}

func skillTargets(apps []clients.AppResult) []tui.SkillTarget {
	states := agentskill.States(apps)
	out := make([]tui.SkillTarget, 0, len(states))
	for _, s := range states {
		out = append(out, tui.SkillTarget{App: s.App, State: skillStates[s.State], Record: s.Record})
	}
	return out
}

// prepareSkill plans the skill into every ticked app. A row that is not SkillMissing is refused
// for its app: the screen never ticks one, and a folder of the name is never written over.
func prepareSkill(e *env.Env, ticked []tui.SkillTarget) (*tui.Install, error) {
	req := agentskill.Request(strings.ToLower(rand.Text())[:16])
	out := &tui.Install{ID: req.ID}
	for _, t := range ticked {
		if t.State != tui.SkillMissing {
			out.Apps = append(out.Apps, tui.InstallApp{App: t.App, Err: &tui.WriteError{Fail: tui.FailExists, Err: actions.ErrExists}})
			continue
		}
		ch, err := actions.PrepareInstall(e, req, t.App, nil)
		if err != nil {
			out.Apps = append(out.Apps, tui.InstallApp{App: t.App, Err: installError(e, err, t.App, req)})
			continue
		}
		in := ch.Installed()
		p := planOf(e, ch, t.App, "")
		// The skill purrmit wrote is not "new" on the next scan.
		p.Added = addedBy(in, true)
		out.Apps = append(out.Apps, tui.InstallApp{App: t.App, Name: in.Name, Plan: p})
	}
	return out, nil
}

// removeSkill plans «Прибрати» of the folder of an added (or stale) skill: the card's action.
func removeSkill(e *env.Env, t tui.SkillTarget) (*tui.Plan, error) {
	if t.Record == nil || t.State != tui.SkillAdded && t.State != tui.SkillStale {
		return nil, &tui.WriteError{Fail: tui.FailGone, Err: actions.ErrGone}
	}
	c, err := actions.Prepare(e, t.Record, actions.Remove)
	if err != nil {
		return nil, writeError(e, err, t.Record.File)
	}
	return planOf(e, c, t.App, t.Record.Project), nil
}
