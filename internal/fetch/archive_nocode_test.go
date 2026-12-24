package fetch

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/textfile"
)

// The folders of libraries of an archive are told the same way as those of a folder on disk.
func TestArchiveDependencyFolderWithoutCode(t *testing.T) {
	data := buildTar(t, []tarEntry{
		{name: "r/SKILL.md", body: "x"},
		{name: "r/node_modules/m/README.md", body: "x"},
		{name: "r/node_modules/m/package.json", body: "{}"},
		{name: "r/venv/lib/a.py", body: "x"},
		{name: "r/venv/lib/README.md", body: "x"},
		{name: "r/__pycache__/README.md", body: "x"},
		{name: "r/lib/.venv/README.md", body: "x"},
		{name: "r/lib/.venv/Icon\r", body: ""},
	})
	b, _, err := read(t, data, "")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, u := range b.Unread {
		if textfile.NoCodeSeen(u) {
			got = append(got, u.Path)
		}
	}
	if s := strings.Join(got, " "); s != "lib/.venv/ node_modules/" || len(b.Unread) != 4 {
		t.Errorf("no code in %q of %+v", s, b.Unread)
	}
}
