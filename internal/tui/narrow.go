package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// «Звузити до папки»: the question, the folders the server has now, a field
// for the path. Enter narrows; a folder that does not exist keeps the field open with the line
// that says so; a folder wider than now (or a file in a project's folder) is said and needs a
// second Enter on the same text. When the server has several folders, each is offered below the
// field: Enter on one puts it into the field. The write itself is the card's (card_act.go).

type narrowScreen struct {
	n     nav
	card  *card
	on    extRef
	field field
	// now are the folders as the server has them, worded for reading.
	now []string
	// note is the line under the field (a folder that does not exist, the same folder); warn are
	// the warnings that wait for the second Enter on armed, the text they were said for.
	note  Words
	warn  []Words
	armed string
	// armedPlan is the plan the warnings were said for: the second Enter writes only a plan that
	// does the same (a folder that now resolves elsewhere is warned about again).
	armedPlan *Plan
}

func newNarrow(m *Model, c *card, on extRef) screen {
	s := &narrowScreen{card: c, on: on, n: nav{cursor: -1}}
	app, ext := c.at(m, on)
	if m.in.Write.Folders != nil {
		for _, f := range m.in.Write.Folders(app, ext) {
			if m.in.Env != nil {
				f = m.in.Env.TildePath(f)
			}
			s.now = append(s.now, sanitize.Line(f))
		}
	}
	return s
}

func (s *narrowScreen) nav() *nav { return &s.n }

func (s *narrowScreen) crumb(m *Model) string { return m.loc.T(i18n.ActionNarrow) }

// offered are the folders offered below the field: only when there is more than one to choose
// from (narrowing to the one folder it has changes nothing).
func (s *narrowScreen) offered() []string {
	if len(s.now) < 2 {
		return nil
	}
	return s.now
}

func (s *narrowScreen) paste(_ *Model, text string) {
	s.field.insert(text)
	s.typed()
}

// typed: the text changed, so what was said about the old one no longer holds.
func (s *narrowScreen) typed() {
	s.n.cursor = -1
	s.note, s.warn, s.armed, s.armedPlan = nil, nil, "", nil
}

func (s *narrowScreen) key(m *Model, k tea.KeyPressMsg) (bool, tea.Cmd) {
	switch k.String() {
	case "enter":
		if s.n.cursor >= 0 && s.n.cursor < len(s.offered()) {
			return true, s.activate(m, s.n.cursor)
		}
		return true, s.submit(m)
	case "esc":
		if s.field.text != "" {
			s.field.clear()
			s.typed()
			return true, nil
		}
		m.pop()
		return true, nil
	case "space":
		s.field.typeText(" ")
		s.typed()
		return true, nil
	case "up", "down", "tab", "shift+tab", "pgup", "pgdown":
		return false, nil
	}
	if s.field.move(k) {
		return true, nil
	}
	if s.field.edit(k) {
		s.typed()
		return true, nil
	}
	return false, nil
}

// activate puts an offered folder into the field.
func (s *narrowScreen) activate(_ *Model, i int) tea.Cmd {
	if off := s.offered(); i >= 0 && i < len(off) {
		s.field.clear()
		s.field.insert(off[i])
		s.typed()
	}
	return nil
}

// submit plans the narrowing to the folder in the field and writes it, after the warnings were
// said once for this text.
func (s *narrowScreen) submit(m *Model) tea.Cmd {
	text := strings.TrimSpace(s.field.text)
	if m.writing() {
		return nil
	}
	if text == "" {
		s.note = Text(i18n.NarrowEmpty)
		return nil
	}
	c := s.card
	app, ext := c.at(m, s.on)
	plan, err := m.in.Write.Narrow(app, ext, text)
	if err != nil {
		switch fail, _ := failOf(err); fail {
		case FailNoFolder:
			s.note = Text(i18n.NarrowNoFolder, i18n.Args{"folder": sanitize.Line(text)})
			return nil
		case FailSame:
			s.note = Text(i18n.NarrowSame, i18n.Args{"name": sanitize.Line(ext.Name)})
			return nil
		}
		m.pop()
		return c.failed(m, ActionNarrow, s.on, text, err)
	}
	if s.armed != text || s.armedPlan == nil || !sameEffect(s.armedPlan, plan) {
		var warn []Words
		if plan.Wider {
			warn = append(warn, Text(m.widerLine(text, s.now)))
		}
		if plan.Team {
			warn = append(warn, Text(i18n.AskTeam))
		}
		if len(warn) > 0 {
			s.warn = append(warn, Text(i18n.NarrowWiderAgain))
			s.armed, s.armedPlan = text, plan
			return nil
		}
	}
	m.pop()
	return c.apply(m, ActionNarrow, s.on, plan, text)
}

// widerLine is the line of a narrowing to a folder that is not inside the folders the server has
// now (Plan.Wider): «ширше» only for a folder that holds one of them (a real parent), the line
// that it is not inside otherwise (a sibling folder is never called wider).
// now are the folders as the narrowing screen words them (TildePath); a folder that cannot be
// compared (a relative path) gets the line that holds in every case.
func (m *Model) widerLine(folder string, now []string) *i18n.Msg {
	norm := func(p string) string {
		p = strings.TrimSpace(p)
		if m.in.Env != nil && !strings.HasPrefix(p, "~") {
			p = m.in.Env.TildePath(p)
		}
		p = strings.TrimRight(strings.ReplaceAll(p, `\`, "/"), "/")
		if m.in.Env != nil && m.in.Env.OS != "linux" {
			// The file systems of Windows and macOS ignore case by default.
			p = strings.ToLower(p)
		}
		return p
	}
	f := norm(folder)
	if f == "" || (!strings.HasPrefix(f, "~") && !strings.HasPrefix(f, "/") && !strings.Contains(f, ":")) {
		return i18n.NarrowNotInside
	}
	for _, n := range now {
		if n := norm(n); n == f || strings.HasPrefix(n, f+"/") || (f == "~" && strings.HasPrefix(n, "~")) {
			return i18n.NarrowWider
		}
	}
	return i18n.NarrowNotInside
}

func (s *narrowScreen) render(m *Model) page {
	loc, th := m.loc, m.th
	tw := min(m.contentWidth(), textWidthMax)
	pg := page{keepEnter: true, keys: []hint{{keyEnter, i18n.KeyNarrow}, {keyEsc, i18n.KeyBack}}}
	if s.field.text != "" {
		pg.keys = []hint{{keyEnter, i18n.KeyNarrow}, {keyEsc, i18n.KeyClear}}
	}
	if len(s.offered()) > 0 {
		pg.keys = append([]hint{{keyArrows, i18n.KeySelect}}, pg.keys...)
	}
	_, ext := s.card.at(m, s.on)
	name := sanitize.Line(ext.Name)
	pg.add(wrap(th.paint(stBold, loc.T(i18n.NarrowAsk, i18n.Args{"name": name})), tw)...)
	if len(s.now) > 0 {
		now := make([]string, len(s.now))
		for i, f := range s.now {
			now[i] = f
			if f == "~" || f == "~/" {
				now[i] = loc.T(i18n.NarrowHome)
			}
		}
		pg.add(wrap(loc.T(i18n.NarrowNow, i18n.Args{"folders": strings.Join(now, ", ")}), tw)...)
	}
	pg.add("")
	fw := min(m.contentWidth()-2, fieldWidth)
	line := s.field.render(th, loc.T(i18n.NarrowHint), fw-4)
	for i, l := range th.box([]string{line}, fw, stFrame) {
		prefix := "  "
		if i == 1 && s.n.cursor < 0 {
			prefix = th.markerPainted() + " "
		}
		pg.add(prefix + l)
	}
	if s.note != nil {
		pg.add(wrap(th.paint(stLook, s.note(loc)), tw)...)
	}
	for _, w := range s.warn {
		pg.add(wrap(th.paint(stLook, w(loc)), tw)...)
	}
	if off := s.offered(); len(off) > 0 {
		pg.add("", th.paint(stDim, loc.T(i18n.NarrowOffered)))
		for i, f := range off {
			pg.item(m.button(th.truncate(f, tw-2), i == s.n.cursor))
		}
	}
	return pg
}
