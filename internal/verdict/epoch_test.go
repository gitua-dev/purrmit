package verdict

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"go/format"
	"go/parser"
	gotoken "go/token"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
)

var updateEpoch = flag.Bool("update", false, "write a signature for a new verdict epoch")

// TestEpochSignature notices a change of what discovery finds or a fingerprint covers. A new epoch
// has a price: what appeared since the last scan of the older build is accepted as known. So the
// epoch is raised only for a change of identities or fields. Where the sources differ and the
// fixtures do not, read the difference first; when it cannot reach either, delete the signature of
// the sources and record it again under the same epoch.
func TestEpochSignature(t *testing.T) {
	repo := envtest.RepoRoot(t)
	// Include discovery code and path definitions so a place with no fixture is covered.
	lines := []string{"fields " + digest(Fields...)}
	for _, pattern := range []string{
		"internal/clients/*.go", "internal/clients/data/*.json",
		"internal/verdict/fingerprint.go", "internal/env/env.go", "internal/model/codes.go",
		"internal/inventory/bundle.go", "internal/textfile/*.go",
		// A hook's identity follows its program name and key.
		"internal/launch/hook.go", "internal/launch/caret.go", "internal/launch/words.go",
	} {
		paths, err := filepath.Glob(filepath.Join(repo, filepath.FromSlash(pattern)))
		if err != nil || len(paths) == 0 {
			t.Fatalf("epoch source pattern %s: %v (%d matches)", pattern, err, len(paths))
		}
		for _, path := range paths {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			rel, err := filepath.Rel(repo, path)
			if err != nil {
				t.Fatal(err)
			}
			lines = append(lines, filepath.ToSlash(rel)+" "+epochSourceDigest(t, path))
		}
	}
	checkEpochGolden(t, "sources", lines)
	// Jailed fixtures simulate each client's OS path rules on the canonical Linux
	// host. Native Windows filepath handling of POSIX fixture paths can differ.
	if runtime.GOOS != "linux" {
		return
	}
	homes, err := os.ReadDir(filepath.Join(repo, "tests", "fixtures", "homes"))
	if err != nil {
		t.Fatal(err)
	}
	var fixtures []string
	for _, home := range homes {
		if !home.IsDir() {
			continue
		}
		for _, goos := range []string{"linux", "darwin", "windows"} {
			fixtures = append(fixtures, home.Name()+"/"+goos+" "+fixtureEpochDigest(t, home.Name(), goos))
		}
	}
	checkEpochGolden(t, "fixtures", fixtures)
}

func epochSourceDigest(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if strings.HasSuffix(path, ".json") {
		err = json.Compact(&b, data)
	} else {
		fset := gotoken.NewFileSet()
		// Parse without comments and print without source positions to ignore formatting.
		file, parseErr := parser.ParseFile(fset, path, data, parser.SkipObjectResolution)
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		err = format.Node(&b, gotoken.NewFileSet(), file)
	}
	if err != nil {
		t.Fatal(err)
	}
	return digest(b.String())
}

func checkEpochGolden(t *testing.T, name string, lines []string) {
	t.Helper()
	path := filepath.Join("testdata", fmt.Sprintf("epoch-%d-%s.golden", Epoch, name))
	actual := strings.Join(lines, "\n") + "\n"
	expected, err := os.ReadFile(path)
	if os.IsNotExist(err) && *updateEpoch {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(actual), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	if err != nil {
		t.Fatalf("raise verdict.Epoch when discovery or fingerprints change, then run this test with -update: %v", err)
	}
	if string(expected) != actual {
		before := strings.Split(string(expected), "\n")
		after := strings.Split(actual, "\n")
		for i := range min(len(before), len(after)) {
			if before[i] != after[i] {
				t.Errorf("epoch %s signature: expected %q, got %q", name, before[i], after[i])
				break
			}
		}
		t.Fatalf("raise verdict.Epoch and run this test with -update (%s signature changed)", name)
	}
}

func fixtureEpochDigest(t *testing.T, home, goos string) string {
	t.Helper()
	opts := []envtest.Option{envtest.OS(goos)}
	switch home {
	case "claude-code-relocated":
		opts = append(opts, envtest.Var("CLAUDE_CONFIG_DIR", "{home}/cfg"))
	case "claude-code-managed":
		opts = append(opts, envtest.Var("ProgramFiles", "{home}/Program Files"),
			func(o *env.Options) { o.SysRoot = filepath.Join(o.Home, "sysroot") })
	}
	switch home {
	case "agents-skills", "antigravity-hooks", "hooks-cursor-gemini", "readonly-apps":
		opts = append(opts, envtest.InProject("proj"))
	case "claude-code-approvals", "claude-code-broken-settings", "claude-code-plugin", "claude-code-relocated", "claude-code-scopes", "claude-code-skills", "claude-code-synced":
		opts = append(opts, envtest.InProject("work/app"))
	}
	e := envtest.Home(t, home, opts...)
	var rows []string
	for _, app := range inventory.Load(e).Apps {
		byID := indexByID(&app)
		for i := range app.Extensions {
			ext := &app.Extensions[i]
			fields := Fingerprint(e, ext)
			checkLegacyKeys(t, ext, fields)
			fp, err := json.Marshal(fields)
			if err != nil {
				t.Fatal(err)
			}
			rows = append(rows, digest(ext.ID, ext.Kind.Code(), ext.Parent, ext.Group, key(e, ext, root(ext, byID)), string(fp)))
		}
	}
	sort.Strings(rows)
	return digest(rows...)
}

// Verify the original names-only digest on every golden record without a
// code or source override, including records with no keys at all.
func checkLegacyKeys(t *testing.T, ext *model.Extension, fields map[string]string) {
	t.Helper()
	var names []string
	for _, v := range ext.Vars() {
		if ext.Launch != nil && launch.InjectionVar(v.Name) {
			return
		}
		names = append(names, v.Name)
	}
	sort.Strings(names)
	if ext.Launch != nil && ext.Launch.EnvAll {
		names = append(names, "\x01all")
	}
	want := ""
	if len(names) > 0 {
		want = digest(names...)
	}
	if fields[FieldKeys] != want {
		t.Errorf("unexpected change to names-only fingerprint for %s", ext.Kind.Code())
	}
}

// A field an older build did not take is taken on the upgrade, not read as a change: every
// field of the fingerprint, one at a time. A field the memory has keeps its baseline.
func TestUpgradeAdoptsFieldsTheOldBuildDidNotTake(t *testing.T) {
	ext := &model.Extension{ID: "x", Kind: model.KindPlugin, Name: "p",
		Bundle: &model.Bundle{Files: []model.BundleFile{{Path: "a.md", Data: []byte("a")}}}}
	for _, f := range Fields {
		fp := map[string]string{}
		for _, g := range Fields {
			fp[g] = "now-" + g
		}
		accepted := map[string]string{}
		for k, v := range fp {
			if k != f {
				accepted[k] = v
			}
		}
		item := &store.SeenItem{Known: true, Accepted: accepted}
		if !adoptNewFields(item, ext, fp) || item.Accepted[f] != fp[f] {
			t.Errorf("%s: not adopted: %v", f, item.Accepted)
		}
		if got := changedFields(item.Accepted, fp); len(got) != 0 {
			t.Errorf("%s: still changed %v", f, got)
		}
		item.Accepted[f] = "old"
		if adoptNewFields(item, ext, fp) || item.Accepted[f] != "old" {
			t.Errorf("%s: a held baseline was replaced", f)
		}
	}
}
