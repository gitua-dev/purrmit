package tui

import (
	"errors"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/sanitize"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

type history struct {
	n          nav
	rows       []store.HistoryRow
	unreadable bool
	// noCopy are the rows whose copy turned out gone or damaged: they lose «Повернути».
	noCopy   map[string]bool
	ask      *historyAsk
	result   []Words
	restored bool
}

type historyAsk struct {
	n       nav
	row     store.HistoryRow
	replace bool
	// bad is the reason in the question about something bad; nil for every other question.
	bad Words
	// asked: that question was answered with yes since the press, so it is not asked again.
	asked bool
	undoQuestion
}

// undoQuestion is a question of the history or of Done about one recorded change: the line and
// the two answers in the order drawn, yes being the index of the one that goes on.
type undoQuestion struct {
	line    *i18n.Msg
	answers [2]*i18n.Msg
	yes     int
}

// safe is the answer that changes nothing: the one an undo's question opens on.
func (q undoQuestion) safe() int { return 1 - q.yes }

// undoConflict is what an undo asks when its target changed since the change, by what the
// recorded change was: the undo of an addition takes the thing away, that of an update puts the
// previous release back, that of a switch or of a narrowing puts back only the keys purrmit
// wrote, and any other puts the saved copy in place.
func undoConflict(row store.HistoryRow) undoQuestion {
	switch {
	case row.How == store.HowAdd:
		line := i18n.UndoAddedServer
		if row.Kind == model.KindSkill.Code() {
			line = i18n.UndoAddedSkill
		}
		return undoQuestion{line: line, answers: [2]*i18n.Msg{i18n.GoRemove, i18n.GoCancel}, yes: 0}
	case row.How == store.HowArgs && row.Action == store.ActionInstall:
		return undoQuestion{line: i18n.UndoUpdated, answers: [2]*i18n.Msg{i18n.UndoLeaveAsIs, i18n.UndoPutBack}, yes: 1}
	case undoesOwnKeys(row):
		return undoQuestion{line: i18n.HistoryOwnChange, answers: [2]*i18n.Msg{i18n.HistoryPutBack, i18n.GoCancel}, yes: 0}
	}
	return replaceQuestion
}

// replaces reports an undo that would also take away what the user changed since.
func replaces(err error) bool {
	var we *WriteError
	return errors.As(err, &we) && we.Replaces
}

// replaceQuestion is asked when the undo puts the saved copy in place of what is there now.
var replaceQuestion = undoQuestion{line: i18n.HistoryConflict, answers: [2]*i18n.Msg{i18n.HistoryReplace, i18n.GoCancel}, yes: 0}

// badQuestion is asked before an undo brings back a working thing in which something bad is found.
var badQuestion = undoQuestion{line: i18n.UndoBad, answers: [2]*i18n.Msg{i18n.ConfirmNo, i18n.UndoPutBack}, yes: 1}

// undoesOwnKeys reports a change whose undo writes only what purrmit wrote and leaves the rest
// of the entry as it is now: a switch, a rule of the app's own, the arguments of a narrowing. A
// taken-out entry or a moved folder is put back whole, which would replace what took its place.
func undoesOwnKeys(row store.HistoryRow) bool {
	switch row.How {
	case store.HowSwitch, store.HowRule, store.HowArgs:
		return row.Action == store.ActionOff || row.Action == store.ActionOn || row.Action == store.ActionNarrow
	}
	return false
}

// undoStops reports an undo that turns something off or takes it away: an addition taken back,
// or a turning on taken back.
func undoStops(row store.HistoryRow) bool {
	return row.How == store.HowAdd || row.Action == store.ActionOn
}

func newHistory(m *Model) *history {
	s := &history{}
	s.load(m)
	return s
}

func (s *history) load(m *Model) {
	s.rows, s.unreadable = nil, false
	w := m.in.Write
	if w == nil || w.History == nil {
		return
	}
	rows, err := w.History()
	if err != nil {
		s.unreadable = true
		return
	}
	for i := len(rows) - 1; i >= 0; i-- {
		row := rows[i]
		if row.State != store.StatePending {
			row.Name = sanitize.Line(row.Name)
			s.rows = append(s.rows, row)
		}
	}
}

func (s *history) crumb(m *Model) string { return m.loc.T(i18n.SettingsHistory) }

func (s *history) nav() *nav {
	if s.ask != nil {
		return &s.ask.n
	}
	return &s.n
}

func (s *history) key(m *Model, k tea.KeyPressMsg) (bool, tea.Cmd) {
	switch k.String() {
	case "enter":
		if m.writing() {
			return true, nil
		}
		// Enter acts on the row under the cursor even while a result is shown
		// (after «Повернуто.» it only cleared the message); the next action replaces it.
	case "esc", "left", "backspace", "h":
		if s.ask != nil {
			s.ask = nil
			return true, nil
		}
	}
	return false, nil
}

func (s *history) canRestore(m *Model, row store.HistoryRow) bool {
	return row.State == store.StateDone && row.Copy && !s.noCopy[row.ID] && m.in.Write != nil && m.in.Write.Undo != nil
}

func (s *history) activate(m *Model, i int) tea.Cmd {
	if m.writing() {
		return nil
	}
	if ask := s.ask; ask != nil {
		s.ask = nil
		if i == ask.yes {
			if ask.line == i18n.HistoryOwnChange {
				// «Лише те, що змінив purrmit» was said of the entry as it was when the question
				// opened: what the user changed since may need the other question.
				if _, err := m.in.Write.Undo(ask.row.ID, false); replaces(err) {
					s.failed(m, ask.row, false, ask.asked, err)
					return nil
				}
			}
			return s.undo(m, ask.row, ask.replace, ask.asked)
		}
		return nil
	}
	if i < 0 || i >= len(s.rows) || !s.canRestore(m, s.rows[i]) {
		return nil
	}
	return s.undo(m, s.rows[i], false, false)
}

// undo runs «Повернути» of row. Something bad that would come back to work is asked about before
// anything else; asked is that question answered with yes.
func (s *history) undo(m *Model, row store.HistoryRow, replace, asked bool) tea.Cmd {
	s.result, s.restored = nil, false
	plan, err := m.in.Write.Undo(row.ID, replace)
	if !asked && goesOn(plan, err) {
		if bad := m.badBack(row); bad != nil {
			s.ask = &historyAsk{row: row, replace: replace, bad: bad, asked: true, undoQuestion: badQuestion}
			s.ask.n.to(s.ask.safe())
			return nil
		}
	}
	if err != nil {
		s.failed(m, row, replace, asked, err)
		return nil
	}
	return m.write(plan, func(m *Model, err error) {
		if err != nil {
			s.failed(m, row, replace, asked, err)
			return
		}
		s.reload(m, row.ID)
		s.restored = true
		switch {
		case plan.AlreadyBack && row.How == store.HowAdd:
			s.result = []Words{Text(i18n.HistoryAlreadyGone)}
		case plan.AlreadyBack:
			s.result = []Words{Text(i18n.HistoryAlreadyBack)}
		default:
			done := i18n.HistoryRestored
			if row.How == store.HowAdd {
				done = i18n.UndoneAdd
			}
			s.result = []Words{Text(done)}
			r := restartOf(plan)
			if undoStops(row) {
				r = r.stopping()
			}
			if line := r.line(); line != nil {
				s.result = append(s.result, line)
			}
		}
		if m.in.Write.Demo {
			s.result = append(s.result, Text(i18n.DoneDemo))
		}
	})
}

// goesOn reports an undo that writes something, now or after one more answer of the user.
func goesOn(plan *Plan, err error) bool {
	if err == nil {
		return !plan.AlreadyBack
	}
	switch fail, _ := failOf(err); fail {
	case FailConflict, FailChanged, FailBusy, FailHeld:
		return true
	}
	return false
}

// badBack is the short form of the first bad reason of the working thing an undo of row brings
// back, as the lists and the checks have it now; nil when there is none.
func (m *Model) badBack(row store.HistoryRow) Words {
	if undoStops(row) || row.FromOff {
		return nil
	}
	a := slices.IndexFunc(m.inv.Apps, func(app clients.AppResult) bool { return string(app.Spec.ID) == row.App })
	if a < 0 {
		return nil
	}
	app := &m.inv.Apps[a]
	var reasons []model.Reason
	if ext := m.recordOff(app, row); ext != nil {
		reasons, _ = verdict.Behind(app, ext)
	} else if m.in.Write.Back != nil {
		back := m.in.Write.Back(row)
		if back == nil {
			return nil
		}
		// The answers of the lookups are kept by the place of an app in the scan.
		apps := make([]clients.AppResult, len(m.inv.Apps))
		apps[a].Extensions = []model.Extension{*back}
		check.Apply(apps, m.lookups)
		if j := verdict.Check(&apps[a].Extensions[0]); !j.Off {
			reasons = j.Reasons
		}
	}
	for _, r := range reasons {
		if r.Verdict == model.VerdictBad {
			return func(loc i18n.Loc) string { return present.Reason(loc, r, app.Spec.Name, m.in.Env.Now()).Short }
		}
	}
	return nil
}

// recordOff is the record of the scan an undo of row turns on again: the one purrmit took out, or the
// one it switched off. nil for any other change: what comes back is then not what the scan has.
func (m *Model) recordOff(app *clients.AppResult, row store.HistoryRow) *model.Extension {
	for i := range app.Extensions {
		ext := &app.Extensions[i]
		switch {
		case m.in.Write.Back == nil:
			if ext.Kind.Code() == row.Kind && ext.Name == row.Name {
				return ext
			}
		case row.Action != store.ActionOff:
		case row.How == store.HowTakeOut || row.How == store.HowMove:
			if ext.TakenOut == row.ID {
				return ext
			}
		case row.Ext != "" && ext.ID == row.Ext:
			return ext
		}
	}
	return nil
}

// reload keeps the selected change when it is still listed and shows the result above the rows.
func (s *history) reload(m *Model, id string) {
	s.load(m)
	for i, row := range s.rows {
		if row.ID == id {
			s.n.cursor = i
			break
		}
	}
	s.showResult()
}

func (s *history) showResult() {
	s.n.scroll, s.n.follow = 0, false
}

func (s *history) failed(m *Model, row store.HistoryRow, replace, asked bool, err error) {
	fail, path := failOf(err)
	switch fail {
	case FailConflict:
		s.ask = &historyAsk{row: row, replace: true, asked: asked, undoQuestion: undoConflict(row)}
		if replaces(err) && undoesOwnKeys(row) {
			s.ask.undoQuestion = replaceQuestion
		}
		s.ask.n.to(s.ask.safe())
	case FailChanged, FailBusy, FailHeld:
		// A retry reads the files again: an earlier «Замінити» was about what was there then, so
		// a conflict found now is asked about again.
		line := i18n.FailChanged
		switch fail {
		case FailBusy:
			line = i18n.FailBusy
		case FailHeld:
			line = i18n.FailHeld
		}
		s.ask = &historyAsk{row: row, asked: asked, undoQuestion: undoQuestion{line: line, answers: [2]*i18n.Msg{i18n.GoRetry, i18n.GoCancel}}}
	case FailNoCopy:
		if s.noCopy == nil {
			s.noCopy = map[string]bool{}
		}
		s.noCopy[row.ID] = true
		s.result = []Words{Text(i18n.HistoryNoCopy)}
	case FailBlocked:
		s.result = []Words{Text(i18n.HistoryBlocked, s.nameArgs(m, row))}
	case FailUndone:
		s.reload(m, row.ID)
		s.result = []Words{Text(i18n.HistoryAlready)}
	case FailHistory:
		s.rows, s.unreadable = nil, true
	default:
		s.result = failLines(fail, path, err)
	}
	if s.ask == nil {
		s.showResult()
	}
}

func (s *history) nameArgs(m *Model, row store.HistoryRow) i18n.Args {
	return i18n.Args{"name": m.th.truncate(row.Name, min(m.contentWidth(), textWidthMax)-2)}
}

func (s *history) render(m *Model) page {
	loc, th := m.loc, m.th
	width := m.contentWidth()
	pg := page{keys: []hint{{keyArrows, i18n.KeySelect}, {keyEnter, i18n.KeyRun}, {keyEsc, i18n.KeyBack}}}
	pg.add(wrap(th.paint(stDim, loc.T(i18n.HistoryCopies)), width)...)
	pg.add("")
	if ask := s.ask; ask != nil {
		args := s.nameArgs(m, ask.row)
		if ask.bad != nil {
			args["short"] = ask.bad(loc)
		}
		if text := loc.T(ask.line, args); ask.line == i18n.UndoBad {
			pg.add(th.badAsk(text, width)...)
		} else {
			pg.add(wrap(th.paint(stLook, text), width)...)
		}
		for i, answer := range ask.answers {
			pg.item(m.button(loc.T(answer), ask.n.cursor == i))
		}
		pg.add("")
	}
	for i, line := range s.result {
		text := line(loc)
		if i == 0 {
			style := stLook
			if s.restored {
				style = stOK
			}
			text = th.paint(style, text)
		}
		pg.add(wrap(text, width)...)
	}
	if len(s.result) > 0 {
		pg.add("")
	}
	switch {
	case s.unreadable:
		pg.add(wrap(loc.T(i18n.HistoryReadError), width)...)
	case len(s.rows) == 0:
		pg.add(loc.T(i18n.HistoryEmpty))
	default:
		s.renderRows(m, &pg)
	}
	return pg
}

func (s *history) renderRows(m *Model, pg *page) {
	now := m.scannedAt
	if m.in.Env != nil {
		now = m.in.Env.Now()
	}
	dateWidth := 0
	dates := make([]string, len(s.rows))
	for i, row := range s.rows {
		dates[i] = present.Date(m.loc, row.Time, now)
		dateWidth = max(dateWidth, present.Width(dates[i]))
	}
	for i, row := range s.rows {
		date := m.th.pad(dates[i], dateWidth)
		right := s.rowRight(m, row, now)
		gap := "   "
		width := m.contentWidth() - 2
		whatWidth := width - dateWidth - len(gap)
		if right != "" {
			rightWidth := present.Width(right)
			whatWidth -= len(gap) + rightWidth
			// Use less spacing when it lets the whole name fit on one line.
			compactWidth := width - present.Width(dates[i]) - rightWidth - 2
			if fullWidth := present.Width(historyWhat(m, row, width)); fullWidth > whatWidth && fullWidth <= compactWidth {
				date, gap, whatWidth = dates[i], " ", compactWidth
			}
			right = gap + right
		}
		what := historyWhat(m, row, whatWidth)
		line := date + gap + m.th.pad(what, whatWidth)
		if s.ask == nil {
			pg.item(m.button(line, i == s.n.cursor) + right)
		} else {
			pg.add("  " + line + right)
		}
	}
}

func (s *history) rowRight(m *Model, row store.HistoryRow, now time.Time) string {
	if s.canRestore(m, row) {
		return m.loc.T(i18n.HistoryRestore)
	}
	if row.State == store.StateUndone {
		when := ""
		if row.UndoneAt != nil {
			when = present.Date(m.loc, *row.UndoneAt, now)
		}
		label := strings.TrimSpace(m.loc.T(i18n.HistoryUndone, i18n.Args{"when": when}))
		return m.th.paint(stDim, label)
	}
	if s.noCopy[row.ID] {
		return m.th.paint(stDim, m.loc.T(i18n.HistoryGone))
	}
	return ""
}

func historyWhat(m *Model, row store.HistoryRow, width int) string {
	app := sanitize.Line(present.AppName(model.ClientID(row.App)))
	var msg *i18n.Msg
	switch row.Action {
	case store.ActionOff:
		msg = i18n.HistoryOff
	case store.ActionOn:
		msg = i18n.HistoryOn
	case store.ActionRemove:
		msg = i18n.HistoryRemoved
	case store.ActionNarrow:
		msg = i18n.HistoryNarrowed
	case store.ActionInstall:
		// One row per app of an install; «Повернути» takes it out of that app.
		msg = i18n.HistoryInstalled
	default:
		return plain(row.Name)(m.loc)
	}
	args := i18n.Args{"name": "", "app": app}
	if row.Action == store.ActionNarrow && row.Folder != "" {
		// The folder is cut in the middle, the name keeps what is left.
		msg = i18n.HistoryNarrowedTo
		args["folder"] = ""
		room := width - present.Width(m.loc.T(msg, args))
		name := sanitize.Line(row.Name)
		args["folder"] = m.th.midCut(sanitize.Line(row.Folder), max(room-min(present.Width(name), room/2), 1))
	}
	fixedWidth := present.Width(m.loc.T(msg, args))
	args["name"] = m.th.truncate(row.Name, width-fixedWidth)
	return m.loc.T(msg, args)
}
