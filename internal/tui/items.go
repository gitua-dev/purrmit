package tui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// The things that are not fine (verdict.Items) in the groups of home: the title "<name>: <short
// reason>", on as many lines as it needs, and under it one line with the apps that have the thing
// and the first sentence of the reason.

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
		if under := reason.Under(); len(under) > 0 {
			sub = under[0]
		} else {
			// The title says it all: what kind of thing it is.
			sub = present.Kind(loc, ext.Kind)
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

// addItems adds the items as selectable entries: the symbol and "<name>: <short reason>", whole,
// its further lines starting under the name; then the apps and the first sentence of the reason,
// cut to one line. cursor is the selected one. gap puts a blank line between two items.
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
		title := th.titleLines(r.text, w-in)
		under := make([]string, 0, len(title))
		for _, l := range title[1:] {
			under = append(under, th.paint(stBold, l))
		}
		under = append(under, th.paint(stDim, th.truncate(second, w-in)))
		var lines []string
		if i == cursor {
			lines = append(lines, th.selected(th.marker()+" ", r.v, " "+title[0]))
		} else {
			lines = append(lines, "  "+th.mark(r.v)+" "+th.paint(stBold, title[0]))
		}
		pg.item(append(lines, th.underRow(under, in, i == cursor)...)...)
	}
}

// titleLinesMax is the most lines a title takes: no text of purrmit needs that many, but the name
// of a plugin or of a changed file comes from the outside and may be made as long as a screen.
const titleLinesMax = 6

// titleLines breaks the title of a thing into lines of at most width cells. Its end is what the
// person needs ("... run commands on your computer"), so it goes on to the next line, it is not cut.
func (t theme) titleLines(s string, width int) []string { return t.titleLinesAt(s, width, "") }

// titleLinesAt is titleLines with the characters a long word may be broken after (wrapWordsAt).
func (t theme) titleLinesAt(s string, width int, after string) []string {
	// What these lines have no room for is cut before it is measured word by word.
	lines := wrapWordsAt(t.truncate(s, titleLinesMax*width), width, after)
	if len(lines) > titleLinesMax {
		rest := strings.Join(lines[titleLinesMax-1:], " ")
		lines = append(lines[:titleLinesMax-1:titleLinesMax-1], t.truncate(rest, width))
	}
	return lines
}

// wrapWords breaks a plain text into as few lines of at most width cells as its words allow. It
// breaks at spaces only (wrap also breaks after a hyphen, which splits a flag or a name in two); a
// word longer than a line fills what is left of the line it starts on and goes on.
func wrapWords(s string, width int) []string { return wrapWordsAt(s, width, "") }

// wrapWordsAt is wrapWords that breaks a word longer than a line after one of the characters of after,
// when there is one in the second half of the line ("clipper." / "example", not "clipper.exa").
func wrapWordsAt(s string, width int, after string) []string {
	if present.Width(s) <= width {
		return []string{s}
	}
	var out []string
	line := ""
	for i, word := range strings.Split(s, " ") {
		if i > 0 && line != "" {
			if present.Width(line+" "+word) > width && present.Width(word) <= width || present.Width(line)+1 >= width {
				out = append(out, line)
				line = ""
			} else {
				line += " "
			}
		}
		line += word
		for present.Width(line) > width {
			head := ansi.Truncate(line, width, "")
			if head == "" {
				// One letter wider than the line.
				break
			}
			if at := strings.LastIndexAny(head, after) + 1; at > 0 && present.Width(head[:at])*2 >= width {
				head = head[:at]
			}
			out = append(out, head)
			line = line[len(head):]
		}
	}
	if line != "" || len(out) == 0 {
		out = append(out, line)
	}
	return out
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
