package tui_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/demo"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
)

func wantScreen(t *testing.T, m *tui.Model, want string) {
	t.Helper()
	if got := m.Screen(); got != want {
		t.Fatalf("screen %q, want %q\n%s", got, want, plain(m))
	}
}

// Home → app → plugin → back → card → back → back, with keys; Esc on the root of a section
// puts the focus into the menu.
func TestNavigateHomeAppCardBack(t *testing.T) {
	m := start(t, secondLaunch(demoInput()), 120, 36)
	wantScreen(t, m, "home")
	toLine("16 розширень")(t, m)
	press(m, "enter")
	wantScreen(t, m, "app:Claude Code")
	// Nothing in the plugins is flagged, so their group starts closed.
	toLine("Плагіни")(t, m)
	press(m, "enter")
	toLine("team-tools")(t, m)
	press(m, "enter")
	wantScreen(t, m, "app:Claude Code:team-tools")
	press(m, "j", "enter")
	wantScreen(t, m, "card:claude-code:docs")
	if !strings.Contains(plain(m), "Частина плагіна team-tools.") {
		t.Error("a part of a plugin says so")
	}
	press(m, "esc", "esc")
	wantScreen(t, m, "app:Claude Code")
	toLine("api-docs")(t, m)
	press(m, "enter")
	wantScreen(t, m, "card:claude-code:api-docs")
	press(m, "esc", "esc")
	wantScreen(t, m, "home")
	press(m, "esc")
	wantScreen(t, m, "home")
	if !m.MenuFocused() {
		t.Error("Esc on the root of a section puts the focus into the menu")
	}
	if cmd := m.Send(key("q")); cmd == nil || cmd() != tea.Quit() {
		t.Error("q quits")
	}
}

// "/" searches over the names of every extension of every app.
func TestSearch(t *testing.T) {
	m := start(t, secondLaunch(demoInput()), 120, 80)
	press(m, "/")
	wantScreen(t, m, "search")
	press(m, "FILE")
	if f := plain(m); !strings.Contains(f, "filesystem") || strings.Contains(f, "github") {
		t.Fatalf("search for FILE:\n%s", f)
	}
	press(m, "enter")
	wantScreen(t, m, "card:claude-desktop:filesystem")
	press(m, "esc")
	press(m, "backspace", "backspace", "backspace", "backspace", "plugin")
	if f := plain(m); !strings.Contains(f, "Нічого не знайдено.") {
		t.Fatalf("no hit:\n%s", f)
	}
	press(m, "esc") // clears the query
	if f := plain(m); !strings.Contains(f, "github") || !strings.Contains(f, "session-start") {
		t.Fatalf("an empty query lists everything, plugin parts included:\n%s", f)
	}
	press(m, "esc")
	wantScreen(t, m, "home")
}

// Typing anywhere on home opens the section "Перевірка" with the text in its field; digits and
// shortcut keys are typed there; ← → move the cursor; Esc clears the text, Esc on the empty field
// leaves typing, and then the digits switch sections again.
func TestTypingGoesToLinkField(t *testing.T) {
	m := start(t, secondLaunch(demoInput()), 120, 36)
	press(m, "github.com/kvitka-labs/notes-sync")
	wantScreen(t, m, "link")
	if m.Field() != "github.com/kvitka-labs/notes-sync" || m.Section() != 3 {
		t.Fatalf("field %q, section %d", m.Field(), m.Section())
	}
	// In the field, shortcut keys, digits and h / l type too.
	press(m, "q/?,12hl")
	if m.Field() != "github.com/kvitka-labs/notes-syncq/?,12hl" || m.Section() != 3 {
		t.Fatalf("field %q, section %d", m.Field(), m.Section())
	}
	// Enter checks the link; Esc cancels and comes back to the field, the text still in it.
	press(m, "enter")
	wantScreen(t, m, "check:running")
	press(m, "esc")
	wantScreen(t, m, "link")
	if m.Depth() != 1 || !m.Typing() {
		t.Error("Esc on the progress goes back to the field, typing")
	}
	press(m, "backspace", "backspace", "backspace")
	if m.Field() != "github.com/kvitka-labs/notes-syncq/?,1" {
		t.Errorf("backspace: %q", m.Field())
	}
	// ← → move the cursor inside the text: typing and Backspace act there.
	press(m, "left", "left", "X", "right", "backspace")
	if m.Field() != "github.com/kvitka-labs/notes-syncq/?X1" || m.MenuFocused() {
		t.Errorf("the cursor: %q", m.Field())
	}
	// Esc with text clears the field and keeps typing: the next digit is typed.
	press(m, "esc")
	wantScreen(t, m, "link")
	if m.Field() != "" {
		t.Errorf("Esc with text clears the field: %q", m.Field())
	}
	press(m, "2")
	if m.Field() != "2" || m.Section() != 3 {
		t.Errorf("after the clear the field still types: %q, section %d", m.Field(), m.Section())
	}
	press(m, "ctrl+u")
	if m.Field() != "" {
		t.Errorf("Ctrl+U clears the field: %q", m.Field())
	}
	// Esc on the empty field leaves typing: the digit switches the section.
	press(m, "esc", "1")
	wantScreen(t, m, "home")
	// The section opened by its digit does not take the keyboard: ← and Esc go to the menu,
	// Enter focuses the field.
	press(m, "3", "left")
	if !m.MenuFocused() || m.Section() != 3 {
		t.Fatalf("← on the field not focused: menu %v, section %d", m.MenuFocused(), m.Section())
	}
	press(m, "right", "esc")
	if !m.MenuFocused() {
		t.Fatal("Esc on the field not focused goes to the menu")
	}
	press(m, "enter", "enter", "2")
	if m.Field() != "2" || m.Section() != 3 {
		t.Errorf("Enter focuses the field: %q, section %d", m.Field(), m.Section())
	}
	press(m, "esc", "esc", "1")
	wantScreen(t, m, "home")
	m.Send(tea.PasteMsg{Content: "npx -y @acme/notes\x1b[31m\n"})
	wantScreen(t, m, "link")
	if m.Field() != "npx -y @acme/notes" {
		t.Errorf("paste on home opens the check, one sanitized line: %q", m.Field())
	}
}

// Clicks open what they hit, the wheel moves the selection, a click on the crumbs goes back, a
// click on a group header opens or closes it.
func TestMouse(t *testing.T) {
	for _, size := range [][2]int{{134, 46}, {80, 46}} {
		m := start(t, secondLaunch(demoInput()), size[0], size[1])
		x := 4
		if size[0] >= 112 {
			x = 30
		}
		row := lineOf(t, m, "Claude Desktop  3 розширення")
		m.Send(tea.MouseClickMsg{X: x, Y: row, Button: tea.MouseLeft})
		wantScreen(t, m, "app:Claude Desktop")
		// The servers are fine: their group is closed; a click on its header opens it.
		header := lineOf(t, m, "MCP-сервери")
		if f := plain(m); strings.Contains(f, "github") || !strings.Contains(f, "[+] MCP-сервери") {
			t.Fatalf("%v: a kind with nothing flagged starts closed:\n%s", size, f)
		}
		m.Send(tea.MouseClickMsg{X: x, Y: header, Button: tea.MouseLeft})
		if f := plain(m); !strings.Contains(f, "github") || !strings.Contains(f, "[-] MCP-сервери") {
			t.Fatalf("%v: a click on the header opens the group:\n%s", size, f)
		}
		// The wheel moves the selection, from the header down to the server github.
		for range 10 {
			if strings.Contains(selectedLine(m), "github") {
				break
			}
			m.Send(tea.MouseWheelMsg{X: x, Y: 3, Button: tea.MouseWheelDown})
		}
		press(m, "enter")
		wantScreen(t, m, "card:claude-desktop:github")
		m.Send(tea.MouseClickMsg{X: x, Y: 1, Button: tea.MouseLeft})
		wantScreen(t, m, "app:Claude Desktop")
		// A second click on the header closes the group again.
		m.Send(tea.MouseClickMsg{X: x, Y: header, Button: tea.MouseLeft})
		if f := plain(m); strings.Contains(f, "github") {
			t.Fatalf("%v: a second click closes it:\n%s", size, f)
		}
	}
}

func lineOf(t *testing.T, m *tui.Model, text string) int {
	t.Helper()
	for i, l := range strings.Split(plain(m), "\n") {
		if strings.Contains(l, text) {
			return i
		}
	}
	t.Fatalf("no line with %q:\n%s", text, plain(m))
	return -1
}

// Settings: language and lookups change, are saved in the sandbox store and the screen redraws
// in the new language at once.
func TestSettingsSaved(t *testing.T) {
	in, e := realInput(t, "claude-code-basic")
	in = secondLaunch(in)
	m := start(t, in, 120, 36)
	press(m, ",")
	wantScreen(t, m, "settings")
	press(m, "enter") // system → Українська
	if s, _, _ := store.LoadSettings(e); s.Language != store.LanguageUK {
		t.Fatalf("saved %+v", s)
	}
	press(m, "enter") // → English
	if !strings.Contains(plain(m), "Language") || m.Lang() != i18n.EN {
		t.Fatalf("not redrawn in English:\n%s", plain(m))
	}
	press(m, "down", "enter")
	s, _, _ := store.LoadSettings(e)
	if s.Language != store.LanguageEN || s.Lookups != store.LookupsNo {
		t.Fatalf("saved %+v", s)
	}
	press(m, "esc")
	wantScreen(t, m, "settings")
	if !m.MenuFocused() {
		t.Fatal("Esc on settings goes to the menu")
	}
	press(m, "1")
	// The network state moved from the header to the bottom of the sidebar.
	if f := plain(m); !strings.Contains(f, "lookups off") || !strings.Contains(f, "YOUR APPS") {
		t.Fatalf("home in English and offline:\n%s", f)
	}
	press(m, ",", "up", "left", "left") // the section keeps its row; English → Українська → як у системі
	if s, _, _ := store.LoadSettings(e); s.Language != store.LanguageSystem || m.Lang() != i18n.UK {
		t.Fatalf("back to the system language (uk locale): %+v %v", s, m.Lang())
	}
	press(m, "down", "down", "down", "down", "enter")
	wantScreen(t, m, "about")
	press(m, "esc", "up", "up", "enter")
	wantScreen(t, m, "settings") // the agent skill is not offered without a writer: nothing opens
}

// A failing store shows a line and keeps the change for the session.
func TestSettingsSaveFails(t *testing.T) {
	in := secondLaunch(demoInput())
	in.Save = func(store.Settings) error { return errors.New("read-only") }
	m := start(t, in, 120, 36)
	press(m, ",", "enter")
	if f := plain(m); !strings.Contains(f, "Не вдалося зберегти налаштування.") {
		t.Fatalf("no save error:\n%s", f)
	}
	if m.Settings().Language != store.LanguageUK {
		t.Error("the change still applies")
	}
}

// The language follows the setting, then the locale.
func TestLanguageSource(t *testing.T) {
	in := secondLaunch(demoInput())
	in.Locale = "en_US.UTF-8"
	if tui.New(in).Lang() != i18n.EN {
		t.Error("locale en")
	}
	in.Settings.Language = store.LanguageUK
	if tui.New(in).Lang() != i18n.UK {
		t.Error("setting uk wins over the locale")
	}
}

// First run: the question is asked once; both answers are saved; Esc means no.
func TestLookupsQuestion(t *testing.T) {
	for _, tc := range []struct {
		keys []string
		want string
	}{
		// The cursor starts on the recommended answer: a bare Enter says yes, and the card says
		// what is sent.
		{[]string{"enter"}, store.LookupsYes},
		{[]string{"up", "enter"}, store.LookupsYes},
		{[]string{"down", "enter"}, store.LookupsNo},
		{[]string{"down", "up", "enter"}, store.LookupsYes},
		{[]string{"esc"}, store.LookupsNo},
	} {
		in, e := realInput(t, "claude-code-basic")
		m := start(t, in, 120, 36)
		if !m.Asking() {
			t.Fatal("first run asks")
		}
		press(m, tc.keys...)
		if m.Asking() {
			t.Fatal("answered")
		}
		s, exists, _ := store.LoadSettings(e)
		if !exists || s.Lookups != tc.want {
			t.Errorf("%v: saved %+v", tc.keys, s)
		}
		// The next launch: no question, no greeting.
		in2 := inputFor(e)
		in2.Settings, in2.FirstRun = s, false
		m2 := start(t, in2, 120, 36)
		if m2.Asking() || strings.Contains(plain(m2), "Знайдено ") {
			t.Errorf("second launch asks or greets:\n%s", plain(m2))
		}
	}
}

// A "yes" saved by a build that did no lookups is asked again.
func TestLookupsAnswerOfAnOlderBuildAsksAgain(t *testing.T) {
	in, e := realInput(t, "claude-code-basic")
	if err := os.MkdirAll(e.StateDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.StateDir(), "settings.json"), []byte(`{"schema": 1, "language": "uk", "lookups": "yes"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s, _, _ := store.LoadSettings(e)
	in.Settings, in.FirstRun = s, false
	if m := start(t, in, 120, 36); !m.Asking() {
		t.Fatalf("an answer to the older question counts as consent:\n%s", plain(m))
	}
}

func TestQuestionByMouse(t *testing.T) {
	m := start(t, demoInput(), 80, 24)
	m.Send(tea.MouseClickMsg{X: 10, Y: lineOf(t, m, "Ні, тільки на комп'ютері"), Button: tea.MouseLeft})
	if m.Asking() || m.Settings().Lookups != store.LookupsNo {
		t.Fatalf("click on the second choice: %+v", m.Settings())
	}
}

// The scan screen shows only when discovery takes longer than the delay.
func TestScanOnlyWhenSlow(t *testing.T) {
	in := demoInput()
	fast := tui.New(in)
	fast.Send(tea.WindowSizeMsg{Width: 120, Height: 36})
	if fast.Frame() != "" {
		t.Error("nothing is drawn before the delay")
	}
	fast.LoadNow()
	fast.ScanSlow()
	if strings.Contains(plain(fast), "Пошук AI") {
		t.Error("a scan that finished in time is never shown")
	}
	slow := tui.New(in)
	slow.Send(tea.WindowSizeMsg{Width: 120, Height: 36})
	slow.ScanSlow()
	if f := plain(slow); !strings.Contains(f, "Пошук AI-застосунків на твоєму комп'ютері.") || !strings.Contains(f, "Claude Code       пошук…") {
		t.Fatalf("slow scan:\n%s", f)
	}
	slow.ScanApp(demo.Inventory().Apps[0])
	if f := plain(slow); !strings.Contains(f, "Claude Code       знайдено") || !strings.Contains(f, "Claude Desktop    пошук…") {
		t.Fatalf("lines update in place:\n%s", f)
	}
}

// The real program: the first frame of a home with 200 extensions is drawn within 1 s.
func TestFirstFrame200(t *testing.T) {
	in := secondLaunch(inputFor(homeWith200(t)))
	began := time.Now()
	tm := teatest.NewTestModel(t, tui.New(in), teatest.WithInitialTermSize(120, 36))
	teatest.WaitFor(t, tm.Output(), func(b []byte) bool {
		return bytes.Contains(b, []byte("200 розширень"))
	}, teatest.WithDuration(time.Second), teatest.WithCheckInterval(10*time.Millisecond))
	t.Logf("first frame after %v", time.Since(began))
	tm.Send(key("q"))
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))
}

// The list of 200 scrolls and keeps the cursor in view; counts stay exact.
func TestTwoHundredScroll(t *testing.T) {
	m := start(t, secondLaunch(inputFor(homeWith200(t))), 80, 24)
	// The 200 things worth a look come first, the app is the last row.
	press(m, "end", "enter")
	wantScreen(t, m, "app:Claude Code")
	if !strings.Contains(plain(m), "200 розширень") {
		t.Fatal("count")
	}
	for range 150 {
		press(m, "down")
	}
	if l, f := selectedLine(m), plain(m); !strings.Contains(l, "▲ server-") || strings.Contains(f, "server-000") {
		t.Fatalf("cursor out of view:\n%s", f)
	}
	m.Send(key("end"))
	press(m, "enter")
	wantScreen(t, m, "card:claude-code:server-199")
}

// Levels read without colour: symbol and word always there.
func TestLevelsWithoutColour(t *testing.T) {
	in := secondLaunch(demoInput())
	in.Color = false
	m := start(t, in, 100, 60)
	if err := m.Open(tui.ScreenCard, "Claude Desktop/github"); err != nil {
		t.Fatal(err)
	}
	f := m.Frame()
	for _, want := range []string{"● широко", "◐ обмежено", "· немає"} {
		if !strings.Contains(f, want) {
			t.Errorf("no %q:\n%s", want, f)
		}
	}
	if err := m.Open(tui.ScreenCard, "Codex/runner"); err != nil {
		t.Fatal(err)
	}
	if f := m.Frame(); strings.Contains(f, "невідомо") {
		t.Errorf("a card lists only the lines whose level is known:\n%s", f)
	}
}

// No frame shows a key value: every card, list and search of the secrets home.
func TestNoSecretsInFrames(t *testing.T) {
	in, _ := realInput(t, "claude-code-secrets")
	for _, size := range [][2]int{{120, 36}, {80, 24}} {
		m := start(t, secondLaunch(in), size[0], size[1])
		envtest.AssertNoSecrets(t, "home", m.Frame())
		cards := 0
		for i := range 12 {
			if err := m.Open(tui.ScreenApp, "Claude Code"); err != nil {
				t.Fatal(err)
			}
			envtest.AssertNoSecrets(t, "app list", m.Frame())
			for range i {
				press(m, "down")
			}
			press(m, "enter")
			envtest.AssertNoSecrets(t, "card", m.Frame())
			if strings.HasPrefix(m.Screen(), "card:") {
				cards++
			}
			for m.Depth() > 1 {
				press(m, "esc")
			}
		}
		if cards < 6 {
			t.Errorf("%v: only %d cards opened", size, cards)
		}
		press(m, "/")
		envtest.AssertNoSecrets(t, "search", m.Frame())
	}
}

// Card actions come from the provider; read-only apps and managed entries have none; Enter on an
// action prepares it with the plugin for a part of a plugin.
func TestCardActions(t *testing.T) {
	in := secondLaunch(demoInput())
	var got []string
	w := *in.Write
	in.Write = &w
	prepare := w.Prepare
	w.Prepare = func(app *clients.AppResult, e *model.Extension, a tui.Action) (*tui.Plan, error) {
		got = append(got, e.Name)
		return prepare(app, e, a)
	}
	m := start(t, in, 120, 36)
	if err := m.Open(tui.ScreenCard, "Claude Code/brainstorming"); err != nil {
		t.Fatal(err)
	}
	press(m, "down", "enter")
	if len(got) != 1 || got[0] != "superpowers" {
		t.Errorf("act on the plugin: %v", got)
	}
	for _, name := range []string{"Antigravity/browser", "Claude Code/company-wiki"} {
		if err := m.Open(tui.ScreenCard, name); err != nil {
			t.Fatal(err)
		}
		if f := plain(m); strings.Contains(f, "Вимкнути") || strings.Contains(f, "Прибрати") {
			t.Errorf("%s has actions:\n%s", name, f)
		}
	}
}

// A thing of home opens its card; Esc comes back onto the same row.
func TestItemOpensCard(t *testing.T) {
	m := start(t, secondLaunch(demoInput()), 120, 36)
	press(m, "enter")
	wantScreen(t, m, "card:claude-code:pdf-tools")
	press(m, "esc")
	toLine("agent-hub")(t, m)
	press(m, "enter")
	wantScreen(t, m, "card:claude-code:agent-hub")
	press(m, "esc")
	toLine("flow-mcp")(t, m)
	press(m, "enter")
	wantScreen(t, m, "card:claude-code:flow-mcp")
}

// Groups of home: none flagged on a calm home; the demo lists every thing in its
// group, bad first, with no "ще N"; the fine things wait behind a closed group whose count is the
// number of its rows.
func TestItemsBlock(t *testing.T) {
	in, _ := realInput(t, "claude-code-hooks")
	if f := plain(start(t, secondLaunch(in), 120, 36)); strings.Contains(f, "▲") || !strings.Contains(f, "✓ Поганого не знайдено, нового з минулого разу немає.") || strings.Contains(f, "ПОГАНЕ") {
		t.Errorf("a calm home lists nothing:\n%s", f)
	}
	m := start(t, secondLaunch(demoInput()), 120, 40)
	f := plain(m)
	if !strings.Contains(f, "Є погане: 1. І ще 3 речі, на які варто глянути.") || strings.Contains(f, "ще 1") {
		t.Fatalf("four things:\n%s", f)
	}
	if !strings.Contains(f, demo.NewServer+": з'явився вчора, ставив не purrmit") || strings.Index(f, "✗ pdf-tools") > strings.Index(f, "▲ agent-hub") {
		t.Errorf("every thing listed, bad first:\n%s", f)
	}
	if !strings.Contains(f, "[+] ✓ У ПОРЯДКУ") || strings.Contains(f, "api-docs") {
		t.Errorf("the fine things wait behind a closed group:\n%s", f)
	}
}

// The count of "У порядку" is the number of its rows, on every fixture home: one number, one
// source (verdict.Machine, as the verdict line "Решта N у порядку").
func TestFineGroupCountsItsRows(t *testing.T) {
	sets, err := os.ReadDir(filepath.Join(envtest.RepoRoot(t), "tests", "fixtures", "homes"))
	if err != nil {
		t.Fatal(err)
	}
	for _, set := range sets {
		if !set.IsDir() {
			continue
		}
		in, _ := realInput(t, set.Name())
		m := start(t, secondLaunch(in), 120, 36)
		if rows, count := m.FineCounts(); rows != count {
			t.Errorf("%s: the group says %d, it lists %d", set.Name(), count, rows)
		}
	}
	m := start(t, secondLaunch(demoInput()), 120, 36)
	if rows, count := m.FineCounts(); rows != 17 || count != 17 {
		t.Errorf("demo: %d rows, count %d", rows, count)
	}
}

// Greeting variants the count is the number of things worth a look home lists; the
// bad ones are named by the verdict line below it.
func TestGreeting(t *testing.T) {
	look := start(t, demoInput(), 99, 36)
	if !strings.Contains(plain(look), "Знайдено 27 розширень у 5 застосунках. Одне погане, ще три варто") {
		t.Errorf("findings:\n%s", plain(look))
	}
	clean := demoWith(func(inv *inventory.Inventory) {
		// The things new since yesterday are worth a look whatever their findings.
		dropNamed(demo.NewServer, demo.EveryActionHook)(inv)
		for a := range inv.Apps {
			for e := range inv.Apps[a].Extensions {
				inv.Apps[a].Extensions[e].Findings = nil
			}
		}
	})
	if f := plain(start(t, clean, 99, 36)); !strings.Contains(f, "Знайдено 25 розширень у 5 застосунках.") || strings.Count(f, "оганого не знайдено") != 1 {
		t.Errorf("no findings:\n%s", f)
	}
	// One bad thing and nothing worth a look never reads "nothing bad".
	bad := demoWith(func(inv *inventory.Inventory) {
		// The things new since yesterday are worth a look whatever their findings.
		dropNamed(demo.NewServer, demo.EveryActionHook)(inv)
		for a := range inv.Apps {
			for e := range inv.Apps[a].Extensions {
				inv.Apps[a].Extensions[e].Findings = nil
			}
		}
		inv.Apps[0].Extensions[0].Findings = []model.Finding{{ID: "known-malicious", Outcome: model.OutcomeBad, Params: map[string]string{"id": "MAL-2025-1"}}}
	})
	if f := plain(start(t, bad, 99, 36)); strings.Contains(f, "Поганого не знайдено") || !strings.Contains(f, "Знайдено 25 розширень у 5 застосунках. Одне погане.") {
		t.Errorf("one bad thing:\n%s", f)
	}
	// The words of the counts, in every plural form.
	for _, c := range []struct {
		bad, look int
		uk, en    string
	}{
		{1, 1, "Одне погане, ще одне варто глянути.", "One is bad, one more is worth a look."},
		{2, 2, "Два погані, ще два варто глянути.", "Two are bad, two more are worth a look."},
		{5, 5, "П'ять поганих, ще п'ять варто глянути.", "Five are bad, five more are worth a look."},
		{12, 0, "12 поганих.", "12 are bad."},
		{21, 21, "21 погане, ще 21 варто глянути.", "21 are bad, 21 more are worth a look."},
		{0, 2, "Два варто глянути.", "Two are worth a look."},
	} {
		if got := tui.GreetingCounts(i18n.Loc{Lang: i18n.UK}, c.bad, c.look); got != c.uk {
			t.Errorf("%d bad, %d to look at: %q, want %q", c.bad, c.look, got, c.uk)
		}
		if got := tui.GreetingCounts(i18n.Loc{Lang: i18n.EN}, c.bad, c.look); got != c.en {
			t.Errorf("%d bad, %d to look at: %q, want %q", c.bad, c.look, got, c.en)
		}
	}
	en := demoInput()
	en.Locale = localeEN
	if f := plain(start(t, en, 99, 36)); !strings.Contains(f, "Found 27 extensions in 5 apps. One is bad, three more are worth a look.") {
		t.Errorf("english:\n%s", f)
	}
}

// A card taller than the window opens at its top (the verdict comes first) with its choices held
// at the bottom of the window, and the arrows reach every line between the two. Found on the
// real-shapes home: the card of a hook with a dozen command lines opened at its last lines,
// and the verdict above them could not be reached at all.
func TestTallCardKeepsVerdictAndChoice(t *testing.T) {
	// The hook program is new since the launch before, so its card asks for an answer.
	in, e := realInput(t, "real-shapes")
	seenWithout(t, e, "agent-hub")
	in = secondLaunch(in)

	// The whole card, in a window tall enough to hold it.
	whole := start(t, in, 100, 200)
	toItem(t, whole)
	press(whole, "enter")
	wantScreen(t, whole, "card:claude-code:agent-hub")
	var want []string
	for _, l := range strings.Split(plain(whole), "\n")[1:] {
		if l = strings.TrimSpace(l); l != "" && !strings.Contains(l, "Esc") {
			want = append(want, l)
		}
	}
	if len(want) < 30 {
		t.Fatalf("the card is expected to be taller than a window of 30 lines, got %d lines", len(want))
	}

	for _, size := range [][2]int{{100, 30}, {80, 24}} {
		// A home of its own for each size: the answer at the end is remembered.
		in, e := realInput(t, "real-shapes")
		seenWithout(t, e, "agent-hub")
		m := start(t, secondLaunch(in), size[0], size[1])
		toItem(t, m)
		press(m, "enter")
		wantScreen(t, m, "card:claude-code:agent-hub")
		first := plain(m)
		// The top of the card: the verdict block, the note under it, and the choice held below.
		for _, s := range []string{"▲ ЧОМУ ВАРТО ГЛЯНУТИ", "ВАРТО ЗНАТИ", "Підтвердити"} {
			if !strings.Contains(first, s) {
				t.Fatalf("%v: the card opens with its verdict block and its choice, no %q:\n%s", size, s, first)
			}
		}
		if !moreBelow(first) {
			t.Fatalf("%v: the card says that it goes on below:\n%s", size, first)
		}
		if n := strings.Count(first, "\n"); n != size[1] {
			t.Fatalf("%v: the frame has %d lines", size, n)
		}

		// Down shows every line of the card on the way; the choice never leaves the window.
		seen := map[string]bool{}
		look := func() {
			t.Helper()
			f := plain(m)
			if !strings.Contains(f, "Підтвердити") {
				t.Fatalf("%v: the choice left the window:\n%s", size, f)
			}
			for _, l := range strings.Split(f, "\n") {
				seen[strings.TrimSpace(l)] = true
			}
		}
		look()
		for range 2 * len(want) {
			press(m, "down")
			look()
		}
		if size[0] == 100 {
			// The lines wrap as in the tall window only at the same width.
			for _, l := range want {
				if !seen[l] {
					t.Errorf("%v: line never shown while scrolling: %q", size, l)
				}
			}
		}
		if moreBelow(plain(m)) {
			t.Errorf("%v: at the end of the card nothing is left below:\n%s", size, plain(m))
		}

		// Up from there reaches the top again.
		for range 2 * len(want) {
			press(m, "up")
		}
		// The card opened with nothing chosen; now the answer is chosen, so the
		// marker and the footer's Enter differ, and nothing else.
		body := func(f string) string {
			lines := strings.Split(strings.TrimRight(f, "\n"), "\n")
			return strings.Replace(strings.Join(lines[:len(lines)-1], "\n"), "› Підтвердити", "  Підтвердити", 1)
		}
		if got := plain(m); body(got) != body(first) {
			t.Errorf("%v: Up returns to the top of the card:\n%s", size, got)
		}

		// A click on the choice held at the bottom answers, as Enter does.
		m.Send(tea.MouseClickMsg{X: 6, Y: lineOf(t, m, "› Підтвердити"), Button: tea.MouseLeft})
		wantScreen(t, m, "home")
		if line := homeVerdict(t, m); !strings.Contains(line, "Є 1 річ") {
			t.Errorf("%v: after the answer: %q", size, line)
		}
	}
}

// moreBelow reports the mark of a page that goes on below the window: "↓" alone on a line.
func moreBelow(frame string) bool {
	for _, l := range strings.Split(frame, "\n") {
		if strings.TrimSpace(l) == "↓" {
			return true
		}
	}
	return false
}

// A build without the writer offers no action on a card: nothing to choose that would do nothing.
func TestNoWriterNoActions(t *testing.T) {
	in := secondLaunch(demoInput())
	in.Write = nil
	m := start(t, in, 100, 30)
	if err := m.Open(tui.ScreenCard, "Codex/github"); err != nil {
		t.Fatal(err)
	}
	if f := plain(m); strings.Contains(f, "Вимкнути") || strings.Contains(f, "Прибрати") {
		t.Errorf("actions without a writer:\n%s", f)
	}
}

// The numbers of two screens agree (home once said 118 extensions, the search
// with an empty query 163): the search counts extensions as home does, a plugin once, and the
// parts of plugins it also lists are counted apart. A waiting hook and a second copy of a skill
// say so on their rows.
func TestSearchCountsAsHome(t *testing.T) {
	in, _ := realInput(t, "real-shapes")
	m := start(t, secondLaunch(in), 170, 60)
	home := plain(m)
	count := regexp.MustCompile(`\d+ розширен\S+`).FindString(home)
	if count == "" {
		t.Fatalf("no count on home:\n%s", home)
	}
	press(m, "/")
	wantScreen(t, m, "search")
	all := plain(m)
	if !strings.Contains(all, count+" · ") || !strings.Contains(all, "плагін") {
		t.Errorf("the search with an empty query says another number than home (%s):\n%s", count, strings.SplitN(all, "\n", 4)[1])
	}
	press(m, "agent-hub")
	// One thing (counted once, as on home), one row per app.
	if f := plain(m); !strings.Contains(f, "1 розширення") || strings.Count(f, "agent-hub") < 3 || !strings.Contains(f, "чекає на твій дозвіл") {
		t.Errorf("agent-hub: one thing, one row per app, the one of Codex waits for approval:\n%s", f)
	}
	for range len("agent-hub") {
		press(m, "backspace")
	}
	press(m, "summarize")
	if f := plain(m); !strings.Contains(f, "ще одна копія: ~/.gemini/antigravity/skills") || !strings.Contains(f, "ще одна копія: ~/.gemini/config/skills") {
		t.Errorf("two copies of a skill name each other:\n%s", f)
	}
}
