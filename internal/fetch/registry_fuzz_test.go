package fetch

import (
	"net/http"
	"testing"
)

// FuzzRegistryDocs feeds any bytes as an npm package document and as a PyPI project document:
// the authors of a package write much of both. Nothing may panic, and a document that is read
// must name a version.
func FuzzRegistryDocs(f *testing.F) {
	for _, name := range []string{"npm_server-filesystem.json", "npm_server-github_deprecated.json", "npm_postmark-mcp_unpublished.json",
		"npm_mcp-server-github_security.json", "pypi_mcp-server-fetch.json", "pypi_mcp-server-fetch_2025.1.17.json"} {
		f.Add(fixtureBytes(f, "registries", name))
	}
	f.Add([]byte(`{"versions":{},"time":{"unpublished":{"time":null}}}`))
	f.Add([]byte(`{"dist-tags":{"latest":"0.0.1-security"},"versions":{"0.0.1-security":{"_npmUser":"npm"}}}`))
	f.Add([]byte(`{"info":{"version":"1","requires_dist":["", ";", "[x]", "mcp ; extra == 'a'"]},"ownership":{"roles":null}}`))
	f.Fuzz(func(t *testing.T, doc []byte) {
		c := clientFor(t, roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return reply(r, 200, string(doc)), nil
		}), Options{Lookups: true})
		if p, err := c.NPMPackage(ctxBG, UserCheck, "x", ""); err == nil && (p.Version == "" || p.LatestVersion == "") {
			t.Errorf("npm read without a version: %+v", p)
		}
		if p, err := c.PyPIPackage(ctxBG, UserCheck, "x", ""); err == nil && p.Version == "" {
			t.Errorf("PyPI read without a version: %+v", p)
		}
	})
}
