package verdict

import (
	"slices"
	"testing"

	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
)

// A line added to a hook the user accepted is the new one: the change carries the lines that were
// accepted, and only the added line is not among them.
func TestChangedHookNamesItsNewLine(t *testing.T) {
	e := baseline(t)
	old := hook("claude-code", "/settings.json", "notes", "Stop", "PreToolUse", "PostToolUse")
	apps := world(old)
	s := Open(e)
	s.Judge(apps)
	if err := s.Answer(apps, []Ref{{0, 0}}, store.AnswerMine); err != nil {
		t.Fatal(err)
	}
	now := hook("claude-code", "/settings.json", "notes", "Stop", "PreToolUse", "PostToolUse", "SessionStart")
	apps = world(now)
	Open(e).Judge(apps)
	ext := &apps[0].Extensions[0]
	var known []string
	for _, r := range ext.Judgement.Reasons {
		if r.ID == model.ReasonChanged {
			known = r.KnownLines
		}
	}
	if known == nil {
		t.Fatalf("no lines to compare with: %q", reasonIDs(ext.Judgement))
	}
	for _, ev := range ext.Events {
		if got := !slices.Contains(known, LineDigest(ext, ev)); got != (ev.Name == "SessionStart") {
			t.Errorf("%s: new %v", ev.Name, got)
		}
	}
}
