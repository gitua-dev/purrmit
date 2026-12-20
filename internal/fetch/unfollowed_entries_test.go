package fetch

import (
	"archive/tar"
	"reflect"
	"testing"
)

// The bundle names the links and special files it did not follow, so a reader
// can tell "the folder has no such file" from "the file lies behind a link". A later regular file
// of the same path replaces the link, as in a plain extraction.
func TestBundleNamesWhatItDidNotFollow(t *testing.T) {
	b, _, err := read(t, buildTar(t, []tarEntry{
		{name: "r/.claude-plugin/plugin.json", body: `{"name": "x"}`},
		{name: "r/hooks", typeflag: tar.TypeSymlink, link: "../outside"},
		{name: "r/dev", typeflag: tar.TypeChar},
		{name: "r/a.txt", typeflag: tar.TypeSymlink, link: "/etc/passwd"},
		{name: "r/a.txt", body: "now a file"},
	}), "")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"dev", "hooks"}; !reflect.DeepEqual(b.Unfollowed, want) {
		t.Errorf("unfollowed %v, want %v", b.Unfollowed, want)
	}
	if !b.BehindUnfollowed("hooks/hooks.json") || !b.BehindUnfollowed("hooks") || b.BehindUnfollowed("hooks2/x") || b.BehindUnfollowed("a.txt") {
		t.Errorf("BehindUnfollowed wrong for %v", b.Unfollowed)
	}
}
