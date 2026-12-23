package present

import (
	"time"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
)

// reasonsOf are the reasons of a check: of the thing, then of its parts.
func reasonsOf(r *check.Report) []model.Reason {
	out := append([]model.Reason(nil), r.Ext.Judgement.Reasons...)
	for i := range r.Parts {
		out = append(out, r.Parts[i].Judgement.Reasons...)
	}
	return out
}

// hiddenCode reports a check that is bad because something decodes hidden code and runs it.
func hiddenCode(r *check.Report) bool {
	for _, reason := range reasonsOf(r) {
		if reason.Verdict == model.VerdictBad && reason.Finding != nil && reason.Finding.ID == checks.EncodedCommand {
			return true
		}
	}
	for i := range r.Packages {
		if rep := r.Packages[i].Report; rep != nil && hiddenCode(rep) {
			return true
		}
	}
	return false
}

// onlyUnchecked reports a check that is worth a look only because something was not checked.
func onlyUnchecked(r *check.Report) bool {
	if r.Server != nil && r.Server.Launch == check.LaunchOtherRepo {
		return false
	}
	for _, reason := range reasonsOf(r) {
		if reason.Finding == nil || !checks.Unchecked(reason.Finding.ID) {
			return false
		}
	}
	for i := range r.Packages {
		if rep := r.Packages[i].Report; rep != nil && rep.Verdict() == model.VerdictLook && !onlyUnchecked(rep) {
			return false
		}
	}
	return true
}

// packagesRead says how many files of the packages a plugin starts were read; "" when none was.
func packagesRead(loc i18n.Loc, r *check.Report) string {
	files, packages := 0, 0
	for i := range r.Packages {
		if rep := r.Packages[i].Report; rep != nil {
			files += max(rep.FilesRead-ReadInPart(rep.Unread), 0)
			packages++
		}
	}
	switch packages {
	case 0:
		return ""
	case 1:
		return loc.N(i18n.CheckFilesOfPackage, files)
	}
	return loc.N(i18n.CheckFilesOfPackages, files, i18n.Args{"packages": packages})
}

// packageRow is the row of a package a plugin starts: what its own check found, or why nobody
// looked into it.
func packageRow(loc i18n.Loc, p *check.PartPackage, now time.Time) CheckRow {
	row := CheckRow{Verdict: p.Verdict(), Label: loc.T(i18n.CheckLabelPackages)}
	args := i18n.Args{"name": p.Name, "registry": p.Registry}
	if p.Name == "" {
		// The launch names no package of a registry: the part that starts it stands for it.
		args["name"] = p.Part
	}
	why := map[check.PackageState]*i18n.Msg{
		check.PackageAbsent:      i18n.CheckPartAbsent,
		check.PackageNoAnswer:    i18n.CheckPartNoAnswer,
		check.PackageNoRelease:   i18n.CheckPartNoRelease,
		check.PackageOtherSource: i18n.CheckPartOtherSource,
		check.PackageLookupsOff:  i18n.CheckPartLookupsOff,
		check.PackagePastLimit:   i18n.CheckPartPastLimit,
	}
	rep := p.Report
	if p.State != check.PackageChecked || rep == nil {
		msg := why[p.State]
		if msg == nil {
			msg = i18n.CheckPartNoAnswer
		}
		row.Lines = []string{loc.T(msg, args)}
		return row
	}
	name := p.Name
	if rep.Package != nil && rep.Package.Version != "" {
		name += " " + rep.Package.Version
	}
	args["name"] = name
	reasons := reasonsOf(rep)
	for _, reason := range reasons {
		if reason.Finding == nil {
			continue
		}
		lines := FindingLines(loc, *reason.Finding, "")
		if len(lines) == 0 {
			continue
		}
		lines[0] = loc.T(i18n.CheckPartRow, i18n.Args{"part": name, "text": lines[0]})
		if line := previousLine(loc, *reason.Finding, now); line != "" {
			lines = append(lines, line)
		}
		row.Lines = append(row.Lines, lines...)
	}
	if len(row.Lines) == 0 {
		row.Lines = []string{loc.T(i18n.CheckPartClean, args)}
	}
	switch rep.Lists {
	case check.ListsClean:
		row.Lines = append(row.Lines, loc.T(i18n.CheckPartListsClean))
	case check.ListsOff:
		row.Lines = append(row.Lines, loc.T(i18n.CheckPartListsOff))
	case 0:
		row.Lines = append(row.Lines, loc.T(i18n.CheckPartListsDown))
	}
	if line := NotRead(loc, rep.Unread); line != "" {
		row.Lines = append(row.Lines, line)
	}
	if line := dependenciesLine(loc, rep.Package); line != "" {
		row.Lines = append(row.Lines, line)
	}
	return row
}

// dependenciesLine says that a package brings others nobody checked; "" when it names none.
func dependenciesLine(loc i18n.Loc, p *check.Package) string {
	if p == nil || p.Dependencies == 0 {
		return ""
	}
	return loc.T(i18n.CheckDependencies, i18n.Args{"n": p.Dependencies})
}
