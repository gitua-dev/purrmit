package tui

import "github.com/gitua-dev/purrmit/internal/store"

// Test hooks for the network status of the sidebar.

// SideSlot is the number of cells the sidebar gives one line of its bottom block.
const SideSlot = sideW - 3

// NetworkStates is every text the network status of the sidebar can say in the model's language:
// lookups off, not answered, on and idle, running, done, incomplete.
func (m *Model) NetworkStates() []string {
	saved, phase, lookups := m.settings.Lookups, m.lookupPhase, m.in.Lookups
	defer func() { m.settings.Lookups, m.lookupPhase, m.in.Lookups = saved, phase, lookups }()
	var out []string
	m.in.Lookups = false
	out = append(out, m.network())
	m.in.Lookups = true
	for _, s := range []string{"", store.LookupsNo} {
		m.settings.Lookups = s
		out = append(out, m.network())
	}
	m.settings.Lookups = store.LookupsYes
	for _, p := range []lookupPhase{lookupsIdle, lookupsRunning, lookupsDone, lookupsIncomplete} {
		m.lookupPhase = p
		out = append(out, m.network())
	}
	return out
}
