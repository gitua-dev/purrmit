package tui_test

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/tui"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// On a start with the lookups on, the home said "Поганого не знайшов" for
// the seconds the lookups ran, and only then "Є погане: 1". While they run, no line of the home
// (verdict line or greeting) says that nothing bad was found: it says the lookups still run.
func TestHomeWhileLookupsRunIsNotFinal(t *testing.T) {
	{
		// The demo without its bad things: what is bad comes from the lookups only.
		in := secondLaunch(demoWith(func(inv *inventory.Inventory) {
			for a := range inv.Apps {
				for e := range inv.Apps[a].Extensions {
					ext := &inv.Apps[a].Extensions[e]
					var kept []model.Finding
					for _, f := range ext.Findings {
						if f.Outcome != model.OutcomeBad {
							kept = append(kept, f)
						}
					}
					ext.Findings = kept
				}
			}
		}))
		in.Lookup = func(_ context.Context, targets []check.Target, _ bool) *check.Lookups {
			l := &check.Lookups{Of: map[string]check.Lookup{}, Packages: len(targets)}
			l.Of[targets[0].Key] = check.Lookup{Findings: checks.RegistryFindings(checks.RegistryFacts{Malicious: []string{"MAL-2025-4242"}, Now: in.Env.Now()})}
			return l
		}
		session := verdict.Memory(in.Env, true)
		in.Rejudge = func(apps []clients.AppResult) { session.Judge(apps) }
		m := tui.New(in)
		m.Send(tea.WindowSizeMsg{Width: 134, Height: 40})
		cmd := m.LoadNowCmd()
		f := plain(m)
		if strings.Contains(f, "Поганого не знайдено") || strings.Contains(f, "Поганого не бачу") || !strings.Contains(f, "Перевіряю пакети онлайн. Поки є") {
			t.Errorf("while the lookups run:\n%s", f)
		}
		drive(m, cmd, 10)
		if f := plain(m); strings.Contains(f, "Перевіряю пакети онлайн") || !strings.Contains(f, "Є погане: 1.") {
			t.Errorf("after the lookups:\n%s", f)
		}
	}
}
