package tui_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"

	"github.com/gitua-dev/purrmit/internal/demo"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
)

// frameCase is one screen in one state. in builds the input, then setup brings the model there.
type frameCase struct {
	name  string
	in    func(t *testing.T) tui.Input
	setup func(t *testing.T, m *tui.Model)
}

func demoFirst(*testing.T) tui.Input  { return demoInput() }
func demoSecond(*testing.T) tui.Input { return secondLaunch(demoInput()) }

// demoChanged is a later launch of the demo with some of its records taken out.
func demoChanged(names ...string) func(*testing.T) tui.Input {
	return func(*testing.T) tui.Input { return secondLaunch(demoWith(dropNamed(names...))) }
}

func real(set string, first bool) func(t *testing.T) tui.Input {
	return func(t *testing.T) tui.Input {
		in, _ := realInput(t, set)
		in.FirstRun = first
		in.Settings.Lookups = store.LookupsYes
		return in
	}
}

// realLookupsOff is a later launch over a fixture home with the online check answered "no".
func realLookupsOff(set string) func(t *testing.T) tui.Input {
	return func(t *testing.T) tui.Input {
		in, _ := realInput(t, set)
		in.FirstRun = false
		in.Settings.Lookups = store.LookupsNo
		return in
	}
}

func open(id tui.ScreenID, arg string) func(t *testing.T, m *tui.Model) {
	return func(t *testing.T, m *tui.Model) {
		t.Helper()
		if err := m.Open(id, arg); err != nil {
			t.Fatal(err)
		}
	}
}

func then(steps ...func(t *testing.T, m *tui.Model)) func(t *testing.T, m *tui.Model) {
	return func(t *testing.T, m *tui.Model) {
		for _, s := range steps {
			s(t, m)
		}
	}
}

func keys(k ...string) func(t *testing.T, m *tui.Model) {
	return func(_ *testing.T, m *tui.Model) { press(m, k...) }
}

// toLine moves the cursor down from the top of the list until the selected line holds text, or
// one of its alternatives split by "|" (a Ukrainian and an English title).
func toLine(text string) func(t *testing.T, m *tui.Model) {
	return func(t *testing.T, m *tui.Model) {
		t.Helper()
		press(m, "home")
		for range 60 {
			line := selectedLine(m)
			for _, alt := range strings.Split(text, "|") {
				if strings.Contains(line, alt) {
					return
				}
			}
			press(m, "down")
		}
		t.Fatalf("no selected line with %q:\n%s", text, plain(m))
	}
}

// answerAll says "Знаю, це моє" to every item of home, one after the other, through the screens.
func answerAll(t *testing.T, m *tui.Model) {
	t.Helper()
	for range 20 {
		if !strings.Contains(plain(m), "▲") {
			return
		}
		toItem(t, m)
		press(m, "enter")
		if !strings.HasPrefix(m.Screen(), "card:") {
			t.Fatalf("an item did not open a card: %s\n%s", m.Screen(), plain(m))
		}
		press(m, "down", "enter")
	}
	t.Fatalf("home does not calm down:\n%s", plain(m))
}

// keepBad keeps the bad skill of the demo: its card, "Лишити попри це" (the last choice),
// "Так, лишити".
var keepBad = then(open(tui.ScreenCard, "Claude Code/"+demo.BadSkill), keys("down", "down", "down", "enter", "down", "enter"))

// scanning marks the case whose model is still scanning: two apps reported, the third under
// way, the 0.3 s timer fired.
func scanning(*testing.T, *tui.Model) {}

var frameCases = []frameCase{
	{"scan", demoFirst, scanning},
	{"first-run-question", demoFirst, nil},
	{"first-run-greeting-offline", demoFirst, keys("esc")},
	// Nothing bad, things to look at.
	{"home-look", demoChanged(demo.BadSkill), nil},
	// Everything answered.
	{"home-calm", demoChanged(demo.BadSkill), answerAll},
	// Something bad.
	{"home-bad", demoChanged("flow-mcp"), nil},
	// Groups. The demo's later launch: bad and worth a look open, fine closed.
	{"home-more", demoSecond, nil},
	// The cursor on the closed group "У порядку"; then opened and entered with →.
	{"home-fine-header", demoSecond, toLine("У ПОРЯДКУ|FINE")},
	{"home-fine-open", demoSecond, then(toLine("У ПОРЯДКУ|FINE"), keys("enter", "right"))},
	// Every group open, and every group closed.
	{"home-all-open", demoSecond, then(toLine("У ПОРЯДКУ"), keys("enter"))},
	{"home-all-closed", demoSecond, then(toLine("ПОГАНЕ"), keys("enter"), toLine("ВАРТО ГЛЯНУТИ"), keys("enter"), toLine("ТВОЇ ЗАСТОСУНКИ"), keys("enter"))},
	// "2 Застосунки" with the focus in the right pane; then with the menu focused.
	{"apps-right", demoSecond, then(open(tui.ScreenApps, ""), keys("right"))},
	{"apps-right-card", demoSecond, then(open(tui.ScreenApps, ""), keys("right", "enter"))},
	{"menu-focus", demoSecond, then(open(tui.ScreenApps, ""), keys("right", "left", "left"))},
	{"menu-focus-home", demoSecond, keys("left")},
	{"app-mirror-hook", real("real-shapes", false), open(tui.ScreenApp, "Claude Code")},
	{"link-focused-text", demoSecond, then(open(tui.ScreenLink, ""), keys("github.com/kvitka-labs/notes-sync", "left", "left", "left", "left"))},
	{"home-kept", demoSecond, keepBad},
	{"home-typing", demoSecond, keys("github.com/kvitka-labs/notes-sync")},
	{"home-no-apps", real("empty", true), nil},
	{"home-no-extensions-greeting", real("claude-code-empty", true), nil},
	{"home-broken-config", real("claude-code-broken", false), nil},
	{"home-200", func(t *testing.T) tui.Input { return secondLaunch(inputFor(homeWith200(t))) }, nil},
	// The page of an app, and the same with the group of skills opened.
	{"app-claude-code", demoSecond, open(tui.ScreenApp, "Claude Code")},
	{"app-expanded", demoSecond, then(open(tui.ScreenApp, "Claude Code"), keys("down", "down", "down", "down", "down", "down", "down", "down", "down", "enter"))},
	{"app-claude-desktop", demoSecond, open(tui.ScreenApp, "Claude Desktop")},
	{"app-plugin-children", demoSecond, open("plugin", "Claude Code/superpowers")},
	{"app-synced-plugin", demoSecond, open("plugin", "Claude Code/team-tools")},
	{"app-read-only-not-working", demoSecond, open(tui.ScreenApp, "Antigravity")},
	{"app-codex", demoSecond, open(tui.ScreenApp, "Codex")},
	{"app-also-in", demoSecond, open(tui.ScreenApp, "VS Code")},
	{"app-empty", real("claude-code-empty", false), open(tui.ScreenApp, "Claude Code")},
	{"app-broken", real("claude-code-broken", false), open(tui.ScreenApp, "Claude Code")},
	{"app-long-names", real("claude-code-secrets", false), open(tui.ScreenApp, "Claude Code")},
	// Cards.
	{"card-hook-look", demoSecond, open(tui.ScreenCard, "Claude Code/"+demo.EveryActionHook)},
	{"card-hook-all-events", demoSecond, then(open(tui.ScreenCard, "Claude Code/"+demo.EveryActionHook), keys("tab"))},
	{"card-known-fine", demoSecond, open(tui.ScreenCard, "Codex/github")},
	{"card-setting", demoSecond, open(tui.ScreenCard, "Claude Desktop/bypass-permissions-mode")},
	{"card-bad", demoSecond, open(tui.ScreenCard, "Claude Code/"+demo.BadSkill)},
	{"card-confirm", demoSecond, then(open(tui.ScreenCard, "Claude Code/"+demo.BadSkill), keys("down", "down", "down", "enter"))},
	{"card-kept", demoSecond, then(keepBad, open(tui.ScreenCard, "Claude Code/"+demo.BadSkill))},
	{"card-new", demoSecond, open(tui.ScreenCard, "VS Code/"+demo.NewServer)},
	{"card-allow-rule", demoSecond, open(tui.ScreenCard, "Claude Code/flow-mcp")},
	{"card-synced-plugin", demoSecond, open(tui.ScreenCard, "Claude Code/team-tools")},
	{"card-confirmed", demoSecond, open(tui.ScreenCard, "Claude Code/deck-status")},
	{"card-off-bad", demoSecond, open(tui.ScreenCard, "Codex/runner")},
	{"card-filesystem", demoSecond, open(tui.ScreenCard, "Claude Desktop/filesystem")},
	{"card-secret-cannot-narrow", demoSecond, open(tui.ScreenCard, "Claude Desktop/github")},
	{"card-turned-off", demoSecond, open(tui.ScreenCard, "Claude Desktop/quick-notes")},
	{"card-remote-author-says", demoSecond, open(tui.ScreenCard, "Codex/docs")},
	{"card-skill", demoSecond, open(tui.ScreenCard, "Claude Code/pdf-skill")},
	{"card-part-of-plugin", demoSecond, open(tui.ScreenCard, "Claude Code/session-start")},
	{"card-plugin", demoSecond, open(tui.ScreenCard, "Claude Code/superpowers")},
	{"card-managed", demoSecond, open(tui.ScreenCard, "Claude Code/company-wiki")},
	{"card-read-only-not-working", demoSecond, open(tui.ScreenCard, "Antigravity/browser")},
	{"card-real-no-reference", real("claude-code-basic", false), open(tui.ScreenCard, "Claude Code/api-server")},
	// A hook program with nothing found but that it runs on every action: fine, with the note.
	{"card-hook-note", real("real-shapes", false), open(tui.ScreenCard, "Claude Code/agent-hub")},
	// A server started by npx without a version while the online check is off: fine, with the
	// note of the version and the note that the package was not checked online.
	{"card-unpinned-lookups-off", realLookupsOff("claude-code-basic"), open(tui.ScreenCard, "Claude Code/example")},
	// Overview of the same home: the line about the packages not checked online.
	{"home-lookups-off", realLookupsOff("claude-code-basic"), nil},
	{"card-long-name", real("claude-code-secrets", false), func(t *testing.T, m *tui.Model) {
		t.Helper()
		if err := m.Open(tui.ScreenCard, "Claude Code/"+longestName(m)); err != nil {
			t.Fatal(err)
		}
	}},
	// The sections of the Orbit look and the second tab of a card.
	{"app-section", demoSecond, open(tui.ScreenApps, "")},
	{"section-link", demoSecond, open(tui.ScreenLink, "")},
	{"section-link-typed", demoSecond, keys("github.com/kvitka-labs/notes-sync")},
	{"card-hook-source", demoSecond, then(open(tui.ScreenCard, "Claude Code/"+demo.EveryActionHook), keys("tab"))},
	{"card-known-fine-source", demoSecond, then(open(tui.ScreenCard, "Codex/github"), keys("tab"))},
	{"card-kept-source", demoSecond, then(keepBad, open(tui.ScreenCard, "Claude Code/"+demo.BadSkill), keys("tab"))},
	{"home-mirror", real("real-shapes", false), nil},
	// The last app: above the group "Порада" and its row.
	{"home-app-selected", demoSecond, keys("end", "up", "up")},
	// The group "Порада": its row selected, the pane says what the skill does.
	{"home-skill", demoSecond, keys("end")},
	{"search", demoSecond, keys("/", "no")},
	{"search-nothing", demoSecond, keys("/", "zzz")},
	{"settings", demoSecond, open(tui.ScreenSettings, "")},
	{"about", demoSecond, open(tui.ScreenAbout, "")},
	{"help", demoSecond, open(tui.ScreenHelp, "")},
}

// requiredCases are the required states: drawn in both languages, with and without colour,
// and in ASCII.
var requiredCases = []string{
	"home-look", "home-calm", "home-bad", "home-more", "home-fine-header", "home-kept",
	"app-claude-code", "app-expanded", "card-hook-look", "card-known-fine", "card-setting",
	"card-kept", "card-confirm",
}

// sizes are the two terminal sizes of the frames: the designed 100×30 and the classic 80×24.
var sizes = [][2]int{{100, 30}, {80, 24}}

func runCase(t *testing.T, c frameCase, w, h int, mutate func(*tui.Input)) *tui.Model {
	t.Helper()
	in := c.in(t)
	if mutate != nil {
		mutate(&in)
	}
	var m *tui.Model
	if c.name == "scan" {
		m = tui.New(in)
		m.Send(tea.WindowSizeMsg{Width: w, Height: h})
		apps := demo.Inventory().Apps
		m.ScanApp(apps[0])
		m.ScanApp(apps[1])
		m.ScanSlow()
	} else {
		m = start(t, in, w, h)
		if c.setup != nil {
			c.setup(t, m)
		}
	}
	envtest.AssertNoSecrets(t, c.name, m.Frame())
	if in.Env != nil && in.Env.Home != demo.Home {
		// Error lines show full paths; the sandbox home differs per run.
		home := in.Env.Home
		t.Cleanup(func() { tmpHome = "" })
		tmpHome = home
	}
	return m
}

// tmpHome is the sandbox home of the running case, replaced in golden frames by a fixed path.
var tmpHome string

func goldenFrame(t *testing.T, s string) {
	t.Helper()
	if tmpHome != "" {
		s = strings.ReplaceAll(s, tmpHome, "/home/user")
	}
	golden.RequireEqual(t, s)
}

// TestGolden draws every screen and state at 100×30 and 80×24 in Ukrainian.
func TestGolden(t *testing.T) {
	for _, size := range sizes {
		for _, c := range frameCases {
			t.Run(sizeName(size)+"/"+c.name, func(t *testing.T) {
				m := runCase(t, c, size[0], size[1], nil)
				goldenFrame(t, plain(m))
			})
		}
	}
}

func caseNamed(t *testing.T, name string) frameCase {
	for _, c := range frameCases {
		if c.name == name {
			return c
		}
	}
	t.Fatalf("no case %q", name)
	return frameCase{}
}

// TestGoldenEnglish draws the required states, settings and help in English.
func TestGoldenEnglish(t *testing.T) {
	en := func(in *tui.Input) { in.Locale = localeEN }
	names := append([]string{"first-run-question", "settings", "help", "search"}, requiredCases...)
	for _, size := range sizes {
		for _, name := range names {
			t.Run(sizeName(size)+"/"+name, func(t *testing.T) {
				goldenFrame(t, plain(runCase(t, caseNamed(t, name), size[0], size[1], en)))
			})
		}
	}
}

// screensOnce is one case per other screen, for the no-colour and ASCII frames.
var screensOnce = []string{
	"scan", "first-run-question", "home-no-apps", "app-claude-desktop", "app-plugin-children",
	"card-filesystem", "card-off-bad", "search", "settings", "about", "help",
}

// TestGoldenNoColour: with colour off the frame carries no escape code at all, the
// verdicts still read by their symbols, and the layout is the one of the colour frame.
func TestGoldenNoColour(t *testing.T) {
	off := func(in *tui.Input) { in.Color = false }
	for _, size := range sizes {
		for _, name := range append(append([]string{}, requiredCases...), screensOnce...) {
			t.Run(sizeName(size)+"/"+name, func(t *testing.T) {
				raw := runCase(t, caseNamed(t, name), size[0], size[1], off).Frame()
				if strings.Contains(raw, "\x1b") {
					t.Fatalf("escape code in a no-colour frame: %q", raw[strings.Index(raw, "\x1b"):][:20])
				}
				// Sprites are drawn differently without colour; every other line keeps its place.
				if coloured := plain(runCase(t, caseNamed(t, name), size[0], size[1], nil)); trimLines(raw) != coloured && !strings.ContainsAny(raw, "▀▄█") {
					t.Errorf("no colour changes the layout:\n%s\nwith colour:\n%s", trimLines(raw), coloured)
				}
				goldenFrame(t, trimLines(raw))
			})
		}
	}
}

// TestGoldenASCII: the ASCII mode uses [x] [!] [v], [#] [=] [ ] and + - | frames and no
// character outside ASCII in the chrome; texts stay Ukrainian.
func TestGoldenASCII(t *testing.T) {
	ascii := func(in *tui.Input) { in.ASCII = true; in.Color = false }
	for _, name := range append(append([]string{}, requiredCases...), screensOnce...) {
		t.Run(name, func(t *testing.T) {
			raw := runCase(t, caseNamed(t, name), 80, 24, ascii).Frame()
			for _, r := range raw {
				if r > unicode.MaxASCII && !unicode.Is(unicode.Cyrillic, r) {
					t.Fatalf("non-ASCII character %q in an ASCII frame:\n%s", r, raw)
				}
			}
			goldenFrame(t, trimLines(raw))
		})
	}
}

// TestGoldenWords: no list row of any screen says "невідомо", "широко" or "обмежено" (levels
// live only on a card), and no frame at all says "безпечно" or "safe".
func TestGoldenWords(t *testing.T) {
	var files []string
	err := filepath.WalkDir("testdata", func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, ".golden") {
			files = append(files, path)
		}
		return err
	})
	if err != nil || len(files) < 100 {
		t.Fatalf("golden files: %d, %v", len(files), err)
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.ToLower(string(data))
		for _, w := range []string{"безпечно", "безпечне", "safe"} {
			if strings.Contains(text, w) {
				t.Errorf("%s says %q", f, w)
			}
		}
		base := filepath.Base(f)
		if !strings.HasPrefix(base, "home") && !strings.HasPrefix(base, "app-") && !strings.HasPrefix(base, "search") && !strings.HasPrefix(base, "items") {
			continue
		}
		for _, w := range []string{"невідомо", "широко", "обмежено", "unknown", " wide", "limited"} {
			if strings.Contains(text, w) {
				t.Errorf("%s: a list row says %q", f, w)
			}
		}
	}
}

// orbitCases are the frames of the Orbit look drawn at 134×40 with the rich colours:
// home in its three verdicts and with more than five items, the cards on both tabs, the sections,
// an app, settings, help, the lookups question and the scan.
var orbitCases = []string{
	"home-look", "home-calm", "home-bad", "home-more", "home-mirror", "home-app-selected", "home-skill", "home-kept",
	"home-fine-header", "home-fine-open", "home-all-open", "home-all-closed", "apps-right", "apps-right-card", "menu-focus",
	"menu-focus-home", "app-mirror-hook", "link-focused-text",
	"card-hook-look", "card-hook-source", "card-known-fine", "card-known-fine-source", "card-kept", "card-kept-source",
	"card-setting", "card-bad", "app-section", "app-claude-code", "section-link", "section-link-typed", "settings", "help",
	"about", "search", "first-run-question", "first-run-greeting-offline", "scan", "home-no-apps",
}

// rich draws with the painted background of the rich mode.
func rich(in *tui.Input) { in.Depth = tui.DepthRich }

// TestGoldenOrbit draws the Orbit frames at 134×40 in the rich mode, home and a card
// also at 112×30, 100×30 and 80×24, home and a card in English.
func TestGoldenOrbit(t *testing.T) {
	for _, name := range orbitCases {
		t.Run("134x40/"+name, func(t *testing.T) {
			goldenFrame(t, plain(runCase(t, caseNamed(t, name), 134, 40, rich)))
		})
	}
	for _, size := range [][2]int{{112, 30}, {100, 30}, {80, 24}} {
		for _, name := range []string{"home-look", "card-hook-look"} {
			t.Run(sizeName(size)+"/"+name, func(t *testing.T) {
				goldenFrame(t, plain(runCase(t, caseNamed(t, name), size[0], size[1], rich)))
			})
		}
	}
	// The menu has the focus in the top row of the narrow layout.
	for _, size := range [][2]int{{100, 30}, {80, 24}} {
		for _, name := range []string{"menu-focus", "menu-focus-home"} {
			t.Run(sizeName(size)+"/"+name, func(t *testing.T) {
				goldenFrame(t, plain(runCase(t, caseNamed(t, name), size[0], size[1], rich)))
			})
		}
	}
	en := func(in *tui.Input) { rich(in); in.Locale = localeEN }
	for _, name := range []string{"home-look", "home-bad", "card-hook-look", "card-known-fine",
		"home-fine-header", "home-fine-open", "apps-right", "menu-focus", "menu-focus-home"} {
		t.Run("en/"+name, func(t *testing.T) {
			goldenFrame(t, plain(runCase(t, caseNamed(t, name), 134, 40, en)))
		})
	}
}

// TestGoldenOrbitModes: 16 colours, no colour and ASCII for home and a card, wide and narrow. No
// mode but the rich one paints a background; the sidebar stays, behind "│" ("|").
func TestGoldenOrbitModes(t *testing.T) {
	modes := []struct {
		name string
		set  func(*tui.Input)
	}{
		{"16", func(in *tui.Input) { in.Depth = tui.Depth16 }},
		{"none", func(in *tui.Input) { in.Color = false }},
		{"ascii", func(in *tui.Input) { in.ASCII = true; in.Color = false }},
	}
	for _, mode := range modes {
		for _, size := range [][2]int{{134, 40}, {80, 24}} {
			for _, name := range []string{"home-look", "home-bad", "card-hook-look", "home-fine-header", "menu-focus"} {
				t.Run(mode.name+"/"+sizeName(size)+"/"+name, func(t *testing.T) {
					raw := runCase(t, caseNamed(t, name), size[0], size[1], mode.set).Frame()
					if bg := backgroundAnywhere(raw); bg != "" {
						t.Fatalf("a background is painted: %q", bg)
					}
					if size[0] >= 112 && !strings.Contains(ansi.Strip(raw), "│") && !strings.Contains(raw, "|") {
						t.Errorf("no sidebar separator:\n%s", ansi.Strip(raw))
					}
					if mode.name == "ascii" {
						for _, r := range raw {
							if r > unicode.MaxASCII && !unicode.Is(unicode.Cyrillic, r) {
								t.Fatalf("non-ASCII character %q in an ASCII frame:\n%s", r, raw)
							}
						}
					}
					goldenFrame(t, trimLines(ansi.Strip(raw)))
				})
			}
		}
	}
}

// TestTooSmall: below 60×16 only the message is drawn.
func TestTooSmall(t *testing.T) {
	for _, size := range [][2]int{{59, 24}, {80, 15}} {
		t.Run(sizeName(size), func(t *testing.T) {
			m := start(t, demoInput(), size[0], size[1])
			golden.RequireEqual(t, plain(m))
		})
	}
	m := start(t, demoInput(), 60, 16)
	if strings.Contains(plain(m), "замале") {
		t.Error("60×16 is big enough")
	}
}

func sizeName(s [2]int) string { return strconv.Itoa(s[0]) + "x" + strconv.Itoa(s[1]) }

// longestName is the longest extension name of Claude Code in the scan the model shows.
func longestName(m *tui.Model) string {
	name := ""
	for _, line := range strings.Split(ansi.Strip(m.Names("Claude Code")), "\n") {
		if len([]rune(line)) > len([]rune(name)) {
			name = line
		}
	}
	return name
}
