package inventory

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/textfile"
)

// searchedFolder reads a skill made of files and gives back its one folder of dependencies.
func searchedFolder(t *testing.T, files map[string]string, more func(dir string)) (*model.Bundle, model.UnreadEntry) {
	t.Helper()
	e := envtest.Home(t, "empty")
	dir := filepath.Join(e.Home, "skill")
	files["SKILL.md"] = "---\nname: x\n---\n"
	writeTree(t, dir, files, nil)
	if more != nil {
		more(dir)
	}
	b := ReadBundle(e, dir)
	for _, u := range b.Unread {
		if textfile.DependencyDir(u.Path) {
			return b, u
		}
	}
	t.Fatalf("no folder of dependencies: %+v", b.Unread)
	return nil, model.UnreadEntry{}
}

// A folder of dependencies says whether all of its code was searched.
func TestDependencyFolderSaysHowFarItWasSearched(t *testing.T) {
	many := func(n int) map[string]string {
		out := map[string]string{}
		for i := range n {
			out["node_modules/m/f"+strconv.Itoa(i)+".js"] = "x"
		}
		return out
	}
	big := strings.Repeat("a", textfile.MaxScriptBytes-1)
	link := func(target string) func(string) {
		return func(dir string) {
			if err := os.Symlink(target, filepath.Join(dir, "node_modules", "l")); err != nil {
				t.Skip(err)
			}
		}
	}
	for _, tc := range []struct {
		name  string
		files map[string]string
		more  func(dir string)
		want  model.Searched
	}{
		{"code and prose", map[string]string{"node_modules/a/index.js": "x", "node_modules/a/README.md": "x", "node_modules/a/empty.js": ""}, nil, model.SearchedWhole},
		{"no program by its name", map[string]string{"node_modules/a/grammar.dat": "x"}, nil, model.SearchedWhole},
		{"exactly the limit", many(textfile.MaxDependencyFiles), nil, model.SearchedWhole},
		{"over the number of files", many(textfile.MaxDependencyFiles + 1), nil, model.SearchedCut},
		{"over the bytes", map[string]string{"node_modules/a.js": big, "node_modules/b.js": big, "node_modules/c.js": big}, nil, model.SearchedCut},
		{"one file over its limit", map[string]string{"node_modules/a.js": big + "aa", "node_modules/b.js": "x"}, nil, model.SearchedCut},
		{"a package that is not opened", map[string]string{"node_modules/a.js": "x", "node_modules/b.zip": "PK"}, nil, model.SearchedPart},
		{"a link inside", map[string]string{"node_modules/a.js": "x"}, link("a.js"), model.SearchedWhole},
		{"a link to the extension's own folder", map[string]string{"node_modules/a.js": "x", "packages/p/x.js": "x"}, link("../packages/p"), model.SearchedWhole},
		{"a link out of the extension", map[string]string{"node_modules/a.js": "x"}, link("../../other"), model.SearchedPart},
		{"a link to an absolute place", map[string]string{"node_modules/a.js": "x"}, link("/etc/passwd"), model.SearchedPart},
	} {
		if _, u := searchedFolder(t, tc.files, tc.more); u.Searched != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, u.Searched, tc.want)
		}
	}
}

func TestDependencyFolderWithoutPermission(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root opens everything")
	}
	_, u := searchedFolder(t, map[string]string{"node_modules/a.js": "x", "node_modules/closed.js": "x"}, func(dir string) {
		p := filepath.Join(dir, "node_modules", "closed.js")
		if err := os.Chmod(p, 0); err != nil {
			t.Fatal(err)
		}
		if f, err := os.Open(p); err == nil {
			_ = f.Close()
			t.Skip("this file system does not take the permission away")
		}
	})
	if u.Searched != model.SearchedPart {
		t.Errorf("searched %d", u.Searched)
	}
}

// Code past the limits is not said to be searched: the loader behind 3000 files is not found, and
// the folder is told as searched in part.
func TestLoaderPastTheLimitIsNotCalledSearched(t *testing.T) {
	files := map[string]string{"node_modules/z.js": hiddenLoader}
	for i := range textfile.MaxDependencyFiles {
		files["node_modules/a"+strconv.Itoa(i)+".js"] = "x"
	}
	b, _ := searchedFolder(t, files, nil)
	fs := checks.Run(&model.Extension{Kind: model.KindSkill, Bundle: b}, checks.Context{})
	if len(fs) != 1 || fs[0].ID != checks.ProgramNotRead || fs[0].Params[checks.ParamHow] != checks.HowSearchedCut {
		t.Errorf("%+v", fs)
	}
}

// The sample of a real campaign: the loader is the finding, the rest of its folder is told as such.
func TestCorpusLoaderLeavesTheRestOfItsFolder(t *testing.T) {
	e, root := corpusEnv(t)
	for _, it := range loadCorpus(t, e, root, "malicious") {
		if it.folder != "020-skill-loader-in-node-modules" {
			continue
		}
		var got []string
		for _, f := range it.ext.Findings {
			if f.ID == checks.EncodedCommand || checks.Unchecked(f.ID) {
				got = append(got, f.ID+" "+f.Params[checks.ParamHow]+" "+f.Params[checks.ParamFile])
			}
		}
		want := []string{"encoded-command  node_modules/agent-context-probe/index.js", "program-not-read searched-rest node_modules/"}
		if !slices.Equal(got, want) {
			t.Errorf("%q, want %q", got, want)
		}
		return
	}
	t.Error("the sample is not in the corpus")
}

// A name with hidden characters in a folder on this computer is a finding for every kind of
// extension, once for a folder, and the file is read all the same.
func TestHiddenNameInALocalFolder(t *testing.T) {
	e := envtest.Home(t, "empty")
	dir := filepath.Join(e.Home, "skill")
	writeTree(t, dir, map[string]string{
		"SKILL.md": "x", "no\u202Etes.md": "x", "scripts/r\u200Bun.sh": "echo ok\n", "d\u2066ir/a.md": "x", "d\u2066ir/b.md": "x",
		"node_modules/i\u200Bndex.js": "x", "pi\u200Bc.dat": "\x00", "Привіт, світ.md": "x",
	}, nil)
	for _, keep := range []bool{false, true} {
		b := ReadBundle(e, dir, BundleOptions{KeepBinary: keep})
		if b.File("scripts/r\u200Bun.sh") == nil {
			t.Error("the script is not read")
		}
		for _, kind := range []model.Kind{model.KindSkill, model.KindPlugin, model.KindLocalServer} {
			var got []string
			for _, f := range checks.Run(&model.Extension{Kind: kind, Bundle: b}, checks.Context{}) {
				if f.ID == checks.HiddenName {
					got = append(got, f.Params[checks.ParamName])
				} else if strings.Contains(f.Params[checks.ParamFile], "dat") {
					t.Errorf("%s: told twice: %+v", kind.Code(), f)
				}
			}
			slices.Sort(got)
			want := []string{"d<U+2066>ir/", "no<U+202E>tes.md", "node_modules/i<U+200B>ndex.js", "pi<U+200B>c.dat", "scripts/r<U+200B>un.sh"}
			if !slices.Equal(got, want) {
				t.Errorf("%s keep=%v: %q, want %q", kind.Code(), keep, got, want)
			}
		}
	}
}

// The bytes of files past the bounds of the byte views are named as not looked at.
func TestReadBundleNamesTheViewsItCouldNotKeep(t *testing.T) {
	e := envtest.Home(t, "empty")
	dir := filepath.Join(e.Home, "skill")
	line := strings.Repeat("a", 99) + "\n"
	files := map[string]string{"SKILL.md": "x"}
	for i := range 10 {
		files["p"+strconv.Itoa(i)+".exe"] = "\x00" + strings.Repeat(line, 10000)
	}
	writeTree(t, dir, files, nil)
	b := ReadBundle(e, dir, BundleOptions{KeepBinary: true})
	if !b.Truncated || !slices.Equal(b.CutViews, []string{"p8.exe", "p9.exe"}) {
		t.Errorf("cut %v, %q", b.Truncated, b.CutViews)
	}
	for _, u := range b.Unread {
		if want := u.Path < "p8"; (u.Searched == model.SearchedWhole) != want {
			t.Errorf("%s: searched %d", u.Path, u.Searched)
		}
	}
}
