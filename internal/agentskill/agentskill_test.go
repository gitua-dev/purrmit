package agentskill

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
)

// pinnedSkill is the approved text of the skill, kept as a copy so a change to the embedded file
// is always a deliberate change of both.
func pinnedSkill(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "SKILL.md.golden"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestTextIsPinned: the skill written is the approved text, byte for byte.
func TestTextIsPinned(t *testing.T) {
	want := pinnedSkill(t)
	if !bytes.Equal(skillText, want) {
		t.Errorf("SKILL.md differs from testdata/SKILL.md.golden:\n--- embedded\n%s\n--- pinned\n%s", skillText, want)
	}
	if bytes.Contains(skillText, []byte("\r")) || !bytes.HasPrefix(skillText, []byte("---\nname: "+Name+"\n")) {
		t.Error("SKILL.md must start with its frontmatter, name first, LF only")
	}
	if f := Files(); len(f) != 1 || f[0].Path != "SKILL.md" {
		t.Errorf("files %+v", f)
	}
	// The outcome is the last such line: a name or a path printed before it may carry the same
	// words, so the agent is told which line counts.
	if !bytes.Contains(skillText, []byte("Read the last line of the output that starts with `purrmit: outcome=`")) {
		t.Error("SKILL.md must tell the agent to read the last outcome line")
	}
	r := Request("id1")
	if r.ID != "id1" || r.Server != nil || r.Skill == nil || r.Skill.Name != Name {
		t.Errorf("request %+v", r)
	}
	// Files hands out copies: a caller cannot change the release's text.
	Files()[0].Data[0] = 'X'
	if skillText[0] != '-' {
		t.Error("Files shares the embedded text")
	}
}

// writeSkill puts a skill folder of the name with text into the Claude Code fixture home.
func writeSkill(t *testing.T, home, text string) {
	t.Helper()
	dir := filepath.Join(home, ".claude", "skills", Name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func stateIn(states []AppState, app model.ClientID) AppState {
	for _, s := range states {
		if s.App == app {
			return s
		}
	}
	return AppState{}
}

// TestStates: what the app has decides the row; the description reads whole as the apps read it.
func TestStates(t *testing.T) {
	e := envtest.Home(t, "claude-code-skills")
	states := States(inventory.Load(e).Apps)
	if s := stateIn(states, "claude-code"); s.State != Missing || !s.Tickable() {
		t.Fatalf("empty: %+v", s)
	}
	if !Offer(false, states) || Offer(true, states) {
		t.Error("the card is offered until answered")
	}

	writeSkill(t, e.Home, string(skillText))
	states = States(inventory.Load(e).Apps)
	s := stateIn(states, "claude-code")
	if s.State != Added || s.Record == nil || s.Tickable() {
		t.Fatalf("added: %+v", s)
	}
	if d := s.Record.Description; !strings.HasPrefix(d, "Use BEFORE installing") || !strings.HasSuffix(d, "a project that is not the user's own.") {
		t.Errorf("description read as %q", d)
	}
	if got := AddedTo(states); len(got) != 1 || got[0] != "claude-code" {
		t.Errorf("added to %v", got)
	}
	if Offer(false, states) {
		t.Error("the card is offered with the skill added")
	}

	// The same text with CRLF line ends is the same skill (an editor on Windows saved it).
	writeSkill(t, e.Home, strings.ReplaceAll(string(skillText), "\n", "\r\n"))
	if s := stateIn(States(inventory.Load(e).Apps), "claude-code"); s.State != Added {
		t.Errorf("CRLF copy: %+v", s)
	}

	writeSkill(t, e.Home, "---\nname: purrmit-check\ndescription: Mine.\n---\nMine.\n")
	states = States(inventory.Load(e).Apps)
	if s := stateIn(states, "claude-code"); s.State != Occupied || s.Tickable() {
		t.Errorf("own folder: %+v", s)
	}
	if Offer(false, states) {
		t.Error("the card is offered with nowhere to add the skill")
	}

	if len(earlier) == 0 {
		t.Fatal("no text of an earlier release is known")
	}
	for i, old := range earlier {
		if string(old) == string(skillText) {
			t.Errorf("earlier text %d is the text of this release", i+1)
		}
		writeSkill(t, e.Home, string(old))
		states = States(inventory.Load(e).Apps)
		if s := stateIn(states, "claude-code"); s.State != Stale || s.Record == nil {
			t.Errorf("earlier release's text %d: %+v", i+1, s)
		}
	}
	if Offer(false, states) {
		t.Error("the card is offered with a stale skill: settings say «Оновити»")
	}
}

// TestNoApps: nothing to add the skill to, no card.
func TestNoApps(t *testing.T) {
	states := States(inventory.Load(envtest.Home(t, "empty")).Apps)
	if Offer(false, states) {
		t.Errorf("card offered on an empty computer: %+v", states)
	}
	desk := States(inventory.Load(envtest.Home(t, "claude-desktop-basic")).Apps)
	if s := stateIn(desk, "claude-desktop"); s.State != AccountOnly || Offer(false, desk) {
		t.Errorf("Claude Desktop alone: %+v", desk)
	}
}
