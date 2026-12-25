package present

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
)

// A skill with folders of libraries, some holding code and some not, says each in its own words;
// the line on a server says the same of the folders without code.
func TestNoCodeFolderWords(t *testing.T) {
	folder := func(path string, searched model.Searched, program bool) model.UnreadEntry {
		return model.UnreadEntry{Path: path, Reason: model.UnreadSkippedFolder, Files: 2, Searched: searched, Program: program}
	}
	unread := []model.UnreadEntry{
		folder(".venv/", model.SearchedNone, false),
		folder("node_modules/", model.SearchedNone, false),
		folder("venv/", model.SearchedWhole, true),
	}
	skill := &model.Extension{Kind: model.KindSkill, Bundle: &model.Bundle{Unread: unread}}
	for _, tc := range []struct {
		lang   i18n.Lang
		noCode string
		other  string
		line   string
	}{
		{i18n.UK, ".venv, node_modules (сторонні бібліотеки) пропустив: коду там не побачив.",
			"У venv (сторонні бібліотеки) перевірив лише, чи немає навмисно замаскованого коду. Не знайшов.",
			"У venv шукав лише схований код. .venv, node_modules (сторонні бібліотеки) пропустив: коду там не побачив."},
		{i18n.EN, "I skipped .venv, node_modules (third-party libraries): I saw no code in it.",
			"In venv (third-party libraries) I only checked for code disguised on purpose. I found none.",
			"In venv I looked only for hidden code. I skipped .venv, node_modules (third-party libraries): I saw no code in it."},
	} {
		loc := i18n.Loc{Lang: tc.lang}
		var got []string
		for _, f := range checks.Run(skill, checks.Context{}) {
			got = append(got, Finding(loc, f, "Codex").Text)
		}
		all := strings.Join(got, "\n")
		if !strings.Contains(all, tc.noCode) || !strings.Contains(all, tc.other) || len(got) != 2 {
			t.Errorf("%v: findings\n%s", tc.lang, all)
		}
		if line := NotRead(loc, unread); line != tc.line {
			t.Errorf("%v: line %q, want %q", tc.lang, line, tc.line)
		}
	}
}
