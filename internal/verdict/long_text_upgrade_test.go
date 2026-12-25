package verdict

import (
	"slices"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/textfile"
)

// A memory written by a build that read only the first part of a long text holds that text as a
// part read and a part not read. The build that reads it whole migrates nothing: the extension
// shows once as an ordinary update, and so does not hide a change made in the meantime.
func TestLongTextReadFurtherIsAnOrdinaryUpdate(t *testing.T) {
	const doc = "---\nname: notes\n---\nKeep notes.\n"
	table := strings.Repeat("acorn\t\tM232,104a56.06,56.06,0,0,0-56-56H136\n", textfile.MaxOtherBytes/40+2000)
	files := map[string]string{"SKILL.md": doc, "a.md": "a", "data/table.tsv": table}
	for _, epoch := range []int{Epoch - 1, Epoch} {
		e := testEnv(t)
		old := skillFolder(t, e, files)
		x := &old[0].Extensions[0]
		// As the older build read it: the first part, the rest not.
		f := x.Bundle.File("data/table.tsv")
		f.Data = f.Data[:textfile.MaxOtherBytes]
		x.Bundle.Unread = append(x.Bundle.Unread, model.UnreadEntry{Path: "data/table.tsv", Reason: model.UnreadTooBig, Files: 1, Digest: "old"})
		x.Bundle.Truncated = true
		fp := Fingerprint(e, x)
		item := &store.SeenItem{FirstSeen: day0, LastSeen: day0, Known: true, Accepted: fp, AcceptedFiles: FileDigests(x.Bundle), LastFiles: fp[FieldFiles]}
		seen := &store.Seen{Epoch: epoch, Baseline: day0, Items: map[string]*store.SeenItem{key(e, x, nil): item}}
		if err := store.SaveSeen(e, seen); err != nil {
			t.Fatal(err)
		}
		now := skillFolder(t, e, files)
		Open(e).Judge(now)
		if j := now[0].Extensions[0].Judgement; !changedFiles(now) || !j.Updated() || j.Verdict != model.VerdictOK {
			t.Errorf("epoch %d: changed %v, an ordinary update %v, verdict %s, reasons %v", epoch, changedFiles(now), j.Updated(), j.Verdict.Code(), reasonIDs(j))
		} else if fc := j.Update.Files; fc == nil || !slices.Equal(fc.Changed, []string{"data/table.tsv"}) || len(fc.Added) != 0 || fc.Removed != 0 {
			t.Errorf("epoch %d: one file changed, got %+v", epoch, fc)
		}
	}
}
