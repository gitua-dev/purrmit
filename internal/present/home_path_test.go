package present

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
)

// A reason names a file under the home folder the way a person reads it, however the shell line
// spells the folder. Anything else stays as it is written.
func TestReasonShowsTheHomeFolder(t *testing.T) {
	for path, want := range map[string]string{
		"${HOME-}/.tool/hook.sh": "~/.tool/hook.sh", "${HOME:-}/.tool/hook.sh": "~/.tool/hook.sh",
		"${HOME}/.tool/hook.sh": "~/.tool/hook.sh", "$HOME/.tool/hook.sh": "~/.tool/hook.sh", "~/.tool/hook.sh": "~/.tool/hook.sh",
		"$HOMER/.tool/hook.sh": "$HOMER/.tool/hook.sh", "${HOME-/tmp}/.tool/hook.sh": "${HOME-/tmp}/.tool/hook.sh",
		"/srv/$HOME/.tool/hook.sh": "/srv/$HOME/.tool/hook.sh",
	} {
		for _, id := range []string{checks.LaunchHiddenPath, checks.LaunchSuspiciousPath} {
			f := model.Finding{ID: id, Outcome: model.OutcomeWorthALook, Params: map[string]string{checks.ParamPath: path}}
			if got := Finding(i18n.Loc{Lang: i18n.UK}, f, "Codex").Text; !strings.Contains(got, ": "+want) {
				t.Errorf("%s %s: %q, want the path %s", id, path, got, want)
			}
			if f.Params[checks.ParamPath] != path {
				t.Errorf("the finding itself changed: %s", f.Params[checks.ParamPath])
			}
		}
	}
}
