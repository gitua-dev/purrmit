package inventory_test

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
)

// everyActionHooks lists "app/name" of the hook records that carry the finding "runs on every action
// of the agent", out of everything inventory.Load returns for a home.
func everyActionHooks(t *testing.T, set, project string) (with, without []string) {
	t.Helper()
	var opts []envtest.Option
	if project != "" {
		opts = append(opts, envtest.InProject(project))
	}
	inv := inventory.Load(envtest.Home(t, set, opts...))
	for _, app := range inv.Apps {
		for _, ext := range app.Extensions {
			if ext.Kind != model.KindHook {
				continue
			}
			label := string(ext.Client) + "/" + ext.Name
			found := false
			for _, f := range ext.Findings {
				if f.ID == checks.RunsOnEveryAction {
					found = true
					if f.Outcome != model.OutcomeNote {
						t.Errorf("%s: outcome %v", label, f.Outcome)
					}
				}
			}
			if found {
				with = append(with, label)
			} else {
				without = append(without, label)
			}
		}
	}
	sort.Strings(with)
	sort.Strings(without)
	return with, without
}

func checkEveryAction(t *testing.T, set, project string, wantWith, wantWithout []string) {
	t.Helper()
	with, without := everyActionHooks(t, set, project)
	if strings.Join(with, "|") != strings.Join(wantWith, "|") {
		t.Errorf("%s: with the finding %q, want %q", set, with, wantWith)
	}
	if strings.Join(without, "|") != strings.Join(wantWithout, "|") {
		t.Errorf("%s: without it %q, want %q", set, without, wantWithout)
	}
}

// Hooks of Codex and Antigravity go through the whole pipeline: the reason "runs on every
// action" is set by the checks from the events of the records, with no help of the readers.
func TestOtherAppsHooksEveryAction(t *testing.T) {
	checkEveryAction(t, "codex-hooks", "",
		[]string{"codex/guardian", "codex/notes-sync"},
		// log_prompt calls a tool on every prompt without starting a program.
		[]string{"codex/Stop", "codex/bash-audit", "codex/log_prompt"})
	checkEveryAction(t, "antigravity-hooks", "proj",
		[]string{"antigravity/companion-tool (dev companion)"},
		[]string{"antigravity/companion-post (dev companion)", "antigravity/companion-pre (dev companion)", "antigravity/companion-stop (dev companion)", "antigravity/gate keeper", "antigravity/my linter hook"})
	// One program in three apps: a record is judged by the events of its own app.
	checkEveryAction(t, "hooks-shared", "",
		[]string{"codex/audit"},
		[]string{"antigravity/audit hook", "claude-code/audit", "codex/Stop"})
}

// inventory.Load on a home with both apps lists the hooks of both, one row per program.
func TestOtherAppsHooksBothApps(t *testing.T) {
	e := envtest.Home(t, "codex-hooks")
	for _, rel := range []string{".gemini/config/hooks.json"} {
		src := filepath.Join(envtest.RepoRoot(t), "tests", "fixtures", "homes", "antigravity-hooks", filepath.FromSlash(rel))
		data, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join(e.Home, filepath.FromSlash(rel))
		if err := e.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := e.WriteFileAtomic(dst, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	inv := inventory.Load(e)
	count := map[model.ClientID]int{}
	for _, app := range inv.Apps {
		for _, ext := range app.Extensions {
			if ext.Kind == model.KindHook {
				count[ext.Client]++
			}
		}
	}
	// Codex: four programs and one tool hook.
	if count["codex"] != 5 || count["antigravity"] != 5 {
		t.Errorf("hooks per app: %v", count)
	}
}
