package tui_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/verdict"
	"github.com/gitua-dev/purrmit/internal/writeui"
)

// The install screens on the real seam (internal/writeui over internal/actions) in a jailed fixture
// home: the files of the apps get the entry, the scan after it lists the server as purrmit's own
// (not new), purrmit's state holds no key, and «Скасувати встановлення» gives every file back.

const realKey = "sk-test-install-real-0a1b2c3d"

const fsPkg = "@modelcontextprotocol/server-filesystem"

// fsReport is a finished check of the reference's filesystem server, shaped like the report of
// writeui's own tests: a fresh release, a key and a required plain variable.
func fsReport() *check.Report {
	const version = "2025.8.21"
	r := &check.Report{
		Address: "npmjs.com/package/" + fsPkg,
		Ext: model.Extension{Kind: model.KindLocalServer, Name: "server-filesystem", Findings: []model.Finding{{
			ID: checks.FreshRelease, Outcome: model.OutcomeWorthALook, Params: map[string]string{checks.ParamHours: "5", checks.ParamPrevious: "2025.7.1"},
		}}},
		Package: &check.Package{Registry: "npm", Name: fsPkg, Version: version, LooksLikeServer: true},
		Command: &model.Launch{Command: "npx", Args: []string{"-y", fsPkg + "@" + version}},
		Keys: []check.Key{
			{Name: "NOTES_TOKEN", Secret: true, Required: true},
			{Name: "NOTES_MODE", Required: true},
		},
		Lists: check.ListsOff,
	}
	r.Ext.Judgement = verdict.Check(&r.Ext)
	return r
}

// homeFiles are the files under the home but purrmit's own state, by path.
func homeFiles(t *testing.T, e *env.Env) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(e.Home, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && p == e.StateDir() {
			return filepath.SkipDir
		}
		if d.Type().IsRegular() {
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			out[p] = string(data)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// stateWith is a file of purrmit's state that holds text; "" when none does.
func stateWith(t *testing.T, e *env.Env, text string) string {
	t.Helper()
	found := ""
	_ = filepath.WalkDir(e.StateDir(), func(p string, d os.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if data, _ := os.ReadFile(p); strings.Contains(string(data), text) {
				found = p
			}
		}
		return nil
	})
	return found
}

func TestInstallThroughTheRealSeam(t *testing.T) {
	e := envtest.Home(t, "real-shapes")
	if err := os.MkdirAll(filepath.Join(e.Home, "Notes"), 0o700); err != nil {
		t.Fatal(err)
	}
	in := secondLaunch(inputFor(e))
	in.Write = writeui.New(e)
	in.Check = func(context.Context, string, bool, func(check.Step)) (*check.Report, error) { return fsReport(), nil }
	m := start(t, in, 120, 36)
	before := homeFiles(t, e)

	checkLink(m, "https://www.npmjs.com/package/"+fsPkg)
	wantIn(t, m, "крок 1 з 2", "› Дозволити тільки одну папку", "Дозволити всю домашню папку", "Поставити попередню, 2025.7.1", "Не ставити")
	act(m, "enter", "~/Notez", "enter")
	wantIn(t, m, "Папки ~/Notez не існує.")
	act(m, "ctrl+u", "~/Notes", "enter")
	wantScreen(t, m, "install:where")
	wantIn(t, m, "filesystem · налаштовано на папку ~/Notes · версія 2025.8.21", "[ ] Claude Code", "[ ] Claude Desktop", "[ ] Codex",
		"Antigravity сюди purrmit ще не ставить")
	// Claude Code (row 1) and Codex (row 3), then «Поставити».
	act(m, "space", "down", "down", "space", "down", "enter")
	wantScreen(t, m, "install:keys")
	wantIn(t, m, "Без ключа NOTES_TOKEN він не працюватиме.", "Без NOTES_MODE він не працюватиме.")
	wantSaid(t, m, "Claude Code і Codex зберігають ключі відкритим текстом у своїх файлах, іншого способу в них немає.")
	act(m, realKey, "down", "fast", "down", "enter")
	wantScreen(t, m, "install:done")
	wantSaid(t, m, "Готово.", "filesystem стоїть у Claude Code і Codex.",
		"У налаштуваннях вказано одну папку: ~/Notes. Дотримується цього сам сервер, purrmit його не обмежує. Версія 2025.8.21, сама не оновиться.")
	if strings.Contains(m.Frame(), realKey) {
		t.Fatal("the key is in the frame")
	}

	claude := filepath.Join(e.Home, ".claude.json")
	codex := filepath.Join(e.Home, ".codex", "config.toml")
	for _, f := range []string{claude, codex} {
		data := read(t, f)
		for _, want := range []string{"filesystem", fsPkg + "@2025.8.21", filepath.Join(e.Home, "Notes"), realKey, "fast"} {
			if !strings.Contains(data, want) {
				t.Errorf("%s lacks %q", f, want)
			}
		}
	}
	if p := stateWith(t, e, realKey); p != "" {
		t.Fatalf("the key is in purrmit's %s", p)
	}
	// Home lists the server, and it is purrmit's own install: not new, not "checked before".
	for _, name := range []string{"Claude Code/filesystem", "Codex/filesystem"} {
		j, ok := m.Judgement(name)
		if !ok {
			t.Fatalf("%s is not listed after the install", name)
		}
		for _, r := range j.Reasons {
			if r.ID == model.ReasonNew || r.ID == model.ReasonChanged {
				t.Errorf("%s reads %s", name, r.ID)
			}
		}
		if !j.Checked.IsZero() {
			t.Errorf("%s reads «Перевірено перед встановленням»", name)
		}
	}

	choose(t, m, "Скасувати встановлення")
	act(m, "enter")
	wantIn(t, m, "Скасовано. Нічого не лишилось.")
	after := homeFiles(t, e)
	for p, was := range before {
		if after[p] != was {
			t.Errorf("%s differs after «Скасувати встановлення»", p)
		}
	}
	for p := range after {
		if _, ok := before[p]; !ok {
			t.Errorf("%s was left by the install", p)
		}
	}
	act(m, "enter")
	wantScreen(t, m, "home")
	if places := m.Holds(realKey); len(places) > 0 {
		t.Errorf("the key stays in the model: %v", places)
	}
}
