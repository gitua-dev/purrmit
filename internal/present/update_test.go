package present

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// The exact text of an ordinary update, for a row and for the card, in both languages.
func TestUpdateTexts(t *testing.T) {
	uk, en := i18n.Loc{Lang: i18n.UK}, i18n.Loc{Lang: i18n.EN}
	update := func(fc *model.FileChange, fields ...string) *model.Reason {
		return &model.Reason{ID: model.ReasonChanged, Verdict: model.VerdictOK, Changed: fields, Files: fc}
	}
	cases := []struct {
		name  string
		loc   i18n.Loc
		r     *model.Reason
		what  string
		lines string
	}{
		{"one file", uk, update(&model.FileChange{Changed: []string{"SKILL.md"}}, "files"),
			"змінено SKILL.md", "Зміни у файлах: змінено SKILL.md."},
		{"changed and added", uk, update(&model.FileChange{Changed: []string{"SKILL.md"}, Added: []string{"EXAMPLES.md"}}, "files"),
			"змінено SKILL.md, додано EXAMPLES.md", "Зміни у файлах: змінено SKILL.md, додано EXAMPLES.md."},
		{"new version with files", uk, update(&model.FileChange{Changed: []string{"SKILL.md"}}, "files", "version"),
			"нова версія, змінено SKILL.md", "Нова версія. Зміни у файлах: змінено SKILL.md."},
		{"version alone", uk, update(nil, "version"), "нова версія", "Нова версія."},
		{"no digest per file", uk, update(nil, "files"), "змінились файли", "Змінились файли."},
		{"removed only", uk, update(&model.FileChange{Removed: 2}, "files"), "прибрано 2 файли", "Зміни у файлах: прибрано 2 файли."},
		{"many files", uk, update(&model.FileChange{Changed: []string{"a.md", "b.md", "c.md", "d.md", "e.md", "f.md"}}, "files"),
			"змінено a.md, b.md, c.md і ще 3", "Зміни у файлах: змінено a.md, b.md, c.md, d.md, e.md і ще 1."},
		{"english", en, update(&model.FileChange{Changed: []string{"SKILL.md"}, Added: []string{"run.sh"}, Removed: 1}, "files", "version"),
			"new version, changed SKILL.md, added run.sh, removed 1 file",
			"New version. File changes: changed SKILL.md, added run.sh, removed 1 file."},
		{"english, no names", en, update(nil, "files"), "files changed", "Its files changed."},
	}
	for _, c := range cases {
		got := Update(c.loc, c.r)
		if got.What != c.what || strings.Join(got.Lines, " | ") != c.lines {
			t.Errorf("%s:\n got  %q / %q\n want %q / %q", c.name, got.What, strings.Join(got.Lines, " | "), c.what, c.lines)
		}
	}
	if got := Update(uk, nil); got.What != "" || len(got.Lines) != 0 {
		t.Errorf("no update, no text: %+v", got)
	}
}

// The line of the updates under the verdict of the computer.
func TestHomeUpdatedLine(t *testing.T) {
	uk, en := i18n.Loc{Lang: i18n.UK}, i18n.Loc{Lang: i18n.EN}
	if got := HomeUpdated(uk, verdict.Summary{}); got != "" {
		t.Errorf("no updates, no line: %q", got)
	}
	if got, want := HomeUpdated(uk, verdict.Summary{Updated: 31}), "Оновилось: 31. Підозрілого в оновленнях не знайдено."; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := HomeUpdated(en, verdict.Summary{Updated: 1}), "Updated: 1. Nothing suspicious found in the updates."; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	for n, want := range map[int]string{1: "Запам'ятано 1 оновлення.", 2: "Запам'ятано 2 оновлення.", 5: "Запам'ятано 5 оновлень.", 21: "Запам'ятано 21 оновлення.", 31: "Запам'ятано 31 оновлення.", 11: "Запам'ятано 11 оновлень."} {
		if got := uk.N(i18n.UpdatedRemembered, n); got != want {
			t.Errorf("%d: got %q, want %q", n, got, want)
		}
	}
}
