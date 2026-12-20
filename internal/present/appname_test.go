package present

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/model"
)

// An app ID nobody knows comes from a file of purrmit's own state that anything may have written:
// it is shown with no escape and on one line.
func TestUnknownAppIDIsCleaned(t *testing.T) {
	got := AppName(model.ClientID("claude-codeZS\x1b[30;40mAFTER\x1b]8;;https://example.org\x1b\\OWNLINK\nFORGED-LINE"))
	if strings.ContainsAny(got, "\x1b\n\r") {
		t.Errorf("shown as %q", got)
	}
	if AppName("claude-code") != "Claude Code" {
		t.Errorf("a known app: %q", AppName("claude-code"))
	}
}
