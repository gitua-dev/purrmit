package tui_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/tui"
	"github.com/gitua-dev/purrmit/internal/writeui"
)

// serverApps are the apps purrmit installs a server into, in the order of the rows of step 2.
var serverApps = []string{"Claude Code", "Claude Desktop", "VS Code", "Codex"}

// fourAppsInput is a later launch over a home with all of serverApps and the real writer; the check
// of any link reads the filesystem server at the release *version.
func fourAppsInput(t *testing.T, version *string) (func() tui.Input, *env.Env) {
	t.Helper()
	e := envtest.Home(t, "codex-basic")
	for _, set := range []string{"claude-code-empty", "claude-desktop-empty", "vscode-basic"} {
		if err := os.CopyFS(e.Home, os.DirFS(filepath.Join(envtest.RepoRoot(t), "tests", "fixtures", "homes", set))); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(e.Home, "Notes"), 0o700); err != nil {
		t.Fatal(err)
	}
	return func() tui.Input {
		in := secondLaunch(inputFor(e))
		in.Write = writeui.New(e)
		in.Check = func(context.Context, string, bool, func(check.Step)) (*check.Report, error) {
			r := fsReport()
			r.Keys, r.Package.Version = nil, *version
			r.Command.Args = []string{"-y", fsPkg + "@" + *version}
			return r, nil
		}
		return in
	}, e
}

// installInto checks the link, gives the server the whole home folder and installs it into the
// apps named, out of those step 2 offers.
func installInto(t *testing.T, m *tui.Model, apps ...string) {
	t.Helper()
	checkLink(m, "https://www.npmjs.com/package/"+fsPkg)
	act(m, "down", "enter")
	wantScreen(t, m, "install:where")
	for _, app := range serverApps {
		for _, want := range apps {
			if app == want {
				act(m, "space")
			}
		}
		act(m, "down")
	}
	act(m, "enter")
	wantScreen(t, m, "install:done")
	wantIn(t, m, "Готово.")
}

// judged is what the card of a thing is judged by: its verdict and every reason, with what changed.
func judged(t *testing.T, m *tui.Model, name string) string {
	t.Helper()
	j, ok := m.Judgement(name)
	if !ok {
		return "not listed"
	}
	out := fmt.Sprintf("verdict %d, off %t, answered %v", j.Verdict, j.Off, j.Answered)
	for _, r := range j.Reasons {
		out += fmt.Sprintf("; %s %v", r.ID, r.Changed)
	}
	return out
}

// An action on a server in each app and «Повернути» in the history: the thing then says what it said
// before the action, in the same window and on the next start.
func TestPutBackSaysNothingChanged(t *testing.T) {
	card := func(label string, keys ...string) func(*testing.T, *tui.Model, string) {
		return func(t *testing.T, m *tui.Model, app string) {
			if err := m.Open(tui.ScreenCard, app+"/filesystem"); err != nil {
				t.Fatal(err)
			}
			choose(t, m, label)
			act(m, keys...)
		}
	}
	version := ""
	for _, app := range serverApps {
		off := card("Вимкнути", "enter", "enter")
		if app == "Codex" {
			off = card("Вимкнути", "enter") // Codex has a switch: nothing is asked.
		}
		for _, c := range []struct {
			name string
			do   func(*testing.T, *tui.Model, string)
		}{
			{"narrow", card("Звузити до папки", "enter", "~/Notes", "enter")},
			{"turn off", off},
			{"remove", card("Прибрати", "enter", "up", "enter")},
			{"update", func(t *testing.T, m *tui.Model, app string) {
				version = "2025.8.21"
				installInto(t, m, app)
			}},
		} {
			t.Run(app+"/"+c.name, func(t *testing.T) {
				version = "2025.7.1"
				input, e := fourAppsInput(t, &version)
				installInto(t, start(t, input(), 120, 36), serverApps...)
				config := homeFiles(t, e)

				m := start(t, input(), 120, 36)
				before := judged(t, m, app+"/filesystem")
				if strings.Contains(before, model.ReasonChanged) || strings.Contains(before, model.ReasonNew) {
					t.Fatalf("after the install: %s", before)
				}
				c.do(t, m, app)
				changed := false
				for p, now := range homeFiles(t, e) {
					changed = changed || config[p] != now
				}
				if !changed {
					t.Fatalf("the action wrote nothing:\n%s", plain(m))
				}
				if now := judged(t, m, app+"/filesystem"); strings.Contains(now, model.ReasonChanged) {
					t.Errorf("after the action: %s", now)
				}
				if err := m.Open(tui.ScreenHistory, ""); err != nil {
					t.Fatal(err)
				}
				act(m, "enter")
				wantIn(t, m, "Повернуто.")
				if now := judged(t, m, app+"/filesystem"); now != before {
					t.Errorf("after the undo: %s\nbefore the action: %s", now, before)
				}
				if next := judged(t, start(t, input(), 120, 36), app+"/filesystem"); next != before {
					t.Errorf("on the next start: %s\nbefore the action: %s", next, before)
				}
			})
		}
	}
}

// Taking an install back in every app leaves the rest of the list as it was.
func TestTakingAnInstallBackSaysNothingChanged(t *testing.T) {
	version := "2025.8.21"
	input, _ := fourAppsInput(t, &version)
	m := start(t, input(), 120, 36)
	all := func(m *tui.Model) string {
		var out []string
		for _, app := range serverApps {
			for _, name := range strings.Split(m.Names(app), "\n") {
				out = append(out, app+"/"+name+": "+judged(t, m, app+"/"+name))
			}
		}
		return strings.Join(out, "\n")
	}
	before := all(m)
	installInto(t, m, serverApps...)
	choose(t, m, "Скасувати встановлення")
	act(m, "enter")
	wantIn(t, m, "Скасовано. Нічого не лишилось.")
	if now := all(m); now != before {
		t.Errorf("after the undo:\n%s\nbefore the install:\n%s", now, before)
	}
	if next := all(start(t, input(), 120, 36)); next != before {
		t.Errorf("on the next start:\n%s\nbefore the install:\n%s", next, before)
	}
}

// How many times an install reads the whole computer: a scan of a few hundred things takes seconds,
// and it is nearly all the time an install takes. One when step 2 opens, one before the first write
// (the rows are read again) and one after the last write, into however many apps.
func TestScansOfAnInstall(t *testing.T) {
	for n := 1; n <= len(serverApps); n++ {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			version := "2025.8.21"
			input, _ := fourAppsInput(t, &version)
			in, scans := input(), 0
			load := in.Load
			in.Load = func(p func(clients.AppResult)) inventory.Inventory { scans++; return load(p) }
			m := start(t, in, 120, 36)
			scans = 0
			installInto(t, m, serverApps[:n]...)
			if want := 3; scans != want {
				t.Errorf("an install into %d apps scanned %d times, want %d", n, scans, want)
			}
		})
	}
}
