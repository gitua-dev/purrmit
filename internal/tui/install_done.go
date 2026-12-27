package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/sanitize"
	"github.com/gitua-dev/purrmit/internal/store"
)

// Done of an install. It opens with the plans of Prepare
// and writes them one after another through Model.writeAll (one scan after the last); a failed app
// does not stop the others. Then it says where the thing stands, its access and release, the restart line of each app written, the keys left unset and what failed, and
// offers «Скасувати встановлення» and «Спробувати ще для …». The undo plans Writer.Undo of every
// row of the install, newest first, written the same way.
//
// The values typed in the key step are in choice only: kept while a retry is offered (it plans
// with the same answers), dropped once none is, and when Done is left.

type doneScreen struct {
	n      nav
	check  *checkScreen
	choice InstallChoice
	// replace are the apps whose entry was another release: their own variables stay.
	replace map[model.ClientID]bool
	// given are the names of the variables a value was typed for (never a value).
	given map[string]bool
	// bound are the rows of step 2 the user ticked, by app: an app is written only while its
	// row reads the same.
	bound map[model.ClientID]boundRow
	order []model.ClientID
	// pending are the plans left to write; busy is set while a write, a scan or an undo runs.
	pending []InstallApp
	busy    bool
	// writing are the names of the apps being written to.
	writing []string
	written []installedApp
	failed  []failedApp

	// The undo: started once «Скасувати встановлення» was chosen; rows are the rows left, ask the
	// row whose entry changed since (the question is open), forced the rows the user said to remove
	// anyway; undone once it is through.
	undoing, undone bool
	rows            []store.HistoryRow
	ask             *store.HistoryRow
	forced          map[string]bool
	kept            []failedApp
	restarts        []restart
	// back are the apps whose rows the undo put back, in the order it did.
	back []model.ClientID
}

// boundRow is what a row of step 2 said: the state, the name, the release replaced and the
// record, by ID (a record of an older scan is not kept).
type boundRow struct {
	state  InstallState
	name   string
	was    string
	record string
}

func boundOf(t InstallTarget) boundRow {
	b := boundRow{state: t.State, name: t.Name, was: t.Was}
	if t.Record != nil {
		b.record = t.Record.ID
	}
	return b
}

// installedApp is an app the install was written to.
type installedApp struct {
	app     model.ClientID
	name    string
	restart restart
}

// failedApp is an app the install (or its undo) did not reach, with the lines that say why; row
// is the history row an undo did not undo.
type failedApp struct {
	app   model.ClientID
	fail  WriteFail
	lines []Words
	row   *store.HistoryRow
}

// retryable: the write can simply be tried again (changed, busy, held).
func (f failedApp) retryable() bool {
	return f.fail == FailChanged || f.fail == FailBusy || f.fail == FailHeld
}

func newDone(s *checkScreen, c InstallChoice, ticked []InstallTarget, plans []InstallApp) *doneScreen {
	d := &doneScreen{
		check: s, choice: c, pending: plans, busy: true, replace: map[model.ClientID]bool{},
		given: map[string]bool{}, bound: map[model.ClientID]boundRow{},
	}
	for name, v := range c.Values {
		d.given[name] = v != ""
	}
	for _, t := range ticked {
		d.replace[t.App] = t.State == InstallReplace
		d.bound[t.App] = boundOf(t)
		d.order = append(d.order, t.App)
	}
	return d
}

// bind scans again and plans the apps whose row still reads as in step 2; an app whose
// row changed is not written and says so. Then the plans are written.
func (d *doneScreen) bind(m *Model) tea.Cmd {
	in := m.in.Write.Install
	r := d.check.flow.report
	apps := d.order
	cmd := m.refresh(func(m *Model, _ error) {
		ticked := d.fresh(m, apps)
		if len(ticked) == 0 {
			d.finish()
			return
		}
		inst, err := in.Prepare(r, d.choice, ticked)
		if err == nil && inst == nil {
			err = &WriteError{Fail: FailOther}
		}
		if err != nil {
			for _, t := range ticked {
				d.fail(t.App, err)
			}
			d.finish()
			return
		}
		d.choice.ID = inst.ID
		d.pending = inst.Apps
		m.then = d.next(m)
	})
	if cmd == nil {
		for _, a := range apps {
			d.fail(a, &WriteError{Fail: FailBusy})
		}
		d.finish()
	}
	return cmd
}

// fresh reads step 2 again for apps from the scan just made and returns the rows that still read
// as the user ticked them; every other app is failed with the reason.
func (d *doneScreen) fresh(m *Model, apps []model.ClientID) []InstallTarget {
	f := d.check.flow
	now := m.in.Write.Install.Targets(f.report, f.choice(), m.inv.Apps)
	var out []InstallTarget
	for _, app := range apps {
		i := slices.IndexFunc(now, func(t InstallTarget) bool { return t.App == app })
		switch {
		case i < 0:
			d.fail(app, &WriteError{Fail: FailMoved})
		case now[i].Fail != nil:
			d.fail(app, now[i].Fail)
		case boundOf(now[i]) != d.bound[app] || !now[i].Tickable():
			d.fail(app, &WriteError{Fail: FailMoved})
		default:
			out = append(out, now[i])
		}
	}
	return out
}

func (d *doneScreen) nav() *nav { return &d.n }

func (d *doneScreen) crumb(m *Model) string { return m.loc.T(i18n.InstallCrumb) }

// next writes the plans, one after another with one scan after the last; then the install is
// through.
func (d *doneScreen) next(m *Model) tea.Cmd {
	var apps []InstallApp
	var plans []*Plan
	d.writing = nil
	for _, a := range d.pending {
		if a.Err != nil || a.Plan == nil {
			d.fail(a.App, a.Err)
			continue
		}
		apps, plans = append(apps, a), append(plans, a.Plan)
		d.writing = append(d.writing, present.AppName(a.App))
	}
	d.pending = nil
	if len(plans) > 0 {
		cmd := m.writeAll(plans, func(_ *Model, errs []error) {
			for i, a := range apps {
				if errs[i] != nil {
					d.fail(a.App, errs[i])
				} else {
					d.ok(a.App, a.Name, restartOf(a.Plan))
				}
			}
			d.finish()
		})
		if cmd != nil {
			return cmd
		}
		for _, a := range apps {
			d.fail(a.App, &WriteError{Fail: FailBusy})
		}
	}
	d.finish()
	return nil
}

func (d *doneScreen) ok(app model.ClientID, name string, restart restart) {
	d.failed = slices.DeleteFunc(d.failed, func(f failedApp) bool { return f.app == app })
	d.written = slices.DeleteFunc(d.written, func(w installedApp) bool { return w.app == app })
	d.written = append(d.written, installedApp{app: app, name: name, restart: restart})
}

func (d *doneScreen) fail(app model.ClientID, err error) {
	if err == nil {
		err = &WriteError{Fail: FailOther}
	}
	f, path := failOf(err)
	d.failed = slices.DeleteFunc(d.failed, func(x failedApp) bool { return x.app == app })
	d.failed = append(d.failed, failedApp{app: app, fail: f, lines: writeFailLines(f, path, err)})
}

// writeFailLines say why a write did not happen, in the words the card uses: the
// states a card answers with «Спробувати ще» (changed, busy, held, with the file) included.
func writeFailLines(f WriteFail, path string, err error) []Words {
	var lines []Words
	switch f {
	case FailChanged:
		lines = []Words{Text(i18n.FailChanged)}
	case FailBusy:
		lines = []Words{Text(i18n.FailBusy)}
	case FailHeld:
		lines = []Words{Text(i18n.FailHeld)}
		if path != "" {
			lines = append(lines, plain(path))
		}
	case FailExists:
		lines = []Words{Text(i18n.InstallFailExists)}
	case FailMoved:
		lines = []Words{Text(i18n.InstallMoved)}
	case FailCmdChars:
		lines = []Words{Text(i18n.InstallFailCmdChars)}
	default:
		lines = failLines(f, path, err)
	}
	return lines
}

// finish ends the writes: the typed values stay only while a retry is offered.
func (d *doneScreen) finish() {
	d.busy = false
	d.pending = nil
	if !slices.ContainsFunc(d.failed, failedApp.retryable) {
		d.dropValues()
	}
	d.n.to(0)
}

// dropValues forgets every value typed in the key step.
func (d *doneScreen) dropValues() {
	clear(d.choice.Values)
	d.choice.Values = nil
}

// leave goes home and drops the values and plans of the install.
func (d *doneScreen) leave(m *Model) {
	d.dropValues()
	d.pending = nil
	m.toHome()
}

// The choices of Done.
type doneChoice struct {
	what  int
	app   model.ClientID
	label Words
}

const (
	doneHome = iota
	doneUndo
	doneRetry
	doneKeep
	doneRemove
	doneUndoRetry
)

func (d *doneScreen) choices() []doneChoice {
	switch {
	case d.busy:
		return nil
	case d.ask != nil:
		q := undoConflict(*d.ask)
		out := make([]doneChoice, len(q.answers))
		for i, answer := range q.answers {
			what := doneKeep
			if i == q.yes {
				what = doneRemove
			}
			out[i] = doneChoice{what: what, label: Text(answer)}
		}
		return out
	case d.undoing || d.undone:
		out := []doneChoice{{what: doneHome, label: Text(i18n.CheckToHome)}}
		for _, k := range d.kept {
			if k.row != nil && k.retryable() {
				out = append(out, doneChoice{what: doneUndoRetry, app: k.app, label: Text(i18n.InstallRetryFor, i18n.Args{"app": present.AppName(k.app)})})
			}
		}
		return out
	}
	out := []doneChoice{{what: doneHome, label: Text(i18n.CheckToHome)}}
	if len(d.written) > 0 {
		out = append(out, doneChoice{what: doneUndo, label: Text(i18n.InstallUndo)})
	}
	for _, f := range d.failed {
		if f.retryable() {
			out = append(out, doneChoice{what: doneRetry, app: f.app, label: Text(i18n.InstallRetryFor, i18n.Args{"app": present.AppName(f.app)})})
		}
	}
	return out
}

func (d *doneScreen) key(m *Model, k tea.KeyPressMsg) (bool, tea.Cmd) {
	if d.busy || m.writing() {
		// Keys wait while a write runs, as on a card.
		return true, nil
	}
	switch k.String() {
	case "esc", "left", "h", "backspace":
		if d.ask != nil {
			return true, d.answer(m, false)
		}
		d.leave(m)
		return true, nil
	}
	return false, nil
}

func (d *doneScreen) activate(m *Model, i int) tea.Cmd {
	ch := d.choices()
	if d.busy || m.writing() || i < 0 || i >= len(ch) {
		return nil
	}
	switch c := ch[i]; c.what {
	case doneHome:
		d.leave(m)
	case doneUndo:
		return d.undo(m)
	case doneRetry:
		return d.retry(m, c.app)
	case doneKeep:
		return d.answer(m, false)
	case doneRemove:
		return d.answer(m, true)
	case doneUndoRetry:
		return d.undoRetry(m, c.app)
	}
	return nil
}

// retry scans again and, when the app's row of step 2 still reads as the user ticked it,
// plans it with the same answers under the same install and writes it; Done is drawn
// again.
func (d *doneScreen) retry(m *Model, app model.ClientID) tea.Cmd {
	in := m.in.Write.Install
	r := d.check.flow.report
	d.busy = true
	return m.refresh(func(m *Model, _ error) {
		ticked := d.fresh(m, []model.ClientID{app})
		if len(ticked) == 0 {
			d.finish()
			return
		}
		inst, err := in.Prepare(r, d.choice, ticked)
		switch {
		case err != nil:
			d.fail(app, err)
		case inst != nil:
			d.pending = inst.Apps
			m.then = d.next(m)
			return
		}
		d.finish()
	})
}

// undo is «Скасувати встановлення»: the install's rows, newest first, each undone in turn.
func (d *doneScreen) undo(m *Model) tea.Cmd {
	d.dropValues()
	d.undoing, d.busy = true, true
	d.forced = map[string]bool{}
	rows, err := m.in.Write.Install.Rows(d.choice.ID)
	if err != nil {
		fail, path := failOf(err)
		d.kept = append(d.kept, failedApp{fail: fail, lines: writeFailLines(fail, path, err)})
		d.endUndo()
		return nil
	}
	d.rows = rows
	return d.undoNext(m)
}

func (d *doneScreen) undoNext(m *Model) tea.Cmd {
	for len(d.rows) > 0 {
		row := d.rows[0]
		plan, err := m.in.Write.Undo(row.ID, d.forced[row.ID])
		if err == nil {
			cmd := m.write(plan, func(m *Model, err error) {
				if err != nil {
					if d.undoFailed(row, err) {
						return
					}
				} else {
					d.rows = d.rows[1:]
					if app := model.ClientID(row.App); !slices.Contains(d.back, app) {
						d.back = append(d.back, app)
					}
					r := restartOf(plan)
					if undoStops(row) {
						r = r.stopping()
					}
					if r.app != "" && !slices.Contains(d.restarts, r) {
						d.restarts = append(d.restarts, r)
					}
				}
				m.then = d.undoNext(m)
			})
			if cmd != nil {
				return cmd
			}
			err = &WriteError{Fail: FailBusy}
		}
		if d.undoFailed(row, err) {
			return nil
		}
	}
	d.endUndo()
	return nil
}

// undoFailed takes a failure of a row's undo. A conflict asks what undoConflict words for the row
// (true: the row waits for the answer); a row already undone counts as gone; any other failure keeps the app.
func (d *doneScreen) undoFailed(row store.HistoryRow, err error) bool {
	fail, path := failOf(err)
	switch {
	case fail == FailConflict && !d.forced[row.ID]:
		d.ask = &row
		d.busy = false
		d.n.to(undoConflict(row).safe())
		return true
	case fail == FailUndone:
	default:
		d.kept = append(d.kept, failedApp{app: model.ClientID(row.App), fail: fail, lines: writeFailLines(fail, path, err), row: &row})
	}
	d.rows = d.rows[1:]
	return false
}

// undoRetry undoes again the row of app that a changed, busy or held file kept.
func (d *doneScreen) undoRetry(m *Model, app model.ClientID) tea.Cmd {
	i := slices.IndexFunc(d.kept, func(k failedApp) bool { return k.app == app && k.row != nil })
	if i < 0 {
		return nil
	}
	row := *d.kept[i].row
	d.kept = slices.Delete(d.kept, i, i+1)
	d.undone, d.undoing, d.busy = false, true, true
	d.rows = []store.HistoryRow{row}
	return d.undoNext(m)
}

// answer is the answer to the question of a row whose entry changed since: remove goes on with
// its undo, otherwise the row is left as it is.
func (d *doneScreen) answer(m *Model, remove bool) tea.Cmd {
	row := d.ask
	d.ask = nil
	d.busy = true
	if remove {
		d.forced[row.ID] = true
		return d.undoNext(m)
	}
	q := undoConflict(*row)
	kept := func(loc i18n.Loc) string {
		return loc.T(i18n.InstallUndoKeptAnswer, i18n.Args{"answer": loc.T(q.answers[q.safe()])})
	}
	d.kept = append(d.kept, failedApp{app: model.ClientID(row.App), lines: []Words{kept}})
	d.rows = d.rows[1:]
	return d.undoNext(m)
}

func (d *doneScreen) endUndo() {
	d.busy, d.undone = false, true
	d.rows = nil
	d.n.to(0)
}

func (d *doneScreen) render(m *Model) page {
	loc, th := m.loc, m.th
	tw := min(m.contentWidth(), textWidthMax)
	pg := page{keys: []hint{
		{keyArrows, i18n.KeySelect}, {keyEnter, i18n.KeyConfirm}, {keyEsc, i18n.KeyToHome}, {"q", i18n.KeyQuit},
	}}
	para := func(lines ...string) {
		for _, l := range lines {
			pg.add(wrap(l, tw)...)
		}
	}
	switch {
	case d.ask != nil:
		pg.keys = []hint{{keyArrows, i18n.KeySelect}, {keyEnter, i18n.KeyConfirm}, {keyEsc, i18n.KeyBack}}
		pg.add(wrap(th.paint(stLook, loc.T(undoConflict(*d.ask).line, i18n.Args{"name": sanitize.Line(d.ask.Name)})), tw)...)
		pg.add("")
	case d.busy && d.undoing:
		pg.keys = nil
		pg.add(th.paint(stDim, loc.T(i18n.InstallUndoing)))
		return pg
	case d.busy:
		pg.keys = nil
		pg.add(th.paint(stDim, m.waitLine(d.writing)))
		return pg
	case d.undone:
		d.renderUndone(m, &pg, tw)
	default:
		d.renderDone(m, &pg, tw, para)
	}
	start := len(pg.body)
	for i, c := range d.choices() {
		pg.item(m.button(th.truncate(c.label(loc), max(tw-2, 1)), i == d.n.cursor))
	}
	pg.tail = len(pg.body) - start
	return pg
}

// renderDone is the result of the writes.
func (d *doneScreen) renderDone(m *Model, pg *page, tw int, para func(...string)) {
	loc, th := m.loc, m.th
	f := d.check.flow
	r := f.report
	name := sanitize.Line(f.offer.Name)
	if len(d.written) == 0 {
		pg.add(th.paint(stBold, loc.T(i18n.InstallDoneNone)), "")
	} else {
		pg.add(th.paint(stOK, loc.T(i18n.InstallDone)), "")
		var apps []string
		for _, w := range d.written {
			apps = append(apps, present.AppName(w.app))
		}
		para(loc.T(i18n.InstallIn, i18n.Args{"name": name, "apps": present.JoinAnd(loc, apps)}))
		for _, w := range d.written {
			if w.name != "" && w.name != f.offer.Name {
				para(loc.T(i18n.InstallNamedIn, i18n.Args{"app": present.AppName(w.app), "name": sanitize.Line(w.name)}))
			}
		}
		var about []string
		if r.Ext.Kind != model.KindSkill && (f.folder != "" || f.home) {
			about = append(about, d.accessLines(m)...)
		}
		switch {
		case r.Package != nil && r.Package.Version != "":
			about = append(about, loc.T(i18n.InstallPinned, i18n.Args{"version": sanitize.Line(r.Package.Version)}))
		case shortCommit(r.Commit) != "":
			about = append(about, loc.T(i18n.InstallCommitDone, i18n.Args{"commit": shortCommit(r.Commit)}))
		}
		if len(about) > 0 {
			para(joinSpace(about))
		}
		var restarts []restart
		for _, w := range d.written {
			if w.restart.app != "" && !slices.Contains(restarts, w.restart) {
				restarts = append(restarts, w.restart)
			}
		}
		for _, a := range restarts {
			para(a.line()(loc))
		}
		for _, k := range d.unsetKeys(f) {
			msg := i18n.InstallVarUnset
			if k.Secret {
				msg = i18n.InstallKeyUnset
			}
			para(loc.T(msg, i18n.Args{"key": sanitize.Line(k.Name), "name": name}))
		}
	}
	for _, fa := range d.failed {
		pg.add("")
		para(th.paint(stLook, loc.T(i18n.InstallFailedIn, i18n.Args{"app": present.AppName(fa.app)})))
		for _, l := range fa.lines {
			para(l(loc))
		}
	}
	if m.in.Write.Demo {
		pg.add("")
		para(th.paint(stDim, loc.T(i18n.DoneDemo)))
	}
	pg.add("")
}

// accessLines say what folder the server reaches: the chosen one in the apps that got a
// new entry; an entry that was replaced keeps its own folders, and the line says so by app.
func (d *doneScreen) accessLines(m *Model) []string {
	loc, f := m.loc, d.check.flow
	var added, kept []string
	for _, w := range d.written {
		if d.replace[w.app] {
			kept = append(kept, present.AppName(w.app))
		} else {
			added = append(added, present.AppName(w.app))
		}
	}
	var out []string
	switch {
	case len(added) > 0 && len(kept) == 0 && f.folder != "":
		out = append(out, loc.T(i18n.InstallAccessFolder, i18n.Args{"folder": m.tilde(f.folder)}))
	case len(added) > 0 && len(kept) == 0:
		out = append(out, loc.T(i18n.InstallAccessHome))
	case len(added) > 0 && f.folder != "":
		out = append(out, loc.T(i18n.InstallAccessFolderIn, i18n.Args{"apps": present.JoinAnd(loc, added), "folder": m.tilde(f.folder)}))
	case len(added) > 0:
		out = append(out, loc.T(i18n.InstallAccessHomeIn, i18n.Args{"apps": present.JoinAnd(loc, added)}))
	}
	if len(kept) > 0 {
		out = append(out, loc.T(i18n.InstallAccessKept, i18n.Args{"apps": present.JoinAnd(loc, kept)}))
	}
	return out
}

// unsetKeys are the required variables no value was given for, that an app written needs in its
// entry: a key in an app that keeps it in its file, a plain variable in any new entry.
func (d *doneScreen) unsetKeys(f *installFlow) []check.Key {
	var out []check.Key
	for _, k := range f.offer.Keys {
		if !k.Required || d.given[k.Name] {
			continue
		}
		for _, w := range d.written {
			if !d.replace[w.app] && (!k.Secret || w.app != appVSCode) {
				out = append(out, k)
				break
			}
		}
	}
	return out
}

// renderUndone is the result of «Скасувати встановлення».
func (d *doneScreen) renderUndone(m *Model, pg *page, tw int) {
	loc, th := m.loc, m.th
	if len(d.kept) == 0 {
		for i, l := range d.undoneLines(loc) {
			if i == 0 {
				l = th.paint(stOK, l)
			}
			pg.add(wrap(l, tw)...)
		}
	}
	for i, k := range d.kept {
		if i > 0 {
			pg.add("")
		}
		if k.app != "" {
			pg.add(wrap(th.paint(stLook, loc.T(i18n.InstallUndoKept, i18n.Args{"app": present.AppName(k.app)})), tw)...)
		}
		for _, l := range k.lines {
			pg.add(wrap(l(loc), tw)...)
		}
	}
	for _, a := range d.restarts {
		pg.add(wrap(a.line()(loc), tw)...)
	}
	if m.in.Write.Demo {
		pg.add("")
		pg.add(wrap(th.paint(stDim, loc.T(i18n.DoneDemo)), tw)...)
	}
	pg.add("")
}

// undoneLines say what the undo left: «Нічого не лишилось» when every app had a new entry; when it
// replaced another release somewhere, that the old release is back there (never "nothing was left" while the old release is
// back). The release is the one step 2 said it replaced.
func (d *doneScreen) undoneLines(loc i18n.Loc) []string {
	var back []string
	for _, app := range d.back {
		if !d.replace[app] {
			continue
		}
		args := i18n.Args{"app": present.AppName(app), "version": sanitize.Line(d.bound[app].was)}
		if args["version"] == "" {
			back = append(back, loc.T(i18n.InstallUndoneEntry, args))
			continue
		}
		back = append(back, loc.T(i18n.InstallUndoneVersion, args))
	}
	if len(back) == 0 {
		return []string{loc.T(i18n.InstallUndone)}
	}
	return append([]string{loc.T(i18n.InstallUndoneShort)}, back...)
}

// joinSpace joins sentences into one paragraph.
func joinSpace(s []string) string {
	out := ""
	for i, x := range s {
		if i > 0 {
			out += " "
		}
		out += x
	}
	return out
}
