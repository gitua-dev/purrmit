package tui_test

import (
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/tui"
)

// The writes of one install into several apps, on the real writer: they go one after another and the
// computer is scanned once after the last.

// spoiled makes the write into an app do what instead.
func spoiled(in tui.Input, app model.ClientID, what func() error) tui.Input {
	w, inst := *in.Write, *in.Write.Install
	prepare := inst.Prepare
	inst.Prepare = func(r *check.Report, c tui.InstallChoice, ticked []tui.InstallTarget) (*tui.Install, error) {
		out, err := prepare(r, c, ticked)
		if err == nil {
			for i := range out.Apps {
				if app == "" || out.Apps[i].App == app {
					out.Apps[i].Plan.Apply = what
				}
			}
		}
		return out, err
	}
	w.Install = &inst
	in.Write = &w
	return in
}

// One app that fails, or whose write panics, leaves the others written and told as purrmit's own. What
// somebody else put into its file meanwhile is not taken for purrmit's: it reads as new.
func TestOneFailedWriteLeavesTheOthers(t *testing.T) {
	ids := []model.ClientID{"claude-code", "claude-desktop", "vscode", "codex"}
	for i, failed := range serverApps {
		for _, how := range []string{"fails", "panics"} {
			t.Run(failed+" "+how, func(t *testing.T) {
				version := "2025.8.21"
				input, e := fourAppsInput(t, &version)
				written := map[string]string{}
				{
					// What the entry looks like in each file, to be put there by hand.
					other, oe := fourAppsInput(t, &version)
					installInto(t, start(t, other(), 120, 36), serverApps...)
					for p, data := range homeFiles(t, oe) {
						written[strings.TrimPrefix(p, oe.Home)] = strings.ReplaceAll(data, oe.Home, e.Home)
					}
				}
				path := map[string]string{"Claude Code": "/.claude.json", "Claude Desktop": "/.config/Claude/claude_desktop_config.json",
					"VS Code": "/.config/Code/User/mcp.json", "Codex": "/.codex/config.toml"}[failed]
				in := spoiled(input(), ids[i], func() error {
					if err := os.WriteFile(e.Home+path, []byte(written[path]), 0o600); err != nil {
						t.Error(err)
					}
					if how == "panics" {
						panic("a writer that breaks")
					}
					return &tui.WriteError{Fail: tui.FailHeld, Path: "~" + path}
				})
				m := start(t, in, 120, 36)
				installInto(t, m, serverApps...)
				wantIn(t, m, "У "+failed+" не вдалося")
				next := start(t, input(), 120, 36)
				for _, app := range serverApps {
					for when, m := range map[string]*tui.Model{"after the install": m, "on the next start": next} {
						says := judged(t, m, app+"/filesystem")
						if isNew := strings.Contains(says, model.ReasonNew); isNew != (app == failed) || strings.Contains(says, model.ReasonChanged) {
							t.Errorf("%s, %s: %s", app, when, says)
						}
					}
				}
			})
		}
	}
}

// An install that wrote nothing anywhere is not followed by a scan.
func TestNothingWrittenIsNotScannedFor(t *testing.T) {
	version := "2025.8.21"
	input, _ := fourAppsInput(t, &version)
	in, scans := spoiled(input(), "", func() error { return &tui.WriteError{Fail: tui.FailHeld} }), 0
	load := in.Load
	in.Load = func(p func(clients.AppResult)) inventory.Inventory { scans++; return load(p) }
	m := start(t, in, 120, 36)
	checkLink(m, "https://www.npmjs.com/package/"+fsPkg)
	act(m, "down", "enter", "space", "down", "space", "down", "down", "down")
	scans = 0
	act(m, "enter")
	wantIn(t, m, "Поставити не вийшло.", "У Claude Code не вдалося", "У Claude Desktop не вдалося")
	if scans != 1 {
		t.Errorf("%d scans, want the one before the writes", scans)
	}
}

// While an install keeps the user waiting, the screen says what it is doing: the scan before step 2
// (from step 1 and from the folder field), the scan before the writes, the writes, the scan after them.
func TestInstallSaysWhatItWaitsFor(t *testing.T) {
	texts := map[string][3]string{
		"uk": {"Повторне читання налаштувань застосунків…", "Запис у Claude Code і Codex…", "Записано. Перевірка результату…"},
		"en": {"Reading the apps' settings again…", "Writing to Claude Code and Codex…", "Written. Checking the result…"},
	}
	for lang, want := range texts {
		for _, folder := range []bool{false, true} {
			t.Run(lang+map[bool]string{false: "/home", true: "/folder"}[folder], func(t *testing.T) {
				version := "2025.8.21"
				input, _ := fourAppsInput(t, &version)
				in := input()
				in.Language = lang
				m := start(t, in, 120, 36)
				none := func(when string) {
					t.Helper()
					for _, text := range want {
						if strings.Contains(plain(m), text) {
							t.Errorf("%s the screen says %q", when, text)
						}
					}
				}
				// waits runs one step and says what the screen says until it is through.
				waits := func(cmd tea.Cmd, text string) tea.Cmd {
					t.Helper()
					if cmd == nil {
						t.Fatalf("nothing runs where %q is due:\n%s", text, plain(m))
					}
					wantIn(t, m, text)
					return m.Send(cmd())
				}
				checkLink(m, "https://www.npmjs.com/package/"+fsPkg)
				if folder {
					act(m, "enter", "~/Notes")
				} else {
					act(m, "down")
				}
				none("before step 2")
				waits(m.Send(key("enter")), want[0])
				wantScreen(t, m, "install:where")
				act(m, "space", "down", "down", "down", "space", "down")
				none("in step 2")
				cmd := waits(m.Send(key("enter")), want[0])
				cmd = waits(cmd, want[1])
				waits(cmd, want[2])
				wantScreen(t, m, "install:done")
				none("when it is done")
			})
		}
	}
}
