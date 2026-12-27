package tui_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/tui"
	"github.com/gitua-dev/purrmit/internal/writeui"
)

// The actions of a card on a fixture home, through the real writer (internal/writeui and
// internal/actions) on a jailed environment: the questions and results, the file as
// the action leaves it, the card's new state after the scan that follows, and the write states.

// writeInput is a later launch over a fixture home with the real writer.
func writeInput(t *testing.T, set string) (tui.Input, *env.Env) {
	t.Helper()
	in, e := realInput(t, set)
	in = secondLaunch(in)
	in.Write = writeui.New(e)
	return in, e
}

// run runs what a key asked to run, and what that asks in turn, the way the program would: the
// write, then the scan after it.
func run(m *tui.Model, cmd tea.Cmd) {
	for cmd != nil {
		msg := cmd()
		cmd = nil
		switch msg := msg.(type) {
		case nil:
		case tea.BatchMsg:
			for _, c := range msg {
				run(m, c)
			}
		default:
			cmd = m.Send(msg)
		}
	}
}

// do presses keys and runs what each asks to run.
func do(m *tui.Model, keys ...string) {
	for _, k := range keys {
		if len([]rune(k)) > 1 && !named(k) {
			for _, r := range k {
				run(m, m.Send(key(string(r))))
			}
			continue
		}
		run(m, m.Send(key(k)))
	}
}

func named(k string) bool {
	switch k {
	case "enter", "esc", "up", "down", "left", "right", "backspace", "space", "tab", "shift+tab", "home", "end", "pgdown", "pgup", "ctrl+u":
		return true
	}
	return false
}

// choose moves the cursor of a card onto the choice with the label.
func choose(t *testing.T, m *tui.Model, label string) {
	t.Helper()
	for range 12 {
		if strings.Contains(plain(m), "› "+label+"\n") {
			return
		}
		do(m, "down")
	}
	t.Fatalf("no choice %q:\n%s", label, plain(m))
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func desktopConfig(e *env.Env) string {
	return filepath.Join(e.Home, ".config", "Claude", "claude_desktop_config.json")
}

func wantIn(t *testing.T, m *tui.Model, texts ...string) {
	t.Helper()
	f := strings.Join(strings.Fields(plain(m)), " ")
	for _, s := range texts {
		if !strings.Contains(f, s) {
			t.Errorf("no %q in the frame:\n%s", s, plain(m))
		}
	}
}

// Claude Desktop has no switch: «Вимкнути» asks, takes the server out, keeps the card on the
// record now turned off by purrmit; «Увімкнути» puts it back without a question, bytes equal.
func TestTurnOffAndOnDesktop(t *testing.T) {
	in, e := writeInput(t, "claude-desktop-basic")
	before := read(t, desktopConfig(e))
	m := start(t, in, 120, 36)
	if err := m.Open(tui.ScreenCard, "Claude Desktop/github"); err != nil {
		t.Fatal(err)
	}
	choose(t, m, "Вимкнути")
	do(m, "enter")
	wantIn(t, m, "У Claude Desktop немає вимикача.", "purrmit прибере github з налаштувань Claude Desktop і збереже копію.", "› Так, вимкнути", "Скасувати")
	if read(t, desktopConfig(e)) != before {
		t.Fatal("the question wrote something")
	}
	do(m, "enter")
	if strings.Contains(read(t, desktopConfig(e)), `"github"`) {
		t.Fatalf("github is still in the file:\n%s", read(t, desktopConfig(e)))
	}
	wantScreen(t, m, "card:claude-desktop:github")
	wantIn(t, m, "Вимкнено.", "Увімкнути", "Прибрати")
	wantSaid(t, m, stopsDesktop.uk)
	choose(t, m, "Увімкнути")
	do(m, "enter")
	if got := read(t, desktopConfig(e)); !strings.Contains(got, `"github"`) {
		t.Fatalf("github is not back:\n%s", got)
	}
	wantIn(t, m, "Увімкнено.", "Перезапусти Claude Desktop")
}

// «Скасувати» and Esc close the question and write nothing.
func TestCancelWritesNothing(t *testing.T) {
	in, e := writeInput(t, "claude-desktop-basic")
	before := read(t, desktopConfig(e))
	m := start(t, in, 120, 36)
	if err := m.Open(tui.ScreenCard, "Claude Desktop/github"); err != nil {
		t.Fatal(err)
	}
	choose(t, m, "Вимкнути")
	do(m, "enter", "down", "enter")
	choose(t, m, "Вимкнути")
	do(m, "enter", "esc")
	if read(t, desktopConfig(e)) != before {
		t.Fatal("a cancelled question wrote")
	}
	wantScreen(t, m, "card:claude-desktop:github")
	if strings.Contains(plain(m), "Так, вимкнути") {
		t.Errorf("the question is still open:\n%s", plain(m))
	}
}

// Codex has a switch: «Вимкнути» writes enabled = false at once and says it can be turned on here.
func TestTurnOffCodexSwitch(t *testing.T) {
	in, e := writeInput(t, "codex-basic")
	m := start(t, in, 120, 36)
	if err := m.Open(tui.ScreenCard, "Codex/context7"); err != nil {
		t.Fatal(err)
	}
	choose(t, m, "Вимкнути")
	do(m, "enter")
	got := read(t, filepath.Join(e.Home, ".codex", "config.toml"))
	if !strings.Contains(got, "enabled = false") {
		t.Fatalf("no switch written:\n%s", got)
	}
	wantIn(t, m, "Вимкнено. Увімкнути можна тут же.", "Якщо Codex зараз відкритий, перезапусти його", "Увімкнути")
}

// «Прибрати» asks with the 30 days, and as the record is gone after it, a screen says what was
// done and leads to the history.
func TestRemoveLeavesNotice(t *testing.T) {
	in, e := writeInput(t, "claude-desktop-basic")
	m := start(t, in, 120, 36)
	if err := m.Open(tui.ScreenCard, "Claude Desktop/github"); err != nil {
		t.Fatal(err)
	}
	choose(t, m, "Прибрати")
	do(m, "enter")
	wantIn(t, m, "Прибрати github з Claude Desktop?", "› Скасувати")
	// The entry has a token, so the copy that is kept holds it.
	wantSaid(t, m, "Копія налаштувань разом із ключами зберігатиметься 30 днів.")
	do(m, "up", "enter")
	if strings.Contains(read(t, desktopConfig(e)), `"github"`) {
		t.Fatal("github is still in the file")
	}
	if !strings.Contains(m.Screen(), "notice") {
		t.Fatalf("screen %q:\n%s", m.Screen(), plain(m))
	}
	wantIn(t, m, "github", "Прибрано. Повернути можна в «Історії змін».", "Назад")
	wantSaid(t, m, stopsDesktop.uk)
	do(m, "enter")
	if strings.Contains(m.Screen(), "notice") || strings.HasPrefix(m.Screen(), "card") {
		t.Errorf("Назад left %q", m.Screen())
	}
}

// Narrowing: a folder that does not exist keeps the field open; a folder wider than now is said
// and needs a second Enter; then the file has the one folder and the card says so.
func TestNarrowToFolder(t *testing.T) {
	in, e := writeInput(t, "claude-desktop-basic")
	m := start(t, in, 120, 36)
	if err := m.Open(tui.ScreenCard, "Claude Desktop/filesystem"); err != nil {
		t.Fatal(err)
	}
	choose(t, m, "Звузити до папки")
	do(m, "enter")
	wantIn(t, m, "До якої папки звузити filesystem?", "Зараз:")
	do(m, "~/Notez", "enter")
	wantIn(t, m, "Папки ~/Notez не існує.")
	if err := os.MkdirAll(filepath.Join(e.Home, "Notes"), 0o700); err != nil {
		t.Fatal(err)
	}
	do(m, "ctrl+u", "~/Notes", "enter")
	got := read(t, desktopConfig(e))
	if strings.Contains(got, filepath.Join(e.Home, "Notes")) {
		// The fixture's folders are outside the home: ~/Notes is not inside them.
		t.Fatalf("written before the second Enter:\n%s", got)
	}
	wantIn(t, m, "Ця папка поза межами поточного доступу.")
	do(m, "enter")
	got = read(t, desktopConfig(e))
	if !strings.Contains(got, filepath.Join(e.Home, "Notes")) {
		t.Fatalf("not narrowed:\n%s", got)
	}
	wantScreen(t, m, "card:claude-desktop:filesystem")
	wantSaid(t, m, "filesystem тепер налаштовано лише на ~/Notes.", seeDesktop.uk)
	// purrmit's own change is not reported as "changed since you saw it".
	if f := plain(m); strings.Contains(f, "Відколи ти це бачив") {
		t.Fatalf("the card reports purrmit's own narrowing as a change:\n%s", f)
	}
}

// The file changed between the plan and the write: nothing written, «Спробувати ще» plans again
// and writes.
func TestChangedWhileWorking(t *testing.T) {
	in, e := writeInput(t, "claude-desktop-basic")
	m := start(t, in, 120, 36)
	if err := m.Open(tui.ScreenCard, "Claude Desktop/github"); err != nil {
		t.Fatal(err)
	}
	choose(t, m, "Вимкнути")
	do(m, "enter")
	changed := strings.Replace(read(t, desktopConfig(e)), `"mcpServers"`, `"x": 1, "mcpServers"`, 1)
	if err := os.WriteFile(desktopConfig(e), []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}
	do(m, "enter")
	if read(t, desktopConfig(e)) != changed {
		t.Fatal("written over a changed file")
	}
	wantIn(t, m, "Файл налаштувань змінився після читання. Нічого не записано.", "› Спробувати ще", "Скасувати")
	do(m, "enter")
	got := read(t, desktopConfig(e))
	if strings.Contains(got, `"github"`) || !strings.Contains(got, `"x": 1`) {
		t.Fatalf("the retry:\n%s", got)
	}
	wantIn(t, m, "Вимкнено.")
}

// A read-only file: nothing written, the line and the path.
func TestReadOnlyFile(t *testing.T) {
	in, e := writeInput(t, "claude-desktop-basic")
	if err := os.Chmod(desktopConfig(e), 0o400); err != nil {
		t.Fatal(err)
	}
	m := start(t, in, 120, 36)
	if err := m.Open(tui.ScreenCard, "Claude Desktop/github"); err != nil {
		t.Fatal(err)
	}
	choose(t, m, "Вимкнути")
	do(m, "enter", "enter")
	if !strings.Contains(read(t, desktopConfig(e)), `"github"`) {
		t.Fatal("a read-only file was written")
	}
	wantIn(t, m, "Файл захищено від запису.", "~/.config/Claude/claude_desktop_config.json")
}

// A file the system will not let purrmit replace, though it is not read-only (on Windows another
// program holds it; here no rights to its folder): nothing written, the card says so without
// calling it read-only, and «Спробувати ще» writes once it is free.
func TestHeldFileOffersRetry(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("folder permissions do not bind here")
	}
	in, e := writeInput(t, "claude-desktop-basic")
	dir := filepath.Dir(desktopConfig(e))
	m := start(t, in, 120, 36)
	if err := m.Open(tui.ScreenCard, "Claude Desktop/github"); err != nil {
		t.Fatal(err)
	}
	choose(t, m, "Вимкнути")
	do(m, "enter")
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	do(m, "enter")
	if !strings.Contains(read(t, desktopConfig(e)), `"github"`) {
		t.Fatal("a held file was written")
	}
	wantIn(t, m, "Файл відкрито в іншій програмі або бракує прав на запис.", "Нічого не записано.",
		"~/.config/Claude/claude_desktop_config.json", "› Спробувати ще")
	if strings.Contains(plain(m), "захищений від запису") {
		t.Errorf("a held file is called read-only:\n%s", plain(m))
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	do(m, "enter")
	if strings.Contains(read(t, desktopConfig(e)), `"github"`) {
		t.Fatalf("«Спробувати ще» did not write:\n%s", plain(m))
	}
	wantIn(t, m, "Вимкнено.")
}

// A config that is a link to another place: nothing written, the line says why.
func TestLinkedFile(t *testing.T) {
	in, e := writeInput(t, "claude-desktop-basic")
	real := filepath.Join(e.Home, "elsewhere.json")
	if err := os.Rename(desktopConfig(e), real); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, desktopConfig(e)); err != nil {
		t.Fatal(err)
	}
	m := start(t, in, 120, 36)
	if err := m.Open(tui.ScreenCard, "Claude Desktop/github"); err != nil {
		t.Fatal(err)
	}
	choose(t, m, "Вимкнути")
	do(m, "enter")
	if strings.Contains(plain(m), "Так, вимкнути") {
		do(m, "enter")
	}
	if !strings.Contains(read(t, real), `"github"`) {
		t.Fatal("written through a link")
	}
	wantIn(t, m, "Файл налаштувань або папка на шляху до нього є посиланням на інше місце.")
}

// One program two apps start as a hook: an action per app, named with the app, and
// each changes its own app alone.
func TestHookActionsPerApp(t *testing.T) {
	in, e := writeInput(t, "hooks-shared")
	m := start(t, in, 120, 36)
	if err := m.Open(tui.ScreenCard, "Claude Code/audit"); err != nil {
		t.Fatal(err)
	}
	wantIn(t, m, "Вимкнути в Claude Code", "Вимкнути в Codex")
	codexBefore := read(t, filepath.Join(e.Home, ".codex", "config.toml"))
	choose(t, m, "Вимкнути в Claude Code")
	do(m, "enter")
	wantIn(t, m, "Claude Code не вміє вимикати один хук, тому purrmit прибере audit з його налаштувань")
	do(m, "enter")
	if read(t, filepath.Join(e.Home, ".codex", "config.toml")) != codexBefore {
		t.Error("turning off in Claude Code changed Codex")
	}
	if strings.Contains(read(t, filepath.Join(e.Home, ".claude", "settings.json")), "audit") {
		t.Error("the hook is still in Claude Code's settings")
	}
	wantIn(t, m, "Вимкнено.")
}

// The demo's actions show the texts and write nothing, and say so.
func TestDemoActionsSayDemo(t *testing.T) {
	m := start(t, secondLaunch(demoInput()), 120, 36)
	if err := m.Open(tui.ScreenCard, "Codex/github"); err != nil {
		t.Fatal(err)
	}
	choose(t, m, "Вимкнути")
	do(m, "enter")
	wantIn(t, m, "Вимкнено.", "Це демо: насправді нічого не змінено.")
	if strings.Contains(plain(m), "Увімкнути можна тут же") {
		t.Error("the demo offers to turn on what it did not turn off")
	}
}

// writeCases are the states of the actions drawn as golden frames: the questions, the
// results, the narrowing screen with its lines, the write states, the actions per app.
func writeCases() []frameCase {
	var e *env.Env
	withWriter := func(set string, prepare func(t *testing.T, e *env.Env)) func(t *testing.T) tui.Input {
		return func(t *testing.T) tui.Input {
			in, home := writeInput(t, set)
			e = home
			if prepare != nil {
				prepare(t, e)
			}
			return in
		}
	}
	act := func(card, label string, keys ...string) func(t *testing.T, m *tui.Model) {
		return func(t *testing.T, m *tui.Model) {
			t.Helper()
			if err := m.Open(tui.ScreenCard, card); err != nil {
				t.Fatal(err)
			}
			choose(t, m, label)
			do(m, keys...)
		}
	}
	readOnly := func(t *testing.T, e *env.Env) {
		if err := os.Chmod(desktopConfig(e), 0o400); err != nil {
			t.Fatal(err)
		}
	}
	return []frameCase{
		{"write-ask-take-out", withWriter("claude-desktop-basic", nil), act("Claude Desktop/github", "Вимкнути", "enter")},
		{"write-ask-remove", withWriter("claude-desktop-basic", nil), act("Claude Desktop/github", "Прибрати", "enter")},
		{"write-done-off", withWriter("claude-desktop-basic", nil), act("Claude Desktop/github", "Вимкнути", "enter", "enter")},
		{"write-done-switch", withWriter("codex-basic", nil), act("Codex/context7", "Вимкнути", "enter")},
		{"write-notice-removed", withWriter("claude-desktop-basic", nil), act("Claude Desktop/github", "Прибрати", "enter", "up", "enter")},
		{"write-narrow", withWriter("claude-desktop-basic", nil), act("Claude Desktop/filesystem", "Звузити до папки", "enter")},
		{"write-narrow-no-folder", withWriter("claude-desktop-basic", nil), act("Claude Desktop/filesystem", "Звузити до папки", "enter", "~/Notez", "enter")},
		{"write-narrow-wider", withWriter("claude-desktop-basic", func(t *testing.T, e *env.Env) {
			if err := os.MkdirAll(filepath.Join(e.Home, "Notes"), 0o700); err != nil {
				t.Fatal(err)
			}
		}), act("Claude Desktop/filesystem", "Звузити до папки", "enter", "~/Notes", "enter")},
		{"write-narrow-offered", demoSecond, act("VS Code/notes-sync", "Звузити до папки", "enter")},
		{"write-read-only", withWriter("claude-desktop-basic", readOnly), act("Claude Desktop/github", "Вимкнути", "enter", "enter")},
		{"write-changed", withWriter("claude-desktop-basic", nil), func(t *testing.T, m *tui.Model) {
			act("Claude Desktop/github", "Вимкнути", "enter")(t, m)
			changed := strings.Replace(read(t, desktopConfig(e)), `"mcpServers"`, `"x": 1, "mcpServers"`, 1)
			if err := os.WriteFile(desktopConfig(e), []byte(changed), 0o600); err != nil {
				t.Fatal(err)
			}
			do(m, "enter")
		}},
		{"write-hook-per-app", withWriter("hooks-shared", nil), open(tui.ScreenCard, "Claude Code/audit")},
		{"write-demo", demoSecond, act("Codex/github", "Вимкнути", "enter")},
	}
}

// TestGoldenWrite draws the states of the actions at 120×36 and 80×24, in Ukrainian and English.
func TestGoldenWrite(t *testing.T) {
	for _, lang := range []string{localeUK, localeEN} {
		for _, size := range [][2]int{{120, 36}, {80, 24}} {
			for _, c := range writeCases() {
				name := sizeName(size) + "/" + c.name
				if lang == localeEN {
					name += "-en"
				}
				t.Run(name, func(t *testing.T) {
					m := runCase(t, c, size[0], size[1], nil)
					if lang == localeEN {
						// The language switches after the steps: the labels the steps look for are
						// Ukrainian.
						m.SetLanguage("en")
					}
					goldenFrame(t, plain(m))
				})
			}
		}
	}
}

// A file in a project's folder: the question starts with the line that the team may see it.
func TestTeamFileWarns(t *testing.T) {
	in, e := writeInput(t, "vscode-basic")
	m := start(t, in, 120, 36)
	if err := m.Open(tui.ScreenCard, "VS Code/myServer"); err != nil {
		t.Fatal(err)
	}
	choose(t, m, "Вимкнути")
	do(m, "enter")
	wantIn(t, m, "Цей файл лежить у папці проєкту: якщо він у git, зміну побачить уся команда.", "У VS Code немає вимикача.")
	do(m, "enter")
	if strings.Contains(read(t, filepath.Join(e.Home, ".vscode", "mcp.json")), `"myServer"`) {
		t.Error("not taken out")
	}
}

// A server of the team's .mcp.json: turned off for this user alone, no «Прибрати», and the card
// says why.
func TestTeamServerNote(t *testing.T) {
	in, e := realInput(t, "claude-code-scopes")
	in = secondLaunch(in)
	in.Write = writeui.New(e)
	m := start(t, in, 120, 60)
	if err := m.Open(tui.ScreenCard, "Claude Code/shared-server"); err != nil {
		t.Fatal(err)
	}
	f := strings.Join(strings.Fields(plain(m)), " ")
	if strings.Contains(f, "Прибрати") || !strings.Contains(f, "Вимкнути") {
		t.Errorf("a .mcp.json server: only «Вимкнути»:\n%s", plain(m))
	}
	wantIn(t, m, "Запис сервера в .mcp.json спільний для всієї команди.")
}

// Every failure a writer can report reads as a sentence of the catalog, never as the cause's own
// text (it is English and internal).
func TestEveryFailureIsWorded(t *testing.T) {
	for fail := tui.FailChanged; fail <= tui.FailHeld; fail++ {
		in := secondLaunch(demoInput())
		w := *in.Write
		w.Prepare = func(*clients.AppResult, *model.Extension, tui.Action) (*tui.Plan, error) {
			return nil, &tui.WriteError{Fail: fail, Path: "~/x.json", Err: errors.New("internal cause")}
		}
		w.Narrow = func(*clients.AppResult, *model.Extension, string) (*tui.Plan, error) {
			return nil, &tui.WriteError{Fail: fail, Path: "~/x", Err: errors.New("internal cause")}
		}
		in.Write = &w
		m := start(t, in, 120, 36)
		if err := m.Open(tui.ScreenCard, "Codex/github"); err != nil {
			t.Fatal(err)
		}
		choose(t, m, "Вимкнути")
		do(m, "enter")
		if f := plain(m); strings.Contains(f, "internal cause") {
			t.Errorf("failure %d shows its cause:\n%s", fail, f)
		}
		if err := m.Open(tui.ScreenCard, "Claude Desktop/filesystem"); err != nil {
			t.Fatal(err)
		}
		choose(t, m, "Звузити до папки")
		do(m, "enter", "~/x", "enter")
		if f := plain(m); strings.Contains(f, "internal cause") {
			t.Errorf("narrowing, failure %d shows its cause:\n%s", fail, f)
		}
	}
}

// End to end through the real writer: «Прибрати» on a card, then «Повернути» in the history
// brings the entry back (at the end of its object), and the row reads as put back.
func TestRemoveThenRestoreFromHistory(t *testing.T) {
	in, e := writeInput(t, "claude-desktop-basic")
	m := start(t, in, 120, 36)
	if err := m.Open(tui.ScreenCard, "Claude Desktop/quick-notes"); err != nil {
		t.Fatal(err)
	}
	choose(t, m, "Прибрати")
	do(m, "enter", "up", "enter")
	if strings.Contains(read(t, desktopConfig(e)), `"quick-notes"`) {
		t.Fatal("not removed")
	}
	choose(t, m, "Історія змін")
	do(m, "enter")
	wantIn(t, m, "прибрано quick-notes з Claude Desktop", "Повернути")
	do(m, "enter")
	if !strings.Contains(read(t, desktopConfig(e)), `"quick-notes"`) {
		t.Fatalf("not put back:\n%s", read(t, desktopConfig(e)))
	}
	wantIn(t, m, "Повернуто.", "Перезапусти Claude Desktop", "повернуто")
}

// A file that cannot even be read when the history puts a copy back (on Windows another program
// holds it with no sharing; here it has no read rights): the held line with the path and
// «Спробувати ще», never the system's own words; the retry puts it back.
func TestRestoreOfUnreadableFileOffersRetry(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("file permissions do not bind here")
	}
	in, e := writeInput(t, "claude-desktop-basic")
	m := start(t, in, 120, 36)
	if err := m.Open(tui.ScreenCard, "Claude Desktop/quick-notes"); err != nil {
		t.Fatal(err)
	}
	choose(t, m, "Прибрати")
	do(m, "enter", "up", "enter")
	choose(t, m, "Історія змін")
	do(m, "enter")
	if err := os.Chmod(desktopConfig(e), 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(desktopConfig(e), 0o600) })
	do(m, "enter")
	frame := plain(m)
	if strings.Contains(frame, "Не вийшло") || strings.Contains(frame, "permission denied") {
		t.Errorf("the system's own words:\n%s", frame)
	}
	wantIn(t, m, "Файл відкрито в іншій програмі або бракує прав на запис.", "Спробувати ще")
	if err := os.Chmod(desktopConfig(e), 0o600); err != nil {
		t.Fatal(err)
	}
	do(m, "enter")
	if !strings.Contains(read(t, desktopConfig(e)), `"quick-notes"`) {
		t.Fatalf("«Спробувати ще» did not put it back:\n%s", plain(m))
	}
	wantIn(t, m, "Повернуто.")
}

// «Спробувати ще» after the file changed plans again; when the new plan
// does something the user was not asked about (now wider), the question comes again and nothing
// is written before the yes.
func TestRetryAsksWhenThePlanChanged(t *testing.T) {
	in := secondLaunch(demoInput())
	w := *in.Write
	var plans, applied int
	w.Narrow = func(*clients.AppResult, *model.Extension, string) (*tui.Plan, error) {
		plans++
		first := plans == 1
		return &tui.Plan{How: "args", Wider: !first, Apply: func() error {
			if first {
				return &tui.WriteError{Fail: tui.FailChanged}
			}
			applied++
			return nil
		}}, nil
	}
	in.Write = &w
	m := start(t, in, 120, 36)
	if err := m.Open(tui.ScreenCard, "Claude Desktop/filesystem"); err != nil {
		t.Fatal(err)
	}
	choose(t, m, "Звузити до папки")
	do(m, "enter", "~/x", "enter")
	wantIn(t, m, "Файл налаштувань змінився після читання. Нічого не записано.", "› Спробувати ще")
	do(m, "enter")
	if applied != 0 {
		t.Fatal("the wider plan was written without a question")
	}
	wantIn(t, m, "Ця папка поза межами поточного доступу.")
	do(m, "enter")
	if applied != 1 {
		t.Fatalf("applied %d after the yes", applied)
	}
}

// The second Enter of a narrowing plans again; when that plan does
// something the warning did not say (here it now writes a team file), it is warned about again
// and nothing is written before the next Enter.
func TestNarrowSecondEnterChecksThePlan(t *testing.T) {
	in := secondLaunch(demoInput())
	w := *in.Write
	var plans, applied int
	w.Narrow = func(*clients.AppResult, *model.Extension, string) (*tui.Plan, error) {
		plans++
		return &tui.Plan{How: "args", Wider: true, Team: plans > 1, Apply: func() error { applied++; return nil }}, nil
	}
	in.Write = &w
	m := start(t, in, 120, 36)
	if err := m.Open(tui.ScreenCard, "Claude Desktop/filesystem"); err != nil {
		t.Fatal(err)
	}
	choose(t, m, "Звузити до папки")
	do(m, "enter", "~/x", "enter")
	wantIn(t, m, "Ця папка поза межами поточного доступу.")
	do(m, "enter")
	if applied != 0 {
		t.Fatal("a plan the warning did not cover was written")
	}
	wantIn(t, m, "Ця папка поза межами поточного доступу.")
	do(m, "enter")
	if applied != 1 {
		t.Fatalf("applied %d after the second warning", applied)
	}
}

func TestNarrowLinkOutsideCurrentFolderAsks(t *testing.T) {
	in, e := writeInput(t, "claude-desktop-basic")
	inside, outside := filepath.Join(e.Home, "inside"), filepath.Join(e.Home, "outside")
	for _, dir := range []string{inside, outside} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(inside, "linked")); err != nil {
		t.Skip("symlinks are unavailable")
	}
	file := desktopConfig(e)
	fixture := read(t, file)
	// Restrict the fixture filesystem server to one controlled starting folder.
	doc, err := formats.Parse([]byte(fixture), formats.JSON)
	if err != nil {
		t.Fatal(err)
	}
	args := doc.Root.Path("mcpServers", "filesystem", "args")
	original := fixture[:args.Start] + `["-y","@modelcontextprotocol/server-filesystem",` + strconv.Quote(filepath.ToSlash(inside)) + `]` + fixture[args.End:]
	if err := os.WriteFile(file, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	m := start(t, in, 120, 36)
	if err := m.Open(tui.ScreenCard, "Claude Desktop/filesystem"); err != nil {
		t.Fatal(err)
	}
	choose(t, m, "Звузити до папки")
	do(m, "enter", "~/inside/linked", "enter")
	wantIn(t, m, "Ця папка поза межами поточного доступу.")
	if read(t, file) != original {
		t.Fatal("narrowing wrote before the wider-folder confirmation")
	}
	do(m, "enter")
	if got := read(t, file); !strings.Contains(got, "inside/linked") {
		t.Fatal("narrowing did not apply after confirmation")
	}
}

// A plugin of the user that a project's own settings turn on stays on there when it is turned
// off in the user's settings: the question says so before, the card after,
// and the list row names the project.
func TestPluginSwitchSaysProjectsItDoesNotReach(t *testing.T) {
	in, e := writeInput(t, "claude-code-plugin")
	project := filepath.Join(e.Home, "work", "app", ".claude", "settings.json")
	if err := os.WriteFile(project, []byte(`{"enabledPlugins": {"formatter@acme-tools": true, "deploy-tools@acme-tools": true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	m := start(t, in, 120, 36)
	if err := m.Open(tui.ScreenCard, "Claude Code/deploy-tools"); err != nil {
		t.Fatal(err)
	}
	choose(t, m, "Вимкнути")
	do(m, "enter")
	wantIn(t, m, "У цих проєктах розширення лишиться увімкненим", "за їхніми налаштуваннями: ~/work/app.",
		"Щоб змінити його там, запусти purrmit у папці проєкту.", "› Так, вимкнути")
	do(m, "enter")
	user := read(t, filepath.Join(e.Home, ".claude", "settings.json"))
	if !strings.Contains(user, `"deploy-tools@acme-tools": false`) {
		t.Fatalf("not turned off in the user's settings:\n%s", user)
	}
	if !strings.Contains(read(t, project), `"deploy-tools@acme-tools": true`) {
		t.Fatal("the project's file was changed")
	}
	wantIn(t, m, "Вимкнено.", "Увімкнено в налаштуваннях цих проєктів:", "~/work/app.")
	// Turning it on reaches every project that does not decide itself: no question.
	choose(t, m, "Увімкнути")
	do(m, "enter")
	wantIn(t, m, "Увімкнено.")
	if strings.Contains(plain(m), "не зачепить") {
		t.Errorf("turning on asked about projects:\n%s", plain(m))
	}
}
