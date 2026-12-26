package tui

import (
	"errors"
	"maps"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
)

// Changes of files: a screen asks Input.Write for a Plan, asks the user when
// the plan needs it, and hands the plan to Model.write. The write runs off the interface's
// goroutine; once it is through, the computer is scanned again (Input.Load), the answers of this
// launch's lookups are put back on the new scan, and every open screen finds its record again by
// its ID (a record purrmit turned off keeps it). Only then is the screen told how it went.

// writeDoneMsg ends the write of run.
type writeDoneMsg struct {
	run int
	err error
}

// rescanDoneMsg ends the scan that follows a change.
type rescanDoneMsg struct {
	run int
	inv inventory.Inventory
}

// writeAfter is told how a write went, on the interface's goroutine: err is nil once the change
// is written and the scan on screen shows it.
type writeAfter func(m *Model, err error)

// writing reports a write or the scan after it in progress: screens take no other action meanwhile.
func (m *Model) writing() bool { return m.writeAfter != nil }

// write applies a plan. A second write while one runs is refused (nil): one change at a time.
func (m *Model) write(p *Plan, after writeAfter) tea.Cmd {
	if m.writing() || p == nil {
		return nil
	}
	m.writeSeq++
	run := m.writeSeq
	m.writeAfter = after
	m.writePlan, m.written = p, false
	// A seam that panics must not take the terminal down: the write reads as failed.
	return func() tea.Msg { return writeDoneMsg{run: run, err: applied(p)} }
}

// writeAll applies plans one after another and scans once after the last; then it calls after with
// the error of each. One that fails, or panics, holds up no other. When none was written there is
// nothing to scan for. Each plan checks at its own write that its file is still as it was planned
// on, so of two plans for one file the second is refused, not written over the first.
func (m *Model) writeAll(plans []*Plan, after func(m *Model, errs []error)) tea.Cmd {
	errs := make([]error, len(plans))
	all := &Plan{Seen: map[string]map[string]string{}}
	all.Apply = func() error {
		wrote := false
		for i, p := range plans {
			if errs[i] = applied(p); errs[i] == nil {
				wrote = true
				maps.Copy(all.Seen, p.Seen)
			}
		}
		if !wrote {
			return errNoneWritten
		}
		return nil
	}
	all.Added = func(apps []clients.AppResult) []string {
		var ids []string
		for i, p := range plans {
			if errs[i] == nil && p.Added != nil {
				ids = append(ids, p.Added(apps)...)
			}
		}
		return ids
	}
	return m.write(all, func(m *Model, _ error) { after(m, errs) })
}

// errNoneWritten ends a writeAll of which no plan was written.
var errNoneWritten = errors.New("tui: none of the plans was written")

// applied applies one plan; one that panics reads as failed.
func applied(p *Plan) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = &WriteError{Fail: FailOther}
		}
	}()
	if p.Apply == nil {
		return nil
	}
	return p.Apply()
}

// refresh scans again and then calls after, without a write first (an entry that was gone when
// purrmit came to change it: the list on screen is old).
func (m *Model) refresh(after writeAfter) tea.Cmd {
	if m.writing() {
		return nil
	}
	m.writeSeq++
	m.writeAfter, m.writePlan, m.written = after, nil, false
	return m.rescan(m.writeSeq)
}

// onWrite handles the end of a write and of the scan after it.
func (m *Model) onWrite(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case writeDoneMsg:
		if msg.run != m.writeSeq || m.writeAfter == nil {
			return nil
		}
		if msg.err != nil {
			return m.finishWrite(msg.err)
		}
		m.written = true
		return m.rescan(msg.run)
	case rescanDoneMsg:
		if msg.run != m.writeSeq || m.writeAfter == nil {
			return nil
		}
		m.takeScan(msg.inv)
		if seen := seenAfter(m.writePlan, m.inv.Apps); len(seen) > 0 && m.in.Acknowledge != nil {
			m.in.Acknowledge(m.inv.Apps, seen)
		}
		return m.finishWrite(nil)
	}
	return nil
}

// waitLine says what the write in progress is doing now; apps are the names of the apps it writes to.
func (m *Model) waitLine(apps []string) string {
	switch {
	case m.writePlan == nil:
		return m.loc.T(i18n.InstallReading)
	case m.written:
		return m.loc.T(i18n.InstallChecking)
	}
	return m.loc.T(i18n.InstallWritingTo, i18n.Args{"app": present.JoinAnd(m.loc, apps)})
}

// finishWrite tells the screen how the write went and runs what it left to run next (Model.then:
// writes that follow one another).
func (m *Model) finishWrite(err error) tea.Cmd {
	after := m.writeAfter
	m.writeAfter, m.writePlan, m.written = nil, nil, false
	after(m, err)
	next := m.then
	m.then = nil
	return next
}

// seenAfter is what Input.Acknowledge is given once p is written and apps scanned: p.Seen, read
// only now (an Apply may fill it in), and a nil entry for every record p added.
func seenAfter(p *Plan, apps []clients.AppResult) map[string]map[string]string {
	if p == nil {
		return nil
	}
	seen := maps.Clone(p.Seen)
	if p.Added != nil {
		for _, id := range p.Added(apps) {
			if seen == nil {
				seen = map[string]map[string]string{}
			}
			if _, ok := seen[id]; !ok {
				seen[id] = nil
			}
		}
	}
	return seen
}

// rescan runs Input.Load off the interface's goroutine. Without it the scan on screen stays.
func (m *Model) rescan(run int) tea.Cmd {
	load := m.in.Load
	if load == nil {
		inv := m.inv
		return func() tea.Msg { return rescanDoneMsg{run: run, inv: inv} }
	}
	old := m.inv
	return func() (msg tea.Msg) {
		defer func() {
			if r := recover(); r != nil {
				msg = rescanDoneMsg{run: run, inv: old}
			}
		}()
		return rescanDoneMsg{run: run, inv: load(func(clients.AppResult) {})}
	}
}

// takeScan puts a new scan on screen in place of the old one: the lookups of this launch go back
// on it, and every screen finds its records again.
func (m *Model) takeScan(inv inventory.Inventory) {
	old := m.inv
	m.inv = inv
	m.twins = nil
	m.skills = skillCache{}
	m.lookupRescan = true
	if m.in.Env != nil {
		m.scannedAt = m.in.Env.Now()
	}
	if m.lookups != nil {
		check.Apply(m.inv.Apps, m.lookups)
		if m.in.Rejudge != nil {
			m.in.Rejudge(m.inv.Apps)
		}
	}
	var keep []screen
	for _, s := range m.stack {
		if r, ok := s.(rebinder); ok && !r.rebind(m, old) {
			continue
		}
		keep = append(keep, s)
	}
	if len(keep) == 0 && len(m.stack) > 0 {
		keep = m.stack[:1]
	}
	m.stack = keep
	for _, s := range m.roots {
		if r, ok := s.(rebinder); ok && !slices.Contains(m.stack, s) {
			r.rebind(m, old)
		}
	}
	m.keepSelection()
}

// rebinder is a screen that holds records of the scan by their place: after a new scan it finds
// them again in it (old is the scan it held them in), or reports that its record is gone, and the
// screen closes.
type rebinder interface {
	rebind(m *Model, old inventory.Inventory) bool
}

// findAgain is where the record at ref of old is in the scan on screen: the same app, the same
// ID.
func (m *Model) findAgain(old inventory.Inventory, ref extRef) (extRef, bool) {
	if ref.app < 0 || ref.app >= len(old.Apps) || ref.ext < 0 || ref.ext >= len(old.Apps[ref.app].Extensions) {
		return extRef{}, false
	}
	was := &old.Apps[ref.app].Extensions[ref.ext]
	for a := range m.inv.Apps {
		app := &m.inv.Apps[a]
		if app.Spec.ID != old.Apps[ref.app].Spec.ID {
			continue
		}
		if i := slices.IndexFunc(app.Extensions, func(e model.Extension) bool { return e.ID == was.ID }); i >= 0 {
			return extRef{app: a, ext: i}, true
		}
	}
	return extRef{}, false
}

// rebind of the search: the hits are found again for the same query; the cursor stays on its row.
func (s *search) rebind(m *Model, _ inventory.Inventory) bool {
	cursor := s.n.cursor
	s.filter(m)
	s.n.cursor = clamp(cursor, 0, max(len(s.hits)-1, 0))
	return true
}
