package present

import (
	"testing"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
)

// An unreadable plugin file is attributed to the plugin that owns it. The wording
// must never identify the file as the app's own settings.
func TestProblemLineNamesThePlugin(t *testing.T) {
	uk := i18n.Loc{Lang: i18n.UK}
	for _, tc := range []struct {
		p           clients.Problem
		line, short string
	}{
		{clients.Problem{File: "a", Line: 3}, "Claude Code не може прочитати свої налаштування: помилка в рядку 3.", "налаштування не читаються"},
		{clients.Problem{File: "a"}, "Не вдалося прочитати налаштування Claude Code.", "налаштування не читаються"},
		{clients.Problem{File: "a", Line: 2, Plugin: "demo"}, "Claude Code: у файлі плагіна demo помилка в рядку 2.", "не вдалося прочитати файл плагіна demo"},
		{clients.Problem{File: "a", Plugin: "demo"}, "Claude Code: не вдалося прочитати файл плагіна demo.", "не вдалося прочитати файл плагіна demo"},
		{clients.Problem{File: "a", SkillsCut: 2000}, "Claude Code: у папці скілів понад 2000 скілів, я прочитав лише перші 2000. Решту не перевірено.", "скіли прочитано не всі"},
	} {
		if got := ProblemLine(uk, "Claude Code", tc.p); got != tc.line {
			t.Errorf("ProblemLine(%+v) = %q, want %q", tc.p, got, tc.line)
		}
		if got := ProblemShort(uk, tc.p); got != tc.short {
			t.Errorf("ProblemShort(%+v) = %q, want %q", tc.p, got, tc.short)
		}
	}
}

func TestNameShowsTheSkillsOwnName(t *testing.T) {
	ext := &model.Extension{Kind: model.KindSkill, Name: "summarize-changes", Title: "summarize"}
	if got, want := Name(i18n.Loc{Lang: i18n.UK}, ext), "summarize (папка summarize-changes)"; got != want {
		t.Errorf("Name = %q, want %q", got, want)
	}
	ext.Title = ""
	if got := Name(i18n.Loc{Lang: i18n.UK}, ext); got != "summarize-changes" {
		t.Errorf("Name without a title = %q", got)
	}
}

// Only a terminal-first app found by settings with no program on PATH gets the missing-program line.
func TestAppNoProgram(t *testing.T) {
	uk := i18n.Loc{Lang: i18n.UK}
	spec := clients.Spec{Name: "OpenCode", Programs: []string{"opencode"}, SayNoProgram: true}
	app := &clients.AppResult{Spec: spec, Present: true}
	if got, want := AppNoProgram(uk, app), "Знайдено налаштування. Команди opencode немає в PATH."; got != want {
		t.Errorf("settings only: %q, want %q", got, want)
	}
	app.OnPath = []string{"opencode"}
	if got := AppNoProgram(uk, app); got != "" {
		t.Errorf("on PATH: %q", got)
	}
	app.OnPath, app.Spec.SayNoProgram = nil, false
	if got := AppNoProgram(uk, app); got != "" {
		t.Errorf("app not marked: %q", got)
	}
}
