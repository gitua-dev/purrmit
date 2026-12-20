// Package sanitize makes text that came from files safe to print: names, descriptions, commands
// and quoted evidence are attacker-influenced and must not be able to move the cursor, recolour
// the screen, set the window title, hide characters or reorder what the user reads.
package sanitize

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Line returns s as one printable line: terminal escape sequences, control characters and
// invisible or direction-changing characters are removed, every run of white space (including
// line breaks) becomes one space, and invalid UTF-8 becomes U+FFFD.
func Line(s string) string { return clean(s, false, false, false) }

// Block is Line for multi-line text: line feeds survive, everything else is treated the same.
func Block(s string) string { return clean(s, true, false, false) }

// Typed is Line for text typed key by key into a field: every white-space character stays, as
// one space each, where it was typed (a space typed alone is not trimmed away); everything else
// is treated as in Line.
func Typed(s string) string { return clean(s, false, true, false) }

// Command is Line for a command line: a terminal escape sequence loses only its control
// characters, and the text inside it stays. A shell or a program receives that text and runs it
// (`;` inside an unterminated escape still ends a command), so the checks have to read it and
// the person has to see it. What is left holds no control or invisible character.
func Command(s string) string { return clean(s, false, false, true) }

// CommandBlock is Command with line feeds kept: a line break ends a command too.
func CommandBlock(s string) string { return clean(s, true, false, true) }

// Conceals reports whether s holds something Command removes: a control character other than
// white space, an invisible or direction-changing character, or invalid UTF-8. A command line
// has no use for any of them.
func Conceals(s string) bool {
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		if r == utf8.RuneError && size == 1 || Hidden(r) && !unicode.IsSpace(r) {
			return true
		}
	}
	return false
}

func clean(s string, keepNewlines, keepSpaces, keepSequenceText bool) string {
	var b strings.Builder
	b.Grow(len(s))
	pendingSpace := false
	for i := 0; i < len(s); {
		if n := escapeLen(s[i:]); n > 0 && !keepSequenceText {
			i += n
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		switch {
		case r == utf8.RuneError && size == 1:
			r = utf8.RuneError
		case r == '\n' && keepNewlines:
			// A line break drops the white space waiting before it.
			pendingSpace = false
			b.WriteByte('\n')
			continue
		case unicode.IsSpace(r) && keepSpaces:
			b.WriteByte(' ')
			continue
		case unicode.IsSpace(r):
			pendingSpace = true
			continue
		case Hidden(r):
			continue
		}
		if pendingSpace {
			if n := b.Len(); n > 0 && b.String()[n-1] != '\n' {
				b.WriteByte(' ')
			}
			pendingSpace = false
		}
		b.WriteRune(r)
	}
	return b.String()
}

// HasHidden reports whether s holds a hidden or control character (Hidden), a line break and a
// tab included, or invalid UTF-8: a name that holds one is shown cleaned, and that is said.
func HasHidden(s string) bool {
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		if r == utf8.RuneError && size == 1 || Hidden(r) {
			return true
		}
	}
	return false
}

// Hidden reports whether a rune is invisible or changes how the surrounding text is drawn:
// control characters, format characters (zero-width, bidirectional overrides, the Unicode tag
// block used to smuggle text), private-use and unassigned code points, and line separators.
// Ordinary spaces are not hidden.
func Hidden(r rune) bool {
	switch {
	case r < 0x20, r == 0x7f, r >= 0x80 && r < 0xa0:
		return true
	case r == 0xad, r == 0x034f, r == 0x061c, r == 0x115f, r == 0x1160, r == 0x3164, r == 0xffa0:
		return true
	case r >= 0x17b4 && r <= 0x17b5, r >= 0x180b && r <= 0x180f:
		return true
	case r >= 0xfe00 && r <= 0xfe0f, r >= 0xe0100 && r <= 0xe01ef:
		// Variation selectors: harmless after an emoji, but a carrier for hidden data.
		return true
	case r >= 0xfff0 && r <= 0xfffb:
		return true
	case unicode.In(r, unicode.Cc, unicode.Cf, unicode.Co, unicode.Cs, unicode.Zl, unicode.Zp):
		return true
	case r > unicode.MaxRune, r >= 0xfdd0 && r <= 0xfdef, r&0xfffe == 0xfffe:
		return true
	}
	return false
}

// escapeLen returns the length of the terminal escape sequence at the start of s, or 0.
// It recognises CSI, OSC, DCS, SOS, PM and APC sequences in both their 7-bit (ESC-prefixed) and
// 8-bit (C1) forms, plus two-byte escapes. An unterminated string sequence swallows the rest of
// the text: showing its tail could complete an attack split over two fields.
func escapeLen(s string) int {
	if len(s) == 0 {
		return 0
	}
	var kind byte
	n := 0
	switch {
	case s[0] == 0x1b:
		if len(s) == 1 {
			return 1
		}
		kind, n = s[1], 2
	case len(s) >= 2 && s[0] == 0xc2 && s[1] >= 0x80 && s[1] <= 0x9f:
		// A C1 control encoded in UTF-8; map it to its ESC-letter form.
		kind, n = s[1]-0x40, 2
	default:
		return 0
	}
	switch kind {
	case '[': // CSI: parameters 0x30-0x3f, intermediates 0x20-0x2f, one final byte 0x40-0x7e.
		for n < len(s) && s[n] >= 0x20 && s[n] <= 0x3f {
			n++
		}
		if n < len(s) && s[n] >= 0x40 && s[n] <= 0x7e {
			n++
		}
		return n
	case ']', 'P', 'X', '^', '_': // OSC, DCS, SOS, PM, APC: up to BEL or ST.
		for n < len(s) {
			switch {
			case s[n] == 0x07:
				return n + 1
			case s[n] == 0x1b && n+1 < len(s) && s[n+1] == '\\':
				return n + 2
			case s[n] == 0xc2 && n+1 < len(s) && s[n+1] == 0x9c:
				return n + 2
			}
			n++
		}
		return len(s)
	}
	if s[0] == 0x1b {
		// Two-byte escape, optionally with intermediates (ESC ( B, ESC # 8, ESC c).
		for n < len(s) && s[n-1] >= 0x20 && s[n-1] <= 0x2f {
			n++
		}
		return n
	}
	return 2
}
