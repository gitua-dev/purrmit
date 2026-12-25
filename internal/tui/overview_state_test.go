package tui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
)

// The states Overview and a card must not hide: settings that could not be read, a thing that is
// off, reasons already answered, a package nobody looked up.

// overviewSizes are one column in two sizes and the wide layout with its pane.
var overviewSizes = [][2]int{{100, 30}, {80, 24}, {134, 40}}

// oneLine joins the lines of a frame, so a sentence broken between two lines is found.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// homeInput is the input of a launch over a home a test wrote; first shows the greeting.
func homeInput(e *env.Env, lookups string, first bool) tui.Input {
	in := inputFor(e)
	in.FirstRun, in.Settings.Lookups = first, lookups
	return in
}

// brokenAmong is a home with several apps, the settings of one of them broken.
func brokenAmong(t *testing.T) *env.Env {
	t.Helper()
	e := envtest.Home(t, "claude-code-basic")
	writeFiles(t, e, map[string]string{
		".codex/config.toml": "[mcp_servers.docs\nurl = \"https://docs.example.com/mcp\"\n",
	})
	return e
}

// offPlugin is a home with one Claude Code plugin that is off; its server starts from a
// temporary folder.
func offPlugin(t *testing.T) *env.Env {
	t.Helper()
	e := envtest.Home(t, "empty")
	root := ".claude/plugins/cache/acme-tools/night-kit/1.0.0/"
	writeFiles(t, e, map[string]string{
		".claude.json":          `{"mcpServers": {}}`,
		".claude/settings.json": `{"enabledPlugins": {"night-kit@acme-tools": false}}`,
		".claude/plugins/installed_plugins.json": `{"version": 2, "plugins": {"night-kit@acme-tools": [{"scope": "user", "version": "1.0.0", "installPath": "` +
			filepath.ToSlash(filepath.Join(e.Home, filepath.FromSlash(root))) + `"}]}}`,
		root + ".claude-plugin/plugin.json": `{"name": "night-kit", "version": "1.0.0"}`,
		root + ".mcp.json":                  `{"mcpServers": {"night-db": {"command": "/tmp/run.sh"}}}`,
		root + "skills/night/SKILL.md":      "---\nname: night\ndescription: Reads notes.\n---\nRead the notes.\n",
	})
	return e
}

// packagesHome is a home whose servers start packages a lookup can and cannot ask about.
func packagesHome(t *testing.T) *env.Env {
	t.Helper()
	e := envtest.Home(t, "empty")
	writeFiles(t, e, map[string]string{".claude.json": `{"mcpServers": {
  "exact":  {"command": "npx", "args": ["-y", "some-pkg@1.0.0"]},
  "newest": {"command": "npx", "args": ["-y", "new-pkg"]},
  "range":  {"command": "npx", "args": ["-y", "range-pkg@^1.0.0"]},
  "tagged": {"command": "npx", "args": ["-y", "tag-pkg@next"]},
  "mirror": {"command": "npx", "args": ["--registry", "https://npm.example.test", "-y", "mirror-pkg@1.0.0"]},
  "pyrange": {"command": "uvx", "args": ["py-pkg>=0.6"]},
  "git":    {"command": "uvx", "args": ["--from", "git+https://git.example.test/x.git", "x"]},
  "extra":  {"command": "uvx", "args": ["--with", "other", "py-two==1.0.0"]}
}}`})
	return e
}

// answered is a home with a key in plain text whose question was answered with "it is mine".
func answered(t *testing.T) *env.Env {
	t.Helper()
	e := envtest.Home(t, "claude-code-basic")
	m := start(t, homeInput(e, store.LookupsYes, false), 100, 30)
	open(tui.ScreenCard, "Claude Code/local-weather")(t, m)
	press(m, "down", "enter")
	return e
}

type stateCase struct {
	name  string
	in    func(t *testing.T) tui.Input
	setup func(t *testing.T, m *tui.Model)
	// uk and en must stand in the frame, whatever its width; never must not.
	uk, en, never []string
}

func fromHome(home func(*testing.T) *env.Env, lookups string, first bool) func(*testing.T) tui.Input {
	return func(t *testing.T) tui.Input { return homeInput(home(t), lookups, first) }
}

func fixture(set string) func(*testing.T) *env.Env {
	return func(t *testing.T) *env.Env { return envtest.Home(t, set) }
}

var (
	noneFound = []string{"0 розширень", "розширень немає", "розширень поки немає", "0 extensions", "no extensions"}
	allCalm   = []string{"✓ У ПОРЯДКУ", "✓ FINE", "Поганого не знайшов", "I found nothing bad"}
)

var stateCases = []stateCase{
	{"unread-none", fromHome(fixture("claude-code-broken"), store.LookupsYes, false), nil,
		[]string{"розширення невідомі · 1 застосунок", "Не все вдалося прочитати, тож список неповний. У прочитаному поганого не знайдено.", "Claude Code розширення невідомі ▲ варто глянути: 1"},
		[]string{"extensions unknown · 1 app", "Not everything could be read, so the list is incomplete. Nothing bad in what was read.", "Claude Code extensions unknown ▲ worth a look: 1"},
		noneFound},
	{"unread-none-greeting", fromHome(fixture("claude-code-broken"), store.LookupsYes, true), nil,
		[]string{"Привіт. Знайшов 1 застосунок, але його налаштування прочитати не вдалося."},
		[]string{"Hi. I found 1 app but could not read its settings."},
		noneFound},
	{"unread-all-greeting", fromHome(fixture("readonly-broken"), store.LookupsYes, true), nil,
		[]string{"Привіт. Знайшов 5 застосунків, але налаштування Antigravity, Gemini CLI, OpenCode, Cursor, Devin Desktop прочитати не вдалося."},
		[]string{"Hi. I found 5 apps but could not read the settings of Antigravity, Gemini CLI, OpenCode, Cursor, Devin Desktop."},
		noneFound},
	{"unread-part", fromHome(fixture("claude-code-broken-settings"), store.LookupsYes, true), nil,
		[]string{"Привіт. Знайшов 3 розширення у 1 застосунку, список неповний.", "3 розширення, список неповний"},
		[]string{"Hi. I found 3 extensions in 1 app, list incomplete.", "3 extensions, list incomplete"},
		append([]string{"у 1 застосунку. "}, noneFound...)},
	{"unread-one-of-two", fromHome(brokenAmong, store.LookupsYes, false), nil,
		[]string{"8 розширень, список неповний", "Codex розширення невідомі"},
		[]string{"8 extensions, list incomplete", "Codex extensions unknown"},
		append([]string{"Claude Code 8 розширень, список"}, noneFound...)},
	{"unread-page", fromHome(fixture("claude-code-broken"), store.LookupsYes, false), open(tui.ScreenApp, "Claude Code"),
		[]string{"розширення невідомі", "Не вдалося прочитати налаштування Claude Code: помилка в рядку 5."},
		[]string{"extensions unknown", "Could not read the settings of Claude Code: error on line 5."},
		noneFound},
	{"unread-apps", fromHome(brokenAmong, store.LookupsYes, false), then(open(tui.ScreenApps, ""), keys("down")),
		[]string{"розширення невідомі", "8 розширень, список неповний"},
		[]string{"extensions unknown", "8 extensions, list incomplete"},
		noneFound},

	{"off-bad-card", demoSecond, open(tui.ScreenCard, "Codex/runner"),
		[]string{"○ ВИМКНЕНО", "Зараз вимкнене. Перш ніж увімкнути, зваж на це:", "Запускається з тимчасової папки або із завантажень: ~/.cache/tmp/run.sh."},
		[]string{"○ OFF", "It is off now. Before you turn it on, note this:"},
		allCalm},
	{"off-fine-card", demoSecond, open(tui.ScreenCard, "Claude Desktop/quick-notes"),
		[]string{"○ ВИМКНЕНО", "Поганого не знайшов."}, []string{"○ OFF", "I found nothing bad."},
		[]string{"✓ У ПОРЯДКУ", "✓ FINE"}},
	{"off-bad-overview", demoSecond, nil,
		[]string{"Серед вимкнених є погане: 1. Перш ніж вмикати, глянь у картку.", "↑ Оновилось: 3.", "✓ Решта 17 у порядку, вимкнено 3."},
		[]string{"Bad ones among the turned off: 1. See the card before turning one on.", "↑ Updated: 3.", "✓ Also fine: 17. Off: 3."},
		nil},
	{"off-bad-row", demoSecond, toLine("○ runner"),
		[]string{"○ ВИМКНЕНО 3", "runner MCP-сервер · Codex є погане, вимкнено"}, []string{"○ OFF 3", "runner MCP server · Codex something bad in it, turned off by purrmit"},
		nil},
	{"off-plugin-card", fromHome(offPlugin, store.LookupsYes, false), open(tui.ScreenCard, "Claude Code/night-kit"),
		[]string{"○ ВИМКНЕНО", "Зараз вимкнене. Перш ніж увімкнути, зваж на це:", "Запускається з тимчасової папки або із завантажень: /tmp/run.sh."},
		[]string{"○ OFF", "It is off now. Before you turn it on, note this:"},
		allCalm},
	{"off-plugin-part-card", fromHome(offPlugin, store.LookupsYes, false), open(tui.ScreenCard, "Claude Code/night"),
		[]string{"○ ВИМКНЕНО", "Небезпечних команд і прихованого тексту не знайшов."}, []string{"○ OFF", "I found no dangerous commands and no hidden text."},
		[]string{"✓ У ПОРЯДКУ", "✓ FINE"}},
	{"off-plugin-overview", fromHome(offPlugin, store.LookupsYes, false), toLine("○ night-kit"),
		[]string{"Серед вимкнених є погане: 1.", "night-kit плагін · Claude Code є погане, вимкнено", "Серед увімкнених поганого не знайдено, нового з минулого разу немає.", "✓ у порядку, крім вимкненого"},
		[]string{"Bad ones among the turned off: 1.", "night-kit plugin · Claude Code something bad in it, off", "Nothing bad among the turned on, nothing new since last time.", "✓ fine, except what is off"},
		[]string{"Усе спокійно", "✓ У ПОРЯДКУ", "All calm", "✓ FINE"}},

	{"known-card", fromHome(answered, store.LookupsYes, false), open(tui.ScreenCard, "Claude Code/local-weather"),
		[]string{"✓ У ПОРЯДКУ", "Підтверджено сьогодні. Про це вже відомо:", "Ключ api-key записано відкритим текстом у файлі .claude.json."},
		[]string{"✓ FINE", "Confirmed today. Already known:"},
		[]string{"Поганого не знайшов", "I found nothing bad"}},

	{"unasked-overview", fromHome(packagesHome, store.LookupsYes, false), nil,
		[]string{"6 пакетів не звірено з базами шкідливих пакетів: у команді запуску немає точної версії з публічного реєстру."},
		[]string{"6 packages were not checked against databases of malicious packages: the launch commands do not identify exact public releases."},
		[]string{"онлайн-перевірка вимкнена"}},
	{"unasked-overview-off", fromHome(packagesHome, store.LookupsNo, false), nil,
		[]string{"2 пакети не звірено з базами шкідливих пакетів: онлайн-перевірка вимкнена.", "6 пакетів не звірено з базами шкідливих пакетів: у команді запуску"},
		[]string{"2 packages were not checked against databases of malicious packages: the online check is off.", "6 packages were not checked"},
		nil},
	{"unasked-range-card", fromHome(packagesHome, store.LookupsYes, false), open(tui.ScreenCard, "Claude Code/range"),
		[]string{"Пакет не звірено з базами шкідливих пакетів: у команді запуску немає точної версії."},
		[]string{"The package was not checked against malware databases: the launch command names no exact version."},
		nil},
	{"unasked-mirror-card", fromHome(packagesHome, store.LookupsYes, false), open(tui.ScreenCard, "Claude Code/mirror"),
		[]string{"Пакет не звірено з базами шкідливих пакетів: він не з публічного реєстру."},
		[]string{"The package was not checked against malware databases: it is not from the public registry."},
		nil},
}

// Each state says what is known and what is not, in both languages and in every layout.
func TestOverviewStates(t *testing.T) {
	for _, lang := range []string{"uk", "en"} {
		for _, size := range overviewSizes {
			for _, c := range stateCases {
				t.Run(lang+"/"+sizeName(size)+"/"+c.name, func(t *testing.T) {
					in := c.in(t)
					want := c.uk
					if lang == "en" {
						in.Locale, want = localeEN, c.en
					}
					tmpHome = in.Env.Home
					t.Cleanup(func() { tmpHome = "" })
					m := start(t, in, size[0], size[1])
					if c.setup != nil {
						c.setup(t, m)
					}
					frame := plain(m)
					defer goldenFrame(t, frame)
					if size[0] != 100 {
						// A pane or a short window breaks and cuts sentences; the goldens keep those.
						return
					}
					text := oneLine(strings.ReplaceAll(frame, "▌", ""))
					for _, w := range want {
						if !strings.Contains(text, w) {
							t.Errorf("no %q in\n%s", w, frame)
						}
					}
					for _, w := range c.never {
						if strings.Contains(text, w) {
							t.Errorf("%q in\n%s", w, frame)
						}
					}
				})
			}
		}
	}
}

// The badge of a thing that is off has a form without colour and one in ASCII.
func TestOffBadgeModes(t *testing.T) {
	for _, mode := range []struct {
		name, badge string
		set         func(*tui.Input)
	}{
		{"no colour", "○ ВИМКНЕНО", func(in *tui.Input) { in.Color = false }},
		{"ascii", "[o] ВИМКНЕНО", func(in *tui.Input) { in.ASCII, in.Color = true, false }},
		{"16 colours", "○ ВИМКНЕНО", func(in *tui.Input) { in.Depth = tui.Depth16 }},
		{"rich", "○ ВИМКНЕНО", rich},
	} {
		in := demoSecond(t)
		mode.set(&in)
		m := start(t, in, 134, 40)
		open(tui.ScreenCard, "Codex/runner")(t, m)
		if n := strings.Count(ansi.Strip(m.Frame()), mode.badge); n != 2 {
			t.Errorf("%s: the card shows %q %d times, want it in the header and over the text:\n%s", mode.name, mode.badge, n, plain(m))
		}
		m = start(t, in, 134, 40)
		toLine("○ runner|o] runner")(t, m)
		if f := ansi.Strip(m.Frame()); !strings.Contains(f, mode.badge) || strings.Contains(f, "✓ У ПОРЯДКУ\n") {
			t.Errorf("%s: the pane has no %q:\n%s", mode.name, mode.badge, plain(m))
		}
	}
}

// The extra line of Overview stands only over something bad that is off.
func TestOffLineOnlyWithBad(t *testing.T) {
	m := start(t, secondLaunch(demoWith(dropNamed("runner"))), 134, 40)
	if f := plain(m); strings.Contains(f, "Серед вимкнених") {
		t.Errorf("nothing bad is off, yet:\n%s", f)
	}
}

// A build that cannot look packages up says nothing of packages it did not look up.
func TestUnaskedSilentWithoutLookups(t *testing.T) {
	in := homeInput(packagesHome(t), store.LookupsYes, false)
	in.Lookups = false
	m := start(t, in, 100, 30)
	if f := plain(m); strings.Contains(f, "не звірено з базами") {
		t.Errorf("Overview:\n%s", f)
	}
}

// The state of a skill two apps read, off in one of them only: the thing is on, and the app
// where it is off is named so.
func TestOffInOneAppOnly(t *testing.T) {
	e := envtest.Home(t, "empty")
	dir := filepath.Join(e.Home, ".agents", "skills", "notes")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, e, map[string]string{
		".agents/skills/notes/SKILL.md":  "---\nname: notes\ndescription: Reads notes.\n---\nRead the notes.\n",
		".codex/config.toml":             "[[skills.config]]\npath = \"" + filepath.ToSlash(filepath.Join(dir, "SKILL.md")) + "\"\nenabled = false\n",
		".config/opencode/opencode.json": `{"mcp": {}}`,
	})
	m := start(t, homeInput(e, store.LookupsYes, false), 134, 40)
	toLine("У ПОРЯДКУ")(t, m)
	press(m, "enter")
	toLine("notes")(t, m)
	if f := plain(m); strings.Contains(f, "○ ВИМКНЕНО") || !strings.Contains(f, "Codex (вимкнено)") {
		t.Errorf("Overview:\n%s", f)
	}
	press(m, "enter")
	if f := plain(m); strings.Contains(f, "○ ВИМКНЕНО") || !strings.Contains(f, "Codex (вимкнено)") {
		t.Errorf("the card:\n%s", f)
	}
}
