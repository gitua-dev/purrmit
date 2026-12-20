package check

import (
	"testing"

	"github.com/gitua-dev/purrmit/internal/fetch"
)

// Each choice links back to its folder, escaping spaces, "#" and "?" in the path.
func TestChoiceLinksRoundTrip(t *testing.T) {
	w := newWorld(t)
	w.skillRepo("acme", "skills", "HEAD", map[string]string{
		"skills/pdf forms/SKILL.md": "---\nname: pdf-forms\n---\nx\n",
		"skills/a#b?c/SKILL.md":     "---\nname: abc\n---\nx\n",
		"skills/notes/SKILL.md":     "---\nname: notes\n---\nx\n",
	})
	_, f := run(t, w, "github.com/acme/skills")
	if f == nil || f.State != StateSeveral {
		t.Fatalf("failure %+v", f)
	}
	want := map[string]bool{"skills/pdf forms": true, "skills/a#b?c": true, "skills/notes": true}
	for _, c := range f.Choices {
		l, err := fetch.ParseLink(c.Link)
		if err != nil || l.Ref != testSHA || !want[l.Path] {
			t.Errorf("%q reads back as %+v (%v)", c.Link, l, err)
		}
		delete(want, l.Path)
	}
	if len(want) != 0 {
		t.Errorf("not named by any choice: %v", want)
	}
}
