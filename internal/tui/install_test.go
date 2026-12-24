package tui_test

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/golden"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/demo"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
)

// The screens of an install. The reports come
// from the demo's made-up check, built by the real pipeline (inventory.Examine, the registry
// findings, the verdict); what step 1 offers and where each app stands come from a made-up
// Installer (fakeInstall) or the demo's own, so every state can be drawn. The real seam is run in
// install_real_test.go.

// fakeInstall is a made-up Installer and the undo of its rows. Its plans write nothing; they
// record the order they are applied in, and can fail an app once.
type fakeInstall struct {
	mu      sync.Mutex
	offer   tui.InstallOffer
	targets []tui.InstallTarget
	// failOnce fails the first write of an app with this failure.
	failOnce map[model.ClientID]tui.WriteFail
	// conflict makes the undo of an app's row a FailConflict until it is forced.
	conflict map[model.ClientID]bool
	// undoFailOnce fails the first undo write of an app's row with this failure.
	undoFailOnce map[model.ClientID]tui.WriteFail

	applied  []string
	choices  []tui.InstallChoice
	ticked   [][]model.ClientID
	undone   []string
	forced   []string
	seq      int
	rows     map[string][]store.HistoryRow
	asked    []string
	prepares int
	// names are the names of the variables each plan was handed a value for (never a value:
	// Done clears the map of values once no retry is offered).
	names [][]string
	// trimmed is set when every value handed was already cut of what surrounds it.
	trimmed []bool
}

func newFake(offer tui.InstallOffer, targets ...tui.InstallTarget) *fakeInstall {
	return &fakeInstall{offer: offer, targets: targets, failOnce: map[model.ClientID]tui.WriteFail{},
		conflict: map[model.ClientID]bool{}, undoFailOnce: map[model.ClientID]tui.WriteFail{}, rows: map[string][]store.HistoryRow{}}
}

// can is a row of step 2 that can take it.
func can(app model.ClientID) tui.InstallTarget {
	return tui.InstallTarget{App: app, State: tui.InstallCan}
}

func (f *fakeInstall) installer() *tui.Installer {
	return &tui.Installer{
		Offer: func(r *check.Report) tui.InstallOffer {
			o := f.offer
			if o.Not == 0 && o.Name == "" {
				o.Name = r.Ext.Name
			}
			return o
		},
		Folder: func(typed string) (string, error) {
			switch strings.TrimSpace(typed) {
			case "~/Notes", demo.Home + "/Notes":
				return demo.Home + "/Notes", nil
			}
			return "", &tui.WriteError{Fail: tui.FailNoFolder, Path: typed}
		},
		Targets: func(_ *check.Report, _ tui.InstallChoice, _ []clients.AppResult) []tui.InstallTarget {
			out := slices.Clone(f.targets)
			for i := range out {
				if out[i].Name == "" && out[i].Tickable() {
					out[i].Name = f.offer.Name
				}
			}
			return out
		},
		Prepare: f.prepare,
		Rows: func(id string) ([]store.HistoryRow, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			var out []store.HistoryRow
			for _, r := range f.rows[id] {
				if r.State == store.StateDone {
					out = append([]store.HistoryRow{r}, out...)
				}
			}
			return out, nil
		},
	}
}

func (f *fakeInstall) prepare(r *check.Report, c tui.InstallChoice, ticked []tui.InstallTarget) (*tui.Install, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.prepares++
	for _, v := range c.Values {
		for _, ch := range strings.TrimFunc(v, unicode.IsSpace) {
			if unicode.IsControl(ch) {
				return nil, &tui.WriteError{Fail: tui.FailKeyChars}
			}
		}
	}
	id := c.ID
	if id == "" {
		f.seq++
		id = "inst-" + strconv.Itoa(f.seq)
	}
	f.choices = append(f.choices, c)
	var names []string
	cut := true
	for name, v := range c.Values {
		names = append(names, name)
		cut = cut && v == strings.TrimFunc(v, unicode.IsSpace) && v != ""
	}
	slices.Sort(names)
	f.names = append(f.names, names)
	f.trimmed = append(f.trimmed, cut)
	var apps []model.ClientID
	inst := &tui.Install{ID: id}
	for _, t := range ticked {
		apps = append(apps, t.App)
		app, name := t.App, t.Name
		if name == "" {
			name = r.Ext.Name
		}
		p := &tui.Plan{How: store.HowAdd, Restart: app}
		p.Apply = func() error {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.applied = append(f.applied, string(app))
			if fail, ok := f.failOnce[app]; ok {
				delete(f.failOnce, app)
				return &tui.WriteError{Fail: fail, Path: "~/.config/" + string(app) + ".json"}
			}
			f.rows[id] = append(f.rows[id], store.HistoryRow{ID: id + "-" + string(app), App: string(app), Name: name,
				Action: store.ActionInstall, How: store.HowAdd, Copy: true, State: store.StateDone, Install: id})
			return nil
		}
		inst.Apps = append(inst.Apps, tui.InstallApp{App: app, Name: name, Plan: p})
	}
	f.ticked = append(f.ticked, apps)
	return inst, nil
}

// undo is Writer.Undo of the fake's rows.
func (f *fakeInstall) undo(id string, replace bool) (*tui.Plan, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, id)
	for inst, rows := range f.rows {
		for i := range rows {
			row := &f.rows[inst][i]
			if row.ID != id {
				continue
			}
			app := model.ClientID(row.App)
			if f.conflict[app] && !replace {
				return nil, &tui.WriteError{Fail: tui.FailConflict}
			}
			if replace {
				f.forced = append(f.forced, id)
			}
			return &tui.Plan{How: store.HowAdd, Restart: app, Apply: func() error {
				f.mu.Lock()
				defer f.mu.Unlock()
				if fail, ok := f.undoFailOnce[app]; ok {
					delete(f.undoFailOnce, app)
					return &tui.WriteError{Fail: fail, Path: "~/.config/" + string(app) + ".json"}
				}
				f.undone = append(f.undone, id)
				row.State = store.StateUndone
				return nil
			}}, nil
		}
	}
	return nil, &tui.WriteError{Fail: tui.FailUndone}
}

// installInput is a later launch of the demo whose check answers at once, with an installer: the
// fake's (Writer.Demo off), or the demo's own when f is nil.
func installInput(locale string, f *fakeInstall) tui.Input {
	in := secondLaunch(demoInput())
	in.Locale = locale
	in.Check = demo.Checker(in.Env, 0)
	w := demo.Writer()
	if f != nil {
		w.Install = f.installer()
		w.Undo = f.undo
		w.Demo = false
	}
	in.Write = w
	return in
}

// act presses keys and runs what each asks to run; "paste:<text>" pastes.
func act(m *tui.Model, keys ...string) {
	for _, k := range keys {
		if text, ok := strings.CutPrefix(k, "paste:"); ok {
			run(m, m.Send(tea.PasteMsg{Content: text}))
			continue
		}
		do(m, k)
	}
}

// checkLink checks a link from the field of "Перевірка" and runs the check to its end.
func checkLink(m *tui.Model, link string) {
	press(m, "3")
	m.Send(tea.PasteMsg{Content: link})
	do(m, "enter")
}

// installCase is one state of the install screens: the link checked, the installer (nil: the
// demo's), the keys pressed after the result, and the screen it ends on.
type installCase struct {
	name   string
	link   string
	fake   func() *fakeInstall
	keys   []string
	screen string
	// report replaces the demo's check with a report made by hand.
	report func(*env.Env) *check.Report
}

const keyNotes = "NOTES_TOKEN"

// notesOffer is the made-up notes-sync of the demo: a folder argument and a key.
func notesOffer(folders tui.FolderAsk) tui.InstallOffer {
	return tui.InstallOffer{Name: "notes-sync", Folders: folders, Keys: []check.Key{
		{Name: keyNotes, Description: "Create it at notes.example/settings/tokens", Secret: true, Required: true},
	}}
}

func offerOnly(o tui.InstallOffer) func() *fakeInstall {
	return func() *fakeInstall { return newFake(o, can("claude-code")) }
}

func notOffer(not check.NotInstallable) func() *fakeInstall {
	return offerOnly(tui.InstallOffer{Not: not})
}

// everyRow is step 2 with every state of a row at once.
func everyRow() *fakeInstall {
	return newFake(tui.InstallOffer{Name: "notes-sync"},
		can("claude-code"),
		tui.InstallTarget{App: "claude-desktop", State: tui.InstallCan, Name: "notes-sync-2"},
		tui.InstallTarget{App: "vscode", State: tui.InstallReplace, Was: "1.3.0"},
		tui.InstallTarget{App: "codex", State: tui.InstallReplace},
		tui.InstallTarget{App: "cursor", State: tui.InstallSame},
		tui.InstallTarget{App: "devin-desktop", State: tui.InstallOccupied},
		tui.InstallTarget{App: "gemini-cli", State: tui.InstallNoSkills},
		tui.InstallTarget{App: "opencode", State: tui.InstallReadOnly},
		tui.InstallTarget{App: "antigravity", State: tui.InstallCan, Fail: &tui.WriteError{Fail: tui.FailProtected}},
	)
}

// twoApps is notes-sync with a folder and a key into Claude Code and Claude Desktop, VS Code having
// it already.
func twoApps() *fakeInstall {
	return newFake(notesOffer(tui.FolderAskOneOrHome), can("claude-code"), can("claude-desktop"),
		tui.InstallTarget{App: "vscode", State: tui.InstallSame})
}

// toKeys goes from step 1 of twoApps to the key step: one folder, ~/Notes, both apps ticked.
var toKeys = []string{"enter", "~/Notes", "enter", "space", "down", "space", "down", "enter"}

// The steps from the key step of twoApps to Done: without the key, or with one typed.
var (
	withoutKey = append(slices.Clone(toKeys), "down", "down", "enter")
	withKey    = append(slices.Clone(toKeys), "sk-demo", "down", "enter")
)

func failDesktop() *fakeInstall {
	f := twoApps()
	f.failOnce["claude-desktop"] = tui.FailHeld
	return f
}

func conflictDesktop() *fakeInstall {
	f := twoApps()
	f.conflict["claude-desktop"] = true
	return f
}

var installCases = []installCase{
	// Step 1 of each kind.
	{name: "step1-none", link: demo.LinkOK, fake: offerOnly(tui.InstallOffer{Name: "notes-sync"}), screen: "check:result"},
	{name: "step1-one-or-home", link: demo.LinkOK, screen: "check:result"},
	{name: "step1-required", link: demo.LinkOK, fake: offerOnly(tui.InstallOffer{Name: "notes-sync", Folders: tui.FolderAskRequired}), screen: "check:result"},
	{name: "step1-previous", link: demo.LinkLook, screen: "check:result"},
	{name: "step1-bad", link: demo.LinkBad, screen: "check:result"},
	{name: "step1-bad-sure", link: demo.LinkBad, keys: []string{"down", "down", "enter"}, screen: "check:result"},
	{name: "step1-skill-media", link: demo.LinkSeveral, keys: []string{"enter"}, screen: "check:result"},
	// Something in the skill's text has to be read first: the cursor waits on «Не ставити».
	{name: "step1-read-first", link: handLink, screen: "check:result", fake: offerOnly(tui.InstallOffer{}),
		report: func(e *env.Env) *check.Report { return handSkill(e, hiddenComment) }},
	// A plugin with a skill: the app installs it itself.
	{name: "step1-plugin", link: "github.com/acme/notes", screen: "check:result", fake: notOffer(check.NotPlugin),
		report: func(e *env.Env) *check.Report { return handPlugin(e) }},
	// No install: one line by the reason.
	{name: "not-server", link: demo.LinkOK, fake: notOffer(check.NotServer), screen: "check:result"},
	{name: "not-incomplete", link: demo.LinkOK, fake: notOffer(check.NotIncomplete), screen: "check:result"},
	{name: "not-malicious", link: demo.LinkBad, fake: notOffer(check.NotMalicious), screen: "check:result"},
	{name: "not-removed", link: demo.LinkBad, fake: notOffer(check.NotRemoved), screen: "check:result"},
	{name: "not-launch", link: demo.LinkOK, fake: notOffer(check.NotLaunch), screen: "check:result"},
	{name: "not-local", link: demo.LinkOK, fake: notOffer(check.NotLocalServer), screen: "check:result"},
	// The folder field with a folder that is not there.
	{name: "folder-error", link: demo.LinkOK, keys: []string{"enter", "~/Nope", "enter"}, screen: "install:folder"},
	// Step 2: every row state; "nothing ticked"; already installed; nowhere.
	{name: "where-every-row", link: demo.LinkOK, fake: everyRow, keys: []string{"enter"}, screen: "install:where"},
	{name: "where-nothing-ticked", link: demo.LinkOK, fake: everyRow, keys: []string{"enter", "down", "down", "down", "down", "enter"}, screen: "install:where"},
	{name: "already", link: demo.LinkInstalled, keys: []string{"enter"}, screen: "install:where"},
	{name: "nowhere", link: demo.LinkOK, keys: []string{"enter"}, screen: "install:where", fake: func() *fakeInstall {
		return newFake(tui.InstallOffer{Name: "notes-sync"}, tui.InstallTarget{App: "claude-desktop", State: tui.InstallNoSkills},
			tui.InstallTarget{App: "antigravity", State: tui.InstallReadOnly})
	}},
	// The key step with Claude Desktop and VS Code ticked; its empty-field line; FailKeyChars.
	{name: "keys", link: demo.LinkOK, fake: keysFake, keys: keysSteps, screen: "install:keys"},
	{name: "keys-empty", link: demo.LinkOK, fake: keysFake, keys: append(slices.Clone(keysSteps), "down", "enter"), screen: "install:keys"},
	{name: "keys-chars", link: demo.LinkOK, fake: keysFake, keys: append(slices.Clone(keysSteps), "paste:sk-\x07bell", "down", "enter"), screen: "install:keys"},
	// Done: full; with a failure and its retry; a skill; the demo.
	{name: "done-full", link: demo.LinkOK, fake: twoApps, keys: withoutKey, screen: "install:done"},
	{name: "done-failure", link: demo.LinkOK, fake: failDesktop, keys: withKey, screen: "install:done"},
	{name: "done-retried", link: demo.LinkOK, fake: failDesktop, keys: append(slices.Clone(withKey), "down", "down", "enter"), screen: "install:done"},
	{name: "done-skill", link: demo.LinkSeveral, screen: "install:done", fake: func() *fakeInstall {
		return newFake(tui.InstallOffer{Name: "notes-export"}, can("claude-code"), can("codex"),
			tui.InstallTarget{App: "claude-desktop", State: tui.InstallNoSkills})
	}, keys: []string{"enter", "enter", "space", "down", "space", "down", "enter"}},
	// A program among the files that were not read.
	{name: "skill-unread", link: demo.LinkSeveral, keys: []string{"enter"}, screen: "check:result", fake: func() *fakeInstall {
		return newFake(tui.InstallOffer{Name: "notes-export", Unread: "helper.exe"}, can("claude-code"))
	}},
	{name: "done-demo", link: demo.LinkOK, keys: []string{"enter", "~/Notes", "enter", "space", "down", "down", "down", "enter", "sk-demo", "down", "enter"}, screen: "install:done"},
	// «Скасувати встановлення»: the conflict question, all gone, one kept.
	{name: "undo-conflict", link: demo.LinkOK, fake: conflictDesktop, keys: append(slices.Clone(withoutKey), "down", "enter"), screen: "install:done"},
	{name: "undo-all-gone", link: demo.LinkOK, fake: twoApps, keys: append(slices.Clone(withoutKey), "down", "enter"), screen: "install:done"},
	{name: "undo-one-kept", link: demo.LinkOK, fake: conflictDesktop, keys: append(slices.Clone(withoutKey), "down", "enter", "enter"), screen: "install:done"},
	// The history of changes with an install row (the demo's).
	{name: "history", screen: "*tui.history"},
}

// keysFake is a server with a key that Claude Desktop keeps in its file and VS Code asks for itself.
func keysFake() *fakeInstall {
	return newFake(notesOffer(tui.FolderAskNone), can("claude-desktop"), can("vscode"))
}

// keysSteps go from step 1 of keysFake to the key step.
var keysSteps = []string{"enter", "space", "down", "space", "down", "enter"}

// runInstallCase draws a case at a size with the input changed by mutate.
func runInstallCase(t *testing.T, c installCase, w, h int, locale string, mutate func(*tui.Input)) *tui.Model {
	t.Helper()
	var f *fakeInstall
	if c.fake != nil {
		f = c.fake()
	}
	in := installInput(locale, f)
	if c.report != nil {
		answering(&in, c.report)
	}
	if mutate != nil {
		mutate(&in)
	}
	m := start(t, in, w, h)
	if c.link == "" {
		if err := m.Open(tui.ScreenHistory, ""); err != nil {
			t.Fatal(err)
		}
	} else {
		checkLink(m, c.link)
	}
	act(m, c.keys...)
	if got := m.Screen(); got != c.screen {
		t.Fatalf("%s: screen %q, want %q\n%s", c.name, got, c.screen, plain(m))
	}
	envtest.AssertNoSecrets(t, c.name, m.Frame())
	return m
}

// TestGoldenInstall draws every state of the install screens at 120×36 and 80×24, in Ukrainian and
// English; at 80×24 also without colour (the same layout) and in ASCII.
func TestGoldenInstall(t *testing.T) {
	langs := map[string]string{"uk": localeUK, "en": localeEN}
	for _, size := range [][2]int{{120, 36}, {80, 24}} {
		for _, lang := range []string{"uk", "en"} {
			for _, c := range installCases {
				t.Run(sizeName(size)+"/"+lang+"/"+c.name, func(t *testing.T) {
					m := runInstallCase(t, c, size[0], size[1], langs[lang], nil)
					golden.RequireEqual(t, plain(m))
					if size[0] != 80 || lang != "uk" {
						return
					}
					raw := runInstallCase(t, c, size[0], size[1], langs[lang], func(in *tui.Input) { in.Color = false }).Frame()
					if strings.Contains(raw, "\x1b") {
						t.Fatalf("an escape code in a frame without colour")
					}
					if trimLines(raw) != plain(m) {
						t.Errorf("no colour changes the layout:\n%s\nwith colour:\n%s", trimLines(raw), plain(m))
					}
				})
			}
		}
	}
	for _, c := range installCases {
		t.Run("ascii/"+c.name, func(t *testing.T) {
			raw := runInstallCase(t, c, 80, 24, localeUK, func(in *tui.Input) { in.ASCII = true; in.Color = false }).Frame()
			for _, r := range raw {
				if r > unicode.MaxASCII && !unicode.Is(unicode.Cyrillic, r) {
					t.Fatalf("non-ASCII character %q in an ASCII frame:\n%s", r, raw)
				}
			}
			golden.RequireEqual(t, trimLines(raw))
		})
	}
}

// No golden of the package says "safe"; «Поставити» is said only on the screens of an install.
func TestGoldenInstallWords(t *testing.T) {
	var files []string
	err := filepath.WalkDir("testdata", func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, ".golden") {
			files = append(files, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	install := 0
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		if strings.Contains(text, "безпечно") || strings.Contains(strings.ToLower(text), " safe") {
			t.Errorf("%s says \"safe\"", f)
		}
		inInstall := strings.Contains(filepath.ToSlash(f), "TestGoldenInstall/")
		if inInstall {
			install++
		}
		if strings.Contains(text, "Поставити") && !inInstall {
			t.Errorf("%s offers «Поставити» outside the install screens", f)
		}
		// The values typed in the cases of the key step.
		for _, typed := range []string{"sk-demo", "sk-test", "bell"} {
			if strings.Contains(text, typed) {
				t.Errorf("%s shows a typed key %q", f, typed)
			}
		}
	}
	if install < 5*len(installCases) {
		t.Fatalf("only %d golden files of the install", install)
	}
}
