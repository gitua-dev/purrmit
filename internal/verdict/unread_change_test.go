package verdict

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
)

// skillFolder writes a skill folder in the jailed home and gives the scan of it as it is now,
// read and checked as a scan does.
func skillFolder(t *testing.T, e *env.Env, files map[string]string) []clients.AppResult {
	t.Helper()
	dir := filepath.Join(e.Home, "skills", "s")
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	for rel, text := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		// Written at the time of the test's clock, whatever the file system's own resolution.
		if err := os.Chtimes(p, e.Now(), e.Now()); err != nil {
			t.Fatal(err)
		}
	}
	return scanSkill(t, e)
}

// scanSkill gives the scan of the skill folder skillFolder wrote, as it is now.
func scanSkill(t *testing.T, e *env.Env) []clients.AppResult {
	t.Helper()
	dir := filepath.Join(e.Home, "skills", "s")
	ext := model.Extension{
		ID: "claude-code|user|~/skills/s|s", Client: "claude-code", Kind: model.KindSkill, Name: "s",
		State: model.StateEnabled, File: filepath.Join(dir, "SKILL.md"), Bundle: inventory.ReadBundle(e, dir),
	}
	inventory.Examine(e, &ext)
	return world(ext)
}

func changedFiles(apps []clients.AppResult) bool {
	for _, r := range apps[0].Extensions[0].Judgement.Reasons {
		if r.ID == model.ReasonChanged && slices.Contains(r.Changed, FieldFiles) {
			return true
		}
	}
	return false
}

// What was not read is part of what the user saw: a program not read that is replaced by another
// one, a file rewritten under the same name and size in a folder that is not read, a binary file
// that changes, a file over the limit that grows or whose part past the limit changes at the
// same size, are changes, also after an answer settled the finding that names the folder.
// Reading the same entries again is not.
func TestUnreadEntriesAreTrackedForChange(t *testing.T) {
	skill := "---\nname: s\ndescription: s\n---\nRun the helper.\n"
	cases := []struct {
		name          string
		before, after map[string]string
	}{
		{"program in a skipped folder replaced",
			map[string]string{"SKILL.md": skill, "venv/bin/one.py": "print(1)"},
			map[string]string{"SKILL.md": skill, "venv/bin/two.py": "print(2)"}},
		{"binary program rewritten",
			map[string]string{"SKILL.md": skill, "bin/tool.exe": "MZ\x00one"},
			map[string]string{"SKILL.md": skill, "bin/tool.exe": "MZ\x00two"}},
		{"file over the limit grows past its read part",
			map[string]string{"SKILL.md": skill, "big.sh": bigText(0)},
			map[string]string{"SKILL.md": skill, "big.sh": bigText(10)}},
		{"program in a skipped folder rewritten at the same size",
			map[string]string{"SKILL.md": skill, "venv/bin/one.py": "print(1)"},
			map[string]string{"SKILL.md": skill, "venv/bin/one.py": "print(2)"}},
		{"file in node_modules rewritten at the same size",
			map[string]string{"SKILL.md": skill, "node_modules/x/index.js": "exports.a = 1;\n"},
			map[string]string{"SKILL.md": skill, "node_modules/x/index.js": "exports.a = 2;\n"}},
		{"file over the limit changes past its read part at the same size",
			map[string]string{"SKILL.md": skill, "big.md": bigText(0) + "tail one\n"},
			map[string]string{"SKILL.md": skill, "big.md": bigText(0) + "tail two\n"}},
	}
	for _, c := range cases {
		for _, answered := range []bool{false, true} {
			e := testEnv(t)
			apps := skillFolder(t, e, c.before)
			s := Open(e)
			s.Judge(apps)
			if answered {
				if err := s.Answer(apps, []Ref{{0, 0}}, store.AnswerMine); err != nil {
					t.Fatalf("%s: %v", c.name, err)
				}
			}
			again := scanSkill(t, e)
			Open(e).Judge(again)
			if changedFiles(again) {
				t.Errorf("%s (answered %v): the same folder read again is a change", c.name, answered)
			}
			// A later write: when a file was last written is the sign of a rewrite at the same size.
			at(e, day0.Add(time.Hour))
			now := skillFolder(t, e, c.after)
			Open(e).Judge(now)
			if !changedFiles(now) || now[0].Extensions[0].Judgement.Verdict != model.VerdictLook {
				t.Errorf("%s (answered %v): no change: %+v", c.name, answered, now[0].Extensions[0].Judgement)
			}
		}
	}
}

// bigText is a script over the per-file limit of a reading, extra bytes past it.
func bigText(extra int) string {
	b := make([]byte, 0, 1<<20+64+extra)
	b = append(b, "#!/bin/sh\n"...)
	for len(b) < 1<<20+32+extra {
		b = append(b, "echo padding\n"...)
	}
	return string(b[:1<<20+32+extra])
}

// A reading cut at a limit is worth a look. Once the user answered it, the thing is fine with
// less behind it than one read in full: the summaries of the computer and of the app count it
// apart. A file that changes nothing when unread (an image) does not.
func TestSummaryCountsFineButNotAllRead(t *testing.T) {
	e := testEnv(t)
	skill := "---\nname: s\ndescription: s\n---\nPlain text.\n"
	apps := skillFolder(t, e, map[string]string{"SKILL.md": skill, "notes/big.md": strings.Repeat("plain words\n", 100000)})
	s := Open(e)
	s.Judge(apps)
	if j := apps[0].Extensions[0].Judgement; j.Verdict != model.VerdictLook || !strings.Contains(reasonIDs(j), "read-cut") {
		t.Fatalf("a reading cut at a limit: %s", reasonIDs(j))
	}
	if err := s.Answer(apps, []Ref{{0, 0}}, store.AnswerMine); err != nil {
		t.Fatal(err)
	}
	apps = scanSkill(t, e)
	Open(e).Judge(apps)
	if j := apps[0].Extensions[0].Judgement; j.Verdict != model.VerdictOK {
		t.Fatalf("answered: %s", reasonIDs(j))
	}
	if m, a := Machine(apps), App(&apps[0]); m.Fine != 1 || m.NotAllRead != 1 || a.NotAllRead != 1 {
		t.Errorf("not all read: machine %+v, app %+v", m, a)
	}
	e = testEnv(t)
	clean := skillFolder(t, e, map[string]string{"SKILL.md": skill, "logo.png": tinyPNG})
	Open(e).Judge(clean)
	if m := Machine(clean); m.Fine != 1 || m.NotAllRead != 0 {
		t.Errorf("an image left unread: %+v", m)
	}
}

// A memory written before the entries not read were tracked holds the digest of the read files
// only. On the upgrade it takes the entries as they are now when the read files are the
// accepted ones, so nothing reads "changed"; from then on a replaced program is a change. A
// read file that changed before the upgrade stays an open change.
func TestUpgradeTakesUnreadEntriesAsTheyAre(t *testing.T) {
	skill := "---\nname: s\ndescription: s\n---\nRun the helper.\n"
	for _, readChanged := range []bool{false, true} {
		e := testEnv(t)
		apps := skillFolder(t, e, map[string]string{"SKILL.md": skill, "venv/bin/one.py": "print(1)"})
		ext := &apps[0].Extensions[0]
		accepted := Fingerprint(e, ext)
		accepted[FieldFiles] = bundleDigest(ext.Bundle, normalizeBundleText, false)
		if readChanged {
			accepted[FieldFiles] = digest("an older SKILL.md")
		}
		answer := &store.SeenAnswer{Kind: store.AnswerMine, At: day0}
		for _, f := range ext.Findings {
			answer.Reasons = append(answer.Reasons, token(&f))
		}
		seen := &store.Seen{Epoch: unreadFilesEpoch - 1, Baseline: day0, Items: map[string]*store.SeenItem{
			key(e, ext, nil): {FirstSeen: day0, LastSeen: day0, Known: true, Accepted: accepted, Answer: answer},
		}}
		if err := store.SaveSeen(e, seen); err != nil {
			t.Fatal(err)
		}
		Open(e).Judge(apps)
		if got := changedFiles(apps); got != readChanged {
			t.Errorf("read files changed %v: upgrade reads changed %v (%s)", readChanged, got, reasonIDs(apps[0].Extensions[0].Judgement))
		}
		if readChanged {
			continue
		}
		if j := apps[0].Extensions[0].Judgement; j.Verdict != model.VerdictOK {
			t.Errorf("the answer still holds after the upgrade: %s", reasonIDs(j))
		}
		now := skillFolder(t, e, map[string]string{"SKILL.md": skill, "venv/bin/two.py": "print(2)"})
		Open(e).Judge(now)
		if !changedFiles(now) {
			t.Errorf("after the upgrade a replaced program is a change: %s", reasonIDs(now[0].Extensions[0].Judgement))
		}
		for _, r := range now[0].Extensions[0].Judgement.Reasons {
			if r.ID == model.ReasonChanged && (r.Files == nil || !slices.Equal(r.Files.Changed, []string{"venv/"})) {
				t.Errorf("the change names the folder: %+v", r.Files)
			}
		}
	}
}

// tinyPNG is a whole PNG of one grey pixel: header, image data and end, every checksum right.
const tinyPNG = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x00\x00\x00\x00\x3a\x7e\x9b\x55\x00\x00\x00\nIDAT\x78\x9c\x63\x60\x00\x00\x00\x02\x00\x01\x48\xaf\xa4\x71\x00\x00\x00\x00IEND\xae\x42\x60\x82"
