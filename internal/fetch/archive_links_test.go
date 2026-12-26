package fetch

import (
	"archive/tar"
	"io/fs"
	"reflect"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/model"
)

// The targets of symbolic links are kept as written, whatever they point at; the links stay what
// they are, unread and not followed. Hard links and special files have no target.
func TestArchiveKeepsTheTargetsOfSymbolicLinks(t *testing.T) {
	longest, tooLong := strings.Repeat("x", maxLinkTarget), strings.Repeat("x", maxLinkTarget+1)
	want := map[string]string{
		"CLAUDE.md": "AGENTS.md", "d/up": "../../out", "d/abs": "/etc/passwd", "d/dots": "./a//b/../c/", "d/win": `..\x`,
		"d/odd": "a\x1b[31m\u202eb", "d/longest": longest,
	}
	entries := []tarEntry{
		{name: "r/AGENTS.md", body: "text"},
		{name: "r/d/hard", typeflag: tar.TypeLink, link: "r/AGENTS.md"}, {name: "r/d/pipe", typeflag: tar.TypeFifo},
		{name: "r/d/too-long", typeflag: tar.TypeSymlink, link: tooLong},
		{name: "r/../out", typeflag: tar.TypeSymlink, link: "x"},
		// The last entry of a path decides: a file after a link, a link after a link.
		{name: "r/d/file", typeflag: tar.TypeSymlink, link: "x"}, {name: "r/d/file", body: "a file"},
		{name: "r/CLAUDE.md", typeflag: tar.TypeSymlink, link: "older"},
	}
	for name, target := range want {
		entries = append(entries, tarEntry{name: "r/" + name, typeflag: tar.TypeSymlink, link: target})
	}
	data := buildTar(t, entries)
	b, info, err := read(t, data, "")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(b.Links, want) {
		t.Errorf("links %.600q", b.Links)
	}
	unread := unreadOf(b)
	for _, n := range []string{"CLAUDE.md", "d/up", "d/hard", "d/pipe", "d/too-long", "d/longest"} {
		if unread[n] != model.UnreadLink || !contains(b.Unfollowed, n) || b.File(n) != nil {
			t.Errorf("%s: %v, unfollowed %v", n, unread[n], b.Unfollowed)
		}
	}
	if b.File("d/file") == nil || info.SkippedLinks != len(want)+5 {
		t.Errorf("files %v, %d links", bundlePaths(b), info.SkippedLinks)
	}
	// Narrowed to a folder: its own links only, with paths from it and the targets unchanged.
	delete(want, "CLAUDE.md")
	inside := map[string]string{}
	for n, target := range want {
		inside[strings.TrimPrefix(n, "d/")] = target
	}
	if b, _, err = read(t, data, "d"); err != nil || !reflect.DeepEqual(b.Links, inside) {
		t.Errorf("%v, links in the folder %.600q", err, b.Links)
	}
	if b, _, err = read(t, buildTar(t, entries[:3]), ""); err != nil || b.Links != nil {
		t.Errorf("%v, links without a symbolic link %v", err, b.Links)
	}
}

func TestZipKeepsTheTargetsOfSymbolicLinks(t *testing.T) {
	data := zipOf(t, []repoFile{
		{path: "p/a", body: "../b", mode: fs.ModeSymlink}, {path: "p/empty", mode: fs.ModeSymlink},
		{path: "p/long", body: strings.Repeat("x", maxLinkTarget+1), mode: fs.ModeSymlink}, {path: "b", body: "text"},
	})
	b, _, err := read(t, data, "")
	if err != nil || !reflect.DeepEqual(b.Links, map[string]string{"p/a": "../b"}) || !reflect.DeepEqual(b.Unfollowed, []string{"p/a", "p/empty", "p/long"}) {
		t.Errorf("%v %.300q %v", err, b.Links, b.Unfollowed)
	}
}
