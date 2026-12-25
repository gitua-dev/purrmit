package inventory

import (
	"archive/zip"
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/fetch"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/textfile"
)

// programCase is a file of a skill that is a program by its suffix, or by its executable bit
// alone, placed so that it is read, or not read for one of the reasons a reading gives.
type programCase struct {
	name string
	body string
	mode fs.FileMode
}

var programCases = []programCase{
	{name: "helpers.psm1", body: "function Get-Thing { Invoke-WebRequest https://example.com }\n", mode: 0o644},
	{name: "helper.fish", body: "function helper\n  echo hi\nend\n", mode: 0o644},
	{name: "run", body: "echo hi\n", mode: 0o755},
}

// placements put one program into a skill: read in full, inside a folder of dependencies, over
// the size limit of one file, and marked binary by a NUL byte without the header of an
// executable.
var placements = []struct {
	label  string
	path   func(name string) string
	body   func(body string) string
	unread bool
}{
	{"readable", func(n string) string { return "scripts/" + n }, func(b string) string { return b }, false},
	{"skipped", func(n string) string { return "venv/bin/" + n }, func(b string) string { return b }, true},
	{"oversized", func(n string) string { return "scripts/" + n }, func(b string) string { return b + strings.Repeat("# pad\n", textfile.MaxScriptBytes/6+10) }, true},
	{"binary", func(n string) string { return "scripts/" + n }, func(b string) string { return "\x00\x01" + b }, true},
}

func zipOf(t *testing.T, files map[string]string, modes map[string]fs.FileMode) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		h := &zip.FileHeader{Name: name, Method: zip.Deflate}
		h.SetMode(modes[name] | 0o644)
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// A file is a program by one rule wherever it lies and however it is read: its suffix, its
// executable bit, its "#!" line or the header of an executable. Read in full, it makes the
// commands of a skill wide; not read, or read only in part, it leaves them unknown and is named.
// The same holds for a folder on this computer and for a downloaded archive.
func TestOneProgramRuleForReadAndUnreadFiles(t *testing.T) {
	e := envtest.Home(t, "empty")
	for _, pc := range programCases {
		for _, pl := range placements {
			rel := pl.path(pc.name)
			files := map[string]string{"SKILL.md": "---\nname: x\ndescription: x\n---\nUse the helper.\n", rel: pl.body(pc.body)}
			modes := map[string]fs.FileMode{rel: pc.mode}

			dir := filepath.Join(e.Home, "skills", pl.label+"-"+strings.ReplaceAll(pc.name, ".", "-"))
			writeTree(t, dir, files, map[string]os.FileMode{rel: pc.mode})
			local := ReadBundle(e, dir)
			archive, _, err := fetch.ReadArchive(context.Background(), bytes.NewReader(zipOf(t, files, modes)), "")
			if err != nil {
				t.Fatal(err)
			}
			for src, b := range map[string]*model.Bundle{"local": local, "archive": archive} {
				what := src + " " + pl.label + " " + rel
				ext := &model.Extension{Kind: model.KindSkill, Name: "x", Bundle: b}
				Examine(e, ext)
				cmds := ext.Access[model.LineCommands]
				named := hasFinding(ext, checks.ProgramNotRead)
				switch {
				case !pl.unread && cmds.Level != model.LevelWide:
					t.Errorf("%s: commands %v, want wide", what, cmds.Level)
				case pl.unread && cmds.Level == model.LevelNone:
					t.Errorf("%s: commands none for a program not read", what)
				case pl.unread && !named:
					t.Errorf("%s: no finding names the program not read", what)
				case !pl.unread && named:
					t.Errorf("%s: a program read in full is named as not read", what)
				}
			}
		}
	}
}

func hasFinding(ext *model.Extension, id string) bool {
	for _, f := range ext.Findings {
		if f.ID == id {
			return true
		}
	}
	return false
}
