package present

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
)

// The exact text that names changed files in both languages.
func TestChangedFilesTexts(t *testing.T) {
	uk, en := i18n.Loc{Lang: i18n.UK}, i18n.Loc{Lang: i18n.EN}
	files := func(changed, added []string, removed int, fields ...string) model.Reason {
		if len(fields) == 0 {
			fields = []string{"files"}
		}
		return model.Reason{ID: model.ReasonChanged, Changed: fields, Files: &model.FileChange{Changed: changed, Added: added, Removed: removed}}
	}
	many := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = fmt.Sprintf("f%d.md", i+1)
		}
		return out
	}
	cases := []struct {
		name  string
		loc   i18n.Loc
		r     model.Reason
		short string
		lines string
	}{
		{"mock-up", uk, files([]string{"SKILL.md"}, []string{"scripts/pack.py"}, 0),
			"змінились файли: SKILL.md, scripts/pack.py",
			"Зміни у файлах: змінено SKILL.md, додано scripts/pack.py."},
		{"one file", uk, files([]string{"SKILL.md"}, nil, 0),
			"змінився файл: SKILL.md", "Зміни у файлах: змінено SKILL.md."},
		{"with removed", uk, files([]string{"SKILL.md"}, []string{"scripts/pack.py"}, 1),
			"змінились файли: SKILL.md, scripts/pack.py",
			"Зміни у файлах: змінено SKILL.md, додано scripts/pack.py, прибрано 1 файл."},
		{"five, short cut at three", uk, files(many(5), nil, 0),
			"змінились файли: f1.md, f2.md, f3.md і ще 2",
			"Зміни у файлах: змінено f1.md, f2.md, f3.md, f4.md, f5.md."},
		{"seven, line cut at five", uk, files(many(7), nil, 0),
			"змінились файли: f1.md, f2.md, f3.md і ще 4",
			"Зміни у файлах: змінено f1.md, f2.md, f3.md, f4.md, f5.md і ще 2."},
		{"removed 1", uk, files(nil, nil, 1), "прибрано 1 файл", "Зміни у файлах: прибрано 1 файл."},
		{"removed 2", uk, files(nil, nil, 2), "прибрано 2 файли", "Зміни у файлах: прибрано 2 файли."},
		{"removed 5", uk, files(nil, nil, 5), "прибрано 5 файлів", "Зміни у файлах: прибрано 5 файлів."},
		{"removed 21", uk, files(nil, nil, 21), "прибрано 21 файл", "Зміни у файлах: прибрано 21 файл."},
		{"with another field", uk, files([]string{"SKILL.md"}, nil, 0, "command", "files"),
			"змінилось: команда запуску, файли",
			"Зміни в розширенні: команда запуску.\nУ файлах: змінено SKILL.md."},
		{"old memory", uk, model.Reason{ID: model.ReasonChanged, Changed: []string{"files"}},
			"змінилось: файли", "Зміни в розширенні: файли."},
		{"en mock-up", en, files([]string{"SKILL.md"}, []string{"scripts/pack.py"}, 1),
			"files changed: SKILL.md, scripts/pack.py",
			"File changes: changed SKILL.md, added scripts/pack.py, removed 1 file."},
		{"en one", en, files(nil, []string{"a.md"}, 0), "file changed: a.md", "File changes: added a.md."},
		{"en cut", en, files(many(4), nil, 0), "files changed: f1.md, f2.md, f3.md and 1 more",
			"File changes: changed f1.md, f2.md, f3.md, f4.md."},
		{"en removed", en, files(nil, nil, 2), "2 files removed", "File changes: removed 2 files."},
	}
	for _, c := range cases {
		got := Reason(c.loc, c.r, "Claude Code", time.Time{})
		if got.Short != c.short {
			t.Errorf("%s: short %q, want %q", c.name, got.Short, c.short)
		}
		if l := strings.Join(got.Lines, "\n"); l != c.lines {
			t.Errorf("%s: lines %q, want %q", c.name, l, c.lines)
		}
	}
}
