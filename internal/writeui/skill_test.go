package writeui_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/agentskill"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/tui"
	"github.com/gitua-dev/purrmit/internal/verdict"
	"github.com/gitua-dev/purrmit/internal/writeui"
)

func skillTarget(t *testing.T, targets []tui.SkillTarget, app model.ClientID) tui.SkillTarget {
	t.Helper()
	for _, tg := range targets {
		if tg.App == app {
			return tg
		}
	}
	t.Fatalf("%s is not on the skill screen: %+v", app, targets)
	return tui.SkillTarget{}
}

// skillDir is where the app keeps the skill folder in the fixture home.
func skillDir(e *env.Env, app model.ClientID) string {
	if app == "codex" {
		return filepath.Join(e.Home, ".codex", "skills", agentskill.Name)
	}
	return filepath.Join(e.Home, ".claude", "skills", agentskill.Name)
}

// skillRecord is the record of the skill folder in app, nil when it is not listed.
func skillRecord(apps []clients.AppResult, app model.ClientID) *model.Extension {
	for a := range apps {
		if apps[a].Spec.ID != app {
			continue
		}
		for i := range apps[a].Extensions {
			x := &apps[a].Extensions[i]
			if x.Kind == model.KindSkill && x.Scope == model.ScopeUser && filepath.Base(x.File) == agentskill.Name &&
				x.State != model.StateDisabledByPurrmit {
				return x
			}
		}
	}
	return nil
}

// TestSkillAddOnlyTickedAndRemove goes through the seam: the skill is written only into the
// ticked app, with the text of the skill, reads neither new nor bad there, and «Прибрати» leaves
// nothing of it in the app's skill folder; «Повернути» puts it back.
func TestSkillAddOnlyTickedAndRemove(t *testing.T) {
	for _, goos := range []string{"linux", "windows"} {
		t.Run(goos, func(t *testing.T) {
			e := envtest.Home(t, "real-shapes", envtest.OS(goos))
			w := writeui.New(e)
			s := verdict.Open(e)
			apps := scanned(e, s)

			targets := w.Skill.Targets(apps)
			var order []string
			for _, tg := range targets {
				order = append(order, string(tg.App))
			}
			if got := strings.Join(order, " "); got != "claude-code codex claude-desktop antigravity" {
				t.Errorf("skill screen lists %q", got)
			}
			want := map[model.ClientID]tui.SkillState{
				"claude-code": tui.SkillMissing, "codex": tui.SkillMissing,
				"claude-desktop": tui.SkillAccountOnly, "antigravity": tui.SkillNotYet,
			}
			for _, tg := range targets {
				if tg.State != want[tg.App] {
					t.Errorf("%s: state %d, want %d", tg.App, tg.State, want[tg.App])
				}
			}

			// Only Codex ticked.
			inst, err := w.Skill.Prepare([]tui.SkillTarget{skillTarget(t, targets, "codex")})
			if err != nil || len(inst.Apps) != 1 || inst.Apps[0].Name != agentskill.Name {
				t.Fatalf("prepare %+v %v", inst, err)
			}
			apps = written(t, e, s, inst)
			if _, err := os.Lstat(skillDir(e, "claude-code")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("Claude Code was not ticked and got the skill: %v", err)
			}
			got, err := os.ReadFile(filepath.Join(skillDir(e, "codex"), "SKILL.md"))
			if err != nil || string(got) != string(agentskill.Files()[0].Data) {
				t.Fatalf("Codex SKILL.md %q %v", got, err)
			}
			rec := skillRecord(apps, "codex")
			if rec == nil {
				t.Fatal("the skill written is not listed in Codex")
			}
			if rec.Name != agentskill.Name {
				t.Errorf("listed as %q", rec.Name)
			}
			if j := rec.Judgement; memoryReason(j) != "" || model.OutcomeOf(rec.Findings) > model.OutcomeNothingFound {
				t.Errorf("purrmit's own skill reads %q, findings %v", memoryReason(j), rec.Findings)
			}
			targets = w.Skill.Targets(apps)
			if tg := skillTarget(t, targets, "codex"); tg.State != tui.SkillAdded || tg.Record == nil {
				t.Errorf("codex after the add: %+v", tg)
			}
			if tg := skillTarget(t, targets, "claude-code"); tg.State != tui.SkillMissing {
				t.Errorf("claude-code after the add: %+v", tg)
			}

			// A second add over the added row is refused for that app.
			again, err := w.Skill.Prepare([]tui.SkillTarget{skillTarget(t, targets, "codex")})
			var we *tui.WriteError
			if err != nil || len(again.Apps) != 1 || !errors.As(again.Apps[0].Err, &we) || we.Fail != tui.FailExists {
				t.Errorf("add over an added skill: %+v %v", again, err)
			}

			p, err := w.Skill.Remove(skillTarget(t, targets, "codex"))
			if err != nil {
				t.Fatal(err)
			}
			if err := p.Apply(); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Lstat(skillDir(e, "codex")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("the folder is still in Codex's skills after «Прибрати»: %v", err)
			}
			entries, _ := os.ReadDir(filepath.Dir(skillDir(e, "codex")))
			for _, en := range entries {
				if strings.Contains(en.Name(), "purrmit") {
					t.Errorf("left in Codex's skills: %s", en.Name())
				}
			}
			apps = scanned(e, s)
			if tg := skillTarget(t, w.Skill.Targets(apps), "codex"); tg.State != tui.SkillMissing {
				t.Errorf("codex after «Прибрати»: %+v", tg)
			}

			// «Повернути» of the removal puts the folder back.
			h, err := w.History()
			if err != nil || len(h) == 0 {
				t.Fatalf("history %v %v", h, err)
			}
			u, err := w.Undo(h[len(h)-1].ID, false)
			if err != nil {
				t.Fatal(err)
			}
			if err := u.Apply(); err != nil {
				t.Fatal(err)
			}
			if tg := skillTarget(t, w.Skill.Targets(scanned(e, s)), "codex"); tg.State != tui.SkillAdded {
				t.Errorf("codex after «Повернути»: %+v", tg)
			}
		})
	}
}

// TestSkillOccupiedFolderUntouched: a folder of the skill's name with other files is the user's
// own: not tickable, never written over, never removed by the skill's «Прибрати».
func TestSkillOccupiedFolderUntouched(t *testing.T) {
	e := envtest.Home(t, "real-shapes")
	dir := skillDir(e, "claude-code")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	mine := "---\nname: purrmit-check\ndescription: My own notes.\n---\nMine.\n"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(mine), 0o600); err != nil {
		t.Fatal(err)
	}
	w := writeui.New(e)
	apps := scanned(e, verdict.Open(e))
	tg := skillTarget(t, w.Skill.Targets(apps), "claude-code")
	if tg.State != tui.SkillOccupied {
		t.Fatalf("own folder of the name: %+v", tg)
	}
	inst, err := w.Skill.Prepare([]tui.SkillTarget{tg})
	if err != nil || len(inst.Apps) != 1 || inst.Apps[0].Err == nil {
		t.Errorf("prepare over an occupied folder: %+v %v", inst, err)
	}
	if _, err := w.Skill.Remove(tg); err == nil {
		t.Error("«Прибрати» offered for the user's own folder")
	}
	// Even a row that claims to be missing does not write over the folder.
	tg.State = tui.SkillMissing
	inst, _ = w.Skill.Prepare([]tui.SkillTarget{tg})
	var we *tui.WriteError
	if len(inst.Apps) != 1 || !errors.As(inst.Apps[0].Err, &we) || we.Fail != tui.FailExists {
		t.Errorf("a stale row over the folder: %+v", inst)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "SKILL.md")); string(got) != mine {
		t.Errorf("the user's folder changed: %q", got)
	}
}
