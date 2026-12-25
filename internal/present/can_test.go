package present

import (
	"strings"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
)

func canTexts(lines []CanLine) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = l.Text
		if l.Quiet {
			out[i] = "(quiet) " + l.Text
		}
	}
	return out
}

// The "Що може" section describes what is known, the fixed line of the kind, and one
// sentence for what is not known, never the word "невідомо".
func TestCan(t *testing.T) {
	hook := model.Extension{Kind: model.KindHook, Access: label(u, w, u, u, n)}
	hook.Access[model.LineCommands].Source = model.SourceFiles
	server := model.Extension{Kind: model.KindLocalServer, Access: label(n, n, l, w, l)}
	server.Access[model.LineInternet].Detail = model.Detail{Kind: model.DetailHost, Values: []string{"github.com"}}
	server.Access[model.LineAccounts].Detail = model.Detail{Kind: model.DetailAccounts, Values: []string{"GitHub"}}
	server.Access[model.LineSecrets].Detail = model.Detail{Kind: model.DetailKeys, Values: []string{"GITHUB_TOKEN"}}
	remote := model.Extension{Kind: model.KindRemoteServer, Access: label(n, n, l, u, n)}
	skill := model.Extension{Kind: model.KindSkill, Access: label(l, w, n, n, n)}
	skill.Access[model.LineCommands].Detail = model.Detail{Kind: model.DetailScripts, Values: []string{"fill.py", "merge.py"}}
	tests := []struct {
		name string
		ext  model.Extension
		want []string
	}{
		{"command hook", hook, []string{
			"Це програма: технічно вона може все, що можеш ти.",
			"Без запуску програми не визначити, що вона робить із файлами, інтернетом і акаунтами під час роботи.",
		}},
		{"known server", server, []string{
			"Ходить в інтернет лише на github.com.",
			"Діє від твого імені: твій акаунт GitHub.",
			"Отримує 1 ключ: GITHUB_TOKEN.",
			"Твоїх файлів не читає і команд не запускає.",
			"(quiet) Це програма: технічно вона може все, що можеш ти. Тут лише те, про що відомо.",
		}},
		// A limited line without a detail has no level word in its sentence; the line nobody
		// knows gets the one sentence of the kind.
		{"remote server", remote, []string{
			"Ходить в інтернет лише на деякі адреси.",
			"Сам файлів на комп'ютері не відкриває, але отримує все, що передасть йому агент.",
			"Що сервіс робить із акаунтами, невідомо: видно лише його адресу.",
		}},
		{"skill", skill, []string{
			"Це скіл: текстова інструкція для агента і 2 скрипти (fill.py, merge.py), які агент може запустити.",
			"Посилань в інтернет не знайшов, але скрипт може виходити в мережу й без них.",
			"(quiet) Чи чесний сам текст, я не оцінюю: агент робить те, що в ньому написано.",
		}},
		{"allow rule", model.Extension{Kind: model.KindAllowRule}, []string{
			"Сам дозвіл нічого не запускає: він лише дає серверу з такою назвою діяти без запитань.",
		}},
		{"switch of an app", model.Extension{Kind: model.KindSetting}, nil},
	}
	for _, tt := range tests {
		got := canTexts(Can(uk, &tt.ext))
		if strings.Join(got, "\n") != strings.Join(tt.want, "\n") {
			t.Errorf("%s:\n%s\nwant\n%s", tt.name, strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
		}
		for _, s := range got {
			// The service sentence describes missing information, not an access level.
			s = strings.ReplaceAll(s, ", невідомо: видно лише його адресу.", "")
			for _, word := range []string{"невідомо", "безпечн"} {
				if strings.Contains(s, word) {
					t.Errorf("%s: %q says %q", tt.name, s, word)
				}
			}
		}
	}
	if got := canTexts(Can(en, &hook)); got[1] != "Without running the program, there is no way to tell what it does with files, the internet and accounts." {
		t.Errorf("en: %q", got)
	}
}

func TestKnownLinesAndJoin(t *testing.T) {
	ext := model.Extension{Access: label(u, w, n, u, l)}
	got := KnownLines(&ext)
	if len(got) != 3 || got[0] != model.LineCommands || got[1] != model.LineInternet || got[2] != model.LineSecrets {
		t.Errorf("known lines %v", got)
	}
	for _, tt := range []struct {
		words []string
		want  string
	}{
		{nil, ""}, {[]string{"a"}, "a"}, {[]string{"a", "b"}, "a і b"}, {[]string{"a", "b", "c"}, "a, b і c"},
	} {
		if got := JoinAnd(uk, tt.words); got != tt.want {
			t.Errorf("%v: %q", tt.words, got)
		}
	}
}

func TestGroups(t *testing.T) {
	for k, want := range map[model.Kind]Group{
		model.KindSkill: GroupSkills, model.KindHook: GroupHooks, model.KindLocalServer: GroupServers,
		model.KindRemoteServer: GroupServers, model.KindDesktopExtension: GroupServers, model.KindPlugin: GroupPlugins,
		model.KindAllowRule: GroupAllowRules, model.KindSetting: GroupSettings,
	} {
		if got := GroupOf(k); got != want {
			t.Errorf("%v: group %v, want %v", k, got, want)
		}
	}
	always := 0
	for _, g := range Groups {
		if GroupTitle(uk, g, 2) == "" || GroupTitle(en, g, 2) == "" || GroupSentence(uk, g, "Codex") == "" {
			t.Errorf("group %v has no words", g)
		}
		if g.Always() {
			always++
		}
	}
	if always != 3 {
		t.Errorf("%d groups shown when empty, want skills, hooks and servers", always)
	}
	if got := GroupTitle(uk, GroupSkills, 12) + "  " + GroupSentence(uk, GroupSkills, ""); got != "Скіли · 12  інструкції для агента: що робити і як" {
		t.Errorf("skills group title and description: %q", got)
	}
	if got := GroupSentence(uk, GroupHooks, "Claude Code"); got != "команди, які Claude Code сам запускає на певні події" {
		t.Errorf("hooks group description: %q", got)
	}
}

// The verdict block of a card never says "safe": nothing bad was found, and what the reference
// knows.
func TestFineWhyAndAnswers(t *testing.T) {
	pinned := model.Extension{Kind: model.KindLocalServer, Launch: &model.Launch{Command: "npx", Args: []string{"-y", "@upstash/context7-mcp@1.0.14"}}}
	if got := FineWhy(uk, &clients.AppResult{}, &pinned); !strings.HasPrefix(got, "Поганого не знайшов. Є в довіднику purrmit як «") || !strings.HasSuffix(got, ", версія зафіксована.") {
		t.Errorf("known and pinned: %q", got)
	}
	loose := model.Extension{Kind: model.KindLocalServer, Launch: &model.Launch{Command: "npx", Args: []string{"-y", "@upstash/context7-mcp"}}}
	if got := FineWhy(uk, &clients.AppResult{}, &loose); strings.Contains(got, "версія") || !strings.Contains(got, "в довіднику purrmit") {
		t.Errorf("known, not pinned: %q", got)
	}
	if got := FineWhy(uk, &clients.AppResult{}, &model.Extension{Kind: model.KindHook}); got != "Поганого не знайшов." {
		t.Errorf("unknown: %q", got)
	}
	const looked = "Небезпечних команд і прихованого тексту не знайшов."
	plugin := model.Extension{ID: "p", Kind: model.KindPlugin}
	app := clients.AppResult{Extensions: []model.Extension{plugin, {ID: "p/s", Parent: "p", Kind: model.KindSkill}}}
	if got := FineWhy(uk, &app, &app.Extensions[1]); got != looked {
		t.Errorf("a skill: %q", got)
	}
	if got := FineWhy(uk, &app, &plugin); got != looked {
		t.Errorf("a plugin with a skill: %q", got)
	}
	app.Extensions[1].Kind = model.KindHook
	if got := FineWhy(uk, &app, &plugin); got != "Поганого не знайшов." {
		t.Errorf("a plugin with a hook only: %q", got)
	}
	if got := FineWhy(en, &clients.AppResult{}, &model.Extension{}); got != "I found nothing bad." {
		t.Errorf("en: %q", got)
	}
	now := time.Date(2026, 12, 4, 14, 0, 0, 0, time.UTC)
	if got := Confirmed(uk, now.Add(-24*time.Hour), now); got != "Підтверджено вчора." {
		t.Errorf("confirmed: %q", got)
	}
	if got := KeptLine(uk, now, now); got != "Лишено попри погане, сьогодні." {
		t.Errorf("kept: %q", got)
	}
	for v, want := range map[model.Verdict]string{model.VerdictBad: "Погане", model.VerdictLook: "Варто глянути", model.VerdictOK: "У порядку", model.VerdictNone: "У порядку"} {
		if got := CardVerdict(uk, v); got != want {
			t.Errorf("%v: %q", v, got)
		}
	}
}

func TestHookEventsLine(t *testing.T) {
	names := []string{"SessionStart", "SessionEnd", "PreToolUse", "PostToolUse", "PermissionRequest", "UserPromptSubmit", "Notification", "Stop"}
	var events []model.HookEvent
	for _, n := range names {
		events = append(events, model.HookEvent{Name: n})
	}
	short, many := HookEventsLine(uk, events, false)
	if !many || short != "Спрацьовує на 8 подій: початок сесії, кінець сесії, перед кожною дією агента, після кожної дії агента, запит дозволу, твоє повідомлення та ще 2." {
		t.Errorf("short: %q %v", short, many)
	}
	all, _ := HookEventsLine(uk, events, true)
	if strings.Contains(all, "та ще") || !strings.HasSuffix(all, "агент чекає на тебе, агент закінчив.") {
		t.Errorf("all: %q", all)
	}
	one, many := HookEventsLine(uk, events[:1], false)
	if many || one != "Спрацьовує на 1 подію: початок сесії." {
		t.Errorf("one: %q %v", one, many)
	}
	if got, _ := HookEventsLine(uk, nil, false); got != "" {
		t.Errorf("no events: %q", got)
	}
}

func TestSetting(t *testing.T) {
	sw := model.Extension{Kind: model.KindSetting, Findings: []model.Finding{{ID: checks.AppNoConfirmations, Outcome: model.OutcomeWorthALook}}}
	got, ok := Setting(uk, &sw, "Claude Desktop")
	if !ok || len(got.Means) != 2 || !strings.HasPrefix(got.HowOff, "У самому Claude Desktop: Settings") || !strings.HasPrefix(got.HowOffNote, "Застосунок не документує") {
		t.Errorf("Claude Desktop setting card: %+v", got)
	}
	if _, ok := Setting(uk, &model.Extension{Kind: model.KindSetting}, "Codex"); ok {
		t.Error("a switch nobody described has no text")
	}
}

// A detail that says how a thing runs (through a shell, inside the app) is not what it reaches:
// a sentence never takes it as its object ("Отримує запускається через термінал."); the table
// keeps it.
func TestCanMannerDetails(t *testing.T) {
	for _, kind := range []model.DetailKind{model.DetailShell, model.DetailInProcess} {
		ext := model.Extension{Kind: model.KindHook, Access: label(w, w, w, u, w)}
		for _, line := range []model.Line{model.LineFiles, model.LineCommands, model.LineInternet, model.LineSecrets} {
			ext.Access[line].Detail = model.Detail{Kind: kind}
		}
		for _, loc := range []i18n.Loc{uk, en} {
			detail := Detail(loc, model.Detail{Kind: kind})
			for _, s := range canTexts(Can(loc, &ext)) {
				if strings.Contains(s, detail) {
					t.Errorf("%v: %q holds the manner %q", kind, s, detail)
				}
			}
		}
	}
}
