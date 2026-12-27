package tui_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
	"github.com/gitua-dev/purrmit/internal/writeui"
)

// The words of a question and of a result name what the action really does: what an undo asks
// depends on what the change was, the restart line on whether something was stopped, the keep
// line on whether the entry holds keys.

// said is the text of the screen's content column as one line, so a sentence reads whole however
// it wraps beside the sidebar.
func said(m *tui.Model) string {
	var out []string
	for _, l := range strings.Split(plain(m), "\n") {
		if _, right, ok := strings.Cut(l, "│"); ok {
			l = right
		}
		out = append(out, strings.Fields(l)...)
	}
	return strings.Join(out, " ")
}

func wantSaid(t *testing.T, m *tui.Model, texts ...string) {
	t.Helper()
	all := said(m)
	for _, text := range texts {
		if !strings.Contains(all, text) {
			t.Errorf("no %q in the frame:\n%s", text, plain(m))
		}
	}
}

type byLang struct{ uk, en string }

func (b byLang) in(lang string) string {
	if lang == "en" {
		return b.en
	}
	return b.uk
}

var (
	cancelWord  = byLang{"Скасувати", "Cancel"}
	removeWord  = byLang{"Прибрати", "Remove"}
	replaceWord = byLang{"Замінити", "Replace"}
	noLeave     = byLang{"Ні, лишити як є", "No, leave it"}
	yesPutBack  = byLang{"Так, повернути", "Yes, put it back"}

	askAddedServer = byLang{
		"{name} змінився після встановлення. Прибрати його разом зі змінами? Копії не буде.",
		"{name} has changed since the install. Remove it with the changes? No copy will be kept.",
	}
	askAddedSkill = byLang{
		"{name} змінився після встановлення. Прибрати його разом зі змінами?",
		"{name} has changed since the install. Remove it with the changes?",
	}
	askUpdated = byLang{
		"{name} змінився після оновлення. Повернути попередню версію все одно?",
		"{name} has changed since the update. Put the previous version back anyway?",
	}
	askOther = byLang{
		"{name} з того часу змінився. Замінити його збереженою копією?",
		"{name} has changed since then. Replace it with the saved copy?",
	}

	askOwn = byLang{
		"{name} з того часу змінився. Повернути лише те, що змінив purrmit?",
		"{name} has changed since then. Put back only what purrmit changed?",
	}
	putBackWord = byLang{"Повернути", "Put back"}

	resultRemoved  = byLang{"Прибрано.", "Removed."}
	resultRestored = byLang{"Повернуто.", "Restored."}

	seeDesktop   = byLang{"Перезапусти Claude Desktop, щоб він побачив зміну.", "Restart Claude Desktop for it to see the change."}
	stopsDesktop = byLang{
		"Якщо Claude Desktop зараз відкритий, перезапусти його: до того розширення може ще працювати.",
		"If Claude Desktop is open now, restart it: until then the extension may still be running.",
	}
)

// undoKinds is every kind of recorded change, with the question its undo asks when the thing
// changed since, and what the undo says it did.
var undoKinds = []struct {
	name              string
	action, how, kind string
	ask, yes, no      byLang
	// noFirst: the answer that changes nothing is drawn first.
	noFirst bool
	result  byLang
	stops   bool
}{
	{"added server", store.ActionInstall, store.HowAdd, "local-server", askAddedServer, removeWord, cancelWord, false, resultRemoved, true},
	{"added remote server", store.ActionInstall, store.HowAdd, "remote-server", askAddedServer, removeWord, cancelWord, false, resultRemoved, true},
	{"added skill", store.ActionInstall, store.HowAdd, "skill", askAddedSkill, removeWord, cancelWord, false, resultRemoved, true},
	{"updated", store.ActionInstall, store.HowArgs, "local-server", askUpdated, yesPutBack, noLeave, true, resultRestored, false},
	{"narrowed", store.ActionNarrow, store.HowArgs, "local-server", askOwn, putBackWord, cancelWord, false, resultRestored, false},
	{"switched off", store.ActionOff, store.HowSwitch, "local-server", askOwn, putBackWord, cancelWord, false, resultRestored, false},
	{"switched on", store.ActionOn, store.HowSwitch, "local-server", askOwn, putBackWord, cancelWord, false, resultRestored, true},
	{"ruled off", store.ActionOff, store.HowRule, "skill", askOwn, putBackWord, cancelWord, false, resultRestored, false},
	{"taken out", store.ActionOff, store.HowTakeOut, "local-server", askOther, replaceWord, cancelWord, false, resultRestored, false},
	{"removed", store.ActionRemove, store.HowTakeOut, "local-server", askOther, replaceWord, cancelWord, false, resultRestored, false},
	{"moved", store.ActionRemove, store.HowMove, "skill", askOther, replaceWord, cancelWord, false, resultRestored, false},
}

func TestUndoWordsByChange(t *testing.T) {
	for _, k := range undoKinds {
		for _, lang := range []string{"uk", "en"} {
			for _, changed := range []bool{false, true} {
				name := k.name + "/" + lang
				if changed {
					name += "/changed"
				}
				t.Run(name, func(t *testing.T) {
					w := &historyWriter{rows: []store.HistoryRow{{
						ID: "row", Time: envtest.FixedNow, App: "claude-desktop", Name: "notes", Kind: k.kind,
						Action: k.action, How: k.how, State: store.StateDone, Copy: true,
					}}}
					if changed {
						w.steps = []undoStep{{planErr: &tui.WriteError{Fail: tui.FailConflict}}}
					}
					m := startHistory(t, w, lang, [2]int{120, 36})
					drive(m, m.Send(key("enter")), 3)
					question := strings.ReplaceAll(k.ask.in(lang), "{name}", "notes")
					if changed {
						if f := said(m); !strings.Contains(f, question) ||
							(k.ask == askAddedSkill && strings.Contains(f, question+" "+byLang{"Копії", "No copy"}.in(lang))) {
							t.Fatalf("question, want %q:\n%s", question, plain(m))
						}
						first, second := k.yes.in(lang), k.no.in(lang)
						if k.noFirst {
							first, second = second, first
						}
						// The rows below carry an answer word of their own: look above them only.
						if f, _, _ := strings.Cut(plain(m), "14:05"); strings.LastIndex(f, first) >= strings.LastIndex(f, second) {
							t.Fatalf("order, want %q before %q:\n%s", first, second, f)
						}
						// The question opens on the answer that changes nothing.
						lineOf(t, m, "› "+k.no.in(lang))
						other(t, m, k.noFirst, k.yes.in(lang))
						drive(m, m.Send(key("enter")), 3)
						// Where the question promises to touch only purrmit's own change, the answer looks at
						// the entry once more before it writes.
						last := len(w.calls) - 1
						if last < 1 || last > 2 || !w.calls[last].replace || last == 2 && w.calls[1].replace || w.applies != 1 {
							t.Fatalf("yes: calls %v, applies %d\n%s", w.calls, w.applies, plain(m))
						}
					}
					restart := seeDesktop
					if k.stops {
						restart = stopsDesktop
					}
					wantSaid(t, m, k.result.in(lang), restart.in(lang))
					if other := (byLang{seeDesktop.uk, seeDesktop.en}); k.stops && strings.Contains(said(m), other.in(lang)) {
						t.Errorf("the line of a change that stops nothing:\n%s", plain(m))
					}
					if k.result == resultRemoved && strings.Contains(plain(m), resultRestored.in(lang)) {
						t.Errorf("a removal reads as put back:\n%s", plain(m))
					}
				})
			}
		}
	}
}

// other moves the cursor of a question from the answer it opens on to the yes: down where the
// yes is drawn second, up where it is first.
func other(t *testing.T, m *tui.Model, noFirst bool, yes string) {
	t.Helper()
	if noFirst {
		press(m, "down")
	} else {
		press(m, "up")
	}
	lineOf(t, m, "› "+yes)
}

// Done of an install asks the same question as the history for the same recorded change.
func TestDoneUndoQuestionByChange(t *testing.T) {
	claudeCodeStops := byLang{
		"Якщо Claude Code зараз відкритий, перезапусти його: до того розширення може ще працювати, а Claude Code може перезаписати цю зміну старими налаштуваннями.",
		"If Claude Code is open now, restart it: until then the extension may still be running, and Claude Code may write its old settings over the change.",
	}
	for _, c := range []struct {
		name      string
		how, kind string
		ask       byLang
		yes, no   byLang
		noFirst   bool
		desktop   byLang
	}{
		{"added server", store.HowAdd, "local-server", askAddedServer, removeWord, cancelWord, false, stopsDesktop},
		{"added skill", store.HowAdd, "skill", askAddedSkill, removeWord, cancelWord, false, stopsDesktop},
		{"updated", store.HowArgs, "local-server", askUpdated, yesPutBack, noLeave, true, seeDesktop},
	} {
		for _, lang := range []string{"uk", "en"} {
			for _, yes := range []bool{false, true} {
				answer := "no"
				if yes {
					answer = "yes"
				}
				t.Run(c.name+"/"+lang+"/"+answer, func(t *testing.T) {
					f := conflictDesktop()
					m := flowModel(t, f)
					checkLink(m, "https://www.npmjs.com/package/notes-sync")
					act(m, withoutKey...)
					wantScreen(t, m, "install:done")
					m.SetLanguage(lang)
					f.mu.Lock()
					for id := range f.rows {
						for i := range f.rows[id] {
							f.rows[id][i].How, f.rows[id][i].Kind = c.how, c.kind
						}
					}
					f.mu.Unlock()
					act(m, "down", "enter")
					name := f.rows["inst-1"][0].Name
					wantSaid(t, m, strings.ReplaceAll(c.ask.in(lang), "{name}", name), "› "+c.no.in(lang), c.yes.in(lang))
					first, second := c.yes.in(lang), c.no.in(lang)
					if c.noFirst {
						first, second = second, first
					}
					frame := plain(m)
					if strings.LastIndex(frame, first) >= strings.LastIndex(frame, second) {
						t.Errorf("order, want %q before %q:\n%s", first, second, frame)
					}
					if yes {
						other(t, m, c.noFirst, c.yes.in(lang))
					}
					act(m, "enter")
					if !yes {
						wantSaid(t, m, byLang{
							"Після встановлення були зміни, вибрано «" + c.no.uk + "».",
							"It changed after the install; chosen: \"" + c.no.en + "\".",
						}.in(lang))
						if len(f.forced) != 0 {
							t.Errorf("forced %v", f.forced)
						}
						return
					}
					if len(f.forced) != 1 {
						t.Fatalf("forced %v", f.forced)
					}
					// Claude Code's row is undone too: its own second reason only where it applies.
					code := claudeCodeStops
					if c.how == store.HowArgs {
						code = byLang{"Якщо Claude Code зараз відкритий, перезапусти його: інакше", "If Claude Code is open now, restart it: otherwise"}
					}
					wantSaid(t, m, c.desktop.in(lang), code.in(lang))
				})
			}
		}
	}
}

// The restart line of a card: turning off and removing say the extension may still run, turning
// on and narrowing keep the reason that the app has to see the change.
func TestCardRestartLineByAction(t *testing.T) {
	const oldDesktop, stillRuns = "щоб він побачив зміну", "може ще працювати"
	type step struct {
		card, action string
		keys         []string
		want         []string
		not          string
	}
	for _, c := range []struct {
		name, set string
		steps     []step
	}{
		{"claude desktop", "claude-desktop-basic", []step{
			{"Claude Desktop/filesystem", "Звузити до папки", []string{"enter", "~/Desktop", "enter", "enter"}, []string{seeDesktop.uk}, stillRuns},
			{"Claude Desktop/quick-notes", "Вимкнути", []string{"enter", "enter"}, []string{stopsDesktop.uk}, oldDesktop},
			{"Claude Desktop/quick-notes", "Увімкнути", []string{"enter"}, []string{seeDesktop.uk}, stillRuns},
			{"Claude Desktop/quick-notes", "Прибрати", []string{"enter", "up", "enter"}, []string{stopsDesktop.uk}, oldDesktop},
		}},
		{"codex switch", "codex-basic", []step{
			{"Codex/context7", "Вимкнути", []string{"enter"}, []string{"Якщо Codex зараз відкритий, перезапусти його: до того розширення може ще працювати."}, "щоб він побачив"},
			{"Codex/context7", "Увімкнути", []string{"enter"}, []string{"Якщо Codex зараз відкритий, перезапусти його, щоб він побачив зміну."}, stillRuns},
		}},
		{"claude code settings", "claude-code-basic", []step{
			{"Claude Code/local-weather", "Прибрати", []string{"enter", "up", "enter"}, []string{
				"Якщо Claude Code зараз відкритий, перезапусти його: до того розширення може ще працювати, а Claude Code може перезаписати цю зміну старими налаштуваннями.",
			}, "інакше"},
		}},
		{"claude code skill folder", "claude-code-skills", []step{
			{"Claude Code/summarize-changes", "Вимкнути", []string{"enter", "enter"}, []string{"Якщо Claude Code зараз відкритий, перезапусти його: до того розширення може ще працювати."}, "поверх"},
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			in, e := writeInput(t, c.set)
			if err := os.MkdirAll(filepath.Join(e.Home, "Desktop"), 0o700); err != nil {
				t.Fatal(err)
			}
			m := start(t, in, 120, 36)
			for _, s := range c.steps {
				card := s.card
				if err := m.Open(tui.ScreenCard, card); err != nil {
					t.Fatal(err)
				}
				choose(t, m, s.action)
				do(m, s.keys...)
				wantSaid(t, m, s.want...)
				if strings.Contains(said(m), s.not) {
					t.Errorf("%s %s says %q:\n%s", card, s.action, s.not, plain(m))
				}
			}
		})
	}
}

// The removal question names the keys the kept copy holds, only for an entry that has some.
func TestRemoveSaysKeysInTheCopy(t *testing.T) {
	keys := byLang{
		"Копія налаштувань разом із ключами зберігатиметься 30 днів. Якщо ключ міг витекти, заміни його в сервісі.",
		"A copy of the settings, keys included, will be kept for 30 days. If the key may have leaked, replace it at the service.",
	}
	plainKeep := byLang{"Копія зберігатиметься 30 днів.", "A copy will be kept for 30 days."}
	for _, c := range []struct {
		set, card string
		holds     bool
	}{
		{"claude-desktop-basic", "Claude Desktop/github", true},
		{"claude-desktop-basic", "Claude Desktop/quick-notes", false},
		{"claude-desktop-basic", "Claude Desktop/filesystem", false},
		{"claude-code-secrets", "Claude Code/github", true},
		{"claude-code-secrets", "Claude Code/notes-api", true},
		{"claude-code-secrets", "Claude Code/plain-setting", false},
	} {
		for _, lang := range []string{"uk", "en"} {
			t.Run(c.card+"/"+lang, func(t *testing.T) {
				in, _ := writeInput(t, c.set)
				m := start(t, in, 120, 36)
				if err := m.Open(tui.ScreenCard, c.card); err != nil {
					t.Fatal(err)
				}
				choose(t, m, "Прибрати")
				do(m, "enter")
				m.SetLanguage(lang)
				want, not := plainKeep, keys
				if c.holds {
					want, not = keys, plainKeep
				}
				wantSaid(t, m, want.in(lang))
				if strings.Contains(said(m), not.in(lang)) {
					t.Errorf("says %q:\n%s", not.in(lang), plain(m))
				}
				envtest.AssertNoSecrets(t, c.card, m.Frame())
			})
		}
	}
}

// The history says where the copies are and that they may hold keys, and About says what purrmit
// really does with a new extension.
func TestHistoryAndAboutWords(t *testing.T) {
	for _, lang := range []string{"uk", "en"} {
		t.Run(lang, func(t *testing.T) {
			m := startHistory(t, &historyWriter{rows: historyRows()}, lang, [2]int{120, 36})
			wantSaid(t, m, byLang{
				"Копія вимкненого зберігається, поки воно вимкнене. Інші копії purrmit тримає 30 днів. У копіях можуть бути ключі.",
				"A copy of what is turned off is kept while it is off. purrmit keeps other copies for 30 days. Copies may hold keys.",
			}.in(lang))
			if err := m.Open(tui.ScreenAbout, ""); err != nil {
				t.Fatal(err)
			}
			wantSaid(t, m, byLang{
				"Показує, до чого мають доступ розширення твоїх AI-застосунків, і перевіряє нове за посиланням, перш ніж ти його поставиш.",
				"Shows what the extensions of your AI apps can reach, and checks a new one by its link before you install it.",
			}.in(lang))
		})
	}
}

// A folder written into a server's arguments is said as what the settings name, not as a lock of
// purrmit: after an install and after narrowing a card.
func TestFolderIsNamedNotEnforced(t *testing.T) {
	for _, lang := range []string{"uk", "en"} {
		t.Run("install/"+lang, func(t *testing.T) {
			m := flowModel(t, twoApps())
			checkLink(m, "https://www.npmjs.com/package/notes-sync")
			act(m, "enter", "~/Notes", "enter", "space", "down", "down", "enter", "down", "down", "enter")
			wantScreen(t, m, "install:done")
			m.SetLanguage(lang)
			wantSaid(t, m, byLang{
				"У налаштуваннях вказано одну папку: ~/Notes. Дотримується цього сам сервер, purrmit його не обмежує.",
				"The settings name one folder: ~/Notes. The server itself keeps to it, purrmit does not enforce it.",
			}.in(lang))
		})
		t.Run("narrow/"+lang, func(t *testing.T) {
			in, e := writeInput(t, "claude-desktop-basic")
			if err := os.MkdirAll(filepath.Join(e.Home, "Desktop"), 0o700); err != nil {
				t.Fatal(err)
			}
			m := start(t, in, 120, 36)
			if err := m.Open(tui.ScreenCard, "Claude Desktop/filesystem"); err != nil {
				t.Fatal(err)
			}
			choose(t, m, "Звузити до папки")
			do(m, "enter", "~/Desktop", "enter", "enter")
			m.SetLanguage(lang)
			wantSaid(t, m, byLang{
				"filesystem тепер налаштовано лише на ~/Desktop.",
				"filesystem is now set to ~/Desktop only.",
			}.in(lang))
		})
	}
}

// An installed skill the user edited since: the history asks to remove it with the changes, and
// the yes takes the folder out of the app. Through the real writer in a jailed home.
func TestUndoOfEditedSkill(t *testing.T) {
	for _, lang := range []string{"uk", "en"} {
		t.Run(lang, func(t *testing.T) {
			in, e := writeInput(t, "real-shapes")
			m := start(t, in, 134, 40)
			toSkillRow(t, m)
			do(m, "enter", "enter")
			wantSaid(t, m, "Додано.")
			dir := filepath.Join(e.Home, ".claude", "skills", "purrmit-check")
			file := filepath.Join(dir, "SKILL.md")
			edited := read(t, file) + "\nmy own line\n"
			if err := os.WriteFile(file, []byte(edited), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := m.Open(tui.ScreenHistory, ""); err != nil {
				t.Fatal(err)
			}
			toLine("поставлено purrmit-check у Claude Code")(t, m)
			do(m, "enter")
			m.SetLanguage(lang)
			wantSaid(t, m, strings.ReplaceAll(askAddedSkill.in(lang), "{name}", "purrmit-check"), "› "+cancelWord.in(lang), removeWord.in(lang))
			do(m, "enter")
			if read(t, file) != edited {
				t.Fatal("«Скасувати» changed the skill")
			}
			do(m, "enter")
			other(t, m, false, removeWord.in(lang))
			do(m, "enter")
			wantSaid(t, m, resultRemoved.in(lang), byLang{
				"Якщо Claude Code зараз відкритий, перезапусти його: до того розширення може ще працювати.",
				"If Claude Code is open now, restart it: until then the extension may still be running.",
			}.in(lang))
			if _, err := os.Lstat(dir); !os.IsNotExist(err) {
				t.Errorf("the folder is still in the app: %v", err)
			}
		})
	}
}

// A server installed or updated by purrmit and edited since, through the real writer: the added
// entry is removed with the changes, the updated one gets its previous release back.
func TestUndoOfEditedServer(t *testing.T) {
	for _, c := range []struct {
		name, set, row, app string
		ask                 byLang
		yes                 byLang
		file                func(home string) string
		edit, gone, back    string
	}{
		{
			"added", "real-shapes", "поставлено filesystem у Claude Code", "Claude Code", askAddedServer, removeWord,
			func(home string) string { return filepath.Join(home, ".claude.json") },
			`"--extra",`, fsPkg + "@2025.8.21", "",
		},
		{
			"updated", "claude-desktop-basic", "поставлено filesystem у Claude Desktop", "Claude Desktop", askUpdated, yesPutBack,
			func(home string) string {
				return filepath.Join(home, ".config", "Claude", "claude_desktop_config.json")
			},
			`"/Users/username/Extra",`, fsPkg + "@2025.8.21", fsPkg + "@2.4.1",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := envtest.Home(t, c.set)
			in := secondLaunch(inputFor(e))
			in.Write = writeui.New(e)
			in.Check = func(context.Context, string, bool, func(check.Step)) (*check.Report, error) {
				r := fsReport()
				r.Ext.Kind, r.Keys = model.KindLocalServer, nil
				return r, nil
			}
			m := start(t, in, 120, 36)
			checkLink(m, "https://www.npmjs.com/package/"+fsPkg)
			act(m, "down", "enter")
			wantScreen(t, m, "install:where")
			// A replacement comes ticked, a new entry does not.
			if strings.Contains(plain(m), "[ ] "+c.app) {
				choose(t, m, "[ ] "+c.app)
				act(m, "space")
			}
			choose(t, m, "Поставити")
			act(m, "enter")
			wantScreen(t, m, "install:done")

			file := c.file(e.Home)
			data := read(t, file)
			at := strings.Index(data, `"`+c.gone+`"`)
			if at < 0 {
				t.Fatalf("not installed:\n%s", data)
			}
			if err := os.WriteFile(file, []byte(data[:at]+c.edit+data[at:]), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := m.Open(tui.ScreenHistory, ""); err != nil {
				t.Fatal(err)
			}
			toLine(c.row)(t, m)
			do(m, "enter")
			wantSaid(t, m, strings.ReplaceAll(c.ask.uk, "{name}", "filesystem"))
			other(t, m, c.ask == askUpdated, c.yes.uk)
			do(m, "enter")
			after := read(t, file)
			if strings.Contains(after, c.gone) {
				t.Errorf("the installed release is still there:\n%s", after)
			}
			if c.back != "" && !strings.Contains(after, c.back) {
				t.Errorf("the previous release is not back:\n%s", after)
			}
		})
	}
}

// The frames of the history around an addition and an update.
func TestGoldenUndoQuestion(t *testing.T) {
	for _, lang := range []string{"uk", "en"} {
		for _, size := range [][2]int{{120, 36}, {80, 24}} {
			for _, state := range []string{"added", "added-removed", "updated"} {
				t.Run(lang+"/"+sizeName(size)+"/"+state, func(t *testing.T) {
					how := store.HowAdd
					if state == "updated" {
						how = store.HowArgs
					}
					w := &historyWriter{rows: []store.HistoryRow{{
						ID: "row", Time: envtest.FixedNow, App: "claude-desktop", Name: "filesystem", Kind: "local-server",
						Action: store.ActionInstall, How: how, State: store.StateDone, Copy: true,
					}}}
					if state != "added-removed" {
						w.steps = []undoStep{{planErr: &tui.WriteError{Fail: tui.FailConflict}}}
					}
					m := startHistory(t, w, lang, size)
					drive(m, m.Send(key("enter")), 3)
					goldenFrame(t, plain(m))
				})
			}
		}
	}
}
