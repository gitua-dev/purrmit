package tui_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
)

// The agent skill in the interface: the group `ПОРАДА` on Overview, the skill
// screen, its add / remove / update, and the settings row. A fake SkillWriter stands in for the
// seam where the state of each app matters; one test goes through the real writer.

// fakeSkill is a SkillWriter over a state per app: Prepare and Remove plan writes that change it.
type fakeSkill struct {
	order  []model.ClientID
	states map[model.ClientID]tui.SkillState
	// fail are the errors the writes of an app return.
	fail     map[model.ClientID]error
	prepared [][]model.ClientID
	removed  []model.ClientID
	// names are the names of the records, by app; "purrmit-check" when not set.
	names map[model.ClientID]string
}

func newFakeSkill(states ...any) *fakeSkill {
	f := &fakeSkill{states: map[model.ClientID]tui.SkillState{}, fail: map[model.ClientID]error{}}
	for i := 0; i+1 < len(states); i += 2 {
		app := model.ClientID(states[i].(string))
		f.order = append(f.order, app)
		f.states[app] = states[i+1].(tui.SkillState)
	}
	return f
}

// mockup is the state of the approved mock-up.
func mockup() *fakeSkill {
	return newFakeSkill("claude-code", tui.SkillMissing, "codex", tui.SkillMissing,
		"claude-desktop", tui.SkillAccountOnly, "vscode", tui.SkillNotYet)
}

func (f *fakeSkill) writer() *tui.SkillWriter {
	return &tui.SkillWriter{
		Targets: func([]clients.AppResult) []tui.SkillTarget {
			var out []tui.SkillTarget
			for _, app := range f.order {
				t := tui.SkillTarget{App: app, State: f.states[app]}
				if t.State == tui.SkillAdded || t.State == tui.SkillStale || t.State == tui.SkillOccupied {
					name := "purrmit-check"
					if n, ok := f.names[app]; ok {
						name = n
					}
					t.Record = &model.Extension{Client: app, Kind: model.KindSkill, Name: name, ID: string(app) + "/purrmit-check"}
				}
				out = append(out, t)
			}
			return out
		},
		Prepare: func(ticked []tui.SkillTarget) (*tui.Install, error) {
			var apps []model.ClientID
			inst := &tui.Install{ID: "skill-test"}
			for _, t := range ticked {
				app := t.App
				apps = append(apps, app)
				inst.Apps = append(inst.Apps, tui.InstallApp{App: app, Name: "purrmit-check", Plan: &tui.Plan{
					How: store.HowAdd, Restart: app,
					Apply: func() error {
						if err := f.fail[app]; err != nil {
							return err
						}
						f.states[app] = tui.SkillAdded
						return nil
					},
				}})
			}
			f.prepared = append(f.prepared, apps)
			return inst, nil
		},
		Remove: func(t tui.SkillTarget) (*tui.Plan, error) {
			app := t.App
			return &tui.Plan{How: store.HowMove, Restart: app, Apply: func() error {
				if err := f.fail[app]; err != nil {
					return err
				}
				f.removed = append(f.removed, app)
				f.states[app] = tui.SkillMissing
				return nil
			}}, nil
		},
	}
}

// skillInput is a later launch of the demo with the skill of f (nil: no skill writer) and the
// settings saved in a jailed store; it writes for real (not the demo).
func skillInput(t *testing.T, f *fakeSkill) (tui.Input, *env.Env) {
	t.Helper()
	e := envtest.Home(t, "empty")
	in := secondLaunch(demoInput())
	w := *in.Write
	w.Demo = false
	w.Skill = nil
	if f != nil {
		w.Skill = f.writer()
	}
	in.Write = &w
	in.Save = func(s store.Settings) error { return store.SaveSettings(e, s) }
	return in, e
}

func offered(m *tui.Model) bool {
	text := plain(m)
	return strings.Contains(text, "ПОРАДА") || strings.Contains(text, "Скіл для агентів")
}

// toSkillRow brings the row of the group `ПОРАДА` under the cursor of Overview.
func toSkillRow(t *testing.T, m *tui.Model) {
	t.Helper()
	press(m, "1", "end")
	if !strings.Contains(selectedLine(m), "Скіл для агентів") {
		t.Fatalf("the last row of Overview is not the skill:\n%s", plain(m))
	}
}

// A1: Overview ends with the group while the offer is open, and not when it is answered, an app
// has the skill (of this release or stale), no app can take it, or the build has no skill.
func TestSkillOfferOnOverview(t *testing.T) {
	cases := []struct {
		name     string
		fake     *fakeSkill
		answered bool
		want     bool
	}{
		{"open", mockup(), false, true},
		{"answered", mockup(), true, false},
		{"added", newFakeSkill("claude-code", tui.SkillAdded, "codex", tui.SkillMissing), false, false},
		{"stale", newFakeSkill("claude-code", tui.SkillMissing, "codex", tui.SkillStale), false, false},
		{"none can take it", newFakeSkill("claude-code", tui.SkillOccupied, "claude-desktop", tui.SkillAccountOnly, "vscode", tui.SkillNotYet), false, false},
		{"no skill writer", nil, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in, _ := skillInput(t, c.fake)
			in.Settings.SkillOffer = c.answered
			m := start(t, in, 134, 40)
			press(m, "end")
			if got := offered(m); got != c.want {
				t.Fatalf("offered %v, want %v:\n%s", got, c.want, plain(m))
			}
			if !c.want {
				return
			}
			// The last group, open, one row; the verdict line and the header do not count it.
			wantIn(t, m, "[-] ПОРАДА 1", "› Скіл для агентів перевіряти до встановлення", "27 розширень · 5 застосунків")
			// Its pane says what the skill does; Enter opens the screen.
			wantIn(t, m, "Скіл просить агента перед", "Enter відкрити")
			press(m, "home")
			wantIn(t, m, "Є погане: 1. І ще 3 речі, на які варто глянути.", "Оновилось: 3.", "Решта 17 у порядку, вимкнено 3.")
			press(m, "end")
			do(m, "enter")
			wantScreen(t, m, "skill")
		})
	}
	// The narrow layout has the same group, without a pane.
	in, _ := skillInput(t, mockup())
	m := start(t, in, 80, 24)
	toSkillRow(t, m)
	if strings.Contains(plain(m), "покаже тобі результат") {
		t.Errorf("a pane in the narrow layout:\n%s", plain(m))
	}
}

// specMockup is the approved mock-up of the skill screen (testdata/skill-screen.txt), its lines
// trimmed, blank ones out.
func specMockup(t *testing.T) []string {
	t.Helper()
	block, err := os.ReadFile(filepath.Join("testdata", "skill-screen.txt"))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, l := range strings.Split(string(block), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	if len(out) < 10 {
		t.Fatalf("the mock-up is %d lines", len(out))
	}
	return out
}

// A2: the screen says what the mock-up says, line for line in its order, at both sizes.
func TestSkillScreenIsTheMockup(t *testing.T) {
	want := specMockup(t)
	for _, size := range [][2]int{{134, 40}, {80, 24}} {
		t.Run(sizeName(size), func(t *testing.T) {
			in, _ := skillInput(t, mockup())
			m := start(t, in, size[0], size[1])
			toSkillRow(t, m)
			do(m, "enter")
			lines := strings.Split(plain(m), "\n")
			at := 0
			for _, w := range want {
				for at < len(lines) && !strings.Contains(lines[at], w) {
					at++
				}
				if at == len(lines) {
					t.Fatalf("the mock-up line %q is not on the screen (in its order):\n%s", w, plain(m))
				}
				at++
			}
		})
	}
}

// skillCase opens the skill screen of the mock-up's state from Overview.
func skillCase(f func() *fakeSkill, keys ...string) func(t *testing.T, w, h int, en, rich bool) *tui.Model {
	return func(t *testing.T, w, h int, en, rich bool) *tui.Model {
		in, _ := skillInput(t, f())
		if en {
			in.Locale = localeEN
		}
		if rich {
			in.Depth = tui.DepthRich
		}
		m := start(t, in, w, h)
		press(m, "end")
		do(m, "enter")
		do(m, keys...)
		return m
	}
}

// A2: golden frames of the screen: the mock-up's state at 134×40 in both languages and at 80×24,
// and the states after each action.
func TestGoldenSkill(t *testing.T) {
	added := func() *fakeSkill {
		return newFakeSkill("claude-code", tui.SkillAdded, "codex", tui.SkillStale, "claude-desktop", tui.SkillAccountOnly, "antigravity", tui.SkillOccupied)
	}
	held := func() *fakeSkill {
		f := mockup()
		f.fail["codex"] = &tui.WriteError{Fail: tui.FailHeld, Path: "/home/user/.codex/skills"}
		return f
	}
	cases := []struct {
		name string
		m    func(t *testing.T, w, h int, en, rich bool) *tui.Model
		w, h int
		en   bool
		rich bool
	}{
		{"mockup", skillCase(mockup), 134, 40, false, true},
		{"mockup-en", skillCase(mockup), 134, 40, true, true},
		{"mockup-80x24", skillCase(mockup), 80, 24, false, false},
		{"unticked", skillCase(mockup, "up", "up", "space", "down", "space"), 80, 24, false, false},
		{"added", skillCase(mockup, "enter"), 80, 24, false, false},
		{"held", skillCase(held, "enter"), 80, 24, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			frame := plain(c.m(t, c.w, c.h, c.en, c.rich))
			envtest.AssertNoSecrets(t, c.name, frame)
			goldenFrame(t, frame)
		})
	}
	// From the settings: an added and a stale app, the user's own folder; the remove question.
	for _, c := range []struct {
		name string
		keys []string
	}{{"settings-added", nil}, {"settings-remove-ask", []string{"down", "enter"}}} {
		t.Run(c.name, func(t *testing.T) {
			in, _ := skillInput(t, added())
			m := start(t, in, 80, 24)
			toSettingsSkill(t, m)
			do(m, "enter")
			do(m, c.keys...)
			goldenFrame(t, plain(m))
		})
	}
}

// toSettingsSkill brings the row `Скіл для агентів` of the settings under the cursor.
func toSettingsSkill(t *testing.T, m *tui.Model) {
	t.Helper()
	press(m, ",")
	for range 5 {
		if strings.Contains(selectedLine(m), "Скіл для агентів") || strings.Contains(selectedLine(m), "Skill for agents") {
			return
		}
		press(m, "down")
	}
	t.Fatalf("no skill row in the settings:\n%s", plain(m))
}

// A3: only the ticked rows reach Prepare, and only a SkillMissing row has a tick at all.
func TestSkillOnlyTickedRowsArePrepared(t *testing.T) {
	f := mockup()
	in, _ := skillInput(t, f)
	m := start(t, in, 134, 40)
	toSkillRow(t, m)
	do(m, "enter")
	wantIn(t, m, "› Додати скіл")
	// Up to Claude Code, untick it, back down to «Додати скіл».
	do(m, "up", "up")
	if !strings.Contains(selectedLine(m), "[x] Claude Code") {
		t.Fatalf("not on Claude Code:\n%s", plain(m))
	}
	do(m, "space")
	wantIn(t, m, "[ ] Claude Code", "[x] Codex")
	do(m, "down", "down", "enter")
	if len(f.prepared) != 1 || !slices.Equal(f.prepared[0], []model.ClientID{"codex"}) {
		t.Fatalf("Prepare got %v, want [codex]", f.prepared)
	}
	wantIn(t, m, "Додано. Тепер агент має перевіряти розширення перед встановленням.", "Якщо Codex зараз відкритий, перезапусти його")

	// Every state but SkillMissing: no box, nothing to tick; Prepare never sees them.
	g := newFakeSkill("claude-code", tui.SkillAdded, "codex", tui.SkillMissing, "claude-desktop", tui.SkillAccountOnly,
		"vscode", tui.SkillNotYet, "antigravity", tui.SkillOccupied)
	in, _ = skillInput(t, g)
	in.Settings.SkillOffer = true
	m = start(t, in, 134, 40)
	toSettingsSkill(t, m)
	do(m, "enter")
	if n := strings.Count(plain(m), "[x]") + strings.Count(plain(m), "[ ]"); n != 1 {
		t.Fatalf("%d boxes, want 1 (Codex):\n%s", n, plain(m))
	}
	wantIn(t, m, "Claude Code додано", "Claude Desktop скіли додаються лише в самому застосунку",
		"VS Code сюди purrmit ще не ставить", "Antigravity твій скіл purrmit-check лишиться як є")
	// Space on every item down from the first: only Codex flips; the last choice is «Назад».
	do(m, "home")
	for range 6 {
		if strings.Contains(selectedLine(m), "Додати скіл") {
			break
		}
		do(m, "space", "space", "down")
	}
	do(m, "enter")
	if len(g.prepared) != 1 || !slices.Equal(g.prepared[0], []model.ClientID{"codex"}) {
		t.Fatalf("Prepare got %v, want [codex]", g.prepared)
	}
}

// A4: «Не зараз» and an add that reached an app answer the offer for good (read back from the
// store) and the group is gone; an add that failed in every app does not.
func TestSkillOfferAnswered(t *testing.T) {
	saved := func(t *testing.T, e *env.Env) bool {
		t.Helper()
		s, _, err := store.LoadSettings(e)
		if err != nil {
			t.Fatal(err)
		}
		return s.SkillOffer
	}
	t.Run("not now", func(t *testing.T) {
		in, e := skillInput(t, mockup())
		m := start(t, in, 134, 40)
		toSkillRow(t, m)
		do(m, "enter")
		do(m, "down", "enter")
		wantScreen(t, m, "home")
		if !saved(t, e) || offered(m) {
			t.Fatalf("saved %v, offered %v:\n%s", saved(t, e), offered(m), plain(m))
		}
		// The settings keep the row; from there the last choice reads «Назад».
		toSettingsSkill(t, m)
		wantIn(t, m, "Скіл для агентів не додано")
		do(m, "enter")
		wantIn(t, m, "› Додати скіл", "Назад")
		if strings.Contains(plain(m), "Не зараз") {
			t.Errorf("«Не зараз» once answered:\n%s", plain(m))
		}
	})
	t.Run("added", func(t *testing.T) {
		f := mockup()
		f.fail["claude-code"] = &tui.WriteError{Fail: tui.FailProtected, Path: "/home/user/.claude/skills"}
		in, e := skillInput(t, f)
		m := start(t, in, 134, 40)
		toSkillRow(t, m)
		do(m, "enter", "enter")
		wantIn(t, m, "Додано.", "У Claude Code не вдалося:", "Файл захищено від запису.",
			"› Додати скіл", "Прибрати", "Назад")
		if strings.Contains(plain(m), "Не зараз") {
			t.Errorf("«Не зараз» after the add answered the offer:\n%s", plain(m))
		}
		if !saved(t, e) {
			t.Fatal("the offer is not answered after an add")
		}
		do(m, "1")
		if offered(m) {
			t.Fatalf("the group is still there:\n%s", plain(m))
		}
	})
	t.Run("failed everywhere", func(t *testing.T) {
		f := mockup()
		for _, app := range []model.ClientID{"claude-code", "codex"} {
			f.fail[app] = &tui.WriteError{Fail: tui.FailProtected}
		}
		in, e := skillInput(t, f)
		m := start(t, in, 134, 40)
		toSkillRow(t, m)
		do(m, "enter", "enter")
		wantIn(t, m, "У Claude Code не вдалося:", "У Codex не вдалося:", "Не зараз")
		if strings.Contains(plain(m), "Додано.") || saved(t, e) || m.Settings().SkillOffer {
			t.Fatalf("a failed add answered the offer:\n%s", plain(m))
		}
		do(m, "1")
		if !offered(m) {
			t.Fatalf("the group is gone after a failed add:\n%s", plain(m))
		}
	})
}

// A5: «Прибрати» asks first; no removes nothing, yes removes every added and stale row, and the
// settings then read `не додано`.
func TestSkillRemoveAsksFirst(t *testing.T) {
	f := newFakeSkill("claude-code", tui.SkillAdded, "codex", tui.SkillStale, "claude-desktop", tui.SkillAccountOnly)
	in, _ := skillInput(t, f)
	m := start(t, in, 134, 40)
	toSettingsSkill(t, m)
	wantIn(t, m, "Скіл для агентів додано в Claude Code · застарів у Codex")
	do(m, "enter")
	choose(t, m, "Прибрати")
	do(m, "enter")
	// The question opens on «Скасувати».
	wantIn(t, m, "Прибрати purrmit-check з Claude Code і Codex?", "Копія зберігатиметься 30 днів.", "Прибрати", "› Скасувати")
	do(m, "enter")
	if len(f.removed) != 0 {
		t.Fatalf("removed after «Скасувати»: %v", f.removed)
	}
	choose(t, m, "Прибрати")
	do(m, "esc")
	wantScreen(t, m, "settings")
	do(m, "enter")
	choose(t, m, "Прибрати")
	do(m, "enter", "up", "enter")
	if !slices.Equal(f.removed, []model.ClientID{"claude-code", "codex"}) {
		t.Fatalf("removed %v", f.removed)
	}
	wantIn(t, m, "Прибрано. Повернути можна в «Історії змін».", "[x] Claude Code", "[x] Codex")
	do(m, "esc")
	wantIn(t, m, "Скіл для агентів не додано")
}

// The user's own folder of the name is never what the question names, whatever its text
// calls itself; it is not removed.
func TestSkillRemoveLeavesTheUsersOwn(t *testing.T) {
	// The user's folder last: the name read last is its own.
	f := newFakeSkill("codex", tui.SkillAdded, "claude-code", tui.SkillOccupied)
	f.names = map[model.ClientID]string{"claude-code": "my-own-check"}
	in, _ := skillInput(t, f)
	m := start(t, in, 134, 40)
	toSettingsSkill(t, m)
	do(m, "enter")
	choose(t, m, "Прибрати")
	do(m, "enter")
	wantIn(t, m, "Прибрати purrmit-check з Codex?")
	do(m, "up", "enter")
	if !slices.Equal(f.removed, []model.ClientID{"codex"}) {
		t.Fatalf("removed %v", f.removed)
	}
	if strings.Contains(plain(m), "my-own-check") {
		t.Errorf("the user's own skill is named:\n%s", plain(m))
	}
}

// «Оновити» asks, removes the stale folder, scans, then adds the skill to that app.
func TestSkillUpdateStale(t *testing.T) {
	f := newFakeSkill("claude-code", tui.SkillMissing, "codex", tui.SkillStale)
	in, _ := skillInput(t, f)
	in.Settings.SkillOffer = true
	m := start(t, in, 134, 40)
	toSettingsSkill(t, m)
	do(m, "enter")
	wantIn(t, m, "[x] Claude Code", "Codex застарів", "Додати скіл", "Оновити", "Прибрати", "Назад")
	choose(t, m, "Оновити")
	do(m, "enter")
	wantIn(t, m, "Оновити скіл purrmit-check у Codex?", "› Оновити", "Скасувати")
	do(m, "enter")
	if !slices.Equal(f.removed, []model.ClientID{"codex"}) || len(f.prepared) != 1 || !slices.Equal(f.prepared[0], []model.ClientID{"codex"}) {
		t.Fatalf("removed %v, prepared %v", f.removed, f.prepared)
	}
	wantIn(t, m, "Додано. Тепер агент має перевіряти розширення перед встановленням.", "Codex додано")
	do(m, "esc")
	wantIn(t, m, "Скіл для агентів додано в Codex")
}

// A held file: the app's failure in the words of the install screens, «Спробувати ще для …»
// writes it once the file is free.
func TestSkillRetryHeld(t *testing.T) {
	f := mockup()
	f.fail["codex"] = &tui.WriteError{Fail: tui.FailHeld, Path: "/home/user/.codex/skills"}
	in, _ := skillInput(t, f)
	m := start(t, in, 134, 40)
	toSkillRow(t, m)
	do(m, "enter", "enter")
	wantIn(t, m, "Додано.", "У Codex не вдалося:", "Файл відкрито в іншій програмі",
		"/home/user/.codex/skills", "› Спробувати ще для Codex")
	delete(f.fail, "codex")
	do(m, "enter")
	if len(f.prepared) != 2 || !slices.Equal(f.prepared[1], []model.ClientID{"codex"}) {
		t.Fatalf("prepared %v", f.prepared)
	}
	wantIn(t, m, "Додано.", "Claude Code додано", "Codex додано")
	if strings.Contains(plain(m), "не вдалося") {
		t.Errorf("the failure stays after the retry:\n%s", plain(m))
	}
}

// Errors of Prepare and Remove are said in the words of the card; nothing raw.
func TestSkillPlanErrors(t *testing.T) {
	f := mockup()
	in, _ := skillInput(t, f)
	w := f.writer()
	w.Prepare = func([]tui.SkillTarget) (*tui.Install, error) {
		return nil, &tui.WriteError{Fail: tui.FailLink, Path: "/home/user/.codex/skills", Err: os.ErrPermission}
	}
	in.Write.Skill = w
	m := start(t, in, 134, 40)
	toSkillRow(t, m)
	do(m, "enter", "enter")
	wantIn(t, m, "У Claude Code не вдалося:", "У Codex не вдалося:", "Файл налаштувань або папка на шляху до нього")
	if strings.Contains(plain(m), "permission") {
		t.Errorf("a raw error on screen:\n%s", plain(m))
	}

	g := newFakeSkill("claude-code", tui.SkillAdded)
	in, _ = skillInput(t, g)
	w = g.writer()
	w.Remove = func(tui.SkillTarget) (*tui.Plan, error) {
		return nil, &tui.WriteError{Fail: tui.FailGone, Err: os.ErrNotExist}
	}
	in.Write.Skill = w
	load, loads := in.Load, 0
	in.Load = func(p func(clients.AppResult)) inventory.Inventory { loads++; return load(p) }
	m = start(t, in, 134, 40)
	toSettingsSkill(t, m)
	do(m, "enter")
	choose(t, m, "Прибрати")
	before := loads
	do(m, "enter")
	wantIn(t, m, "У Claude Code не вдалося:", "запису purrmit-check на попередньому місці вже немає")
	// The line says the list is updated: it is, by a scan.
	if loads != before+1 {
		t.Errorf("%d scans after a folder that was gone, want 1", loads-before)
	}
	if strings.Contains(plain(m), "Прибрати purrmit-check з") || strings.Contains(plain(m), "not exist") {
		t.Errorf("asked about nothing, or a raw error:\n%s", plain(m))
	}
}

// A6: the settings row says where the skill is.
func TestSkillSettingsRow(t *testing.T) {
	cases := []struct {
		name string
		fake *fakeSkill
		want string
	}{
		{"none", mockup(), "не додано"},
		{"one app", newFakeSkill("claude-code", tui.SkillMissing, "codex", tui.SkillAdded), "додано в Codex"},
		{"two apps", newFakeSkill("claude-code", tui.SkillAdded, "codex", tui.SkillAdded, "vscode", tui.SkillNotYet), "додано в Claude Code, Codex"},
		{"stale", newFakeSkill("claude-code", tui.SkillMissing, "codex", tui.SkillStale), "застарів у Codex"},
		{"not offered", nil, "тут недоступний"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in, _ := skillInput(t, c.fake)
			m := start(t, in, 134, 40)
			toSettingsSkill(t, m)
			if line := selectedLine(m); !strings.Contains(line, c.want) {
				t.Fatalf("the row reads %q, want %q", line, c.want)
			}
			do(m, "enter")
			if c.fake == nil {
				wantScreen(t, m, "settings")
				wantIn(t, m, "У цій збірці purrmit не додає скіл для агентів.")
				return
			}
			wantScreen(t, m, "skill")
		})
	}
	// English.
	in, _ := skillInput(t, newFakeSkill("claude-code", tui.SkillAdded, "codex", tui.SkillStale))
	in.Locale = localeEN
	m := start(t, in, 134, 40)
	toSettingsSkill(t, m)
	if line := selectedLine(m); !strings.Contains(line, "added to Claude Code · out of date in Codex") {
		t.Fatalf("the row reads %q", line)
	}
}

// The demo shows every step and writes nothing: it says so, and keeps the answer in memory.
func TestSkillDemo(t *testing.T) {
	m := start(t, secondLaunch(demoInput()), 134, 40)
	toSkillRow(t, m)
	do(m, "enter")
	wantIn(t, m, "[x] Claude Code", "[x] Codex", "Claude Desktop скіли додаються лише в самому застосунку",
		"Antigravity сюди purrmit ще не ставить", "› Додати скіл", "Не зараз")
	do(m, "enter")
	wantIn(t, m, "Додано.", "Це демо: насправді нічого не змінено.")
	if !m.Settings().SkillOffer {
		t.Error("the demo's offer is not answered for the run")
	}
	do(m, "1")
	if offered(m) {
		t.Fatalf("the group stays in the demo:\n%s", plain(m))
	}
}

// A7: the whole flow through the real seam in a jailed home: add, the settings say where, remove,
// the settings say none, and the apps' skill folders hold no purrmit-check.
func TestSkillThroughTheRealSeam(t *testing.T) {
	in, e := writeInput(t, "real-shapes")
	m := start(t, in, 134, 40)
	dirs := []string{
		filepath.Join(e.Home, ".claude", "skills", "purrmit-check"),
		filepath.Join(e.Home, ".codex", "skills", "purrmit-check"),
	}
	for _, d := range dirs {
		if _, err := os.Stat(d); !os.IsNotExist(err) {
			t.Fatalf("%s is there before the add: %v", d, err)
		}
	}
	toSkillRow(t, m)
	do(m, "enter")
	wantIn(t, m, "[x] Claude Code", "[x] Codex", "Claude Desktop скіли додаються лише в самому застосунку", "› Додати скіл")
	do(m, "enter")
	wantIn(t, m, "Додано. Тепер агент має перевіряти розширення перед встановленням.", "Claude Code додано", "Codex додано")
	for _, d := range dirs {
		if _, err := os.Stat(filepath.Join(d, "SKILL.md")); err != nil {
			t.Fatalf("no skill in %s: %v", d, err)
		}
	}
	if s, _, _ := store.LoadSettings(e); !s.SkillOffer {
		t.Error("the offer is not answered")
	}
	// The skill purrmit wrote is not "new" on Overview, and the group is gone.
	do(m, "1")
	if offered(m) || strings.Contains(plain(m), "purrmit-check") {
		t.Fatalf("Overview after the add:\n%s", plain(m))
	}
	toSettingsSkill(t, m)
	wantIn(t, m, "Скіл для агентів додано в Claude Code, Codex")
	do(m, "enter")
	choose(t, m, "Прибрати")
	do(m, "enter")
	wantIn(t, m, "Прибрати purrmit-check з Claude Code і Codex?")
	do(m, "up", "enter")
	wantIn(t, m, "Прибрано. Повернути можна в «Історії змін».")
	do(m, "esc")
	wantIn(t, m, "Скіл для агентів не додано")
	for _, d := range dirs {
		if _, err := os.Stat(d); !os.IsNotExist(err) {
			t.Errorf("%s is still there after «Прибрати»: %v", d, err)
		}
	}
}
