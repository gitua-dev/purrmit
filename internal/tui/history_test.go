package tui_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/demo"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
)

type undoCall struct {
	id      string
	replace bool
}

type undoStep struct {
	planErr, applyErr error
}

// historyWriter keeps history metadata in memory and records planning and applying separately.
type historyWriter struct {
	rows    []store.HistoryRow
	readErr error
	steps   []undoStep
	reads   int
	calls   []undoCall
	applies int
}

func historyRows() []store.HistoryRow {
	now := envtest.FixedNow
	yesterday := now.Add(-24*time.Hour - 4*time.Hour - 53*time.Minute)
	restored := yesterday.Add(time.Hour)
	return []store.HistoryRow{
		{ID: "old", Time: yesterday, App: "codex", Name: "github", Action: store.ActionOff,
			State: store.StateUndone, Copy: true, UndoneAt: &restored},
		{ID: "new", Time: now, App: "claude-desktop", Name: "filesystem", Action: store.ActionRemove,
			State: store.StateDone, Copy: true},
	}
}

func (w *historyWriter) seam() *tui.Writer {
	return &tui.Writer{
		History: func() ([]store.HistoryRow, error) {
			w.reads++
			return w.rows, w.readErr
		},
		Undo: func(id string, replace bool) (*tui.Plan, error) {
			var step undoStep
			if len(w.calls) < len(w.steps) {
				step = w.steps[len(w.calls)]
			}
			w.calls = append(w.calls, undoCall{id, replace})
			if step.planErr != nil {
				return nil, step.planErr
			}
			return &tui.Plan{Restart: "claude-desktop", Apply: func() error {
				w.applies++
				if step.applyErr != nil {
					return step.applyErr
				}
				for i := range w.rows {
					if w.rows[i].ID == id {
						now := envtest.FixedNow
						w.rows[i].State, w.rows[i].UndoneAt = store.StateUndone, &now
					}
				}
				return nil
			}}, nil
		},
	}
}

func startHistory(t *testing.T, w *historyWriter, lang string, size [2]int) *tui.Model {
	t.Helper()
	in := tui.Input{
		Env: envtest.Home(t, "empty"), Language: lang, Color: true, Version: "test",
		Settings: store.Defaults(),
		Load:     func(func(clients.AppResult)) inventory.Inventory { return inventory.Inventory{} },
	}
	if w != nil {
		in.Write = w.seam()
	}
	m := start(t, in, size[0], size[1])
	open(tui.ScreenSettings, "")(t, m)
	open(tui.ScreenHistory, "")(t, m)
	return m
}

func TestGoldenHistory(t *testing.T) {
	for _, lang := range []string{"uk", "en"} {
		for _, size := range [][2]int{{120, 36}, {80, 24}} {
			for _, state := range []string{"list", "empty", "unreadable", "replace", "own-change", "restored"} {
				t.Run(lang+"/"+sizeName(size)+"/"+state, func(t *testing.T) {
					w := &historyWriter{rows: historyRows()}
					switch state {
					case "empty":
						w.rows = nil
					case "unreadable":
						w.readErr = errors.New("unreadable history")
					case "own-change":
						w.rows[1].Action, w.rows[1].How = store.ActionOff, store.HowSwitch
						w.steps = []undoStep{{planErr: &tui.WriteError{Fail: tui.FailConflict}}}
					case "replace":
						w.steps = []undoStep{{planErr: &tui.WriteError{Fail: tui.FailConflict}}}
					}
					m := startHistory(t, w, lang, size)
					if state == "replace" || state == "own-change" || state == "restored" {
						drive(m, m.Send(key("enter")), 3)
					}
					envtest.AssertNoSecrets(t, state, m.Frame())
					goldenFrame(t, plain(m))
				})
			}
		}
	}
}

func TestHistoryRestore(t *testing.T) {
	w := &historyWriter{rows: historyRows()}
	m := startHistory(t, w, "uk", [2]int{80, 24})
	cmd := m.Send(key("enter"))
	if !slices.Equal(w.calls, []undoCall{{"new", false}}) || w.applies != 0 || cmd == nil {
		t.Fatalf("initial planning: calls %v, applies %d, command returned %t", w.calls, w.applies, cmd != nil)
	}
	if cmd := m.Send(key("enter")); cmd != nil || len(w.calls) != 1 {
		t.Fatal("Enter started a second undo while a write was pending")
	}
	drive(m, cmd, 3)
	if w.applies != 1 || w.reads != 2 {
		t.Fatalf("wanted one apply and two history reads, got %d and %d", w.applies, w.reads)
	}
	lineOf(t, m, "Повернуто.")
	lineOf(t, m, "Перезапусти Claude Desktop")
	lineOf(t, m, "повернуто сьогодні о 14:05")
	// Enter on a row that has nothing to do does nothing (Enter no longer only
	// clears the result; TestHistoryEnterActs).
	press(m, "enter")
	if frame := plain(m); strings.Contains(frame, "Повернути") {
		t.Fatalf("unexpected action after Enter:\n%s", frame)
	}
	press(m, "enter")
	if len(w.calls) != 1 {
		t.Fatalf("undone row planned again: %v", w.calls)
	}
}

func TestHistoryReplaceAndRetry(t *testing.T) {
	for _, startConflict := range []bool{false, true} {
		name := "restore"
		if startConflict {
			name = "replace"
		}
		t.Run(name, func(t *testing.T) {
			steps := []undoStep{{applyErr: &tui.WriteError{Fail: tui.FailChanged}}}
			// The retry reads the files again without the earlier «Замінити»
			// a conflict found then is asked about again.
			calls := []undoCall{{"new", startConflict}, {"new", false}}
			if startConflict {
				steps = append([]undoStep{{planErr: &tui.WriteError{Fail: tui.FailConflict}}}, steps...)
				calls = append([]undoCall{{"new", false}}, calls...)
			}
			w := &historyWriter{rows: historyRows(), steps: steps}
			m := startHistory(t, w, "uk", [2]int{80, 24})
			drive(m, m.Send(key("enter")), 3)
			if startConflict {
				// The question opens on «Скасувати».
				lineOf(t, m, "› Скасувати")
				press(m, "up")
				drive(m, m.Send(key("enter")), 3)
			}
			if !slices.Equal(w.calls, calls[:len(calls)-1]) || w.applies != 1 {
				t.Fatalf("before retry: calls %v, applies %d", w.calls, w.applies)
			}
			lineOf(t, m, "Файл налаштувань змінився")
			lineOf(t, m, "› Спробувати ще")
			drive(m, m.Send(key("enter")), 3)
			if !slices.Equal(w.calls, calls) || w.applies != 2 {
				t.Fatalf("after retry: calls %v, applies %d", w.calls, w.applies)
			}
			lineOf(t, m, "Повернуто.")
		})
	}
}

// «Замінити» was about the entry that was there; after the file changed, a
// conflict found by the retry is asked about again and nothing is replaced without a new yes.
func TestHistoryRetryAsksReplaceAgain(t *testing.T) {
	conflict := undoStep{planErr: &tui.WriteError{Fail: tui.FailConflict}}
	w := &historyWriter{rows: historyRows(), steps: []undoStep{
		conflict, {applyErr: &tui.WriteError{Fail: tui.FailChanged}}, conflict,
	}}
	m := startHistory(t, w, "uk", [2]int{80, 24})
	drive(m, m.Send(key("enter")), 3)
	lineOf(t, m, "› Скасувати")
	press(m, "up")
	drive(m, m.Send(key("enter")), 3)
	lineOf(t, m, "› Спробувати ще")
	drive(m, m.Send(key("enter")), 3)
	lineOf(t, m, "› Скасувати")
	want := []undoCall{{"new", false}, {"new", true}, {"new", false}}
	if !slices.Equal(w.calls, want) || w.applies != 1 {
		t.Fatalf("calls %v, applies %d", w.calls, w.applies)
	}
}

// A row whose copy is gone says so, in its line and in place of its
// «Повернути», and is not offered again.
func TestHistoryRowWithoutCopy(t *testing.T) {
	w := &historyWriter{rows: historyRows(), steps: []undoStep{{planErr: &tui.WriteError{Fail: tui.FailNoCopy, Err: errors.New("open copies/new: no such file")}}}}
	m := startHistory(t, w, "uk", [2]int{80, 24})
	drive(m, m.Send(key("enter")), 3)
	lineOf(t, m, "Копії цієї зміни вже немає")
	if f := plain(m); strings.Contains(f, "no such file") {
		t.Fatalf("the cause is shown:\n%s", f)
	}
	drive(m, m.Send(key("enter")), 3)
	lineOf(t, m, "копії немає")
	drive(m, m.Send(key("enter")), 3)
	if len(w.calls) != 1 || w.applies != 0 {
		t.Fatalf("the row was tried again: calls %v, applies %d", w.calls, w.applies)
	}
}

func TestHistoryCancel(t *testing.T) {
	for _, choice := range []string{"cancel", "esc", "left", "backspace"} {
		t.Run(choice, func(t *testing.T) {
			w := &historyWriter{
				rows: historyRows(), steps: []undoStep{{planErr: &tui.WriteError{Fail: tui.FailConflict}}},
			}
			m := startHistory(t, w, "uk", [2]int{80, 24})
			press(m, "enter")
			lineOf(t, m, "› Скасувати")
			if choice == "cancel" {
				press(m, "enter")
			} else {
				press(m, choice)
			}
			if frame := plain(m); strings.Contains(frame, "Замінити") || w.applies != 0 || len(w.calls) != 1 {
				t.Fatalf("cancel left a question or attempted a write: calls %v, applies %d\n%s",
					w.calls, w.applies, frame)
			}
			lineOf(t, m, "Повернути")
		})
	}
}

func TestHistoryFailures(t *testing.T) {
	for _, tc := range []struct {
		name string
		fail tui.WriteFail
		text string
	}{
		{"blocked", tui.FailBlocked, "Уже є новий filesystem."},
		{"undone", tui.FailUndone, "Цю зміну вже повернуто."},
		{"unreadable", tui.FailHistory, "Не вдалося прочитати історію змін. Файл не змінено."},
		{"protected", tui.FailProtected, "Файл захищено від запису. Нічого не записано."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := &historyWriter{
				rows: historyRows(), steps: []undoStep{{planErr: &tui.WriteError{Fail: tc.fail}}},
			}
			m := startHistory(t, w, "uk", [2]int{80, 24})
			if tc.fail == tui.FailUndone {
				now := envtest.FixedNow
				w.rows[1].State, w.rows[1].UndoneAt = store.StateUndone, &now
			}
			drive(m, m.Send(key("enter")), 3)
			lineOf(t, m, tc.text)
			frame := plain(m)
			if strings.Contains(frame, "Замінити") || w.applies != 0 {
				t.Fatalf("failure offered replacement or applied a plan:\n%s", frame)
			}
			if tc.fail == tui.FailUndone && (w.reads != 2 || strings.Contains(frame, "Повернути")) {
				t.Fatalf("already undone: %d reads\n%s", w.reads, frame)
			}
			if tc.fail == tui.FailHistory && strings.Contains(frame, "filesystem") {
				t.Fatalf("rows remain after a history failure:\n%s", frame)
			}
		})
	}
}

func TestHistoryRows(t *testing.T) {
	rows := historyRows()
	rows[1].Name = "file\x1b[31msystem\x1b[0m-" + strings.Repeat("資料", 40)
	w := &historyWriter{rows: append(rows,
		store.HistoryRow{ID: "pending", Name: "pending-server", State: store.StatePending},
		store.HistoryRow{ID: "missing", Time: envtest.FixedNow, Name: "missing-copy",
			App: "codex", Action: store.ActionOn, State: store.StateDone},
		store.HistoryRow{ID: "narrowed", Time: envtest.FixedNow, Name: "playwright",
			App: "vscode", Action: store.ActionNarrow, State: store.StateDone},
		// A row with its folder says it, so two narrowings read apart.
		store.HistoryRow{ID: "narrowed-to", Time: envtest.FixedNow, Name: "filesystem",
			App: "vscode", Action: store.ActionNarrow, State: store.StateDone, Folder: "~/Notes"},
	)}
	m := startHistory(t, w, "uk", [2]int{80, 24})
	frame := plain(m)
	envtest.AssertNoSecrets(t, "history", m.Frame())
	if strings.Contains(frame, "pending-server") || strings.Contains(m.Frame(), "\x1b[31msystem") ||
		!strings.Contains(frame, "filesystem-") || !strings.Contains(frame, "… з Claude Desktop") {
		t.Fatalf("pending or long and escaped name shown incorrectly:\n%s", frame)
	}
	lineOf(t, m, "увімкнено missing-copy у Codex")
	lineOf(t, m, "звужено playwright у VS Code")
	lineOf(t, m, "filesystem: доступ у VS Code звужено до ~/Notes")
	restoreRow := lineOf(t, m, "Повернути")
	if restoreRow != lineOf(t, m, "filesystem-") || restoreRow >= lineOf(t, m, "вчора о 09:12") ||
		strings.Count(frame, "Повернути") != 1 {
		t.Fatalf("wrong order or action placement:\n%s", frame)
	}
	press(m, "enter", "down", "enter", "end", "enter")
	if len(w.calls) != 0 {
		t.Fatalf("row without a restore action planned an undo: %v", w.calls)
	}
	drive(m, m.Send(tea.MouseClickMsg{X: 5, Y: restoreRow, Button: tea.MouseLeft}), 3)
	if !slices.Equal(w.calls, []undoCall{{"new", false}}) || w.applies != 1 {
		t.Fatalf("click: calls %v, applies %d", w.calls, w.applies)
	}
}

func TestHistoryEmptyWithoutWriter(t *testing.T) {
	m := startHistory(t, nil, "uk", [2]int{80, 24})
	press(m, "enter")
	lineOf(t, m, "Змін ще не було.")
}

func TestHistoryDemoFromSettings(t *testing.T) {
	in := tui.Input{Language: "uk", Settings: store.Defaults()}
	demo.Fill(&in)
	m := start(t, in, 80, 24)
	press(m, ",")
	toLine("Історія змін")(t, m)
	press(m, "enter")
	lineOf(t, m, "прибрано filesystem з Claude Desktop")
	lineOf(t, m, "вимкнено github у Codex")
	if strings.Contains(m.Frame(), "\x1b") {
		t.Fatal("escape sequence in the no-colour demo frame")
	}
	drive(m, m.Send(key("enter")), 3)
	lineOf(t, m, "Це демо: насправді нічого не змінено.")
}
