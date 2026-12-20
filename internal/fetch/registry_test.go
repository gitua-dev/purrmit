package fetch

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"
)

func mustTime(t testing.TB, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func eqTime(t testing.TB, what string, got *time.Time, want string) {
	t.Helper()
	if got == nil {
		t.Errorf("%s: nil, want %s", what, want)
		return
	}
	if !got.Equal(mustTime(t, want)) {
		t.Errorf("%s: %s, want %s", what, got.Format(time.RFC3339Nano), want)
	}
}

func TestNPMPackageLatest(t *testing.T) {
	c, _ := replayClient(t)
	got, err := c.NPMPackage(ctxBG, UserCheck, "@modelcontextprotocol/server-filesystem", "")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "@modelcontextprotocol/server-filesystem" || got.LatestVersion != "2.4.1" || got.Version != "2.4.1" {
		t.Errorf("versions: %+v", got)
	}
	eqTime(t, "created", got.Created, "2024-11-21T19:14:54.330Z")
	eqTime(t, "latest published", got.LatestPublished, "2026-11-27T09:55:29.240Z")
	eqTime(t, "published", got.Published, "2026-11-27T09:55:29.240Z")
	if got.PreviousVersion != "2.4.0" {
		t.Errorf("previous: %q", got.PreviousVersion)
	}
	eqTime(t, "previous published", got.PreviousPublished, "2026-11-18T09:19:39.880Z")
	if got.Deprecated != nil {
		t.Errorf("not deprecated, got %q", *got.Deprecated)
	}
	if want := map[string]string{"mcp-server-filesystem": "dist/index.js"}; !reflect.DeepEqual(got.Bin, want) {
		t.Errorf("bin: %v", got.Bin)
	}
	if got.RepositoryURL != "git+https://github.com/modelcontextprotocol/servers.git" {
		t.Errorf("repository: %q", got.RepositoryURL)
	}
	if got.TarballURL != "https://registry.npmjs.org/@modelcontextprotocol/server-filesystem/-/server-filesystem-2.4.1.tgz" {
		t.Errorf("tarball: %q", got.TarballURL)
	}
	if got.UnpackedSize == nil || *got.UnpackedSize != 233653 {
		t.Errorf("unpacked size: %v", got.UnpackedSize)
	}
	// The repository address feeds the next step.
	if l, ok := RepositoryLink(got.RepositoryURL); !ok || l.Repository() != "modelcontextprotocol/servers" {
		t.Errorf("repository link: %+v %v", l, ok)
	}
}

func TestNPMPackageOlderVersion(t *testing.T) {
	c, _ := replayClient(t)
	got, err := c.NPMPackage(ctxBG, UserCheck, "@modelcontextprotocol/server-filesystem", "2.4.0")
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != "2.4.0" || got.LatestVersion != "2.4.1" || got.PreviousVersion != "2.3.0" {
		t.Errorf("%+v", got)
	}
	if _, err := c.NPMPackage(ctxBG, UserCheck, "@modelcontextprotocol/server-filesystem", "9.9.9"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a version the package does not have: %v", err)
	}
}

func TestNPMPackageDeprecated(t *testing.T) {
	c, _ := replayClient(t)
	got, err := c.NPMPackage(ctxBG, UserCheck, "@modelcontextprotocol/server-github", "")
	if err != nil {
		t.Fatal(err)
	}
	want := "Archived and unmaintained; no security guarantees. See https://github.com/modelcontextprotocol/servers-archived"
	if got.Deprecated == nil || *got.Deprecated != want {
		t.Fatalf("deprecated: %v", got.Deprecated)
	}
	if got.LatestVersion != "2025.4.8" {
		t.Errorf("latest: %s", got.LatestVersion)
	}
}

func TestNPMPackageMissing(t *testing.T) {
	c, _ := replayClient(t)
	_, err := c.NPMPackage(ctxBG, UserCheck, "@modelcontextprotocol/server-does-not-exist-zz", "")
	var nf *NotFoundError
	if !errors.Is(err, ErrNotFound) || !errors.As(err, &nf) || nf.Host != "registry.npmjs.org" {
		t.Fatalf("want a NotFoundError for npm, got %v", err)
	}
}

func TestNPMWeeklyDownloads(t *testing.T) {
	c, _ := replayClient(t)
	n, err := c.NPMWeeklyDownloads(ctxBG, UserCheck, "@modelcontextprotocol/server-filesystem")
	if err != nil || n != 1311433 {
		t.Fatalf("downloads: %d, %v", n, err)
	}
}

func TestPyPIPackage(t *testing.T) {
	c, _ := replayClient(t)
	got, err := c.PyPIPackage(ctxBG, UserCheck, "mcp-server-fetch", "")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "mcp-server-fetch" || got.Version != "2026.11.27" || got.Yanked || got.YankedReason != "" {
		t.Errorf("%+v", got)
	}
	// The first file of the release (the wheel) fixes the upload time.
	eqTime(t, "uploaded", got.Uploaded, "2026-11-27T09:53:29.644728Z")
	if got.PreviousVersion != "2026.11.18" {
		t.Errorf("previous: %q", got.PreviousVersion)
	}
	eqTime(t, "previous uploaded", got.PreviousUploaded, "2026-11-18T09:15:44.385433Z")
	if len(got.Files) != 2 {
		t.Fatalf("files: %+v", got.Files)
	}
	byKind := map[string]PyPIFile{}
	for _, f := range got.Files {
		byKind[f.Kind] = f
	}
	sd, wh := byKind["sdist"], byKind["bdist_wheel"]
	if sd.Filename != "mcp_server_fetch-2026.11.27.tar.gz" || sd.Size == nil || *sd.Size != 206959 ||
		sd.URL != "https://files.pythonhosted.org/packages/45/1a/059b1f93810a12387857b883941d99aa521331227d6f73a280723f6a1832/mcp_server_fetch-2026.11.27.tar.gz" {
		t.Errorf("sdist: %+v", sd)
	}
	if wh.Filename != "mcp_server_fetch-2026.11.27-py3-none-any.whl" || wh.Size == nil || *wh.Size != 45937 {
		t.Errorf("wheel: %+v", wh)
	}
}

func TestPyPIPackageMissing(t *testing.T) {
	c, _ := replayClient(t)
	if _, err := c.PyPIPackage(ctxBG, UserCheck, "mcp-server-does-not-exist-zz", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestOSVQuery(t *testing.T) {
	c, _ := replayClient(t)
	mal, err := c.OSVQuery(ctxBG, UserCheck, EcosystemNPM, "postmark-mcp", "")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(mal.Malicious, []string{"MAL-2025-47604"}) || len(mal.Vulnerable) != 0 || mal.Clean() {
		t.Errorf("malicious: %+v", mal)
	}

	vuln, err := c.OSVQuery(ctxBG, UserCheck, EcosystemNPM, "@modelcontextprotocol/server-filesystem", "0.6.2")
	if err != nil {
		t.Fatal(err)
	}
	want := []OSVVuln{
		{ID: "GHSA-hc55-p739-j48w", Aliases: []string{"CVE-2025-53110"}},
		{ID: "GHSA-q66q-fx2p-7w4m", Aliases: []string{"CVE-2025-53109"}},
	}
	if len(vuln.Malicious) != 0 || !reflect.DeepEqual(vuln.Vulnerable, want) {
		t.Errorf("vulnerable: %+v", vuln)
	}

	clean, err := c.OSVQuery(ctxBG, UserCheck, EcosystemPyPI, "mcp-server-fetch", "2025.1.17")
	if err != nil {
		t.Fatal(err)
	}
	if !clean.Clean() {
		t.Errorf("clean: %+v", clean)
	}
}

func TestGitHubRepository(t *testing.T) {
	c, _ := replayClient(t)
	got, err := c.GitHubRepository(ctxBG, UserCheck, "anthropics", "skills")
	if err != nil {
		t.Fatal(err)
	}
	if got.FullName != "anthropics/skills" || got.DefaultBranch != "main" || got.Archived || got.OwnerType != "Organization" {
		t.Errorf("%+v", got)
	}
	eqTime(t, "created", got.Created, "2025-09-22T15:53:31Z")
	eqTime(t, "pushed", got.Pushed, "2026-12-03T05:36:07Z")

	_, err = c.GitHubRepository(ctxBG, UserCheck, "modelcontextprotocol", "does-not-exist-zz")
	var nf *NotFoundError
	if !errors.Is(err, ErrNotFound) || !errors.As(err, &nf) || nf.Host != "api.github.com" {
		t.Fatalf("missing repository: %v", err)
	}
}

func TestMCPRegistrySearch(t *testing.T) {
	c, _ := replayClient(t)
	res, err := c.MCPRegistrySearch(ctxBG, UserCheck, "filesystem", 3)
	if err != nil {
		t.Fatal(err)
	}
	got := res.Servers
	if !res.More {
		t.Errorf("the recorded answer carries a nextCursor: More must be set")
	}
	if len(got) != 3 {
		t.Fatalf("servers: %d", len(got))
	}
	first := got[0]
	if first.Name != "com.pulsemcp/remote-filesystem" || first.Version != "0.1.2" ||
		first.RepositoryURL != "https://github.com/pulsemcp/mcp-servers" || first.Subfolder != "experimental/remote-filesystem" {
		t.Errorf("first: %+v", first)
	}
	if first.IsLatest == nil || *first.IsLatest || got[2].IsLatest == nil || !*got[2].IsLatest {
		t.Errorf("isLatest flags: %v %v", first.IsLatest, got[2].IsLatest)
	}
	if len(first.Packages) != 1 {
		t.Fatalf("packages: %+v", first.Packages)
	}
	pk := first.Packages[0]
	if pk.RegistryType != "npm" || pk.Identifier != "remote-filesystem-mcp-server" || pk.RuntimeHint != "npx" || pk.Version != "0.1.2" {
		t.Errorf("package: %+v", pk)
	}
	byName := map[string]MCPEnvVar{}
	for _, ev := range pk.EnvVars {
		byName[ev.Name] = ev
	}
	if len(byName) != 8 {
		t.Errorf("env vars: %d", len(byName))
	}
	if ev := byName["GCS_BUCKET"]; !ev.Required || ev.Secret {
		t.Errorf("GCS_BUCKET: %+v", ev)
	}
	if ev := byName["GCS_PRIVATE_KEY"]; ev.Required || !ev.Secret {
		t.Errorf("GCS_PRIVATE_KEY: %+v", ev)
	}
	if ev := byName["GCS_PROJECT_ID"]; ev.Required || ev.Secret {
		t.Errorf("GCS_PROJECT_ID: %+v", ev)
	}
}

func TestMCPRegistrySearchNoMatch(t *testing.T) {
	c, _ := replayClient(t)
	res, err := c.MCPRegistrySearch(ctxBG, UserCheck, "zzqqxxnotaserver", 3)
	if err != nil {
		t.Fatal(err)
	}
	if res.Servers == nil || len(res.Servers) != 0 || res.More {
		t.Fatalf("no match must be an empty list without More, got %#v", res)
	}
}

func TestNamesAreValidatedBeforeAnyRequest(t *testing.T) {
	c := clientFor(t, blockingTransport(t), Options{Lookups: true})
	if _, err := c.NPMPackage(ctxBG, UserCheck, "../etc", ""); !errors.Is(err, ErrNotALink) {
		t.Errorf("npm name: %v", err)
	}
	if _, err := c.NPMPackage(ctxBG, UserCheck, "ok", "1/../2"); !errors.Is(err, ErrNotALink) {
		t.Errorf("npm version: %v", err)
	}
	if _, err := c.PyPIPackage(ctxBG, UserCheck, "a/b", ""); !errors.Is(err, ErrNotALink) {
		t.Errorf("pypi name: %v", err)
	}
	if _, err := c.GitHubRepository(ctxBG, UserCheck, "o", ".."); !errors.Is(err, ErrNotALink) {
		t.Errorf("github repo: %v", err)
	}
	if _, err := c.OSVQuery(ctxBG, UserCheck, "Maven", "x", ""); !errors.Is(err, ErrNotALink) {
		t.Errorf("osv ecosystem: %v", err)
	}
	if _, err := c.MCPRegistrySearch(ctxBG, UserCheck, "", 3); !errors.Is(err, ErrNotALink) {
		t.Errorf("empty search: %v", err)
	}
	if _, _, err := c.PackageArchive(ctxBG, UserCheck, "https://evil.example/x.tgz"); !errors.Is(err, ErrNotALink) {
		t.Errorf("archive host: %v", err)
	}
	if _, _, err := c.Archive(ctxBG, UserCheck, Link{Kind: KindNPM, Name: "x"}); !errors.Is(err, ErrNotALink) {
		t.Errorf("archive of a non-GitHub link: %v", err)
	}
}

func TestPreviousVersionRules(t *testing.T) {
	// A pre-release, a deprecated version and a later one are never offered as "previous".
	doc := npmDoc{
		Time: map[string]json.RawMessage{},
		Versions: map[string]json.RawMessage{
			"1.0.0": []byte(`{}`), "1.1.0-beta.1": []byte(`{}`), "1.1.0": []byte(`{"deprecated":"old"}`),
			"1.2.0": []byte(`{}`), "1.3.0": []byte(`{}`),
		},
	}
	set := func(v, ts string) { doc.Time[v] = []byte(`"` + ts + `"`) }
	set("1.0.0", "2026-01-01T00:00:00.000Z")
	set("1.1.0-beta.1", "2026-01-05T00:00:00.000Z")
	set("1.1.0", "2026-01-10T00:00:00.000Z")
	set("1.2.0", "2026-01-20T00:00:00.000Z")
	set("1.3.0", "2026-01-30T00:00:00.000Z")
	if v, _ := npmPrevious(doc, "1.2.0"); v != "1.0.0" {
		t.Errorf("previous of 1.2.0: %q", v)
	}
	if v, _ := npmPrevious(doc, "1.3.0"); v != "1.2.0" {
		t.Errorf("previous of 1.3.0: %q", v)
	}
	if v, _ := npmPrevious(doc, "1.0.0"); v != "" {
		t.Errorf("nothing before 1.0.0, got %q", v)
	}
	for v, want := range map[string]bool{
		"1.0": false, "2026.11.27": false, "1.0.post1": false, "1.0a1": true, "1.0.0b2": true,
		"1.0rc1": true, "1.0.dev3": true, "2.0.0.alpha": true, "1.0+local": false,
	} {
		if isPyPIPreRelease(v) != want {
			t.Errorf("isPyPIPreRelease(%q) = %v", v, !want)
		}
	}
}
