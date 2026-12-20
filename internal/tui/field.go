package tui

import (
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// maxFieldLen caps what a text field keeps; a link or a pasted command fits easily.
const maxFieldLen = 4096

// field is a one-line text field with a cursor: typing inserts at the cursor, Backspace deletes
// before it, Ctrl+U clears; in the link field ← → move it. Text typed or pasted
// is sanitized, so nothing in it can drive the terminal when it is drawn.
type field struct {
	text string
	// pos is the cursor, a byte offset at a rune boundary of text.
	pos int
	// sel marks the whole text as selected: the next typed or pasted text replaces it, Backspace
	// or Delete clears it, a move of the cursor keeps the text and drops the selection (after a
	// check the link stayed in the field and a paste was added to it).
	sel bool
}

// insert puts pasted text at the cursor, as one sanitized line: line breaks become spaces, runs of
// white space one space, and the edges are trimmed.
func (f *field) insert(s string) {
	f.put(sanitize.Line(strings.ReplaceAll(strings.ReplaceAll(s, "\r", " "), "\n", " ")))
}

// typeText puts typed text at the cursor: every space typed stays where it was typed
// (a space typed alone is not trimmed away), everything else is sanitized as in insert.
func (f *field) typeText(s string) { f.put(sanitize.Typed(s)) }

// put inserts clean text at the cursor, unless the field would grow past its cap.
func (f *field) put(s string) {
	if f.sel {
		f.clear()
	}
	if len(f.text)+len(s) > maxFieldLen {
		return
	}
	f.pos = clamp(f.pos, 0, len(f.text))
	f.text = f.text[:f.pos] + s + f.text[f.pos:]
	f.pos += len(s)
}

// clear empties the field.
func (f *field) clear() { f.text, f.pos, f.sel = "", 0, false }

// selectAll selects the whole text, the cursor after it; an empty field has nothing to select.
func (f *field) selectAll() {
	f.end()
	f.sel = f.text != ""
}

// end puts the cursor after the text.
func (f *field) end() { f.pos = len(f.text) }

// edit applies an editing key; ok is false for keys that are not editing.
func (f *field) edit(k tea.KeyPressMsg) (ok bool) {
	f.pos = clamp(f.pos, 0, len(f.text))
	if f.sel && (k.String() == "backspace" || k.String() == "delete") {
		f.clear()
		return true
	}
	switch k.String() {
	case "backspace":
		if f.pos == 0 {
			// Still the field's key: on an empty field it does nothing rather than leave the
			// screen (holding Backspace to clear a search left it, and
			// the next text went to the check of a link). Esc is the way out.
			return true
		}
		_, size := utf8.DecodeLastRuneInString(f.text[:f.pos])
		f.text = f.text[:f.pos-size] + f.text[f.pos:]
		f.pos -= size
		return true
	case "delete":
		if f.pos < len(f.text) {
			_, size := utf8.DecodeRuneInString(f.text[f.pos:])
			f.text = f.text[:f.pos] + f.text[f.pos+size:]
		}
		return true
	case "ctrl+u":
		f.clear()
		return true
	case "ctrl+w":
		t := strings.TrimRight(f.text[:f.pos], " ")
		cut := 0
		if i := strings.LastIndexAny(t, " /"); i >= 0 {
			cut = i + 1
		}
		f.text = f.text[:cut] + f.text[f.pos:]
		f.pos = cut
		return true
	}
	if printable(k) {
		f.typeText(k.Text)
		return true
	}
	return false
}

// move applies a key that moves the cursor (← → Home End); ok is false for any other key. Only
// the link field moves its cursor: in the search ← still goes back.
func (f *field) move(k tea.KeyPressMsg) (ok bool) {
	f.pos = clamp(f.pos, 0, len(f.text))
	switch k.String() {
	case "left", "right", "home", "ctrl+a", "end", "ctrl+e":
		f.sel = false
	}
	switch k.String() {
	case "left":
		if f.pos > 0 {
			_, size := utf8.DecodeLastRuneInString(f.text[:f.pos])
			f.pos -= size
		}
	case "right":
		if f.pos < len(f.text) {
			_, size := utf8.DecodeRuneInString(f.text[f.pos:])
			f.pos += size
		}
	case "home", "ctrl+a":
		f.pos = 0
	case "end", "ctrl+e":
		f.end()
	default:
		return false
	}
	return true
}

// printable reports whether a key types text (no Ctrl or Alt held).
func printable(k tea.KeyPressMsg) bool {
	return k.Text != "" && k.Mod&(tea.ModCtrl|tea.ModAlt|tea.ModSuper) == 0
}

// render draws the field's line: the text with the cursor in it, or the hint when empty. The
// cursor always stays visible: a long text is cut on the side away from it.
func (f *field) render(t theme, hint string, width int) string {
	cursor := "▏"
	if t.ascii {
		cursor = "_"
	}
	if f.text == "" {
		return t.paint(stKey, cursor) + t.paint(stDim, t.truncate(hint, width-1))
	}
	if f.sel {
		return f.selected(t, width-1) + t.paint(stKey, cursor)
	}
	pos := clamp(f.pos, 0, len(f.text))
	before, after := f.text[:pos], f.text[pos:]
	room := max(width-1, 1)
	if w := ansi.StringWidth(before); w > room {
		before = ansi.TruncateLeft(before, w-room, "")
	}
	after = ansi.Truncate(after, room-ansi.StringWidth(before), "")
	return before + t.paint(stKey, cursor) + after
}

// selected draws the selected text in width cells: reversed, its end kept when it is longer (the
// end of a link names the thing).
func (f *field) selected(t theme, width int) string {
	text := f.text
	if w := ansi.StringWidth(text); w > width {
		text = ansi.TruncateLeft(text, w-width, "")
	}
	return t.paint(stSelText, text)
}
