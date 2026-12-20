package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

// A command is a key, not a character. With another keyboard layout on, the key of q types й and
// the key of / types "." (Ukrainian), and the command must still work wherever the screen does not
// take text.

// commandKeys are the keys that are commands somewhere in the interface, named by what they type
// on the US layout; Shift and the key of / is "?".
const commandKeys = "qjkhl/,"

// layoutKeys are those keys by what they type on the Ukrainian layout, for terminals that do not
// report a key's place. Such a terminal sends the same "." for the key of / on the Ukrainian
// layout and for the key of . on a Latin one, so a "." opens the search there, except where it
// may start a path.
var layoutKeys = map[rune]rune{'й': 'q', 'о': 'j', 'л': 'k', 'р': 'h', 'д': 'l', 'б': ',', '.': '/'}

// asCommandKey returns a key of another layout as the command on the same key: by the terminal's
// report of the key's place (BaseCode) when it gives one, else by the Ukrainian layout. A Latin
// letter or digit stays what it types, so a layout such as the French one keeps its letters.
// pathStart says that a "." may begin a path here. Every other key comes back as it is.
func asCommandKey(k tea.KeyPressMsg, pathStart bool) tea.KeyPressMsg {
	if k.Mod&(tea.ModCtrl|tea.ModAlt|tea.ModSuper) != 0 || latinLetterOrDigit(k.Code) {
		return k
	}
	shift := k.Mod&tea.ModShift != 0
	latin := rune(0)
	switch {
	case k.BaseCode != 0 && shift:
		if k.BaseCode == '/' {
			latin = '?'
		}
	case shift:
	case k.BaseCode != 0:
		if k.BaseCode < 0x80 && strings.ContainsRune(commandKeys, k.BaseCode) {
			latin = k.BaseCode
		}
	default:
		latin = layoutKeys[k.Code]
		if latin == '/' && pathStart {
			latin = 0
		}
	}
	if latin == 0 || latin == k.Code && !shift {
		return k
	}
	return tea.KeyPressMsg{Code: latin, Text: string(latin)}
}

func latinLetterOrDigit(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
}

// isInterrupt reports Ctrl+C, also typed with another layout on (the key of c with Ctrl).
func isInterrupt(k tea.KeyPressMsg) bool {
	if k.String() == "ctrl+c" {
		return true
	}
	return k.Mod == tea.ModCtrl && (k.BaseCode == 'c' || k.BaseCode == 0 && k.Code == 'с')
}

// typist is a screen that may be taking text; while it does, every key is the letter it types.
type typist interface {
	typing() bool
}

// typing reports that the screen on top takes text now.
func (m *Model) typing() bool {
	if !m.loaded || m.ask || m.menuFocus || len(m.stack) == 0 {
		return false
	}
	t, ok := m.top().(typist)
	return ok && t.typing()
}

// pathStart reports that a "." typed now may begin a path: the check before its field has the
// focus takes the first character typed as the start of a link or a folder.
func (m *Model) pathStart() bool {
	if !m.loaded || m.ask || m.menuFocus || len(m.stack) == 0 {
		return false
	}
	_, ok := m.top().(*linkScreen)
	return ok
}

func (s *search) typing() bool       { return true }
func (s *narrowScreen) typing() bool { return true }
func (f *folderField) typing() bool  { return true }
func (k *keysScreen) typing() bool   { return k.field() >= 0 }
func (s *linkScreen) typing() bool   { return s.focus }
func (s *checkScreen) typing() bool  { return s.phase == phaseSeveral && s.filtering }
