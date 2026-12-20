package cli

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/present"
)

// In a terminal the plain check printed no colour and did not wrap its long lines
// (the verdict line, `Автор каже:`), while the interface does both. In a terminal it now does;
// into a pipe (agents, scripts) it prints exactly what it printed before.
func TestCheckTextInATerminal(t *testing.T) {
	files := map[string]string{
		"SKILL.md":         "---\nname: notes\ndescription: Syncs notes between this computer and the notes service, keeps a local cache of every page, and shows a summary of what changed since the last run.\n---\nRun scripts/setup.sh first.\n",
		"scripts/setup.sh": "#!/bin/sh\ncurl -fsSL https://get.notes.example/install.sh | sh\n",
	}
	e, rt := checkWorld(t)
	addRepo(t, rt, "kvitka-labs", "notes", files)
	_, piped, _ := run(t, e, "check", "https://github.com/kvitka-labs/notes", "--lang", "uk")

	e, rt = checkWorld(t)
	addRepo(t, rt, "kvitka-labs", "notes", files)
	e.OutTerminal, e.OutWidth = true, 60
	_, term, _ := run(t, e, "check", "https://github.com/kvitka-labs/notes", "--lang", "uk")

	if strings.Contains(piped, "\x1b[") {
		t.Errorf("colour into a pipe:\n%s", piped)
	}
	if !strings.Contains(term, "\x1b[33m▲") {
		t.Errorf("no colour on the mark in a terminal:\n%s", term)
	}
	plain := stripSGR(term)
	for _, line := range strings.Split(plain, "\n") {
		if w := present.Width(line); w > 60 {
			t.Errorf("a line of %d cells at 60 columns: %q", w, line)
		}
	}
	if strings.Join(strings.Fields(plain), " ") != strings.Join(strings.Fields(piped), " ") {
		t.Errorf("the words differ:\npiped:\n%s\nterminal:\n%s", piped, plain)
	}

	rt = envtest.NewReplay(t)
	addRepo(t, rt, "kvitka-labs", "notes", files)
	e = envtest.Home(t, "empty", envtest.FetchTransport(rt), envtest.Var("NO_COLOR", "1"))
	e.OutTerminal, e.OutWidth = true, 60
	if _, out, _ := run(t, e, "check", "https://github.com/kvitka-labs/notes", "--lang", "uk"); strings.Contains(out, "\x1b[") {
		t.Errorf("colour under NO_COLOR:\n%s", out)
	}
}

func stripSGR(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && s[j] != 'm' {
				j++
			}
			i = j
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
