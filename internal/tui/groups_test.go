package tui_test

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
)

// What the user opened or closed survives a restart: a toggle is saved, a new
// program started on the same home shows it, and view.json holds no names, paths or commands.
func TestGroupMemory(t *testing.T) {
	in, e := realInput(t, "real-shapes")
	// The hook program is new, so the hooks of Claude Code hold a flagged thing.
	seenWithout(t, e, "agent-hub")
	m := start(t, secondLaunch(in), 134, 40)
	toLine("ВАРТО ГЛЯНУТИ")(t, m)
	press(m, "enter")
	toLine("У ПОРЯДКУ")(t, m)
	press(m, "enter")
	saved := store.LoadView(e)
	look, fine := saved.Groups["home/look"], saved.Groups["home/fine"]
	if look.Open || len(look.Held) == 0 || !fine.Open {
		t.Fatalf("saved: %+v", saved)
	}
	if !slices.IsSorted(look.Held) {
		t.Errorf("held keys are sorted: %v", look.Held)
	}

	again := start(t, secondLaunch(inputFor(e)), 134, 40)
	if f := plain(again); !strings.Contains(f, "[+] ▲ ВАРТО ГЛЯНУТИ") || !strings.Contains(f, "[-] ✓ У ПОРЯДКУ") {
		t.Fatalf("a restart forgot the groups:\n%s", f)
	}

	// A group of an app's page, by the app's id and the kind's.
	if err := again.Open(tui.ScreenApp, "Claude Code"); err != nil {
		t.Fatal(err)
	}
	toLine("Хуки")(t, again)
	press(again, "enter")
	if g, ok := store.LoadView(e).Groups["app/claude-code/hooks"]; !ok || g.Open || len(g.Held) == 0 {
		t.Fatalf("the hooks of Claude Code: %+v", store.LoadView(e).Groups)
	}

	raw, err := os.ReadFile(filepath.Join(e.StateDir(), "view.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"agent-hub", "notes-hook", "team-tools", "flow-mcp", ".claude", "~/", "Claude", "npx", "node"} {
		if strings.Contains(string(raw), name) {
			t.Errorf("view.json holds %q in clear:\n%s", name, raw)
		}
	}
	if st, _ := os.Stat(filepath.Join(e.StateDir(), "view.json")); st.Mode().Perm() != 0o600 {
		t.Errorf("view.json mode %v", st.Mode().Perm())
	}
}

// A closed group opens again when it holds a bad or worth-a-look thing it did not hold when it was
// closed; with nothing new it stays closed.
func TestGroupReopensOnNewThing(t *testing.T) {
	in, e := realInput(t, "real-shapes")
	m := start(t, secondLaunch(in), 134, 40)
	toLine("ВАРТО ГЛЯНУТИ")(t, m)
	press(m, "enter")
	if f := plain(start(t, secondLaunch(inputFor(e)), 134, 40)); !strings.Contains(f, "[+] ▲ ВАРТО ГЛЯНУТИ") {
		t.Fatalf("nothing new: the group stays closed:\n%s", f)
	}
	// One of the things was not there when the group was closed.
	v := store.LoadView(e)
	g := v.Groups["home/look"]
	g.Held = g.Held[1:]
	v.Groups["home/look"] = g
	if err := store.SaveView(e, v); err != nil {
		t.Fatal(err)
	}
	if f := plain(start(t, secondLaunch(inputFor(e)), 134, 40)); !strings.Contains(f, "[-] ▲ ВАРТО ГЛЯНУТИ") {
		t.Fatalf("a new thing re-opens the group:\n%s", f)
	}
}

// A broken view.json means the defaults, no error; it is overwritten on the next toggle only.
func TestGroupMemoryBroken(t *testing.T) {
	_, e := realInput(t, "real-shapes")
	path := filepath.Join(e.StateDir(), "view.json")
	if err := os.MkdirAll(e.StateDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := start(t, secondLaunch(inputFor(e)), 134, 40)
	f := plain(m)
	if !strings.Contains(f, "[-] ▲ ВАРТО ГЛЯНУТИ") || !strings.Contains(f, "[+] ✓ У ПОРЯДКУ") || strings.Contains(f, "view") {
		t.Fatalf("defaults:\n%s", f)
	}
	if raw, _ := os.ReadFile(path); string(raw) != "{not json" {
		t.Fatal("a broken file was overwritten without a toggle")
	}
	toLine("У ПОРЯДКУ")(t, m)
	press(m, "enter")
	if !store.LoadView(e).Groups["home/fine"].Open {
		t.Fatal("the toggle was not saved over the broken file")
	}
}

// --demo reads no state and writes none: SaveView is nil, a toggle works for the run only.
func TestGroupMemoryDemo(t *testing.T) {
	in := secondLaunch(demoInput())
	if in.SaveView != nil || len(in.View.Groups) != 0 {
		t.Fatal("the demo has a store of the groups")
	}
	m := start(t, in, 134, 40)
	toLine("У ПОРЯДКУ")(t, m)
	press(m, "enter")
	if !m.Groups().Groups["home/fine"].Open || !strings.Contains(plain(m), "[-] ✓ У ПОРЯДКУ") {
		t.Fatalf("the toggle holds for the run:\n%s", plain(m))
	}
	if strings.Contains(plain(m), "наступного разу") {
		t.Error("the demo does not promise to remember")
	}
}

// The page of an app with a flagged hook: the group "Hooks" counts
// every hook, lists the flagged ones first and is open; never "Hooks · 0" over a flagged hook.
func TestAppPageFlaggedHook(t *testing.T) {
	in, e := realInput(t, "real-shapes")
	// The hook program is new since the launch before: worth a look until it is answered.
	seenWithout(t, e, "agent-hub")
	m := start(t, secondLaunch(in), 134, 60)
	if err := m.Open(tui.ScreenApp, "Claude Code"); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(plain(m), "\n")
	head := lineOf(t, m, "[-] Хуки")
	fields := strings.Fields(lines[head])
	count := fields[len(fields)-1]
	// Under the header and its rule: the rows of the group, up to the blank line.
	var rows []string
	for _, l := range lines[head+2:] {
		parts := strings.SplitN(l, "│", 2)
		if strings.TrimSpace(parts[len(parts)-1]) == "" {
			break
		}
		rows = append(rows, l)
	}
	if len(rows) == 0 || !strings.Contains(rows[0], "▲ agent-hub") {
		t.Fatalf("the flagged hook first:\n%s", plain(m))
	}
	if count != strconv.Itoa(len(rows)) {
		t.Errorf("the header says %s, the group lists %d:\n%s", count, len(rows), plain(m))
	}
	fine := false
	for _, r := range rows {
		if strings.Contains(r, "✓ ") {
			fine = true
		} else if fine {
			t.Errorf("a flagged row after a fine one: %q", r)
		}
	}
}

// The header of a closed group at the bottom of the window stays: no text below it waits, unlike
// a section title (seen at 100×30 on a real-shapes home).
func TestClosedHeaderAtBottomStays(t *testing.T) {
	in, _ := realInput(t, "real-shapes")
	m := start(t, secondLaunch(in), 100, 30)
	if f := plain(m); !strings.Contains(f, "[+] ✓ У ПОРЯДКУ") {
		t.Fatalf("the closed header at the bottom was cut:\n%s", f)
	}
}

// Every key the screens save is one store.LoadView keeps: a group the user chose is not dropped
// on the next launch.
func TestGroupKeysAreKnownToTheStore(t *testing.T) {
	for _, id := range []string{"claude-code", "claude-desktop", "codex", "vscode", "antigravity"} {
		for _, k := range tui.GroupKeys(id) {
			if !store.ValidGroupKey(k) {
				t.Errorf("the store drops %q", k)
			}
		}
	}
}

// A damaged entry means its default, and a toggle does not write it back (a saved
// "home/apps": null started Overview with the apps closed).
func TestGroupMemoryDamagedEntry(t *testing.T) {
	_, e := realInput(t, "real-shapes")
	path := filepath.Join(e.StateDir(), "view.json")
	if err := os.MkdirAll(e.StateDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	bad := `{"schema": 1, "groups": {"home/apps": null, "agent-hub": {"open": false, "held": ["agent-hub"]}}}`
	if err := os.WriteFile(path, []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}
	m := start(t, secondLaunch(inputFor(e)), 134, 40)
	if f := plain(m); !strings.Contains(f, "[-] ТВОЇ ЗАСТОСУНКИ") {
		t.Fatalf("the apps group takes its default, open:\n%s", f)
	}
	toLine("У ПОРЯДКУ")(t, m)
	press(m, "enter")
	raw, _ := os.ReadFile(path)
	if strings.Contains(string(raw), "agent-hub") || strings.Contains(string(raw), "null") || !strings.Contains(string(raw), "home/fine") {
		t.Errorf("the toggle wrote back the damaged entries:\n%s", raw)
	}
}

// An app with no extensions still shows the kinds every user meets, closed with 0, and a note
// under them (the page once showed only the note). A header with 0 does not
// open: Enter, Space, → and a click do nothing and nothing is saved.
func TestEmptyKindsShownAndShut(t *testing.T) {
	in, e := realInput(t, "claude-code-empty")
	m := start(t, secondLaunch(in), 80, 24)
	press(m, "2", "right")
	wantScreen(t, m, "app:Claude Code")
	f := plain(m)
	for _, s := range []string{"Скіли", "Хуки", "MCP-сервери", "У Claude Code немає розширень."} {
		if !strings.Contains(f, s) {
			t.Fatalf("no %q:\n%s", s, f)
		}
	}
	// An empty kind carries no open / closed sign: there is nothing to open.
	if strings.Contains(f, "[+]") || strings.Contains(f, "[-]") {
		t.Errorf("an empty kind shows an open / closed sign:\n%s", f)
	}
	head := lineOf(t, m, "Скіли")
	if fields := strings.Fields(strings.Split(f, "\n")[head]); fields[len(fields)-1] != "0" {
		t.Errorf("the header of an empty kind counts 0: %q", strings.Split(f, "\n")[head])
	}
	toLine("Скіли")(t, m)
	press(m, "enter", "space", "right")
	m.Send(tea.MouseClickMsg{X: 4, Y: head, Button: tea.MouseLeft})
	if f := plain(m); strings.Contains(f, "[-]") || strings.Contains(f, "Тут немає жодного.") {
		t.Errorf("an empty kind opened:\n%s", f)
	}
	if v := store.LoadView(e); len(v.Groups) != 0 {
		t.Errorf("a toggle of an empty kind was saved: %+v", v.Groups)
	}
	// A kind saved open before it became empty is shown closed.
	if err := store.SaveView(e, store.View{Groups: map[string]store.GroupState{"app/claude-code/skills": {Open: true}}}); err != nil {
		t.Fatal(err)
	}
	again := start(t, secondLaunch(inputFor(e)), 80, 24)
	press(again, "2", "right")
	if f := plain(again); strings.Contains(f, "[-] Скіли") {
		t.Errorf("an empty kind saved open:\n%s", f)
	}
}

// The selection follows what was selected, not its row number: Скіли of
// Claude Code closed from Overview's copy of the page moved the right pane of "Застосунки" from
// the header "Дозволи" to flow-mcp.
func TestSelectionKeepsItsThing(t *testing.T) {
	m := start(t, secondLaunch(demoInput()), 134, 40)
	press(m, "2", "right", "end", "up")
	if l := selectedLine(m); !strings.Contains(l, "Дозволи") {
		t.Fatalf("the header Дозволи is expected to be selected: %q", l)
	}
	press(m, "1")
	toLine("16 розширень")(t, m)
	press(m, "enter", "home", "enter")
	if f := plain(m); !strings.Contains(f, "[+] Скіли") {
		t.Fatalf("Скіли closed:\n%s", f)
	}
	press(m, "2")
	if l := selectedLine(m); !strings.Contains(l, "Дозволи") {
		t.Errorf("the right pane lost its header: %q\n%s", l, plain(m))
	}

	// Overview: a thing answered above the cursor leaves the cursor on its thing.
	h := start(t, secondLaunch(demoInput()), 134, 40)
	toLine("web-clipper")(t, h)
	if err := h.Open(tui.ScreenCard, "Claude Code/agent-hub"); err != nil {
		t.Fatal(err)
	}
	press(h, "down", "enter")
	wantScreen(t, h, "home")
	if l := selectedLine(h); !strings.Contains(l, "web-clipper") {
		t.Errorf("Overview after an answer above: %q\n%s", l, plain(h))
	}
	// The thing itself gone (answered): the cursor goes to the next thing of its group.
	toLine("flow-mcp")(t, h)
	if err := h.Open(tui.ScreenCard, "Claude Code/flow-mcp"); err != nil {
		t.Fatal(err)
	}
	press(h, "down", "enter")
	if l := selectedLine(h); !strings.Contains(l, "Claude Desktop") {
		t.Errorf("the answered thing gone: %q\n%s", l, plain(h))
	}
	// A group above the cursor closed elsewhere: the cursor stays on its thing.
	toLine("web-clipper")(t, h)
	h.CloseGroup("home/bad")
	if l := selectedLine(h); !strings.Contains(l, "web-clipper") {
		t.Errorf("a group above closed: %q\n%s", l, plain(h))
	}
}

// A frame of open groups makes no keys of the flagged things (every render
// digested every flagged thing of every open group). They are made when a group is closed, and
// for a group closed with a record (to see whether it holds something new), not otherwise.
func TestFrameMakesNoKeys(t *testing.T) {
	in, e := realInput(t, "real-shapes")
	m := start(t, secondLaunch(in), 134, 40)
	if err := m.Open(tui.ScreenApp, "Claude Code"); err != nil {
		t.Fatal(err)
	}
	press(m, "esc")
	before := tui.ItemKeyRuns()
	for range 5 {
		_ = m.Frame()
		press(m, "down", "up")
	}
	if n := tui.ItemKeyRuns() - before; n != 0 {
		t.Fatalf("frames and moves made %d lists of keys", n)
	}
	toLine("ВАРТО ГЛЯНУТИ")(t, m)
	press(m, "enter")
	if n := tui.ItemKeyRuns() - before; n == 0 {
		t.Error("a close made no keys")
	}
	if g := store.LoadView(e).Groups["home/look"]; len(g.Held) != 2 {
		t.Errorf("held: %v", g.Held)
	}
}

// Two different things with one name and kind are told apart by their folder
// ("summarize" twice in "У порядку"); a name used once gets no folder.
func TestSameNamesToldApart(t *testing.T) {
	in, _ := realInput(t, "real-shapes")
	in = secondLaunch(in)
	in.View = store.View{Groups: map[string]store.GroupState{"home/fine": {Open: true}}}
	m := start(t, in, 134, 60)
	var rows []string
	for _, l := range strings.Split(plain(m), "\n") {
		if strings.Contains(l, "summarize") {
			rows = append(rows, l)
		}
	}
	if len(rows) != 2 {
		t.Fatalf("want two rows of summarize, got:\n%s", plain(m))
	}
	// The folder stands between the kind and the apps (last, it was cut first).
	parts := map[string]bool{}
	for _, l := range rows {
		f := strings.Split(l, " · ")
		if len(f) >= 3 {
			parts[strings.TrimSpace(f[1])] = true
		}
	}
	if len(parts) != 2 || parts["config"] != true || parts["antigravity"] != true {
		t.Errorf("the two summarize rows are not told apart by config / antigravity: %v\n%s", parts, strings.Join(rows, "\n"))
	}
	if f := plain(m); strings.Contains(f, "agy-pre-tool") && strings.Contains(lineText(f, "agy-pre-tool"), "~/") {
		t.Errorf("a unique name got a folder: %q", lineText(f, "agy-pre-tool"))
	}
}

func lineText(frame, s string) string {
	for _, l := range strings.Split(frame, "\n") {
		if strings.Contains(l, s) {
			return l
		}
	}
	return ""
}
