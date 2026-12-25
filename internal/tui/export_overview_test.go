package tui

import (
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// PaneVerdict and CardVerdict are the badge and the sentences under it, as the preview of a thing
// and its card draw them w cells wide, for the test that the two are the same.
func (m *Model) PaneVerdict(app, ext, w int) (badge, text string) {
	lines := m.itemPreview(verdict.Item{Refs: []verdict.Ref{{App: app, Ext: ext}}}, w)
	// The name and the kind, a blank line, the badge, a blank line, then the sentences.
	head := slices.Index(lines, "") + 1
	badge = strings.TrimSpace(ansi.Strip(lines[head]))
	for _, l := range lines[head+2:] {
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

// GreetingCounts is the sentence of the greeting on what was found.
func GreetingCounts(loc i18n.Loc, bad, look int) string { return greetingCounts(loc, bad, look) }
