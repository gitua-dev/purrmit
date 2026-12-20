package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/store"
)

// The lookups of what is installed:
// once the scan is on screen and the user said yes, Input.Lookup asks about the packages the apps
// start, off the interface's goroutine; its answers are put on the scan here, the scan is judged
// again (Input.Rejudge) and the rows change in place. Turning the lookups off in the settings
// cancels a round; turning them on starts one.

// lookupPhase is where the lookups of this launch are.
type lookupPhase uint8

const (
	// lookupsIdle: none ran, or the last one was cancelled.
	lookupsIdle lookupPhase = iota
	lookupsRunning
	lookupsDone
	// lookupsIncomplete: done, and some package lacks a fact (no connection, no answer).
	lookupsIncomplete
)

// lookupDoneMsg is the end of the round run.
type lookupDoneMsg struct {
	run int
	l   *check.Lookups
}

// lookupsOff: this build can check packages online and the user has not said yes, so what a
// card and Overview say about packages carries that they were not checked (the demo, which
// cannot check, says nothing of it).
func (m *Model) lookupsOff() bool {
	return m.in.Lookups && m.settings.Lookups != store.LookupsYes
}

// lookupsWanted: the scan is on screen, this build does the lookups, and the user said yes.
func (m *Model) lookupsWanted() bool {
	return m.loaded && m.in.Lookups && m.in.Lookup != nil && m.settings.Lookups == store.LookupsYes
}

// syncLookups starts a round when one is wanted and none ran yet, and cancels a running one that
// is no longer wanted. Called after every message.
func (m *Model) syncLookups() tea.Cmd {
	switch {
	case m.lookupsWanted() && m.lookupPhase == lookupsIdle:
		m.lookupAsked = nil
		return m.startLookups(check.Targets(m.inv.Apps), false)
	case m.lookupsWanted() && m.lookupPhase != lookupsRunning && m.lookupRescan:
		m.lookupRescan = false
		if more := m.notAsked(); len(more) > 0 {
			return m.startLookups(more, true)
		}
	case !m.lookupsWanted() && m.lookupPhase != lookupsIdle:
		if m.lookupCancel != nil {
			m.lookupCancel()
			m.lookupCancel = nil
		}
		m.lookupPhase = lookupsIdle
	}
	return nil
}

// notAsked are the targets of the scan on screen whose release was not asked about in this launch:
// a write (an install, a replaced version, an entry put back) brought them.
func (m *Model) notAsked() []check.Target {
	var out []check.Target
	for _, t := range check.Targets(m.inv.Apps) {
		rel, _ := check.ReleaseOf(&t.Launch)
		if asked, ok := m.lookupAsked[t.Key]; !ok || asked != rel {
			out = append(out, t)
		}
	}
	return out
}

// startLookups asks about targets; merge: their answers join those of the rounds before.
func (m *Model) startLookups(targets []check.Target, merge bool) tea.Cmd {
	if m.lookupAsked == nil {
		m.lookupAsked = map[string]string{}
	}
	for _, t := range targets {
		m.lookupAsked[t.Key], _ = check.ReleaseOf(&t.Launch)
	}
	if len(targets) == 0 {
		m.lookupPhase = lookupsDone
		return nil
	}
	wasIncomplete := m.lookupPhase == lookupsIncomplete
	m.lookupMerge = merge && m.lookups != nil
	if m.lookupMerge && wasIncomplete {
		// A round after an incomplete one still lacks those answers.
		m.lookups.Missing = max(m.lookups.Missing, 1)
	}
	m.lookupSeq++
	run := m.lookupSeq
	ctx, cancel := context.WithCancel(context.Background())
	m.lookupCancel = cancel
	m.lookupPhase = lookupsRunning
	do := m.in.Lookup
	return func() (msg tea.Msg) {
		defer func() {
			// A seam that panics must not take the terminal down: the round reads as one
			// without answers.
			if p := recover(); p != nil {
				msg = lookupDoneMsg{run: run, l: &check.Lookups{Missing: 1}}
			}
		}()
		return lookupDoneMsg{run: run, l: do(ctx, targets, true)}
	}
}

// onLookups puts the answers of the running round on the scan and judges it again. An answer of
// a round that was cancelled or replaced is dropped.
func (m *Model) onLookups(msg lookupDoneMsg) {
	if msg.run != m.lookupSeq || m.lookupPhase != lookupsRunning {
		return
	}
	m.lookupCancel = nil
	m.lookupPhase = lookupsDone
	if msg.l == nil {
		return
	}
	if m.lookupMerge {
		m.lookups.Merge(msg.l)
	} else {
		m.lookups = msg.l
	}
	m.lookupMerge = false
	if m.lookups.Missing > 0 {
		m.lookupPhase = lookupsIncomplete
	}
	check.Apply(m.inv.Apps, msg.l)
	if m.in.Rejudge != nil {
		m.in.Rejudge(m.inv.Apps)
	}
}

// network is how purrmit uses the network now: "онлайн-перевірка вимкнена" unless this build does the
// lookups and the user said yes; then whether a round runs, finished, or
// finished without some answers.
func (m *Model) network() string {
	if !m.in.Lookups || m.settings.Lookups != store.LookupsYes {
		return m.loc.T(i18n.TUIOffline)
	}
	switch m.lookupPhase {
	case lookupsRunning:
		return m.loc.T(i18n.NetLookupsRunning)
	case lookupsIncomplete:
		return m.loc.T(i18n.NetLookupsIncomplete)
	}
	return m.loc.T(i18n.NetOnline)
}
