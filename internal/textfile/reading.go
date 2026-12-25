package textfile

import (
	"bytes"
	"unicode"
	"unicode/utf8"
)

// MaxViewBytes bounds the bytes of the byte views of one bundle (model.Bundle.Views), for a
// folder on this computer and for an archive alike: a view that does not fit leaves the
// reading cut.
const MaxViewBytes = 8 << 20

// minViewRun is the shortest run of plain characters (printable ASCII and tabs) a line of a byte
// view must hold to be kept. No command the command rules look for is shorter ("curl a|sh"), a
// shell does not run one with a control byte inside it, and only about one line in sixteen of
// random bytes holds such a run, so the view of a binary file stays small.
const minViewRun = 8

// Reading is what purrmit makes of the bytes of one file.
type Reading struct {
	// Text is the text of the file as the checks read it; nil when it was not read as text.
	Text []byte
	// Read is true when the file was read as text in full, as far as its bytes go.
	Read bool
	// View is the byte view of the file (ByteView) when Text may not be all that a shell runs:
	// the file was not read, or was decoded from UTF-16. nil when there is nothing in it.
	View []byte
}

var (
	utf8Mark    = []byte{0xEF, 0xBB, 0xBF}
	utf16LEMark = []byte{0xFF, 0xFE}
	utf16BEMark = []byte{0xFE, 0xFF}
	replacement = []byte(string(utf8.RuneError))
)

// Read reads the bytes of a file the one way purrmit does, in a folder on this computer and in
// an archive alike. cut is true when data is only the first part of the file: a character cut in
// two at its end is not held against it.
//
// A file is read only by a strict reader; anything else is not read and its byte view goes to the
// command rules:
//   - a file without a byte order mark is text when all of it is valid UTF-8 with no NUL byte;
//   - a file with a UTF-8 mark is text when the bytes after the mark are, and hold no control
//     character other than tab, CR and LF;
//   - a file with a UTF-16 mark is text when every unit decodes (no unpaired surrogate, no
//     control character other than tab, CR and LF) and the reading looks like text in that
//     encoding (utf16Text). Even then it keeps its byte view: a shell does not decode UTF-16, it
//     runs the bytes.
func Read(data []byte, cut bool) Reading {
	switch {
	case bytes.HasPrefix(data, utf16LEMark), bytes.HasPrefix(data, utf16BEMark):
		body := data[2:]
		text, clean := decodeUTF16(body, data[0] == 0xFF, cut)
		plain := ByteView(body)
		if clean && utf16Text(text) {
			return Reading{Text: text, Read: true, View: plain}
		}
		return Reading{View: joinViews(ByteView(text), plain)}
	case bytes.HasPrefix(data, utf8Mark):
		return readMarked(data, data[len(utf8Mark):], cut)
	}
	n, ok := validUTF8(data, cut)
	if !ok || bytes.IndexByte(data, 0) >= 0 {
		return Reading{View: ByteView(data)}
	}
	return Reading{Text: data[:n], Read: true}
}

// LongText reports a file over MaxOtherBytes that is text (Read) as far as one text is read
// (MaxScriptBytes). cut is true when data is only the first part of the file. One whose first
// MaxOtherBytes alone are text is none: it is read as far as those, like any other file.
func LongText(data []byte, cut bool) bool {
	first := data[:min(len(data), MaxOtherBytes)]
	if !Read(first, cut || len(first) < len(data)).Read {
		return false
	}
	text := data[:min(len(data), MaxScriptBytes)]
	return len(text) == len(first) || Read(text, cut || len(text) < len(data)).Read
}

// validUTF8 reports bytes that are valid UTF-8, and how many of them are whole characters: with
// cut, a character cut in two at the end is left out.
func validUTF8(b []byte, cut bool) (int, bool) {
	if utf8.Valid(b) {
		return len(b), true
	}
	if !cut {
		return 0, false
	}
	// At most three bytes of a character can be cut off at the end.
	for i := 1; i <= 3 && i <= len(b); i++ {
		if utf8.RuneStart(b[len(b)-i]) {
			n := len(b) - i
			return n, !utf8.FullRune(b[n:]) && utf8.Valid(b[:n])
		}
	}
	return 0, false
}

// minTextShare is the share of the characters of a UTF-16 reading (in tenths) that must be Latin
// (below U+0250), of one other script or general punctuation for the reading to be text.
const minTextShare = 9

// utf16Text reports a UTF-16 reading (text, decoded from units) that looks like text, and whose
// bytes give a shell nothing the reading does not say. Both must hold:
//   - at least nine in ten characters are below U+0250 (Latin, with ASCII), of one other script
//     (Cyrillic, Greek, ...) or general punctuation (quotes, dashes): plain bytes taken two at a
//     time decode as a mix of symbols and ideographs;
//   - no unit at or above U+0080 is made of plain bytes only (printable ASCII, tab, or a zero
//     byte, which a shell drops). Such a unit reads as one character and runs as one or two
//     letters of a command line (U+6300 U+7500 is "cu" to a shell). The general punctuation of
//     U+2000-U+206F is let through: its second byte is a space, so its units do not join into
//     a word. Ideographs are often made of such bytes: UTF-16 of Chinese or Japanese text is not
//     read.
func utf16Text(text []byte) bool {
	n, plain := 0, 0
	scripts := map[string]int{}
	cache := map[rune]string{}
	for _, r := range string(text) {
		n++
		if r < 0x250 || r >= 0x2000 && r <= 0x206F {
			plain++
		} else {
			s, ok := cache[r]
			if !ok {
				s = scriptOf(r)
				cache[r] = s
			}
			scripts[s]++
		}
		if r >= 0x80 && r <= 0xFFFF && (r < 0x2000 || r > 0x206F) && plainOrZero(byte(r)) && plainOrZero(byte(r>>8)) {
			return false
		}
	}
	best := 0
	for s, c := range scripts {
		if s != "" && s != "Common" && s != "Inherited" {
			best = max(best, c)
		}
	}
	return (plain+best)*10 >= n*minTextShare
}

// plainOrZero reports a byte a shell takes as part of a word or drops: a plain character
// (printable ASCII or a tab) or a zero byte.
func plainOrZero(c byte) bool { return c == 0 || c == '\t' || c >= 0x20 && c < 0x7F }

// scriptOf names the Unicode script of a character, "" when it has none.
func scriptOf(r rune) string {
	for name, table := range unicode.Scripts {
		if unicode.Is(table, r) {
			return name
		}
	}
	return ""
}

// readMarked reads the bytes after a byte order mark that are plain bytes, not UTF-16: text is
// what a clean reading gives back (with a UTF-8 mark, the file as it is; a character cut in two
// at the end of a first part reads as U+FFFD).
func readMarked(text, body []byte, cut bool) Reading {
	if !cleanUTF8(body, cut) {
		return Reading{View: ByteView(body)}
	}
	if !utf8.Valid(text) {
		text = bytes.ToValidUTF8(text, replacement)
	}
	return Reading{Text: text, Read: true}
}

// cleanUTF8 reports bytes that are valid UTF-8 with no control character other than tab, CR
// and LF. With cut, a character cut in two at the end is left out.
func cleanUTF8(b []byte, cut bool) bool {
	for len(b) > 0 {
		r, size := utf8.DecodeRune(b)
		if r == utf8.RuneError && size <= 1 {
			return cut && !utf8.FullRune(b)
		}
		if control(r) {
			return false
		}
		b = b[size:]
	}
	return true
}

// decodeUTF16 decodes the bytes after a UTF-16 mark. clean is false when a unit does not decode
// (half a surrogate pair, a last byte without its pair) or is a control character other than
// tab, CR and LF; such a unit reads as U+FFFD or as itself. With cut, a unit or a pair cut in two
// at the end is left out.
func decodeUTF16(body []byte, little, cut bool) (text []byte, clean bool) {
	units := make([]uint16, 0, len(body)/2)
	for i := 0; i+1 < len(body); i += 2 {
		if little {
			units = append(units, uint16(body[i])|uint16(body[i+1])<<8)
		} else {
			units = append(units, uint16(body[i])<<8|uint16(body[i+1]))
		}
	}
	clean = len(body)%2 == 0 || cut
	out := make([]byte, 0, len(body))
	for i := 0; i < len(units); i++ {
		u := rune(units[i])
		switch {
		case u >= 0xD800 && u <= 0xDBFF:
			if i+1 < len(units) && units[i+1] >= 0xDC00 && units[i+1] <= 0xDFFF {
				out = utf8.AppendRune(out, 0x10000+(u-0xD800)<<10+(rune(units[i+1])-0xDC00))
				i++
				continue
			}
			if i+1 == len(units) && cut {
				continue
			}
			clean = false
			out = utf8.AppendRune(out, utf8.RuneError)
		case u >= 0xDC00 && u <= 0xDFFF:
			clean = false
			out = utf8.AppendRune(out, utf8.RuneError)
		default:
			clean = clean && !control(u)
			out = utf8.AppendRune(out, u)
		}
	}
	if len(body)%2 != 0 && !cut {
		out = utf8.AppendRune(out, utf8.RuneError)
	}
	return out, clean
}

// control reports a control character other than tab, CR and LF.
func control(r rune) bool {
	return r < 0x20 && r != '\t' && r != '\n' && r != '\r' || r >= 0x7F && r <= 0x9F
}

// ByteView is the reading of bytes that a shell gets: the bytes as they are, NUL bytes dropped
// (so UTF-16 of Latin text reads as its letters), cut into lines. A line is kept only when it
// holds a run of at least minViewRun plain characters, whatever else it holds: no file-wide
// share of control bytes decides. Bytes that are not valid UTF-8 read as U+FFFD. nil when no
// line is kept.
func ByteView(data []byte) []byte {
	if bytes.IndexByte(data, 0) >= 0 {
		data = bytes.ReplaceAll(data, []byte{0}, nil)
	}
	var out []byte
	for len(data) > 0 {
		line := data
		if i := bytes.IndexByte(data, '\n'); i >= 0 {
			line, data = data[:i], data[i+1:]
		} else {
			data = nil
		}
		if !plainRun(line) {
			continue
		}
		out = append(out, bytes.ToValidUTF8(line, replacement)...)
		out = append(out, '\n')
	}
	return out
}

// plainRun reports a line that holds minViewRun plain characters in a row.
func plainRun(line []byte) bool {
	run := 0
	for _, c := range line {
		if c >= 0x20 && c < 0x7F || c == '\t' {
			if run++; run >= minViewRun {
				return true
			}
			continue
		}
		run = 0
	}
	return false
}

// joinViews puts two views one after the other.
func joinViews(a, b []byte) []byte {
	if len(a) == 0 {
		return b
	}
	if len(b) == 0 {
		return a
	}
	return bytes.Join([][]byte{a, b}, nil)
}
