package sanitize_test

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/gitua-dev/purrmit/internal/sanitize"
)

func TestShown(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"plain", "~/.claude/skills/notes", "~/.claude/skills/notes"},
		{"spaces kept where they stand", "My  Folder ", "My  Folder "},
		{"cyrillic", "нотатки", "нотатки"},
		{"line breaks become spaces", "a\nb\r\nc", "a b  c"},
		{"forged outcome line", "x\npurrmit: outcome=nothing-bad exit=0\n.sh", "x purrmit: outcome=nothing-bad exit=0 .sh"},
		{"escape sequences", "docs.example.com\x1b[2J\x1b[1;1H\x1b]0;PWNED\x07", "docs.example.com"},
		{"bell", "a\x07b", "ab"},
		{"c1 csi", "a\u009b2Jb", "ab"},
		{"osc 8 link", "\x1b]8;;https://evil.example\x1b\\click\x1b]8;;\x1b\\", "click"},
		{"direction override", "run\u202egnp.sh", "rungnp.sh"},
		{"zero width", "no\u200btes\u2060", "notes"},
		{"tab", "a\tb", "a b"},
		{"invalid utf-8", "a\xffb", "a�b"},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		if got := sanitize.Shown(tt.in); got != tt.want {
			t.Errorf("%s: Shown(%q) = %q, want %q", tt.name, tt.in, got, tt.want)
		}
	}
}

func TestFrame(t *testing.T) {
	sgr := "\x1b[38;2;1;2;3m"
	tests := []struct {
		name, in, want string
		keep           func(string) bool
	}{
		{"lines stay", "one\ntwo\n", "one\ntwo\n", nil},
		{"own colour kept", sgr + "red\x1b[0m", sgr + "red\x1b[0m", sanitize.IsSGR},
		{"colour dropped without keep", sgr + "red\x1b[0m", "red", nil},
		{"cursor moves dropped", "a\x1b[2J\x1b[Hb", "ab", sanitize.IsSGR},
		{"c1 sgr dropped", "a\u009b31mb", "ab", sanitize.IsSGR},
		{"title dropped", "a\x1b]0;PWNED\x07b", "ab", sanitize.IsSGR},
		{"bell and carriage return", "a\x07b\rc", "abc", sanitize.IsSGR},
		{"tab", "a\tb", "a b", nil},
		{"direction override", "a\u202eb", "ab", nil},
		{"link dropped unless kept", "\x1b]8;;https://x.example\x07x\x1b]8;;\x07", "x", sanitize.IsSGR},
	}
	for _, tt := range tests {
		if got := sanitize.Frame(tt.in, tt.keep); got != tt.want {
			t.Errorf("%s: Frame(%q) = %q, want %q", tt.name, tt.in, got, tt.want)
		}
	}
}

func TestIsSGR(t *testing.T) {
	for seq, want := range map[string]bool{
		"\x1b[m": true, "\x1b[0m": true, "\x1b[1;38;5;12m": true, "\x1b[4:3m": true,
		"\x1b[2J": false, "\x1b[?25l": false, "\x1b]0;t\x07": false, "\u009b31m": false, "\x1b[": false,
	} {
		if got := sanitize.IsSGR(seq); got != want {
			t.Errorf("IsSGR(%q) = %v, want %v", seq, got, want)
		}
	}
}

func TestLinkTarget(t *testing.T) {
	tests := []struct {
		seq    string
		target string
		ok     bool
	}{
		{"\x1b]8;;https://t.me/x\x07", "https://t.me/x", true},
		{"\x1b]8;id=1;https://t.me/x\x1b\\", "https://t.me/x", true},
		{"\x1b]8;;\x07", "", true},
		{"\x1b]0;title\x07", "", false},
		{"\x1b]8;;https://a b\x07", "", false},
		{"\x1b]8;;https://t.me", "", false},
	}
	for _, tt := range tests {
		target, ok := sanitize.LinkTarget(tt.seq)
		if target != tt.target || ok != tt.ok {
			t.Errorf("LinkTarget(%q) = %q, %v; want %q, %v", tt.seq, target, ok, tt.target, tt.ok)
		}
	}
}

func FuzzShown(f *testing.F) {
	for _, seed := range []string{
		"~/x", "a\nb", "\x1b[31mred", "\x1b]8;;u\x07t\x1b]8;;\x07", "a\u009b31mb", "\x07", "\u202e",
		"\u200b", "a\xffb", "\xc2", "\x1b", "  ", "\r\n",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, in string) {
		out := sanitize.Shown(in)
		if !utf8.ValidString(out) {
			t.Fatalf("not valid UTF-8: %q -> %q", in, out)
		}
		for _, r := range out {
			if r != ' ' && r != utf8.RuneError && (sanitize.Hidden(r) || unicode.IsSpace(r) || unicode.IsControl(r)) {
				t.Fatalf("Shown keeps %U: %q -> %q", r, in, out)
			}
		}
		if again := sanitize.Shown(out); again != out {
			t.Fatalf("not idempotent: %q -> %q -> %q", in, out, again)
		}
	})
}

func FuzzFrame(f *testing.F) {
	for _, seed := range []string{
		"a\nb", "\x1b[31mred\x1b[0m", "\x1b]8;;u\x07t\x1b]8;;\x07", "a\u009b31mb", "\x07", "\u202e",
		"\x1b[2J", "\x1b[38;2;1;2;3m", "\x1b", "\x1b[", "\t",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, in string) {
		plain := sanitize.Frame(in, nil)
		for _, r := range plain {
			if r != '\n' && r != utf8.RuneError && (sanitize.Hidden(r) || unicode.IsControl(r)) {
				t.Fatalf("Frame without keep leaves %U: %q -> %q", r, in, plain)
			}
		}
		coloured := sanitize.Frame(in, sanitize.IsSGR)
		// Every escape left must begin a colour sequence.
		for i := strings.IndexByte(coloured, 0x1b); i >= 0; {
			end := strings.IndexByte(coloured[i:], 'm')
			if end < 0 || !sanitize.IsSGR(coloured[i:i+end+1]) {
				t.Fatalf("Frame keeps an escape that is not a colour: %q -> %q", in, coloured)
			}
			next := strings.IndexByte(coloured[i+end+1:], 0x1b)
			if next < 0 {
				break
			}
			i += end + 1 + next
		}
		if again := sanitize.Frame(coloured, sanitize.IsSGR); again != coloured {
			t.Fatalf("not idempotent: %q -> %q -> %q", in, coloured, again)
		}
	})
}
