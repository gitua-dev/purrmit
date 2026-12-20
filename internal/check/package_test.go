package check

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
)

// Checks of npm and PyPI packages use recorded registry answers and archives.

const (
	osvURL           = "https://api.osv.dev/v1/query"
	fsDoc            = "https://registry.npmjs.org/@modelcontextprotocol%2Fserver-filesystem"
	fsTarball        = "https://registry.npmjs.org/@modelcontextprotocol/server-filesystem/-/server-filesystem-2.4.1.tgz"
	fsPublished      = "2026-11-27T09:55:29.240Z"
	fsPrevious       = "2026-11-18T09:19:39.880Z"
	githubOldTarball = "https://registry.npmjs.org/@modelcontextprotocol/server-github/-/server-github-2025.4.8.tgz"
)

func osvBody(eco, name, version string) string {
	b := `{"package":{"name":"` + name + `","ecosystem":"` + eco + `"}`
	if version != "" {
		b += `,"version":"` + version + `"`
	}
	return b + "}"
}

// worldAt is a world whose clock reads at.
func worldAt(t *testing.T, at string) *world {
	t.Helper()
	rt := envtest.NewReplay(t)
	now, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		t.Fatal(err)
	}
	e := envtest.Home(t, "", envtest.FetchTransport(rt), func(o *env.Options) { o.Now = func() time.Time { return now } })
	return &world{t: t, rt: rt, env: e}
}

func runLookups(t *testing.T, w *world, link string, lookups bool) (*Report, *Failure) {
	t.Helper()
	r, err := Run(context.Background(), w.env, link, Options{Version: "test", Lookups: lookups})
	if err == nil {
		return r, nil
	}
	var f *Failure
	if !errors.As(err, &f) {
		t.Fatalf("not a Failure: %v", err)
	}
	return nil, f
}

func findingIDs(ext *model.Extension) []string {
	var out []string
	for _, f := range ext.Findings {
		out = append(out, f.ID)
	}
	return out
}

func finding(ext *model.Extension, id string) *model.Finding {
	for i := range ext.Findings {
		if ext.Findings[i].ID == id {
			return &ext.Findings[i]
		}
	}
	return nil
}

// npmPackage builds a package tarball (root folder "package/", as npm packs it).
func npmPackage(t *testing.T, files map[string]string) []byte {
	return envtest.Codeload(t, "package", "x", "", files)
}

func TestNPMPackageLatest(t *testing.T) {
	w := newWorld(t)
	r, f := runLookups(t, w, "https://www.npmjs.com/package/@modelcontextprotocol/server-filesystem", true)
	if f != nil {
		t.Fatalf("failed: %v", f)
	}
	p := r.Package
	if p == nil || p.Registry != "npm" || p.Name != "@modelcontextprotocol/server-filesystem" || p.Version != "2.4.1" || !p.LooksLikeServer || p.Removed != nil {
		t.Fatalf("package: %+v", p)
	}
	if p.Published == nil || p.Published.Format(time.RFC3339) != "2026-11-27T09:55:29Z" {
		t.Errorf("published %v", p.Published)
	}
	if r.Ext.Kind != model.KindLocalServer || r.Ext.Launch == nil || strings.Join(r.Ext.Launch.Args, " ") != "-y @modelcontextprotocol/server-filesystem@2.4.1" {
		t.Errorf("record: %+v", r.Ext)
	}
	if r.Ext.Description != "MCP server for filesystem access" {
		t.Errorf("description %q", r.Ext.Description)
	}
	pub := r.Publisher
	if pub == nil || pub.Owner != "@modelcontextprotocol" || pub.CI != "github" || pub.Created == nil || pub.Downloads == nil || *pub.Downloads <= 0 {
		t.Errorf("publisher: %+v", pub)
	}
	if r.Lists != ListsClean || len(r.Missing) != 0 {
		t.Errorf("lists %v, missing %+v", r.Lists, r.Missing)
	}
	if r.FilesRead == 0 || r.Address != "npmjs.com/package/@modelcontextprotocol/server-filesystem" {
		t.Errorf("files %d, address %q", r.FilesRead, r.Address)
	}
	// A popular server's own files raise nothing: a false alarm here is one on every user.
	if r.Verdict() != model.VerdictOK {
		t.Errorf("verdict %v, findings %v", r.Verdict(), findingIDs(&r.Ext))
	}
}

// A release under 72 hours old is worth a look and names the previous version.
func TestNPMFreshRelease(t *testing.T) {
	published, _ := time.Parse(time.RFC3339Nano, fsPublished)
	for _, tc := range []struct {
		after time.Duration
		fresh bool
		hours string
	}{
		{5 * time.Hour, true, "5"}, {30 * time.Minute, true, "0"}, {71*time.Hour + 59*time.Minute, true, "71"}, {72 * time.Hour, false, ""},
	} {
		w := worldAt(t, published.Add(tc.after).Format(time.RFC3339Nano))
		r, f := runLookups(t, w, "npmjs.com/package/@modelcontextprotocol/server-filesystem", true)
		if f != nil {
			t.Fatalf("failed: %v", f)
		}
		got := finding(&r.Ext, checks.FreshRelease)
		if (got != nil) != tc.fresh {
			t.Errorf("%v after: fresh %v, findings %v", tc.after, got != nil, findingIDs(&r.Ext))
			continue
		}
		if got == nil {
			continue
		}
		if got.Params[checks.ParamHours] != tc.hours || got.Params[checks.ParamPrevious] != "2.4.0" ||
			got.Params[checks.ParamPreviousDate] != "2026-11-18T09:19:39Z" || got.Outcome != model.OutcomeWorthALook {
			t.Errorf("%v after: %+v", tc.after, got)
		}
		if r.Verdict() != model.VerdictLook {
			t.Errorf("verdict %v", r.Verdict())
		}
	}
}

func TestNPMDeprecated(t *testing.T) {
	w := newWorld(t)
	w.rt.Add(githubOldTarball, 200, npmPackage(t, map[string]string{"package.json": `{"name":"@modelcontextprotocol/server-github"}`, "dist/index.js": "console.log(1)\n"}))
	w.rt.Add("https://api.npmjs.org/downloads/point/last-week/@modelcontextprotocol/server-github", 200, []byte(`{"downloads":1200}`))
	w.rt.AddPost(osvURL, osvBody("npm", "@modelcontextprotocol/server-github", "2025.4.8"), 200, []byte("{}"))
	r, f := runLookups(t, w, "npmjs.com/package/@modelcontextprotocol/server-github", true)
	if f != nil {
		t.Fatalf("failed: %v", f)
	}
	got := finding(&r.Ext, checks.Deprecated)
	if got == nil || !strings.HasPrefix(got.Evidence, "Archived and unmaintained") || got.Params[checks.ParamYanked] != "" {
		t.Fatalf("deprecated: %+v (findings %v)", got, findingIDs(&r.Ext))
	}
	if !r.Package.LooksLikeServer {
		t.Error("depends on @modelcontextprotocol/sdk: looks like a server")
	}
	// Published by a person: the scope still names who owns it.
	if r.Publisher.Owner != "@modelcontextprotocol" || r.Publisher.CI != "" {
		t.Errorf("publisher %+v", r.Publisher)
	}
}

func TestNPMVulnerableVersion(t *testing.T) {
	w := newWorld(t)
	w.rt.Add("https://registry.npmjs.org/@modelcontextprotocol/server-filesystem/-/server-filesystem-0.6.2.tgz", 200,
		npmPackage(t, map[string]string{"package.json": `{"name":"@modelcontextprotocol/server-filesystem"}`}))
	r, f := runLookups(t, w, "https://www.npmjs.com/package/@modelcontextprotocol/server-filesystem/v/0.6.2", true)
	if f != nil {
		t.Fatalf("failed: %v", f)
	}
	got := finding(&r.Ext, checks.KnownVulnerable)
	if got == nil || r.Lists != ListsFound || r.Verdict() != model.VerdictLook {
		t.Fatalf("lists %v, verdict %v, findings %v", r.Lists, r.Verdict(), findingIDs(&r.Ext))
	}
	if !strings.Contains(got.Params[checks.ParamIDs], "CVE-") {
		t.Errorf("ids should name CVEs: %q", got.Params[checks.ParamIDs])
	}
	if r.Address != "npmjs.com/package/@modelcontextprotocol/server-filesystem/v/0.6.2" || r.Package.Version != "0.6.2" {
		t.Errorf("address %q, version %q", r.Address, r.Package.Version)
	}
}

func TestPyPIPackageLatest(t *testing.T) {
	w := newWorld(t)
	r, f := runLookups(t, w, "https://pypi.org/project/mcp-server-fetch/", true)
	if f != nil {
		t.Fatalf("failed: %v", f)
	}
	p := r.Package
	if p.Registry != "PyPI" || p.Name != "mcp-server-fetch" || p.Version != "2026.11.27" || !p.LooksLikeServer {
		t.Fatalf("package %+v", p)
	}
	if strings.Join(r.Ext.Launch.Args, " ") != "mcp-server-fetch==2026.11.27" || r.Ext.Launch.Command != "uvx" {
		t.Errorf("launch %+v", r.Ext.Launch)
	}
	if r.Publisher.Owner != "dsp" || r.Publisher.Created == nil || r.Publisher.Downloads != nil {
		t.Errorf("publisher %+v", r.Publisher)
	}
	// The wheel is what uvx installs.
	seenWheel := false
	for _, req := range w.rt.Seen() {
		seenWheel = seenWheel || strings.HasSuffix(req.URL.Path, ".whl")
	}
	if !seenWheel {
		t.Error("the wheel was not downloaded")
	}
	if r.Lists != ListsClean || r.Verdict() != model.VerdictOK {
		t.Errorf("lists %v, verdict %v, findings %v", r.Lists, r.Verdict(), findingIDs(&r.Ext))
	}
}

// Samples 017 and 018: npm took the package down. With lookups on, the lists still name it as
// malicious; with them off the check says it is gone and finishes nothing.
func TestRemovedPackages(t *testing.T) {
	for _, tc := range []struct {
		name, link  string
		placeholder bool
		mal         string
	}{
		{"unpublished (017)", "npmjs.com/package/postmark-mcp", false, "MAL-"},
		{"npm placeholder (018)", "https://www.npmjs.com/package/mcp-server-github", true, "MAL-2026-5479"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			r, f := runLookups(t, w, tc.link, true)
			if f != nil {
				t.Fatalf("failed: %v", f)
			}
			if r.Verdict() != model.VerdictBad || r.Package.Removed == nil || r.Package.Removed.Placeholder != tc.placeholder {
				t.Fatalf("verdict %v, package %+v", r.Verdict(), r.Package)
			}
			got := finding(&r.Ext, checks.KnownMalicious)
			if got == nil || !strings.Contains(got.Params[checks.ParamID], tc.mal) {
				t.Errorf("finding %+v", got)
			}
			if r.FilesRead != 0 || r.Ext.Bundle != nil || r.Lists != ListsFound {
				t.Errorf("files %d, lists %v", r.FilesRead, r.Lists)
			}

			w = newWorld(t)
			_, f = runLookups(t, w, tc.link, false)
			if f == nil || f.State != StateRemoved || f.Placeholder != tc.placeholder || f.Registry != "npm" || !f.ListsOff {
				t.Fatalf("lookups off: %+v", f)
			}
			if n := len(w.rt.Seen()); n != 1 {
				t.Errorf("lookups off made %d requests, want only the package document", n)
			}
		})
	}
}

// Sample 015: a package that is not on npm and that no list names is "not found".
func TestMissingPackage(t *testing.T) {
	w := newWorld(t)
	w.rt.Add("https://registry.npmjs.org/@attacker%2Fmcp-postgres", 404, []byte(`{"error":"Not found"}`))
	w.rt.AddPost(osvURL, osvBody("npm", "@attacker/mcp-postgres", ""), 200, []byte("{}"))
	_, f := runLookups(t, w, "npmjs.com/package/@attacker/mcp-postgres", true)
	if f == nil || f.State != StateNotFound || f.Registry != "npm" {
		t.Fatalf("got %+v", f)
	}
	w = newWorld(t)
	_, f = runLookups(t, w, "pypi.org/project/mcp-server-does-not-exist-zz", false)
	if f == nil || f.State != StateNotFound || f.Registry != "PyPI" {
		t.Fatalf("PyPI: got %+v", f)
	}
}

// A version the package does not have is not "no such package", and no list is asked about the
// package as a whole (an entry for another version would read as this one).
func TestMissingVersion(t *testing.T) {
	w := newWorld(t)
	_, f := runLookups(t, w, "npmjs.com/package/@modelcontextprotocol/server-filesystem/v/9.9.9", true)
	if f == nil || f.State != StateNotFound || f.Version != "9.9.9" || f.Registry != "npm" {
		t.Fatalf("got %+v", f)
	}
	if n := len(w.rt.Seen()); n != 1 {
		t.Errorf("%d requests, want only the package document", n)
	}
	// A taken-down package is taken down whatever version the link names.
	w = newWorld(t)
	r, f := runLookups(t, w, "npmjs.com/package/postmark-mcp/v/1.0.16", true)
	if f != nil || r.Verdict() != model.VerdictBad {
		t.Fatalf("removed with a version: %+v %+v", r, f)
	}
}

// With lookups off, a package check asks for its documents and archive without asking
// the open lists or the download counter.
func TestPackageLookupsOff(t *testing.T) {
	w := newWorld(t)
	r, f := runLookups(t, w, "npmjs.com/package/@modelcontextprotocol/server-filesystem", false)
	if f != nil {
		t.Fatalf("failed: %v", f)
	}
	if r.Lists != ListsOff || len(r.Missing) != 0 || r.Publisher.Downloads != nil {
		t.Errorf("lists %v, missing %+v, downloads %v", r.Lists, r.Missing, r.Publisher.Downloads)
	}
	var got []string
	for _, req := range w.rt.Seen() {
		got = append(got, req.Method+" "+req.URL.String())
	}
	want := []string{"GET " + fsDoc, "GET " + fsTarball,
		"GET https://registry.modelcontextprotocol.io/v0/servers?search=io.github.modelcontextprotocol%2Fserver-filesystem&limit=50"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("requests:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A list or a count that does not answer is a missing fact; the check still finishes.
func TestListsDownIsAMissingFact(t *testing.T) {
	w := newWorld(t)
	w.rt.AddPost(osvURL, osvBody("npm", "@modelcontextprotocol/server-filesystem", "2.4.1"), 503, []byte("down"))
	w.rt.Add("https://api.npmjs.org/downloads/point/last-week/@modelcontextprotocol/server-filesystem", 500, []byte("down"))
	r, f := runLookups(t, w, "npmjs.com/package/@modelcontextprotocol/server-filesystem", true)
	if f != nil {
		t.Fatalf("failed: %v", f)
	}
	if r.Lists.Code() != "unknown" || r.Publisher.Downloads != nil || len(r.Missing) != 2 {
		t.Fatalf("lists %v, missing %+v", r.Lists, r.Missing)
	}
	if r.Missing[0].Fact != FactDownloads || r.Missing[1].Fact != FactLists || r.Missing[1].Service != "OSV" {
		t.Errorf("missing %+v", r.Missing)
	}
}

func TestPackageStates(t *testing.T) {
	w := newWorld(t)
	w.env.Transport = envtest.RoundTripFunc(func(*http.Request) (*http.Response, error) { return nil, errors.New("dial: no route") })
	_, f := runLookups(t, w, "npmjs.com/package/left-pad", true)
	if f == nil || f.State != StateNoConnection || f.Host != "npmjs.com" {
		t.Errorf("no connection: %+v", f)
	}
}

// The package check succeeds with an empty PATH and starts no programs.
func TestPackageCheckRunsWithAnEmptyPath(t *testing.T) {
	t.Setenv("PATH", "")
	w := newWorld(t)
	if _, f := runLookups(t, w, "pypi.org/project/mcp-server-fetch", false); f != nil {
		t.Fatalf("failed: %v", f)
	}
}

// The memory of a package check keeps no name in clear.
func TestRememberPackage(t *testing.T) {
	w := newWorld(t)
	r, f := runLookups(t, w, "pypi.org/project/mcp-server-fetch", false)
	if f != nil {
		t.Fatalf("failed: %v", f)
	}
	if err := Remember(w.env, r); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(w.env.StateDir(), "checked.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "mcp-server-fetch") || strings.Contains(string(data), "mcp_server_fetch") {
		t.Errorf("name in clear: %s", data)
	}
}
