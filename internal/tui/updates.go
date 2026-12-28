package tui

import (
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// Ordinary updates (model.Judgement.Updated): the files or the version of a thing changed and
// nothing suspicious was found. Home keeps them in a calm group of their own with one answer for
// all of them; a card and a preview say what changed and what the answer does. They are told in
// the accent colour, never as a verdict.

// updateTextMin is the room the column of what changed keeps while the column of kind and apps
// is wide: the apps are cut before what changed, though never below half of the two.
const updateTextMin = 20

// updateOf is what an update changed in a thing: the one of the first of its records that has
// one; nil when none does.
func (m *Model) updateOf(refs []verdict.Ref) *model.Reason {
	for _, r := range refs {
		if j := m.inv.Apps[r.App].Extensions[r.Ext].Judgement; j.Update != nil && !j.Off {
			return j.Update
		}
	}
	return nil
}

// ordinaryUpdate is the update a card of ref tells calmly, with the records the answer to it
// covers: every record of the thing. A part of a plugin is accepted with its plugin, never
// alone, so its card answers for the plugin when the plugin is an ordinary update as a whole,
// and tells the update with no answer otherwise. Nil when the thing is not calm: it is bad,
// worth a look, off, or was not updated.
func (m *Model) ordinaryUpdate(ref verdict.Ref) (*model.Reason, []verdict.Ref) {
	app := &m.inv.Apps[ref.App]
	if !slices.Contains(app.TopLevel(), ref.Ext) {
		part := &app.Extensions[ref.Ext]
		if !part.Judgement.Updated() {
			return nil, nil
		}
		for _, i := range app.TopLevel() {
			if app.Extensions[i].ID != part.Parent {
				continue
			}
			for _, t := range verdict.UpdatedThings(m.inv.Apps) {
				if slices.Contains(t.Refs, verdict.Ref{App: ref.App, Ext: i}) {
					return part.Judgement.Update, t.Refs
				}
			}
		}
		return part.Judgement.Update, nil
	}
	for _, t := range verdict.UpdatedThings(m.inv.Apps) {
		if slices.Contains(t.Refs, ref) {
			return m.updateOf(t.Refs), t.Refs
		}
	}
	return nil, nil
}

// update is the ordinary update the card tells; nil for any other card.
func (c *card) update(m *Model) (*model.Reason, []verdict.Ref) {
	return m.ordinaryUpdate(verdict.Ref{App: c.ref.app, Ext: c.ref.ext})
}

// alsoUpdated is the sentence a thing that is worth a look or bad adds when it was updated too;
// "" when it was not, or is fine or off.
func (m *Model) alsoUpdated(judged *model.Extension, refs []verdict.Ref) string {
	j := judged.Judgement
	if j.Off || j.Verdict <= model.VerdictOK {
		return ""
	}
	r := j.Update
	if r == nil {
		r = m.updateOf(refs)
	}
	if r == nil {
		return ""
	}
	return m.loc.T(i18n.UpdateAlso, i18n.Args{"what": present.Update(m.loc, r).What})
}

// updateLines are the sentences of the block of an update, wrapped to w cells.
func (m *Model) updateLines(r *model.Reason, w int) []string {
	var out []string
	for _, s := range append(present.Update(m.loc, r).Lines, m.loc.T(i18n.UpdateNothingFound)) {
		out = append(out, wrap(s, w)...)
	}
	return out
}

// updateSteps is the trail of an ordinary update: where the files are, and that nothing has to be
// done. The second is never cut: it says what the answer does.
func (m *Model) updateSteps(files []string) []cardStep {
	loc := m.loc
	var where []string
	for _, f := range files {
		if f != "" {
			where = appendNew(where, m.in.Env.ShowPath(f))
		}
	}
	var out []cardStep
	if len(where) > 0 {
		out = append(out, cardStep{label: present.TrailLabel(loc, present.TrailWhere), lines: where, paths: true})
	}
	return append(out, cardStep{
		label: present.TrailLabel(loc, present.TrailDo),
		lines: []string{loc.T(i18n.NextUpdated), loc.T(i18n.NextUpdatedAnswer)},
		whole: true,
	})
}

// updateHead is the head of the block of an update: the mark and the word in capitals.
func (t theme) updateHead(loc i18n.Loc) string {
	return present.UpdateMark(t.ascii) + " " + strings.ToUpper(loc.T(i18n.GroupUpdated))
}

// updateBadge is updateHead as the badge of a card, in the shape of theme.badge.
func (t theme) updateBadge(loc i18n.Loc) string {
	if !t.rich {
		return t.paint(stUpdate, t.updateHead(loc))
	}
	return stUpdate.Background(colSurf).Render(" " + t.updateHead(loc) + " ")
}

// updateRow is the row of an updated thing on home: its name, kind and apps, what changed.
func (m *Model) updateRow(t verdict.Thing) row {
	loc := m.loc
	first := t.Refs[0]
	ext := &m.inv.Apps[first.App].Extensions[first.Ext]
	r := row{
		update: true,
		name:   present.Name(loc, ext),
		kind:   present.Kind(loc, ext.Kind) + present.Sep + m.withTwin(first.App, first.Ext, strings.Join(m.refNames(t.Refs), ", ")),
	}
	r.text = present.Update(loc, m.updateOf(t.Refs)).What
	return r
}

// addUpdates adds the rows of the open group of updates, the answer for all of them first; next
// says whether the entry drawn now is the selected one.
func (m *Model) addUpdates(pg *page, g homeGroup, next func() bool) {
	rows := make([]row, len(g.updated))
	for i, t := range g.updated {
		rows[i] = m.updateRow(t)
	}
	c := m.fitColumns(rows)
	// Many apps never push what changed out of the row: they are cut first.
	avail := m.contentWidth() - m.rowIndent(c) - c.nameW - 2*len(rowGap)
	c.kindW = min(c.kindW, max(avail-updateTextMin, avail/2))
	if g.accept {
		pg.item(m.acceptRow(g.head.count, m.th.markWidth()+1+c.nameW, next())...)
	}
	for _, r := range rows {
		pg.item(m.drawRowWhole(r, c, next())...)
	}
}

// acceptRow is the answer for all n updates: the words and what they do, the second starting
// where the kind column of the rows below does (column cells after the marker) and going on under
// the words.
func (m *Model) acceptRow(n, column int, selected bool) []string {
	th := m.th
	label := m.loc.T(i18n.UpdatedAllGood)
	gap := max(column-present.Width(label), 0) + len(rowGap)
	room := m.contentWidth() - 2 - present.Width(label) - gap
	text := m.loc.T(i18n.UpdatedAllGoodHint, i18n.Args{"n": n})
	hint, under := "", th.titleLines(text, max(m.contentWidth()-2, 1))
	if present.Width(text) <= room {
		hint, under = spaces(gap)+th.paint(stDim, text), nil
	}
	out := []string{"  " + th.paint(stBold, label) + hint}
	if selected {
		out[0] = th.selected(th.marker()+" ", model.VerdictNone, label) + hint
	}
	return append(out, th.underRow(dimLines(th, under), 2, selected)...)
}

// acceptPreview is the pane of the answer for all n updates.
func (m *Model) acceptPreview(n, w int) []string {
	loc, th := m.loc, m.th
	out := []string{th.paint(stBold, th.truncate(loc.T(i18n.UpdatedAllGood), w)), ""}
	out = append(out, wrap(loc.T(i18n.UpdatedAllGoodHint, i18n.Args{"n": n}), w)...)
	return append(out, "", th.paint(stKey, keyEnter)+" "+th.paint(stDim, loc.T(i18n.KeyConfirm)))
}

// updatePreview is the pane of an updated thing: what its card says, in short.
func (m *Model) updatePreview(t verdict.Thing, w int) []string {
	loc, th := m.loc, m.th
	ref := t.Refs[0]
	app, judged := m.shown(ref)
	update := m.updateOf(t.Refs)
	out := append(m.paneHead(ref, t.Refs, w), "", th.updateBadge(loc), "")
	out = append(out, m.updateLines(update, w)...)
	_, files := m.reasonRecord(app, judged, t.Refs, *update)
	steps, _ := m.drawStepsHeads(m.updateSteps(files), stUpdate, w, 2)
	out = append(out, "")
	out = append(out, steps...)
	return append(out, "", th.paint(stKey, keyEnter)+" "+th.paint(stDim, loc.T(i18n.PaneOpenCard)))
}
