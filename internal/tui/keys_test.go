package tui_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/demo"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
)

// The keys table, one test
// per row; wide and narrow where they differ.

func wantMenu(t *testing.T, m *tui.Model, focused bool, section int) {
	t.Helper()
	if m.MenuFocused() != focused || m.Section() != section {
		t.Fatalf("menu focused %v section %d, want %v and %d:\n%s", m.MenuFocused(), m.Section(), focused, section, plain(m))
	}
}

// Row "Menu (sidebar, wide)": ↑↓ switch the section at once and keep the focus in the menu, ←
// does nothing, → Enter Space Esc go into the content.
func TestKeysMenuWide(t *testing.T) {
	m := start(t, secondLaunch(demoInput()), 134, 40)
	press(m, "left")
	wantMenu(t, m, true, 1)
	if f := plain(m); !strings.Contains(f, "→ Enter до вмісту") || !strings.Contains(f, "↑↓ розділ") {
		t.Errorf("the footer of the menu:\n%s", f)
	}
	press(m, "down")
	wantMenu(t, m, true, 2)
	wantScreen(t, m, "apps")
	press(m, "j")
	wantMenu(t, m, true, 3)
	press(m, "k", "up")
	wantMenu(t, m, true, 1)
	press(m, "up", "left", "h")
	wantMenu(t, m, true, 1)
	for _, k := range []string{"right", "l", "enter", "space", "esc"} {
		press(m, k)
		wantMenu(t, m, false, 1)
		wantScreen(t, m, "home")
		press(m, "left")
		wantMenu(t, m, true, 1)
	}
	press(m, "down", "down", "down", "down", "down")
	wantMenu(t, m, true, 5)
}

// Row "Menu (top row, 80 to 111 columns)": ←→ previous / next section, ↓ Enter Esc into the
// content.
func TestKeysMenuNarrow(t *testing.T) {
	for _, w := range []int{100, 80} {
		m := start(t, secondLaunch(demoInput()), w, 30)
		press(m, "left")
		wantMenu(t, m, true, 1)
		if f := plain(m); !strings.Contains(f, "←→ розділ") || !strings.Contains(f, "↓ Enter до вмісту") {
			t.Errorf("%d: the footer of the menu:\n%s", w, f)
		}
		press(m, "right")
		wantMenu(t, m, true, 2)
		press(m, "l", "h")
		wantMenu(t, m, true, 2)
		press(m, "left", "left")
		wantMenu(t, m, true, 1)
		press(m, "up")
		wantMenu(t, m, true, 1)
		for _, k := range []string{"down", "j", "enter", "space", "esc"} {
			press(m, k)
			wantMenu(t, m, false, 1)
			press(m, "left")
			wantMenu(t, m, true, 1)
		}
	}
}

// Row "A list" on Overview: ↑↓ move, ← and Esc to the menu, → on a thing opens its card, on a
// closed group opens it, on an open one moves into it; Enter and Space toggle a header.
func TestKeysList(t *testing.T) {
	m := start(t, secondLaunch(demoInput()), 134, 40)
	c := m.Cursor()
	press(m, "down")
	if m.Cursor() != c+1 {
		t.Fatalf("down: %d → %d", c, m.Cursor())
	}
	press(m, "up")
	if m.Cursor() != c {
		t.Fatalf("up: %d", m.Cursor())
	}
	for _, k := range []string{"left", "esc"} {
		press(m, k)
		wantMenu(t, m, true, 1)
		press(m, "right")
		wantMenu(t, m, false, 1)
		if m.Cursor() != c {
			t.Fatalf("%s and back: the cursor moved %d → %d", k, c, m.Cursor())
		}
	}
	toLine("У ПОРЯДКУ")(t, m)
	at := m.Cursor()
	press(m, "right")
	if !strings.Contains(plain(m), "[-] ✓ У ПОРЯДКУ") || m.Cursor() != at {
		t.Fatalf("→ on a closed header opens it and stays:\n%s", plain(m))
	}
	press(m, "right")
	if m.Cursor() != at+1 || isHeader(selectedLine(m)) {
		t.Fatalf("→ on an open header moves into it: %d → %d", at, m.Cursor())
	}
	toLine("ПОГАНЕ")(t, m)
	press(m, "enter")
	if !strings.Contains(plain(m), "[+] ✗ ПОГАНЕ") || strings.Contains(plain(m), "pdf-tools") {
		t.Fatalf("Enter on an open header closes it:\n%s", plain(m))
	}
	press(m, "space")
	if !strings.Contains(plain(m), "[-] ✗ ПОГАНЕ") {
		t.Fatalf("Space on a closed header opens it:\n%s", plain(m))
	}
	toLine("agent-hub")(t, m)
	press(m, "right")
	wantScreen(t, m, "card:claude-code:agent-hub")
	press(m, "esc")
	toLine("Claude Desktop  3 розширення")(t, m)
	press(m, "enter")
	wantScreen(t, m, "app:Claude Desktop")
}

// Row "A list" on Help and About: ← Esc h to the menu.
func TestKeysListHelp(t *testing.T) {
	m := start(t, secondLaunch(demoInput()), 134, 40)
	for _, k := range []string{"left", "esc", "h"} {
		press(m, "5")
		wantMenu(t, m, false, 5)
		press(m, k)
		wantMenu(t, m, true, 5)
		press(m, "enter")
	}
	if !strings.Contains(plain(m), "← меню") {
		t.Errorf("the footer of help names the menu:\n%s", plain(m))
	}
}

// Row "A list" on the Apps left pane and row "Apps right pane": → Enter Tab l put the focus into
// the right pane, which moves as a list; ← Esc h back onto the same app. Narrow: → and Enter
// open the app's page.
func TestKeysApps(t *testing.T) {
	m := start(t, secondLaunch(demoInput()), 134, 40)
	press(m, "2", "down")
	wantScreen(t, m, "apps")
	for _, in := range []string{"right", "enter", "tab", "l"} {
		for _, out := range []string{"left", "esc", "h"} {
			press(m, in)
			wantScreen(t, m, "apps:Claude Desktop")
			press(m, out)
			wantScreen(t, m, "apps")
			if m.Cursor() != 1 {
				t.Fatalf("%s then %s: back on row %d, want 1", in, out, m.Cursor())
			}
		}
	}
	if !strings.Contains(plain(m), "← меню") {
		t.Errorf("the footer of the apps list:\n%s", plain(m))
	}
	press(m, "right")
	if !strings.Contains(plain(m), "← до застосунків") {
		t.Errorf("the footer of the right pane:\n%s", plain(m))
	}
	c := m.Cursor()
	press(m, "up")
	if m.Cursor() == c {
		t.Fatal("up moves in the right pane")
	}
	press(m, "down", "enter")
	wantScreen(t, m, "card:claude-desktop:bypass-permissions-mode")
	press(m, "esc")
	wantScreen(t, m, "apps:Claude Desktop")
	if m.Cursor() != c {
		t.Errorf("back from the card onto row %d, want %d", m.Cursor(), c)
	}

	n := start(t, secondLaunch(demoInput()), 100, 30)
	press(n, "2", "right")
	wantScreen(t, n, "app:Claude Code")
	press(n, "esc", "down", "enter")
	wantScreen(t, n, "app:Claude Desktop")
	press(n, "left")
	wantScreen(t, n, "apps")
	if n.Cursor() != 1 {
		t.Errorf("narrow: back on row %d, want 1", n.Cursor())
	}
}

// Row "Card": ←→ and h l switch the tabs, → never answers, ← on "Суть" goes back onto the same row
// and scroll of the list.
func TestKeysCard(t *testing.T) {
	m := start(t, secondLaunch(demoInput()), 134, 18)
	toLine("web-clipper")(t, m)
	cursor, scroll := m.Cursor(), m.Scroll()
	if scroll == 0 {
		t.Fatalf("the window is expected to scroll:\n%s", plain(m))
	}
	before, _ := m.Judgement("VS Code/web-clipper")
	press(m, "enter")
	wantScreen(t, m, "card:vscode:web-clipper")
	for _, k := range [][2]string{{"right", "left"}, {"l", "h"}} {
		press(m, k[0])
		if m.CardTab() != 1 {
			t.Fatalf("%s: tab %d", k[0], m.CardTab())
		}
		press(m, k[0])
		wantScreen(t, m, "card:vscode:web-clipper")
		if m.CardTab() != 1 {
			t.Fatalf("%s twice: tab %d", k[0], m.CardTab())
		}
		press(m, k[1])
		if m.CardTab() != 0 {
			t.Fatalf("%s: tab %d", k[1], m.CardTab())
		}
	}
	if after, _ := m.Judgement("VS Code/web-clipper"); after.Verdict != before.Verdict || !after.Answered.Equal(before.Answered) {
		t.Fatalf("→ answered: %+v", after)
	}
	press(m, "left")
	wantScreen(t, m, "home")
	if m.Cursor() != cursor || m.Scroll() != scroll {
		t.Errorf("← on Суть: cursor %d→%d, scroll %d→%d", cursor, m.Cursor(), scroll, m.Scroll())
	}
	press(m, "enter", "backspace")
	wantScreen(t, m, "home")
	press(m, "enter", "esc")
	wantScreen(t, m, "home")
	if m.Cursor() != cursor || m.Scroll() != scroll {
		t.Errorf("Esc: cursor %d→%d, scroll %d→%d", cursor, m.Cursor(), scroll, m.Scroll())
	}
}

// Row "Settings": ←→ choose the value, Esc to the menu.
func TestKeysSettings(t *testing.T) {
	m := start(t, secondLaunch(demoInput()), 134, 40)
	press(m, "4")
	wantScreen(t, m, "settings")
	press(m, "right")
	if m.Settings().Language != store.LanguageUK {
		t.Fatalf("→: %+v", m.Settings())
	}
	press(m, "left")
	if m.Settings().Language != store.LanguageSystem || m.MenuFocused() {
		t.Fatalf("←: %+v", m.Settings())
	}
	press(m, "esc")
	wantMenu(t, m, true, 4)
	if !strings.Contains(plain(m), "до вмісту") {
		t.Errorf("the footer of the menu:\n%s", plain(m))
	}
	press(m, "enter")
	wantMenu(t, m, false, 4)
	if !strings.Contains(plain(m), "Esc меню") {
		t.Errorf("the footer of settings names the menu:\n%s", plain(m))
	}
}

// Rows "3 Перевірка": typing, Esc with text clears and keeps typing, Esc on the empty field leaves
// typing, ← and Esc with the field not focused go to the menu, Enter focuses it.
func TestKeysLinkEsc(t *testing.T) {
	m := start(t, secondLaunch(demoInput()), 134, 40)
	press(m, "3")
	if m.Typing() {
		t.Fatal("a digit opens the section without the keyboard")
	}
	press(m, "enter")
	if !m.Typing() {
		t.Fatal("Enter focuses the field")
	}
	press(m, "abc", "left")
	if !m.Typing() || m.MenuFocused() {
		t.Fatal("← in the field moves the cursor")
	}
	// 1. Esc with text: cleared, still typing.
	press(m, "esc")
	if m.Field() != "" || !m.Typing() {
		t.Fatalf("Esc with text: %q typing %v", m.Field(), m.Typing())
	}
	// 2. Esc on the empty field: typing ends, the section stays.
	press(m, "esc")
	if m.Typing() || m.MenuFocused() || m.Section() != 3 {
		t.Fatalf("Esc on the empty field: typing %v menu %v", m.Typing(), m.MenuFocused())
	}
	// 3. Esc and ← with the field not focused: the menu.
	press(m, "esc")
	wantMenu(t, m, true, 3)
	press(m, "right", "left")
	wantMenu(t, m, true, 3)
}

// A digit from the menu switches the section and puts the focus into its content.
func TestDigitFromMenu(t *testing.T) {
	for _, w := range []int{134, 80} {
		m := start(t, secondLaunch(demoInput()), w, 30)
		press(m, "left", "2")
		wantMenu(t, m, false, 2)
		press(m, "left", "3")
		wantMenu(t, m, false, 3)
		if m.Typing() {
			t.Error("a digit does not start typing")
		}
		press(m, "left", "1")
		wantMenu(t, m, false, 1)
		wantScreen(t, m, "home")
	}
}

// A click on a menu item switches the section and puts the focus into its content, from the menu
// too, in both layouts.
func TestClickMenuItem(t *testing.T) {
	m := start(t, secondLaunch(demoInput()), 134, 40)
	press(m, "left")
	m.Send(tea.MouseClickMsg{X: 5, Y: tui.MenuRow(4), Button: tea.MouseLeft})
	wantMenu(t, m, false, 4)
	n := start(t, secondLaunch(demoInput()), 80, 24)
	press(n, "left")
	n.Send(tea.MouseClickMsg{X: n.MenuX(2), Y: 0, Button: tea.MouseLeft})
	wantMenu(t, n, false, 2)
}

// Out to the menu, through other sections and back: the content keeps its selection and scroll.
func TestFocusRestore(t *testing.T) {
	m := start(t, secondLaunch(demoInput()), 134, 18)
	toLine("web-clipper")(t, m)
	cursor, scroll := m.Cursor(), m.Scroll()
	press(m, "left", "down", "down", "up", "up", "right")
	wantMenu(t, m, false, 1)
	if m.Cursor() != cursor || m.Scroll() != scroll {
		t.Errorf("cursor %d→%d, scroll %d→%d", cursor, m.Cursor(), scroll, m.Scroll())
	}
	// The apps section too, with its right pane.
	press(m, "2", "down", "right", "down", "left", "left", "up", "down", "right")
	wantScreen(t, m, "apps")
	if m.Cursor() != 1 {
		t.Errorf("apps: row %d, want 1", m.Cursor())
	}
}

// The menu has no gap: "4 Налаштування" is the row under "3 Перевірка".
func TestMenuWithoutGap(t *testing.T) {
	m := start(t, secondLaunch(demoInput()), 134, 40)
	if a, b := lineOf(t, m, "3 Перевірка"), lineOf(t, m, "4 Налаштування"); b != a+1 {
		t.Errorf("Перевірка on line %d, Налаштування on %d", a, b)
	}
	if tui.MenuRow(4) != tui.MenuRow(3)+1 {
		t.Error("menuRow keeps a gap")
	}
}

// The bottom of the sidebar: the time of the scan, the network, the word of the demo, the version;
// the wide header keeps only the counts; a short window drops the version first, the time stays.
func TestSidebarBottom(t *testing.T) {
	for _, c := range []struct {
		lookups string
		net     string
	}{{store.LookupsYes, "онлайн: увімкнено"}, {store.LookupsNo, "онлайн: вимкнено"}, {"", "онлайн: вимкнено"}} {
		in := secondLaunch(demoInput())
		in.Settings.Lookups = c.lookups
		m := start(t, in, 134, 40)
		lines := strings.Split(plain(m), "\n")
		bottom := []string{"перевірено о 14:05", c.net, "демо-режим", "test"}
		for i, want := range bottom {
			if got := strings.TrimSpace(strings.SplitN(lines[len(lines)-7+i], "│", 2)[0]); got != want {
				t.Errorf("%q: line %d of the bottom %q, want %q:\n%s", c.lookups, i, got, want, plain(m))
			}
		}
		if strings.Contains(lines[1], c.net) || !strings.Contains(lines[1], "27 розширень · 5 застосунків") {
			t.Errorf("%q: the wide header: %q", c.lookups, lines[1])
		}
	}
	// Short: the menu, a blank row, then as many rows as fit; the time stays.
	m := start(t, secondLaunch(demoInput()), 134, 16)
	f := plain(m)
	if !strings.Contains(f, "перевірено о 14:05") || strings.Contains(f, "test") {
		t.Errorf("a short window keeps the time and drops the version:\n%s", f)
	}
	// Narrow: no sidebar; time and network on the right of the header.
	n := start(t, secondLaunch(demoInput()), 100, 30)
	if l := strings.Split(plain(n), "\n")[1]; !strings.Contains(l, "онлайн: увімкнено · перевірено о 14:05") {
		t.Errorf("narrow header: %q", l)
	}
}

// Only the demo says what it is; the real program has no line about the computer.
func TestSidebarSaysDemoOnlyInTheDemo(t *testing.T) {
	for lang, want := range map[string]string{"uk": "демо-режим", "en": "demo mode"} {
		real, _ := realInput(t, "claude-code-basic")
		demo := demoInput()
		real.Language, demo.Language = lang, lang
		labels := func(in tui.Input) []string {
			var out []string
			for _, line := range strings.Split(plain(start(t, secondLaunch(in), 134, 40)), "\n") {
				if cell, _, ok := strings.Cut(line, "│"); ok && strings.TrimSpace(cell) != "" {
					out = append(out, strings.TrimSpace(cell))
				}
			}
			return out
		}
		inDemo, inReal := labels(demo), labels(real)
		if !slices.Contains(inDemo, want) {
			t.Errorf("%s: the demo does not say %q: %q", lang, want, inDemo)
		}
		for _, l := range append(inReal, inDemo...) {
			if strings.Contains(l, "комп'ютер") || strings.Contains(l, "computer") {
				t.Errorf("%s: a line about the computer: %q", lang, l)
			}
		}
		if slices.Contains(inReal, want) || len(inReal) != len(inDemo)-1 {
			t.Errorf("%s: the real program: %q, the demo: %q", lang, inReal, inDemo)
		}
	}
}

// A space typed into a field stays where it was typed ("a", Space, "b" read
// "ab"), in the check field and in the search.
func TestTypedSpacesStay(t *testing.T) {
	m := start(t, secondLaunch(demoInput()), 134, 40)
	press(m, "3", "enter", "a", "space", "b", "space", "space")
	if m.Field() != "a b  " {
		t.Errorf("check field: %q", m.Field())
	}
	press(m, "left", "left", "left", "space")
	if m.Field() != "a  b  " {
		t.Errorf("a space typed at the cursor: %q", m.Field())
	}
	press(m, "esc", "esc", "esc", "1", "/", "no", "space", "x")
	if m.SearchText() != "no x" {
		t.Errorf("search: %q", m.SearchText())
	}
}

// The narrow header: when the line does not fit, the scan time goes
// first, then the counts; the network state stays, it says whether purrmit talks to the internet.
func TestNarrowHeaderKeepsNetwork(t *testing.T) {
	for _, c := range []struct {
		w          int
		want, gone []string
	}{
		{100, []string{"27 розширень · 5 застосунків", "онлайн: увімкнено", "перевірено о 14:05"}, nil},
		{80, []string{"27 розширень · 5 застосунків", "онлайн: увімкнено"}, []string{"перевірено"}},
		{60, []string{"онлайн: увімкнено"}, []string{"перевірено", "розширень"}},
	} {
		m := start(t, secondLaunch(demoInput()), c.w, 24)
		press(m, "2")
		head := strings.Split(plain(m), "\n")[1]
		for _, s := range c.want {
			if !strings.Contains(head, s) {
				t.Errorf("%d: no %q in %q", c.w, s, head)
			}
		}
		for _, s := range c.gone {
			if strings.Contains(head, s) {
				t.Errorf("%d: %q should be dropped from %q", c.w, s, head)
			}
		}
	}
}

// A scan from another day ("перевірено 4 грудня, 14:32" was cut to 19
// cells and lost its time): in the sidebar the day and the time take two lines; the narrow
// header keeps one.
func TestSidebarScanFromAnotherDay(t *testing.T) {
	for _, c := range []struct {
		after     time.Duration
		uk, en    [2]string
		narrowOne string
	}{
		{11 * time.Hour, [2]string{"перевірено вчора", "о 14:05"}, [2]string{"checked yesterday", "at 14:05"}, "перевірено вчора, 14:05"},
		{60 * time.Hour, [2]string{"перевірено 4 грудня", "о 14:05"}, [2]string{"checked December 4", "at 14:05"}, "перевірено 4 грудня, 14:05"},
	} {
		for _, size := range [][2]int{{134, 40}, {112, 30}} {
			for _, lang := range []string{localeUK, localeEN} {
				in := secondLaunch(demoInput())
				in.Locale = lang
				clock := demo.Now
				e := *in.Env
				e.Now = func() time.Time { return clock }
				in.Env = &e
				m := start(t, in, size[0], size[1])
				clock = demo.Now.Add(c.after)
				m.Send(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
				want := c.uk
				if lang == localeEN {
					want = c.en
				}
				lines := strings.Split(plain(m), "\n")
				at := -1
				for y, l := range lines {
					if strings.TrimSpace(strings.SplitN(l, "│", 2)[0]) == want[0] {
						at = y
					}
				}
				if at < 0 || strings.TrimSpace(strings.SplitN(lines[at+1], "│", 2)[0]) != want[1] {
					t.Errorf("%v %s +%v: no %q then %q:\n%s", size, lang, c.after, want[0], want[1], plain(m))
				}
			}
		}
		in := secondLaunch(demoInput())
		clock := demo.Now
		e := *in.Env
		e.Now = func() time.Time { return clock }
		in.Env = &e
		n := start(t, in, 112, 30)
		n.Send(tea.WindowSizeMsg{Width: 100, Height: 30})
		clock = demo.Now.Add(c.after)
		n.Send(tea.WindowSizeMsg{Width: 100, Height: 30})
		if head := strings.Split(plain(n), "\n")[1]; !strings.Contains(head, c.narrowOne) {
			t.Errorf("narrow header +%v: %q", c.after, head)
		}
	}
	// A short window: the two lines are one item, the last to go.
	in := secondLaunch(demoInput())
	clock := demo.Now
	e := *in.Env
	e.Now = func() time.Time { return clock }
	in.Env = &e
	m := start(t, in, 134, 16)
	clock = demo.Now.Add(11 * time.Hour)
	m.Send(tea.WindowSizeMsg{Width: 134, Height: 16})
	if f := plain(m); !strings.Contains(f, "перевірено вчора") || !strings.Contains(f, "о 14:05") || strings.Contains(f, "демо-режим") {
		t.Errorf("a short window keeps both lines of the time:\n%s", f)
	}
}
