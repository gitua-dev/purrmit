package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/store"
)

// No output of purrmit carries a control character, an escape sequence or a direction or
// invisible character that came from a name, a path, a command, a declaration or the text of a
// skill, and no line break of such a value starts a line of its own. The fixture names every
// kind of thing (servers, hooks, a plugin with a broken declaration, skills, their scripts and
// the hosts in their text) with envtest.Hostile, and every command of the plain output, the JSON
// included, is run in both languages. A new output path that skips the boundary fails here.
func TestNoControlCharacterInAnyOutput(t *testing.T) {
	e, folder := envtest.HostileHome(t, envtest.InProject("work/app"))
	s := store.Defaults()
	s.Lookups = store.LookupsNo
	if err := store.SaveSettings(e, s); err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{"uk", "en"} {
		for _, args := range [][]string{
			{"list"},
			{"list", "--json"},
			{"doctor"},
			{"check", folder},
			{"check", folder, "--json"},
			{"check", "~/.claude/skills"},
			{"check", "~/.claude/plugins/cache/market/hostile/1.0.0"},
			{"check", "~/.claude/plugins/cache/market/hostile/1.0.0", "--json"},
		} {
			what := strings.Join(args, " ") + " (" + lang + ")"
			code, out, errOut := run(t, e, append(args, "--lang", lang)...)
			if code == ExitError {
				// A command that failed showed none of the values it should have cleaned.
				t.Errorf("%s: exit %d, the output covers nothing:\n%s", what, code, errOut)
			}
			envtest.AssertCleanOutput(t, "stdout of "+what, out)
			envtest.AssertCleanOutput(t, "stderr of "+what, errOut)
			if strings.Contains(what, "--json") {
				var doc any
				if err := json.Unmarshal([]byte(out), &doc); err != nil {
					t.Errorf("%s: not JSON: %v", what, err)
				}
				if strings.Contains(out, `\u001b`) || strings.Contains(out, `\u0007`) || strings.Contains(out, `\n`) {
					t.Errorf("%s: an escaped control character is in the JSON", what)
				}
			}
			if args[0] == "check" && !strings.Contains(what, "--json") {
				lines := strings.Split(strings.TrimRight(out+errOut, "\n"), "\n")
				outcomes := 0
				for _, l := range lines {
					if strings.HasPrefix(l, "purrmit: outcome=") {
						outcomes++
					}
				}
				if outcomes != 1 || !strings.HasPrefix(lines[len(lines)-1], "purrmit: outcome=") {
					t.Errorf("%s: %d outcome lines, the last line %q", what, outcomes, lines[len(lines)-1])
				}
			}
		}
	}
	// The values are there, cleaned: the skill of the checked folder is named, and so is the
	// server whose name carries the sequences.
	_, out, _ := run(t, e, "list", "--lang", "en")
	if !strings.Contains(out, "notes") || !strings.Contains(out, "keys") {
		t.Errorf("the list lost the things it cleaned:\n%s", out)
	}
	_, out, _ = run(t, e, "check", folder, "--lang", "en")
	if !strings.Contains(out, "docs.example.com") {
		t.Errorf("the check lost the host it cleaned:\n%s", out)
	}
	// Only what is shown is cleaned: the records keep their IDs as they are, so what was seen
	// and answered about them is matched as before, and the JSON gives each ID cleaned.
	_, out, _ = run(t, e, "list", "--json")
	var doc listDoc
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	shown := map[string]bool{}
	for _, a := range doc.Apps {
		for _, x := range a.Extensions {
			shown[x.ID] = true
		}
	}
	// The oracle above is the formatter itself on both sides: the cleaned ID of the skill whose
	// folder name carries escape sequences, a bidirectional override and a line break is spelled
	// out here, so a formatter that stops cleaning, or cleans differently, is seen.
	literal := "claude-code|project|~/work/app/.claude/skills/notes FORGED-LINE purrmit: outcome=nothing-bad exit=0 " +
		"|noteslinkgnp FORGED-LINE purrmit: outcome=nothing-bad exit=0"
	if !shown[literal] {
		t.Errorf("the JSON does not give the cleaned ID %q", literal)
	}
	raw := 0
	for _, app := range inventory.Load(e).Apps {
		for _, x := range app.Extensions {
			if strings.ContainsRune(x.ID, 0x1b) {
				raw++
			}
			if !shown[env.ShowID(x.ID)] {
				t.Errorf("the JSON does not give the ID %q as %q", x.ID, env.ShowID(x.ID))
			}
		}
	}
	if raw == 0 {
		t.Error("no record keeps its ID as it is: the IDs were cleaned where they are made")
	}
}

// The plain output keeps the colours of its own marks in a terminal and nothing else: a colour,
// a title or a cursor move written into a name does not get through.
func TestColouredCheckKeepsOnlyItsOwnColours(t *testing.T) {
	e, folder := envtest.HostileHome(t)
	e.OutTerminal = true
	e.OutWidth = 100
	_, out, _ := run(t, e, "check", folder, "--lang", "en")
	if !strings.Contains(out, "\x1b[33m") {
		t.Fatalf("the mark of the verdict is not coloured:\n%q", out)
	}
	rest := out
	for _, own := range []string{"\x1b[31m", "\x1b[32m", "\x1b[33m", "\x1b[39m"} {
		rest = strings.ReplaceAll(rest, own, "")
	}
	envtest.AssertCleanOutput(t, "coloured check", rest)
	if strings.Count(out, "\x1b[") != 2*strings.Count(out, "\x1b[39m") {
		t.Errorf("a colour that is not purrmit's own reached the output:\n%q", out)
	}
}

// In a narrow terminal the lines of a check wrap inside the values it shows. A line that wraps
// never starts with text of a value: a folder name that carries a line break and an outcome line
// does not make a line that reads as the outcome or as a line of the check itself.
func TestWrappedCheckLineNeverStartsWithAValue(t *testing.T) {
	e, folder := envtest.HostileHome(t, envtest.InProject("work/app"))
	e.OutTerminal = true
	for _, width := range []int{20, 24, 30, 36, 40, 52, 60, 80} {
		e.OutWidth = width
		for _, lang := range []string{"uk", "en"} {
			_, out, _ := run(t, e, "check", folder, "--lang", lang)
			lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
			outcomes := 0
			for i, l := range lines {
				for _, forged := range []string{"FORGED-LINE", "outcome=", "exit=", "nothing-bad", "purrmit:"} {
					if strings.HasPrefix(l, forged) && (i != len(lines)-1 || !strings.HasPrefix(l, "purrmit: outcome=")) {
						t.Errorf("width %d (%s): line %d starts with %q: %q\n%s", width, lang, i, forged, l, out)
					}
				}
				if strings.HasPrefix(l, "purrmit: outcome=") {
					outcomes++
				}
			}
			if outcomes != 1 {
				t.Errorf("width %d (%s): %d lines read as the outcome\n%s", width, lang, outcomes, out)
			}
		}
	}
}

// A name that carries escape sequences, a bidirectional override and a line break is shown
// cleaned, and the check says that it had to be: the row of what is inside does not vouch for a
// thing whose name hides characters.
func TestCheckSaysANameNeededCleaning(t *testing.T) {
	e, folder := envtest.HostileHome(t, envtest.InProject("work/app"))
	for _, what := range []string{folder, "~/.claude/plugins/cache/market/hostile/1.0.0"} {
		_, out, _ := run(t, e, "check", what, "--lang", "en")
		if !strings.Contains(out, "The name holds hidden or control characters") || !strings.Contains(out, "<U+001B>") {
			t.Errorf("%s: the check does not say the name was cleaned:\n%s", what, out)
		}
	}
}
