package verdict

import (
	"testing"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
)

// An answer an earlier build saved about what was not read, one finding for all entries of a kind,
// still covers the same entries now that each is told in a sentence of its own; and how far an
// entry was searched is no change of the extension.
func TestAnswerCoversUnreadEntriesInNewSentences(t *testing.T) {
	entries := []model.UnreadEntry{
		{Path: "a.dat", Reason: model.UnreadBinary, Files: 1, Digest: "1"},
		{Path: "big.md", Reason: model.UnreadTooBig, Files: 1, Digest: "2"},
		{Path: "big.sh", Reason: model.UnreadTooBig, Files: 1, Program: true, Digest: "3"},
		{Path: "closed.md", Reason: model.UnreadFailed, Files: 1},
		{Path: "node_modules/", Reason: model.UnreadSkippedFolder, Files: 4, Program: true, Digest: "4"},
		{Path: "tool.exe", Reason: model.UnreadBinary, Files: 1, Program: true, Digest: "5"},
		{Path: "venv/", Reason: model.UnreadSkippedFolder, Files: 4, Digest: "6"},
		{Path: "z/", Reason: model.UnreadLimit, Files: 9, More: true, Digest: "7"},
	}
	app := func(entries []model.UnreadEntry, findings []model.Finding) []clients.AppResult {
		ext := model.Extension{ID: "skill:x", Kind: model.KindSkill, Name: "x",
			Bundle: &model.Bundle{Truncated: true, Skipped: true, Unread: entries, Files: []model.BundleFile{{Path: "SKILL.md", Data: []byte("x")}}}}
		ext.Findings = findings
		if findings == nil {
			ext.Findings = checks.Run(&ext, checks.Context{})
		}
		return []clients.AppResult{{Present: true, Extensions: []model.Extension{ext}}}
	}
	look := func(id, count, file string) model.Finding {
		return model.Finding{ID: id, Outcome: model.OutcomeWorthALook, Params: map[string]string{checks.ParamCount: count, checks.ParamFile: file}}
	}
	old := app(entries, []model.Finding{
		look(checks.ProgramNotRead, "3", "big.sh, node_modules/, tool.exe"), look(checks.ReadCut, "2", "big.md, z/"),
		look(checks.InstructionsNotRead, "1", "closed.md"), look(checks.FileNotRead, "2", "a.dat, venv/"),
	})
	s := Memory(envtest.Home(t, "empty"), true)
	s.Judge(old)
	if err := s.Answer(old, []Ref{{0, 0}}, store.AnswerMine); err != nil {
		t.Fatal(err)
	}

	searched := make([]model.UnreadEntry, len(entries))
	for i, u := range entries {
		if u.Reason == model.UnreadSkippedFolder || u.Reason == model.UnreadBinary {
			u.Searched = model.Searched(1 + i%3)
		}
		searched[i] = u
	}
	now := app(searched, nil)
	if len(now[0].Extensions[0].Findings) < 5 {
		t.Fatalf("the entries are not told apart: %+v", now[0].Extensions[0].Findings)
	}
	s.Judge(now)
	if j := now[0].Extensions[0].Judgement; j.Verdict != model.VerdictOK || len(j.Reasons) != 0 || len(j.Settled) == 0 {
		t.Errorf("the answer is lost: %v %+v", j.Verdict, j.Reasons)
	}

	// Another entry not read is not covered.
	more := append(searched, model.UnreadEntry{Path: "zz.exe", Reason: model.UnreadBinary, Files: 1, Program: true, Digest: "8"})
	changed := app(more, nil)
	s.Judge(changed)
	if j := changed[0].Extensions[0].Judgement; j.Verdict != model.VerdictLook {
		t.Errorf("a new program is covered: %v", j.Verdict)
	}
}
