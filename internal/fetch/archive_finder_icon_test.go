package fetch

import (
	"archive/tar"
	"slices"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/model"
)

func archiveFindings(b *model.Bundle) []string {
	var out []string
	for _, f := range checks.Run(&model.Extension{Kind: model.KindSkill, Bundle: b}, checks.Context{}) {
		out = append(out, f.ID+" "+f.Params[checks.ParamName]+f.Params[checks.ParamFile])
	}
	return out
}

func hidesName(findings []string) bool {
	return slices.ContainsFunc(findings, func(s string) bool { return strings.HasPrefix(s, checks.HiddenName) })
}

// The empty "Icon" file with a carriage return that macOS writes for a folder's icon is nothing
// in an archive too; with content in it, it is a file not read.
func TestFinderIconInAnArchive(t *testing.T) {
	const skill = "---\nname: x\n---\n"
	for _, tc := range []struct {
		body    string
		unread  int
		program bool
		id      string
	}{
		{body: ""},
		{body: "words\n", unread: 1, id: checks.FileNotRead},
		{body: "#!/bin/sh\n", unread: 1, program: true, id: checks.ProgramNotRead},
		{body: "\x00\x01\x02", unread: 1, id: checks.FileNotRead},
	} {
		tarData := buildTar(t, []tarEntry{{name: "r/SKILL.md", body: skill}, {name: "r/Icon\r", body: tc.body}, {name: "r/a/Icon\r", body: tc.body}})
		zipData := buildZip(t, []zipEntry{{name: "SKILL.md", body: skill}, {name: "Icon\r", body: tc.body}, {name: "a/Icon\r", body: tc.body}})
		for kind, data := range map[string][]byte{"tar": tarData, "zip": zipData} {
			for _, keep := range []bool{false, true} {
				b, _, err := ReadArchive(ctxBG, strings.NewReader(string(data)), "", ArchiveOptions{KeepBinary: keep})
				if err != nil {
					t.Fatal(err)
				}
				if len(b.Files) != 1 || len(b.Binary) != 0 || len(b.Unread) != 2*tc.unread {
					t.Errorf("%s %q keep=%v: files %v, unread %+v", kind, tc.body, keep, bundlePaths(b), b.Unread)
					continue
				}
				for _, u := range b.Unread {
					if u.Reason == model.UnreadHiddenName || u.Inert || u.Program != tc.program {
						t.Errorf("%s %q: %+v", kind, tc.body, u)
					}
				}
				got := archiveFindings(b)
				if hidesName(got) || tc.id != "" && !slices.ContainsFunc(got, func(s string) bool { return strings.HasPrefix(s, tc.id+" ") }) {
					t.Errorf("%s %q: findings %q", kind, tc.body, got)
				}
			}
		}
	}
}

// Only that one name of a regular file is exempt.
func TestOtherNamesLikeTheFinderIconInAnArchive(t *testing.T) {
	for _, name := range []string{"Icon\r.md", "Icon\r\r", "icon\r", "Icon\n", "Icons\r", "Icon\r/inside.txt", "x\r/Icon\r"} {
		data := buildTar(t, []tarEntry{{name: "r/SKILL.md", body: "x"}, {name: "r/" + name, body: ""}})
		b, _, err := ReadArchive(ctxBG, strings.NewReader(string(data)), "")
		if err != nil {
			t.Fatal(err)
		}
		if got := archiveFindings(b); !hidesName(got) {
			t.Errorf("%q: findings %q", name, got)
		}
	}
	data := buildTar(t, []tarEntry{{name: "r/SKILL.md", body: "x"}, {name: "r/Icon\r", typeflag: tar.TypeSymlink, link: "SKILL.md"}})
	b, _, err := ReadArchive(ctxBG, strings.NewReader(string(data)), "")
	if err != nil {
		t.Fatal(err)
	}
	if got := archiveFindings(b); !hidesName(got) {
		t.Errorf("a link: findings %q", got)
	}
}
