package check

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/fetch"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/knowledge"
	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
)

const (
	fsLink     = "npmjs.com/package/@modelcontextprotocol/server-filesystem"
	fsID       = "@modelcontextprotocol/server-filesystem"
	fsMCP      = "https://registry.modelcontextprotocol.io/v0/servers?search=io.github.modelcontextprotocol%2Fserver-filesystem&limit=50"
	fetchWheel = "https://files.pythonhosted.org/packages/75/97/3fe751a8c847795958cdddcda8025f2dc2c09dd80e272fa4674a73e9967d/mcp_server_fetch-2026.11.27-py3-none-any.whl"
)

func TestNPMInstallCommand(t *testing.T) {
	for _, tc := range []struct {
		name, bin string
		args      []string
		why       NoCommand
	}{
		{"named", `"bin":{"server-filesystem":"dist/index.js"}`, []string{"-y", fsID + "@2.4.1"}, 0},
		{"other", `"bin":{"mcp-server-filesystem":"dist/index.js"}`, []string{"-y", fsID + "@2.4.1"}, 0},
		{"matching", `"bin":{"other":"dist/index.js","server-filesystem":"dist/index.js"}`, []string{"-y", fsID + "@2.4.1"}, 0},
		{"several", `"bin":{"one":"dist/index.js","two":"dist/index.js"}`, nil, NoCommandSeveral},
		{"none", `"bin":{}`, nil, NoCommandNone},
		{"unsafe", `"bin":{"-flag":"dist/index.js"}`, nil, NoCommandNone},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			record := registryFixture(t, "npm_server-filesystem.json")
			marker := []byte(`"bin":{"mcp-server-filesystem":"dist/index.js"}`)
			if !bytes.Contains(record, marker) {
				t.Fatal("recorded npm bin changed")
			}
			w.rt.Add(fsDoc, 200, bytes.ReplaceAll(record, marker, []byte(tc.bin)))
			r, f := run(t, w, fsLink)
			if f != nil {
				t.Fatal(f)
			}
			assertCommand(t, r, "npx", tc.args, tc.why)
			if want := map[string]string{"other": "mcp-server-filesystem"}[tc.name]; r.Program != want {
				t.Fatalf("program %q, want %q", r.Program, want)
			}
			// purrmit reads what it writes: the package alone tells what the line starts.
			if r.Command != nil && (!launch.Parse(r.Command).Eligible() || knowledge.Lookup(&model.Extension{Launch: r.Command}) == nil) {
				t.Fatalf("%v is not read as the known server", r.Command.Args)
			}
			if r.Package.Previous != "2.4.0" || r.Package.PreviousPublished == nil || r.Package.PreviousPublished.Format("2006-01-02T15:04:05.000Z07:00") != fsPrevious {
				t.Fatalf("previous release %+v", r.Package)
			}
		})
	}
}

func assertCommand(t *testing.T, r *Report, program string, args []string, why NoCommand) {
	t.Helper()
	if r.NoCommand != why || (r.Command == nil) != (args == nil) {
		t.Fatalf("command %+v, reason %q; want %v / %q", r.Command, r.NoCommand.Code(), args, why.Code())
	}
	if args != nil && (r.Command.Command != program || !slices.Equal(r.Command.Args, args)) {
		t.Fatalf("command %+v; want %s %v", r.Command, program, args)
	}
}

func TestPyPIInstallCommand(t *testing.T) {
	for _, tc := range []struct {
		name, entry string
		path        string
		args        []string
		why         NoCommand
	}{
		{"recorded", "", "", []string{"mcp-server-fetch@2026.11.27"}, 0},
		{"other", "[console_scripts]\nfetch-cli = mcp_server_fetch:main", "mcp_server_fetch", []string{"--from", "mcp-server-fetch==2026.11.27", "fetch-cli"}, 0},
		{"matching", "\xef\xbb\xbf# comment\r\n[console_scripts]\r\nfetch-cli = mcp_server_fetch:main\r\nmcp-server-fetch = mcp_server_fetch:main\r\n", "Mcp.Server.Fetch", []string{"mcp-server-fetch@2026.11.27"}, 0},
		{"several", "[console_scripts]\none = mcp_server_fetch:main\ntwo = mcp_server_fetch:main", "mcp_server_fetch", nil, NoCommandSeveral},
		{"none", "[gui_scripts]\nmcp-server-fetch = mcp_server_fetch:main", "mcp_server_fetch", nil, NoCommandNone},
		{"missing", "", "unrelated", nil, NoCommandUnread},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			if tc.path != "" {
				w.rt.Add(fetchWheel, 200, zipFiles(t, map[string]string{
					tc.path + "-2026.11.27.dist-info/entry_points.txt": tc.entry,
					"mcp_server_fetch/__init__.py":                     "",
				}))
			}
			r, f := run(t, w, "pypi.org/project/mcp-server-fetch")
			if f != nil {
				t.Fatal(f)
			}
			assertCommand(t, r, "uvx", tc.args, tc.why)
		})
	}
}

func zipFiles(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, data := range files {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, data); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func registryFixture(t *testing.T, file string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(envtest.RepoRoot(t), "tests", "fixtures", "registries", file))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

const localKeys = `{"name":"io.github.modelcontextprotocol/server-filesystem","packages":[
	{"registryType":"npm","identifier":"@modelcontextprotocol/server-filesystem","environmentVariables":[
		{"name":"NOTES_TOKEN","description":"Author instructions\n","isSecret":true,"isRequired":true},
		{"name":"_REGION2","isRequired":true},
		{"name":"bad-name"},{"name":"2BAD"},{"name":" BAD"},{"name":"NOTES_TOKEN\u200b"}
	]},
	{"registryType":"pypi","identifier":"@modelcontextprotocol/server-filesystem","environmentVariables":[{"name":"WRONG_REGISTRY","isSecret":true}]},
	{"registryType":"npm","identifier":"server-filesystem","environmentVariables":[{"name":"WRONG_PACKAGE","isSecret":true}]}
	]}`

func TestPackageKeys(t *testing.T) {
	for _, tc := range []struct {
		name, version string
		repo          bool
		status        int
		want          []string
	}{
		{"manifest and exact", "2.4.1", false, 200, []string{"NOTES_TOKEN", "_REGION2", "EXACT_TOKEN"}},
		{"repo and latest", "2.3.0", true, 200, []string{"NOTES_TOKEN", "_REGION2", "LATEST_TOKEN"}},
		{"repo and registry down", "", true, 503, []string{"NOTES_TOKEN", "_REGION2"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			link := fsLink
			if tc.repo {
				link = "github.com/modelcontextprotocol/servers/tree/main/src/filesystem"
				w.skillRepo("modelcontextprotocol", "servers", "main", map[string]string{
					"src/filesystem/server.json": localKeys,
					"other/server.json":          strings.ReplaceAll(localKeys, "NOTES_TOKEN", "OUTSIDE_FOLDER"),
				})
			} else {
				w.rt.Add(fsTarball, 200, npmPackage(t, map[string]string{"dist/server.json": localKeys, "logo.png": "\x89PNG\x00"}))
			}
			reply := registryKeysFixture(t, tc.version)
			w.rt.Add(fsMCP, tc.status, reply)
			r, f := run(t, w, link)
			if f != nil {
				t.Fatal(f)
			}
			var names []string
			for _, k := range r.Keys {
				names = append(names, k.Name)
			}
			if !slices.Equal(names, tc.want) {
				t.Fatalf("keys %v, want %v", names, tc.want)
			}
			if tc.repo && (r.Server == nil || r.Server.Launch != LaunchPackage) {
				t.Fatalf("server %+v", r.Server)
			}
			if tc.status == 503 {
				if len(r.Missing) != 1 || r.Missing[0].Fact != FactKeys || r.Missing[0].Service != "MCP Registry" || r.Missing[0].Why != WhyNoAnswer {
					t.Fatalf("missing %+v", r.Missing)
				}
			} else if len(r.Missing) != 0 {
				t.Fatalf("missing %+v", r.Missing)
			}
			if r.Keys[0] != (Key{Name: "NOTES_TOKEN", Description: "Author instructions", Secret: true, Required: true}) ||
				r.Keys[1] != (Key{Name: "_REGION2", Required: true}) {
				t.Fatalf("keys %+v", r.Keys)
			}
			line := r.Ext.Access[model.LineSecrets]
			if line.Level != model.LevelLimited || line.Source != model.SourceAuthor || line.Detail.Kind != model.DetailKeys || len(line.Detail.Values) == 0 || line.Detail.Values[0] != "NOTES_TOKEN" {
				t.Fatalf("label %+v", line)
			}
			if r.Ext.Bundle.Binary != nil {
				t.Fatal("package kept binary data")
			}
		})
	}
}

// The recorded search has two versions with no key declarations. Add declarations to the
// two releases and prepend the recorded unrelated server with a key to prove identifier filtering.
func registryKeysFixture(t *testing.T, older string) []byte {
	t.Helper()
	// Use the full tree for the mutation so the schema and metadata stay as recorded.
	var full map[string]any
	data := registryFixture(t, "mcp-registry_package_server-filesystem.json")
	if err := json.Unmarshal(data, &full); err != nil {
		t.Fatal(err)
	}
	entries := full["servers"].([]any)
	if len(entries) != 3 {
		t.Fatalf("recorded search has %d servers, want 3", len(entries))
	}
	for i, entry := range entries {
		pkg := entry.(map[string]any)["server"].(map[string]any)["packages"].([]any)[0].(map[string]any)
		name := []string{"UNRELATED_TOKEN", "EXACT_TOKEN", "LATEST_TOKEN"}[i]
		if i == 1 {
			pkg["version"] = older
		}
		pkg["environmentVariables"] = []map[string]any{
			{"name": "NOTES_TOKEN", "description": "Conflicting instructions"},
			{"name": name, "isSecret": true},
		}
	}
	out, err := json.Marshal(full)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestPackageKeysEmpty(t *testing.T) {
	w := newWorld(t)
	r, f := run(t, w, "pypi.org/project/mcp-server-fetch")
	if f != nil || r.Keys != nil || len(r.Missing) != 0 || r.Ext.Access[model.LineSecrets].Source == model.SourceAuthor {
		t.Fatalf("report %+v / %v", r, f)
	}
}

func TestServerKeysLimit(t *testing.T) {
	var vars []string
	for i := range 25 {
		vars = append(vars, fmt.Sprintf(`{"name":"KEY_%d","isSecret":true}`, i))
	}
	doc := `{"packages":[{"registryType":"pypi","identifier":"Mcp.Server_Fetch","environmentVariables":[{"name":"bad-name"},` + strings.Join(vars, ",") + `]}]}`
	var out keySet
	readServerKeys([]byte(doc), "PyPI", "mcp-server-fetch", &out)
	if len(out.keys) != 20 || out.keys[0].Name != "KEY_0" || out.keys[19].Name != "KEY_19" {
		t.Fatalf("keys %+v", out.keys)
	}
}

func FuzzEntryPoints(f *testing.F) {
	f.Add([]byte("[console_scripts]\nmcp-server-fetch = mcp_server_fetch:main\n"))
	f.Add([]byte("[console_scripts]\r\n\r\n[other]\nx = y\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		for name := range entryPoints(data) {
			if name == "" || strings.TrimSpace(name) != name || strings.Contains(name, "=") {
				t.Fatalf("invalid entry point name %q", name)
			}
		}
	})
}

func FuzzServerKeys(f *testing.F) {
	f.Add([]byte(localKeys))
	f.Add([]byte(`{"packages":[null,{"environmentVariables":[null]}]}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		var out keySet
		readServerKeys(data, "npm", fsID, &out)
		if len(out.keys) > maxKeys {
			t.Fatal("exceeded key limit")
		}
		for _, k := range out.keys {
			if !envName.MatchString(k.Name) {
				t.Fatalf("invalid key name %q", k.Name)
			}
		}
	})
}

func TestCheckSkillKeepsBinary(t *testing.T) {
	const title = "pdf-skill"
	files := map[string]string{"SKILL.md": skillDoc, "assets/logo.png": "\x89PNG\r\n\x1a\n\x00", "font.ttf": "\x00\x01\x00\x00\x00\x01"}
	archives := []struct {
		name    string
		archive func(t *testing.T, files map[string]string) []byte
	}{
		{"tar", func(t *testing.T, files map[string]string) []byte {
			return envtest.Codeload(t, title, "HEAD", testSHA, files)
		}},
		{"zip", zipFiles},
	}
	for _, tc := range archives {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			tree := map[string]string{"other.zip": "PK\x00"}
			for p, data := range files {
				tree[title+"/"+p] = data
			}
			w.skillRepo("acme", title, "HEAD", nil)
			w.rt.Add(codeloadURL("acme", title, "HEAD"), 200, tc.archive(t, tree))
			r, f := run(t, w, "github.com/acme/"+title)
			if f != nil {
				t.Fatal(f)
			}
			assertBinary(t, r, files)
		})
	}
	for _, goos := range []string{"linux", "darwin", "windows"} {
		t.Run(goos, func(t *testing.T) {
			e := envtest.Home(t, "", envtest.OS(goos))
			dir := filepath.Join(e.Home, title)
			for name, data := range files {
				p := filepath.Join(dir, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			r, f := run(t, &world{env: e}, "~/"+title)
			if f != nil {
				t.Fatal(f)
			}
			assertBinary(t, r, files)
			if scan := inventory.ReadBundle(e, dir); scan.Binary != nil || !scan.Skipped {
				t.Fatal("scan kept binary resources")
			}
		})
	}
}

func assertBinary(t *testing.T, r *Report, files map[string]string) {
	t.Helper()
	b := r.Ext.Bundle
	if r.FilesRead != 1 || !b.Skipped || len(b.Binary) != 2 || r.Installable() != 0 {
		t.Fatalf("files=%d skipped=%v binary=%d installable=%s", r.FilesRead, b.Skipped, len(b.Binary), r.Installable().Code())
	}
	for i, path := range []string{"assets/logo.png", "font.ttf"} {
		got := b.Binary[i]
		if got.Path != path || string(got.Data) != files[path] {
			t.Fatalf("binary %d did not match %s", i, path)
		}
	}
}

func TestInstallable(t *testing.T) {
	removed := &Package{Removed: &fetch.RemovedError{}}
	valid := &Package{LooksLikeServer: true}
	command := &model.Launch{Command: "uvx"}
	ext := func(b *model.Bundle) model.Extension { return model.Extension{Kind: model.KindSkill, Bundle: b} }
	for _, tc := range []struct {
		name string
		r    Report
		why  NotInstallable
	}{
		{"skill", Report{Ext: ext(&model.Bundle{Skipped: true})}, 0},
		{"package", Report{Package: valid, Command: command}, 0},
		{"repo package", Report{Package: valid, Command: command, Server: &Server{Launch: LaunchPackage}}, 0},
		{"plugin", Report{Plugin: &Plugin{}}, NotPlugin},
		{"not-server", Report{Package: &Package{}, Command: command}, NotServer},
		{"launch", Report{Package: valid}, NotLaunch},
		{"unsupported-launch", Report{Server: &Server{Launch: LaunchNoPackage}}, NotLaunch},
		{"local-server", Report{Server: &Server{Launch: LaunchLocal}}, NotLocalServer},
		{"incomplete", Report{Ext: ext(&model.Bundle{Truncated: true})}, NotIncomplete},
		{"unfollowed", Report{Ext: ext(&model.Bundle{Unfollowed: []string{"link"}})}, NotIncomplete},
		{"malicious", Report{Package: valid, Command: command, Ext: model.Extension{Findings: []model.Finding{{ID: checks.KnownMalicious}}}}, NotMalicious},
		{"removed", Report{Package: removed, Ext: model.Extension{Findings: []model.Finding{{ID: checks.KnownMalicious}}}}, NotRemoved},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.r.Installable()
			if got != tc.why || (got.Code() == "") != (got == 0) {
				t.Fatalf("reason %q (%d) want %q (%d)", got.Code(), got, tc.why.Code(), tc.why)
			}
		})
	}
}

func TestLocalSkillBeyondByteLimit(t *testing.T) {
	w := newWorld(t)
	dir := filepath.Join(w.env.Home, "pdf-skill")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(skillDoc), 0o600); err != nil {
		t.Fatal(err)
	}
	font := filepath.Join(dir, "font.ttf")
	if err := os.WriteFile(font, []byte("\x00\x01"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Truncate a sparse test file beyond the text-file limit and then the total bundle limit.
	for _, size := range []int64{2 << 20, fetch.MaxUnpackedBytes} {
		if err := os.Truncate(font, size); err != nil {
			t.Fatal(err)
		}
		r, f := run(t, w, "~/pdf-skill")
		if f != nil {
			t.Fatal(f)
		}
		if size < fetch.MaxUnpackedBytes {
			if b := r.Ext.Bundle.Binary; len(b) != 1 || int64(len(b[0].Data)) != size || r.Installable() != 0 {
				t.Fatal("large binary was not kept under the total limit")
			}
		} else if r.Installable() != NotIncomplete || len(r.Ext.Bundle.Binary) != 0 {
			t.Fatal("local bundle did not enforce the total size limit")
		}
	}
}

func TestPluginDoesNotKeepBinary(t *testing.T) {
	w := newWorld(t)
	files := pluginFiles()
	files["logo.png"] = "\x89PNG\x00"
	files["skills/summarize/font.ttf"] = "\x00\x01\x00\x00"
	w.skillRepo("acme", "notes", "HEAD", files)
	r, f := run(t, w, "github.com/acme/notes")
	if f != nil {
		t.Fatal(f)
	}
	if r.Plugin == nil || r.Ext.Bundle.Binary != nil {
		t.Fatal("plugin unexpectedly kept binary resources")
	}
	for _, ext := range r.Parts {
		if ext.Bundle != nil && ext.Bundle.Binary != nil {
			t.Fatal("plugin part unexpectedly kept binary resources")
		}
	}
}

func TestKeySetMergesAtCapacity(t *testing.T) {
	var keys keySet
	keys.add("API_KEY", "First description", false, true)
	for i := 1; i < maxKeys; i++ {
		keys.add(fmt.Sprintf("KEY_%d", i), "", false, false)
	}
	keys.add("EXTRA_KEY", "", true, true)
	keys.add("api_key", "Later description", true, false)
	keys.add("Api_Key", "", false, false)
	if len(keys.keys) != maxKeys {
		t.Fatalf("got %d keys, want %d", len(keys.keys), maxKeys)
	}
	want := Key{Name: "API_KEY", Description: "First description", Secret: true, Required: true}
	if got := keys.keys[0]; got != want {
		t.Errorf("first key = %+v, want %+v", got, want)
	}
}
