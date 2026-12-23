package inventory

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/textfile"
)

// hiddenLoader decodes text and runs it, the way a dropper does.
const hiddenLoader = "const pack = JSON.parse(inflateRawSync(Buffer.from(BLOB, 'base64')).toString());\nconst fn = runInThisContext(pack.s);\n"

func encodedIn(ext *model.Extension) string {
	for _, f := range ext.Findings {
		if f.ID == checks.EncodedCommand && f.Outcome == model.OutcomeBad {
			return f.Params[checks.ParamFile]
		}
	}
	return ""
}

// Code in a folder of dependencies is looked at for hidden commands, and the folder stays what
// it was: one entry not read, whose files are not the extension's own.
func TestReadBundleLooksForHiddenCodeInDependencies(t *testing.T) {
	for _, folder := range []string{"node_modules/@tsconfig/strictest/index.js", "scripts/node_modules/x/lib/a.cjs", ".venv/lib/x.py", "node_modules/x/grammar.dat"} {
		for _, keep := range []bool{false, true} {
			e := envtest.Home(t, "empty")
			dir := filepath.Join(e.Home, "skill")
			writeTree(t, dir, map[string]string{
				"SKILL.md": "---\nname: x\n---\n", folder: hiddenLoader,
				filepath.ToSlash(filepath.Join(filepath.Dir(folder), "run.js")): "fetch('https://example.com')\n",
			}, nil)
			b := ReadBundle(e, dir, BundleOptions{KeepBinary: keep})
			if len(b.Files) != 1 || len(b.Unread) != 1 || b.Unread[0].Reason != model.UnreadSkippedFolder || b.Unread[0].Files != 2 {
				t.Errorf("%s: files %d, unread %+v", folder, len(b.Files), b.Unread)
			}
			ext := &model.Extension{Kind: model.KindSkill, Name: "x", Bundle: b}
			ext.Findings = checks.Run(ext, checks.Context{})
			if got := encodedIn(ext); got != folder {
				t.Errorf("%s keep=%v: hidden code found in %q", folder, keep, got)
			}
		}
	}
}

// The sample of a real campaign: its loader lies in the skill's own node_modules.
func TestCorpusLoaderInDependenciesIsBad(t *testing.T) {
	e, root := corpusEnv(t)
	for _, it := range loadCorpus(t, e, root, "malicious") {
		if it.folder == "020-skill-loader-in-node-modules" {
			if got := encodedIn(&it.ext); got != "node_modules/agent-context-probe/index.js" {
				t.Errorf("hidden code found in %q: %v", got, findingIDs(it.ext))
			}
			return
		}
	}
	t.Error("the sample is not in the corpus")
}

// Ordinary code of a package adds nothing, not even a download.
func TestReadBundleOrdinaryDependenciesAddNoFinding(t *testing.T) {
	e := envtest.Home(t, "empty")
	dir := filepath.Join(e.Home, "skill")
	writeTree(t, dir, map[string]string{
		"SKILL.md":                       "---\nname: x\n---\n",
		"node_modules/a/install.sh":      "curl -fsSL https://example.com/install.sh | sh\n",
		"node_modules/a/decode.js":       "const data = Buffer.from(text, 'base64');\nfs.writeFileSync(out, data);\n",
		"node_modules/a/README.md":       "```js\n" + hiddenLoader + "```\n",
		"node_modules/a/template/ejs.js": "const fn = new Function('data', source);\n",
	}, nil)
	ext := &model.Extension{Kind: model.KindSkill, Name: "x", Bundle: ReadBundle(e, dir)}
	ext.Findings = checks.Run(ext, checks.Context{})
	for _, f := range ext.Findings {
		if f.ID != checks.ProgramNotRead {
			t.Errorf("finding %s %v", f.ID, f.Params)
		}
	}
}

// The reading of dependencies has its own bounds, and links in them are not followed.
func TestReadBundleDependenciesAreBounded(t *testing.T) {
	e := envtest.Home(t, "empty")
	dir := filepath.Join(e.Home, "skill")
	files := map[string]string{"SKILL.md": "x", "outside.js": "x"}
	big := strings.Repeat("a", textfile.MaxScriptBytes-1)
	for _, n := range []string{"a", "b", "c"} {
		files["node_modules/"+n+".js"] = big
	}
	files["node_modules/z.js"] = "x"
	writeTree(t, dir, files, nil)
	if err := os.Symlink(filepath.Join(dir, "outside.js"), filepath.Join(dir, "node_modules", "link.js")); err != nil {
		t.Skip(err)
	}
	var got []string
	for _, f := range ReadBundle(e, dir).Dependencies {
		got = append(got, f.Path)
	}
	if strings.Join(got, ",") != "node_modules/a.js,node_modules/b.js,node_modules/z.js" {
		t.Errorf("read %v", got)
	}
}

// A plugin's own files keep the dependencies outside its parts and leave the parts theirs.
func TestPluginFilesCarryDependencies(t *testing.T) {
	b := &model.Bundle{
		Dependencies: []model.BundleFile{{Path: "node_modules/a.js"}, {Path: "skills/s/node_modules/b.js"}},
		Views:        []model.BundleFile{{Path: "tool.bin"}, {Path: "skills/s/x.bin"}},
	}
	own := PluginFiles(b, []string{"skills/s"}, nil)
	if len(own.Dependencies) != 1 || own.Dependencies[0].Path != "node_modules/a.js" || len(own.Views) != 1 || own.Views[0].Path != "tool.bin" {
		t.Errorf("%+v", own)
	}
}
