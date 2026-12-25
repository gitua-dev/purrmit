package verdict

import (
	"slices"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/model"
)

func skillRec(name string, shipped bool) model.Extension {
	file := "/home/u/.codex/skills/" + name
	if shipped {
		file = "/home/u/.codex/skills/.system/" + name
	}
	return model.Extension{
		ID: model.MakeID("codex", model.ScopeUser, file, name), Client: "codex", Kind: model.KindSkill,
		Name: name, State: model.StateEnabled, Scope: model.ScopeUser, File: file, Shipped: shipped,
		Bundle: &model.Bundle{Files: []model.BundleFile{{Path: "SKILL.md", Data: []byte("---\nname: " + name + "\n---\nText.\n")}}},
	}
}

// TestShippedIsNeverNew checks that skills shipped with an app arrive with the app and
// are never new, even when the app is installed after purrmit's first scan. A user
// skill that arrives at the same time is new. The next scan clears an older new mark
// from a shipped skill. Changes to a shipped skill's files still count as changes.
func TestShippedIsNeverNew(t *testing.T) {
	e := testEnv(t)
	Open(e).Judge(world(server("claude-code", "old")))

	at(e, day0.Add(48*time.Hour))
	apps := world(server("claude-code", "old"), skillRec("skill-creator", true), skillRec("mine", false))
	Open(e).Judge(apps)
	for _, ext := range apps[1].Extensions {
		j := ext.Judgement
		switch ext.Name {
		case "skill-creator":
			if j.Verdict != model.VerdictOK || reasonIDs(j) != "" {
				t.Errorf("shipped skill: %+v", j)
			}
		case "mine":
			if reasonIDs(j) != model.ReasonNew {
				t.Errorf("own skill that arrived later: %+v", j)
			}
		}
	}

	// The shipped skill's files change (an update of the app, or anything else): an update.
	at(e, day0.Add(72*time.Hour))
	changed := skillRec("skill-creator", true)
	changed.Bundle.Files[0].Data = []byte("---\nname: skill-creator\n---\nOther text.\n")
	apps = world(server("claude-code", "old"), changed)
	Open(e).Judge(apps)
	if j := apps[1].Extensions[0].Judgement; !j.Updated() || !slices.Equal(j.Update.Changed, []string{FieldFiles}) {
		t.Errorf("changed shipped skill: %+v", j)
	}
}

// TestShippedRememberedAsNewIsLetGo covers older memory that holds a shipped skill as
// new; the next scan lets it go without an answer.
func TestShippedRememberedAsNewIsLetGo(t *testing.T) {
	e := testEnv(t)
	Open(e).Judge(world(server("claude-code", "old")))
	at(e, day0.Add(48*time.Hour))
	before := skillRec("skill-installer", true)
	before.Shipped = false // what an earlier build saw: no mark
	apps := world(server("claude-code", "old"), before)
	Open(e).Judge(apps)
	if reasonIDs(apps[1].Extensions[0].Judgement) != model.ReasonNew {
		t.Fatal("setup: the earlier build must have remembered it as new")
	}
	at(e, day0.Add(72*time.Hour))
	apps = world(server("claude-code", "old"), skillRec("skill-installer", true))
	Open(e).Judge(apps)
	if j := apps[1].Extensions[0].Judgement; j.Verdict != model.VerdictOK || reasonIDs(j) != "" {
		t.Errorf("shipped skill remembered as new: %+v", j)
	}
}
