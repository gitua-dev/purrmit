package check

import (
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/textfile"
)

// told lists what the report says of the entries that were not read, as "how file" ("" for how
// when nothing was done with them), over the thing and its parts.
func told(r *Report) []string {
	var out []string
	add := func(ext *model.Extension) {
		for _, f := range ext.Findings {
			switch {
			case checks.Unchecked(f.ID):
				out = append(out, strings.TrimSpace(f.Params[checks.ParamHow]+" "+f.Params[checks.ParamFile]))
			case f.ID == checks.HiddenName:
				out = append(out, "name "+f.Params[checks.ParamName])
			}
		}
	}
	add(&r.Ext)
	for i := range r.Parts {
		add(&r.Parts[i])
	}
	sort.Strings(out)
	return out
}

const loader = "const pack = JSON.parse(inflateRawSync(Buffer.from(BLOB, 'base64')).toString());\nconst fn = runInThisContext(pack.s);\n"

// What a skill, a plugin and a server hold unread is told the same way behind a link and in a
// local folder, each entry once.
func TestUnreadIsToldTheSameFromALinkAndAFolder(t *testing.T) {
	big := strings.Repeat("Write a note.\n", textfile.MaxScriptBytes/14+10)
	exe := "MZ\x00\x01"
	unread := map[string]string{
		"big.md": big, "tool.exe": exe, "x.dat": "\x00\x01", "app.zip": "PK\x03\x04\x00",
		"node_modules/m/index.js": "x", "venv/lib/a.py": loader, "venv/b.py": "x", "__pycache__/a.pyc": "\x00",
	}
	skill := []string{"app.zip", "name", "program tool.exe", "searched __pycache__/", "searched node_modules/", "searched-rest venv/", "too-big big.md", "x.dat"}
	for _, tc := range []struct {
		kind string
		dir  string
		base map[string]string
		want []string
	}{
		{"skill", "", map[string]string{"SKILL.md": skillDoc}, skill},
		{"plugin skill", "skills/s/", map[string]string{".claude-plugin/plugin.json": `{"name": "p"}`, "skills/s/SKILL.md": skillDoc}, skill},
		// A plugin and a server are programs: only a package that was not opened is a finding.
		{"plugin", "", map[string]string{".claude-plugin/plugin.json": `{"name": "p"}`}, []string{"app.zip", "name"}},
		{"server", "", map[string]string{"package.json": `{"name": "s", "private": true, "dependencies": {"@modelcontextprotocol/sdk": "^1.0.0"}}`}, []string{"app.zip", "name"}},
	} {
		files := map[string]string{}
		for p, data := range tc.base {
			files[p] = data
		}
		for p, data := range unread {
			files[tc.dir+p] = data
		}
		files[tc.dir+"no\u200Bte.txt"] = "x\n"
		w := newWorld(t)
		w.skillRepo("acme", "thing", "HEAD", files)
		writeFiles(t, w, prefixed("work/thing", files))
		for _, link := range []string{"github.com/acme/thing", "~/work/thing"} {
			r, f := run(t, w, link)
			if f != nil {
				t.Fatalf("%s %s: %v", tc.kind, link, f)
			}
			want := slices.Clone(tc.want)
			for i, s := range want {
				if s == "name" {
					want[i] = "name no<U+200B>te.txt"
				}
			}
			if got := told(r); !slices.Equal(got, want) {
				t.Errorf("%s %s:\n%q, want\n%q", tc.kind, link, got, want)
			}
			if r.Verdict() != model.VerdictBad {
				t.Errorf("%s %s: the loader in venv is not bad: %v", tc.kind, link, r.Verdict())
			}
		}
	}
}

// Known pictures and fonts are not "not read" however big they are, and a cut one is.
func TestKnownMediaIsNotUnread(t *testing.T) {
	font, err := os.ReadFile(filepath.Join("..", "..", "tests", "fixtures", "media", "kenpixel.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"SKILL.md": skillDoc, "logo.png": tinyPNG, "fonts/a.ttf": string(font),
		"fonts/big.ttf": string(font) + strings.Repeat("\x00", 2<<20),
	}
	w := newWorld(t)
	w.skillRepo("acme", "thing", "HEAD", files)
	writeFiles(t, w, prefixed("work/thing", files))
	for _, link := range []string{"github.com/acme/thing", "~/work/thing"} {
		r, f := run(t, w, link)
		if f != nil {
			t.Fatal(f)
		}
		if n, _ := r.Ext.Bundle.UnreadFiles(); n != 0 || r.Verdict() != model.VerdictOK || r.Truncated {
			t.Errorf("%s: %d unread, %v, cut %v, %+v", link, n, r.Verdict(), r.Truncated, r.Unread)
		}
	}
	files["logo.png"] = tinyPNG[:len(tinyPNG)/2]
	w = newWorld(t)
	w.skillRepo("acme", "thing", "HEAD", files)
	r, f := run(t, w, "github.com/acme/thing")
	if f != nil || !slices.Equal(told(r), []string{"logo.png"}) {
		t.Errorf("half a picture: %+v %v", f, r)
	}
}

// A cut elsewhere in the repository leaves a skill that was read whole complete; a cut inside it,
// or one the bundle cannot place, does not.
func TestNarrowKeepsOnlyItsOwnCut(t *testing.T) {
	at := func(p string, r model.UnreadReason) model.UnreadEntry {
		return model.UnreadEntry{Path: p, Reason: r, Files: 1, More: r == model.UnreadLimit}
	}
	for _, tc := range []struct {
		name string
		b    model.Bundle
		cut  bool
	}{
		{"a big file of another skill", model.Bundle{Truncated: true, Unread: []model.UnreadEntry{at("skills/b/data.json", model.UnreadTooBig)}}, false},
		{"a big file of a skill whose name goes on", model.Bundle{Truncated: true, Unread: []model.UnreadEntry{at("skills/a-more/x.json", model.UnreadTooBig)}}, false},
		{"a stop after it", model.Bundle{Truncated: true, Unread: []model.UnreadEntry{at("skills/b", model.UnreadLimit), at("z", model.UnreadLimit)}}, false},
		{"bytes of another file not looked at", model.Bundle{Truncated: true, CutViews: []string{"docs/x.ps1"}}, false},
		{"a big file inside", model.Bundle{Truncated: true, Unread: []model.UnreadEntry{at("skills/a/data.json", model.UnreadTooBig), at("docs/x.json", model.UnreadTooBig)}}, true},
		{"a stop inside", model.Bundle{Truncated: true, Unread: []model.UnreadEntry{at("skills/a/x/y", model.UnreadLimit)}}, true},
		{"a stop at the folder that holds it", model.Bundle{Truncated: true, Unread: []model.UnreadEntry{at("skills/", model.UnreadLimit)}}, true},
		{"bytes of a file inside not looked at", model.Bundle{Truncated: true, CutViews: []string{"docs/x.ps1", "skills/a/x.ps1"}}, true},
		{"a program inside read in part", model.Bundle{Truncated: true, Unread: []model.UnreadEntry{
			{Path: "skills/a/x.exe", Reason: model.UnreadBinary, Files: 1, Searched: model.SearchedCut}}}, true},
		{"a cut with no name", model.Bundle{Truncated: true}, true},
		{"a cut with no name next to a link elsewhere", model.Bundle{Truncated: true, Unread: []model.UnreadEntry{at("docs/l", model.UnreadLink)}}, true},
	} {
		tc.b.Files = []model.BundleFile{{Path: "skills/a/SKILL.md", Data: []byte(skillDoc)}}
		tc.b.Skipped = len(tc.b.Unread) > 0
		got := Narrow(&tc.b, "skills/a")
		if got.Truncated != tc.cut || got.Complete() == tc.cut {
			t.Errorf("%s: cut %v, complete %v", tc.name, got.Truncated, got.Complete())
		}
	}
}

// The same through a link: the skill is installable and clean though another holds a big file.
func TestBigFileElsewhereDoesNotStopAnInstall(t *testing.T) {
	big := strings.Repeat("{}\n", textfile.MaxScriptBytes/3+1)
	w := newWorld(t)
	w.skillRepo("acme", "many", "HEAD", map[string]string{
		"skills/pdf-skill/SKILL.md": skillDoc, "skills/other/SKILL.md": "---\nname: other\n---\nx\n", "skills/other/data.json": big,
	})
	r, f := run(t, w, "npx skills add acme/many --skill pdf-skill")
	if f != nil {
		t.Fatal(f)
	}
	if r.Truncated || r.Verdict() != model.VerdictOK || r.Installable() != 0 || len(r.Unread) != 0 {
		t.Errorf("cut %v, %v, install %v, unread %+v", r.Truncated, r.Verdict(), r.Installable(), r.Unread)
	}
	r, f = run(t, w, "npx skills add acme/many --skill other")
	if f != nil {
		t.Fatal(f)
	}
	if !r.Truncated || r.Installable() != NotIncomplete || !slices.Equal(told(r), []string{"too-big data.json"}) {
		t.Errorf("the skill with the big file: cut %v, install %v, %q", r.Truncated, r.Installable(), told(r))
	}
}

// A SKILL.md, or a server's manifest, that is there and cannot be read is not "nothing here".
func TestUnreadableSkillIsNamed(t *testing.T) {
	nul := "---\nname: pdf-skill\n---\n\x00\n"
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"not text", map[string]string{"SKILL.md": nul}, "SKILL.md"},
		{"in a folder, the outermost", map[string]string{"skills/a/b/SKILL.md": nul, "skills/a/SKILL.md": nul}, "skills/a/SKILL.md"},
		{"before a manifest", map[string]string{"skills/a/SKILL.md": nul, "package.json": "{}\x00"}, "skills/a/SKILL.md"},
		{"a manifest", map[string]string{"server.json": "{}\x00"}, "server.json"},
		{"nothing at all", map[string]string{"README.md": "x", "tool": "\x00"}, ""},
		{"only a dependency's", map[string]string{"README.md": "x", "node_modules/a/SKILL.md": nul}, ""},
	} {
		w := newWorld(t)
		w.skillRepo("acme", "thing", "HEAD", tc.files)
		writeFiles(t, w, prefixed("work/thing", tc.files))
		for _, link := range []string{"github.com/acme/thing", "~/work/thing"} {
			r, f := run(t, w, link)
			if tc.want == "" {
				if f != nil || !r.Project.Empty() {
					t.Errorf("%s, %s: %+v %+v, want an empty project", tc.name, link, r, f)
				}
				continue
			}
			if f == nil || f.State != StateNothing || f.Unread != tc.want {
				t.Errorf("%s, %s: %+v, want %q", tc.name, link, f, tc.want)
			}
		}
	}

	// A link in place of the file, in a local folder.
	w := newWorld(t)
	writeFiles(t, w, map[string]string{"work/other.md": skillDoc, "work/thing/README.md": "x"})
	if err := os.Symlink(filepath.Join(w.env.Home, "work", "other.md"), filepath.Join(w.env.Home, "work", "thing", "SKILL.md")); err != nil {
		t.Skip(err)
	}
	if _, f := run(t, w, "~/work/thing"); f == nil || f.State != StateNothing || f.Unread != "SKILL.md" {
		t.Errorf("a link: %+v", f)
	}

	// Asked for by its name, the skill is there too.
	w = newWorld(t)
	w.skillRepo("acme", "many", "HEAD", map[string]string{"skills/pdf-skill/SKILL.md": nul, "skills/other/SKILL.md": "---\nname: other\n---\nx\n"})
	if _, f := run(t, w, "npx skills add acme/many --skill pdf-skill"); f == nil || f.State != StateNothing || f.Unread != "skills/pdf-skill/SKILL.md" {
		t.Errorf("by name: %+v", f)
	}
	if _, f := run(t, w, "npx skills add acme/many --skill absent"); f == nil || f.State != StateSkillNotFound {
		t.Errorf("a name that is not there: %+v", f)
	}
}

// close takes the permission to open the paths away until the test ends.
func closePaths(t *testing.T, w *world, paths ...string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root opens everything")
	}
	for _, p := range paths {
		abs := filepath.Join(w.env.Home, filepath.FromSlash(p))
		info, err := os.Stat(abs)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(abs, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(abs, info.Mode().Perm()) })
		if f, err := os.Open(abs); err == nil {
			_ = f.Close()
			t.Skip("this file system does not take the permission away")
		}
	}
}

// What could not be opened is told as that, never as a limit, and is not installed.
func TestNoPermissionIsToldAsThat(t *testing.T) {
	w := newWorld(t)
	writeFiles(t, w, map[string]string{
		"work/one/SKILL.md": skillDoc, "work/one/b.md": "x\n", "work/one/sub/c.md": "x\n",
		"work/two/a/SKILL.md": skillDoc, "work/two/z/SKILL.md": skillDoc,
		"work/three/README.md": "x\n", "work/three/z/SKILL.md": skillDoc,
		"work/four/SKILL.md": skillDoc,
	})
	closePaths(t, w, "work/one/b.md", "work/one/sub", "work/two/z", "work/three/z", "work/four/SKILL.md")
	r, f := run(t, w, "~/work/one")
	if f != nil {
		t.Fatal(f)
	}
	if !slices.Equal(told(r), []string{"failed b.md, sub/"}) || r.Truncated || r.Verdict() != model.VerdictLook {
		t.Errorf("%q, cut %v, %v", told(r), r.Truncated, r.Verdict())
	}
	if r.Installable() != NotIncomplete {
		t.Errorf("a skill with files nobody could copy is installable: %v", r.Installable())
	}
	// The only skill found, next to a folder that did not open.
	r, f = run(t, w, "~/work/two")
	if f != nil {
		t.Fatal(f)
	}
	if !slices.Equal(told(r), []string{"failed z/"}) || r.Truncated {
		t.Errorf("next to a closed folder: %q, cut %v", told(r), r.Truncated)
	}
	// A closed folder may hold anything for an agent: no green mark over it.
	if r, f = run(t, w, "~/work/three"); f != nil || r.Verdict() != model.VerdictLook || len(r.Project.Signs) != 1 || r.Project.Signs[0].Kind != SignListCut {
		t.Errorf("nothing but a closed folder: %+v %+v", r, f)
	}
	if _, f = run(t, w, "~/work/four"); f == nil || f.State != StateNothing || f.Unread != "SKILL.md" {
		t.Errorf("a closed SKILL.md: %+v", f)
	}
}

// Where the listing of a local folder stopped is named, once.
func TestStopOfTheListingIsNamed(t *testing.T) {
	w := newWorld(t)
	writeFiles(t, w, map[string]string{"work/one/a-skill/SKILL.md": skillDoc, "work/one/z/README.md": "x\n"})
	manyFiles(t, w, "work/one/b", 5001)
	r, f := run(t, w, "~/work/one")
	if f != nil {
		t.Fatal(f)
	}
	if got := told(r); len(got) != 1 || !strings.HasPrefix(got[0], "stopped b/n") || !r.Truncated {
		t.Errorf("%q, cut %v", got, r.Truncated)
	}
}
