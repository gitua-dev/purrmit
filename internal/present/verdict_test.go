package present

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// The verdict line of the computer, in the plural forms of Ukrainian. None of them says "safe".
func TestHomeLine(t *testing.T) {
	cases := []struct {
		sum  verdict.Summary
		want string
	}{
		{verdict.Summary{}, "Поганого не знайдено, нового з минулого разу немає."},
		{verdict.Summary{First: true}, "Поганого не знайдено."},
		{verdict.Summary{First: true, OffBad: 1}, "Серед увімкнених поганого не знайдено."},
		{verdict.Summary{Look: 1}, "Поганого не знайдено. Є 1 річ, на яку варто глянути."},
		{verdict.Summary{Look: 4}, "Поганого не знайдено. Є 4 речі, на які варто глянути."},
		{verdict.Summary{Look: 5}, "Поганого не знайдено. Є 5 речей, на які варто глянути."},
		{verdict.Summary{Look: 21}, "Поганого не знайдено. Є 21 річ, на яку варто глянути."},
		{verdict.Summary{Bad: 1}, "Є погане: 1."},
		{verdict.Summary{Bad: 1, Look: 1}, "Є погане: 1. І ще 1 річ, на яку варто глянути."},
		{verdict.Summary{Bad: 2, Look: 3}, "Є погане: 2. І ще 3 речі, на які варто глянути."},
		{verdict.Summary{Kept: 1}, "Лишено попри погане: 1."},
		{verdict.Summary{Kept: 1, Look: 7}, "Лишено попри погане: 1. І ще 7 речей, на які варто глянути."},
		{verdict.Summary{Bad: 1, Kept: 1}, "Є погане: 1. Лишено попри погане: 1."},
		// While lookups run, the verdict text stays provisional.
		{verdict.Summary{Pending: true}, "Триває онлайн-перевірка пакетів. Поки що поганого не знайдено."},
		{verdict.Summary{Look: 3, Pending: true}, "Триває онлайн-перевірка пакетів. Поки що є 3 речі, на які варто глянути."},
		{verdict.Summary{Bad: 1, Pending: true}, "Є погане: 1."},
	}
	for _, c := range cases {
		if got := HomeLine(uk, c.sum); got != c.want {
			t.Errorf("%+v:\n got  %q\n want %q", c.sum, got, c.want)
		}
		for _, loc := range []i18n.Loc{uk, en} {
			if l := strings.ToLower(HomeLine(loc, c.sum)); strings.Contains(l, "безпечн") || strings.Contains(l, "safe") || strings.Contains(l, "{") {
				t.Errorf("%q", l)
			}
		}
	}
	if got := HomeRest(uk, verdict.Summary{Look: 4, Fine: 57}); got != "Решта 57 у порядку." {
		t.Errorf("%q", got)
	}
	if got := HomeRest(uk, verdict.Summary{Look: 4, Fine: 57, Off: 2}); got != "Решта 57 у порядку, вимкнено 2." {
		t.Errorf("rest with something off: %q", got)
	}
	if got := HomeRest(uk, verdict.Summary{Fine: 57}); got != "" {
		t.Errorf("a calm home has no rest line: %q", got)
	}
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	if got := HomeLast(uk, verdict.Summary{LastName: "agent-hub", LastAnswered: now.AddDate(0, 0, -2)}, now); got != "Останнє підтвердження: agent-hub, 4 грудня." {
		t.Errorf("%q", got)
	}
}

// Each verdict has its own symbol, with and without Unicode.
func TestMark(t *testing.T) {
	seen := map[string]bool{}
	for _, v := range []model.Verdict{model.VerdictOK, model.VerdictLook, model.VerdictBad} {
		for _, ascii := range []bool{false, true} {
			m := Mark(v, ascii)
			if m == "" || seen[m] {
				t.Errorf("verdict %v ascii %v: mark %q", v, ascii, m)
			}
			seen[m] = true
			if ascii && strings.IndexFunc(m, func(r rune) bool { return r > 126 }) >= 0 {
				t.Errorf("%q is not ASCII", m)
			}
		}
	}
	if Mark(model.VerdictNone, false) != "" {
		t.Error("nothing judged, nothing marked")
	}
}

// A hook says how many events it has and names them in words; one that fires on every action
// says "every".
func TestHookEvents(t *testing.T) {
	ev := func(name, matcher string) model.HookEvent { return model.HookEvent{Name: name, Matcher: matcher} }
	cases := []struct {
		events []model.HookEvent
		want   string
	}{
		{[]model.HookEvent{ev("SessionStart", "")}, "1 подія: початок сесії"},
		{[]model.HookEvent{ev("Notification", ""), ev("Stop", "")}, "2 події: агент чекає на тебе, агент закінчив"},
		{[]model.HookEvent{ev("PreToolUse", ""), ev("PostToolUse", "*")}, "2 події: перед кожною дією агента, після кожної дії агента"},
		{[]model.HookEvent{ev("PreToolUse", "Bash")}, "1 подія: перед дією агента (Bash)"},
		{[]model.HookEvent{ev("Stop", ""), ev("Stop", "")}, "1 подія: агент закінчив"},
		{[]model.HookEvent{ev("SomethingNobodyKnows", "")}, "1 подія: SomethingNobodyKnows"},
		{[]model.HookEvent{ev("SessionStart", ""), ev("SessionEnd", ""), ev("Stop", ""), ev("Notification", ""), ev("PreCompact", "")},
			"5 подій: початок сесії, кінець сесії та ще 3"},
	}
	for _, c := range cases {
		if got := HookEvents(uk, c.events); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
	if got := HookEvents(en, []model.HookEvent{ev("Stop", ""), ev("SessionStart", "")}); got != "2 events: the agent finished, session start" {
		t.Errorf("%q", got)
	}
}

// A row describes the extension by kind and never shows an access level.
func TestWhat(t *testing.T) {
	e := envtest.Home(t, "empty")
	scripts := model.Access{}
	scripts[model.LineCommands] = model.AccessLine{Level: model.LevelWide, Source: model.SourceFiles, Detail: model.Detail{Kind: model.DetailScripts, Values: []string{"a.sh", "b.py"}}}
	wide := model.Access{}
	for i := range wide {
		wide[i] = model.AccessLine{Level: model.LevelWide, Source: model.SourceConfig}
	}
	plugin := model.Extension{ID: "p", Kind: model.KindPlugin, Name: "p"}
	app := &clients.AppResult{Extensions: []model.Extension{plugin, {Kind: model.KindSkill, Parent: "p"}, {Kind: model.KindHook, Parent: "p"}}}
	cases := []struct {
		ext  model.Extension
		want string
	}{
		{model.Extension{Kind: model.KindSkill}, "лише текст"},
		{model.Extension{Kind: model.KindSkill, Access: scripts}, "текст і 2 скрипти"},
		{model.Extension{Kind: model.KindLocalServer, Access: wide, Launch: &model.Launch{Command: "node", Args: []string{"srv.js"}}}, "запускає node srv.js"},
		{model.Extension{Kind: model.KindRemoteServer, Remote: &model.Remote{URL: "https://user:FIXTURE-SECRET@mcp.example.com/x"}}, "mcp.example.com"},
		{model.Extension{Kind: model.KindHook, Events: []model.HookEvent{{Name: "Stop"}}}, "1 подія: агент закінчив"},
		{plugin, "1 скіл, 1 хук"},
		{model.Extension{Kind: model.KindAllowRule, Name: "flow-mcp"}, "усі дії сервера flow-mcp дозволені без запитань"},
		{model.Extension{Kind: model.KindSetting}, "налаштування застосунку"},
	}
	for _, c := range cases {
		got := What(uk, e, app, &c.ext)
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.ext.Kind.Code(), got, c.want)
		}
		envtest.AssertNoSecrets(t, "row", got)
		for _, loc := range []i18n.Loc{uk, en} {
			row := What(loc, e, app, &c.ext)
			for _, level := range []string{"невідомо", "широко", "обмежено", "unknown", "wide", "limited"} {
				if strings.Contains(row, level) {
					t.Errorf("a row names a level: %q", row)
				}
			}
		}
	}
}

// A row that is not fine says why instead of what it is; the end of the row says what else
// applies, each part only when it does.
func TestRowTextAndTail(t *testing.T) {
	e := envtest.Home(t, "empty")
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	e.Now = func() time.Time { return now }
	finding := model.Finding{ID: checks.RunsOnEveryAction, Outcome: model.OutcomeWorthALook}
	hook := model.Extension{Kind: model.KindHook, Name: "tool", State: model.StateEnabled, Events: []model.HookEvent{{Name: "PreToolUse"}},
		AlsoIn: []model.ClientID{"codex"}}
	hook.Judgement = model.Judgement{Verdict: model.VerdictLook, Reasons: []model.Reason{{ID: finding.ID, Verdict: model.VerdictLook, Finding: &finding}}}
	app := &clients.AppResult{Spec: clients.Spec{Name: "Claude Code"}}
	if got := RowText(uk, e, app, &hook); got != "запускається на кожну дію агента" {
		t.Errorf("open reason: %q", got)
	}
	if got := RowTail(uk, e, &hook); got != "також у: Codex" {
		t.Errorf("tail: %q", got)
	}
	hook.Judgement = model.Judgement{Verdict: model.VerdictOK, Answered: now.AddDate(0, 0, -2)}
	if got := RowText(uk, e, app, &hook); got != "1 подія: перед кожною дією агента" {
		t.Errorf("answered: %q", got)
	}
	if got := RowTail(uk, e, &hook); got != "також у: Codex · підтверджено 4 грудня" {
		t.Errorf("tail of an answered row: %q", got)
	}
	hook.State, hook.AlsoIn = model.StateDisabled, nil
	hook.Judgement = model.Judgement{Verdict: model.VerdictOK, Off: true}
	if got := RowTail(uk, e, &hook); got != "вимкнено" {
		t.Errorf("tail of a row that is off: %q", got)
	}
	hook.State = model.StateEnabled
	hook.Judgement = model.Judgement{Verdict: model.VerdictBad, Kept: true}
	if got := RowTail(uk, e, &hook); got != "погане, лишено" {
		t.Errorf("tail of a kept bad row: %q", got)
	}
}

// The plugin row lists up to two projects that override its state and counts the rest.
// It omits projects whose settings agree with that state.
func TestRowTailProjectsAgainst(t *testing.T) {
	e := envtest.Home(t, "empty")
	at := func(rel string) string { return filepath.Join(e.Home, rel) }
	plugin := model.Extension{Kind: model.KindPlugin, Name: "p", State: model.StateDisabled, ProjectSwitches: []model.ProjectSwitch{
		{Project: at("a"), On: true}, {Project: at("b"), On: false}, {Project: at("c"), On: true}, {Project: at("d"), On: true},
	}}
	if got := RowTail(uk, e, &plugin); got != "вимкнено · увімкнений у: ~/a, ~/c і ще 1" {
		t.Errorf("off, on in three projects: %q", got)
	}
	plugin.State = model.StateEnabled
	if got := RowTail(uk, e, &plugin); got != "вимкнений у: ~/b" {
		t.Errorf("on, off in one project: %q", got)
	}
	plugin.ProjectSwitches = plugin.ProjectSwitches[:1]
	if got := RowTail(uk, e, &plugin); got != "" {
		t.Errorf("on, a project that agrees: %q", got)
	}
}

// The two reasons that are not findings, and the reason of a finding.
func TestReason(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	got := Reason(uk, model.Reason{ID: model.ReasonNew, Since: now.AddDate(0, 0, -1)}, "VS Code", now)
	if got.Short != "з'явився вчора, ставив не purrmit" || len(got.Lines) != 1 {
		t.Errorf("new: %+v", got)
	}
	got = Reason(uk, model.Reason{ID: model.ReasonChanged, Changed: []string{verdict.FieldCommand, verdict.FieldEvents}}, "VS Code", now)
	if got.Short != "інша команда запуску, інші події" || got.Lines[0] != "Змінилось: команда запуску, події." {
		t.Errorf("changed: %+v", got)
	}
	for _, f := range verdict.Fields {
		if i18n.ChangedFields[f] == nil {
			t.Errorf("the field %q has no word", f)
		}
	}
	f := model.Finding{ID: checks.AllowWithoutServer, Outcome: model.OutcomeWorthALook, Params: map[string]string{checks.ParamServer: "flow-mcp"}}
	got = Reason(uk, model.Reason{ID: f.ID, Finding: &f}, "Claude Code", now)
	if got.Short != "сервера вже немає, а дозвіл без запитань лишився" || got.Lines[0] != "flow-mcp ніде не налаштований, а його дії досі дозволені без запитань." {
		t.Errorf("finding: %+v", got)
	}
	if Next(uk, model.VerdictOK, NextHere) != "" || Next(uk, model.VerdictLook, NextHere) == "" || Next(uk, model.VerdictBad, NextHere) == "" || Next(uk, model.VerdictLook, NextNone) != "" {
		t.Error("a next step for what is not fine, none for what is")
	}
	if here, there := Next(uk, model.VerdictLook, NextHere), Next(uk, model.VerdictLook, NextInApp); !strings.HasSuffix(here, " Якщо ні, вимкни.") || !strings.HasSuffix(there, " Якщо ні, вимкни це в самому застосунку.") {
		t.Errorf("where to turn it off: %q, %q", here, there)
	}
}

// The verdict next to an app: counted, worst first; an app with nothing in it has none.
func TestAppVerdict(t *testing.T) {
	ext := func(v model.Verdict, kept bool) model.Extension {
		return model.Extension{ID: string(rune('a'+int(v))) + map[bool]string{true: "k", false: ""}[kept], Judgement: model.Judgement{Verdict: v, Kept: kept}}
	}
	cases := []struct {
		app  clients.AppResult
		want string
		ok   bool
	}{
		{clients.AppResult{}, "", false},
		{clients.AppResult{Extensions: []model.Extension{ext(model.VerdictOK, false)}}, "у порядку", true},
		{clients.AppResult{Extensions: []model.Extension{ext(model.VerdictOK, false), ext(model.VerdictLook, false)}}, "варто глянути: 1", true},
		{clients.AppResult{Extensions: []model.Extension{ext(model.VerdictLook, false), ext(model.VerdictBad, false)}}, "погане: 1", true},
		{clients.AppResult{Extensions: []model.Extension{ext(model.VerdictBad, true)}}, "погане, лишено: 1", true},
		{clients.AppResult{Problems: []clients.Problem{{File: "x"}}}, "варто глянути: 1", true},
	}
	for i, c := range cases {
		got, _, ok := AppVerdict(uk, &c.app)
		if got != c.want || ok != c.ok {
			t.Errorf("case %d: got %q %v, want %q %v", i, got, ok, c.want, c.ok)
		}
	}
}
