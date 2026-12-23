package tui

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// The status of a thing (present.Status) as a card, its header and its preview draw it: the
// verdict, or that the thing is off. Off is no verdict, so it has a neutral colour.

var stOff = lipgloss.NewStyle().Foreground(colDim).Bold(true)

// statusStyle is the colour of a status.
func statusStyle(s present.Status) lipgloss.Style {
	if s.Off {
		return stOff
	}
	return verdictStyle(s.Verdict)
}

// statusTint is the background of the callout of a status.
func statusTint(s present.Status) lineBG {
	if s.Off {
		return lineSurf
	}
	return verdictTint(s.Verdict)
}

// statusBadge is the badge of a status: theme.badge, or the same shape for off.
func (t theme) statusBadge(loc i18n.Loc, s present.Status) string {
	if !s.Off {
		return t.badge(loc, s.Verdict)
	}
	text := present.StatusMark(s, t.ascii) + " " + strings.ToUpper(present.StatusWord(loc, s))
	if !t.rich {
		return t.paint(stOff, text)
	}
	return stOff.Background(colSurf).Render(" " + text + " ")
}

// online is the state of the online check as the notes on packages need it.
func (m *Model) online() present.Online {
	switch {
	case !m.in.Lookups:
		return present.OnlineNone
	case m.lookupsOff():
		return present.OnlineOff
	}
	return present.OnlineOn
}

// thingRefs are the records of the same thing in every app (a hook program two apps start, a
// skill folder two apps read), in the order of the apps. A part of a plugin stands alone.
func (m *Model) thingRefs(ref verdict.Ref) []verdict.Ref {
	app := &m.inv.Apps[ref.App]
	group := app.Extensions[ref.Ext].Group
	if group == "" || !slices.Contains(app.TopLevel(), ref.Ext) {
		return []verdict.Ref{ref}
	}
	var out []verdict.Ref
	for a := range m.inv.Apps {
		other := &m.inv.Apps[a]
		if !other.Present {
			continue
		}
		for _, i := range other.TopLevel() {
			if other.Extensions[i].Group == group {
				out = append(out, verdict.Ref{App: a, Ext: i})
			}
		}
	}
	if len(out) == 0 {
		out = []verdict.Ref{ref}
	}
	return out
}

// shown is the record whose judgement a card and a preview of the thing show (verdict.Shown).
func (m *Model) shown(ref verdict.Ref) (*clients.AppResult, *model.Extension) {
	r := verdict.Shown(m.inv.Apps, m.thingRefs(ref), ref)
	app := &m.inv.Apps[r.App]
	return app, &app.Extensions[r.Ext]
}

// refNames are the names of the apps of records, each once. When the thing is off in some of
// them only, those say so: its status is the one of the apps where it is on.
func (m *Model) refNames(refs []verdict.Ref) []string {
	var names []string
	off := map[string]string{}
	anyOn := false
	for _, r := range refs {
		app := &m.inv.Apps[r.App]
		ext := &app.Extensions[r.Ext]
		name := app.Spec.Name
		if !slices.Contains(names, name) {
			names = append(names, name)
			off[name] = present.State(m.loc, model.StateDisabled)
		}
		if !ext.Judgement.Off {
			off[name], anyOn = "", true
		}
	}
	if !anyOn {
		return names
	}
	for i, n := range names {
		if off[n] != "" {
			names[i] = m.loc.T(i18n.AppWithState, i18n.Args{"app": n, "state": off[n]})
		}
	}
	return names
}

// kindLine is the line under the name of a thing on a card and in a preview: its kind, the apps
// and, when the app waits for the user's approval, that it does. That a thing is off is said by
// its badge.
func (m *Model) kindLine(ext *model.Extension, where string) string {
	line := present.Kind(m.loc, ext.Kind) + present.Sep + where
	if ext.State == model.StateNotApproved {
		line += present.Sep + present.State(m.loc, ext.State)
	}
	return line
}
