//go:build live

package fetch

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
)

// Contract tests: one real, read-only request per shape the code reads, asserting only the
// fields it uses. Run with `go test -tags live ./internal/fetch/` before a release and after an
// upstream change. A few dozen small requests in all, six of them to the GitHub API, which allows 60 an
// hour without a token.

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

// The listing names the commit, for a hash and for the refs a link can hold, and the files one by
// one make the bundle the archive of that commit makes.
func TestLiveGitHubTreeAndFiles(t *testing.T) {
	c := liveClient(t)
	for _, tc := range []struct{ repo, ref, commit string }{
		{"designcomputer/mysql_mcp_server", mysqlCommit, mysqlCommit},
		// An annotated tag: its commit, not the hash of the tag itself.
		{"spf13/cobra", "v1.9.1", "40b5bc1437a564fc795d388b23835e84f54cd1d1"},
	} {
		owner, repo, _ := strings.Cut(tc.repo, "/")
		tree, err := c.Tree(ctxBG, UserCheck, owner, repo, tc.ref)
		if err != nil {
			t.Fatal(err)
		}
		if tree.Commit != tc.commit || tree.Cut || len(tree.Entries) == 0 {
			t.Fatalf("%s: commit %s, cut %v, %d entries", tc.repo, tree.Commit, tree.Cut, len(tree.Entries))
		}
		if tc.commit != mysqlCommit {
			b, _, err := c.Files(ctxBG, UserCheck, owner, repo, tree.Commit, tree.Entries[:1], DefaultFileLimits())
			if err != nil || len(b.Files) != 1 {
				t.Errorf("%s: %v %+v", tc.repo, err, b)
			}
			continue
		}
		got, _, err := c.Files(ctxBG, UserCheck, owner, repo, tree.Commit, tree.Entries, DefaultFileLimits())
		if err != nil {
			t.Fatal(err)
		}
		want, _, err := c.Archive(ctxBG, UserCheck, Link{Kind: KindGitHub, Owner: owner, Repo: repo, Ref: tree.Commit})
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v, files %v, want %v, unread %+v", tc.repo, err, bundlePaths(got), bundlePaths(want), got.Unread)
		}
	}
	// A moving ref: the commit still opens the files, so it is one, not the hash of a folder.
	tree, err := c.Tree(ctxBG, UserCheck, "prisma", "orm", "")
	if err != nil || tree.Cut || len(tree.Entries) < MaxEntries {
		t.Fatalf("a large repository: %v", err)
	}
	i := slices.IndexFunc(tree.Entries, func(e TreeEntry) bool { return e.Path == "README.md" })
	if i < 0 {
		t.Fatal("no README.md in the listing")
	}
	if b, _, err := c.Files(ctxBG, UserCheck, "prisma", "orm", tree.Commit, tree.Entries[i:i+1], DefaultFileLimits()); err != nil || b.File("README.md") == nil {
		t.Errorf("a file at the commit of the default branch: %v %+v", err, b)
	}
	if _, err := c.Tree(ctxBG, UserCheck, "designcomputer", "mysql_mcp_server", "0123456789012345678901234567890123456789"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a hash that is not there: %v", err)
	}
	if _, err := c.Tree(ctxBG, UserCheck, "designcomputer", "does-not-exist-zz", ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("a missing repository: %v", err)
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
