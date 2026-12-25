package writeui_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/actions"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
	"github.com/gitua-dev/purrmit/internal/verdict"
	"github.com/gitua-dev/purrmit/internal/writeui"
)

func lastRow(t *testing.T, e *env.Env) store.HistoryRow {
	t.Helper()
	h, err := store.LoadHistory(e)
	if err != nil || len(h.Rows) == 0 {
		t.Fatalf("history: %v", err)
	}
	return h.Rows[len(h.Rows)-1]
}

func findings(ext *model.Extension) []string {
	var out []string
	for _, f := range ext.Findings {
		out = append(out, f.ID+" "+f.Outcome.Code())
	}
	return out
}

// What a removal would put back is the very record the scan had before it: the same state and the
// same findings, for every thing purrmit removes in every fixture home; asking changes no file.
func TestBackIsTheRecordBeforeTheRemoval(t *testing.T) {
	kinds := map[string]int{}
	for _, set := range []string{
		"claude-desktop-basic", "claude-code-scopes", "claude-code-skills", "claude-code-hooks", "claude-code-hook-secrets",
		"codex-basic", "codex-trusted", "vscode-basic", "real-shapes",
	} {
		apps := inventory.Load(envtest.Home(t, set)).Apps
		for a := range apps {
			for i := range apps[a].Extensions {
				e := envtest.Home(t, set)
				now := inventory.Load(e).Apps
				ext := &now[a].Extensions[i]
				if !slices.Contains(actions.Offered(e, ext), actions.Remove) {
					continue
				}
				what := set + ": " + string(ext.Client) + " " + ext.Kind.Code() + " " + ext.Name
				c, err := actions.Prepare(e, ext, actions.Remove)
				if err != nil {
					continue // refused as unsafe: nothing was removed
				}
				if _, err := c.Apply(e); err != nil {
					t.Errorf("%s: %v", what, err)
					continue
				}
				before := files(t, e)
				back := writeui.New(e).Back(lastRow(t, e))
				if back == nil {
					t.Errorf("%s: nothing would come back", what)
					continue
				}
				if back.ID != ext.ID || back.State != ext.State || !slices.Equal(findings(back), findings(ext)) {
					t.Errorf("%s: %s %s %v, want %s %s %v", what, back.ID, back.State.Code(), findings(back), ext.ID, ext.State.Code(), findings(ext))
				}
				if d := files(t, e); len(d) != len(before) {
					t.Errorf("%s: asking changed the files", what)
				}
				kinds[string(ext.Client)+" "+ext.Kind.Code()]++
			}
		}
	}
	for _, want := range []string{"claude-desktop local-server", "claude-code local-server", "claude-code skill", "claude-code hook", "codex local-server", "vscode local-server"} {
		if kinds[want] == 0 {
			t.Errorf("no %s was removed: %v", want, kinds)
		}
	}
}

// The undo of an update is judged by the release it puts back, not by the one there now.
func TestBackOfAnUpdateIsThePreviousRelease(t *testing.T) {
	e := envtest.Home(t, "claude-desktop-basic")
	w := writeui.New(e)
	s := verdict.Open(e)
	r := serverReport("2025.8.21")
	var targets []tui.InstallTarget
	for _, tg := range w.Install.Targets(r, tui.InstallChoice{}, scanned(e, s)) {
		if tg.App == "claude-desktop" && tg.State == tui.InstallReplace {
			targets = append(targets, tg)
		}
	}
	inst, err := w.Install.Prepare(r, tui.InstallChoice{}, targets)
	if err != nil || len(inst.Apps) != 1 {
		t.Fatalf("the update: %v", err)
	}
	written(t, e, s, inst)
	back := w.Back(lastRow(t, e))
	if back == nil || !strings.Contains(strings.Join(back.Launch.Args, " "), fsPackage+"@2.4.1") {
		t.Fatalf("back: %+v", back)
	}
}

// A skill folder that is a relative link points elsewhere from purrmit's folder; it is read from
// where it will point once it is back.
func TestBackOfALinkedSkill(t *testing.T) {
	e := envtest.Home(t, "claude-code-skills")
	target := filepath.Join(e.Home, "mine", "check-net")
	sample := filepath.Join(envtest.RepoRoot(t), "tests", "fixtures", "extensions", "malicious", "021-skill-bash-reverse-shell", "skill")
	if err := os.CopyFS(target, os.DirFS(sample)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", "..", "mine", "check-net"), filepath.Join(e.Home, ".claude", "skills", "check-net")); err != nil {
		t.Skip("symlinks are unavailable")
	}
	for _, a := range inventory.Load(e).Apps {
		for i := range a.Extensions {
			ext := &a.Extensions[i]
			if ext.Client != "claude-code" || ext.Name != "check-net" {
				continue
			}
			c, err := actions.Prepare(e, ext, actions.Remove)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := c.Apply(e); err != nil {
				t.Fatal(err)
			}
			back := writeui.New(e).Back(lastRow(t, e))
			if back == nil || verdict.Check(back).Verdict != model.VerdictBad {
				t.Fatalf("back: %+v", back)
			}
			return
		}
	}
	t.Fatal("the linked skill is not listed")
}
