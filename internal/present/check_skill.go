package present

import (
	"slices"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/textfile"
)

// What a check can promise about the text an agent follows, and where it puts what it did not
// read.

// holdsSkill reports a check of a skill, or of a plugin with a skill of its own.
func holdsSkill(r *check.Report) bool {
	if r.Plugin != nil {
		return slices.ContainsFunc(r.Parts, func(p model.Extension) bool { return p.Kind == model.KindSkill })
	}
	return r.Ext.Kind == model.KindSkill
}

// ReadFirst reports a check that found, in the text the agent will follow, something that has to
// be read before anything is installed (checks.ReadFirst): of the thing, of a part of a plugin
// or of a package it starts, and nothing bad, which speaks for itself.
func ReadFirst(r *check.Report) bool {
	return r.Verdict() == model.VerdictLook && asksReading(r)
}

func asksReading(r *check.Report) bool {
	for _, reason := range reasonsOf(r) {
		if reason.Verdict == model.VerdictLook && reason.Finding != nil && checks.ReadFirst[reason.Finding.ID] {
			return true
		}
	}
	for i := range r.Packages {
		if rep := r.Packages[i].Report; rep != nil && asksReading(rep) {
			return true
		}
	}
	return false
}

// judgesNoText reports a check whose checklist says that the text for the agent is not judged.
func judgesNoText(r *check.Report) bool { return holdsSkill(r) && r.Verdict() != model.VerdictBad }

// instructionsRow says that whether the text of a skill is honest is not judged.
func instructionsRow(loc i18n.Loc, r *check.Report) CheckRow {
	text := i18n.CheckInstructionsSkill
	if r.Plugin != nil {
		text = i18n.CheckInstructionsPlugin
	}
	return CheckRow{Verdict: model.VerdictNone, Label: loc.T(i18n.CheckLabelInstructions), Lines: []string{loc.T(text)}}
}

// unreadHasRow reports a check whose unread files are a row of the checklist and not a part of
// the verdict line: a server, a package or a plugin whose verdict is not bad.
func unreadHasRow(r *check.Report) bool {
	return r.Ext.Kind != model.KindSkill && r.Verdict() != model.VerdictBad
}

// notReadRow is the row of what was not read, or not read in full; false when the verdict line
// says it or there is nothing to say. The names of what was not opened come first; what was read
// in part, searched for hidden code only or past a limit is told under them.
func notReadRow(loc i18n.Loc, r *check.Report) (CheckRow, bool) {
	if !unreadHasRow(r) {
		return CheckRow{}, false
	}
	// A finding of the thing itself names paths as this row does; one of a plugin's part names
	// them inside the part.
	var findings []*model.Finding
	for _, reason := range r.Ext.Judgement.Reasons {
		findings = append(findings, reason.Finding)
	}
	var unopened, other []model.UnreadEntry
	for _, u := range Unnamed(r.Unread, findings) {
		if u.CouldChange() && u.Reason != model.UnreadTooBig && !searchedFolder(u) && !textfile.NoCodeSeen(u) && !u.Stop() {
			unopened = append(unopened, u)
		} else {
			other = append(other, u)
		}
	}
	var lines []string
	if len(unopened) > 0 {
		lines = append(lines, unreadNames(loc, unopened))
	}
	if line := NotRead(loc, other); line != "" {
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return CheckRow{}, false
	}
	return CheckRow{Verdict: model.VerdictNone, Label: loc.T(i18n.CheckLabelNotRead), Lines: lines}, true
}
