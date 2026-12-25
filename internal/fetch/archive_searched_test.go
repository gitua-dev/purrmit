package fetch

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/textfile"
)

func entryAt(t *testing.T, b *model.Bundle, p string) model.UnreadEntry {
	t.Helper()
	for _, u := range b.Unread {
		if u.Path == p {
			return u
		}
	}
	t.Fatalf("no entry %s: %+v", p, b.Unread)
	return model.UnreadEntry{}
}

// A folder of dependencies of an archive says whether all of its code was searched, the way a
// folder on this computer does.
func TestArchiveDependencyFolderSaysHowFarItWasSearched(t *testing.T) {
	many := func(n int) []tarEntry {
		var out []tarEntry
		for i := range n {
			out = append(out, tarEntry{name: "r/node_modules/m/f" + strconv.Itoa(i) + ".js", body: "x"})
		}
		return out
	}
	big := strings.Repeat("a", textfile.MaxScriptBytes-1)
	at := func(name, body string) tarEntry { return tarEntry{name: "r/node_modules/" + name, body: body} }
	for _, tc := range []struct {
		name    string
		entries []tarEntry
		want    model.Searched
	}{
		{"code and prose", []tarEntry{at("a.js", "x"), at("README.md", "x"), at("empty.js", "")}, model.SearchedWhole},
		{"exactly the limit", many(textfile.MaxDependencyFiles), model.SearchedWhole},
		{"over the number of files", many(textfile.MaxDependencyFiles + 1), model.SearchedCut},
		{"over the bytes", []tarEntry{at("a.js", big), at("b.js", big), at("c.js", big), at("d.js", "x")}, model.SearchedCut},
		{"one file over its limit", []tarEntry{at("a.js", big+"aa"), at("b.js", "x")}, model.SearchedCut},
		{"a package that is not opened", []tarEntry{at("a.js", "x"), at("b.zip", "PK")}, model.SearchedPart},
	} {
		b, _, err := read(t, buildTar(t, append([]tarEntry{{name: "r/SKILL.md", body: "x"}}, tc.entries...)), "")
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if u := entryAt(t, b, "node_modules/"); u.Searched != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, u.Searched, tc.want)
		}
	}
}

// A font over the size limit of one file is known by its head: the reading is not cut there. A
// program over it is searched in part, and is.
func TestArchiveBigMediaCutsNothing(t *testing.T) {
	font, err := os.ReadFile(filepath.Join("..", "..", "tests", "fixtures", "media", "kenpixel.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	pad := strings.Repeat("\x00", textfile.MaxOtherBytes)
	b, _, err := read(t, buildTar(t, []tarEntry{{name: "r/a.ttf", body: string(font) + pad}, {name: "r/index.js", body: "x"}}), "")
	if err != nil {
		t.Fatal(err)
	}
	if u := entryAt(t, b, "a.ttf"); !u.Inert || b.Truncated || b.UnreadCouldChange() {
		t.Errorf("a font: %+v, cut %v", u, b.Truncated)
	}
	b, _, err = read(t, buildTar(t, []tarEntry{{name: "r/tool", body: "MZ" + pad}, {name: "r/index.js", body: "x"}}), "")
	if err != nil {
		t.Fatal(err)
	}
	if u := entryAt(t, b, "tool"); u.Inert || u.Searched != model.SearchedCut || !b.Truncated {
		t.Errorf("a program: %+v, cut %v", u, b.Truncated)
	}
}

// The bytes of files past the bounds of the byte views are named as not looked at.
func TestArchiveNamesTheViewsItCouldNotKeep(t *testing.T) {
	body := "\x00" + strings.Repeat(strings.Repeat("a", 99)+"\n", 10000)
	entries := []tarEntry{{name: "r/SKILL.md", body: "x"}}
	for i := range 10 {
		entries = append(entries, tarEntry{name: "r/p" + strconv.Itoa(i) + ".exe", body: body})
	}
	b, _, err := read(t, buildTar(t, entries), "")
	if err != nil {
		t.Fatal(err)
	}
	if !b.Truncated || !slices.Equal(b.CutViews, []string{"p8.exe", "p9.exe"}) || entryAt(t, b, "p9.exe").Searched != model.SearchedNone {
		t.Errorf("cut %v, %q, %+v", b.Truncated, b.CutViews, entryAt(t, b, "p9.exe"))
	}
}
