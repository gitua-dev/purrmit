package skillpath

import "testing"

func TestProblem(t *testing.T) {
	for _, tc := range []struct {
		name  string
		paths []string
		want  string
	}{
		{"empty bundle", nil, ""},
		{"shared folder", []string{"a/b/one.md", "a/b/two.txt", "a/c/dots.in.name"}, ""},
		{"distinct Unicode", []string{"café/Їжак.md", "café/資料.md", "cafe.txt"}, ""},
		{"case", []string{"README.md", "readme.md"}, "collision"},
		{"Unicode simple fold", []string{"S.md", "ſ.md"}, "collision"},
		{"Turkish dotless i", []string{"ı.md"}, "unicode"},
		{"Turkish dotted I", []string{"İ.md"}, "unicode"},
		{"canonical equivalents", []string{"café.md", "cafe\u0301.md"}, "unicode"},
		{"canonical ancestor", []string{"café/x", "cafe\u0301/y"}, "unicode"},
		{"case in ancestor", []string{"A/x", "a/y"}, "collision"},
		{"identical path", []string{"a/b", "a/b"}, "collision"},
		{"reserved CON", []string{"con.txt"}, "reserved"},
		{"reserved PRN", []string{"docs/pRn/index"}, "reserved"},
		{"reserved AUX", []string{"AUX/readme.md"}, "reserved"},
		{"reserved NUL", []string{"Nul.md"}, "reserved"},
		{"reserved COM", []string{"a/com1.txt"}, "reserved"},
		{"reserved LPT", []string{"LPT9"}, "reserved"},
		{"reserved superscript", []string{"LPT\u00b3.md"}, "reserved"},
		{"similar to reserved", []string{"com0", "LPT10", "console.md"}, ""},
		{"trailing dot", []string{"a./b"}, "segment"},
		{"trailing space", []string{"a/b "}, "segment"},
		{"file before folder", []string{"a", "a/b"}, "collision"},
		{"folder before file", []string{"a/b", "a"}, "collision"},
		{"empty path", []string{""}, "segment"},
		{"empty segment", []string{"a//b"}, "segment"},
		{"absolute", []string{"/a"}, "segment"},
		{"trailing slash", []string{"a/"}, "segment"},
		{"dot", []string{"a/./b"}, "segment"},
		{"dotdot", []string{"a/../b"}, "segment"},
		{"backslash", []string{`a\b`}, "segment"},
		{"stream", []string{"a/b:stream"}, "segment"},
		{"Windows punctuation", []string{"a/b?.md"}, "segment"},
		{"control", []string{"a/b\x00"}, "segment"},
		{"Unicode control", []string{"a/\u0085b"}, "segment"},
		{"soft hyphen", []string{"a/\u00adb"}, "unicode"},
		{"invalid UTF-8", []string{"a/\xff"}, "unicode"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Problem(tc.paths); got != tc.want {
				t.Errorf("Problem(%q) = %q, want %q", tc.paths, got, tc.want)
			}
		})
	}
}

func FuzzProblem(f *testing.F) {
	f.Add("A/x", "a/y")
	f.Add("café.md", "cafe\u0301.md")
	f.Add("abc.txt", "folder/name.txt")
	f.Fuzz(func(t *testing.T, first, second string) {
		_ = Problem([]string{first, second})
		if got := Problem([]string{first}); got == "collision" {
			t.Fatalf("one path %q collides with itself", first)
		}
	})
}
