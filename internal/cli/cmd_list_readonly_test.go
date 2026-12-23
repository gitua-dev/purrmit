package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
)

// A home with all five apps purrmit only shows: each is listed under its name with the line of
// the line for them, in both languages.
func TestListReadonlyApps(t *testing.T) {
	e := envtest.Home(t, "readonly-apps", envtest.InProject("proj"))
	for _, tt := range []struct {
		lang string
		note func(app string) string
	}{
		{"uk", func(app string) string {
			return "purrmit поки лише показує налаштування " + app + "."
		}},
		{"en", func(app string) string {
			return "purrmit only shows the settings of " + app + " for now."
		}},
	} {
		code, out, errOut := run(t, e, "list", "--lang", tt.lang)
		if code != ExitOK || errOut != "" {
			t.Fatalf("list: code %d, stderr %q", code, errOut)
		}
		for _, app := range []string{"Antigravity", "Gemini CLI", "OpenCode", "Cursor", "Devin Desktop"} {
			header := "\n" + app + " · "
			i := strings.Index(out, header)
			if i < 0 {
				t.Errorf("%s: %q is not listed:\n%s", tt.lang, app, out)
				continue
			}
			section := out[i+1:]
			if j := strings.Index(section, "\n\n"); j >= 0 {
				section = section[:j]
			}
			if !strings.Contains(section, "\n  "+tt.note(app)+"\n") {
				t.Errorf("%s: %s lacks its read-only line:\n%s", tt.lang, app, section)
			}
		}
		if strings.Contains(out, tt.note("Claude Code")) {
			t.Errorf("%s: Claude Code is writable", tt.lang)
		}
	}
	code, out, _ := run(t, e, "list", "--json")
	if code != ExitOK {
		t.Fatalf("json: code %d", code)
	}
	var doc struct {
		Apps []struct {
			ID       string `json:"id"`
			Writable bool   `json:"writable"`
			Problems []any  `json:"problems"`
		} `json:"apps"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, a := range doc.Apps {
		ids = append(ids, a.ID)
		if a.Writable {
			t.Errorf("%s: shown as writable", a.ID)
		}
	}
	if got, want := strings.Join(ids, ","), "antigravity,gemini-cli,opencode,cursor,devin-desktop"; got != want {
		t.Errorf("apps in the JSON list = %s, want %s", got, want)
	}
}

func TestListBrokenReadonlyApp(t *testing.T) {
	e := envtest.Home(t, "readonly-broken")
	_, out, _ := run(t, e, "list", "--lang", "en")
	for _, want := range []string{
		"Could not read the settings of Cursor: error on line 5.",
		"Could not read the settings of OpenCode: error on line 6.",
		"Could not read the settings of Devin Desktop: error on line 5.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	_, empty, _ := run(t, envtest.Home(t, "readonly-empty"), "list", "--lang", "en")
	for _, want := range []string{"Cursor has no extensions.", "Devin Desktop has no extensions.", "OpenCode has no extensions."} {
		if !strings.Contains(empty, want) {
			t.Errorf("missing %q in:\n%s", want, empty)
		}
	}
}

func TestListSystemNotes(t *testing.T) {
	const wslUK = "У WSL застосунки Windows видно через /mnt/c."
	const winUK = "Застосунки всередині WSL звідси не видно. Запусти purrmit і там."

	t.Run("inside WSL the line follows the header", func(t *testing.T) {
		e := envtest.Home(t, "readonly-apps", envtest.InProject("proj"))
		envtest.Sysroot(t, e, "wsl")
		_, out, _ := run(t, e, "list", "--lang", "uk")
		lines := strings.Split(out, "\n")
		if !strings.HasPrefix(lines[0], "purrmit · ") || lines[1] != wslUK || lines[2] != "" {
			t.Errorf("first lines: %q", lines[:3])
		}
		if strings.Contains(out, winUK) {
			t.Error("the Windows line is shown inside WSL")
		}
		_, en, _ := run(t, e, "list", "--lang", "en")
		if !strings.Contains(en, "\nIn WSL, Windows apps are visible through /mnt/c.\n") {
			t.Errorf("english:\n%s", en)
		}
	})
	t.Run("the Windows side is merged into the list", func(t *testing.T) {
		e := envtest.Home(t, "readonly-apps", envtest.InProject("proj"))
		_, before, _ := run(t, e, "list", "--lang", "en")
		envtest.Sysroot(t, e, "wsl")
		_, after, _ := run(t, e, "list", "--lang", "en")
		for _, c := range []struct{ app, was, now string }{
			{"Devin Desktop", "7 extensions", "9 extensions"},
			{"Cursor", "6 extensions", "7 extensions"},
		} {
			if !strings.Contains(before, "\n"+c.app+" · "+c.was+" · ") || !strings.Contains(after, "\n"+c.app+" · "+c.now+" · ") {
				t.Errorf("%s: want %s before and %s with the Windows side:\n%s\n---\n%s", c.app, c.was, c.now, before, after)
			}
		}
		if !strings.Contains(after, "win-secret-holder") {
			t.Errorf("a Windows-side server is not in the list:\n%s", after)
		}
	})
	t.Run("a normal Linux machine says nothing", func(t *testing.T) {
		e := envtest.Home(t, "readonly-apps", envtest.InProject("proj"))
		_, out, _ := run(t, e, "list", "--lang", "uk")
		if strings.Contains(out, wslUK) || strings.Contains(out, winUK) {
			t.Errorf("a note on a plain Linux machine:\n%s", out)
		}
	})
	t.Run("on Windows", func(t *testing.T) {
		e := envtest.Home(t, "readonly-windows", envtest.OS("windows"))
		_, out, _ := run(t, e, "list", "--lang", "uk")
		lines := strings.Split(out, "\n")
		if lines[1] != winUK {
			t.Errorf("first lines: %q", lines[:3])
		}
		if strings.Contains(out, wslUK) {
			t.Error("the WSL line is shown on Windows")
		}
		_, en, _ := run(t, e, "list", "--lang", "en")
		if !strings.Contains(en, "\nApps inside WSL are not visible from here. Run purrmit there too.\n") {
			t.Errorf("english:\n%s", en)
		}
	})
	t.Run("nothing found inside WSL", func(t *testing.T) {
		e := envtest.Home(t, "empty", envtest.Var("WSL_DISTRO_NAME", "Ubuntu"))
		_, out, _ := run(t, e, "list", "--lang", "uk")
		if !strings.HasPrefix(out, wslUK+"\nНа твоєму комп'ютері не знайдено AI-застосунків.\n") {
			t.Errorf("output:\n%s", out)
		}
	})
}

// A skill two installed apps load from one folder names the other app in both lists and counts
// once in the header (one thing, two records), and the
// JSON carries the same; an app that only could read the folder is not listed at all.
func TestListSharedSkillFolder(t *testing.T) {
	e := envtest.Home(t, "skills-basic")
	_, out, _ := run(t, e, "list", "--lang", "uk")
	if strings.Contains(out, "OpenCode") || !strings.Contains(out, "purrmit · 3 розширення · 1 застосунок") {
		t.Errorf("OpenCode is not installed here:\n%s", out)
	}
	// An empty folder of OpenCode is no trace of it; its settings file is.
	if err := os.MkdirAll(filepath.Join(e.Home, ".config", "opencode", "plugins"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, out, _ = run(t, e, "list", "--lang", "uk"); strings.Contains(out, "OpenCode") {
		t.Errorf("an empty folder made OpenCode installed:\n%s", out)
	}
	if err := os.WriteFile(filepath.Join(e.Home, ".config", "opencode", "opencode.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, out, _ = run(t, e, "list", "--lang", "uk")
	for _, piece := range []string{
		"purrmit · 3 розширення · 2 застосунки", "лише текст   також у: OpenCode", "лише текст   також у: Claude Code",
	} {
		if !strings.Contains(out, piece) {
			t.Errorf("no %q in\n%s", piece, out)
		}
	}
	_, raw, _ := run(t, e, "list", "--json")
	if !strings.Contains(raw, `"also_in": [`) || !strings.Contains(raw, `"opencode"`) {
		t.Errorf("the JSON does not name the other app:\n%s", raw)
	}
}

// The JSON list marks the extensions an app runs without asking, like the interface does.
func TestListJSONMarksAutoApproval(t *testing.T) {
	e := envtest.Home(t, "readonly-apps")
	_, raw, _ := run(t, e, "list", "--json")
	if n := strings.Count(raw, `"auto_approve": true`); n == 0 {
		t.Errorf("no auto-approved extension in the JSON of a home that has one")
	}
	if strings.Contains(raw, `"auto_approve": false`) {
		t.Error("the mark is written only when it is true")
	}
}
