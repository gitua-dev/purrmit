package fetch

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/model"
)

// An archive gives the code of its folders of dependencies apart from the files of the
// extension, with paths relative to the sub-folder; a later entry of the same name replaces it.
func TestArchiveKeepsDependencyCodeApart(t *testing.T) {
	tarball := buildTar(t, []tarEntry{
		{name: "r/skills/a/SKILL.md", body: "x"},
		{name: "r/skills/a/node_modules/m/index.js", body: "first"},
		{name: "r/skills/a/node_modules/m/index.js", body: "second"},
		{name: "r/skills/a/node_modules/m/README.md", body: "prose"},
		{name: "r/skills/b/node_modules/m/index.js", body: "other"},
	})
	b, _, err := read(t, tarball, "skills/a")
	if err != nil {
		t.Fatal(err)
	}
	check := func(b *model.Bundle) {
		t.Helper()
		if len(b.Files) != 1 || len(b.Unread) != 1 || b.Unread[0].Reason != model.UnreadSkippedFolder {
			t.Errorf("files %v, unread %+v", bundlePaths(b), b.Unread)
		}
		if len(b.Dependencies) != 1 || b.Dependencies[0].Path != "node_modules/m/index.js" || string(b.Dependencies[0].Data) != "second" {
			t.Errorf("dependencies %+v", b.Dependencies)
		}
	}
	check(b)
	zipped := buildZip(t, []zipEntry{{name: "SKILL.md", body: "x"}, {name: "node_modules/m/index.js", body: "second"}})
	b, _, err = ReadArchive(ctxBG, strings.NewReader(string(zipped)), "", ArchiveOptions{KeepBinary: true})
	if err != nil {
		t.Fatal(err)
	}
	check(b)
}
