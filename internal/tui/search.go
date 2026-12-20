package tui

import (
	"github.com/gitua-dev/purrmit/internal/model"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/present"
)

// Search over the names of all extensions ("/"). Typing filters, Enter opens the card.

type search struct {
	n     nav
	field field
	hits  []extRef
}

func newSearch(m *Model) screen {
	s := &search{}
	s.filter(m)
	return s
}

func (s *search) nav() *nav { return &s.n }

// filter keeps the extensions whose name holds the query, ignoring case, in app order.
func (s *search) filter(m *Model) {
	q := strings.ToLower(strings.TrimSpace(s.field.text))
	s.hits = s.hits[:0]
	for a := range m.inv.Apps {
		app := &m.inv.Apps[a]
		for i := range app.Extensions {
			if q == "" || strings.Contains(strings.ToLower(app.Extensions[i].Name), q) {
				s.hits = append(s.hits, extRef{app: a, ext: i})
			}
		}
	}
	s.n.to(0)
}

func (s *search) key(m *Model, k tea.KeyPressMsg) (bool, tea.Cmd) {
	switch k.String() {
	case "esc":
		if s.field.text != "" {
			s.field.clear()
			s.filter(m)
			return true, nil
		}
		return false, nil
	case "space":
		s.field.typeText(" ")
		s.filter(m)
		return true, nil
	}
	if s.field.edit(k) {
		s.filter(m)
		return true, nil
	}
	return false, nil
}

func (s *search) paste(m *Model, text string) {
	s.field.insert(text)
	s.filter(m)
}

func (s *search) activate(m *Model, i int) tea.Cmd {
	if i >= 0 && i < len(s.hits) {
		m.open(ScreenCard, s.hits[i])
	}
	return nil
}

func (s *search) crumb(m *Model) string { return m.loc.T(i18n.SearchTitle) }

func (s *search) render(m *Model) page {
	loc, th := m.loc, m.th
	// Esc clears a query first, then leaves (the footer said "назад" while Esc
	// only cleared).
	esc := i18n.KeyBack
	if s.field.text != "" {
		esc = i18n.KeyClear
	}
	pg := page{keys: []hint{
		{keyArrows, i18n.KeySelect}, {keyEnter, i18n.KeyOpen}, {keyEsc, esc},
	}}
	// The count is in the unit of home (a plugin is one extension, a thing two apps load is one);
	// the parts of plugins that were found are rows too and are counted apart, so the numbers of
	// two screens agree.
	parts := 0
	things := map[string]bool{}
	topRows := map[int]map[int]bool{}
	for _, h := range s.hits {
		app := &m.inv.Apps[h.app]
		if topRows[h.app] == nil {
			topRows[h.app] = map[int]bool{}
			for _, i := range present.TopLevel(app) {
				topRows[h.app][i] = true
			}
		}
		switch {
		case !topRows[h.app][h.ext]:
			parts++
		case app.Extensions[h.ext].Kind != model.KindSetting:
			// A switch of the app itself is a row and not an extension, as on home.
			ext := &app.Extensions[h.ext]
			key := ext.Group
			if key == "" {
				key = ext.ID
			}
			things[key] = true
		}
	}
	top := len(things)
	// A part that counts zero is left out, but never both ("0 розширень
	// · 1 частина плагіна" over the one row of a plugin's skill).
	var counts []string
	if top > 0 || parts == 0 {
		counts = append(counts, present.Extensions(loc, top))
	}
	if parts > 0 {
		counts = append(counts, loc.N(i18n.CountPluginParts, parts))
	}
	right := strings.Join(counts, present.Sep)
	// A thing several apps load has a row in each (each app's own state, a hook waiting for
	// approval in one of them); then the count of rows says why the numbers differ.
	if rows := len(s.hits); rows != top+parts {
		right += present.Sep + loc.N(i18n.CountRows, rows)
	}
	pg.right = th.paint(stDim, right)
	fw := min(m.contentWidth(), fieldWidth)
	pg.add(th.box([]string{th.paint(stKey, "/") + " " + s.field.render(th, loc.T(i18n.SearchHint), fw-6)}, fw, stFrame)...)
	pg.add("")
	if len(s.hits) == 0 {
		pg.add(th.paint(stDim, loc.T(i18n.SearchNothing)))
		return pg
	}
	// Rows say the same as on the screen of an app, with the app on the right.
	rows := make([]row, len(s.hits))
	for k, h := range s.hits {
		app := &m.inv.Apps[h.app]
		r := m.extRow(app, &app.Extensions[h.ext], true)
		tail := app.Spec.Name
		if r.tail != "" {
			tail += present.Sep + r.tail
		}
		r.tail = tail
		rows[k] = r
	}
	c := m.fitColumns(rows)
	for k, r := range rows {
		pg.item(m.drawRow(r, c, k == s.n.cursor))
	}
	return pg
}
