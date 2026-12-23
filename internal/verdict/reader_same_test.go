package verdict

import (
	"testing"

	"github.com/gitua-dev/purrmit/internal/store"
)

// An upgrade between two builds that read files alike shows every change of the files, like any
// other scan; and shows none when there is none.
func TestUpgradeOfTheSameReaderKeepsChanges(t *testing.T) {
	const doc = "---\nname: notes\n---\nKeep notes.\n"
	base := map[string]string{"SKILL.md": doc, "a.md": "a"}
	for _, epoch := range []int{filesEpoch, filesEpoch + 1, Epoch - 1, Epoch} {
		for name, tc := range map[string]struct {
			files   map[string]string
			changed bool
		}{
			"nothing":         {base, false},
			"a script added":  {map[string]string{"SKILL.md": doc, "a.md": "a", "scripts/save.py": "print(1)\n"}, true},
			"a program added": {map[string]string{"SKILL.md": doc, "a.md": "a", "tool.exe": "MZ\x00\x01\x02"}, true},
			"a file removed":  {map[string]string{"SKILL.md": doc}, true},
			"a file edited":   {map[string]string{"SKILL.md": doc, "a.md": "b"}, true},
		} {
			e := testEnv(t)
			old := skillFolder(t, e, base)
			ext := &old[0].Extensions[0]
			accepted := Fingerprint(e, ext)
			seen := &store.Seen{Epoch: epoch, Baseline: day0, Items: map[string]*store.SeenItem{key(e, ext, nil): {
				FirstSeen: day0, LastSeen: day0, Known: true, Accepted: accepted, AcceptedFiles: FileDigests(ext.Bundle), LastFiles: accepted[FieldFiles],
			}}}
			if err := store.SaveSeen(e, seen); err != nil {
				t.Fatal(err)
			}
			now := skillFolder(t, e, tc.files)
			Open(e).Judge(now)
			if got := changedFiles(now); got != tc.changed {
				t.Errorf("epoch %d, %s: changed %v", epoch, name, got)
			}
		}
	}
}
