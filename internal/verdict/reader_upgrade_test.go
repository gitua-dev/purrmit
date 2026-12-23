package verdict

import (
	"slices"
	"testing"

	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
)

// A newer build reads the same files differently: a data file is known by its signature, a
// folder an older build stopped at is read inside. On the scan that upgrades the memory none of
// that is a change of the extension; a file both builds read whole and that differs is one, and
// after the upgrade a replaced file is a change again. A change the older build was already
// showing stays, and so does one in a memory that holds the files as one digest with no record
// of its last scan: nothing there can be compared, and nothing is dropped in silence.
func TestUpgradeTakesHowTheNewReaderSeesTheFiles(t *testing.T) {
	skill := "---\nname: s\ndescription: s\n---\nUse assets/reference.docx.\n"
	files := map[string]string{
		"SKILL.md":               skill,
		"assets/reference.docx":  "PK\x03\x04" + string(make([]byte, 64)),
		"deep/a/b/c/d/e/f/x.txt": "notes",
	}
	tests := []struct {
		name    string
		old     func(now map[string]string) map[string]string // the per-file memory an older reader left
		last    string                                        // LastFiles: "accepted", "other" or none
		changed bool
	}{
		{"a data file the old build kept as an unknown binary", func(now map[string]string) map[string]string {
			now[unreadKey("assets/reference.docx")] = "binary:an older fact"
			return now
		}, "", false},
		{"a folder the old build stopped at", func(now map[string]string) map[string]string {
			delete(now, digest("deep/a/b/c/d/e/f/x.txt"))
			now[unreadKey("deep/a/b/c/d/e/")] = "folder:1 file"
			return now
		}, "", false},
		{"a file the old build read only to its limit", func(now map[string]string) map[string]string {
			now[digest("SKILL.md")] = "0123456789abcdef"
			now[unreadKey("SKILL.md")] = "too-big:1"
			return now
		}, "", false},
		{"no digest per file, no record of the last scan", func(map[string]string) map[string]string { return nil }, "", true},
		{"no digest per file, the last scan saw no change", func(map[string]string) map[string]string { return nil }, "accepted", false},
		{"a change of a data file the older build was showing", func(now map[string]string) map[string]string {
			now[unreadKey("assets/reference.docx")] = "binary:an older fact"
			return now
		}, "other", true},
		{"the older build saw the files unchanged", func(now map[string]string) map[string]string {
			now[unreadKey("assets/reference.docx")] = "binary:an older fact"
			return now
		}, "accepted", false},
		{"a file both builds read changed before the upgrade", func(now map[string]string) map[string]string {
			now[digest("SKILL.md")] = "0123456789abcdef"
			now[unreadKey("assets/reference.docx")] = "binary:an older fact"
			return now
		}, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := testEnv(t)
			apps := skillFolder(t, e, files)
			ext := &apps[0].Extensions[0]
			accepted := Fingerprint(e, ext)
			accepted[FieldFiles] = digest("what an older reader saw")
			item := &store.SeenItem{FirstSeen: day0, LastSeen: day0, Known: true, Accepted: accepted,
				AcceptedFiles: tt.old(FileDigests(ext.Bundle))}
			switch tt.last {
			case "accepted":
				item.LastFiles = accepted[FieldFiles]
			case "other":
				item.LastFiles = digest("what the older reader saw at its last scan")
			}
			seen := &store.Seen{Epoch: filesEpoch - 1, Baseline: day0, Items: map[string]*store.SeenItem{key(e, ext, nil): item}}
			if err := store.SaveSeen(e, seen); err != nil {
				t.Fatal(err)
			}
			Open(e).Judge(apps)
			if got := changedFiles(apps); got != tt.changed {
				t.Fatalf("upgrade reads changed %v, want %v (%s)", got, tt.changed, reasonIDs(apps[0].Extensions[0].Judgement))
			}
			if tt.changed {
				if tt.last != "" || tt.old(map[string]string{}) == nil {
					return
				}
				// The change names the file that differs, not the ones the new reader sees otherwise.
				for _, r := range apps[0].Extensions[0].Judgement.Reasons {
					if r.ID == model.ReasonChanged && (r.Files == nil || !slices.Equal(r.Files.Changed, []string{"SKILL.md"}) ||
						len(r.Files.Added) != 0 || r.Files.Removed != 0) {
						t.Errorf("the change names %+v", r.Files)
					}
				}
				return
			}
			again := skillFolder(t, e, files)
			Open(e).Judge(again)
			if changedFiles(again) || again[0].Extensions[0].Judgement.Verdict != model.VerdictOK {
				t.Errorf("the next scan: %s", reasonIDs(again[0].Extensions[0].Judgement))
			}
			replaced := map[string]string{}
			for k, v := range files {
				replaced[k] = v
			}
			replaced["assets/reference.docx"] = "PK\x03\x04" + string(make([]byte, 99))
			now := skillFolder(t, e, replaced)
			Open(e).Judge(now)
			if !changedFiles(now) {
				t.Errorf("after the upgrade a replaced data file is a change: %s", reasonIDs(now[0].Extensions[0].Judgement))
			}
		})
	}
}

// Every scan records the digest of the files as it read them: equal to the accepted one while
// nothing changed, the new one while a change waits for the user's answer.
func TestScanRecordsTheFilesItSaw(t *testing.T) {
	e := testEnv(t)
	files := map[string]string{"SKILL.md": "---\nname: s\ndescription: s\n---\nHello.\n"}
	apps := skillFolder(t, e, files)
	Open(e).Judge(apps)
	Open(e).Judge(skillFolder(t, e, files))
	item := func() *store.SeenItem {
		seen, err := store.LoadSeen(e)
		if err != nil || len(seen.Items) != 1 {
			t.Fatalf("memory: %v, %d items", err, len(seen.Items))
		}
		for _, it := range seen.Items {
			return it
		}
		return nil
	}
	if it := item(); it.LastFiles == "" || it.LastFiles != it.Accepted[FieldFiles] {
		t.Errorf("unchanged: last %q, accepted %q", it.LastFiles, it.Accepted[FieldFiles])
	}
	files["SKILL.md"] += "More.\n"
	changed := skillFolder(t, e, files)
	Open(e).Judge(changed)
	if !changedFiles(changed) {
		t.Fatal("the edit is no change")
	}
	if it := item(); it.LastFiles == "" || it.LastFiles == it.Accepted[FieldFiles] {
		t.Errorf("a change waits: last %q equals accepted %q", it.LastFiles, it.Accepted[FieldFiles])
	}
}
