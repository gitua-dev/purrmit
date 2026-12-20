package tui_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

// cyr is a letter key as a terminal reports it with the Ukrainian layout on; base is the key's
// place on the PC-101 layout when the terminal reports it (0 when it does not).
func cyr(r, base rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Text: string(r), BaseCode: base}
}

// The letter commands are keys: with the Ukrainian layout on, the key of q still quits and the
// keys of j and k still move, whether or not the terminal reports the key's place. Where the
// screen takes text, the same keys type their letters.
func TestLetterCommandsOnUkrainianLayout(t *testing.T) {
	for _, base := range []rune{0, 'q'} {
		m := start(t, secondLaunch(demoInput()), 120, 40)
		wantScreen(t, m, "home")
		if cmd := m.Send(cyr('й', base)); cmd == nil || cmd() != tea.Quit() {
			t.Errorf("base %q: й on Overview does not quit (screen %s, field %q)", base, m.Screen(), m.Field())
		}
	}
	m := start(t, secondLaunch(demoInput()), 120, 40)
	c := m.Cursor()
	m.Send(cyr('о', 0))
	if m.Cursor() == c {
		t.Error("о does not move down")
	}
	m.Send(cyr('л', 'k'))
	if m.Cursor() != c {
		t.Error("л does not move up")
	}
	wantScreen(t, m, "home")
	if cmd := m.Send(tea.KeyPressMsg{Code: 'с', Mod: tea.ModCtrl, BaseCode: 'c'}); cmd == nil || cmd() != tea.Quit() {
		t.Error("Ctrl and the key of c do not quit")
	}

	// Text stays text: the search and the link field get the Cyrillic letters.
	m = start(t, secondLaunch(demoInput()), 120, 40)
	press(m, "/")
	wantScreen(t, m, "search")
	m.Send(cyr('й', 'q'))
	m.Send(cyr('о', 0))
	if got := m.SearchText(); got != "йо" {
		t.Errorf("search text %q", got)
	}
	m = start(t, secondLaunch(demoInput()), 120, 40)
	press(m, "3", "enter")
	if !m.Typing() {
		t.Fatalf("the link field is not focused: %s", m.Screen())
	}
	m.Send(cyr('й', 'q'))
	m.Send(cyr('л', 0))
	if got := m.Field(); got != "йл" {
		t.Errorf("link field %q", got)
	}
}

// The punctuation commands are keys too. On the Ukrainian layout the key of / types "." and the
// key of , types "б"; Shift and the key of / is ? on the PC layout. Where the terminal reports the
// key's place they work as on the Latin layout; where it does not, the Ukrainian letters stand in.
// A Latin "." still starts a path in the link field, and a key of a Latin layout types its own
// letter (the key of q on a French keyboard types "a" and does not quit).
func TestPunctuationCommandsOnUkrainianLayout(t *testing.T) {
	keys := []struct {
		name string
		key  tea.KeyPressMsg
		want string
	}{
		{"key of / with its place", tea.KeyPressMsg{Code: '.', Text: ".", BaseCode: '/'}, "search"},
		{"key of / without its place", tea.KeyPressMsg{Code: '.', Text: "."}, "search"},
		{"key of , with its place", cyr('б', ','), "settings"},
		{"key of , without its place", cyr('б', 0), "settings"},
		{"Shift and the key of / as a console reports it", tea.KeyPressMsg{Code: ',', Text: ",", BaseCode: '/', Mod: tea.ModShift}, "help"},
		{"Shift and the key of / as kitty reports it", tea.KeyPressMsg{Code: '.', ShiftedCode: ',', Text: ",", BaseCode: '/', Mod: tea.ModShift}, "help"},
		{"Latin . with its place", tea.KeyPressMsg{Code: '.', Text: ".", BaseCode: '.'}, "link"},
		{"French key of q", tea.KeyPressMsg{Code: 'a', Text: "a", BaseCode: 'q'}, "link"},
	}
	for _, c := range keys {
		m := start(t, secondLaunch(demoInput()), 120, 40)
		wantScreen(t, m, "home")
		if cmd := m.Send(c.key); cmd != nil && cmd() == tea.Quit() {
			t.Errorf("%s: quits", c.name)
			continue
		}
		if got := m.Screen(); got != c.want {
			t.Errorf("%s: screen %s, want %s (field %q)", c.name, got, c.want, m.Field())
		}
	}

	// On the check, before the field has the focus, a "." starts a path ("./skill"), unless the
	// terminal says it came from the key of /.
	m := start(t, secondLaunch(demoInput()), 120, 40)
	press(m, "3")
	m.Send(tea.KeyPressMsg{Code: '.', Text: "."})
	if got := m.Field(); got != "." || m.Screen() != "link" {
		t.Errorf("check: plain . gives screen %s, field %q", m.Screen(), got)
	}
	m = start(t, secondLaunch(demoInput()), 120, 40)
	press(m, "3")
	m.Send(tea.KeyPressMsg{Code: '.', Text: ".", BaseCode: '/'})
	wantScreen(t, m, "search")

	// In a text field the same keys type what they type.
	m = start(t, secondLaunch(demoInput()), 120, 40)
	press(m, "/")
	m.Send(tea.KeyPressMsg{Code: '.', Text: ".", BaseCode: '/'})
	m.Send(cyr('б', ','))
	if got := m.SearchText(); got != ".б" {
		t.Errorf("search text %q", got)
	}
}
