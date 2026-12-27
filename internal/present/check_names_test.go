package present

import (
	"strings"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/model"
)

func TestCheckNameLinesSpacesAndNBSP(t *testing.T) {
	nbsp := string(rune(0x00a0))
	for _, okName := range []string{"two  spaces", "with" + nbsp + "nbsp"} {
		r := &check.Report{
			Ext: model.Extension{ID: "check:~/work/" + okName, Name: okName},
		}
		if lines := CheckNameLines(en, r); len(lines) != 0 {
			t.Errorf("%q: unexpected cleaned name lines: %v", okName, lines)
		}
		rows := CheckRows(en, r, time.Time{})
		hasCleanInside := false
		for _, row := range rows {
			if row.Label == "Inside" && len(row.Lines) == 1 && strings.Contains(row.Lines[0], "no hidden text") {
				hasCleanInside = true
			}
		}
		if !hasCleanInside {
			t.Errorf("%q: expected clean Inside row, got %+v", okName, rows)
		}
	}
}

func TestCheckNameLinesIncludesManifestAndFrontmatterNames(t *testing.T) {
	zwsp := string(rune(0x200b))
	r := &check.Report{
		Ext:         model.Extension{ID: "check:~/work/plug", Name: "goodname"},
		HiddenNames: []string{"good\x1b[8mname", "good" + zwsp + "name", "good\nname"},
	}
	lines := CheckNameLines(en, r)
	if len(lines) != 3 {
		t.Fatalf("got %d lines: %v", len(lines), lines)
	}
	joined := strings.Join(lines, "\n")
	for _, want := range []string{"<U+001B>", "<U+200B>", "<U+000A>"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %s in %q", want, joined)
		}
	}
	for _, row := range CheckRows(en, r, time.Time{}) {
		if row.Label == "Inside" && row.Verdict == model.VerdictOK {
			t.Errorf("must not vouch for clean Inside row: %+v", row)
		}
	}
}

func TestProblemLineHooksCut(t *testing.T) {
	p := clients.Problem{File: "settings.json", HooksCut: 5000}
	if got := ProblemLine(en, "Claude Code", p); got != "Claude Code: the hooks file holds more than 5000 hooks; only the first 5000 were read. The rest were not checked." {
		t.Errorf("en line = %q", got)
	}
	if got := ProblemLine(uk, "Claude Code", p); got != "Claude Code: у файлі хуків понад 5000 хуків, прочитано лише перші 5000. Решту не перевірено." {
		t.Errorf("uk line = %q", got)
	}
	if got := ProblemShort(en, p); got != "not all hooks were read" {
		t.Errorf("en short = %q", got)
	}
	if got := ProblemShort(uk, p); got != "хуки прочитано не всі" {
		t.Errorf("uk short = %q", got)
	}
}
