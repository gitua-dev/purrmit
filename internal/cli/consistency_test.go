package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// The plain list, the JSON list and the verdict function describe one and the same record
// (every displayed value comes
// from one function): the mark of a text row is the mark of that record's verdict in the JSON,
// both are what internal/verdict says about the record the inventory holds, and the same goes for
// every app and for the line of the whole computer.
func TestListTextJSONAndRecordAgree(t *testing.T) {
	columns := regexp.MustCompile(` {3,}`)
	for _, set := range []string{
		"claude-code-basic", "claude-code-secrets", "claude-code-plugin", "claude-code-hooks",
		"claude-desktop-basic", "vscode-basic", "codex-basic", "readonly-apps", "skills-basic",
	} {
		for _, lang := range []string{"uk", "en"} {
			e := envtest.Home(t, set)
			loc := i18n.Loc{Lang: i18n.EN}
			if lang == "uk" {
				loc.Lang = i18n.UK
			}
			_, text, _ := run(t, e, "list", "--lang", lang)
			_, raw, _ := run(t, e, "list", "--json")
			var doc listDoc
			if err := json.Unmarshal([]byte(raw), &doc); err != nil {
				t.Fatalf("%s: %v", set, err)
			}
			inv := inventory.Load(e)
			session := verdict.Peek(e)
			session.Judge(inv.Apps)
			apps := inv.Present()

			// The whole computer: one line, the same verdict in the JSON.
			sum := verdict.Machine(apps)
			sum.First = session.First()
			if line := present.Mark(sum.Verdict, false) + " " + present.HomeLine(loc, sum); !strings.Contains(text, "\n\n"+line+"\n") {
				t.Errorf("%s %s: no verdict line %q in\n%s", set, lang, line, text)
			}
			if doc.Verdict != sum.Verdict.Code() || doc.Bad != sum.Bad || doc.WorthALook != sum.Look || doc.BadKept != sum.Kept {
				t.Errorf("%s: JSON verdict %s %d/%d/%d, function %s %d/%d/%d", set, doc.Verdict, doc.Bad, doc.WorthALook, doc.BadKept,
					sum.Verdict.Code(), sum.Bad, sum.Look, sum.Kept)
			}

			// The rows of the text, in order: every line of an app's block that has columns.
			var rows [][]string
			var marks []string
			inApps := false
			for _, line := range strings.Split(text, "\n") {
				for i := range apps {
					inApps = inApps || strings.HasPrefix(line, apps[i].Spec.Name+" · ")
				}
				if !inApps || !strings.HasPrefix(line, "  ") || len([]rune(line)) < 4 {
					continue
				}
				r := []rune(line)
				if cols := columns.Split(strings.TrimSpace(string(r[3:])), -1); len(cols) >= 2 {
					rows, marks = append(rows, cols), append(marks, strings.TrimSpace(string(r[2:3])))
				}
			}
			var records []*model.Extension
			for a := range apps {
				for i := range apps[a].Extensions {
					records = append(records, &apps[a].Extensions[i])
				}
			}
			var fromJSON []listExt
			for a, app := range doc.Apps {
				fromJSON = append(fromJSON, app.Extensions...)
				if want := verdict.App(&apps[a]).Verdict.Code(); app.Verdict != want {
					t.Errorf("%s app %s: JSON verdict %q, function %q", set, app.ID, app.Verdict, want)
				}
				if word, v, ok := present.AppVerdict(loc, &apps[a]); ok && !strings.Contains(text, "\n"+app.Name+" · ") ||
					ok && !strings.Contains(text, " · "+present.Mark(v, false)+" "+word+"\n") {
					t.Errorf("%s %s: the header of %s does not carry %q", set, lang, app.Name, word)
				}
			}
			if len(rows) != len(records) || len(fromJSON) != len(records) || len(records) == 0 {
				t.Fatalf("%s %s: %d text rows, %d JSON records, %d inventory records\n%s", set, lang, len(rows), len(fromJSON), len(records), text)
			}
			for i, rec := range records {
				j := fromJSON[i]
				// What the text says about the record, rebuilt from its JSON alone.
				mark := ""
				if v := verdictOf(t, j.Verdict); v > model.VerdictOK {
					mark = present.Mark(v, false)
				}
				if marks[i] != mark || rows[i][0] != present.Truncate(j.Name, listNameMax) || rows[i][1] != present.Kind(loc, kindOf(t, j.Kind)) {
					t.Errorf("%s %s row %d: text %q %q, JSON %q %s %s", set, lang, i, marks[i], rows[i], mark, j.Name, j.Kind)
				}
				// And the JSON agrees with the record the inventory holds.
				if j.ID != rec.ID || j.Outcome != model.OutcomeOf(rec.Findings).Code() || len(j.Findings) != len(rec.Findings) {
					t.Errorf("%s record %d: JSON id %q outcome %q, record id %q outcome %q", set, i, j.ID, j.Outcome, rec.ID, model.OutcomeOf(rec.Findings).Code())
				}
				if j.Verdict != rec.Judgement.Verdict.Code() || len(j.Reasons) != len(rec.Judgement.Reasons) || j.Kept != rec.Judgement.Kept {
					t.Errorf("%s record %d: JSON verdict %q with %d reasons, record %q with %d", set, i, j.Verdict, len(j.Reasons), rec.Judgement.Verdict.Code(), len(rec.Judgement.Reasons))
				}
				for n, r := range j.Reasons {
					if r.ID != rec.Judgement.Reasons[n].ID || r.Verdict != rec.Judgement.Reasons[n].Verdict.Code() {
						t.Errorf("%s record %d reason %d: JSON %+v, record %+v", set, i, n, r, rec.Judgement.Reasons[n])
					}
				}
				for _, line := range model.Lines {
					if got, want := j.Access[line.Code()], rec.Access[line]; got.Level != want.Level.Code() || got.Source != want.Source.Code() {
						t.Errorf("%s record %d line %s: JSON %s/%s, record %s/%s", set, i, line.Code(), got.Level, got.Source, want.Level.Code(), want.Source.Code())
					}
				}
			}
		}
	}
}

// A list never shows an access level: the levels
// describe, on the card. The hook diagnostics may use the word in a sentence.
func TestListRowsNameNoLevel(t *testing.T) {
	sets, err := os.ReadDir(filepath.Join(envtest.RepoRoot(t), "tests", "fixtures", "homes"))
	if err != nil {
		t.Fatal(err)
	}
	hookDiagnostics := strings.NewReplacer(
		"невідомо, що він робить", "",
		"що він робить, невідомо,", "",
		"що вони роблять, невідомо,", "",
		"unknown what it does", "",
		"what it does is unknown,", "",
		"what they do is unknown,", "",
		"що саме запускається, невідомо", "",
		"what it starts is unknown", "",
		// The count of extensions when their settings could not be read.
		"extensions unknown", "",
	)
	for _, set := range sets {
		if !set.IsDir() {
			continue
		}
		for _, lang := range []string{"uk", "en"} {
			_, text, _ := run(t, envtest.Home(t, set.Name()), "list", "--lang", lang)
			levelText := hookDiagnostics.Replace(strings.ToLower(text))
			for _, word := range []string{"невідомо", "широко", "обмежено", "unknown", "wide", "limited", "безпечн", "safe"} {
				if strings.Contains(levelText, word) {
					t.Errorf("%s %s: the list says %q:\n%s", set.Name(), lang, word, text)
				}
			}
		}
	}
}

func verdictOf(t *testing.T, code string) model.Verdict {
	t.Helper()
	for v := model.Verdict(0); v < 8; v++ {
		if v.Code() == code {
			return v
		}
	}
	t.Fatalf("no verdict has the code %q", code)
	return 0
}

// The helpers below turn a code of the JSON contract back into the model value, by asking every
// value for its code: a code that no value owns fails the test.
func kindOf(t *testing.T, code string) model.Kind {
	t.Helper()
	for k := model.Kind(0); k < 32; k++ {
		if k.Code() == code {
			return k
		}
	}
	t.Fatalf("no kind has the code %q", code)
	return 0
}
