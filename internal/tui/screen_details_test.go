package tui_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/demo"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/present"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
)

// One test per detail of the screens, each fails without its fix.

// rowOf is the index of the first frame line that holds text; -1 when none.
func rowOf(frame, text string) int {
	for i, l := range strings.Split(frame, "\n") {
		if strings.Contains(l, text) {
			return i
		}
	}
	return -1
}

// No card at 80×24 has an empty band of two or more rows above the "↓"
// that stands between its text and its answers; the rows the orphan rule leaves empty go under
// the answers, and a click on an answer still chooses it.
func TestNoBandAboveAnswers(t *testing.T) {
	m := start(t, secondLaunch(demoInput()), 80, 24)
	seen := 0
	m.EachCard(func(name string) {
		lines := strings.Split(plain(m), "\n")
		for i, l := range lines {
			if strings.TrimSpace(l) != "↓" || i+1 >= len(lines) || !strings.Contains(lines[i+1], "ЩО ЗРОБИТИ") {
				continue
			}
			seen++
			if i >= 2 && strings.TrimSpace(lines[i-1]) == "" && strings.TrimSpace(lines[i-2]) == "" {
				t.Errorf("%s: an empty band above the answers:\n%s", name, plain(m))
			}
		}
	})
	if seen == 0 {
		t.Fatal("no card scrolls at 80×24")
	}

	// A card with an action per app at 80×24 cuts its title «ЩО ЦЕ»: a click on «Вимкнути в Claude Code»
	// where it is drawn opens its question in the card.
	m = start(t, secondLaunch(demoInput()), 80, 24)
	if err := m.Open("card", "Claude Code/agent-hub"); err != nil {
		t.Fatal(err)
	}
	y := rowOf(plain(m), "Вимкнути в Claude Code")
	if y < 0 {
		t.Fatalf("no answer drawn:\n%s", plain(m))
	}
	m.Send(tea.MouseClickMsg{X: 6, Y: y, Button: tea.MouseLeft})
	f := plain(m)
	after := f[max(strings.Index(f, "ЩО ЗРОБИТИ"), 0):]
	if !strings.Contains(f, i18n.Loc{Lang: i18n.UK}.T(i18n.GoCancel)) || !strings.Contains(after, "Claude Code") || strings.Contains(after, "Codex") {
		t.Fatalf("a click on the answer at row %d did not choose it:\n%s", y, f)
	}
}

// The heading «Що воно зможе, якщо поставиш» is never the last line of the window
// above "↓" with its lines on the next page.
func TestCheckHeadingNotAlone(t *testing.T) {
	title := i18n.Loc{Lang: i18n.UK}.T(i18n.CheckWhatTitle)
	for _, size := range sizes {
		m := runCheckCase(t, checkCaseNamed(t, "result-look"), size[0], size[1], nil)
		lines := strings.Split(plain(m), "\n")
		for i, l := range lines {
			if strings.Contains(l, title) && (i+1 >= len(lines) || strings.TrimSpace(lines[i+1]) == "↓") {
				t.Errorf("%v: the heading alone above ↓:\n%s", size, plain(m))
			}
		}
	}
}

// Entries 1 and 6, the class: on no card of the demo is the label of a step of the trail («■ ЩО
// РОБИТИ») the last line above ↓ with its lines on the next page.
func TestTrailLabelNotAlone(t *testing.T) {
	envtest.SkipUnderRace(t)
	for _, size := range [][2]int{{80, 24}, {80, 20}, {100, 30}, {112, 30}, {120, 36}, {134, 40}} {
		m := start(t, secondLaunch(demoInput()), size[0], size[1])
		m.EachCard(func(name string) {
			// Every page of the card, one PgDn after another.
			for range 4 {
				lines := strings.Split(plain(m), "\n")
				for i, l := range lines {
					if !strings.Contains(l, "■ ") {
						continue
					}
					j := i + 1
					for j < len(lines) && strings.TrimSpace(lines[j]) == "" {
						j++
					}
					if j < len(lines) && strings.TrimSpace(lines[j]) == "↓" {
						t.Errorf("%v %s: a step label alone above ↓:\n%s", size, name, plain(m))
					}
				}
				act(m, "pgdown")
			}
		})
	}
}

// Every network status of the sidebar leaves at least one cell of gap in
// its slot, in both languages; on and off use the lookups words, never "the internet".
func TestNetworkStatusFits(t *testing.T) {
	for _, locale := range []string{localeUK, localeEN} {
		in := demoInput()
		in.Locale = locale
		m := start(t, secondLaunch(in), 134, 40)
		states := m.NetworkStates()
		if len(states) != 7 {
			t.Fatalf("%d states", len(states))
		}
		for _, s := range states {
			if w := present.Width(s); w > tui.SideSlot-1 {
				t.Errorf("%s: %q is %d cells, the slot of %d leaves no gap", locale, s, w, tui.SideSlot)
			}
			if strings.Contains(s, "інтернет") || strings.Contains(strings.ToLower(s), "online") || strings.Contains(s, "offline") {
				t.Errorf("%s: %q names the internet", locale, s)
			}
		}
	}
}

// The lookups choices are named after what they stop.
func TestLookupsWords(t *testing.T) {
	uk := i18n.Loc{Lang: i18n.UK}
	for _, msg := range []*i18n.Msg{i18n.LookupsNo, i18n.CheckStepListsOff, i18n.SettingsLookupsLater, i18n.TUIOffline} {
		if s := uk.T(msg); strings.Contains(s, "інтернет") {
			t.Errorf("%q names the internet", s)
		}
	}
	if got := uk.T(i18n.LookupsNo); got != "Ні, тільки на комп'ютері" {
		t.Errorf("LookupsNo %q", got)
	}
	if got := uk.T(i18n.CheckStepListsOff); got != "онлайн-перевірка вимкнена" {
		t.Errorf("CheckStepListsOff %q", got)
	}
}

// footerOf is the footer line of the frame.
func footerOf(m *tui.Model) string {
	lines := strings.Split(plain(m), "\n")
	return lines[len(lines)-2]
}

// While the search has a query its footer says "Esc очистити", and Esc
// clears; on an empty query the footer says "Esc назад" and Esc leaves.
func TestSearchEscFooter(t *testing.T) {
	m := start(t, secondLaunch(demoInput()), 100, 30)
	press(m, "/", "no")
	if f := footerOf(m); !strings.Contains(f, "Esc очистити") || strings.Contains(f, "Esc назад") {
		t.Errorf("a query, footer %q", f)
	}
	press(m, "esc")
	if m.Screen() != "search" || m.SearchText() != "" {
		t.Fatalf("the first Esc: screen %q, query %q", m.Screen(), m.SearchText())
	}
	if f := footerOf(m); !strings.Contains(f, "Esc назад") {
		t.Errorf("no query, footer %q", f)
	}
	press(m, "esc")
	if m.Screen() == "search" {
		t.Errorf("Esc on an empty query stays")
	}
}

// Help names WSL on Windows and Linux, not on macOS.
func TestHelpWSLPerOS(t *testing.T) {
	for _, c := range []struct {
		os   string
		want bool
	}{{"windows", true}, {"linux", true}, {"darwin", false}} {
		t.Run(c.os, func(t *testing.T) {
			in := inputFor(envtest.Home(t, "empty", envtest.OS(c.os)))
			m := start(t, secondLaunch(in), 100, 200)
			if err := m.Open(tui.ScreenHelp, ""); err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(plain(m), "WSL"); got != c.want {
				t.Errorf("WSL named: %v, want %v\n%s", got, c.want, plain(m))
			}
		})
	}
}

// bgRun reads a line of a frame and gives the background code of every cell ("" for none).
func bgRun(t *testing.T, line string) []string {
	t.Helper()
	var out []string
	bg := ""
	for i := 0; i < len(line); {
		if line[i] == 0x1b && i+1 < len(line) && line[i+1] == '[' {
			j := i + 2
			for j < len(line) && (line[j] < 0x40 || line[j] > 0x7e) {
				j++
			}
			if j >= len(line) || line[j] != 'm' {
				t.Fatalf("a control sequence other than a colour in the row: %q", line[i:min(j+1, len(line))])
			}
			params := strings.Split(line[i+2:j], ";")
			for k := 0; k < len(params); k++ {
				switch params[k] {
				case "", "0", "49":
					bg = ""
				case "38":
					k += 4
				case "48":
					bg = strings.Join(params[k:min(k+5, len(params))], ";")
					k += 4
				}
			}
			i = j + 1
			continue
		}
		r := []rune(line[i:])[0]
		if r < ' ' {
			t.Fatalf("control byte %q in the row", r)
		}
		for range max(present.Width(string(r)), 1) {
			out = append(out, bg)
		}
		i += len(string(r))
	}
	return out
}

// The selected row of Overview at 80×24 is drawn by the frame as painted
// spaces to the end of its bar: no TAB, no cursor move, every cell of the bar on its background.
// The TABs are the renderer's (ultraviolet's emitRange: ECH over the run of equal cells, then
// hard tabs to move past them).
func TestSelectionBarPainted(t *testing.T) {
	in := secondLaunch(demoInput())
	in.Depth = tui.DepthRich
	m := start(t, in, 80, 24)
	raw := strings.Split(m.Frame(), "\n")
	row := -1
	for i, l := range strings.Split(plain(m), "\n") {
		if strings.Contains(l, "pdf-tools:") {
			row = i
			break
		}
	}
	if row < 0 {
		t.Fatalf("no selected row:\n%s", plain(m))
	}
	if strings.ContainsRune(raw[row], '\t') {
		t.Fatalf("a TAB in the selected row: %q", raw[row])
	}
	bgs := bgRun(t, raw[row])
	if len(bgs) != 80 {
		t.Fatalf("the row is %d cells", len(bgs))
	}
	bar := bgs[1]
	end := 1
	for end < len(bgs) && bgs[end] == bar {
		end++
	}
	if bar == "" || end != 79 {
		t.Errorf("the bar %q runs over cells 1..%d, want to 79: %q", bar, end, raw[row])
	}
}

// "3" from a finished check goes back to the field with the last link selected: a
// paste replaces it, a typed key replaces it. «Назад» of a check that could not finish goes back
// to edit the link: nothing selected, Backspace deletes one letter.
func TestLinkSelectedAfterCheck(t *testing.T) {
	const other = "github.com/acme/other"
	for _, c := range []struct {
		name, from string
		do         func(m *tui.Model)
		want       string
	}{
		{"paste", "result-ok", func(m *tui.Model) { m.Send(tea.PasteMsg{Content: other}) }, other},
		{"type", "result-ok", func(m *tui.Model) { press(m, "x") }, "x"},
		{"failed, paste", "not-found", func(m *tui.Model) { m.Send(tea.PasteMsg{Content: other}) }, other},
	} {
		t.Run(c.name, func(t *testing.T) {
			cc := checkCaseNamed(t, c.from)
			m := runCheckCase(t, cc, 100, 30, nil)
			press(m, "3")
			wantScreen(t, m, "link")
			if m.Field() != cc.link {
				t.Fatalf("the field holds %q", m.Field())
			}
			c.do(m)
			if m.Field() != c.want {
				t.Errorf("field %q, want %q", m.Field(), c.want)
			}
		})
	}
	cc := checkCaseNamed(t, "not-found")
	m := runCheckCase(t, cc, 100, 30, nil)
	press(m, "enter", "backspace")
	if want := cc.link[:len(cc.link)-1]; m.Field() != want {
		t.Errorf("«Назад», Backspace: %q, want %q", m.Field(), want)
	}
}

// A result opened from the list of several things goes back to that list on Esc,
// with its filter and its cursor where they were; the footer says "Esc назад".
func TestResultBackToList(t *testing.T) {
	c := checkCaseNamed(t, "several-filtered")
	wd := newWorld(t, "2026-12-06T10:00:00Z")
	c.setup(wd)
	files := map[string]string{
		"skills/pdf-forms/SKILL.md": "---\nname: pdf-forms\n---\nx\n", "skills/pdf-merge/SKILL.md": "---\nname: pdf-merge\n---\nx\n",
		"skills/docx/SKILL.md": "---\nname: docx\n---\nx\n", "skills/notes/SKILL.md": "---\nname: notes\n---\nx\n",
	}
	wd.rt.Add("https://codeload.github.com/acme/skills/tar.gz/"+checkSHA, 200, envtest.Codeload(t, "skills", checkSHA, checkSHA, files))
	in := secondLaunch(demoInput())
	in.Env = wd.env
	in.Check = wd.run
	m := start(t, in, 100, 30)
	enterLink(m, c.link, 100)
	wantScreen(t, m, "check:several")
	press(m, "down", "down")
	drive(m, m.Send(key("enter")), 100)
	wantScreen(t, m, "check:result")
	if f := footerOf(m); !strings.Contains(f, "Esc назад") {
		t.Errorf("footer %q", f)
	}
	press(m, "esc")
	wantScreen(t, m, "check:several")
	if m.Cursor() != 2 {
		t.Errorf("cursor %d, want 2", m.Cursor())
	}

	// With a filter: back to the filtered list.
	press(m, "/", "pdf")
	drive(m, m.Send(key("enter")), 100)
	wantScreen(t, m, "check:result")
	press(m, "esc")
	wantScreen(t, m, "check:several")
	if f := plain(m); strings.Contains(f, "docx") || !strings.Contains(f, "pdf-forms") {
		t.Errorf("the filter is lost:\n%s", f)
	}
	// Esc clears the filter, closes it, then goes back to the field.
	press(m, "esc", "esc", "esc")
	wantScreen(t, m, "link")
}

// At 112 columns the apps of Overview next to the pane keep their verdict
// whole (a second line when the columns leave it less room); golden with real-shapes data.
func TestAppVerdictAt112(t *testing.T) {
	for _, size := range [][2]int{{112, 30}, {134, 40}, {100, 30}, {80, 24}} {
		t.Run(sizeName(size), func(t *testing.T) {
			m := start(t, real("real-shapes", false)(t), size[0], size[1])
			toLine("ТВОЇ ЗАСТОСУНКИ")(t, m)
			press(m, "down")
			f := plain(m)
			if !strings.Contains(f, "▲ варто глянути: ") || strings.Contains(f, "▲ варто глян…") || strings.Contains(f, "варто глянути…") {
				t.Errorf("an app's verdict is cut:\n%s", f)
			}
			if size[0] == 112 {
				goldenFrame(t, f)
			}
			// The tail of an app's row («лише перегляд») is not cut either while the pane is open:
			// a row drawn on two lines gives its first line the gap a text would take.
			press(m, "down", "down", "down")
			f = plain(m)
			if size[0] >= 112 && !strings.Contains(f, "лише перегляд") || strings.Contains(f, "лише перег…") {
				t.Errorf("the tail of Antigravity's row is cut:\n%s", f)
			}
		})
	}
}

// The card of a record purrmit took out of its file keeps the column «ЯК Я
// ЦЕ ПОБАЧИВ» with where it was and where its copy is kept; the program text stays under
// «PURRPRINT», not under «ЩО ЦЕ». Also on a launch after the take-out. The window holds the
// card down to those columns under the note of its unpinned version.
func TestTakenOutCardLayout(t *testing.T) {
	in, e := writeInput(t, "claude-desktop-basic")
	m := start(t, in, 120, 44)
	if err := m.Open(tui.ScreenCard, "Claude Desktop/github"); err != nil {
		t.Fatal(err)
	}
	choose(t, m, "Вимкнути")
	do(m, "enter", "enter")
	check := func(when string, m *tui.Model) {
		t.Helper()
		f := plain(m)
		for _, want := range []string{"ЗВІДКИ ЦЕ ВІДОМО", "ДЕ ЗНАЙДЕНО", "ЗБЕРЕЖЕНА КОПІЯ", "Історія змін", "PURRPRINT"} {
			if !strings.Contains(f, want) {
				t.Errorf("%s: no %q:\n%s", when, want, f)
			}
		}
	}
	check("right after", m)
	n := start(t, secondLaunch(inputFor(e)), 120, 44)
	if err := n.Open(tui.ScreenCard, "Claude Desktop/github"); err != nil {
		t.Fatal(err)
	}
	check("next launch", n)
}

// The card of context7 taken out at 112x30 had «■ ДЕ
// КОПІЯ» of its right column alone above ↓. Through the real seam in a jailed home.
func TestTakenOutLabelNotAlone(t *testing.T) {
	for h := 26; h <= 34; h++ {
		in, _ := writeInput(t, "real-shapes")
		m := start(t, in, 112, h)
		if err := m.Open(tui.ScreenCard, "Claude Code/context7"); err != nil {
			t.Fatal(err)
		}
		choose(t, m, "Вимкнути")
		do(m, "enter", "enter")
		wantIn(t, m, "Вимкнено.")
		lines := strings.Split(plain(m), "\n")
		for i, l := range lines {
			if !strings.Contains(l, "■ ") {
				continue
			}
			j := i + 1
			for j < len(lines) && strings.TrimSpace(strings.ReplaceAll(lines[j], "│", "")) == "" {
				j++
			}
			if j < len(lines) && strings.TrimSpace(strings.ReplaceAll(lines[j], "│", "")) == "↓" {
				t.Errorf("112x%d: a step label alone above ↓:\n%s", h, plain(m))
			}
		}
	}
}

// After «Повернуто.» the next Enter acts on the row under the cursor.
func TestHistoryEnterActs(t *testing.T) {
	rows := historyRows()
	rows[0].State, rows[0].UndoneAt = store.StateDone, nil
	w := &historyWriter{rows: rows}
	m := startHistory(t, w, "uk", [2]int{100, 30})
	drive(m, m.Send(key("enter")), 3)
	restored := func() int { return rowOf(plain(m), "Повернуто.") }
	if restored() < 0 {
		t.Fatalf("the first restore:\n%s", plain(m))
	}
	press(m, "down")
	drive(m, m.Send(key("enter")), 3)
	if len(w.calls) != 2 || w.calls[1].id != "old" || w.applies != 2 {
		t.Fatalf("Enter after «Повернуто.» on the next row: calls %v, applies %d\n%s", w.calls, w.applies, plain(m))
	}
}

// «Прибрати» and «Замінити» open on «Скасувати», so a double Enter does
// not confirm them; «Так, вимкнути» keeps its cursor on the yes.
func TestQuestionCursor(t *testing.T) {
	in, e := writeInput(t, "claude-desktop-basic")
	m := start(t, in, 120, 36)
	if err := m.Open(tui.ScreenCard, "Claude Desktop/github"); err != nil {
		t.Fatal(err)
	}
	choose(t, m, "Прибрати")
	do(m, "enter")
	wantIn(t, m, "› Скасувати")
	do(m, "enter")
	if !strings.Contains(read(t, desktopConfig(e)), `"github"`) {
		t.Fatal("a double Enter removed github")
	}
	choose(t, m, "Вимкнути")
	do(m, "enter")
	wantIn(t, m, "› Так, вимкнути")

	w := &historyWriter{rows: historyRows(), steps: []undoStep{{planErr: &tui.WriteError{Fail: tui.FailConflict}}}}
	h := startHistory(t, w, "uk", [2]int{100, 30})
	drive(h, h.Send(key("enter")), 3)
	drive(h, h.Send(key("enter")), 3)
	if len(w.calls) != 1 || w.applies != 0 {
		t.Fatalf("a double Enter replaced: calls %v, applies %d", w.calls, w.applies)
	}
}

// A narrowing to a folder beside the current one says it is not inside
// it; «ширше» stays for a folder that holds the current one.
func TestNarrowSiblingNotWider(t *testing.T) {
	for _, c := range []struct{ typed, want string }{
		{"~/work", "Це ширше, ніж зараз."},
		{"~", "Це ширше, ніж зараз."},
		{"~/outside", "Ця папка поза межами поточного доступу."},
		{"~/work/notes-old", "Ця папка поза межами поточного доступу."},
	} {
		t.Run(c.typed, func(t *testing.T) {
			in, e := writeInput(t, "claude-desktop-basic")
			notes := filepath.Join(e.Home, "work", "notes")
			for _, dir := range []string{notes, filepath.Join(e.Home, "outside"), filepath.Join(e.Home, "work", "notes-old")} {
				if err := os.MkdirAll(dir, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			file := desktopConfig(e)
			fixture := read(t, file)
			doc, err := formats.Parse([]byte(fixture), formats.JSON)
			if err != nil {
				t.Fatal(err)
			}
			args := doc.Root.Path("mcpServers", "filesystem", "args")
			one := fixture[:args.Start] + `["-y","@modelcontextprotocol/server-filesystem",` + strconv.Quote(filepath.ToSlash(notes)) + `]` + fixture[args.End:]
			if err := os.WriteFile(file, []byte(one), 0o600); err != nil {
				t.Fatal(err)
			}
			m := start(t, in, 120, 36)
			if err := m.Open(tui.ScreenCard, "Claude Desktop/filesystem"); err != nil {
				t.Fatal(err)
			}
			choose(t, m, "Звузити до папки")
			do(m, "enter", c.typed, "enter")
			wantIn(t, m, c.want)
			if read(t, file) != one {
				t.Fatal("written before the second Enter")
			}
		})
	}
}

// «Назад» (or Esc) from step 2 of the install keeps the ticks; step 2
// opens again with them.
func TestInstallTicksKept(t *testing.T) {
	for _, back := range []string{"esc", "item"} {
		t.Run(back, func(t *testing.T) {
			f := twoApps()
			m := flowModel(t, f)
			checkLink(m, demo.LinkOK)
			act(m, "enter", "~/Notes", "enter")
			wantScreen(t, m, "install:where")
			wantIn(t, m, "[ ] Claude Code", "[ ] Claude Desktop")
			act(m, "space")
			wantIn(t, m, "[x] Claude Code")
			if back == "esc" {
				act(m, "esc")
			} else {
				choose(t, m, "Назад")
				act(m, "enter")
			}
			wantScreen(t, m, "check:result")
			act(m, "enter", "enter")
			wantScreen(t, m, "install:where")
			wantIn(t, m, "[x] Claude Code", "[ ] Claude Desktop")
		})
	}
}

// No card says its next step twice, in the box of the verdict and under
// «ЩО РОБИТИ» of the trail; with a trail it stands in the trail.
func TestNextStepOnce(t *testing.T) {
	uk := i18n.Loc{Lang: i18n.UK}
	nexts := []string{"Якщо це твоє, скажи, і purrmit запам'ятає.", "Краще вимкнути."}
	for _, size := range [][2]int{{134, 60}, {80, 60}} {
		m := start(t, secondLaunch(demoInput()), size[0], size[1])
		trails := 0
		m.EachCard(func(name string) {
			f := plain(m)
			if strings.Contains(f, strings.ToUpper(uk.T(i18n.CardHowISaw))) {
				trails++
			}
			for _, n := range nexts {
				if c := strings.Count(f, n); c > 1 {
					t.Errorf("%v %s says %q %d times:\n%s", size, name, n, c, f)
				}
			}
		})
		if trails == 0 {
			t.Fatalf("%v: no card with a trail", size)
		}
	}
}

// «Скасувати встановлення» of an install that replaced another release says the
// old release is back, not that nothing is left; an install of a new entry still says so.
func TestUndoOfReplaceSaysVersion(t *testing.T) {
	for _, c := range []struct {
		name string
		keys []string
		want []string
		not  string
	}{
		{"replace", []string{"down", "space", "down", "enter"}, []string{"Скасовано.", "Повернув версію 1.0.0 у Claude Desktop."}, "Нічого не лишилось"},
		{"new", []string{"space", "down", "down", "enter"}, []string{"Скасовано. Нічого не лишилось."}, "Повернув"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFake(tui.InstallOffer{Name: "notes-sync"}, can("claude-code"), tui.InstallTarget{App: "claude-desktop", State: tui.InstallReplace, Was: "1.0.0", Name: "notes-sync"})
			m := flowModel(t, f)
			checkLink(m, demo.LinkOK)
			act(m, "enter")
			wantScreen(t, m, "install:where")
			act(m, c.keys...)
			wantScreen(t, m, "install:done")
			choose(t, m, "Скасувати встановлення")
			act(m, "enter")
			wantIn(t, m, c.want...)
			if strings.Contains(plain(m), c.not) {
				t.Errorf("says %q:\n%s", c.not, plain(m))
			}
		})
	}
}

// The add of the skill says only to restart the app to see it, and its «Повернути» in the history
// that an open app may still run it; neither says the app may write its old settings over it (a
// skill folder is not in its settings). Through the real seam in a jailed home.
func TestSkillRestartLine(t *testing.T) {
	const see, settings = "Перезапусти Claude Code, щоб він побачив зміну.", "старі налаштування поверх"
	in, _ := writeInput(t, "real-shapes")
	m := start(t, in, 134, 40)
	toSkillRow(t, m)
	do(m, "enter", "enter")
	wantIn(t, m, "Додано.", see)
	if strings.Contains(plain(m), settings) {
		t.Errorf("the settings line after the add of a skill:\n%s", plain(m))
	}
	if err := m.Open(tui.ScreenHistory, ""); err != nil {
		t.Fatal(err)
	}
	toLine("поставлено purrmit-check у Claude Code")(t, m)
	do(m, "enter")
	wantSaid(t, m, "Прибрано.", "Якщо Claude Code зараз відкритий, перезапусти його: до того розширення може ще працювати.")
	if strings.Contains(said(m), settings) {
		t.Errorf("the settings line after the undo of a skill:\n%s", plain(m))
	}
}

// «Повернути» of the add of a skill whose folder was removed another
// way says «Вже прибрано.», not «Повернуто.»; no file changes and the row is marked undone.
// Through the real seam in a jailed home.
func TestUndoOfGoneSkill(t *testing.T) {
	in, e := writeInput(t, "real-shapes")
	m := start(t, in, 134, 40)
	toSkillRow(t, m)
	do(m, "enter", "enter")
	wantIn(t, m, "Додано.")
	dir := filepath.Join(e.Home, ".claude", "skills", "purrmit-check")
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := m.Open(tui.ScreenHistory, ""); err != nil {
		t.Fatal(err)
	}
	toLine("поставлено purrmit-check у Claude Code")(t, m)
	do(m, "enter")
	wantIn(t, m, "Вже прибрано.")
	if f := plain(m); strings.Contains(f, "Повернуто.") || strings.Contains(f, "Перезапусти") {
		t.Errorf("the undo of a gone skill says it restored:\n%s", f)
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Errorf("the folder is back: %v", err)
	}
	h, err := store.LoadHistory(e)
	if err != nil {
		t.Fatal(err)
	}
	undone := 0
	for _, r := range h.Rows {
		if r.App == "claude-code" && r.UndoneAt != nil {
			undone++
		}
	}
	if undone != 1 {
		t.Errorf("rows of Claude Code marked undone: %d, want 1", undone)
	}
}

// The rest of the class: an undo of a removal that finds the entry back already says so,
// with no restart line.
func TestUndoAlreadyBack(t *testing.T) {
	w := &historyWriter{rows: historyRows()}
	seam := w.seam()
	undo := seam.Undo
	seam.Undo = func(id string, replace bool) (*tui.Plan, error) {
		p, err := undo(id, replace)
		if p != nil {
			p.AlreadyBack = true
		}
		return p, err
	}
	in := tui.Input{
		Env: envtest.Home(t, "empty"), Language: "uk", Color: true, Version: "test",
		Settings: store.Defaults(), Write: seam,
		Load: func(func(clients.AppResult)) inventory.Inventory { return inventory.Inventory{} },
	}
	m := start(t, in, 120, 36)
	open(tui.ScreenHistory, "")(t, m)
	act(m, "enter")
	wantIn(t, m, "Зараз усе як до зміни.")
	if f := plain(m); strings.Contains(f, "Повернуто.") || strings.Contains(f, "Перезапусти") {
		t.Errorf("says it restored:\n%s", f)
	}
	if w.applies != 1 {
		t.Errorf("applies %d, want 1 (the row is marked)", w.applies)
	}
}

// A required plain variable is no key: the screen, its button and Done speak
// of it as a variable; a key keeps the key words.
func TestPlainVariableWords(t *testing.T) {
	f := newFake(plainVarOffer(), can("claude-desktop"))
	m := flowModel(t, f)
	checkLink(m, demo.LinkOK)
	act(m, "enter", "enter")
	wantScreen(t, m, "install:keys")
	wantIn(t, m, "ЗНАЧЕННЯ ДЛЯ NOTES-SYNC", "Без NOTES_LABEL він не працюватиме.", "Поставити без нього")
	if f := plain(m); strings.Contains(strings.ToLower(f), "ключ") {
		t.Errorf("a plain variable is called a key:\n%s", f)
	}
	act(m, "down", "down", "enter")
	wantScreen(t, m, "install:done")
	wantIn(t, m, "Змінну NOTES_LABEL не задано. Без неї notes-sync не працюватиме.")
	if f := plain(m); strings.Contains(f, "Ключ NOTES_LABEL") {
		t.Errorf("Done calls a plain variable a key:\n%s", f)
	}

	key := newFake(tui.InstallOffer{Name: "notes-sync", Keys: []check.Key{{Name: "NOTES_TOKEN", Secret: true, Required: true}}}, can("claude-desktop"))
	m = flowModel(t, key)
	checkLink(m, demo.LinkOK)
	act(m, "enter", "enter")
	wantScreen(t, m, "install:keys")
	wantIn(t, m, "КЛЮЧ ДЛЯ NOTES-SYNC", "Без ключа NOTES_TOKEN він не працюватиме.", "Поставити без ключа")
}
