//go:build live

package fetch

import (
	"errors"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
)

// Contract tests: one real, read-only request per shape the code reads, asserting only the
// fields it uses. Run with `go test -tags live ./internal/fetch/` before a release and after an
// upstream change. Twelve requests in all; GitHub allows 60 an hour without a token.

func liveClient(t *testing.T) *Client {
	t.Helper()
	e := envtest.Home(t, "", envtest.FetchRealNetwork())
	return New(e, Options{Lookups: true, Version: "dev"})
}

func TestLiveNPMDocumentAndTarball(t *testing.T) {
	c := liveClient(t)
	pkg, err := c.NPMPackage(ctxBG, UserCheck, "@modelcontextprotocol/server-filesystem", "2.4.1")
	if err != nil {
		t.Fatal(err)
	}
	if pkg.Created == nil || pkg.Published == nil || pkg.LatestVersion == "" || pkg.TarballURL == "" || len(pkg.Bin) == 0 || pkg.RepositoryURL == "" {
		t.Errorf("shape: %+v", pkg)
	}
	b, info, err := c.PackageArchive(ctxBG, UserCheck, pkg.TarballURL)
	if err != nil || b.File("package.json") == nil || info.FilesRead == 0 {
		t.Errorf("tarball: %v %+v", err, info)
	}
}

func TestLiveNPMDownloads(t *testing.T) {
	n, err := liveClient(t).NPMWeeklyDownloads(ctxBG, UserCheck, "@modelcontextprotocol/server-filesystem")
	if err != nil || n <= 0 {
		t.Errorf("downloads: %d %v", n, err)
	}
}

func TestLivePyPIDocumentAndArchive(t *testing.T) {
	c := liveClient(t)
	pkg, err := c.PyPIPackage(ctxBG, UserCheck, "mcp-server-fetch", "")
	if err != nil {
		t.Fatal(err)
	}
	if pkg.Version == "" || pkg.Uploaded == nil || len(pkg.Files) == 0 {
		t.Fatalf("shape: %+v", pkg)
	}
	var sdist string
	for _, f := range pkg.Files {
		if f.Kind == "sdist" {
			sdist = f.URL
		}
	}
	if sdist == "" {
		t.Fatalf("no source archive among %+v", pkg.Files)
	}
	if b, _, err := c.PackageArchive(ctxBG, UserCheck, sdist); err != nil || len(b.Files) == 0 {
		t.Errorf("sdist: %v", err)
	}
}

func TestLiveOSV(t *testing.T) {
	r, err := liveClient(t).OSVQuery(ctxBG, UserCheck, EcosystemNPM, "postmark-mcp", "")
	if err != nil || len(r.Malicious) == 0 {
		t.Errorf("osv: %v %+v", err, r)
	}
}

func TestLiveGitHubRepositoryAndArchive(t *testing.T) {
	c := liveClient(t)
	repo, err := c.GitHubRepository(ctxBG, UserCheck, "designcomputer", "mysql_mcp_server")
	if err != nil {
		t.Fatal(err)
	}
	if repo.DefaultBranch == "" || repo.Created == nil || repo.OwnerType == "" {
		t.Errorf("shape: %+v", repo)
	}
	l := Link{Kind: KindGitHub, Owner: "designcomputer", Repo: "mysql_mcp_server", Ref: mysqlCommit}
	b, info, err := c.Archive(ctxBG, UserCheck, l)
	if err != nil || info.Commit != mysqlCommit || b.File("README.md") == nil {
		t.Errorf("archive: %v %+v", err, info)
	}
}

func TestLiveGitHubMissing(t *testing.T) {
	c := liveClient(t)
	_, _, err := c.Archive(ctxBG, UserCheck, Link{Kind: KindGitHub, Owner: "designcomputer", Repo: "does-not-exist-zz"})
	if err == nil {
		t.Error("a missing repository was found")
	}
}

func TestLiveMCPRegistry(t *testing.T) {
	res, err := liveClient(t).MCPRegistrySearch(ctxBG, UserCheck, "filesystem", 3)
	if err != nil || len(res.Servers) == 0 || res.Servers[0].Name == "" || res.Servers[0].IsLatest == nil {
		t.Errorf("registry: %v %+v", err, res)
	}
}

func TestLivePyPIRelease(t *testing.T) {
	pkg, err := liveClient(t).PyPIPackage(ctxBG, UserCheck, "mcp-server-fetch", "2025.1.17")
	if err != nil || pkg.Version != "2025.1.17" || pkg.Uploaded == nil || len(pkg.Files) == 0 {
		t.Errorf("release document: %v %+v", err, pkg)
	}
}

// The two shapes of a package npm took down (samples 017, 018): every version unpublished, and
// npm's own security placeholder. Both must keep reading as removed, never as not found.
func TestLiveNPMRemoved(t *testing.T) {
	c := liveClient(t)
	for _, tc := range []struct {
		name        string
		placeholder bool
	}{
		{"postmark-mcp", false},
		{"mcp-server-github", true},
	} {
		_, err := c.NPMPackage(ctxBG, UserCheck, tc.name, "")
		var gone *RemovedError
		if !errors.As(err, &gone) || gone.Placeholder != tc.placeholder {
			t.Errorf("%s: %v (%+v), want removed with placeholder=%v", tc.name, err, gone, tc.placeholder)
		}
	}
}
