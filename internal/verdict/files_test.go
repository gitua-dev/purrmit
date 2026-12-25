package verdict

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
)

// File changes name the affected files.

// skillWith is a skill whose folder holds the given files (path → content).
func skillWith(files map[string]string) []clients.AppResult {
	b := &model.Bundle{}
	for p, text := range files {
		b.Files = append(b.Files, model.BundleFile{Path: p, Data: []byte(text)})
	}
	return world(model.Extension{
		ID: "claude-code|user|~/skills/s|s", Client: "claude-code", Kind: model.KindSkill, Name: "s",
		State: model.StateEnabled, File: "/skills/s/SKILL.md", Bundle: b,
	})
}

// filesReason is what changed in the first record: the open reason "changed", or the ordinary
// update when only the files changed.
func filesReason(t *testing.T, apps []clients.AppResult) *model.Reason {
	t.Helper()
	j := apps[0].Extensions[0].Judgement
	for _, r := range j.Reasons {
		if r.ID == model.ReasonChanged {
			return &r
		}
	}
	return j.Update
}

// Report changed and added files by name and removed files by count.
func TestChangeNamesTheFiles(t *testing.T) {
	e := testEnv(t)
	Open(e).Judge(skillWith(map[string]string{"SKILL.md": "one", "old.md": "x", "gone.txt": "y"}))
	now := skillWith(map[string]string{"SKILL.md": "two", "old.md": "x", "scripts/pack.py": "print(1)"})
	Open(e).Judge(now)
	r := filesReason(t, now)
	if r == nil || r.Files == nil {
		t.Fatalf("no named change: %+v", now[0].Extensions[0].Judgement)
	}
	want := &model.FileChange{Changed: []string{"SKILL.md"}, Added: []string{"scripts/pack.py"}, Removed: 1}
	if !reflect.DeepEqual(r.Files, want) {
		t.Errorf("files: %+v, want %+v", r.Files, want)
	}
}

// A CRLF or BOM rewrite of a file is no change of it, as for the bundle digest.
func TestLineEndingsAreNoFileChange(t *testing.T) {
	e := testEnv(t)
	Open(e).Judge(skillWith(map[string]string{"SKILL.md": "a\nb\n"}))
	now := skillWith(map[string]string{"SKILL.md": "\xef\xbb\xbfa\r\nb\r\n"})
	Open(e).Judge(now)
	if r := filesReason(t, now); r != nil {
		t.Errorf("a rewrite of line endings is a change: %+v", r)
	}
}

// A file name with control characters is sanitized before display.
func TestFileNamesAreSanitized(t *testing.T) {
	e := testEnv(t)
	Open(e).Judge(skillWith(map[string]string{"SKILL.md": "one"}))
	now := skillWith(map[string]string{"SKILL.md": "one", "evil\x1b[31m\u202e.md": "x"})
	Open(e).Judge(now)
	r := filesReason(t, now)
	if r == nil || r.Files == nil || len(r.Files.Added) != 1 {
		t.Fatalf("no added file: %+v", r)
	}
	if got := r.Files.Added[0]; strings.ContainsAny(got, "\x1b\u202e") {
		t.Errorf("not sanitized: %q", got)
	}
}

// The memory holds no file path in clear.
func TestMemoryHoldsNoFileName(t *testing.T) {
	e := testEnv(t)
	Open(e).Judge(skillWith(map[string]string{"SKILL.md": "one", "scripts/secret-plan.py": "x"}))
	data, err := os.ReadFile(filepath.Join(e.StateDir(), "seen.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "accepted_files") {
		t.Fatalf("no digests per file:\n%s", data)
	}
	for _, word := range []string{"SKILL.md", "secret-plan", "scripts"} {
		if strings.Contains(string(data), word) {
			t.Errorf("the memory holds %q in clear", word)
		}
	}
}

// When memory has only a bundle digest, unchanged files get per-file digests silently.
// stays unnamed until answered; after the answer the next change is named.
func TestOldMemoryWithoutFileDigests(t *testing.T) {
	e := testEnv(t)
	Open(e).Judge(skillWith(map[string]string{"SKILL.md": "one"}))
	strip := func() {
		s, err := store.LoadSeen(e)
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range s.Items {
			item.AcceptedFiles = nil
		}
		if err := store.SaveSeen(e, s); err != nil {
			t.Fatal(err)
		}
	}

	// Unchanged: no reason, and the digests are taken.
	strip()
	same := skillWith(map[string]string{"SKILL.md": "one"})
	Open(e).Judge(same)
	if v := same[0].Extensions[0].Judgement.Verdict; v != model.VerdictOK {
		t.Errorf("an unchanged thing of an old memory is %v", v)
	}
	changed := skillWith(map[string]string{"SKILL.md": "two"})
	Open(e).Judge(changed)
	if r := filesReason(t, changed); r == nil || r.Files == nil || len(r.Files.Changed) != 1 {
		t.Errorf("after the silent digests a change is not named: %+v", r)
	}

	// An open change of an old memory: unnamed, as today.
	strip()
	again := skillWith(map[string]string{"SKILL.md": "three"})
	s := Open(e)
	s.Judge(again)
	r := filesReason(t, again)
	if r == nil || r.Files != nil {
		t.Fatalf("an open change of an old memory: %+v", r)
	}
	if err := s.Answer(again, []Ref{{0, 0}}, store.AnswerMine); err != nil {
		t.Fatal(err)
	}
	next := skillWith(map[string]string{"SKILL.md": "three", "new.md": "n"})
	Open(e).Judge(next)
	if r := filesReason(t, next); r == nil || r.Files == nil || !reflect.DeepEqual(r.Files.Added, []string{"new.md"}) {
		t.Errorf("after the answer the next change is not named: %+v", r)
	}
}

// A thing that had no files before: every file it has now is added.
func TestFilesThatCameAreAdded(t *testing.T) {
	e := testEnv(t)
	before := skillWith(nil)
	before[0].Extensions[0].Bundle = nil
	Open(e).Judge(before)
	now := skillWith(map[string]string{"SKILL.md": "one"})
	Open(e).Judge(now)
	if r := filesReason(t, now); r == nil || r.Files == nil || !reflect.DeepEqual(r.Files.Added, []string{"SKILL.md"}) {
		t.Errorf("files that came: %+v", r)
	}
}

// An answer given in one window keeps its per-file digests after another window writes.
func TestTwoSessionsKeepFileDigests(t *testing.T) {
	e := testEnv(t)
	Open(e).Judge(skillWith(map[string]string{"SKILL.md": "one"}))
	changed := func() []clients.AppResult { return skillWith(map[string]string{"SKILL.md": "two"}) }
	one, two := Open(e), Open(e)
	appsOne, appsTwo := changed(), changed()
	one.Judge(appsOne)
	two.Judge(appsTwo)
	if err := one.Answer(appsOne, []Ref{{0, 0}}, store.AnswerMine); err != nil {
		t.Fatal(err)
	}
	two.dirty = true
	if err := two.save(); err != nil {
		t.Fatal(err)
	}
	next := skillWith(map[string]string{"SKILL.md": "two", "b.md": "b"})
	Open(e).Judge(next)
	if r := filesReason(t, next); r == nil || r.Files == nil || !reflect.DeepEqual(r.Files.Added, []string{"b.md"}) || len(r.Files.Changed) != 0 {
		t.Errorf("the answer's digests per file were lost: %+v", r)
	}
}
