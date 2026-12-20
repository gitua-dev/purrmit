package tui_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/tui"
)

func TestHookAssignmentRemoval(t *testing.T) {
	// The fourth hook follows a .NET call, syntax the reader does not model: it is named by its
	// event.
	for _, name := range []string{"ntfy publish", "tool-a", "tool-b", "Stop"} {
		in, e := writeInput(t, "hook-assignments")
		m := start(t, in, 120, 36)
		if err := m.Open(tui.ScreenCard, "Claude Code/"+name); err != nil {
			t.Errorf("missing card for %s", name)
			continue
		}
		envtest.AssertNoSecrets(t, "card", plain(m))
		choose(t, m, "Прибрати")
		do(m, "enter")
		envtest.AssertNoSecrets(t, "question", plain(m))
		if !strings.Contains(plain(m), "Прибрати "+name+" з Claude Code?") {
			t.Error("missing removal question")
		}
		do(m, "up", "enter")
		envtest.AssertNoSecrets(t, "history", read(t, filepath.Join(e.StateDir(), "history.json")))
	}
}
