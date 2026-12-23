package checks

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/model"
)

// A program a skill brings that was not read is worth a look; the same file in a server's
// package is not (a server is a program anyway). A hidden name is worth a look anywhere.
func TestUnreadFindings(t *testing.T) {
	unread := []model.UnreadEntry{
		{Path: "logo.png", Reason: model.UnreadBinary, Files: 1, Inert: true},
		{Path: "venv/", Reason: model.UnreadSkippedFolder, Files: 12, Program: true, Searched: model.SearchedWhole},
		{Path: "setup.bin", Reason: model.UnreadBinary, Files: 1, Program: true, Searched: model.SearchedWhole},
		{Path: "scripts/set\u200Bup.sh", Reason: model.UnreadHiddenName, Files: 1, Program: true},
	}
	skill := &model.Extension{Kind: model.KindSkill, Bundle: &model.Bundle{Unread: unread}}
	got := Run(skill, Context{})
	if len(got) != 3 || got[0].ID != HiddenName || got[1].ID != ProgramNotRead || got[2].ID != ProgramNotRead {
		t.Fatalf("skill: %+v", got)
	}
	if got[0].Outcome != model.OutcomeWorthALook || got[0].Params[ParamName] != "scripts/set<U+200B>up.sh" {
		t.Errorf("hidden name: %+v", got[0])
	}
	// The hidden name is told once, and each of the others in the sentence of what was done with it.
	for i, want := range []struct{ file, how string }{{"venv/", HowSearched}, {"setup.bin", HowProgram}} {
		f := got[i+1]
		if f.Outcome != model.OutcomeWorthALook || f.Params[ParamFile] != want.file || f.Params[ParamCount] != "1" || f.Params[ParamHow] != want.how {
			t.Errorf("program: %+v, want %+v", f, want)
		}
	}
	if Guesses[ProgramNotRead] || Guesses[HiddenName] {
		t.Error("what was not read is a fact, not a guess")
	}

	server := &model.Extension{Kind: model.KindLocalServer, Bundle: &model.Bundle{Unread: unread}}
	if got := Run(server, Context{}); len(got) != 1 || got[0].ID != HiddenName {
		t.Errorf("server: %+v", got)
	}
	image := &model.Extension{Kind: model.KindSkill, Bundle: &model.Bundle{Unread: unread[:1]}}
	if got := Run(image, Context{}); len(got) != 0 {
		t.Errorf("an image: %+v", got)
	}
}

func TestSpelledName(t *testing.T) {
	for in, want := range map[string]string{
		"plain/name.sh":      "plain/name.sh",
		"a\u202Eb":           "a<U+202E>b",
		"x\x1b[31m":          "x<U+001B>[31m",
		"caf\xe9":            "caf<U+FFFD>",
		"Привіт/скрипт.sh":   "Привіт/скрипт.sh",
		"tab\there\u2066end": "tab<U+0009>here<U+2066>end",
		// What an escape sequence carries is not shown as part of the name.
		"a\x1b]0;TITLE\x07b":  "a<U+001B>]…<U+0007>b",
		"a\u009dTITLE\u009cb": "a<U+009D>…<U+009C>b",
	} {
		if got := SpelledName(in); got != want {
			t.Errorf("SpelledName(%q) = %q, want %q", in, got, want)
		}
	}
	if got := SpelledName(strings.Repeat("\u200B", 500)); len(got) > maxSpelledName+20 {
		t.Errorf("not bounded: %d bytes", len(got))
	}
}

// A package purrmit could not open (a Claude Desktop extension, an archive, a wheel) is never
// taken for "nothing there", whatever kind of thing brings it: it is named as not read and is
// worth a look. A folder of dependencies stays a server's own business.
func TestUnreadPackageIsNamedForEveryKind(t *testing.T) {
	unread := []model.UnreadEntry{
		{Path: "logo.png", Reason: model.UnreadBinary, Files: 1, Inert: true},
		{Path: "mysql-mcp-server.mcpb", Reason: model.UnreadBinary, Files: 1, Program: true},
		{Path: "node_modules/", Reason: model.UnreadSkippedFolder, Files: 40, Program: true},
	}
	for _, kind := range []model.Kind{model.KindSkill, model.KindLocalServer, model.KindPlugin} {
		ext := &model.Extension{Kind: kind, Bundle: &model.Bundle{Unread: unread}}
		got := Run(ext, Context{})
		var f *model.Finding
		for i := range got {
			if got[i].ID == ProgramNotRead {
				f = &got[i]
			}
		}
		if f == nil || f.Outcome != model.OutcomeWorthALook {
			t.Errorf("%s: %+v", kind.Code(), got)
			continue
		}
		want := "mysql-mcp-server.mcpb"
		if kind == model.KindSkill {
			want = "mysql-mcp-server.mcpb, node_modules/"
		}
		if f.Params[ParamFile] != want {
			t.Errorf("%s: names %q, want %q", kind.Code(), f.Params[ParamFile], want)
		}
	}
}

// Whatever a name holds, its spelling holds nothing that acts on a terminal, and is bounded.
func FuzzSpelledName(f *testing.F) {
	for _, s := range []string{"plain.md", "a\u200Bb", "a\x1b]0;T\x07b", "a\x1b[31m", "\u009dT\u009cb", "a\xff/\x1bP", strings.Repeat("\u202E", 300)} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		out := SpelledName(s)
		if HidesCharacters(strings.ReplaceAll(out, "\t", "\x00")) || len(out) > maxSpelledName+40 {
			t.Errorf("%q spelled %q", s, out)
		}
	})
}
