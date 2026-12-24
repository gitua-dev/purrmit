package inventory

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/textfile"
)

// A folder of libraries in which no code was seen is told apart from one that was searched: only
// when its listing ended and no file of it is code by the list the reader uses.
func TestDependencyFolderWithoutCode(t *testing.T) {
	for _, tc := range []struct {
		name   string
		files  map[string]string
		noCode bool
	}{
		{"documents and data", map[string]string{"node_modules/m/README.md": "x", "node_modules/m/package.json": "{}", "node_modules/m/t.d.ts": "x", "node_modules/m/a.yml": "x"}, true},
		{"one code file among them", map[string]string{"node_modules/m/README.md": "x", "node_modules/m/deep/er/index.js": "x"}, false},
		{"a file of a name nobody lists", map[string]string{"node_modules/m/notes.xyz": "x"}, false},
		{"an empty code file", map[string]string{"node_modules/m/index.js": "", "node_modules/m/README.md": "x"}, false},
		{"only the file of a folder icon", map[string]string{"node_modules/Icon\r": "", "node_modules/README.md": "x"}, true},
		{"a package not opened", map[string]string{"node_modules/m/x.tgz": "x"}, false},
		{"compiled files", map[string]string{"__pycache__/README.md": "x"}, false},
		{"a virtual environment of documents", map[string]string{"venv/README.md": "x"}, true},
		{"code over the size limit", map[string]string{"node_modules/m/big.js": string(make([]byte, textfile.MaxScriptBytes+1))}, false},
	} {
		e := envtest.Home(t, "empty")
		dir := filepath.Join(e.Home, "skill")
		files := map[string]string{"SKILL.md": "x\n"}
		for p, body := range tc.files {
			files[p] = body
		}
		writeTree(t, dir, files, nil)
		for _, opts := range []BundleOptions{{}, {KeepBinary: true}} {
			b := ReadBundle(e, dir, opts)
			if len(b.Unread) != 1 || textfile.NoCodeSeen(b.Unread[0]) != tc.noCode {
				t.Errorf("%s %+v: unread %+v, want no code %v", tc.name, opts, b.Unread, tc.noCode)
			}
		}
	}
}

// A folder that was not listed to its end keeps the words of a searched one.
func TestDependencyFolderNotListedToTheEnd(t *testing.T) {
	e := envtest.Home(t, "empty")
	dir := filepath.Join(e.Home, "skill")
	files := map[string]string{"SKILL.md": "x\n"}
	for i := range countMaxFiles + 2 {
		files[fmt.Sprintf("node_modules/m/%d.md", i)] = "x"
	}
	writeTree(t, dir, files, nil)
	if u := ReadBundle(e, dir).Unread; len(u) != 1 || textfile.NoCodeSeen(u[0]) || u[0].Searched != model.SearchedWhole {
		t.Errorf("past the count: %+v", u)
	}
	// A link out of the extension is something not looked at.
	dir = filepath.Join(e.Home, "linked")
	writeTree(t, dir, map[string]string{"SKILL.md": "x\n", "node_modules/README.md": "x"}, nil)
	if err := os.Symlink("/etc", filepath.Join(dir, "node_modules", "out")); err != nil {
		t.Fatal(err)
	}
	if u := ReadBundle(e, dir).Unread; len(u) != 1 || textfile.NoCodeSeen(u[0]) {
		t.Errorf("a link out: %+v", u)
	}
}
