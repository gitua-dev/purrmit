package tui

import (
	"strings"

	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// The things that are not fine (verdict.Items): two lines each in the groups of home. The first
// line is "<name>: <short reason>" with the apps that have it on the right, the second the first
// sentence of the reason.

// itemRow words an item: its row and the line under it.
func (m *Model) itemRow(it verdict.Item) (r row, sub string) {
	loc := m.loc
	r.v = it.Verdict
	if it.Problem != nil {
		app := &m.inv.Apps[it.ProblemApp]
		r.text = loc.T(i18n.ListItemHead, i18n.Args{"name": app.Spec.Name, "short": present.ProblemShort(loc, *it.Problem)})
		r.tail = app.Spec.Name
		return r, m.in.Env.ShowPath(it.Problem.File)
	}
	first := it.Refs[0]
	app := &m.inv.Apps[first.App]
	ext := &app.Extensions[first.Ext]
	name := m.th.truncate(present.ItemName(app, ext), nameColumnMax)
	r.text = name
	switch {
	case len(it.Reasons) > 0:
		reason := present.Reason(loc, it.Reasons[0], app.Spec.Name, m.in.Env.Now())
		if reason.Short != "" {
			r.text = loc.T(i18n.ListItemHead, i18n.Args{"name": name, "short": reason.Short})
		}
		if len(reason.Lines) > 0 {
			sub = reason.Lines[0]
		}
	case !it.Checked.IsZero():
		r.text = loc.T(i18n.ListItemHead, i18n.Args{"name": name, "short": loc.T(i18n.ShortCheckedNew)})
		sub = present.CheckedLine(loc, it.Checked, m.in.Env.Now())
	}
	if it.Kept {
		sub = loc.T(i18n.VerdictKept)
	}
	names := make([]string, 0, len(it.Refs))
	for _, ref := range it.Refs {
		names = append(names, m.inv.Apps[ref.App].Spec.Name)
	}
	r.tail = m.withTwin(first.App, first.Ext, strings.Join(names, ", "))
	return r, sub
}

// addItems adds the items as selectable entries of two lines: the
// symbol and "<name>: <short reason>", then the apps and the first sentence of the reason; cursor
// is the selected one. gap puts a blank line between two items.
func (m *Model) addItems(pg *page, items []verdict.Item, cursor int, gap bool) {
	th := m.th
	in := 2 + th.markWidth() + 1
	w := m.contentWidth()
	for i, it := range items {
		if gap && i > 0 {
			pg.add("")
		}
		r, sub := m.itemRow(it)
		second := r.tail
		if sub != "" {
			second += present.Sep + sub
		}
		title := th.truncate(r.text, w-in)
		second = th.truncate(second, w-in)
		if i == cursor {
			// The bar runs down both lines of the selected item.
			edge := " "
			if th.rich {
				edge = th.markerPainted()
			}
			pg.item(
				th.selected(th.marker()+" ", r.v, " "+title),
				th.onLine(th.selBG(), edge+strings.Repeat(" ", in-1)+th.paint(stDim, second)),
			)
			continue
		}
		pg.item("  "+th.mark(r.v)+" "+th.paint(stBold, title), strings.Repeat(" ", in)+th.paint(stDim, second))
	}
}

// openItem opens what an item is about: the card of its first record, or the screen of an app
// whose settings cannot be read.
func (m *Model) openItem(it verdict.Item) {
	if it.Problem != nil {
		m.open(ScreenApp, appRef{app: it.ProblemApp})
		return
	}
	if len(it.Refs) > 0 {
		m.open(ScreenCard, extRef{app: it.Refs[0].App, ext: it.Refs[0].Ext})
	}
}

// seenChecked marks a fine thing checked before it was installed as seen once any card of it
// opens, from home, an app, search or a plugin: it then leaves "Нове, перевірене"
// for the ordinary fine group.
func (m *Model) seenChecked(ref extRef) {
	for _, it := range verdict.Items(m.inv.Apps) {
		if it.Checked.IsZero() || it.Verdict > model.VerdictOK {
			continue
		}
		for _, r := range it.Refs {
			if r.App == ref.app && r.Ext == ref.ext {
				if m.opened == nil {
					m.opened = map[string]bool{}
				}
				m.opened[m.itemID(it)] = true
				return
			}
		}
	}
}
