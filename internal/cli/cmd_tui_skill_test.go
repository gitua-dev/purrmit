package cli

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/store"
)

// `purrmit --demo` through the agent skill: the group
// `ПОРАДА` on Overview, the skill screen, «Додати скіл»; the screen says nothing was changed, and
// the sandbox (with an app that takes skills) is byte-identical afterwards, the offer unanswered in
// the saved settings.
func TestDemoSkillLeavesHomeUntouched(t *testing.T) {
	e := envtest.Home(t, "real-shapes", envtest.Var("LANG", "uk_UA.UTF-8"))
	e.Interactive = true
	if err := store.SaveSettings(e, store.Settings{Language: store.LanguageUK, Lookups: store.LookupsNo}); err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(e.Home)
	before, stamps := contents(t, root), snapshot(t, root)
	out := withTerminal(t,
		[2]string{"розширень", "\x1b[F"}, // End: the row of the group "Порада"
		[2]string{"ПОРАДА", "\r"},        // the skill screen
		[2]string{"Не зараз", "\r"},      // «Додати скіл»
		[2]string{"Це демо", "q"},
	)
	var stderr bytes.Buffer
	if code := Run([]string{"--demo"}, e, out, &stderr); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if s := out.String(); !strings.Contains(s, "Це демо") || !strings.Contains(s, "Додано.") {
		t.Fatal("the demo did not go through the add of the skill")
	}
	after := contents(t, root)
	if snapshot(t, root) != stamps {
		t.Error("sizes or modification times changed")
	}
	if len(before) != len(after) {
		t.Errorf("files changed: %d before, %d after", len(before), len(after))
	}
	for k, v := range before {
		if after[k] != v {
			t.Errorf("%s changed", k)
		}
	}
	if s, _, _ := store.LoadSettings(e); s.SkillOffer {
		t.Error("the demo answered the offer in the saved settings")
	}
}
