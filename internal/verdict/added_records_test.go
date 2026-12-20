package verdict

import (
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
)

// A record installed by purrmit (a nil entry in Acknowledge's before) is known as it
// is: it reads neither "new" nor "checked before it was installed", in this launch or the next.
func TestAcknowledgeAddedRecord(t *testing.T) {
	cases := []struct {
		name    string
		checked bool
	}{{"not checked before", false}, {"checked before", true}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := baseline(t)
			if tc.checked {
				remember(t, e, checkedPackage(day0.Add(23*time.Hour), "npm", "pdf-server", "1.0.0", false))
			}
			apps := world(server("claude-code", "pdf-server"))
			s := Open(e)
			s.Judge(apps)
			if j := apps[0].Extensions[0].Judgement; j.Checked.IsZero() == tc.checked {
				t.Fatalf("before: checked %v, reasons %q", j.Checked, reasonIDs(j))
			}
			if err := s.Acknowledge(apps, map[string]map[string]string{apps[0].Extensions[0].ID: nil}); err != nil {
				t.Fatal(err)
			}
			j := apps[0].Extensions[0].Judgement
			if !j.Checked.IsZero() || len(j.Reasons) != 0 || j.Verdict != model.VerdictOK {
				t.Fatalf("after: %+v, want fine with no reason and no checked line", j)
			}
			at(e, day0.Add(48*time.Hour))
			next := world(server("claude-code", "pdf-server"))
			Open(e).Judge(next)
			if j := next[0].Extensions[0].Judgement; !j.Checked.IsZero() || len(j.Reasons) != 0 {
				t.Fatalf("next launch: %+v", j)
			}
		})
	}
}

// An install over a thing seen before (installed, undone, installed again with other files)
// takes what it wrote as accepted.
func TestAcknowledgeAddedOverAnOldItem(t *testing.T) {
	e := baseline(t)
	old := skill("claude-code", "pdf", "---\nname: pdf\n---\nRead PDF files.\n")
	apps := world(old)
	s := Open(e)
	s.Judge(apps)
	if err := s.Answer(apps, []Ref{{0, 0}}, store.AnswerMine); err != nil {
		t.Fatal(err)
	}
	now := skill("claude-code", "pdf", "---\nname: pdf\n---\nRead PDF files and run a script.\n")
	apps = world(now)
	s.Judge(apps)
	if reasonIDs(apps[0].Extensions[0].Judgement) != model.ReasonChanged {
		t.Fatalf("other files read %q, want changed", reasonIDs(apps[0].Extensions[0].Judgement))
	}
	if err := s.Acknowledge(apps, map[string]map[string]string{now.ID: nil}); err != nil {
		t.Fatal(err)
	}
	if j := apps[0].Extensions[0].Judgement; len(j.Reasons) != 0 {
		t.Fatalf("after the install: %+v, want no reason", j)
	}
}
