package writeui_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/writeui"
)

func TestInstallOfferMasksConflictingKey(t *testing.T) {
	const (
		tarball  = "https://registry.npmjs.org/@modelcontextprotocol/server-filesystem/-/server-filesystem-2.4.1.tgz"
		search   = "https://registry.modelcontextprotocol.io/v0/servers?search=io.github.modelcontextprotocol%2Fserver-filesystem&limit=50"
		manifest = `{"packages":[{"registryType":"npm","identifier":"@modelcontextprotocol/server-filesystem",
			"environmentVariables":[{"name":"API_KEY","description":"Release description"}]}]}`
	)
	data, err := os.ReadFile(filepath.Join(envtest.RepoRoot(t), "tests", "fixtures", "registries", "mcp-registry_package_server-filesystem.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"API_KEY", "api_key"} {
		t.Run(name, func(t *testing.T) {
			var doc map[string]any
			if err := json.Unmarshal(data, &doc); err != nil {
				t.Fatal(err)
			}
			found := false
			for _, entry := range doc["servers"].([]any) {
				pkg := entry.(map[string]any)["server"].(map[string]any)["packages"].([]any)[0].(map[string]any)
				if pkg["identifier"] == fsPackage && pkg["version"] == "2.4.1" {
					pkg["environmentVariables"] = []map[string]any{
						{"name": name, "description": "Registry description", "isSecret": true, "isRequired": true},
					}
					found = true
				}
			}
			if !found {
				t.Fatal("recorded registry entry is missing")
			}
			reply, err := json.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			rt := envtest.NewReplay(t)
			rt.Add(search, 200, reply)
			rt.Add(tarball, 200, envtest.Codeload(t, "package", "x", "", map[string]string{"dist/server.json": manifest}))
			e := envtest.Home(t, "empty", envtest.FetchTransport(rt))
			report, err := check.Run(t.Context(), e, "npmjs.com/package/"+fsPackage, check.Options{Version: "test"})
			if err != nil {
				t.Fatal(err)
			}
			offer := writeui.New(e).Install.Offer(report)
			want := check.Key{Name: "API_KEY", Description: "Release description", Secret: true, Required: true}
			if offer.Not != 0 || len(offer.Keys) != 1 || offer.Keys[0] != want {
				t.Fatalf("offer reason %q, keys %+v; want one masked key %+v", offer.Not.Code(), offer.Keys, want)
			}
		})
	}
}
