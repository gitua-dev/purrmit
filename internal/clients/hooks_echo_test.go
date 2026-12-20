package clients

import (
	"slices"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
)

// Four hooks that log a line before their program were once one row
// "echo start" with four events. Each is its own program now, and a hook that only writes a line
// names no program (it is shown by its event, like `exit 0`).
func TestEchoLedHooks(t *testing.T) {
	e := envtest.Home(t, "empty")
	write(t, e, at(e, ".claude/settings.json"), `{"hooks": {
		"SessionStart": [{"hooks": [{"type": "command", "command": "echo start; tool-e1 --x"}]}],
		"SessionEnd": [{"hooks": [{"type": "command", "command": "echo start >> ~/hook.log; tool-e2 --x"}]}],
		"Stop": [{"hooks": [{"type": "command", "command": "echo \"start\" > /tmp/x; tool-e3"}]}],
		"Notification": [{"hooks": [{"type": "command", "command": "echo start && tool-e4"}]}],
		"PreCompact": [{"hooks": [{"type": "command", "command": "echo hi >> ~/h.log"}]}]
	}}`)
	var got []string
	for _, app := range Discover(e) {
		if app.Spec.ID == "claude-code" {
			got = namesOf(app, model.KindHook)
		}
	}
	slices.Sort(got)
	if want := []string{"PreCompact", "tool-e1", "tool-e2", "tool-e3", "tool-e4"}; !slices.Equal(got, want) {
		t.Errorf("hooks %q, want %q", got, want)
	}
}
