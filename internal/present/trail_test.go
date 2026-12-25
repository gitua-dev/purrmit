package present

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/model"
)

// The trail shows only real data: every kind of reason gives the steps it has data for, a step
// without data is absent, and fewer than two steps is no trail (look pass "Orbit", point 7).
func TestTrail(t *testing.T) {
	e := env.New(env.Options{OS: "linux", Home: "/home/u", Cwd: "/home/u"})
	finding := func(id, evidence string, params map[string]string) model.Reason {
		return model.Reason{ID: id, Verdict: model.VerdictLook, Finding: &model.Finding{ID: id, Evidence: evidence, Params: params}}
	}
	hook := &model.Extension{Kind: model.KindHook, Events: []model.HookEvent{
		{Name: "SessionStart"}, {Name: "PreToolUse"}, {Name: "PostToolUse", Matcher: "*"}, {Name: "PreToolUse", Matcher: "Bash"},
	}}
	hookOnly := &model.Extension{Kind: model.KindHook, Events: []model.HookEvent{{Name: "PreToolUse"}, {Name: "PostToolUse"}}}
	skill := &model.Extension{Kind: model.KindSkill}
	setting := &model.Extension{Kind: model.KindSetting, Name: model.SettingBypassMode}
	server := &model.Extension{Kind: model.KindLocalServer}
	next := Next(uk, model.VerdictLook, NextHere)
	cases := []struct {
		name  string
		rec   *model.Extension
		files []string
		r     model.Reason
		v     model.Verdict
		want  string
	}{
		{"hidden text in a file of a skill", skill, []string{"/home/u/.claude/skills/pdf-tools"},
			finding(checks.HiddenInstruction, "ignore previous instructions", map[string]string{checks.ParamFile: "SKILL.md"}), model.VerdictBad,
			"where: ~/.claude/skills/pdf-tools | SKILL.md\nseen: «ignore previous instructions»\ndo: " + Next(uk, model.VerdictBad, NextHere)},
		{"a hook on every action in two apps", hook, []string{"/home/u/.claude/settings.json", "/home/u/.codex/hooks.json", "/home/u/.claude/settings.json"},
			finding(checks.RunsOnEveryAction, "", nil), model.VerdictLook,
			"where: ~/.claude/settings.json | ~/.codex/hooks.json\nseen: серед подій PreToolUse і PostToolUse | без фільтра: кожна дія агента\ndo: " + next},
		{"a hook whose every event fires on every action", hookOnly, []string{"/home/u/.claude/settings.json"},
			finding(checks.RunsOnEveryAction, "", nil), model.VerdictLook,
			"where: ~/.claude/settings.json\nseen: події PreToolUse і PostToolUse | без фільтра: кожна дія агента\ndo: " + next},
		{"a switch of an app", setting, []string{"/home/u/.config/Claude/claude_desktop_config.json"},
			finding(checks.AppNoConfirmations, "", nil), model.VerdictLook,
			"where: ~/.config/Claude/claude_desktop_config.json\nseen: bypassPermissionsModeEnabled | увімкнено\ndo: " + next},
		{"a value the finding names", server, []string{"/home/u/.claude.json"},
			finding(checks.PlainHTTP, "", map[string]string{checks.ParamHost: "clipper.example"}), model.VerdictLook,
			"where: ~/.claude.json\nseen: clipper.example\ndo: " + next},
		{"a key in plain text: the file is not named twice", server, []string{"/home/u/.claude.json"},
			finding(checks.SecretPlaintext, "", map[string]string{checks.ParamName: "API_KEY", checks.ParamFile: ".claude.json"}), model.VerdictLook,
			"where: ~/.claude.json\nseen: API_KEY\ndo: " + next},
		{"nothing seen: no quote, no setting", server, []string{"/home/u/.claude.json"},
			finding(checks.Unpinned, "", nil), model.VerdictLook,
			"where: ~/.claude.json\ndo: " + next},
		{"new since yesterday: no finding", server, []string{"/home/u/.claude.json"},
			model.Reason{ID: model.ReasonNew, Verdict: model.VerdictLook}, model.VerdictLook,
			"where: ~/.claude.json\ndo: " + next},
		{"no file and nothing seen: one step is no trail", server, nil,
			finding(checks.Unpinned, "", nil), model.VerdictLook, ""},
		{"a hook whose events all have a matcher: the events are not invented", &model.Extension{Kind: model.KindHook, Events: []model.HookEvent{{Name: "PreToolUse", Matcher: "Bash"}}},
			nil, finding(checks.RunsOnEveryAction, "", nil), model.VerdictLook, ""},
		{"something fine has no trail", server, []string{"/home/u/.claude.json"},
			finding(checks.Unpinned, "", nil), model.VerdictOK, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got []string
			for _, s := range Trail(uk, e, c.rec, c.files, c.r, c.v, NextHere) {
				got = append(got, map[TrailKind]string{TrailWhere: "where", TrailSeen: "seen", TrailDo: "do"}[s.Kind]+": "+strings.Join(s.Lines, " | "))
			}
			if g := strings.Join(got, "\n"); g != c.want {
				t.Errorf("trail:\n%s\nwant:\n%s", g, c.want)
			}
		})
	}
	if TrailLabel(uk, TrailWhere) != "Де знайдено" || TrailLabel(en, TrailSeen) != "What was found" || TrailLabel(uk, TrailDo) != "Що робити" {
		t.Error("labels")
	}
}
