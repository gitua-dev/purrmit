package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// The extension card:
// the name and kind, two tabs. "Суть": the verdict with its reasons and the next
// step in a callout, what it is, what it can do ("Purrprint": sentences and the table of the
// levels that are known), the trail "where found, what seen, what to do". "Джерело": how it
// starts and where it lives, every event of a hook, the full quotes. The answers and the actions
// stay at the bottom on both.

// textWidthMax keeps paragraphs readable on wide terminals.
const textWidthMax = 96

// The tabs of a card.
const (
	tabEssence = iota
	tabSource
)

type card struct {
	n   nav
	ref extRef
	// tab is the open tab (Tab switches).
	tab int
	// confirm is open while "Лишити попри це" asks once more.
	confirm bool
	// acts caches what the card offers (Writer.Offer reads files): read once, again after a
	// change. ask is the question before a change (card_act.go), result the lines after it.
	acts   []targetActs
	ask    *cardAsk
	result []Words
	// resultFail: the result lines say why a change did not happen.
	resultFail bool
	// launchRows are the command lines an answer covers when they stand in the page (they did not
	// fit in the pinned block), launchAt the body line of the first; read says which of them
	// were on screen, for the lines readSig stands for.
	launchRows []string
	launchAt   int
	read       map[int]bool
	readSig    string
}

func newCard(m *Model, arg any) screen {
	ref, ok := arg.(extRef)
	if !ok || ref.app < 0 || ref.app >= len(m.inv.Apps) || ref.ext < 0 || ref.ext >= len(m.inv.Apps[ref.app].Extensions) {
		return nil
	}
	m.seenChecked(ref)
	// Nothing is chosen when a card opens: the Enter that opened it, pressed once more, must not
	// answer. ↓ chooses.
	return &card{ref: ref, n: nav{cursor: -1}}
}

func (c *card) nav() *nav { return &c.n }

// key: Tab switches the tabs; ← and → too: ← on "Джерело" goes to "Суть", ← on
// "Суть" goes back to the list (the shared keys), → on "Суть" opens "Джерело". While the
// question of "Лишити попри це" is open, Esc, ← and Backspace close it.
func (c *card) key(m *Model, k tea.KeyPressMsg) (bool, tea.Cmd) {
	s := k.String()
	if c.confirm && (s == "esc" || s == "left" || s == "h" || s == "backspace") {
		c.closeQuestion(m)
		return true, nil
	}
	if c.ask != nil && (s == "esc" || s == "left" || s == "h" || s == "backspace") {
		c.closeAsk(m)
		return true, nil
	}
	switch {
	case s == "tab", s == "shift+tab":
		c.showTab(1 - c.tab)
		return true, nil
	case (s == "left" || s == "h") && c.tab == tabSource:
		c.showTab(tabEssence)
		return true, nil
	case s == "right" || s == "l":
		// Never the answer: → only moves along the tabs.
		c.showTab(tabSource)
		return true, nil
	}
	return false, nil
}

// showTab opens a tab at its top.
func (c *card) showTab(tab int) {
	if c.tab != tab {
		c.tab = tab
		c.n.scroll, c.n.follow = 0, false
	}
}

func (c *card) target(m *Model) (*clients.AppResult, *model.Extension) {
	app := &m.inv.Apps[c.ref.app]
	return app, &app.Extensions[c.ref.ext]
}

// owner is the record actions apply to: the plugin for a part of a plugin.
func (c *card) owner(m *Model) (*clients.AppResult, *model.Extension) {
	app, ext := c.target(m)
	if ext.Parent != "" {
		if p := findExt(app, ext.Parent); p != nil {
			return app, p
		}
	}
	return app, ext
}

// refs are the records of the same thing in every app (a hook program two apps start, a skill
// folder two apps read): an answer is about all of them. A part of a plugin stands alone.
func (c *card) refs(m *Model) []verdict.Ref {
	app, ext := c.target(m)
	if ext.Group == "" || !slices.Contains(app.TopLevel(), c.ref.ext) {
		return []verdict.Ref{{App: c.ref.app, Ext: c.ref.ext}}
	}
	var out []verdict.Ref
	for a := range m.inv.Apps {
		other := &m.inv.Apps[a]
		if !other.Present {
			continue
		}
		for _, i := range other.TopLevel() {
			if other.Extensions[i].Group == ext.Group {
				out = append(out, verdict.Ref{App: a, Ext: i})
			}
		}
	}
	if len(out) == 0 {
		out = []verdict.Ref{{App: c.ref.app, Ext: c.ref.ext}}
	}
	return out
}

// targetActs are the actions a card offers on one record.
type targetActs struct {
	on   extRef
	acts CardActions
}

// targets are the records the card's actions act on: the plugin for a part of a plugin;
// every app's record of a thing several apps have («Вимкнути в Claude Code»,
// «Вимкнути в Codex»), the card's own first.
func (c *card) targets(m *Model) []extRef {
	app, ext := c.target(m)
	if ext.Parent != "" {
		if i := slices.IndexFunc(app.Extensions, func(e model.Extension) bool { return e.ID == ext.Parent }); i >= 0 {
			return []extRef{{app: c.ref.app, ext: i}}
		}
		return []extRef{c.ref}
	}
	out := []extRef{c.ref}
	for _, r := range c.refs(m) {
		if ref := (extRef{app: r.App, ext: r.Ext}); ref != c.ref {
			out = append(out, ref)
		}
	}
	return out
}

// at is the app and the record of a target.
func (c *card) at(m *Model, on extRef) (*clients.AppResult, *model.Extension) {
	app := &m.inv.Apps[on.app]
	return app, &app.Extensions[on.ext]
}

// actions are the card's actions per target: none for an app purrmit only shows or an extension
// an organization manages; otherwise whatever the writer offers. Read once (Writer.Offer reads
// files), again after a change.
func (c *card) actions(m *Model) []targetActs {
	if c.acts != nil {
		return c.acts
	}
	c.acts = []targetActs{}
	for _, on := range c.targets(m) {
		app, ext := c.at(m, on)
		var acts CardActions
		if app.Spec.Writable && ext.Scope != model.ScopeManaged && m.in.Write != nil && m.in.Write.Offer != nil {
			acts = m.in.Write.Offer(app, ext)
		}
		c.acts = append(c.acts, targetActs{on: on, acts: acts})
	}
	return c.acts
}

// perApp reports that more than one record has actions: each action then names its app.
func (c *card) perApp(m *Model) bool {
	n := 0
	for _, t := range c.actions(m) {
		if len(t.acts.List) > 0 {
			n++
		}
	}
	return n > 1
}

// choiceKind is what a line at the bottom of a card does.
type choiceKind uint8

const (
	choiceMine choiceKind = iota + 1
	choiceKeep
	choiceBack
	choiceAction
	choiceNo
	choiceYes
	// choiceGo and choiceCancel answer the question before a change.
	choiceGo
	choiceCancel
)

type choice struct {
	kind   choiceKind
	action Action
	// on is the record an action acts on.
	on extRef
}

// answer is the answer the card offers: "Знаю, це моє" while a reason
// waits, "Лишити попри це" for something bad that is not kept yet, none otherwise. It looks at
// every record of the thing, so a bad record in another app is never answered as "mine".
func (c *card) answer(m *Model) choiceKind {
	if m.in.Answer == nil {
		return 0
	}
	worst, open := model.VerdictNone, false
	for _, r := range c.refs(m) {
		j := m.inv.Apps[r.App].Extensions[r.Ext].Judgement
		worst = max(worst, j.Verdict)
		open = open || j.Open()
	}
	switch {
	case worst == model.VerdictLook:
		return choiceMine
	case worst == model.VerdictBad && open:
		return choiceKeep
	}
	return 0
}

// choices are the lines at the bottom: the question's two answers while it is open; else the
// answer, then the actions (or "Назад" on the card of an app switch). "Знаю, це моє" comes
// first; "Лишити попри це" comes last, so the first ↓ on something bad never lands on keeping it.
func (c *card) choices(m *Model) []choice {
	if c.confirm {
		return []choice{{kind: choiceNo}, {kind: choiceYes}}
	}
	if c.ask != nil {
		return []choice{{kind: choiceGo}, {kind: choiceCancel}}
	}
	var out []choice
	a := c.answer(m)
	if a == choiceMine {
		out = append(out, choice{kind: a})
	}
	if _, ext := c.target(m); ext.Kind == model.KindSetting {
		out = append(out, choice{kind: choiceBack})
	} else {
		for _, t := range c.actions(m) {
			for _, act := range t.acts.List {
				out = append(out, choice{kind: choiceAction, action: act, on: t.on})
			}
		}
	}
	if a == choiceKeep {
		out = append(out, choice{kind: a})
	}
	return out
}

// closeQuestion closes the question of "Лишити попри це" without keeping and puts the cursor
// back on that line, where the question was asked.
func (c *card) closeQuestion(m *Model) {
	c.confirm = false
	c.n.to(len(c.choices(m)) - 1)
}

func (c *card) activate(m *Model, i int) tea.Cmd {
	choices := c.choices(m)
	if i < 0 || i >= len(choices) {
		return nil
	}
	switch ch := choices[i]; ch.kind {
	case choiceMine:
		if c.gate(m) {
			return nil
		}
		m.record(c.answerRefs(m), answerMine)
	case choiceKeep:
		if c.gate(m) {
			return nil
		}
		c.confirm = true
		c.n.to(0)
	case choiceNo:
		c.closeQuestion(m)
	case choiceYes:
		if c.gate(m) {
			return nil
		}
		c.confirm = false
		m.record(c.answerRefs(m), answerKeep)
	case choiceBack:
		m.pop()
	case choiceAction:
		return c.act(m, ch.action, ch.on)
	case choiceGo:
		return c.goOn(m)
	case choiceCancel:
		c.closeAsk(m)
	}
	return nil
}

// badShort is the short form of the first bad reason of the thing, in any of its records.
func (c *card) badShort(m *Model) string {
	for _, ref := range c.refs(m) {
		app := &m.inv.Apps[ref.App]
		for _, r := range app.Extensions[ref.Ext].Judgement.Reasons {
			if r.Verdict == model.VerdictBad {
				return present.Reason(m.loc, r, app.Spec.Name, m.in.Env.Now()).Short
			}
		}
	}
	return ""
}

func (c *card) label(m *Model, ext *model.Extension, ch choice) string {
	loc := m.loc
	switch ch.kind {
	case choiceMine:
		if ext.Kind == model.KindSetting {
			return loc.T(i18n.AnswerNeedIt)
		}
		return loc.T(i18n.AnswerMine)
	case choiceKeep:
		return loc.T(i18n.AnswerKeep)
	case choiceBack:
		return loc.T(i18n.AnswerBack)
	case choiceNo:
		return loc.T(i18n.ConfirmNo)
	case choiceYes:
		return loc.T(i18n.ConfirmYes)
	case choiceGo:
		return loc.T(c.ask.yes)
	case choiceCancel:
		return loc.T(i18n.GoCancel)
	}
	label := actionLabel(loc, ch.action)
	if c.perApp(m) {
		app, _ := c.at(m, ch.on)
		label = loc.T(i18n.ActionIn, i18n.Args{"action": label, "app": app.Spec.Name})
	}
	return label
}

// button draws a choice: the selected one with the marker (and on the selection background in
// the rich mode).
func (m *Model) button(label string, selected bool) string {
	if selected {
		return m.th.selected(m.th.marker()+" ", model.VerdictNone, label)
	}
	return "  " + label
}

func actionLabel(loc i18n.Loc, a Action) string {
	switch a {
	case ActionNarrow:
		return loc.T(i18n.ActionNarrow)
	case ActionTurnOff:
		return loc.T(i18n.ActionTurnOff)
	case ActionTurnOn:
		return loc.T(i18n.ActionTurnOn)
	case ActionRemove:
		return loc.T(i18n.ActionRemove)
	}
	return ""
}
