package verdict

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
)

// Hooks of Cursor and Gemini CLI were there before the build that reads them: the first run after
// the update calls none of them new, still shows what is worth a look, and a hook that comes later
// is new.
func TestHooksOfNewlyReadAppsAreKnown(t *testing.T) {
	e := envtest.Home(t, "hooks-cursor-gemini")
	hooks := func(apps []clients.AppResult) map[string]model.Judgement {
		out := map[string]model.Judgement{}
		for _, app := range apps {
			for _, ext := range app.Extensions {
				if ext.Kind == model.KindHook && app.Spec.ID != "claude-code" {
					out[string(app.Spec.ID)+"/"+ext.Name] = ext.Judgement
				}
			}
		}
		return out
	}
	// What the build before kept: everything but these hooks.
	before := inventory.Load(e).Apps
	for i := range before {
		if before[i].Spec.ID != "claude-code" {
			before[i].Extensions = slices.DeleteFunc(before[i].Extensions, func(x model.Extension) bool { return x.Kind == model.KindHook })
		}
	}
	Open(e).Judge(before)
	seen, err := store.LoadSeen(e)
	if err != nil {
		t.Fatal(err)
	}
	seen.Epoch = Epoch - 1
	if err := store.SaveSeen(e, seen); err != nil {
		t.Fatal(err)
	}

	apps := inventory.Load(e).Apps
	Open(e).Judge(apps)
	found := hooks(apps)
	if len(found) != 10 {
		t.Fatalf("hooks %v", found)
	}
	for name, j := range found {
		if strings.Contains(reasonIDs(j), model.ReasonNew) {
			t.Errorf("%s is new after the update", name)
		}
	}
	for _, name := range []string{"cursor/curl", "gemini-cli/curl"} {
		if found[name].Verdict != model.VerdictLook {
			t.Errorf("%s: %s", name, found[name].Verdict.Code())
		}
	}

	// A hook added after that.
	file := filepath.Join(e.Home, ".cursor", "hooks.json")
	if err := e.WriteFileAtomic(file, []byte(`{"hooks": {"stop": [{"command": "/opt/late.sh"}]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	apps = inventory.Load(e).Apps
	Open(e).Judge(apps)
	if j, ok := hooks(apps)["cursor/late"]; !ok || !strings.Contains(reasonIDs(j), model.ReasonNew) {
		t.Errorf("a hook added later: found %v, reasons %v", ok, reasonIDs(j))
	}
}
