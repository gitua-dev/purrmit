package verdict

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/model"
)

func disabled(ext model.Extension) model.Extension {
	ext.State = model.StateDisabled
	return ext
}

func grouped(ext model.Extension, group string) model.Extension {
	ext.Group = group
	return ext
}

// pluginOf is a plugin with parts, its state and theirs as discovery gives them: a plugin that is
// off has every part off.
func pluginOf(state model.State, parts ...model.Extension) []model.Extension {
	p := model.Extension{Client: "claude-code", Kind: model.KindPlugin, Name: "kit", State: state, Scope: model.ScopeUser, File: "/kit"}
	p.ID = model.MakeID(p.Client, p.Scope, p.File, p.Name)
	out := []model.Extension{p}
	for _, part := range parts {
		part.Parent = p.ID
		if state == model.StateDisabled {
			part.State = state
		}
		out = append(out, part)
	}
	return out
}

func judged(t *testing.T, exts ...model.Extension) []clients.AppResult {
	t.Helper()
	apps := world(exts...)
	Open(testEnv(t)).Judge(apps)
	return apps
}

// Something bad that is off is counted once per thing, and only when nothing else says it: a
// thing that is on and bad in another app is among the bad ones.
func TestOffBadCountsThings(t *testing.T) {
	evil := func(client model.ClientID, name string) model.Extension {
		return server(client, name, bad("launch-suspicious-path"))
	}
	for _, tc := range []struct {
		name string
		exts []model.Extension
		want int
	}{
		{"nothing is off", []model.Extension{evil("codex", "a")}, 0},
		{"off and fine", []model.Extension{disabled(server("codex", "a"))}, 0},
		{"off and worth a look", []model.Extension{disabled(server("codex", "a", look("auto-approve")))}, 0},
		{"off and bad", []model.Extension{disabled(evil("codex", "a")), disabled(evil("codex", "b"))}, 2},
		{"the same thing off in two apps", []model.Extension{
			grouped(disabled(evil("claude-code", "a")), "g"), grouped(disabled(evil("codex", "a")), "g")}, 1},
		{"off in one app, on in another", []model.Extension{
			grouped(disabled(evil("claude-code", "a")), "g"), grouped(evil("codex", "a"), "g")}, 0},
		{"a plugin off with two bad parts", pluginOf(model.StateDisabled, evil("claude-code", "a"), evil("claude-code", "b")), 1},
		{"a bad part off in a plugin that is on", pluginOf(model.StateEnabled, disabled(evil("claude-code", "a")), server("claude-code", "b")), 1},
		{"a bad part on in a plugin that is on", pluginOf(model.StateEnabled, evil("claude-code", "a")), 0},
	} {
		if got := OffBad(judged(t, tc.exts...)); got != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, got, tc.want)
		}
	}
}

// Every thing without an open question is fine or off, never both: what is off is not counted as
// fine, and what is bad in it leads the list of the turned off.
func TestOffIsNotFine(t *testing.T) {
	evil := func(name string) model.Extension { return server("claude-code", name, bad("launch-suspicious-path")) }
	exts := append([]model.Extension{
		server("claude-code", "on"), disabled(server("claude-code", "off")), disabled(evil("off-bad")),
		grouped(disabled(server("claude-code", "half")), "g"), grouped(server("codex", "half"), "g"),
	}, pluginOf(model.StateEnabled, disabled(evil("part")), server("claude-code", "other"))...)
	apps := judged(t, exts...)
	names := func(list []Thing) string {
		var out []string
		for _, th := range list {
			out = append(out, apps[th.Refs[0].App].Extensions[th.Refs[0].Ext].Name)
		}
		return strings.Join(out, " ")
	}
	if got := names(FineThings(apps)); got != "on half kit" {
		t.Errorf("fine: %s", got)
	}
	if got := names(OffThings(apps)); got != "off-bad part off" {
		t.Errorf("off: %s", got)
	}
	if s := Machine(apps); s.Verdict != model.VerdictOK || s.Fine != 3 || s.Off != 3 || s.OffBad != 2 {
		t.Errorf("the computer: %+v", s)
	}
	if s := App(&apps[0]); s.Fine != 2 || s.OffBad != 2 {
		t.Errorf("the app: %+v", s)
	}
}

// Behind a plugin that is off stand the reasons of its parts, worst first; its own judgement, the
// one JSON prints, stays without them.
func TestBehindAPluginThatIsOff(t *testing.T) {
	apps := judged(t, pluginOf(model.StateDisabled,
		server("claude-code", "a", look("auto-approve")), server("claude-code", "b", bad("hidden-tags")))...)
	plugin := &apps[0].Extensions[0]
	reasons, _ := Behind(&apps[0], plugin)
	if len(reasons) != 2 || reasons[0].ID != "hidden-tags" || reasons[1].ID != "auto-approve" {
		t.Errorf("reasons %+v", reasons)
	}
	if j := plugin.Judgement; !j.Off || j.Verdict != model.VerdictOK || len(j.Reasons) != 0 {
		t.Errorf("the judgement changed: %+v", j)
	}
	on := judged(t, pluginOf(model.StateEnabled, server("claude-code", "b", bad("hidden-tags")))...)
	if reasons, _ := Behind(&on[0], &on[0].Extensions[0]); len(reasons) != 1 {
		t.Errorf("a plugin that is on has its parts' reasons already: %+v", reasons)
	}
}

// The record that speaks for a thing several apps load.
func TestShown(t *testing.T) {
	here := grouped(server("claude-code", "a"), "g")
	there := grouped(server("codex", "a", look("auto-approve")), "g")
	for _, tc := range []struct {
		name    string
		a, b    model.Extension
		own, at int
	}{
		{"the worse one", here, there, 0, 1},
		{"own among equals", here, grouped(server("codex", "a"), "g"), 1, 1},
		{"the one that is on", disabled(here), grouped(server("codex", "a"), "g"), 0, 1},
		{"one that is off never wins", here, disabled(there), 0, 0},
		{"own when all are off", disabled(here), disabled(there), 0, 0},
	} {
		apps := judged(t, tc.a, tc.b)
		if got := Shown(apps, []Ref{{0, 0}, {1, 0}}, Ref{tc.own, 0}); got != (Ref{tc.at, 0}) {
			t.Errorf("%s: %+v, want the record of app %d", tc.name, got, tc.at)
		}
	}
}

// An app, and the computer, know when something that lists extensions was not read to the end.
func TestSummaryKnowsTheListIsPart(t *testing.T) {
	for _, p := range []clients.Problem{{File: "/a", Line: 3}, {File: "/a"}, {File: "/a", Plugin: "kit"}, {File: "/a", SkillsCut: 9}, {File: "/a", HooksCut: 9}} {
		apps := world(server("codex", "a"))
		apps[0].Problems = []clients.Problem{p}
		Open(testEnv(t)).Judge(apps)
		if !App(&apps[0]).ListPart || App(&apps[1]).ListPart || !Machine(apps).ListPart {
			t.Errorf("%+v: app %v, the other %v, the computer %v", p, App(&apps[0]).ListPart, App(&apps[1]).ListPart, Machine(apps).ListPart)
		}
	}
}
