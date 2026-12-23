package verdict

import (
	"slices"
	"sort"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/model"
)

// The states a screen names next to a verdict. The verdict of a thing that is off stays OK
// (what an app does not load cannot act), and that alone would hide what was found in it.

// ListPart reports an app whose extensions are not all known: something that lists them could
// not be read to the end.
func ListPart(app *clients.AppResult) bool { return len(app.Problems) > 0 }

// Behind returns what is behind the verdict of an extension: its open reasons, worst first, and
// the ones the user answered. The judgement of a plugin that is on holds those of its parts
// already (RolledUp); for a plugin that is off they are added here, because turning it on turns
// its parts on.
func Behind(app *clients.AppResult, ext *model.Extension) (reasons, settled []model.Reason) {
	reasons, settled = slices.Clone(ext.Judgement.Reasons), slices.Clone(ext.Judgement.Settled)
	if ext.Kind != model.KindPlugin || !ext.Judgement.Off {
		return reasons, settled
	}
	for i := range app.Extensions {
		if part := &app.Extensions[i]; part != ext && part.Parent == ext.ID {
			reasons = append(reasons, part.Judgement.Reasons...)
			settled = append(settled, part.Judgement.Settled...)
		}
	}
	sort.SliceStable(reasons, func(a, b int) bool { return reasons[a].Verdict > reasons[b].Verdict })
	return reasons, settled
}

// OffBad counts the things that are off and have a bad finding (OffThings).
func OffBad(apps []clients.AppResult) int {
	n := 0
	for _, th := range OffThings(apps) {
		if th.OffBad {
			n++
		}
	}
	return n
}

// offBadParts are the parts with a bad finding that are off in a plugin that is on.
func offBadParts(app *clients.AppResult) []int {
	var out []int
	byID := indexByID(app)
	for i := range app.Extensions {
		ext := &app.Extensions[i]
		if p := byID[ext.Parent]; p != nil && !p.Judgement.Off && offBad(app, ext) {
			out = append(out, i)
		}
	}
	return out
}

// IsOffBad reports an extension that is off and has, itself or in its parts, a bad finding.
func IsOffBad(app *clients.AppResult, ext *model.Extension) bool { return offBad(app, ext) }

func offBad(app *clients.AppResult, ext *model.Extension) bool {
	if !ext.Judgement.Off {
		return false
	}
	reasons, _ := Behind(app, ext)
	return len(reasons) > 0 && reasons[0].Verdict == model.VerdictBad
}

// Shown picks, among the records of one thing, the one whose judgement speaks for the thing: the
// worst of those that are on, own first among equals; own when every one of them is off. A card
// and its preview both use it, so they never disagree, and a thing that is off in one app and on
// in another reads as on.
func Shown(apps []clients.AppResult, refs []Ref, own Ref) Ref {
	at := func(r Ref) model.Judgement { return apps[r.App].Extensions[r.Ext].Judgement }
	best := own
	for _, r := range refs {
		b, j := at(best), at(r)
		if !j.Off && (b.Off || j.Verdict > b.Verdict) {
			best = r
		}
	}
	return best
}
