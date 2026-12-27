package tui

import (
	"errors"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/sanitize"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// The actions of a card: Вимкнути, Увімкнути, Прибрати, Звузити до папки. A change
// that takes an entry out of its file, moves a folder, removes, or writes into a team's file is
// asked about first, and so is turning on something bad; any other switch is flipped at once. What happened is said in the block of the
// choices; when the record is gone after the change (removed), the card gives way to a screen
// with the same lines.

// cardAsk is the question before a change, or after a write that can be tried again.
type cardAsk struct {
	action Action
	on     extRef
	plan   *Plan
	lines  []Words
	yes    *i18n.Msg
	// retry: the file changed while purrmit worked; «Спробувати ще» plans again and writes
	// without asking twice, unless the new plan does something else than the one the user said
	// yes to (was; nil: none was confirmed), then the question comes again.
	retry bool
	was   *Plan
	// folder is the folder of a narrowing being tried again.
	folder string
}

// act starts an action chosen on the card, on the record on.
func (c *card) act(m *Model, a Action, on extRef) tea.Cmd {
	w := m.in.Write
	if w == nil || m.writing() {
		return nil
	}
	c.result, c.resultFail = nil, false
	if a == ActionNarrow {
		m.push(newNarrow(m, c, on))
		return nil
	}
	app, ext := c.at(m, on)
	plan, err := w.Prepare(app, ext, a)
	if err != nil {
		return c.failed(m, a, on, "", err)
	}
	if lines, yes := c.question(m, app, ext, a, plan); lines != nil {
		c.ask = &cardAsk{action: a, on: on, plan: plan, lines: lines, yes: yes}
		c.n.to(askCursor(yes))
		return nil
	}
	return c.apply(m, a, on, plan, "")
}

// goOn is the yes to the open question.
func (c *card) goOn(m *Model) tea.Cmd {
	ask := c.ask
	c.ask = nil
	if !ask.retry {
		return c.apply(m, ask.action, ask.on, ask.plan, ask.folder)
	}
	// The file changed: plan again from what it holds now.
	app, ext := c.at(m, ask.on)
	var plan *Plan
	var err error
	if ask.action == ActionNarrow {
		plan, err = m.in.Write.Narrow(app, ext, ask.folder)
	} else {
		plan, err = m.in.Write.Prepare(app, ext, ask.action)
	}
	if err != nil {
		return c.failed(m, ask.action, ask.on, ask.folder, err)
	}
	if ask.was == nil || !sameEffect(ask.was, plan) {
		var lines []Words
		var yes *i18n.Msg
		if ask.action == ActionNarrow {
			if plan.Wider {
				var now []string
				if m.in.Write.Folders != nil {
					for _, f := range m.in.Write.Folders(app, ext) {
						now = append(now, m.in.Env.TildePath(f))
					}
				}
				lines = append(lines, Text(m.widerLine(ask.folder, now)))
			}
			if plan.Team {
				lines = append(lines, Text(i18n.AskTeam))
			}
			yes = actionMsg(ActionNarrow)
		} else {
			lines, yes = c.question(m, app, ext, ask.action, plan)
		}
		if len(lines) > 0 {
			c.ask = &cardAsk{action: ask.action, on: ask.on, plan: plan, lines: lines, yes: yes, folder: ask.folder}
			c.n.to(askCursor(yes))
			return nil
		}
	}
	return c.apply(m, ask.action, ask.on, plan, ask.folder)
}

// askCursor is the choice a question opens on: «Скасувати» (the second) for a removal and for
// something bad that would be turned on, so a double Enter does not confirm it; the yes otherwise.
func askCursor(yes *i18n.Msg) int {
	if yes == i18n.GoRemove || yes == i18n.GoTurnOnBad {
		return 1
	}
	return 0
}

// sameEffect: two plans of one action do the same thing in what the user was asked about.
func sameEffect(a, b *Plan) bool {
	return a.How == b.How && a.Team == b.Team && a.Wider == b.Wider && a.Restart == b.Restart
}

// closeAsk closes the question without a change and puts the cursor back on the first choice.
func (c *card) closeAsk(m *Model) {
	c.ask = nil
	c.n.to(0)
}

// question is what the card asks before a change, and the word of its yes; nil lines: no
// question (a switch in the user's own file).
func (c *card) question(m *Model, app *clients.AppResult, ext *model.Extension, a Action, plan *Plan) ([]Words, *i18n.Msg) {
	name := sanitize.Line(ext.Name)
	appName := app.Spec.Name
	var lines []Words
	if plan.Team {
		lines = append(lines, Text(i18n.AskTeam))
	}
	switch {
	case a == ActionRemove:
		keep := i18n.AskRemoveKeep
		if holdsKeys(ext) {
			keep = i18n.AskRemoveKeys
		}
		lines = append(lines, Text(i18n.AskRemove, i18n.Args{"name": name, "app": appName}), Text(keep))
		return lines, i18n.GoRemove
	case a == ActionTurnOff && plan.How == store.HowTakeOut:
		args := i18n.Args{"name": name, "app": appName}
		if app.Spec.ID == "claude-code" && ext.Kind == model.KindHook {
			lines = append(lines, Text(i18n.AskNoSwitchHook, args))
		} else {
			lines = append(lines, noSwitch(app, ext), Text(i18n.AskTakeOut, args))
		}
		return lines, i18n.GoTurnOff
	case a == ActionTurnOff && plan.How == store.HowMove:
		lines = append(lines, Text(i18n.AskMove, i18n.Args{"name": name, "app": appName}))
		return lines, i18n.GoTurnOff
	}
	there := stayThere(m, ext, a)
	if short := offBadShort(m, app, ext); a == ActionTurnOn && short != nil {
		return append(append(lines, there...), func(loc i18n.Loc) string {
			return loc.T(i18n.AskTurnOnBad, i18n.Args{"short": short(loc)})
		}), i18n.GoTurnOnBad
	}
	if there != nil {
		lines = append(lines, there...)
		if a == ActionTurnOff {
			return lines, i18n.GoTurnOff
		}
		return lines, actionMsg(a)
	}
	switch {
	case plan.Team:
		return lines, actionMsg(a)
	}
	return nil, nil
}

// offBadShort is the short form of the first bad reason of a record that is off, its own or of a
// part of it; nil when there is none.
func offBadShort(m *Model, app *clients.AppResult, ext *model.Extension) Words {
	if !verdict.IsOffBad(app, ext) {
		return nil
	}
	reasons, _ := verdict.Behind(app, ext)
	return func(loc i18n.Loc) string {
		return present.Reason(loc, reasons[0], app.Spec.Name, m.in.Env.Now()).Short
	}
}

// holdsKeys reports an entry whose settings hold a key in the file itself, as the checks read
// it: the copy a removal keeps holds it too.
func holdsKeys(ext *model.Extension) bool {
	return slices.ContainsFunc(ext.Findings, func(f model.Finding) bool {
		return f.ID == checks.SecretPlaintext || f.ID == checks.SecretLooksLike
	})
}

// noSwitch says why an entry is taken out rather than switched off.
func noSwitch(app *clients.AppResult, ext *model.Extension) Words {
	if app.Spec.ID == "claude-code" {
		switch ext.Kind {
		case model.KindLocalServer, model.KindRemoteServer:
			return Text(i18n.AskNoSwitchServer)
		}
	}
	return Text(i18n.AskNoSwitch, i18n.Args{"app": app.Spec.Name})
}

// stayThere are the lines of a switch that does not reach the projects deciding about the
// record themselves: those that keep it on when it is turned off, or off when it is turned on.
// nil when there are none.
func stayThere(m *Model, ext *model.Extension, a Action) []Words {
	var msg *i18n.Msg
	var keepOn bool
	switch a {
	case ActionTurnOff:
		msg, keepOn = i18n.AskStaysOn, true
	case ActionTurnOn:
		msg, keepOn = i18n.AskStaysOff, false
	default:
		return nil
	}
	if !slices.ContainsFunc(ext.ProjectSwitches, func(p model.ProjectSwitch) bool { return p.On == keepOn }) {
		return nil
	}
	e := m.in.Env
	return []Words{
		func(loc i18n.Loc) string {
			return loc.T(msg, i18n.Args{"projects": present.ProjectsSwitched(loc, e, ext, keepOn)})
		},
		Text(i18n.AskChangeThere),
	}
}

func actionMsg(a Action) *i18n.Msg {
	switch a {
	case ActionNarrow:
		return i18n.ActionNarrow
	case ActionTurnOff:
		return i18n.ActionTurnOff
	case ActionTurnOn:
		return i18n.ActionTurnOn
	}
	return i18n.ActionRemove
}

// apply writes a plan; once the new scan is on screen, the card (or, when its record is gone, a
// screen in its place) says what happened. folder is the folder of a narrowing as the user typed
// it.
func (c *card) apply(m *Model, a Action, on extRef, plan *Plan, folder string) tea.Cmd {
	app, ext := c.at(m, on)
	name, appName := sanitize.Line(ext.Name), app.Spec.Name
	demo := m.in.Write.Demo
	return m.write(plan, func(m *Model, err error) {
		if err != nil {
			c.failedAfter(m, a, on, folder, name, plan, err)
			return
		}
		lines := doneLines(m, a, plan, name, folder, demo)
		if c.open(m) {
			c.result, c.resultFail = lines, false
			c.n.cursor = -1
			return
		}
		m.push(newNotice(name, appName, lines))
	})
}

// open reports that the card is still on the stack (its record is in the new scan).
func (c *card) open(m *Model) bool {
	return slices.ContainsFunc(m.stack, func(s screen) bool { return s == screen(c) })
}

// doneLines are the lines after a change: what happened, the restart line, and in the demo
// that nothing was written.
func doneLines(m *Model, a Action, plan *Plan, name, folder string, demo bool) []Words {
	var lines []Words
	switch a {
	case ActionTurnOff:
		// The demo turns nothing off, so its card does not offer to turn it on.
		if !demo && (plan.How == store.HowSwitch || plan.How == store.HowRule) {
			lines = append(lines, Text(i18n.DoneOffHere))
		} else {
			lines = append(lines, Text(i18n.DoneOff))
		}
	case ActionTurnOn:
		lines = append(lines, Text(i18n.DoneOn))
	case ActionRemove:
		lines = append(lines, Text(i18n.DoneRemoved))
	case ActionNarrow:
		shown := folder
		if m.in.Env != nil {
			shown = m.in.Env.TildePath(folder)
		}
		lines = append(lines, Text(i18n.DoneNarrow, i18n.Args{"name": name, "folder": sanitize.Line(shown)}))
	}
	r := restartOf(plan)
	if a == ActionTurnOff || a == ActionRemove {
		r = r.stopping()
	}
	if line := r.line(); line != nil {
		lines = append(lines, line)
	}
	if demo {
		lines = append(lines, Text(i18n.DoneDemo))
	}
	return lines
}

// restart is the app a change asks to restart, whether only to see it (Plan.RestartToSee), and
// whether the change turned something off or took it away (stops).
type restart struct {
	app   model.ClientID
	toSee bool
	stops bool
}

// restartOf is the restart a plan asks for.
func restartOf(p *Plan) restart { return restart{app: p.Restart, toSee: p.RestartToSee} }

// stopping is the restart of a change that turned something off or took it away.
func (r restart) stopping() restart {
	r.stops = true
	return r
}

// line is the restart line for the app that reads the changed file at its start; nil for
// none. After something was turned off or taken away it says that an open app may still run it.
// Otherwise a change of folders only (a skill) says to restart to see it, and a change of
// settings warns that an open app may write its old ones over.
func (r restart) line() Words {
	app := r.app
	if app != "" && r.stops {
		// Claude Code may write its old settings over a change of them, not over a folder.
		if app == "claude-code" && !r.toSee {
			return Text(i18n.RestartStopsClaudeCode)
		}
		return Text(i18n.RestartStops, i18n.Args{"app": present.AppName(app)})
	}
	if app != "" && r.toSee {
		return Text(i18n.RestartSee, i18n.Args{"app": present.AppName(app)})
	}
	switch app {
	case "":
		return nil
	case "claude-desktop":
		return Text(i18n.RestartDesktop)
	case "claude-code":
		return Text(i18n.RestartClaude)
	}
	return Text(i18n.RestartApp, i18n.Args{"app": present.AppName(app)})
}

// failed says why an action could not be planned.
func (c *card) failed(m *Model, a Action, on extRef, folder string, err error) tea.Cmd {
	_, ext := c.at(m, on)
	return c.failedAfter(m, a, on, folder, sanitize.Line(ext.Name), nil, err)
}

// failedAfter says why an action did not happen: the file changed (asks to try again), the entry
// is gone (the list is scanned again), or a line with the cause.
func (c *card) failedAfter(m *Model, a Action, on extRef, folder, name string, was *Plan, err error) tea.Cmd {
	fail, path := failOf(err)
	switch fail {
	case FailChanged, FailBusy, FailHeld:
		lines := []Words{Text(i18n.FailChanged)}
		switch fail {
		case FailBusy:
			lines = []Words{Text(i18n.FailBusy)}
		case FailHeld:
			lines = []Words{Text(i18n.FailHeld)}
			if path != "" {
				lines = append(lines, plain(path))
			}
		}
		c.ask = &cardAsk{action: a, on: on, folder: folder, retry: true, was: was, lines: lines, yes: i18n.GoRetry}
		if c.open(m) {
			c.n.to(0)
		}
		return nil
	case FailGone:
		line := Text(i18n.FailGone, i18n.Args{"name": name})
		return m.refresh(func(m *Model, _ error) {
			if c.open(m) {
				c.result, c.resultFail = []Words{line}, true
				return
			}
			m.flash = line
		})
	}
	c.result, c.resultFail = failLines(fail, path, err), true
	return nil
}

// failLines are the lines of a failure that leaves nothing to answer.
func failLines(fail WriteFail, path string, err error) []Words {
	withPath := func(m *i18n.Msg) []Words {
		if path == "" {
			return []Words{Text(m)}
		}
		return []Words{Text(m), plain(path)}
	}
	switch fail {
	case FailProtected:
		return withPath(i18n.FailProtected)
	case FailLink:
		return withPath(i18n.FailLink)
	case FailUnsafe:
		return []Words{Text(i18n.FailUnsafe)}
	case FailNoFile:
		return []Words{Text(i18n.FailNoFile)}
	case FailConflict, FailBlocked:
		return []Words{Text(i18n.CardFailConflict)}
	case FailUndone:
		return []Words{Text(i18n.CardFailUndone)}
	case FailHistory:
		return []Words{Text(i18n.CardFailHistory)}
	case FailNoCopy:
		return []Words{Text(i18n.HistoryNoCopy)}
	case FailNoFolder:
		return []Words{Text(i18n.NarrowNoFolder, i18n.Args{"folder": sanitize.Line(path)})}
	case FailSame:
		return []Words{Text(i18n.CardFailSame)}
	case FailJail:
		return []Words{Text(i18n.FailJail)}
	}
	if errors.Is(err, env.ErrOutsideJail) {
		return []Words{Text(i18n.FailJail)}
	}
	cause := ""
	if err != nil {
		// The line ends with its own full stop (else a doubled dot shows: "process.. Нічого").
		cause = strings.TrimRight(sanitize.Line(err.Error()), ". ")
	}
	return []Words{Text(i18n.FailOther, i18n.Args{"error": cause})}
}

// plain is a text that is not translated (a path); empty stays empty.
func plain(s string) Words {
	s = sanitize.Line(s)
	return func(i18n.Loc) string { return s }
}

// rebind finds the card's record in a new scan; the actions are read again.
func (c *card) rebind(m *Model, old inventory.Inventory) bool {
	ref, ok := m.findAgain(old, c.ref)
	if !ok {
		return false
	}
	c.ref = ref
	c.acts = nil
	c.confirm = false
	if c.n.cursor >= len(c.choices(m)) {
		c.n.cursor = -1
	}
	return true
}
