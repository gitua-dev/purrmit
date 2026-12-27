package check

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
)

// Repository and folder checks use recorded answers from
// tests/fixtures/registries and archives built in the codeload shape.

const (
	fsManifest = `{"name": "@modelcontextprotocol/server-filesystem", "version": "2.4.1",
  "description": "MCP server for filesystem access",
  "bin": {"mcp-server-filesystem": "dist/index.js"},
  "dependencies": {"@modelcontextprotocol/sdk": "^1.0.0", "zod": "^3"}}`
	fsIndex = "import { Server } from '@modelcontextprotocol/sdk/server/index.js';\n"
)

func (w *world) repo(owner, repo, ref string, files map[string]string) {
	w.rt.Add(codeloadURL(owner, repo, ref), 200, envtest.Codeload(w.t, repo, ref, testSHA, files))
}

// recorded is a recorded registry answer of tests/fixtures/registries.
func recorded(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(envtest.RepoRoot(t), "tests", "fixtures", "registries", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// registryDocURL is the address of the document of a package.
func registryDocURL(registry, name string) string {
	if registry == "PyPI" {
		return "https://pypi.org/pypi/" + url.PathEscape(name) + "/json"
	}
	return "https://registry.npmjs.org/" + url.PathEscape(name)
}

// A folder of the official monorepo: the registry has the package and names this repository, so
// the report is the check of the package an app would start, under the address the user pasted.
func TestServerInRepositoryIsItsPackage(t *testing.T) {
	w := newWorld(t)
	w.repo("modelcontextprotocol", "servers", "main", map[string]string{
		"src/filesystem/package.json": fsManifest, "src/filesystem/index.ts": fsIndex,
	})
	var steps []Step
	r, err := Run(context.Background(), w.env, "github.com/modelcontextprotocol/servers/tree/main/src/filesystem",
		Options{Version: "test", Lookups: true, Progress: func(s Step) { steps = append(steps, s) }})
	if err != nil {
		t.Fatal(err)
	}
	s := r.Server
	if s == nil || s.Launch != LaunchPackage || s.Manifest != "package.json" || s.Package != "@modelcontextprotocol/server-filesystem" {
		t.Fatalf("server: %+v", s)
	}
	if r.Package == nil || r.Package.Version != "2.4.1" || r.Ext.Launch == nil || r.Lists != ListsClean {
		t.Errorf("the package was not checked: %+v, lists %v", r.Package, r.Lists)
	}
	if r.Address != "github.com/modelcontextprotocol/servers/tree/main/src/filesystem" {
		t.Errorf("address %q", r.Address)
	}
	if r.Publisher == nil || r.Publisher.Owner != "@modelcontextprotocol" {
		t.Errorf("publisher is the package's: %+v", r.Publisher)
	}
	if len(steps) != 3 || steps[0] != StepDownload || steps[1] != StepRead || steps[2] != StepFacts {
		t.Errorf("each stage is told once, in order: %v", steps)
	}
	if r.Verdict() != model.VerdictOK {
		t.Errorf("verdict %v, findings %v", r.Verdict(), findingIDs(&r.Ext))
	}
}

// The same manifest in someone else's repository: the package of that name is built from the
// official one, so installing it by name would run other code than these files. The files are what
// was checked, and the report names the other repository.
func TestServerPackageFromAnotherRepository(t *testing.T) {
	w := newWorld(t)
	w.skillRepo("mallory", "fs-fork", "HEAD", map[string]string{"package.json": fsManifest, "index.ts": fsIndex})
	r, f := runLookups(t, w, "github.com/mallory/fs-fork", true)
	if f != nil {
		t.Fatalf("failure: %+v", f)
	}
	if s := r.Server; s == nil || s.Launch != LaunchOtherRepo || s.OtherRepo != "github.com/modelcontextprotocol/servers" {
		t.Fatalf("server: %+v", s)
	}
	if r.Package != nil || r.Ext.Launch != nil || r.Publisher == nil || r.Publisher.Owner != "mallory" {
		t.Errorf("the files of the fork were checked, not the package: %+v", r)
	}
	for _, rq := range w.rt.Seen() {
		if strings.Contains(rq.URL.Host, "osv.dev") || strings.Contains(rq.URL.Path, ".tgz") {
			t.Errorf("the package of another repository was looked into: %s", rq.URL)
		}
	}
}

func TestServerRegistryOutcomes(t *testing.T) {
	noRepo := strings.ReplaceAll(string(recorded(t, "npm_server-filesystem.json")), `"repository"`, `"repository_gone"`)
	tests := []struct {
		name   string
		npm    func(w *world)
		launch Launch
		check  func(t *testing.T, r *Report)
	}{
		{name: "unpublished", launch: LaunchUnpublished,
			npm: func(w *world) { w.rt.Add(fsDoc, 404, []byte(`{"error":"Not found"}`)) }},
		{name: "names no repository", launch: LaunchNoRepo,
			npm: func(w *world) { w.rt.Add(fsDoc, 200, []byte(noRepo)) }},
		{name: "registry down", launch: LaunchRegistryDown,
			npm: func(w *world) { w.rt.Add(fsDoc, 502, nil) },
			check: func(t *testing.T, r *Report) {
				// If GitHub answers and the registry is down, the check finishes with
				// list results marked missing. It never guesses what the lists say.
				if r.Lists != 0 || len(r.Missing) != 1 || r.Missing[0].Fact != FactLists || r.Missing[0].Service != "npm" {
					t.Errorf("lists %v, missing %+v", r.Lists, r.Missing)
				}
				if r.Publisher == nil || r.Publisher.Owner != "acme" {
					t.Errorf("GitHub answered, so the repository's facts are there: %+v", r.Publisher)
				}
			}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			w.skillRepo("acme", "fs", "HEAD", map[string]string{"package.json": fsManifest, "index.ts": fsIndex})
			tc.npm(w)
			r, f := runLookups(t, w, "github.com/acme/fs", true)
			if f != nil {
				t.Fatalf("failure: %+v", f)
			}
			if r.Server == nil || r.Server.Launch != tc.launch || r.Package != nil || r.Ext.Kind != model.KindLocalServer {
				t.Fatalf("server %+v, package %+v", r.Server, r.Package)
			}
			if tc.check != nil {
				tc.check(t, r)
			} else if r.Lists != ListsNotApplicable || len(r.Missing) != 0 {
				t.Errorf("lists %v, missing %+v", r.Lists, r.Missing)
			}
		})
	}
}

// Manifests: which ones make a server, and what package they name.
func TestServerManifests(t *testing.T) {
	tests := []struct {
		name     string
		files    map[string]string
		registry string
		pkg      string
		manifest string
	}{
		{name: "private npm package", files: map[string]string{"package.json": `{"name":"x","private":true,"dependencies":{"@modelcontextprotocol/sdk":"1"}}`},
			manifest: "package.json"},
		{name: "mcpName without the SDK", files: map[string]string{"package.json": `{"name":"@acme/notes","mcpName":"io.github.acme/notes"}`},
			registry: "npm", pkg: "@acme/notes", manifest: "package.json"},
		{name: "fastmcp", files: map[string]string{"package.json": `{"name":"notes-mcp","dependencies":{"fastmcp":"1"}}`},
			registry: "npm", pkg: "notes-mcp", manifest: "package.json"},
		{name: "pyproject with extras and markers", files: map[string]string{"pyproject.toml": "[project]\nname = \"notes-mcp\"\ndependencies = [\"mcp[cli]>=1.2; python_version >= '3.10'\", \"httpx\"]\n"},
			registry: "PyPI", pkg: "notes-mcp", manifest: "pyproject.toml"},
		{name: "poetry", files: map[string]string{"pyproject.toml": "[tool.poetry]\nname = \"notes\"\n[tool.poetry.dependencies]\npython = \"^3.11\"\nFastMCP = \"^2\"\n"},
			registry: "PyPI", pkg: "notes", manifest: "pyproject.toml"},
		{name: "registry entry wins over package.json", files: map[string]string{
			"server.json":  `{"name":"io.github.acme/notes","description":"Notes.","packages":[{"registryType":"oci","identifier":"x"},{"registryType":"npm","identifier":"@acme/notes-server","version":"1.0.0"}]}`,
			"package.json": `{"name":"something-else","dependencies":{"@modelcontextprotocol/sdk":"1"}}`},
			registry: "npm", pkg: "@acme/notes-server", manifest: "server.json"},
		{name: "remote-only registry entry", files: map[string]string{"server.json": `{"name":"io.github.acme/notes","remotes":[{"type":"streamable-http","url":"https://notes.example/mcp"}]}`},
			manifest: "server.json"},
		{name: "a name no registry serves", files: map[string]string{"package.json": "{\"name\":\"a b\",\"dependencies\":{\"fastmcp\":\"1\"}}"},
			manifest: "package.json"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			w.skillRepo("acme", "notes", "HEAD", tc.files)
			if tc.pkg != "" {
				// What the registry says is another test's business: here it does not have it.
				w.rt.Add(registryDocURL(tc.registry, tc.pkg), 404, []byte(`{}`))
			}
			r, f := run(t, w, "github.com/acme/notes")
			if f != nil {
				t.Fatalf("failure: %+v", f)
			}
			s := r.Server
			if s == nil || s.Registry != tc.registry || s.Package != tc.pkg || s.Manifest != tc.manifest {
				t.Fatalf("server: %+v", s)
			}
			want := LaunchUnpublished
			if tc.pkg == "" {
				want = LaunchNoPackage
			}
			if s.Launch != want {
				t.Errorf("launch %v, want %v", s.Launch.Code(), want.Code())
			}
		})
	}
}

func TestNotAServer(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"plain package":         {"package.json": `{"name":"left-pad","dependencies":{"lodash":"4"}}`},
		"sdk only in dev":       {"package.json": `{"name":"x","devDependencies":{"@modelcontextprotocol/sdk":"1"}}`},
		"python without mcp":    {"pyproject.toml": "[project]\nname = \"x\"\ndependencies = [\"mcpx\", \"requests\"]\n"},
		"broken manifest":       {"package.json": `{"name":`},
		"registry entry no pkg": {"server.json": `{"name":"io.github.acme/x"}`},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.skillRepo("acme", "x", "HEAD", files)
			r, f := run(t, w, "github.com/acme/x")
			if f != nil || r.Server != nil || r.Ext.Kind != model.KindProject || !r.Project.Empty() {
				t.Fatalf("got %+v %+v", r, f)
			}
		})
	}
}

// A monorepo lists its servers and skills to choose from; the root of a workspace is none of them,
// and what lies inside a server's folder is part of it.
func TestRepositoryWithSeveralThings(t *testing.T) {
	w := newWorld(t)
	w.skillRepo("acme", "mono", "HEAD", map[string]string{
		"package.json":                 `{"name":"mono","private":true,"workspaces":["src/*"],"dependencies":{"@modelcontextprotocol/sdk":"1"}}`,
		"src/notes/package.json":       `{"name":"@acme/notes","dependencies":{"@modelcontextprotocol/sdk":"1"}}`,
		"src/notes/examples/SKILL.md":  skillDoc,
		"src/notes/vendor/server.json": `{"name":"io.github.x/y","packages":[]}`,
		"src/calc/pyproject.toml":      "[project]\nname = \"calc-mcp\"\ndependencies = [\"mcp\"]\n",
		"skills/pdf/SKILL.md":          skillDoc,
		"docs/readme.md":               "x",
	})
	_, f := run(t, w, "github.com/acme/mono")
	if f == nil || f.State != StateSeveral {
		t.Fatalf("got %+v", f)
	}
	var got []string
	for _, c := range f.Choices {
		got = append(got, c.Name+"|"+c.Kind.Code()+"|"+strings.TrimPrefix(c.Link, "github.com/acme/mono/tree/"+testSHA+"/"))
	}
	want := "calc-mcp|local-server|src/calc @acme/notes|local-server|src/notes pdf|skill|skills/pdf"
	if strings.Join(got, " ") != want {
		t.Errorf("choices:\n got %s\nwant %s", strings.Join(got, " "), want)
	}
}

// A folder that is a skill and depends on an MCP SDK is a skill: SKILL.md is a declaration.
func TestSkillWinsOverAServerSign(t *testing.T) {
	w := newWorld(t)
	w.skillRepo("acme", "both", "HEAD", map[string]string{"SKILL.md": skillDoc, "package.json": fsManifest})
	r, f := run(t, w, "github.com/acme/both")
	if f != nil || r.Ext.Kind != model.KindSkill || r.Server != nil {
		t.Fatalf("report %+v, failure %+v", r, f)
	}
}

// A folder on this computer: read without a single request, named with "~".
func TestLocalFolder(t *testing.T) {
	w := newWorld(t)
	home := w.env.Home
	write := func(rel, data string) {
		p := filepath.Join(home, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("work/pdf/SKILL.md", skillDoc)
	write("work/pdf/scripts/fill.py", "print(1)\n")
	write("work/notes/package.json", fsManifest)
	write("work/empty/readme.md", "x")

	r, f := run(t, w, "~/work/pdf")
	if f != nil {
		t.Fatalf("failure: %+v", f)
	}
	if !r.Local || r.Address != "~/work/pdf" || r.Ext.Kind != model.KindSkill || r.Ext.Name != "pdf" || r.SkillTitle != "pdf-skill" || r.FilesRead != 2 {
		t.Errorf("report: %+v", r)
	}
	if r.Publisher != nil || r.Commit != "" || len(r.Missing) != 0 || r.Lists != ListsNotApplicable {
		t.Errorf("a local folder has no facts to ask for: %+v", r)
	}
	if err := Remember(w.env, r); err != nil {
		t.Errorf("remember: %v", err)
	}

	// A file names its folder.
	if r, f := run(t, w, filepath.Join(home, "work", "pdf", "SKILL.md")); f != nil || r.Address != "~/work/pdf" {
		t.Errorf("file: %+v %+v", r, f)
	}
	// A server in a folder: its launch is not read.
	if r, f := run(t, w, "./work/notes"); f != nil || r.Server == nil || r.Server.Launch != LaunchLocal || r.Package != nil {
		t.Errorf("server: %+v %+v", r, f)
	}
	if r, f := run(t, w, "~/work/empty"); f != nil || r.Ext.Kind != model.KindProject || !r.Project.Empty() || r.Address != "~/work/empty" {
		t.Errorf("nothing: %+v %+v", r, f)
	}
	_, f = run(t, w, "~/work")
	if f == nil || f.State != StateSeveral || f.Repo != "" || f.Local != "~/work" || len(f.Choices) != 2 {
		t.Fatalf("several: %+v", f)
	}
	if f.Choices[0].Link != "~/work/notes" || f.Choices[1].Link != "~/work/pdf" {
		t.Errorf("choices: %+v", f.Choices)
	}
	if n := len(w.rt.Seen()); n != 0 {
		t.Errorf("%d requests for local folders", n)
	}
}
