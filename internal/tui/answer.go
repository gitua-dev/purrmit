package tui

import (
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// The user's answers. The interface only passes them
// on: Input.Answer remembers them and judges the scan again in place, and every screen words what
// it shows from the scan at its next draw, so counts and rows change at once.

const (
	answerMine = store.AnswerMine
	answerKeep = store.AnswerKeep
)

// acceptUpdates takes the things at refs as they are now for the accepted state and says said,
// or that the memory could not be written.
func (m *Model) acceptUpdates(refs []verdict.Ref, said Words) {
	if m.in.AcceptUpdates == nil {
		return
	}
	m.flash = said
	if err := m.in.AcceptUpdates(m.inv.Apps, refs); err != nil {
		m.flash = Text(i18n.RememberFailed)
	}
}

// record gives an answer about every record of an item, says "Підтверджено." (or "Лишено.") and goes back.
func (m *Model) record(refs []verdict.Ref, kind string) {
	if m.in.Answer == nil {
		return
	}
	m.flash = Text(i18n.Remembered)
	if kind == answerKeep {
		m.flash = Text(i18n.RememberedKept)
	}
	if err := m.in.Answer(m.inv.Apps, refs, kind); err != nil {
		m.flash = Text(i18n.RememberFailed)
	}
	m.pop()
}
