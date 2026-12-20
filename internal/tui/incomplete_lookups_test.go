package tui_test

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/tui"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// A round of lookups that ended without some answers (no connection, a list that
// never answered) left the home saying "Поганого не знайшов" for a package the lists name as
// malicious; only the sidebar said "онлайн: не все". No line of the home says
// nothing bad was found while the lists were not asked about every package.
func TestHomeAfterIncompleteLookupsIsNotFinal(t *testing.T) {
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
		return &check.Lookups{Of: map[string]check.Lookup{}, Packages: len(targets), Missing: len(targets)}
	}
	session := verdict.Memory(in.Env, true)
	in.Rejudge = func(apps []clients.AppResult) { session.Judge(apps) }
	m := tui.New(in)
	m.Send(tea.WindowSizeMsg{Width: 134, Height: 40})
	drive(m, m.LoadNowCmd(), 10)
	f := plain(m)
	if !strings.Contains(f, "онлайн: не все") {
		t.Fatalf("the round did not end incomplete:\n%s", f)
	}
	if strings.Contains(f, "Поганого не знайшов") || strings.Contains(f, "Поганого не бачу") || !strings.Contains(f, "Не всі пакети вдалося перевірити онлайн.") {
		t.Errorf("after an incomplete round:\n%s", f)
	}
}
