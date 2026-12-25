package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
)

// Help ("?"): the three verdicts and that none of
// them means "safe", the levels a card shows, what purrmit cannot see, the keys. One screen; it
// scrolls on a small terminal.

type helpScreen struct{ n nav }

func newHelp(*Model) screen { return &helpScreen{} }

func (s *helpScreen) nav() *nav                                   { return &s.n }
func (s *helpScreen) key(*Model, tea.KeyPressMsg) (bool, tea.Cmd) { return false, nil }
func (s *helpScreen) activate(*Model, int) tea.Cmd                { return nil }

func (s *helpScreen) crumb(m *Model) string { return m.loc.T(i18n.MenuHelp) }

func (s *helpScreen) render(m *Model) page {
	loc, th := m.loc, m.th
	tw := min(m.contentWidth(), textWidthMax)
	pg := page{keys: []hint{{keyArrows, i18n.KeySelect}, {"←", i18n.KeyMenu}, {keySection, i18n.KeySection}, {"q", i18n.KeyQuit}}}

	// The three verdicts with their symbols, and that none of them means "safe".
	pg.head(th.paint(stHeading, loc.T(i18n.HelpVerdicts)))
	verdicts := []struct {
		v    model.Verdict
		text *i18n.Msg
	}{
		{model.VerdictBad, i18n.HelpVerdictBad}, {model.VerdictLook, i18n.HelpVerdictLook}, {model.VerdictOK, i18n.HelpVerdictOK},
	}
	wordW := 0
	for _, v := range verdicts {
		wordW = max(wordW, present.Width(present.Mark(v.v, th.ascii)+" "+present.VerdictWord(loc, v.v)))
	}
	for _, v := range verdicts {
		plain := present.Mark(v.v, th.ascii) + " " + present.VerdictWord(loc, v.v)
		label := " " + th.mark(v.v) + " " + present.VerdictWord(loc, v.v) + spaces(wordW-present.Width(plain)+3)
		pg.add(hanging(label, 1+wordW+3, loc.T(v.text), tw)...)
	}
	off := present.Status{Off: true}
	offPlain := present.StatusMark(off, th.ascii) + " " + strings.ToLower(present.StatusWord(loc, off))
	offLabel := " " + th.paint(stOff, present.StatusMark(off, th.ascii)) + " " + strings.ToLower(present.StatusWord(loc, off)) + spaces(max(wordW-present.Width(offPlain), 0)+3)
	pg.add(hanging(offLabel, 1+wordW+3, loc.T(i18n.HelpOff), tw)...)
	updated := strings.ToLower(loc.T(i18n.GroupUpdated))
	updatedW := present.Width(present.UpdateMark(th.ascii) + " " + updated)
	pg.add(hanging(" "+th.updateMark()+" "+updated+spaces(max(wordW-updatedW, 0)+3), 1+wordW+3, loc.T(i18n.HelpUpdated), tw)...)
	pg.add(indent(" ", wrap(loc.T(i18n.HelpNoVerdict), tw-1))...)
	pg.add("")
	pg.head(th.paint(stHeading, loc.T(i18n.HelpCheckTitle)))
	pg.add(indent(" ", wrap(loc.T(i18n.HelpCheck), tw-1))...)

	// Levels live only on a card, and they describe: they never make a verdict.
	pg.add("")
	pg.head(th.paint(stHeading, loc.T(i18n.HelpLevels)))
	levels := []struct {
		l    model.Level
		text *i18n.Msg
	}{
		{model.LevelWide, i18n.HelpLevelWide}, {model.LevelLimited, i18n.HelpLevelLimited}, {model.LevelNone, i18n.HelpLevelNone},
	}
	levelW := 0
	for _, l := range levels {
		levelW = max(levelW, present.Width(th.levelSymbol(l.l)+" "+present.Level(loc, l.l)))
	}
	for _, l := range levels {
		plain := th.levelSymbol(l.l) + " " + present.Level(loc, l.l)
		pad := levelW - present.Width(plain) + 3
		pg.add(hanging(" "+th.level(loc, l.l)+spaces(pad), 1+levelW+3, loc.T(l.text), tw)...)
	}
	pg.add(indent(" ", wrap(loc.T(i18n.HelpLevelsNote), tw-1))...)

	pg.add("")
	pg.head(th.paint(stHeading, loc.T(i18n.HelpNotSeen)))
	notSeen := []*i18n.Msg{i18n.HelpNotSeenCloud, i18n.HelpNotSeenRun}
	if helpNamesWSL(m.in.Env) {
		notSeen = append(notSeen, i18n.HelpNotSeenWSL)
	}
	for _, msg := range notSeen {
		pg.add(indent(" ", wrap(loc.T(msg), tw-1))...)
	}

	pg.add("")
	pg.head(th.paint(stHeading, loc.T(i18n.HelpKeys)))
	keys := []struct {
		key  string
		word string
	}{
		{keyArrows + " " + loc.T(i18n.HelpOrJK), loc.T(i18n.KeySelect)},
		{keyEnter, loc.T(i18n.KeyOpen)},
		{keyEsc, loc.T(i18n.KeyBack)},
		{keySection, loc.T(i18n.KeySection)},
		{"Tab", loc.T(i18n.KeyTab)},
		{loc.T(i18n.KeySpace), loc.T(i18n.HelpTick)},
		{"/", loc.T(i18n.KeySearch)},
		{",", loc.T(i18n.KeySettings)},
		{"?", loc.T(i18n.KeyHelp)},
		{"q", loc.T(i18n.KeyQuit)},
	}
	keyW := 0
	for _, k := range keys {
		keyW = max(keyW, present.Width(k.key))
	}
	for _, k := range keys {
		pg.add(" " + th.paint(stKey, th.pad(k.key, keyW)) + "   " + k.word)
	}
	pg.add(indent(" ", wrap(loc.T(i18n.HelpMouse), tw-1))...)
	pg.add(indent(" ", wrap(loc.T(i18n.HelpTyping), tw-1))...)
	return pg
}

// helpNamesWSL reports that help says what purrmit does not see inside WSL: WSL is a Windows
// thing, so the line stands on Windows and Linux (a WSL distribution) and not on macOS.
// Without an environment it stands, as on Linux.
func helpNamesWSL(e *env.Env) bool {
	return e == nil || e.OS != "darwin"
}

// hanging puts a label before a text that wraps under itself, not under the label.
func hanging(label string, labelW int, text string, width int) []string {
	lines := wrap(text, max(width-labelW, 10))
	out := []string{label + lines[0]}
	for _, l := range lines[1:] {
		out = append(out, spaces(labelW)+l)
	}
	return out
}

func spaces(n int) string {
	if n <= 0 {
		return ""
	}
	b := make([]byte, n)
	for i := range b {
		b[i] = ' '
	}
	return string(b)
}
