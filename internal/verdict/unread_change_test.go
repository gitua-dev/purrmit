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

// changedFiles reports that the files of the first record read as changed: as a question
// ("changed") or as an ordinary update.
func changedFiles(apps []clients.AppResult) bool {
	j := apps[0].Extensions[0].Judgement
	for _, r := range j.Reasons {
		if r.ID == model.ReasonChanged && slices.Contains(r.Changed, FieldFiles) {
			return true
		}
	}
	return j.Update != nil && slices.Contains(j.Update.Changed, FieldFiles)
}

// What was not read is part of what the user saw: a program not read that is replaced by another
// one, a file rewritten under the same name and size in a folder that is not read, a binary file
// that changes, a file over the limit whose part past the limit changes at the same size, are
// changes that stay a question (no check looked at what is new), also after an answer settled
// the finding that names the folder. A long script read whole that grows is an ordinary update.
// Reading the same entries again is no change.
func TestUnreadEntriesAreTrackedForChange(t *testing.T) {
	skill := "---\nname: s\ndescription: s\n---\nRun the helper.\n"
	cases := []struct {
		name          string
		before, after map[string]string
		// want is the verdict after the change.
		want model.Verdict
	}{
		{"program in a skipped folder replaced",
			map[string]string{"SKILL.md": skill, "venv/bin/one.py": "print(1)"},
			map[string]string{"SKILL.md": skill, "venv/bin/two.py": "print(2)"}, model.VerdictLook},
		{"binary program rewritten",
			map[string]string{"SKILL.md": skill, "bin/tool.exe": "MZ\x00one"},
			map[string]string{"SKILL.md": skill, "bin/tool.exe": "MZ\x00two"}, model.VerdictLook},
		{"long script read whole grows",
			map[string]string{"SKILL.md": skill, "big.sh": bigText(0)},
			map[string]string{"SKILL.md": skill, "big.sh": bigText(10)}, model.VerdictOK},
		{"program in a skipped folder rewritten at the same size",
			map[string]string{"SKILL.md": skill, "venv/bin/one.py": "print(1)"},
			map[string]string{"SKILL.md": skill, "venv/bin/one.py": "print(2)"}, model.VerdictLook},
		{"file in node_modules rewritten at the same size",
			map[string]string{"SKILL.md": skill, "node_modules/x/index.js": "exports.a = 1;\n"},
			map[string]string{"SKILL.md": skill, "node_modules/x/index.js": "exports.a = 2;\n"}, model.VerdictLook},
		{"file over the limit changes past its read part at the same size",
			map[string]string{"SKILL.md": skill, "big.md": bigText(3<<20) + "tail one\n"},
			map[string]string{"SKILL.md": skill, "big.md": bigText(3<<20) + "tail two\n"}, model.VerdictLook},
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
			j := now[0].Extensions[0].Judgement
			if !changedFiles(now) || j.Verdict != c.want || j.Updated() != (c.want == model.VerdictOK) {
				t.Errorf("%s (answered %v): want a change with verdict %v: %+v", c.name, answered, c.want, j)
			}
		}
	}
}

// bigText is a script of 1 MiB and a little more, extra bytes longer: whole within the limit of one
// text, over it with 3 MiB more.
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
	apps := skillFolder(t, e, map[string]string{"SKILL.md": skill, "notes/big.md": strings.Repeat("plain words\n", 360000)})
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

// A file is one file however it was read: read in part and later whole, or a file that was not text
// and now is, it changed. It was neither removed nor added.
func TestAFileReadAnotherWayIsAChangedFile(t *testing.T) {
	text := func(data string) *model.Bundle {
		return &model.Bundle{Files: []model.BundleFile{{Path: "SKILL.md", Data: []byte("a")}, {Path: "t.tsv", Data: []byte(data)}}}
	}
	part := func(data string) *model.Bundle {
		b := text(data)
		b.Unread = []model.UnreadEntry{{Path: "t.tsv", Reason: model.UnreadTooBig, Files: 1, Digest: "1"}}
		return b
	}
	binary := &model.Bundle{Files: text("").Files[:1], Unread: []model.UnreadEntry{{Path: "t.tsv", Reason: model.UnreadBinary, Files: 1, Digest: "2"}}}
	for name, tc := range map[string]struct {
		was, now *model.Bundle
		unread   bool
	}{
		"a part, then all":             {part("ab"), text("abcd"), false},
		"a part, then the same as all": {part("ab"), text("ab"), false},
		"all, then a part":             {text("abcd"), part("ab"), true},
		"no text, then text":           {binary, text("ab"), false},
		"text, then no text":           {text("ab"), binary, true},
		"a part, then no text":         {part("ab"), binary, true},
		"a part, then another part":    {part("ab"), part("ac"), false},
	} {
		fc := fileChange(&store.SeenItem{AcceptedFiles: FileDigests(tc.was)}, tc.now)
		if fc == nil || !slices.Equal(fc.Changed, []string{"t.tsv"}) || len(fc.Added) != 0 || fc.Removed != 0 || fc.Unread != tc.unread {
			t.Errorf("%s: %+v", name, fc)
		}
	}
}

// The question about an update tells that it is one only for the files not read to the end; a
// question about anything else, or an update told calmly, does not.
func TestQuestionAboutAnUpdateSaysItWasNotRead(t *testing.T) {
	readFully := &model.Bundle{Files: []model.BundleFile{{Path: "a.md", Data: []byte("a")}}}
	cut := &model.Bundle{Files: readFully.Files, Unread: []model.UnreadEntry{{Path: "b.wasm", Reason: model.UnreadBinary, Files: 1, Program: true, Digest: "1"}}}
	for _, c := range []struct {
		name          string
		bundle        *model.Bundle
		command       string
		asked, unread bool
	}{
		{"a new version read in full", readFully, "node", false, false},
		{"a new version with a program not read", cut, "node", true, true},
		{"another command as well", cut, "deno", true, false},
	} {
		e := testEnv(t)
		plugin := func(version, command string, b *model.Bundle) []clients.AppResult {
			p := pluginWithSkill(e, version, "one")[:1]
			p[0].Bundle, p[0].Launch = b, &model.Launch{Command: command}
			return world(p...)
		}
		Open(e).Judge(plugin("1.0.0", "node", c.bundle))
		apps := plugin("1.1.0", c.command, c.bundle)
		Open(e).Judge(apps)
		j := apps[0].Extensions[0].Judgement
		if asked := len(j.Reasons) > 0; asked != c.asked || asked && j.Reasons[0].Unread != c.unread {
			t.Errorf("%s: %+v", c.name, j)
		}
	}
}
