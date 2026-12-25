package tui_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/demo"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

const (
	localeUK = "uk_UA.UTF-8"
	localeEN = "en_US.UTF-8"
)

// realInput is the input of a real run over a fixture home: discovery, settings saved to the
// sandbox store.
func realInput(t *testing.T, set string) (tui.Input, *env.Env) {
	t.Helper()
	e := envtest.Home(t, set)
	return inputFor(e), e
}

// inputFor is the input of a real run: discovery, judged with the memory of the sandbox
// (verdict.Open, as internal/cli does), answers remembered there too.
func inputFor(e *env.Env) tui.Input {
	var session *verdict.Session
	return tui.Input{
		Env:      e,
		AppNames: clients.Names(),
		Locale:   localeUK,
		Version:  "test",
		Color:    true,
		Settings: store.Defaults(),
		FirstRun: true,
		// The tests cover the whole interface, the lookups question included; the shipped
		// build's value is pinned in internal/cli (TestShippedBuildStaysOffline).
		Lookups: true,
		Load: func(p func(clients.AppResult)) inventory.Inventory {
			inv := inventory.LoadProgress(e, p)
			session = verdict.Open(e)
			session.Judge(inv.Apps)
			return inv
		},
		Answer: func(apps []clients.AppResult, refs []verdict.Ref, kind string) error {
			return session.Answer(apps, refs, kind)
		},
		AcceptUpdates: func(apps []clients.AppResult, refs []verdict.Ref) error {
			return session.AcceptUpdates(apps, refs)
		},
		Acknowledge: func(apps []clients.AppResult, before map[string]map[string]string) {
			_ = session.Acknowledge(apps, before)
		},
		Save:     func(s store.Settings) error { return store.SaveSettings(e, s) },
		View:     store.LoadView(e),
		SaveView: func(v store.View) error { return store.SaveView(e, v) },
	}
}

// demoInput is the input of `purrmit --demo`.
func demoInput() tui.Input { return demoWith(nil) }

// demoWith is the demo with its made-up computer changed before it is judged.
func demoWith(change func(*inventory.Inventory)) tui.Input {
	in := tui.Input{Locale: localeUK, Version: "test", Color: true, Settings: store.Defaults()}
	demo.FillWith(&in, change)
	// The tests cover the lookups question on the made-up computer; the demo itself turns it off.
	in.Lookups = true
	return in
}

// dropNamed takes the records of the given names out of the made-up computer, with the parts of a
// plugin among them.
func dropNamed(names ...string) func(*inventory.Inventory) {
	return func(inv *inventory.Inventory) {
		for a := range inv.Apps {
			app := &inv.Apps[a]
			gone := map[string]bool{}
			for _, e := range app.Extensions {
				if slices.Contains(names, e.Name) {
					gone[e.ID] = true
				}
			}
			kept := app.Extensions[:0]
			for _, e := range app.Extensions {
				if !gone[e.ID] && !gone[e.Parent] {
					kept = append(kept, e)
				}
			}
			app.Extensions = kept
		}
	}
}

// seenWithout remembers a launch over the fixture home that did not see the records of the given
// names, so the next launch finds them new: a thing that is fine by its findings is worth a look
// until it is answered.
func seenWithout(t *testing.T, e *env.Env, names ...string) {
	t.Helper()
	inv := inventory.Load(e)
	dropNamed(names...)(&inv)
	verdict.Open(e).Judge(inv.Apps)
}

// secondLaunch makes an input look like a later launch: settings saved, lookups answered.
func secondLaunch(in tui.Input) tui.Input {
	in.FirstRun = false
	in.Settings.Lookups = store.LookupsYes
	return in
}

// start builds the model at a window size and lets discovery finish.
func start(t *testing.T, in tui.Input, w, h int) *tui.Model {
	t.Helper()
	m := tui.New(in)
	m.Send(tea.WindowSizeMsg{Width: w, Height: h})
	m.LoadNow()
	return m
}

// key builds a key press as the terminal reports it.
func key(s string) tea.KeyPressMsg {
	switch s {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "left":
		return tea.KeyPressMsg{Code: tea.KeyLeft}
	case "right":
		return tea.KeyPressMsg{Code: tea.KeyRight}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	case "space":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "end":
		return tea.KeyPressMsg{Code: tea.KeyEnd}
	case "home":
		return tea.KeyPressMsg{Code: tea.KeyHome}
	case "pgdown":
		return tea.KeyPressMsg{Code: tea.KeyPgDown}
	case "pgup":
		return tea.KeyPressMsg{Code: tea.KeyPgUp}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "ctrl+c":
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	case "ctrl+u":
		return tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}
	case "shift+tab":
		return tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	}
	r := []rune(s)
	return tea.KeyPressMsg{Code: r[0], Text: s}
}

// press sends keys; a key name longer than one letter that is not a named key is typed.
func press(m *tui.Model, keys ...string) {
	for _, k := range keys {
		switch k {
		case "enter", "esc", "up", "down", "left", "right", "backspace", "space", "ctrl+c", "ctrl+u", "tab", "shift+tab", "home", "end", "pgdown", "pgup":
			m.Send(key(k))
		default:
			for _, r := range k {
				m.Send(key(string(r)))
			}
		}
	}
}

// plain is the frame without styles, trailing spaces cut, as golden files keep it.
func plain(m *tui.Model) string {
	return trimLines(ansi.Strip(m.Frame()))
}

func trimLines(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n") + "\n"
}

// homeWith200 writes a Claude Code config with 200 user-level servers into a fresh home, each
// worth a look for a key written in its command line.
func homeWith200(t *testing.T) *env.Env {
	t.Helper()
	root := t.TempDir()
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	b.WriteString(`{"mcpServers": {`)
	for i := range 200 {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `"server-%03d": {"command": "npx", "args": ["-y", "@example/server-%03d", "--api-key", "%s-%03d"]}`, i, i, envtest.SecretMarker, i)
	}
	b.WriteString("}}")
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	return envtest.New(t, root, home)
}
