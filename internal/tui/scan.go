package tui

import (
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// The first run: the scan screen and the greeting, inside the shell (the menu is dim
// while the scan runs).

// scanPage is the scan screen: every app line updates in place as discovery reports it.
func (m *Model) scanPage() page {
	loc, th := m.loc, m.th
	pg := page{title: loc.T(i18n.MenuOverview), right: th.paint(stDim, loc.T(i18n.TUITagline))}
	pg.add(loc.T(i18n.ScanLooking), th.paint(stDim, loc.T(i18n.ScanReadOnly)), "")
	nameW := 0
	for _, n := range m.in.AppNames {
		nameW = max(nameW, present.Width(n))
	}
	for i, name := range m.in.AppNames {
		var status string
		switch {
		case i < len(m.scanned) && m.scanned[i].Present:
			status = th.paint(stAccent, loc.T(i18n.ScanFound))
		case i < len(m.scanned):
			status = th.paint(stDim, loc.T(i18n.ScanNotFound))
		case i == len(m.scanned):
			status = th.paint(stDim, loc.T(i18n.ScanSearching))
		default:
			continue
		}
		pg.add(th.pad(name, nameW+4) + status)
	}
	return pg
}

// greeting is the cat's one-time line on the first home; "" when no app was
// found (that state has its own lines).
func (m *Model) greeting() string {
	loc := m.loc
	apps := m.inv.Present()
	if len(apps) == 0 {
		return ""
	}
	total := verdict.Things(apps)
	// The things worth a look home lists under the verdict line, one per thing however many apps
	// have it. Bad ones are not counted here: the verdict line right below names them
	// (it once read "Шість варто глянути" over "Є погане: 1. І ще 5 речей").
	look, bad := 0, 0
	for _, it := range verdict.Items(m.inv.Apps) {
		switch it.Verdict {
		case model.VerdictLook:
			look++
		case model.VerdictBad:
			bad++
		}
	}
	if total == 0 {
		return loc.N(i18n.GreetNoExtensions, len(apps))
	}
	s := loc.T(i18n.GreetFound, i18n.Args{
		"extensions": present.Extensions(loc, total),
		"apps":       loc.N(i18n.CountInApps, len(apps)),
	})
	switch {
	case look > 0:
		return s + " " + loc.N(i18n.GreetLook, look, i18n.Args{"count": present.NumberWord(loc, look)})
	case bad > 0, m.lookupPhase == lookupsRunning, m.lookupPhase == lookupsIncomplete:
		// The verdict line right below names the bad ones, or says the
		// lookups still run or lacked answers: nothing is final then.
		return s
	}
	return s + " " + loc.T(i18n.GreetNothing)
}
