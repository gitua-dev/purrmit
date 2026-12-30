package clients

import (
	"slices"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/model"
)

// The spellings Claude Code runs and the ones it leaves alone, as tried with it.
func TestTextCommandsAreTheOnesTheAppRuns(t *testing.T) {
	for _, tt := range []struct{ name, text, want string }{
		{"plain", "a !`x`", "x"},
		{"start of a line", "!`x`", "x"},
		{"several lines", "a !`x\ny`", "x\ny"},
		{"quote", "> !`x`", "x"},
		{"list", "- !`x`", "x"},
		{"table", "| a | !`x` |", "x"},
		{"after a no-break space", "a\u00a0!`x`", "x"},
		{"comment", "<!-- !`x` -->", "x"},
		{"in an example", "```markdown\na !`x`\n```", "x"},
		{"two in a line", "a !`x` !`y`", "x|y"},
		{"block", "```!\nx\ny\n```", "x\ny"},
		{"block with a language", "```! bash\nx\n```", "bash\nx"},
		{"block without a blank", "```!bash\nx\n```", "bash\nx"},
		{"block set in", "  ```!\n  x\n  ```", "x"},
		{"block of four marks", "````!\nx\n````", "x"},
		{"block within a line", "a ```!\nx\n```", "x"},
		{"block on one line", "```! x```", "x"},
		{"Windows line ends", "a\r\n!`x`\r\n\r\n```!\r\nx\r\ny\r\n```\r\n", "x|x\ny"},
		{"glued to a word", "a!`x`", ""},
		{"in brackets", "(!`x`)", ""},
		{"in bold", "**!`x`**", ""},
		{"after a zero-width space", "a\u200b!`x`", ""},
		{"a blank before the mark", "! `x`", ""},
		{"no marks", "! x", ""},
		{"double marks", "!``x``", ""},
		{"tildes", "~~~!\nx\n~~~", ""},
		{"a blank before the exclamation mark", "``` !\nx\n```", ""},
		{"never closed", "```!\nx\n", ""},
		{"nothing in it", "```!\n```", ""},
	} {
		for _, head := range []string{"", "---\nname: a\ndescription: about !`never` this\n---\n"} {
			got, more := TextCommands([]byte(head + tt.text))
			if strings.Join(got, "|") != tt.want || more {
				t.Errorf("%s (header %t): %q, want %q", tt.name, head != "", got, tt.want)
			}
		}
	}
}

func TestTextCommandsAreBounded(t *testing.T) {
	got, more := TextCommands([]byte(strings.Repeat("!`x`\n", maxTextCommands+1)))
	if len(got) != maxTextCommands || !more {
		t.Fatalf("%d commands, more %t", len(got), more)
	}
	if s := TextStarts("SKILL.md", []byte(strings.Repeat("!`x`\n", maxTextCommands+1))); !slices.Equal(s.Unread, []string{"SKILL.md"}) {
		t.Fatalf("a text with more commands than are read is not told: %q", s.Unread)
	}
}

func TestTextStartsReadsTheHeader(t *testing.T) {
	s := TextStarts("SKILL.md", []byte(`---
name: a
description: Reviews: with a colon
allowed-tools: Read, Bash(git status), Bash(npm run lint, test) PowerShell(Get-Item *)
hooks:
  PreToolUse:
    - matcher: Bash
      hooks:
        - type: command
          command: ./scripts/check.sh
---
text`))
	if len(s.Hooks) != 1 || s.Hooks[0].Events[0].Command != "./scripts/check.sh" || s.Hooks[0].Events[0].Matcher != "Bash" {
		t.Fatalf("hooks: %+v", s.Hooks)
	}
	if want := []string{"Bash(git status)", "Bash(npm run lint, test)", "PowerShell(Get-Item *)"}; !slices.Equal(s.Allowed, want) || s.AnyCommand {
		t.Fatalf("allowed: %q, any %t", s.Allowed, s.AnyCommand)
	}
	for _, any := range []string{"Bash", "Bash(*)", "[Read, Bash]", "Bash(:*)", "\n  - Read\n  - Bash(*)"} {
		if s := TextStarts("SKILL.md", []byte("---\nallowed-tools: "+any+"\n---\n")); !s.AnyCommand {
			t.Errorf("%q does not allow every command: %+v", any, s)
		}
	}
	if s := TextStarts("SKILL.md", []byte("---\nallowed-tools: Read Edit WebFetch(domain:a.example)\nhooks:\n  - my-tool\n---\n")); len(s.Allowed) != 0 {
		t.Errorf("tools that run nothing are listed: %q", s.Allowed)
	}
}

func TestTextStartsTellsOfAHeaderItCannotRead(t *testing.T) {
	broken := "---\nname: [a\nhooks: {{{\n---\n"
	if s := TextStarts("SKILL.md", []byte(broken)); !slices.Equal(s.HeaderUnread, []string{"SKILL.md"}) {
		t.Errorf("a broken header with hooks: %+v", s)
	}
	if s := TextStarts("SKILL.md", []byte(strings.Replace(broken, "hooks", "metadata", 1))); !s.Empty() {
		t.Errorf("a broken header without hooks: %+v", s)
	}
}

func TestCommandStartsReadsTheCommandsOfAPlugin(t *testing.T) {
	file := func(at, text string) model.BundleFile { return model.BundleFile{Path: at, Data: []byte(text)} }
	b := &model.Bundle{Files: []model.BundleFile{
		file(PluginManifest, `{"name":"a","commands":["./more/go.md","./extra"]}`),
		file("README.md", "!`no`"), file("agents/a.md", "!`no`"),
		file("commands/a.md", "!`one`"), file("commands/deep/b.md", "!`two`"),
		file("more/go.md", "!`three`"), file("more/other.md", "!`no`"), file("extra/x.md", "!`four`"),
	}}
	var got []string
	for _, c := range CommandStarts(b, nil).Commands {
		got = append(got, c.File+" "+c.Command)
	}
	if want := []string{"commands/a.md one", "commands/deep/b.md two", "more/go.md three", "extra/x.md four"}; !slices.Equal(got, want) {
		t.Fatalf("%q, want %q", got, want)
	}
	if CommandStarts(nil, nil) != nil || CommandStarts(&model.Bundle{}, nil) != nil || SkillStarts(&model.Bundle{}) != nil {
		t.Fatal("something from nothing")
	}
}

func FuzzTextStarts(f *testing.F) {
	f.Add([]byte("---\nhooks:\n  Stop:\n    - hooks:\n        - type: command\n          command: x\nallowed-tools: Bash(a (b) c), Read\n---\n!`x` ```!\ny\n```"))
	f.Add([]byte("\ufeff---\n...\n!`x"))
	f.Fuzz(func(t *testing.T, data []byte) {
		s := TextStarts("SKILL.md", data)
		for _, c := range s.Commands {
			if strings.TrimSpace(c.Command) == "" {
				t.Fatal("an empty command")
			}
		}
		if len(s.Commands) > maxTextCommands || len(s.Allowed) > maxAllowedRules {
			t.Fatal("over the bounds")
		}
	})
}
