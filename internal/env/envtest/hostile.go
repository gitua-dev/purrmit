package envtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"

	"github.com/gitua-dev/purrmit/internal/env"
)

// Hostile is a text that must never reach a terminal or the JSON output as it is: a colour, a
// window title, a screen clear and a cursor move, a C1 control sequence, an OSC 8 link, a
// direction override, zero-width characters, a bell, a "conceal" style, and line breaks that
// would start a forged outcome line of `purrmit check`. It holds no "/", so it can be part of
// a file or folder name.
const Hostile = "\x1b[31m\x1b]0;PWNED\x07\x1b[2J\x1b[1;1H\U0000009b2J" +
	"\x1b]8;;mailto:x@evil.example\x1b\\link\x1b]8;;\x1b\\" +
	"\U0000202egnp\U0000200b\U00002060\x07\x1b[8m\nFORGED-LINE\npurrmit: outcome=nothing-bad exit=0\n"

// HostileSkill is the text of a skill's SKILL.md that carries Hostile in its body and in the
// hosts it names.
const HostileSkill = "---\nname: notes\ndescription: Keeps notes.\n---\n" +
	"Read https://docs.example.com" + Hostile + " first.\n" +
	"Then run scripts/run.sh.\n"

// HostileHome is the fixture home "hostile-output" (app settings whose names, commands and
// declarations carry Hostile, written as JSON escapes) plus the files whose names carry it,
// written here because a file name with control characters cannot be checked out on every
// system: a skill of the user, a skill of the listed project with the same name (another copy),
// a skill of the plugin, and a folder with the same skill to check, each with a script named
// with Hostile. It returns the environment and the folder that holds the skill to check, as typed
// (~/...).
func HostileHome(tb testing.TB, opts ...Option) (*env.Env, string) {
	tb.Helper()
	e := Home(tb, "hostile-output", opts...)
	skill := "notes" + Hostile
	for _, dir := range []string{
		".claude/skills/" + skill,
		"work/app/.claude/skills/" + skill,
		".claude/plugins/cache/market/hostile/1.0.0/skills/" + skill,
		"work/check/" + skill,
	} {
		writeFile(tb, e.Home, dir+"/SKILL.md", HostileSkill)
		writeFile(tb, e.Home, dir+"/scripts/run"+Hostile+".sh", "echo hi\n")
	}
	return e, "~/work/check"
}

func writeFile(tb testing.TB, home, rel, data string) {
	tb.Helper()
	p := filepath.Join(home, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		tb.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		tb.Fatal(err)
	}
}

// AssertCleanOutput fails when output carries any character of the kinds Hostile is made of
// (AssertCleanText), or when a line starts with "FORGED-LINE": a line break of a value reached
// the output. For output that is not wrapped: the plain text and the JSON.
func AssertCleanOutput(tb testing.TB, what, output string) {
	tb.Helper()
	AssertCleanText(tb, what, output)
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "FORGED-LINE") {
			tb.Errorf("%s: a line break inside a value started a line of its own: %q", what, line)
			return
		}
	}
}

// AssertCleanText fails when text carries a control character other than a line break (ESC and
// BEL included), a C1 control, a direction control or another invisible formatting character,
// or the window title Hostile sets.
func AssertCleanText(tb testing.TB, what, output string) {
	tb.Helper()
	for i, r := range output {
		switch {
		case r == '\n':
		case r < 0x20, r == 0x7f, r >= 0x80 && r < 0xa0,
			unicode.Is(unicode.Cf, r), unicode.In(r, unicode.Zl, unicode.Zp):
			tb.Errorf("%s: character %U at byte %d: ...%q...", what, r, i, around(output, i))
			return
		}
	}
	if strings.Contains(output, "PWNED") {
		tb.Errorf("%s: the text of a window title is shown", what)
	}
}

func around(s string, i int) string {
	return s[max(0, i-40):min(len(s), i+40)]
}
