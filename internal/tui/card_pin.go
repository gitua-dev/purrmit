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

// An answer on a card is about what the card showed. The command lines of every record it
// accepts stand in the pinned block above the choices, so they are on screen whenever an answer
// can be given, on both tabs and however far the page is scrolled. When they are too many to
// stand there, they stand in the page and the answer waits until each of them has been on screen.

// pinnedAnswer is what an answer given on the card covers and what shows it.
type pinnedAnswer struct {
	// refs are the records the answer is about.
	refs []verdict.Ref
	// rows are the command lines of those records, wrapped and ready to draw.
	rows []string
	// fits is true when rows fit in the pinned block above the choices.
	fits bool
}

// pinnedLine is one distinct command line and whether a record that starts it is new to the user.
type pinnedLine struct {
	text string
	new  bool
}

// answerRefs are the records an answer given on this card is about.
func (c *card) answerRefs(m *Model) []verdict.Ref { return c.pinned(m).refs }

// coveredRefs are the records of the same thing whose reasons the card shows too, the card's own
// first. A record of another app with a reason of its own stays open: nobody answers what they
// did not see.
func (c *card) coveredRefs(m *Model) []verdict.Ref {
	_, shown := c.target(m)
	own := verdict.Ref{App: c.ref.app, Ext: c.ref.ext}
	out := []verdict.Ref{own}
	for _, r := range c.refs(m) {
		if r != own && verdict.Covered(shown, &m.inv.Apps[r.App].Extensions[r.Ext]) {
			out = append(out, r)
		}
	}
	return out
}

// newToUser reports that the record is new or its command changed: its command line is not one the
// person has answered about.
func newToUser(ext *model.Extension) bool {
	return slices.ContainsFunc(ext.Judgement.Reasons, func(r model.Reason) bool {
		return r.ID == model.ReasonNew || r.ID == model.ReasonChanged && slices.Contains(r.Changed, verdict.FieldCommand)
	})
}

// recordLines are the command lines of one record as launchLines gives them, each marked new when
// the record is new or changed and the line is not one the user accepted: a line added to a
// hook is new, the lines it had are not. Without lines in memory to compare with, every line of
// a new or changed record is new.
func recordLines(m *Model, ext *model.Extension) []pinnedLine {
	isNew := newToUser(ext)
	var known []string
	for _, r := range ext.Judgement.Reasons {
		switch {
		case r.ID == model.ReasonNew:
			// Never accepted: every line is new to the user.
			known = nil
		case r.ID == model.ReasonChanged && r.KnownLines != nil:
			known = r.KnownLines
			continue
		default:
			continue
		}
		break
	}
	var out []pinnedLine
	for _, ev := range ext.Events {
		if ev.Command == "" {
			continue
		}
		fresh := isNew && (known == nil || !slices.Contains(known, verdict.LineDigest(ext, ev)))
		out = mergeLines(out, []pinnedLine{{text: present.HookLine(m.in.Env, ev.Command, ev.Args), new: fresh}})
	}
	if ext.Launch != nil && len(ext.Events) == 0 {
		out = append(out, pinnedLine{text: present.LaunchLine(m.in.Env, ext.Launch), new: isNew})
	}
	return out
}

// newPartLines are the command lines new to the user in the parts of a plugin: the answer to the
// plugin accepts them too. The lines a part had before are on its own card.
func newPartLines(m *Model, app *clients.AppResult, ext *model.Extension) []pinnedLine {
	if ext.Kind != model.KindPlugin {
		return nil
	}
	var out []pinnedLine
	for i := range app.Extensions {
		part := &app.Extensions[i]
		if part == ext || part.Parent != ext.ID || part.Judgement.Off {
			continue
		}
		for _, l := range recordLines(m, part) {
			if l.new {
				out = mergeLines(out, []pinnedLine{l})
			}
		}
	}
	return out
}

// mergeLines adds the lines of add to have: a line already there is kept once, and is new when
// any record that starts it is.
func mergeLines(have, add []pinnedLine) []pinnedLine {
	out := slices.Clone(have)
	for _, l := range add {
		if j := slices.IndexFunc(out, func(s pinnedLine) bool { return s.text == l.text }); j >= 0 {
			out[j].new = out[j].new || l.new
			continue
		}
		out = append(out, l)
	}
	return out
}

// drawLaunches draws the lines, w cells wide in all: the new ones under words that say so, then
// the ones accepted before; with none new, all of them beside one label. A line breaks at spaces
// only, so a flag stays whole.
func (m *Model) drawLaunches(lines []pinnedLine, w int) []string {
	loc, th := m.loc, m.th
	var fresh, same []string
	for _, l := range lines {
		if l.new {
			fresh = append(fresh, l.text)
		} else {
			same = append(same, l.text)
		}
	}
	var out []string
	if len(fresh) == 0 {
		label := loc.T(i18n.CardLaunch)
		in := present.Width(label) + 3
		for i, l := range same {
			lead := spaces(in)
			if i == 0 {
				lead = th.paint(stDim, label) + spaces(3)
			}
			for _, part := range wrapWords(l, max(w-in, 10)) {
				out = append(out, lead+part)
				lead = spaces(in)
			}
		}
		return out
	}
	block := func(style lipgloss.Style, one, many *i18n.Msg, lines []string) {
		if len(lines) == 0 {
			return
		}
		if len(lines) > 1 {
			one = many
		}
		out = append(out, th.paint(style, loc.T(one)))
		for _, l := range lines {
			out = append(out, indent("  ", wrapWords(l, max(w-2, 10)))...)
		}
	}
	block(stBold, i18n.CardLaunchNew, i18n.CardLaunchNewMany, fresh)
	block(stDim, i18n.CardLaunchSame, i18n.CardLaunchSameMany, same)
	return out
}

// pinned is what an answer given on the card covers: every record of the thing, and the command
// lines of those records. They stand in the pinned block above the choices when they fit there
// with the verdict and its advice on screen above them; otherwise they stand in the page and the answer
// waits until all of them have been on screen (gate).
func (c *card) pinned(m *Model) pinnedAnswer {
	own := verdict.Ref{App: c.ref.app, Ext: c.ref.ext}
	if c.ask != nil || c.answer(m) == 0 {
		return pinnedAnswer{refs: []verdict.Ref{own}, fits: true}
	}
	tw := c.textWidth(m)
	out := pinnedAnswer{refs: c.coveredRefs(m)}
	var lines []pinnedLine
	for _, r := range out.refs {
		ext := &m.inv.Apps[r.App].Extensions[r.Ext]
		lines = mergeLines(lines, recordLines(m, ext))
		lines = mergeLines(lines, newPartLines(m, &m.inv.Apps[r.App], ext))
	}
	out.rows = m.drawLaunches(lines, tw)
	fixed := len(c.tailHead(m, tw)) + len(c.choices(m)) + 1
	room := m.bodyHeightOf(page{}) - 1 - fixed
	out.fits = len(out.rows) <= room-c.leastFlow(m, room)
	return out
}

// leastFlow is the number of rows the page above the pinned block keeps: down to the end of the
// advice, so that a long command line never pushes what to do about it off the screen. Where the
// advice does not fit even without the command lines, they cannot help it: minFlow.
func (c *card) leastFlow(m *Model, room int) int {
	_, ext := c.target(m)
	refs := c.refs(m)
	block, _, _ := c.call(m, refs, c.textWidth(m))
	// The last row of the block is empty.
	need := len(c.top(m, ext, refs, m.contentWidth())) + len(block) - 1
	if need > room {
		return minFlow
	}
	return max(need, minFlow)
}

// launchBlock adds the command lines to the page itself when they do not fit in the pinned block,
// above it, and remembers where they stand so that the frame can tell which of them were shown.
func (c *card) launchBlock(m *Model, pg *page, tw int) {
	c.launchRows = nil
	p := c.pinned(m)
	if c.tab != tabEssence || c.ask != nil || p.fits || len(p.rows) == 0 {
		return
	}
	c.launchAt = len(pg.body)
	c.launchRows = p.rows
	pg.add(p.rows...)
	pg.add("")
	sig := strings.Join(p.rows, "\n")
	if sig != c.readSig {
		c.readSig, c.read = sig, map[int]bool{}
	}
	pg.onShown = func(from, to int) {
		for i := range p.rows {
			if row := c.launchAt + i; row >= from && row < to {
				c.read[i] = true
			}
		}
	}
}

// firstUnread is the first command line row that has not been on screen; -1 when all were.
func (c *card) firstUnread() int {
	for i := range c.launchRows {
		if !c.read[i] {
			return i
		}
	}
	return -1
}

// gate holds back an answer while command lines it covers have not been on screen: it scrolls
// the page to the first line not shown and says why. It reports that the answer is held back.
func (c *card) gate(m *Model) bool {
	if p := c.pinned(m); c.ask != nil || p.fits || len(p.rows) == 0 {
		return false
	}
	// The lines stand on the first tab only.
	c.showTab(tabEssence)
	pg := m.page() // draws the card again: where the lines stand now
	i := c.firstUnread()
	if i < 0 {
		return false
	}
	flow, h := m.layout(pg)
	n := &c.n
	n.follow = false
	n.scroll = clamp(c.launchAt+i, 0, max(flow-h, 0))
	m.flash = Text(i18n.CardLaunchRead)
	return true
}
