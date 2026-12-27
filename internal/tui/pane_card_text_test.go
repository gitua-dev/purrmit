package tui_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// The findings of the table: one of each level, and several at once.
var (
	badPath  = model.Finding{ID: checks.LaunchSuspiciousPath, Outcome: model.OutcomeBad, Params: map[string]string{checks.ParamPath: "/tmp/run.sh"}}
	lookKey  = model.Finding{ID: checks.SecretPlaintext, Outcome: model.OutcomeWorthALook, Params: map[string]string{checks.ParamName: "api-key", checks.ParamFile: "cfg.json"}}
	lookAuto = model.Finding{ID: checks.AutoApprove, Outcome: model.OutcomeWorthALook}
)

type judgedCase struct {
	name     string
	findings []model.Finding
	state    model.State
	// known: seen before this launch, else new. answer is a store answer, "" for none.
	known  bool
	answer string
	plugin bool
}

// judgedApps is one app with one thing in the state of the case, judged; a plugin carries the
// findings on two parts, not on itself.
func judgedApps(t *testing.T, e *env.Env, c judgedCase) []clients.AppResult {
	t.Helper()
	ext := func(kind model.Kind, name, parent string) model.Extension {
		x := model.Extension{Client: "claude-code", Kind: kind, Name: name, State: c.state, Scope: model.ScopeUser, File: "/cfg.json", Parent: parent}
		x.ID = model.MakeID(x.Client, x.Scope, x.File, name)
		if kind == model.KindLocalServer {
			x.Launch = &model.Launch{Command: "node", Args: []string{name + ".js"}}
		}
		return x
	}
	apps := []clients.AppResult{{Spec: clients.Spec{ID: "claude-code", Name: "Claude Code", Writable: true}, Present: true}}
	if c.plugin {
		p := ext(model.KindPlugin, "kit", "")
		a, b := ext(model.KindLocalServer, "one", p.ID), ext(model.KindLocalServer, "two", p.ID)
		a.Findings, b.Findings = c.findings, c.findings
		apps[0].Extensions = []model.Extension{p, a, b}
	} else {
		x := ext(model.KindLocalServer, "one", "")
		x.Findings = c.findings
		apps[0].Extensions = []model.Extension{x}
	}
	// A memory that begins with the thing knows it; one that began without it finds it new.
	s := verdict.Memory(e, c.known)
	s.Judge(apps)
	if c.answer != "" {
		if err := s.Answer(apps, []verdict.Ref{{}}, c.answer); err != nil && c.answer == store.AnswerMine {
			t.Fatal(err)
		}
	}
	return apps
}

// The preview of a thing and its card say the same words under the same badge, in every verdict,
// state and answer. A calm sentence never stands over a reason, and every reason is named.
func TestPaneSaysWhatTheCardSays(t *testing.T) {
	findings := []struct {
		name string
		list []model.Finding
	}{
		{"nothing", nil}, {"look", []model.Finding{lookKey}}, {"looks", []model.Finding{lookKey, lookAuto}},
		{"bad", []model.Finding{badPath}}, {"bad+look", []model.Finding{badPath, lookKey}},
	}
	states := []model.State{model.StateEnabled, model.StateDisabled, model.StateDisabledByPurrmit, model.StateNotApproved}
	for _, lang := range []string{localeUK, localeEN} {
		for _, f := range findings {
			for _, state := range states {
				for _, known := range []bool{true, false} {
					for _, answer := range []string{"", store.AnswerMine, store.AnswerKeep} {
						for _, plugin := range []bool{false, true} {
							isBad := strings.HasPrefix(f.name, "bad")
							if isBad && answer == store.AnswerMine {
								continue // refused: something bad is never settled so
							}
							c := judgedCase{f.name, f.list, state, known, answer, plugin}
							name := fmt.Sprintf("%s %s %s known=%v answer=%q plugin=%v", lang, f.name, state.Code(), known, answer, plugin)
							e := envtest.Home(t, "empty")
							apps := judgedApps(t, e, c)
							in := homeInput(e, store.LookupsYes, false)
							in.Locale = lang
							in.Load = func(func(clients.AppResult)) inventory.Inventory { return inventory.Inventory{Apps: apps} }
							m := start(t, in, 134, 60)
							checkPaneAndCard(t, m, name, c)
						}
					}
				}
			}
		}
	}
}

func checkPaneAndCard(t *testing.T, m *tui.Model, name string, c judgedCase) {
	t.Helper()
	paneBadge, pane := m.PaneVerdict(0, 0, 44)
	badge, head, text := m.CardVerdict(0, 0)
	if pane != text || paneBadge != badge || text == "" {
		t.Errorf("%s:\n pane %q %q\n card %q %q", name, paneBadge, pane, badge, text)
	}
	off := c.state == model.StateDisabled || c.state == model.StateDisabledByPurrmit
	if off != (strings.HasPrefix(badge, "○ ") && strings.HasPrefix(head, "○ ")) {
		t.Errorf("%s: off is %v, the badge %q, the head %q", name, off, badge, head)
	}
	calm := strings.Contains(text, "Поганого не знайдено") || strings.Contains(text, "прихованого тексту не знайдено") || strings.Contains(text, "I found no") || strings.Contains(text, "I found nothing bad")
	if calm && (len(c.findings) > 0 || !c.known && c.answer == "") {
		t.Errorf("%s: calm over a reason: %q", name, text)
	}
	for _, f := range c.findings {
		want := map[string]string{checks.LaunchSuspiciousPath: "/tmp/run.sh", checks.SecretPlaintext: "api-key"}[f.ID]
		if f.ID == checks.SecretPlaintext && c.answer == store.AnswerKeep && len(c.findings) > 1 && c.findings[0].Outcome == model.OutcomeBad && !off {
			continue // kept as bad: the bad reason stands, the settled one is not repeated
		}
		if !strings.Contains(text, want) {
			t.Errorf("%s: no %s in %q", name, f.ID, text)
		}
	}
	if c.plugin && strings.Count(text, "/tmp/run.sh") > 1 {
		t.Errorf("%s: the same reason of two parts is said twice: %q", name, text)
	}
}
