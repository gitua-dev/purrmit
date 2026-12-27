package writeui_test

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
	"github.com/gitua-dev/purrmit/internal/verdict"
	"github.com/gitua-dev/purrmit/internal/writer"
	"github.com/gitua-dev/purrmit/internal/writeui"
)

// reads is what every record says of itself, by ID: its verdict, its reasons with the fields that
// changed, an ordinary update, and when it was answered or checked.
func reads(apps []clients.AppResult) map[string]string {
	out := map[string]string{}
	for a := range apps {
		for i := range apps[a].Extensions {
			ext := &apps[a].Extensions[i]
			j := ext.Judgement
			text := fmt.Sprintf("verdict %d, off %t, answered %v, checked %v", j.Verdict, j.Off, j.Answered, j.Checked)
			for _, r := range j.Reasons {
				text += fmt.Sprintf("; %s %v", r.ID, r.Changed)
			}
			if j.Update != nil {
				text += fmt.Sprintf("; update %v", j.Update.Changed)
			}
			out[ext.ID] = text
		}
	}
	return out
}

// carried applies a plan and scans again the way the interface does after a write: a new session,
// then what the plan says is purrmit's own change is acknowledged.
func carried(t *testing.T, e *env.Env, p *tui.Plan) []clients.AppResult {
	t.Helper()
	if err := p.Apply(); err != nil {
		t.Fatalf("apply: %v", err)
	}
	s := verdict.Open(e)
	apps := scanned(e, s)
	if err := s.Acknowledge(apps, p.Seen); err != nil {
		t.Fatal(err)
	}
	return apps
}

func byID(t *testing.T, apps []clients.AppResult, id string) (*clients.AppResult, *model.Extension) {
	t.Helper()
	for a := range apps {
		for i := range apps[a].Extensions {
			if apps[a].Extensions[i].ID == id {
				return &apps[a], &apps[a].Extensions[i]
			}
		}
	}
	t.Fatalf("%s is not listed", id)
	return nil, nil
}

// planned plans one action of a card; a narrowing goes to ~/Notes.
func planned(t *testing.T, w *tui.Writer, apps []clients.AppResult, id string, act tui.Action) *tui.Plan {
	t.Helper()
	app, ext := byID(t, apps, id)
	var p *tui.Plan
	var err error
	if act == tui.ActionNarrow {
		p, err = w.Narrow(app, ext, "~/Notes")
	} else {
		p, err = w.Prepare(app, ext, act)
	}
	if err != nil {
		t.Skipf("refused: %v", err)
	}
	return p
}

func homeWithNotes(t *testing.T, set string) *env.Env {
	t.Helper()
	e := envtest.Home(t, set)
	if err := os.MkdirAll(filepath.Join(e.Home, "Notes"), 0o700); err != nil {
		t.Fatal(err)
	}
	return e
}

func answers(t *testing.T, e *env.Env) int {
	t.Helper()
	s, err := store.LoadSeen(e)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, item := range s.Items {
		if item.Answer != nil {
			n++
		}
	}
	return n
}

// Every action offered for every kind of record in every fixture home, and its undo: afterwards every
// record says what it said before the action, on the next start too, and no answer was made up.
func TestUndoLeavesNoChange(t *testing.T) {
	homes, err := os.ReadDir(filepath.Join(envtest.RepoRoot(t), "tests", "fixtures", "homes"))
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	done := map[string]int{}
	t.Cleanup(func() {
		if t.Skipped() {
			return // the homes do not fit this system: no action could be tried
		}
		for _, want := range []string{"claude-code/local-server", "claude-desktop/local-server", "vscode/local-server", "codex/local-server"} {
			for _, act := range []tui.Action{tui.ActionTurnOff, tui.ActionRemove} {
				if done[fmt.Sprintf("%s/%d", want, act)] == 0 {
					t.Errorf("%s: action %d was never tried: %v", want, act, slices.Sorted(maps.Keys(done)))
				}
			}
		}
	})
	for _, home := range homes {
		if !home.IsDir() {
			continue
		}
		probe := homeWithNotes(t, home.Name())
		w := writeui.New(probe)
		apps := scanned(probe, verdict.Open(probe))
		tried := map[string]bool{}
		for a := range apps {
			for i := range apps[a].Extensions {
				ext := &apps[a].Extensions[i]
				for _, act := range w.Offer(&apps[a], ext).List {
					id, what := ext.ID, fmt.Sprintf("%s/%s/%d", ext.Client, ext.Kind.Code(), act)
					like := fmt.Sprintf("%s/%d/%d/%t", what, ext.Scope, ext.State, len(ext.Events) > 1)
					if tried[like] {
						continue
					}
					tried[like] = true
					t.Run(home.Name()+"/"+what+"/"+ext.Name, func(t *testing.T) {
						t.Parallel()
						e := homeWithNotes(t, home.Name())
						w := writeui.New(e)
						apps := scanned(e, verdict.Open(e))
						before := reads(apps)
						carried(t, e, planned(t, w, apps, id, act))
						back, err := w.Undo(lastRow(t, e).ID, false)
						if err != nil {
							t.Fatalf("undo: %v", err)
						}
						now := reads(carried(t, e, back))
						if !maps.Equal(now, before) {
							for k := range before {
								if now[k] != before[k] {
									t.Errorf("%s\n after the undo %s\n before         %s", k, now[k], before[k])
								}
							}
						}
						if next := reads(scanned(e, verdict.Open(e))); !maps.Equal(next, before) {
							t.Error("the next start says something else")
						}
						if n := answers(t, e); n != 0 {
							t.Errorf("%d answers nobody gave", n)
						}
						mu.Lock()
						done[what]++
						mu.Unlock()
					})
				}
			}
		}
	}
}

// fourApps is a home with Claude Code, Claude Desktop, Codex and VS Code, where purrmit installed one
// server into all four with the whole home folder.
func fourApps(t *testing.T) *env.Env {
	t.Helper()
	e := homeWithNotes(t, "codex-basic")
	for _, set := range []string{"claude-code-empty", "claude-desktop-empty", "vscode-basic"} {
		if err := os.CopyFS(e.Home, os.DirFS(filepath.Join(envtest.RepoRoot(t), "tests", "fixtures", "homes", set))); err != nil {
			t.Fatal(err)
		}
	}
	s := verdict.Open(e)
	install := writeui.New(e).Install
	r := serverReport("2025.7.1")
	inst, err := install.Prepare(r, tui.InstallChoice{Home: true}, ticked(install.Targets(r, tui.InstallChoice{Home: true}, scanned(e, s))))
	if err != nil || len(inst.Apps) != 4 {
		t.Fatalf("installed into %d apps: %v", len(inst.Apps), err)
	}
	written(t, e, s, inst)
	return e
}

// installedIn is the record of the installed server in an app.
func installedIn(t *testing.T, apps []clients.AppResult, app model.ClientID) *model.Extension {
	t.Helper()
	for a := range apps {
		for i := range apps[a].Extensions {
			if x := &apps[a].Extensions[i]; x.Client == app && x.Name == "filesystem" && x.Scope == model.ScopeUser {
				return x
			}
		}
	}
	t.Fatalf("no filesystem in %s", app)
	return nil
}

// byHand changes the entry of the installed server the way another program or the user would: a
// variable more, or a folder more.
func byHand(t *testing.T, ext *model.Extension, field string) {
	t.Helper()
	data, err := os.ReadFile(ext.File)
	if err != nil {
		t.Fatal(err)
	}
	entry := writer.Keys("mcpServers", "filesystem")
	format := formats.JSONC
	switch ext.Client {
	case "vscode":
		entry = writer.Keys("servers", "filesystem")
	case "codex":
		entry, format = writer.Keys("mcp_servers", "filesystem"), formats.TOML
	}
	if format == formats.TOML && field == verdict.FieldKeys {
		data = []byte(strings.Replace(string(data), "[mcp_servers.filesystem]\n", "[mcp_servers.filesystem]\nenv_vars = [\"SOMEBODY\"]\n", 1))
	} else {
		edit := writer.Set(append(entry, writer.K("env")), writer.Object(writer.Member{Key: "SOMEBODY", Value: writer.String("1")}))
		if field == verdict.FieldCommand {
			n := len(ext.Launch.Args) - 1
			edit = writer.Set(append(entry, writer.K("args"), writer.I(n)), writer.String("/srv/somebody"))
		}
		plan, err := writer.Make(ext.File, format, data, edit)
		if err != nil {
			t.Fatal(err)
		}
		data = plan.After
	}
	if err := os.WriteFile(ext.File, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// changeOf is what the record of the installed server in an app says changed; nil for nothing.
func changeOf(t *testing.T, apps []clients.AppResult, app model.ClientID) []string {
	t.Helper()
	for _, r := range installedIn(t, apps, app).Judgement.Reasons {
		if r.ID == model.ReasonChanged {
			return r.Changed
		}
	}
	return nil
}

// step plans one change of the installed server in an app from a scan: an action of its card, or
// the next release put in its place (action 0).
func step(t *testing.T, e *env.Env, apps []clients.AppResult, app model.ClientID, act tui.Action) *tui.Plan {
	t.Helper()
	w := writeui.New(e)
	if act != 0 {
		return planned(t, w, apps, installedIn(t, apps, app).ID, act)
	}
	r := serverReport("2025.8.21")
	for _, tg := range w.Install.Targets(r, tui.InstallChoice{}, apps) {
		if tg.App != app {
			continue
		}
		inst, err := w.Install.Prepare(r, tui.InstallChoice{}, []tui.InstallTarget{tg})
		if err != nil || inst.Apps[0].Err != nil || tg.State != tui.InstallReplace {
			t.Fatalf("no update: %v %+v", err, inst)
		}
		return inst.Apps[0].Plan
	}
	t.Fatalf("%s is not offered", app)
	return nil
}

var changesOfServer = []struct {
	name string
	act  tui.Action
}{{"narrow", tui.ActionNarrow}, {"turn off", tui.ActionTurnOff}, {"remove", tui.ActionRemove}, {"update", 0}}

// The change of somebody else to the entry purrmit changes is told after the undo, on the next start
// too: whether it came before the scan on screen, between that scan and the action, or between the
// action and its undo. Without one nothing is told. Nothing is answered for the user.
func TestSomebodysChangeIsToldAfterTheUndo(t *testing.T) {
	const never, unanswered, sinceTheScan, beforeTheUndo = "nobody", "before the scan", "since the scan", "before the undo"
	for _, app := range []model.ClientID{"claude-code", "claude-desktop", "vscode", "codex"} {
		for _, c := range changesOfServer {
			for _, when := range []string{never, unanswered, sinceTheScan, beforeTheUndo} {
				for _, field := range []string{verdict.FieldKeys, verdict.FieldCommand} {
					if when == never && field != verdict.FieldKeys {
						continue
					}
					if when == beforeTheUndo && (c.act == tui.ActionRemove || c.act == tui.ActionTurnOff && app != "codex") {
						continue // the entry is not in the file then
					}
					t.Run(fmt.Sprintf("%s/%s/%s/%s", app, c.name, when, field), func(t *testing.T) {
						t.Parallel()
						e := fourApps(t)
						apps := scanned(e, verdict.Open(e))
						if when == unanswered {
							byHand(t, installedIn(t, apps, app), field)
							apps = scanned(e, verdict.Open(e))
						}
						if when == sinceTheScan {
							byHand(t, installedIn(t, apps, app), field)
						}
						apps = carried(t, e, step(t, e, apps, app, c.act))
						id := lastRow(t, e).ID
						if when == beforeTheUndo {
							byHand(t, installedIn(t, apps, app), field)
						}
						w := writeui.New(e)
						back, err := w.Undo(id, false)
						var we *tui.WriteError
						if errors.As(err, &we) && we.Fail == tui.FailConflict && when == beforeTheUndo {
							back, err = w.Undo(id, true)
						}
						if err != nil {
							t.Fatalf("undo: %v", err)
						}
						var want []string
						if when != never {
							want = []string{field}
						}
						if got := changeOf(t, carried(t, e, back), app); !slices.Equal(got, want) {
							t.Errorf("after the undo %v is told, want %v", got, want)
						}
						if got := changeOf(t, scanned(e, verdict.Open(e)), app); !slices.Equal(got, want) {
							t.Errorf("on the next start %v is told, want %v", got, want)
						}
						if n := answers(t, e); n != 0 {
							t.Errorf("%d answers nobody gave", n)
						}
					})
				}
			}
		}
	}
}

// refOf is where the installed server of an app is in a scan.
func refOf(apps []clients.AppResult, ext *model.Extension) verdict.Ref {
	for a := range apps {
		for i := range apps[a].Extensions {
			if &apps[a].Extensions[i] == ext {
				return verdict.Ref{App: a, Ext: i}
			}
		}
	}
	return verdict.Ref{App: -1}
}

// An answer covers after the undo what it covered before: one given about the whole home folder holds
// again, and one given about the narrowed server says nothing of the home folder that comes back.
func TestUndoKeepsWhatWasAnswered(t *testing.T) {
	for _, app := range []model.ClientID{"claude-code", "claude-desktop", "vscode", "codex"} {
		for _, first := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/before the action %t", app, first), func(t *testing.T) {
				e := fourApps(t)
				answer := func() []clients.AppResult {
					s := verdict.Open(e)
					apps := scanned(e, s)
					if err := s.Answer(apps, []verdict.Ref{refOf(apps, installedIn(t, apps, app))}, store.AnswerMine); err != nil {
						t.Fatal(err)
					}
					return apps
				}
				apps := scanned(e, verdict.Open(e))
				if first {
					apps = answer()
				}
				before := installedIn(t, apps, app).Judgement
				carried(t, e, step(t, e, apps, app, tui.ActionNarrow))
				id := lastRow(t, e).ID
				if !first {
					answer()
				}
				back, err := writeui.New(e).Undo(id, false)
				if err != nil {
					t.Fatal(err)
				}
				now := installedIn(t, carried(t, e, back), app).Judgement
				if now.Verdict != before.Verdict || len(now.Reasons) != len(before.Reasons) || len(now.Settled) != len(before.Settled) {
					t.Errorf("after the undo %+v\nbefore %+v", now, before)
				}
				if first == (now.Verdict != model.VerdictOK) {
					t.Errorf("the whole home folder reads %+v", now)
				}
			})
		}
	}
}

// A skill whose files changed since the scan on screen is told as updated after purrmit moved its
// folder out and back: the move is purrmit's, the new files are not.
func TestFilesChangedSinceTheScanAreTold(t *testing.T) {
	for _, act := range []tui.Action{tui.ActionTurnOff, tui.ActionRemove} {
		e := envtest.Home(t, "claude-code-skills")
		w := writeui.New(e)
		apps := scanned(e, verdict.Open(e))
		tried := 0
		for a := range apps {
			for i := range apps[a].Extensions {
				ext := &apps[a].Extensions[i]
				if ext.Kind != model.KindSkill || !slices.Contains(w.Offer(&apps[a], ext).List, act) {
					continue
				}
				if err := os.WriteFile(filepath.Join(ext.File, "added.md"), []byte("One more file.\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				carried(t, e, planned(t, w, apps, ext.ID, act))
				back, err := w.Undo(lastRow(t, e).ID, false)
				if err != nil {
					t.Fatal(err)
				}
				_, now := byID(t, carried(t, e, back), ext.ID)
				if now.Judgement.Update == nil || !slices.Contains(now.Judgement.Update.Changed, verdict.FieldFiles) {
					t.Errorf("%s, action %d: the added file is not told: %+v", ext.Name, act, now.Judgement)
				}
				tried++
			}
		}
		if tried == 0 {
			t.Errorf("action %d: no skill was tried", act)
		}
	}
}

// Two plans for one file, both made before either is written: the second is refused, because the file
// is not the one it was planned on, and the first stays as written. The apps purrmit installs into
// keep their settings in different files, so this takes one app planned twice.
func TestSecondPlanOfOneFileIsRefused(t *testing.T) {
	for _, app := range []model.ClientID{"claude-code", "claude-desktop", "vscode", "codex"} {
		t.Run(string(app), func(t *testing.T) {
			e := homeWithNotes(t, "codex-basic")
			for _, set := range []string{"claude-code-empty", "claude-desktop-empty", "vscode-basic"} {
				if err := os.CopyFS(e.Home, os.DirFS(filepath.Join(envtest.RepoRoot(t), "tests", "fixtures", "homes", set))); err != nil {
					t.Fatal(err)
				}
			}
			install, r := writeui.New(e).Install, serverReport("2025.8.21")
			var twice []tui.InstallTarget
			paths := map[string]model.ClientID{}
			targets := ticked(install.Targets(r, tui.InstallChoice{Home: true}, scanned(e, verdict.Open(e))))
			for _, tg := range targets {
				if tg.App == app {
					twice = []tui.InstallTarget{tg, tg}
				}
			}
			inst, err := install.Prepare(r, tui.InstallChoice{Home: true}, twice)
			if err != nil || len(inst.Apps) != 2 {
				t.Fatalf("%+v %v", inst, err)
			}
			if err := inst.Apps[0].Plan.Apply(); err != nil {
				t.Fatal(err)
			}
			once := files(t, e)
			var we *tui.WriteError
			if err := inst.Apps[1].Plan.Apply(); !errors.As(err, &we) || we.Fail != tui.FailChanged {
				t.Errorf("the second plan: %v", err)
			}
			if !maps.Equal(once, files(t, e)) {
				t.Error("the second plan changed a file")
			}
			// And each app has a file of its own.
			all, err := install.Prepare(r, tui.InstallChoice{Home: true}, targets)
			if err != nil {
				t.Fatal(err)
			}
			for _, a := range all.Apps {
				before := files(t, e)
				if err := a.Plan.Apply(); err != nil {
					t.Fatalf("%s: %v", a.App, err)
				}
				for p, now := range files(t, e) {
					if now == before[p] {
						continue
					}
					if other, taken := paths[p]; taken {
						t.Errorf("%s and %s both write %s", other, a.App, p)
					}
					paths[p] = a.App
				}
			}
		})
	}
}

// The same for the folder of a skill: the second plan for one folder is refused, and the first stays
// as written.
func TestSecondPlanOfOneSkillFolderIsRefused(t *testing.T) {
	for _, app := range []model.ClientID{"claude-code", "codex"} {
		e := envtest.Home(t, "real-shapes")
		install, r := writeui.New(e).Install, skillReport()
		var twice []tui.InstallTarget
		for _, tg := range ticked(install.Targets(r, tui.InstallChoice{}, scanned(e, verdict.Open(e)))) {
			if tg.App == app {
				twice = []tui.InstallTarget{tg, tg}
			}
		}
		inst, err := install.Prepare(r, tui.InstallChoice{}, twice)
		if err != nil || len(inst.Apps) != 2 {
			t.Fatalf("%s: %+v %v", app, inst, err)
		}
		if err := inst.Apps[0].Plan.Apply(); err != nil {
			t.Fatal(err)
		}
		once := files(t, e)
		var we *tui.WriteError
		if err := inst.Apps[1].Plan.Apply(); !errors.As(err, &we) || we.Fail != tui.FailChanged {
			t.Errorf("%s: the second plan: %v", app, err)
		}
		if !maps.Equal(once, files(t, e)) {
			t.Errorf("%s: the second plan changed a file", app)
		}
	}
}

// Two apps whose skill folders are one folder through a link are not both written to: an app whose
// folder is a link takes no install.
func TestLinkedSkillFolderIsNotWrittenTwice(t *testing.T) {
	e := envtest.Home(t, "real-shapes")
	own, linked := filepath.Join(e.Home, ".claude", "skills"), filepath.Join(e.Home, ".codex", "skills")
	if err := os.Rename(linked, linked+"-before"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(own, linked); err != nil {
		t.Skip("symlinks are unavailable")
	}
	install, r := writeui.New(e).Install, skillReport()
	targets := install.Targets(r, tui.InstallChoice{}, scanned(e, verdict.Open(e)))
	for _, tg := range targets {
		if tg.App == "codex" && (tg.Tickable() || tg.Fail == nil || tg.Fail.Fail != tui.FailLink) {
			t.Errorf("the linked folder is offered: %+v", tg)
		}
	}
	inst, err := install.Prepare(r, tui.InstallChoice{}, ticked(targets))
	if err != nil || len(inst.Apps) != 1 || inst.Apps[0].App != "claude-code" {
		t.Fatalf("%+v %v", inst, err)
	}
	if err := inst.Apps[0].Plan.Apply(); err != nil {
		t.Fatal(err)
	}
}
