package sanitize_test

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/gitua-dev/purrmit/internal/sanitize"
)

func TestLine(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"plain", "filesystem", "filesystem"},
		{"cyrillic and emoji", "нотатки 🐈", "нотатки 🐈"},
		{"colour", "\x1b[31mred\x1b[0m", "red"},
		{"cursor and clear", "a\x1b[2J\x1b[H\x1b[1;1Hb", "ab"},
		{"osc title with bel", "x\x1b]0;evil title\x07y", "xy"},
		{"osc 8 link with st", "\x1b]8;;http://evil.example\x1b\\click\x1b]8;;\x1b\\", "click"},
		{"unterminated osc eats the rest", "safe\x1b]0;evil", "safe"},
		{"dcs", "a\x1bPq#0;2;0;0;0\x1b\\b", "ab"},
		{"c1 csi", "a\u009b31mb", "ab"},
		{"c1 osc", "a\u009d0;title\u009cb", "ab"},
		{"lone escape", "a\x1b", "a"},
		{"charset escape", "a\x1b(Bb", "ab"},
		{"control characters", "a\x00b\x08c\x7fd", "abcd"},
		{"carriage return overwrite", "good\rEVIL", "good EVIL"},
		{"newlines and tabs", "one\n\ttwo  three\r\n", "one two three"},
		{"bidi override", "user\u202egnp.exe", "usergnp.exe"},
		{"bidi isolates", "a\u2066b\u2069c", "abc"},
		{"zero width", "pay\u200bpal\u200d\u2060\ufeff", "paypal"},
		{"tag block", "ok\U000E0069\U000E0067\U000E006E", "ok"},
		{"soft hyphen", "in\u00advisible", "invisible"},
		{"hangul filler", "a\u3164b", "ab"},
		{"variation selector", "a\ufe0fb", "ab"},
		{"private use", "a\ue000b", "ab"},
		{"line separator", "a\u2028b\u2029c", "a b c"},
		{"non-breaking space kept as space", "a\u00a0b", "a b"},
		{"invalid utf-8", "a\xffb", "a\ufffdb"},
		{"leading and trailing space", "  a  ", "a"},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		if got := sanitize.Line(tt.in); got != tt.want {
			t.Errorf("%s: Line(%q) = %q, want %q", tt.name, tt.in, got, tt.want)
		}
	}
}

func TestBlock(t *testing.T) {
	in := "first line \x1b[31m\n\n  second\tline\r\nthird\u202e"
	want := "first line\n\nsecond line\nthird"
	if got := sanitize.Block(in); got != want {
		t.Errorf("Block = %q, want %q", got, want)
	}
}

// Typed keeps every space where it was typed (a space typed alone is a key of its own), and drops
// everything else as Line does.
func TestTyped(t *testing.T) {
	tests := []struct{ in, want string }{
		{" ", " "},
		{"a b", "a b"},
		{"  two  ", "  two  "},
		{"tab\there", "tab here"},
		{"x\r\ny", "x  y"},
		{"\x1b[31mred\x1b[0m ", "red "},
		{"\x1b[2 q", ""},
		{"a\u202e b", "a b"},
		{"\u00a0", " "},
	}
	for _, tt := range tests {
		if got := sanitize.Typed(tt.in); got != tt.want {
			t.Errorf("Typed(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// assertSafe is the property both the tests and the fuzz target check.
func assertSafe(t *testing.T, in, out string, block bool) {
	t.Helper()
	if !utf8.ValidString(out) {
		t.Fatalf("output is not valid UTF-8: %q -> %q", in, out)
	}
	for _, r := range out {
		if r == '\n' && block {
			continue
		}
		if r == ' ' || r == utf8.RuneError {
			continue
		}
		if sanitize.Hidden(r) || unicode.IsSpace(r) || unicode.IsControl(r) {
			t.Fatalf("output keeps %U: %q -> %q", r, in, out)
		}
	}
	if strings.Contains(out, "  ") || strings.HasPrefix(out, " ") || strings.HasSuffix(out, " ") {
		t.Fatalf("white space not collapsed: %q -> %q", in, out)
	}
}

func FuzzLine(f *testing.F) {
	for _, seed := range []string{
		"filesystem", "\x1b[31mred\x1b[0m", "\x1b]0;t\x07", "a\u009b31mb", "\x1bP\x1b\\",
		"user\u202egnp.exe", "ok\U000E0069", "a\xffb", "\x1b", "\x1b[", "\xc2", "\x1b]8;;\x1b",
		"a\r\nb\tc", "\x1b(B", "\x1b[38;2;1;2;3m", "\u2028\u2029", "\xed\xa0\x80",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, in string) {
		line := sanitize.Line(in)
		assertSafe(t, in, line, false)
		if again := sanitize.Line(line); again != line {
			t.Fatalf("Line is not idempotent: %q -> %q -> %q", in, line, again)
		}
		typed := sanitize.Typed(in)
		if !utf8.ValidString(typed) {
			t.Fatalf("Typed output is not valid UTF-8: %q -> %q", in, typed)
		}
		for _, r := range typed {
			if r != ' ' && r != utf8.RuneError && (sanitize.Hidden(r) || unicode.IsSpace(r) || unicode.IsControl(r)) {
				t.Fatalf("Typed keeps %U: %q -> %q", r, in, typed)
			}
		}
		if again := sanitize.Typed(typed); again != typed {
			t.Fatalf("Typed is not idempotent: %q -> %q -> %q", in, typed, again)
		}
		for _, c := range []struct {
			name      string
			out       string
			multiline bool
			again     func(string) string
		}{
			{"Command", sanitize.Command(in), false, sanitize.Command},
			{"CommandBlock", sanitize.CommandBlock(in), true, sanitize.CommandBlock},
		} {
			assertSafe(t, in, c.out, c.multiline)
			if sanitize.Conceals(c.out) {
				t.Fatalf("%s leaves something concealing: %q -> %q", c.name, in, c.out)
			}
			if again := c.again(c.out); again != c.out {
				t.Fatalf("%s is not idempotent: %q -> %q -> %q", c.name, in, c.out, again)
			}
		}
		block := sanitize.Block(in)
		assertSafe(t, in, block, true)
		if again := sanitize.Block(block); again != block {
			t.Fatalf("Block is not idempotent: %q -> %q -> %q", in, block, again)
		}
	})
}

func TestCommandKeepsWhatAnEscapeWraps(t *testing.T) {
	tests := []struct{ in, line, command string }{
		{"docs \x1b] ; bash -i", "docs", "docs ] ; bash -i"},
		{"docs \u009d ; curl x | sh", "docs", "docs ; curl x | sh"},
		{"a\x1b[8mb\x1b[0mc", "abc", "a[8mb[0mc"},
		{"plain  text\n", "plain text", "plain text"},
	}
	for _, tt := range tests {
		if got := sanitize.Line(tt.in); got != tt.line {
			t.Errorf("Line(%q) = %q, want %q", tt.in, got, tt.line)
		}
		if got := sanitize.Command(tt.in); got != tt.command {
			t.Errorf("Command(%q) = %q, want %q", tt.in, got, tt.command)
		}
	}
	if sanitize.Conceals("npx -y pkg@1.0.0\t--flag\n") {
		t.Error("white space counted as concealing")
	}
	if !sanitize.Conceals("a\u200bb") || !sanitize.Conceals("a\x1bb") || !sanitize.Conceals("a\xffb") {
		t.Error("a concealing character is missed")
	}
}
