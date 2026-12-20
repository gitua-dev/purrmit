package check

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
)

// The manifests of a repository are the author's files: no input may panic, and whatever they
// say stays a clean line.
func FuzzManifests(f *testing.F) {
	for _, seed := range []string{
		`{"name":"@acme/notes","dependencies":{"@modelcontextprotocol/sdk":"1"}}`,
		`{"name":"x","private":true,"workspaces":["a"],"mcpName":"io.github.x/y"}`,
		"[project]\nname = \"notes\"\ndependencies = [\"mcp[cli]>=1\"]\n",
		"[tool.poetry]\nname = \"n\"\n[tool.poetry.dependencies]\nfastmcp = \"1\"\n",
		`{"name":"io.github.a/b","packages":[{"registryType":"npm","identifier":"@a/b"}]}`,
		`{"name":"m","metadata":{"pluginRoot":"./p"},"plugins":[{"name":"a","source":"a"},{"name":"b","source":{"source":"local","path":"./../x"}}]}`,
		`{"name":"a` + string(rune(0x202e)) + `b","dependencies":{"fastmcp":"1"}}`,
		`{"bin":{"a":"./dist/a.js","b":"..\\x"},"main":"index.js","exports":{".":{"import":"./esm/i.js","require":["./cjs/i.js"]}}}`,
		"node ${CLAUDE_PLUGIN_ROOT}/server/index.js ./run.sh",
		`{"mcpServers":["./config/x.json",{"a":{}}],"commands":{"s":{"source":"./c/s.md"},"t":"./t.md"},"agents":"./../x","skills":["./"]}`,
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		for _, m := range []*manifest{parsePackageJSON(data), parsePyproject(data), parseRegistryEntry(data)} {
			if m == nil {
				continue
			}
			if m.name == "" && m.registry != "" || m.name != "" && m.registry == "" {
				t.Fatalf("a package name without its registry: %+v", m)
			}
		}
		out := map[string]*pluginRef{}
		readMarketplace(data, PluginClaudeCode, "", out)
		for dir := range out {
			if dir == ".." || len(dir) >= 3 && dir[:3] == "../" {
				t.Fatalf("a catalog led outside the repository: %q", dir)
			}
		}
		b := &model.Bundle{Files: []model.BundleFile{
			{Path: "package.json", Data: data}, {Path: "pyproject.toml", Data: data}, {Path: "a/pyproject.toml", Data: data}, {Path: "b/server.json", Data: data},
			{Path: ".claude-plugin/marketplace.json", Data: data}, {Path: ".lsp.json", Data: data}, {Path: "monitors/monitors.json", Data: data},
		}}
		_ = things(b)
		// The programs a manifest starts stay paths of the bundle.
		for _, p := range packageEntries(b) {
			if p == "" || p == ".." || strings.HasPrefix(p, "../") || strings.HasPrefix(p, "/") {
				t.Fatalf("an entry outside the bundle: %q", p)
			}
		}
		parts := []model.Extension{{Launch: &model.Launch{Command: string(data), Args: strings.Fields(string(data))}}}
		for _, p := range partEntries(parts) {
			if p == "" || p == ".." || strings.HasPrefix(p, "../") || strings.HasPrefix(p, "/") {
				t.Fatalf("a part entry outside the bundle: %q", p)
			}
		}
		// The parts a manifest names stay paths of the plugin.
		if doc, err := formats.Parse(data, formats.JSON); err == nil {
			for _, p := range clients.PluginDeclaredParts(doc.Root) {
				if p == "" || p == ".." || strings.HasPrefix(p, "../") || strings.HasPrefix(p, "/") {
					t.Fatalf("a declared part outside the plugin: %q", p)
				}
			}
			_ = clients.PluginServerDecls(doc.Root, func(rel string) *formats.Node {
				if rel == ".lsp.json" || rel == "monitors/monitors.json" {
					return doc.Root
				}
				return nil
			})
		}
		b.Unread = []model.UnreadEntry{{Path: "dist/", Reason: model.UnreadSkippedFolder}, {Path: "x", Reason: model.UnreadLimit, More: true}}
		markEntries(b, packageEntries(b))
	})
}
