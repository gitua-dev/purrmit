package verdict

import (
	"path/filepath"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
)

// wslWorld is a WSL machine whose Windows side has the home winHome (forward slashes).
func wslWorld(t *testing.T) (*env.Env, string) {
	t.Helper()
	e := testEnv(t)
	envtest.Sysroot(t, e, "wsl")
	return e, filepath.ToSlash(filepath.Join(e.SysRoot, "mnt", "c", "Users", "oleh-fixture"))
}

// winLocal is a server of one project of the Windows side, as discovery from WSL spells it now:
// the identity carries the project.
func winLocal(winHome, project, release string) model.Extension {
	file := winHome + "/.claude.json"
	return model.Extension{
		ID: model.MakeID("claude-code", model.ScopeLocal, file+"#"+winHome+"/"+project, "db"), Client: "claude-code",
		Kind: model.KindLocalServer, Name: "db", State: model.StateEnabled, Scope: model.ScopeLocal,
		File: file, Project: winHome + "/" + project,
		Launch:   &model.Launch{Command: "npx", Args: []string{"db-server@" + release}},
		Findings: []model.Finding{look("unpinned")},
	}
}

// answeredBefore is the memory an earlier build kept of ext under the key old: answered "mine"
// about its findings as they were.
func answeredBefore(e *env.Env, ext *model.Extension, old string) *store.Seen {
	answer := &store.SeenAnswer{Kind: store.AnswerMine, At: day0}
	for i := range ext.Findings {
		answer.Reasons = append(answer.Reasons, token(&ext.Findings[i]))
	}
	return &store.Seen{Epoch: windowsSideIDEpoch - 1, Baseline: day0, Items: map[string]*store.SeenItem{
		old: {FirstSeen: day0, LastSeen: day0, Known: true, Accepted: Fingerprint(e, ext), Answer: answer},
	}}
}

// legacyKeyOf is the memory key the record had when its identity named only the file: the key of
// a part was taken without its plugin.
func legacyKeyOf(e *env.Env, ext *model.Extension) string {
	old := *ext
	old.ID = model.MakeID(ext.Client, ext.Scope, ext.File, model.IDName(ext))
	var root *model.Extension
	if ext.Kind == model.KindPlugin {
		root = &old
	}
	return key(e, &old, root)
}

// Records of the Windows side seen from WSL keep their project and their plugin in their
// identities. What the memory held under the older identity follows it when one record takes it:
// the answer still holds, and a launch that changed meanwhile reads "changed". When two projects
// now share the older identity, neither takes the answer: one approval never passes to another
// project, and both are reviewed again.
func TestWindowsSideMemoryFollowsTheNewIdentity(t *testing.T) {
	t.Run("one project", func(t *testing.T) {
		for _, release := range []string{"1.0.0", "2.0.0"} {
			e, winHome := wslWorld(t)
			was := winLocal(winHome, "work/a", "1.0.0")
			if err := store.SaveSeen(e, answeredBefore(e, &was, legacyKeyOf(e, &was))); err != nil {
				t.Fatal(err)
			}
			apps := world(winLocal(winHome, "work/a", release))
			Open(e).Judge(apps)
			j := apps[0].Extensions[0].Judgement
			switch {
			case release == "1.0.0" && (j.Verdict != model.VerdictOK || j.Answered.IsZero()):
				t.Errorf("the same launch keeps its answer: %s", reasonIDs(j))
			case release != "1.0.0" && reasonIDs(j) != model.ReasonChanged+" unpinned":
				t.Errorf("a launch changed meanwhile reads changed: %s", reasonIDs(j))
			}
		}
	})
	t.Run("a new project", func(t *testing.T) {
		e, winHome := wslWorld(t)
		was := winLocal(winHome, "work/a", "1.0.0")
		if err := store.SaveSeen(e, answeredBefore(e, &was, legacyKeyOf(e, &was))); err != nil {
			t.Fatal(err)
		}
		apps := world(winLocal(winHome, "work/a", "1.0.0"), winLocal(winHome, "work/b", "1.0.0"))
		Open(e).Judge(apps)
		for i, ext := range apps[0].Extensions {
			if j := ext.Judgement; j.Verdict != model.VerdictLook || !j.Answered.IsZero() || reasonIDs(j) != model.ReasonNew+" unpinned" {
				t.Errorf("record %d: reviewed again, no answer: %s %+v", i, reasonIDs(j), j)
			}
		}
	})
	t.Run("a part of a plugin", func(t *testing.T) {
		e, winHome := wslWorld(t)
		folder := winHome + "/.claude/plugins/cache/market/tools/1.0.0"
		plugin := model.Extension{
			ID: model.MakeID("claude-code", model.ScopeUser, folder, "tools"), Client: "claude-code", Kind: model.KindPlugin,
			Name: "tools", State: model.StateEnabled, Scope: model.ScopeUser, File: folder, AppKey: "tools@market",
		}
		part := model.Extension{
			ID: model.MakeID("claude-code", model.ScopeUser, folder+"/skills/s", "s"), Client: "claude-code", Kind: model.KindSkill,
			Name: "s", State: model.StateEnabled, Scope: model.ScopeUser, File: folder + "/skills/s", Parent: plugin.ID,
			Findings: []model.Finding{look("program-not-read")},
		}
		seen := answeredBefore(e, &part, legacyKeyOf(e, &part))
		seen.Items[key(e, &plugin, &plugin)] = &store.SeenItem{FirstSeen: day0, LastSeen: day0, Known: true, Accepted: Fingerprint(e, &plugin)}
		if err := store.SaveSeen(e, seen); err != nil {
			t.Fatal(err)
		}
		apps := world(plugin, part)
		Open(e).Judge(apps)
		if j := apps[0].Extensions[1].Judgement; j.Verdict != model.VerdictOK || j.Answered.IsZero() {
			t.Errorf("the part keeps its answer: %s", reasonIDs(j))
		}
	})
	t.Run("the Linux side", func(t *testing.T) {
		e, _ := wslWorld(t)
		linux := server("claude-code", "linux-db", look("unpinned"))
		linux.File = filepath.Join(e.Home, "cfg.json")
		Open(e).Judge(world(server("claude-code", "baseline")))
		apps := world(server("claude-code", "baseline"), linux)
		Open(e).Judge(apps)
		if reasonIDs(apps[0].Extensions[1].Judgement) != model.ReasonNew+" unpinned" {
			t.Errorf("a Linux record is untouched: %s", reasonIDs(apps[0].Extensions[1].Judgement))
		}
	})
}
