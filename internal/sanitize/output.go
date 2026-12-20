package sanitize

import (
	"strings"
	"unicode/utf8"
)

// Shown is the boundary every value passes on its way out of purrmit, to a person or to an
// agent: a path, a name, an ID, a host, a text quoted from a file, a string of the JSON output.
// Terminal escape sequences (OSC 8 links included), C0 and C1 controls, direction controls and
// other invisible characters are removed; every white-space character, a line break included,
// becomes one space where it stood, so a value can never start a line of its own and the layout
// around it keeps its width. Nothing else changes: a clean value comes back as it was, and
// cleaning twice gives the same text.
//
// The original text stays where it is needed as it is (a path to open, an identity to match);
// only what is shown or encoded passes through here.
func Shown(s string) string {
	if isClean(s) {
		return s
	}
	return clean(s, false, true, false)
}

// isClean is the fast path of Shown: printable ASCII only.
func isClean(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c < 0x20 || c >= 0x7f {
			return false
		}
	}
	return true
}

// Frame cleans text purrmit assembled itself, a frame of the interface or a line it prints,
// as the last step before it is written: line feeds stay, a tab becomes a space, every other
// control, direction or invisible character is removed, and so is every escape sequence keep
// does not report as purrmit's own (its colours, its own links). nil keep removes them all.
// Values inside the text are expected to have passed Shown already; Frame is what stops one
// that did not from reaching the terminal as anything but plain characters.
func Frame(s string, keep func(seq string) bool) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if n := escapeLen(s[i:]); n > 0 {
			if keep != nil && keep(s[i:i+n]) {
				b.WriteString(s[i : i+n])
			}
			i += n
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		switch {
		case r == utf8.RuneError && size == 1:
			r = utf8.RuneError
		case r == '\n':
		case r == '\t':
			r = ' '
		case Hidden(r):
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// IsSGR reports whether seq is one complete Select Graphic Rendition sequence in its 7-bit form
// (ESC [ digits, ";" and ":" ... m): colours and text styles, nothing that moves the cursor,
// clears the screen or talks to the terminal.
func IsSGR(seq string) bool {
	if len(seq) < 3 || seq[0] != 0x1b || seq[1] != '[' || seq[len(seq)-1] != 'm' {
		return false
	}
	for i := 2; i < len(seq)-1; i++ {
		if c := seq[i]; (c < '0' || c > '9') && c != ';' && c != ':' {
			return false
		}
	}
	return true
}

// LinkTarget returns the address of one complete OSC 8 hyperlink sequence in its 7-bit form,
// ended by BEL or ST; "" for the sequence that closes a link. ok is false for anything else.
func LinkTarget(seq string) (target string, ok bool) {
	rest, found := strings.CutPrefix(seq, "\x1b]8;")
	if !found {
		return "", false
	}
	switch {
	case strings.HasSuffix(rest, "\x07"):
		rest = rest[:len(rest)-1]
	case strings.HasSuffix(rest, "\x1b\\"):
		rest = rest[:len(rest)-2]
	default:
		return "", false
	}
	_, target, found = strings.Cut(rest, ";")
	if !found || strings.ContainsFunc(target, func(r rune) bool { return r < 0x21 || r >= 0x7f }) {
		return "", false
	}
	return target, true
}
