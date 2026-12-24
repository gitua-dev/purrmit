package present

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/i18n"
)

// A link written in the text of a skill is not the skill going online: only a script that holds
// one is worded so. The two sentences stand side by side, each with its own hosts.
func TestSkillLinkWords(t *testing.T) {
	text := []string{"SKILL.md", "README.md", "references/api.md", "data.json", "LICENSE.txt.bak"}
	scripts := []string{"run.py", "scripts/run.sh", "tool.mjs", "go.ps1", "bin/fetch"}
	body := func(path, host string) string {
		if path == "bin/fetch" {
			return "#!/bin/sh\ncurl https://" + host + "/a\n"
		}
		return "see https://" + host + "/a\n"
	}
	const uk, en = "У тексті є посилання на %s.", "The text links to %s."
	const goesUK, goesEN = "Ходить в інтернет: %s.", "It goes online: %s."
	for _, textFile := range text {
		for _, script := range scripts {
			for _, tc := range []struct {
				name   string
				files  []string
				uk, en []string
				absent []string
			}{
				{"text only", []string{textFile, body(textFile, "docs.example.com"), script, "true\n"},
					[]string{fmt.Sprintf(uk, "docs.example.com")}, []string{fmt.Sprintf(en, "docs.example.com")},
					[]string{"Ходить в інтернет", "goes online:"}},
				{"script only", []string{textFile, "words\n", script, body(script, "api.example.com")},
					[]string{fmt.Sprintf(goesUK, "api.example.com")}, []string{fmt.Sprintf(goesEN, "api.example.com")},
					[]string{"посилання на", "links to"}},
				{"both", []string{textFile, body(textFile, "docs.example.com"), script, body(script, "api.example.com")},
					[]string{fmt.Sprintf(goesUK, "api.example.com"), fmt.Sprintf(uk, "docs.example.com")},
					[]string{fmt.Sprintf(goesEN, "api.example.com"), fmt.Sprintf(en, "docs.example.com")}, nil},
				{"the same host twice", []string{textFile, body(textFile, "api.example.com"), script, body(script, "api.example.com")},
					[]string{fmt.Sprintf(goesUK, "api.example.com")}, []string{fmt.Sprintf(goesEN, "api.example.com")},
					[]string{"посилання на", "links to"}},
			} {
				ext := skillOf(tc.files...)
				for lang, want := range map[i18n.Lang][]string{i18n.UK: tc.uk, i18n.EN: tc.en} {
					var got []string
					for _, l := range Can(i18n.Loc{Lang: lang}, ext) {
						got = append(got, l.Text)
					}
					all := strings.Join(got, "\n")
					for _, s := range want {
						if !slices.Contains(got, s) {
							t.Errorf("%s %s %s %v: no %q in:\n%s", textFile, script, tc.name, lang, s, all)
						}
					}
					for _, s := range tc.absent {
						if strings.Contains(all, s) {
							t.Errorf("%s %s %s %v: %q in:\n%s", textFile, script, tc.name, lang, s, all)
						}
					}
				}
			}
		}
	}
}
