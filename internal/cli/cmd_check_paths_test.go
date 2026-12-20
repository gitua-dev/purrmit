package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

// From the folder that holds it, a skill is checked by its bare name, by "./name",
// and with no "check" at all (`purrmit <link>`); a word that is neither stays an
// unknown command.
func TestCheckFromTheStartupFolder(t *testing.T) {
	e, _ := pkgWorld(t, kyiv("2026-12-06T10:00:00Z"), false)
	writeHome(t, e, map[string]string{"cfg/skills/summarize-changes/SKILL.md": "---\nname: summarize-changes\ndescription: Summarizes a diff.\n---\nx\n"})
	e.Cwd = filepath.Join(e.Home, "cfg", "skills")
	for _, args := range [][]string{
		{"check", "summarize-changes"},
		{"check", "./summarize-changes"},
		{"./summarize-changes"},
		{"summarize-changes"},
	} {
		code, out, errOut := run(t, e, append(args, "--lang", "en")...)
		if code != ExitOK || errOut != "" || !strings.Contains(out, "summarize-changes") {
			t.Errorf("%v: code %d, stderr %q\n%s", args, code, errOut, out)
		}
	}
	if code, _, errOut := run(t, e, "sumarize", "--lang", "en"); code != ExitError || !strings.Contains(errOut, "sumarize") {
		t.Errorf("a typo: code %d, stderr %q", code, errOut)
	}
}

// The plain list of several things in a folder prints each path clean: a folder name
// with a bidi control does not reach the terminal as it is.
func TestCheckSeveralPathsClean(t *testing.T) {
	const rlo = "\u202e"
	e, _ := pkgWorld(t, kyiv("2026-12-06T10:00:00Z"), false)
	writeHome(t, e, map[string]string{
		"work/two/notes/SKILL.md":           "---\nname: notes\n---\nx\n",
		"work/two/pdf" + rlo + "x/SKILL.md": "---\nname: pdf\n---\nx\n",
	})
	code, _, errOut := run(t, e, "check", "~/work/two", "--lang", "en")
	if code != ExitError || strings.Contains(errOut, rlo) || !strings.Contains(errOut, "~/work/two/notes") {
		t.Errorf("code %d, stderr %q", code, errOut)
	}
}
