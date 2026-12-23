package tui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/gitua-dev/purrmit/internal/verdict"
)

// PaneVerdict and CardVerdict are the badge and the sentences under it, as the preview of a thing
// and its card draw them w cells wide, for the test that the two are the same.
func (m *Model) PaneVerdict(app, ext, w int) (badge, text string) {
	lines := m.itemPreview(verdict.Item{Refs: []verdict.Ref{{App: app, Ext: ext}}}, w)
	// The name, the kind, a blank line, the badge, a blank line, then the sentences.
	badge = strings.TrimSpace(ansi.Strip(lines[3]))
	for _, l := range lines[5:] {
		if l == "" {
			break
		}
		text += strings.TrimSpace(ansi.Strip(l)) + " "
	}
	return badge, strings.TrimSpace(text)
}

func (m *Model) CardVerdict(app, ext int) (badge, head, text string) {
	c := newCard(m, extRef{app: app, ext: ext}).(*card)
	pg := c.render(m)
	badge = strings.TrimSpace(ansi.Strip(pg.right))
	in := false
	for _, l := range pg.body {
		l = strings.TrimSpace(ansi.Strip(l))
		rest, ok := strings.CutPrefix(l, "▌")
		switch rest = strings.TrimSpace(rest); {
		case !ok && in:
			return badge, head, strings.TrimSpace(text)
		case !ok:
		case head == "":
			in, head = true, rest
		default:
			text += rest + " "
		}
	}
	return badge, head, strings.TrimSpace(text)
}
