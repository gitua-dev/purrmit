package fetch

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/textfile"
)

// Redirects

// A host of the list is not a free pass: a redirect goes to the same host or nowhere.
func TestRedirectToAnotherHostOfTheListIsRefused(t *testing.T) {
	for name, tc := range map[string]struct{ from, target string }{
		"npm registry to npm downloads": {"registry.npmjs.org", "https://api.npmjs.org/x"},
		"npm to pypi":                   {"registry.npmjs.org", "https://pypi.org/pypi/x/json"},
		"pypi to the file host":         {"pypi.org", "https://files.pythonhosted.org/x"},
		"github api to codeload":        {"api.github.com", "https://codeload.github.com/o/r/tar.gz/HEAD"},
		"osv to github":                 {"api.osv.dev", "https://api.github.com/x"},
	} {
		var hits []string
		rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			hits = append(hits, r.URL.String())
			if len(hits) == 1 {
				return reply(r, 302, "", "Location", tc.target), nil
			}
			t.Errorf("%s: the redirect was followed to %s", name, r.URL)
			return reply(r, 200, "{}"), nil
		})
		c := clientFor(t, rt, Options{Lookups: true})
		resp, err := c.do(ctxBG, request{method: "GET", url: "https://" + tc.from + "/start"})
		if err == nil {
			_ = resp.Body.Close()
			t.Errorf("%s: no error", name)
			continue
		}
		if len(hits) != 1 {
			t.Errorf("%s: requests made: %v", name, hits)
		}
	}
}

// Go sets the Referer of the redirected request before the check runs; it is removed.
func TestRedirectCarriesNoReferer(t *testing.T) {
	var seen []*http.Request
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		seen = append(seen, r)
		if len(seen) == 1 {
			return reply(r, 301, "", "Location", "https://registry.npmjs.org/x-renamed"), nil
		}
		return reply(r, 200, npmDocJSON), nil
	})
	c := clientFor(t, rt, Options{Lookups: true})
	if _, err := c.NPMPackage(ctxBG, UserCheck, "x", ""); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 2 {
		t.Fatalf("requests: %d", len(seen))
	}
	if ref := seen[1].Header.Get("Referer"); ref != "" {
		t.Errorf("the second request carries Referer %q", ref)
	}
	if got := seen[1].Header.Get("User-Agent"); got != "purrmit/dev" {
		t.Errorf("User-Agent after the redirect: %q", got)
	}
}

// Archive entry limits

// Folders count toward the limit and the check runs on the bytes, before the directory is built.
func TestZipFolderEntriesCountTowardTheLimit(t *testing.T) {
	entries := make([]zipEntry, MaxEntries+1)
	for i := range entries {
		entries[i] = zipEntry{name: "d" + itoa(i) + "/"}
	}
	b, info, err := read(t, buildZip(t, entries), "")
	var tl *TooLargeError
	if !errors.As(err, &tl) || tl.Limit != LimitEntries || b != nil {
		t.Fatalf("got %v", err)
	}
	if info.Entries != 0 {
		t.Errorf("the records must be counted before any entry is looked at: %+v", info)
	}
}

func TestZipFoldersAtTheLimitAreFine(t *testing.T) {
	entries := make([]zipEntry, MaxEntries)
	for i := range entries {
		entries[i] = zipEntry{name: "d" + itoa(i) + "/"}
	}
	if _, info, err := read(t, buildZip(t, entries), ""); err != nil || info.Entries != MaxEntries {
		t.Fatalf("%v %+v", err, info)
	}
}

// buildTarWithGlobalHeader writes a tar whose first header is a pax global header, as GitHub's.
func buildTarWithGlobalHeader(t testing.TB, n int) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeXGlobalHeader, Name: "pax_global_header", PAXRecords: map[string]string{"comment": mysqlCommit}}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < n; i++ {
		if err := tw.WriteHeader(&tar.Header{Name: "r/f" + itoa(i), Typeflag: tar.TypeReg, Mode: 0o644, Size: 1}); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write([]byte("x"))
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestTarGlobalHeaderCountsTowardTheLimit(t *testing.T) {
	// MaxEntries files plus the global header are MaxEntries+1 headers.
	_, _, err := read(t, buildTarWithGlobalHeader(t, MaxEntries), "")
	var tl *TooLargeError
	if !errors.As(err, &tl) || tl.Limit != LimitEntries {
		t.Fatalf("got %v", err)
	}
	// One header less is at the limit and still fine, and the commit is still read.
	_, info, err := read(t, buildTarWithGlobalHeader(t, MaxEntries-1), "")
	if err != nil || info.Entries != MaxEntries || info.Commit != mysqlCommit {
		t.Fatalf("%v %+v", err, info)
	}
}

// Archive paths

func TestSubPathIsValidated(t *testing.T) {
	data := buildTar(t, []tarEntry{{name: "r/b/x.txt", body: "x"}, {name: "r/a/y.txt", body: "y"}})
	for _, sub := range []string{"/b", "a/../b", "../b", `b\x`, "C:/b", "b/D:x", "b\x00", "b/..", ".."} {
		b, _, err := read(t, data, sub)
		if !errors.Is(err, ErrNotALink) || b != nil {
			t.Errorf("subPath %q: %v", sub, err)
		}
	}
	for sub, want := range map[string]string{"b": "x.txt", "b/": "x.txt", "./b": "x.txt", "a//": "y.txt"} {
		b, _, err := read(t, data, sub)
		if err != nil || len(b.Files) != 1 || b.Files[0].Path != want {
			t.Errorf("subPath %q: %v %v", sub, err, b)
		}
	}
}

func TestArchiveRefusesABadFolderBeforeTheRequest(t *testing.T) {
	c := clientFor(t, blockingTransport(t), Options{Lookups: true})
	l := Link{Kind: KindGitHub, Owner: "o", Repo: "r", Path: "a/../b"}
	if _, _, err := c.Archive(ctxBG, UserCheck, l); !errors.Is(err, ErrNotALink) {
		t.Errorf("%v", err)
	}
}

// A colon in a name is read: the path lives only in memory, and a copy to disk checks its own
// paths. A file hidden behind a drive-like name is checked like any other.
func TestColonInANameIsRead(t *testing.T) {
	data := buildTar(t, []tarEntry{
		{name: "repo/C:/x", body: "drive after the root"},
		{name: "repo/a/c:/y", body: "drive deeper"},
		{name: "repo/ok.txt", body: "ok"},
	})
	b, info, err := read(t, data, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(bundlePaths(b), ","); got != "C:/x,a/c:/y,ok.txt" || info.SkippedUnsafe != 0 || !b.Complete() {
		t.Errorf("kept %v, %+v", got, info)
	}
	z := buildZip(t, []zipEntry{{name: "pkg/D:evil", body: "x"}, {name: "pkg/ok.py", body: "x"}})
	b, info, err = read(t, z, "")
	if err != nil || len(b.Files) != 2 || info.SkippedUnsafe != 0 {
		t.Errorf("zip: %v %v %+v", err, b, info)
	}
}

func TestDuplicatesTheLastEntryDecides(t *testing.T) {
	big := strings.Repeat("a", textfile.MaxScriptBytes+1)
	tests := []struct {
		name    string
		entries []tarEntry
		kept    map[string]string
		binary  []string
		dups    int
		tooBig  int
	}{
		{"text then text", []tarEntry{{name: "r/a.txt", body: "old"}, {name: "r/a.txt", body: "new"}},
			map[string]string{"a.txt": "new"}, nil, 1, 0},
		{"text then binary", []tarEntry{{name: "r/a.txt", body: "old"}, {name: "r/a.txt", body: "a\x00b"}},
			nil, []string{"a.txt"}, 1, 0},
		{"binary then text", []tarEntry{{name: "r/a.txt", body: "a\x00b"}, {name: "r/a.txt", body: "new"}},
			map[string]string{"a.txt": "new"}, nil, 1, 0},
		{"text then one over the limit", []tarEntry{{name: "r/a.txt", body: "old"}, {name: "r/a.txt", body: big}},
			map[string]string{"a.txt": big[:textfile.MaxScriptBytes]}, nil, 1, 1},
		{"text then a symbolic link", []tarEntry{{name: "r/a.txt", body: "old"}, {name: "r/a.txt", typeflag: tar.TypeSymlink, link: "/etc/passwd"}},
			nil, nil, 1, 0},
		{"text then a device", []tarEntry{{name: "r/a.txt", body: "old"}, {name: "r/a.txt", typeflag: tar.TypeChar}},
			nil, nil, 1, 0},
		{"two roots collapse", []tarEntry{{name: "first-root/a.txt", body: "one"}, {name: "second-root/a.txt", body: "two"}, {name: "second-root/b.txt", body: "b"}},
			map[string]string{"a.txt": "one", "b.txt": "b"}, nil, 0, 0},
		{"three times", []tarEntry{{name: "r/a.txt", body: "1"}, {name: "r/a.txt", body: "2"}, {name: "r/a.txt", body: "3"}},
			map[string]string{"a.txt": "3"}, nil, 2, 0},
		{"another name is no duplicate", []tarEntry{{name: "r/a.txt", body: "1"}, {name: "r/b.txt", body: "2"}},
			map[string]string{"a.txt": "1", "b.txt": "2"}, nil, 0, 0},
	}
	// The "two roots" case: the roots are different folders but the stripped path is the same.
	tests[6].entries = []tarEntry{{name: "first-root/a.txt", body: "one"}, {name: "second-root/a.txt", body: "two"}}
	tests[6].kept = map[string]string{"a.txt": "two"}
	tests[6].dups = 1
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b, info, err := read(t, buildTar(t, tc.entries), "")
			if err != nil {
				t.Fatal(err)
			}
			got := map[string]string{}
			for _, f := range b.Files {
				got[f.Path] = string(f.Data)
			}
			if len(got) != len(tc.kept) {
				t.Fatalf("kept %v, want %v", got, tc.kept)
			}
			for p, want := range tc.kept {
				if got[p] != want {
					t.Errorf("%s = %q, want %q", p, got[p], want)
				}
			}
			if strings.Join(info.BinaryFiles, ",") != strings.Join(tc.binary, ",") {
				t.Errorf("binary %v, want %v", info.BinaryFiles, tc.binary)
			}
			if info.Duplicates != tc.dups || info.SkippedTooBig != tc.tooBig {
				t.Errorf("%+v", info)
			}
		})
	}
}

func TestDuplicatesInsideASubFolderAndInAZip(t *testing.T) {
	data := buildTar(t, []tarEntry{
		{name: "r/src/a.txt", body: "old"}, {name: "r/other/a.txt", body: "elsewhere"}, {name: "r/src/a.txt", body: "new"},
	})
	b, info, err := read(t, data, "src")
	if err != nil || len(b.Files) != 1 || string(b.Files[0].Data) != "new" || info.Duplicates != 1 {
		t.Errorf("sub-folder: %v %v %+v", err, b, info)
	}
	z := buildZip(t, []zipEntry{
		{name: "a.py", body: "old"}, {name: "a.py", body: "x\x00y"},
		{name: "b.py", body: "old"}, {name: "b.py", body: "link", mode: fs.ModeSymlink | 0o777},
		{name: "c.py", body: "one"}, {name: "c.py", body: "two"},
	})
	b, info, err = read(t, z, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := bundlePaths(b); len(got) != 1 || got[0] != "c.py" || string(b.Files[0].Data) != "two" ||
		len(info.BinaryFiles) != 1 || info.BinaryFiles[0] != "a.py" || info.Duplicates != 3 {
		t.Errorf("zip: %v %+v", got, info)
	}
}

// Cancellation

// cancelSource hands out data and cancels the context at a chosen read: the read that returns
// the data (atData) or the next one, which would report the end of the stream.
type cancelSource struct {
	data   []byte
	cancel context.CancelFunc
	atData bool
	reads  int
}

func (s *cancelSource) Read(p []byte) (int, error) {
	s.reads++
	if s.reads == 1 {
		if s.atData {
			s.cancel()
		}
		return copy(p, s.data), nil
	}
	if !s.atData {
		s.cancel()
	}
	return 0, io.EOF
}

func TestCancelledBetweenTarEntries(t *testing.T) {
	data := buildTar(t, []tarEntry{{name: "r/a.txt", body: "a"}, {name: "r/b.txt", body: "b"}, {name: "r/c.txt", body: "c"}})
	ctx, cancel := context.WithCancel(ctxBG)
	defer cancel()
	b, info, err := ReadArchive(ctx, &cancelSource{data: data, cancel: cancel, atData: true}, "")
	if !errors.Is(err, context.Canceled) || b != nil {
		t.Fatalf("got %v", err)
	}
	if info.Entries != 0 {
		t.Errorf("an entry was read after the cancel: %+v", info)
	}
}

func TestCancelledBetweenZipEntries(t *testing.T) {
	data := buildZip(t, []zipEntry{{name: "a.py", body: "a"}, {name: "b.py", body: "b"}, {name: "c.py", body: "c"}})
	ctx, cancel := context.WithCancel(ctxBG)
	defer cancel()
	b, info, err := ReadArchive(ctx, &cancelSource{data: data, cancel: cancel}, "")
	if !errors.Is(err, context.Canceled) || b != nil {
		t.Fatalf("got %v", err)
	}
	if info.Entries != 0 {
		t.Errorf("an entry was read after the cancel: %+v", info)
	}
}

// A cancel that lands after the last entry still returns no bundle.
func TestCancelledBeforeTheBundleIsReturned(t *testing.T) {
	data := buildZip(t, nil)
	ctx, cancel := context.WithCancel(ctxBG)
	defer cancel()
	b, _, err := ReadArchive(ctx, &cancelSource{data: data, cancel: cancel}, "")
	if !errors.Is(err, context.Canceled) || b != nil {
		t.Fatalf("got %v %v", err, b)
	}
}

// OSV pagination and response shape

func TestOSVTopLevelMustBeAnObject(t *testing.T) {
	for _, body := range []string{"null", "[]", `"x"`, "5", "true", `[{"vulns":[]}]`, "", "  "} {
		rt := roundTripFunc(func(r *http.Request) (*http.Response, error) { return reply(r, 200, body), nil })
		c := clientFor(t, rt, Options{Lookups: true})
		res, err := c.OSVQuery(ctxBG, UserCheck, EcosystemNPM, "x", "1.0.0")
		if !errors.Is(err, ErrRegistryDown) || !errors.Is(err, ErrBadBody) || res != nil {
			t.Errorf("body %q: %v %v", body, res, err)
		}
	}
}

// pagedOSV serves the two documented pages and checks what the client sends.
func pagedOSV(t *testing.T) (http.RoundTripper, *[]string) {
	t.Helper()
	var bodies []string
	return roundTripFunc(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		switch len(bodies) {
		case 1:
			return reply(r, 200, string(fixtureBytes(t, "registries", "osv_paged_page1.json"))), nil
		case 2:
			return reply(r, 200, string(fixtureBytes(t, "registries", "osv_paged_page2.json"))), nil
		}
		t.Errorf("a third page was asked for")
		return reply(r, 200, "{}"), nil
	}), &bodies
}

func TestOSVFollowsNextPageToken(t *testing.T) {
	rt, bodies := pagedOSV(t)
	c := clientFor(t, rt, Options{Lookups: true})
	res, err := c.OSVQuery(ctxBG, UserCheck, EcosystemNPM, "postmark-mcp", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(*bodies) != 2 {
		t.Fatalf("requests: %v", *bodies)
	}
	const first = `{"package":{"name":"postmark-mcp","ecosystem":"npm"}}`
	const second = `{"package":{"name":"postmark-mcp","ecosystem":"npm"},"page_token":"CgwKCkdIU0EtaGM1NS1wNzM5LWo0OHc"}`
	if (*bodies)[0] != first || (*bodies)[1] != second {
		t.Errorf("request bodies: %v", *bodies)
	}
	if len(res.Malicious) != 1 || res.Malicious[0] != "MAL-2025-47604" || len(res.Vulnerable) != 2 || res.Incomplete || res.Clean() {
		t.Errorf("merged result: %+v", res)
	}
}

func TestOSVStopsAfterFivePagesAndSaysIncomplete(t *testing.T) {
	n := 0
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		n++
		// The documentation allows a page that holds only the token.
		return reply(r, 200, fmt.Sprintf(`{"next_page_token":"t%d"}`, n)), nil
	})
	c := clientFor(t, rt, Options{Lookups: true})
	res, err := c.OSVQuery(ctxBG, UserCheck, EcosystemPyPI, "x", "")
	if err != nil {
		t.Fatal(err)
	}
	if n != maxOSVPages {
		t.Errorf("requests: %d", n)
	}
	if !res.Incomplete || res.Clean() {
		t.Errorf("an unfinished answer is neither complete nor clean: %+v", res)
	}
}

func TestOSVPageWithoutTokenOnThePageLimitIsComplete(t *testing.T) {
	n := 0
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		n++
		if n < maxOSVPages {
			return reply(r, 200, fmt.Sprintf(`{"next_page_token":"t%d"}`, n)), nil
		}
		return reply(r, 200, `{}`), nil
	})
	c := clientFor(t, rt, Options{Lookups: true})
	res, err := c.OSVQuery(ctxBG, UserCheck, EcosystemPyPI, "x", "")
	if err != nil || res.Incomplete || !res.Clean() || n != maxOSVPages {
		t.Errorf("%+v %v after %d", res, err, n)
	}
}

func TestOSVRepeatedTokenIsABadBody(t *testing.T) {
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return reply(r, 200, `{"next_page_token":"same"}`), nil
	})
	c := clientFor(t, rt, Options{Lookups: true})
	if _, err := c.OSVQuery(ctxBG, UserCheck, EcosystemPyPI, "x", ""); !errors.Is(err, ErrBadBody) {
		t.Errorf("%v", err)
	}
}

// Request and archive validation

func TestArchiveValidatesAHandBuiltLink(t *testing.T) {
	c := clientFor(t, blockingTransport(t), Options{Lookups: true})
	for name, l := range map[string]Link{
		"owner dots":      {Kind: KindGitHub, Owner: "..", Repo: "r"},
		"owner slash":     {Kind: KindGitHub, Owner: "o/x", Repo: "r"},
		"repo dot":        {Kind: KindGitHub, Owner: "o", Repo: "."},
		"repo dots":       {Kind: KindGitHub, Owner: "o", Repo: ".."},
		"repo empty":      {Kind: KindGitHub, Owner: "o"},
		"ref dots":        {Kind: KindGitHub, Owner: "o", Repo: "r", Ref: "a/../b"},
		"ref dot segment": {Kind: KindGitHub, Owner: "o", Repo: "r", Ref: "a/./b"},
		"ref newline":     {Kind: KindGitHub, Owner: "o", Repo: "r", Ref: "main\nHost: evil"},
		"ref question":    {Kind: KindGitHub, Owner: "o", Repo: "r", Ref: "main?x=1"},
		"path dots":       {Kind: KindGitHub, Owner: "o", Repo: "r", Path: "../x"},
		"path absolute":   {Kind: KindGitHub, Owner: "o", Repo: "r", Path: "/x"},
	} {
		b, _, err := c.Archive(ctxBG, UserCheck, l)
		if !errors.Is(err, ErrNotALink) || b != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestPackageArchiveValidatesTheAddress(t *testing.T) {
	c := clientFor(t, blockingTransport(t), Options{Lookups: true})
	for _, addr := range []string{
		"https://registry.npmjs.org/a/../b.tgz",
		"https://registry.npmjs.org/a/./b.tgz",
		"https://registry.npmjs.org/a%2F..%2Fb.tgz",
		"https://registry.npmjs.org/a//b.tgz",
		"https://registry.npmjs.org/",
		"https://registry.npmjs.org",
		"https://registry.npmjs.org/a/b.tgz?token=1",
		"https://registry.npmjs.org/a/b.tgz#frag",
		"https://registry.npmjs.org/a/b.tgz?",
		"https://registry.npmjs.org/a\nb.tgz",
		"https://registry.npmjs.org/a\\b.tgz",
		"http://registry.npmjs.org/a/b.tgz",
		"https://files.pythonhosted.org:444/a/b.tgz",
		"https://user@files.pythonhosted.org/a/b.tgz",
		"https://files.pythonhosted.org.evil.example/a/b.tgz",
		"//registry.npmjs.org/a/b.tgz",
		"",
	} {
		if _, _, err := c.PackageArchive(ctxBG, UserCheck, addr); !errors.Is(err, ErrNotALink) {
			t.Errorf("%q: %v", addr, err)
		}
	}
}

func TestRefCandidates(t *testing.T) {
	parse := func(s string) Link {
		l, err := ParseLink(s)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	tests := []struct {
		in   string
		want []RefSplit
	}{
		{"https://github.com/o/r/tree/main/skills/pdf", []RefSplit{
			{"main", "skills/pdf"}, {"main/skills", "pdf"}, {"main/skills/pdf", ""},
		}},
		{"https://github.com/o/r/tree/feature/x", []RefSplit{{"feature", "x"}, {"feature/x", ""}}},
		{"https://github.com/o/r/tree/main", []RefSplit{{"main", ""}}},
		{"https://github.com/o/r/blob/main/skills/pdf/SKILL.md", []RefSplit{
			{"main", "skills/pdf"}, {"main/skills", "pdf"}, {"main/skills/pdf", ""},
		}},
		{"https://github.com/o/r/blob/main/README.md", []RefSplit{{"main", "README.md"}, {"main/README.md", ""}}},
		{"https://github.com/o/r/tree/a/b/c/d/e/f/g", []RefSplit{
			{"a", "b/c/d/e/f/g"}, {"a/b", "c/d/e/f/g"}, {"a/b/c", "d/e/f/g"}, {"a/b/c/d", "e/f/g"},
		}},
		{"https://github.com/o/r", nil},
		{"https://github.com/o/r/issues/5", nil},
	}
	for _, tc := range tests {
		l := parse(tc.in)
		got := l.RefCandidates()
		if len(got) != len(tc.want) {
			t.Errorf("%s: %v, want %v", tc.in, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("%s: %v, want %v", tc.in, got, tc.want)
				break
			}
		}
		if len(got) > 0 && (got[0].Ref != l.Ref || got[0].Path != l.Path) {
			t.Errorf("%s: the first split must be the parsed one: %v vs %q %q", tc.in, got[0], l.Ref, l.Path)
		}
	}
	if got := (Link{Kind: KindNPM, Name: "x", RefPath: "a/b"}).RefCandidates(); got != nil {
		t.Errorf("a non-GitHub link: %v", got)
	}
}

func TestPyPIPackageOfAVersion(t *testing.T) {
	c, rt := replayClient(t)
	got, err := c.PyPIPackage(ctxBG, UserCheck, "mcp-server-fetch", "2025.1.17")
	if err != nil {
		t.Fatal(err)
	}
	requests := rt.Seen()
	if len(requests) != 2 ||
		requests[0].URL.String() != "https://pypi.org/pypi/mcp-server-fetch/2025.1.17/json" ||
		requests[1].URL.String() != "https://pypi.org/pypi/mcp-server-fetch/json" {
		t.Errorf("requests: %v", rt.Seen())
	}
	if got.Name != "mcp-server-fetch" || got.Version != "2025.1.17" || got.Yanked {
		t.Errorf("%+v", got)
	}
	// The wheel was uploaded first.
	eqTime(t, "uploaded", got.Uploaded, "2025-01-17T10:17:03.148291Z")
	if got.PreviousVersion != "2025.1.16" {
		t.Errorf("previous = %q, want 2025.1.16", got.PreviousVersion)
	}
	eqTime(t, "previous uploaded", got.PreviousUploaded, "2025-01-16T19:00:42.277519Z")
	if len(got.Files) != 2 {
		t.Fatalf("files: %+v", got.Files)
	}
	for _, f := range got.Files {
		if !strings.Contains(f.Filename, "2025.1.17") || !strings.HasPrefix(f.URL, "https://files.pythonhosted.org/") || f.Size == nil {
			t.Errorf("file: %+v", f)
		}
	}
	if _, err := c.PyPIPackage(ctxBG, UserCheck, "mcp-server-fetch", "../x"); !errors.Is(err, ErrNotALink) {
		t.Errorf("bad version: %v", err)
	}
}

// Typed HTTP errors

func TestStatusErrorNamesTheHostThatAnswered(t *testing.T) {
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		resp := reply(r, 404, "")
		resp.Request = &http.Request{Method: "GET", URL: &url.URL{Scheme: "https", Host: "Files.PythonHosted.org", Path: "/x"}}
		return resp, nil
	})
	c := clientFor(t, rt, Options{Lookups: true})
	_, err := c.NPMPackage(ctxBG, UserCheck, "x", "")
	var nf *NotFoundError
	if !errors.As(err, &nf) || nf.Host != "files.pythonhosted.org" {
		t.Errorf("%v", err)
	}
}

func TestRetryAfterWinsAndTakesBothForms(t *testing.T) {
	now := envtest.FixedNow
	epoch := fmt.Sprint(now.Add(3 * time.Hour).Unix())
	tests := []struct {
		name    string
		status  int
		headers []string
		want    time.Time
	}{
		{"seconds beat the epoch", 429, []string{"Retry-After", "120", "X-RateLimit-Reset", epoch}, now.Add(2 * time.Minute)},
		{"date beats the epoch", 429, []string{"Retry-After", now.Add(10 * time.Minute).Format(http.TimeFormat), "X-RateLimit-Reset", epoch}, now.Add(10 * time.Minute)},
		{"date on a 403", 403, []string{"Retry-After", now.Add(5 * time.Minute).Format(http.TimeFormat)}, now.Add(5 * time.Minute)},
		{"a date in the past means now", 429, []string{"Retry-After", now.Add(-time.Hour).Format(http.TimeFormat)}, now},
		{"only the epoch", 429, []string{"X-RateLimit-Reset", epoch}, time.Unix(now.Add(3*time.Hour).Unix(), 0)},
		{"a date a week away is not believed", 429, []string{"Retry-After", now.Add(7 * 24 * time.Hour).Format(http.TimeFormat), "X-RateLimit-Reset", epoch}, time.Unix(now.Add(3*time.Hour).Unix(), 0)},
		{"garbage", 429, []string{"Retry-After", "soon"}, time.Time{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
				return reply(r, tc.status, "", tc.headers...), nil
			})
			c := clientFor(t, rt, Options{Lookups: true})
			_, err := c.NPMPackage(ctxBG, UserCheck, "x", "")
			var rl *RateLimitedError
			if !errors.As(err, &rl) {
				t.Fatalf("%v", err)
			}
			if !rl.Reset.Equal(tc.want) {
				t.Errorf("reset %v, want %v", rl.Reset, tc.want)
			}
		})
	}
}

type countingBody struct {
	r io.Reader
	n int
}

func (c *countingBody) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n
	return n, err
}
func (c *countingBody) Close() error { return nil }

func TestForbiddenWithoutLimitHeaders(t *testing.T) {
	rateBody := `{"message":"API rate limit exceeded for 203.0.113.7.","documentation_url":"https://docs.github.com/rest"}`
	secondary := `{"message":"You have exceeded a secondary rate limit. Please wait a few minutes before you try again."}`
	tests := []struct {
		name string
		call func(c *Client) error
		body string
		want error
	}{
		{"github api, limit in the body", func(c *Client) error { _, err := c.GitHubRepository(ctxBG, UserCheck, "o", "r"); return err }, rateBody, ErrRateLimited},
		{"github api, secondary limit", func(c *Client) error { _, err := c.GitHubRepository(ctxBG, UserCheck, "o", "r"); return err }, secondary, ErrRateLimited},
		{"github api, a refusal that is no limit", func(c *Client) error { _, err := c.GitHubRepository(ctxBG, UserCheck, "o", "r"); return err }, `{"message":"Repository access blocked"}`, ErrNotFound},
		{"github api, empty body", func(c *Client) error { _, err := c.GitHubRepository(ctxBG, UserCheck, "o", "r"); return err }, ``, ErrNotFound},
		{"codeload, limit in the body", func(c *Client) error {
			_, _, err := c.Archive(ctxBG, UserCheck, Link{Kind: KindGitHub, Owner: "o", Repo: "r"})
			return err
		}, rateBody, ErrRateLimited},
		{"codeload, plain refusal", func(c *Client) error {
			_, _, err := c.Archive(ctxBG, UserCheck, Link{Kind: KindGitHub, Owner: "o", Repo: "r"})
			return err
		}, `403: Forbidden`, ErrNotFound},
		{"npm is not a GitHub host", func(c *Client) error { _, err := c.NPMPackage(ctxBG, UserCheck, "x", ""); return err }, rateBody, ErrRegistryDown},
		{"pypi", func(c *Client) error { _, err := c.PyPIPackage(ctxBG, UserCheck, "x", ""); return err }, `<html>Blocked</html>`, ErrRegistryDown},
		{"osv", func(c *Client) error { _, err := c.OSVQuery(ctxBG, UserCheck, EcosystemNPM, "x", ""); return err }, ``, ErrRegistryDown},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rt := roundTripFunc(func(r *http.Request) (*http.Response, error) { return reply(r, 403, tc.body), nil })
			c := clientFor(t, rt, Options{Lookups: true})
			err := tc.call(c)
			if !errors.Is(err, tc.want) {
				t.Fatalf("want %v, got %v", tc.want, err)
			}
			var rd *RegistryDownError
			if errors.Is(tc.want, ErrRegistryDown) && (!errors.As(err, &rd) || rd.Registry == "") {
				t.Errorf("the registry's name is missing: %v", err)
			}
		})
	}
}

func TestForbiddenBodyIsReadOnlyToALimit(t *testing.T) {
	// The words that name a limit come after the first 4 KB: they are not read, so this is a
	// refusal and no limit.
	body := strings.Repeat("x", 5000) + "rate limit"
	cb := &countingBody{r: strings.NewReader(body)}
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		resp := reply(r, 403, "")
		resp.Body = cb
		return resp, nil
	})
	c := clientFor(t, rt, Options{Lookups: true})
	_, err := c.GitHubRepository(ctxBG, UserCheck, "o", "r")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("%v", err)
	}
	if cb.n > 4096 {
		t.Errorf("read %d bytes of an error body", cb.n)
	}
}

// walkErrors collects the text of an error and of everything it wraps.
func walkErrors(err error) []string {
	var out []string
	for e := err; e != nil; e = errors.Unwrap(e) {
		out = append(out, e.Error())
	}
	return out
}

func TestNoErrorTextCarriesTheQueryString(t *testing.T) {
	const secret = "my-private-search-words"
	failures := map[string]error{
		"refused":       &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")},
		"dns":           &net.DNSError{Err: "no such host", Name: "registry.modelcontextprotocol.io"},
		"timeout":       stubTimeout{},
		"plain":         errors.New("tls: handshake failure"),
		"wrapped twice": &url.Error{Op: "Get", URL: "https://registry.modelcontextprotocol.io/v0/servers?search=" + secret, Err: errors.New("boom")},
	}
	for name, cause := range failures {
		t.Run(name, func(t *testing.T) {
			rt := roundTripFunc(func(r *http.Request) (*http.Response, error) { return nil, cause })
			c := clientFor(t, rt, Options{Lookups: true})
			_, err := c.MCPRegistrySearch(ctxBG, UserCheck, secret, 3)
			if err == nil {
				t.Fatal("no error")
			}
			for _, text := range walkErrors(err) {
				if strings.Contains(text, secret) || strings.Contains(text, "search=") {
					t.Errorf("an error text carries the query: %q", text)
				}
			}
			if !errors.Is(err, ErrNoConnection) && !errors.Is(err, ErrRegistryDown) {
				t.Errorf("unexpected class: %v", err)
			}
		})
	}
}

// Registry responses

func TestNPMVersionRecordsThatAreNotObjectsAreAbsent(t *testing.T) {
	doc := `{"name":"x","dist-tags":{"latest":"2.0.0"},
		"versions":{"1.0.0":{"dist":{"tarball":"https://registry.npmjs.org/x/-/x-1.0.0.tgz"}},
			"1.1.0":null,"1.2.0":"oops","1.3.0":5,"1.4.0":[],
			"2.0.0":{"dist":{"tarball":"https://registry.npmjs.org/x/-/x-2.0.0.tgz"}}},
		"time":{"created":"2026-01-01T00:00:00.000Z","1.0.0":"2026-01-02T00:00:00.000Z","1.1.0":"2026-01-03T00:00:00.000Z",
			"1.2.0":"2026-01-04T00:00:00.000Z","1.3.0":"2026-01-05T00:00:00.000Z","1.4.0":"2026-01-06T00:00:00.000Z","2.0.0":"2026-02-01T00:00:00.000Z"}}`
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) { return reply(r, 200, doc), nil })
	c := clientFor(t, rt, Options{Lookups: true})
	for _, v := range []string{"1.1.0", "1.2.0", "1.3.0", "1.4.0"} {
		if _, err := c.NPMPackage(ctxBG, UserCheck, "x", v); !errors.Is(err, ErrNotFound) {
			t.Errorf("version %s: %v", v, err)
		}
	}
	got, err := c.NPMPackage(ctxBG, UserCheck, "x", "")
	if err != nil {
		t.Fatal(err)
	}
	// The newest version before 2.0.0 that is a real record: the broken ones are not offered.
	if got.Version != "2.0.0" || got.PreviousVersion != "1.0.0" {
		t.Errorf("%+v", got)
	}
	// A null record of the latest version is a document that cannot be read.
	bad := strings.Replace(doc, `"2.0.0":{"dist":{"tarball":"https://registry.npmjs.org/x/-/x-2.0.0.tgz"}}`, `"2.0.0":null`, 1)
	rt = roundTripFunc(func(r *http.Request) (*http.Response, error) { return reply(r, 200, bad), nil })
	c = clientFor(t, rt, Options{Lookups: true})
	if _, err := c.NPMPackage(ctxBG, UserCheck, "x", ""); !errors.Is(err, ErrBadBody) {
		t.Errorf("null latest: %v", err)
	}
}

func TestNPMPreReleaseIgnoresBuildMetadata(t *testing.T) {
	for v, want := range map[string]bool{
		"1.0.0": false, "1.0.0-rc.1": true, "1.0.0-0": true, "1.0.0+build-5": false,
		"1.0.0+20260101-abc": false, "1.0.0-beta+exp-sha.5114f85": true, "": false,
	} {
		if got := isNPMPreRelease(v); got != want {
			t.Errorf("isNPMPreRelease(%q) = %v", v, got)
		}
	}
	doc := npmDoc{
		Time: map[string]json.RawMessage{},
		Versions: map[string]json.RawMessage{
			"1.0.0+build-5": []byte(`{}`), "1.1.0": []byte(`{}`),
		},
	}
	doc.Time["1.0.0+build-5"] = []byte(`"2026-01-01T00:00:00.000Z"`)
	doc.Time["1.1.0"] = []byte(`"2026-01-10T00:00:00.000Z"`)
	if v, _ := npmPrevious(doc, "1.1.0"); v != "1.0.0+build-5" {
		t.Errorf("a build tag is no pre-release, previous = %q", v)
	}
}

func TestNPMEmptyDeprecatedIsNotDeprecated(t *testing.T) {
	doc := `{"name":"x","dist-tags":{"latest":"1.0.0"},"versions":{"1.0.0":{"deprecated":"","dist":{"tarball":"https://registry.npmjs.org/x/-/x-1.0.0.tgz"}}},"time":{"created":"2026-01-01T00:00:00.000Z","1.0.0":"2026-01-01T00:00:00.000Z"}}`
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) { return reply(r, 200, doc), nil })
	c := clientFor(t, rt, Options{Lookups: true})
	got, err := c.NPMPackage(ctxBG, UserCheck, "x", "")
	if err != nil || got.Deprecated != nil {
		t.Errorf("%v %+v", err, got)
	}
}

func TestMCPIsLatestComesOnlyFromTheRegistrysOwnNamespace(t *testing.T) {
	doc := `{"servers":[
		{"server":{"name":"a/one","version":"1"},"_meta":{"com.example/other":{"isLatest":true}}},
		{"server":{"name":"a/two","version":"1"},"_meta":{"com.example/other":{"isLatest":true},"io.modelcontextprotocol.registry/official":{"isLatest":false}}},
		{"server":{"name":"a/three","version":"1"},"_meta":{"io.modelcontextprotocol.registry/official":{"isLatest":true}}},
		{"server":{"name":"a/four","version":"1"}}],
		"metadata":{"count":4}}`
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) { return reply(r, 200, doc), nil })
	c := clientFor(t, rt, Options{Lookups: true})
	res, err := c.MCPRegistrySearch(ctxBG, UserCheck, "a", 10)
	if err != nil || len(res.Servers) != 4 {
		t.Fatalf("%v %+v", err, res)
	}
	if res.More {
		t.Error("no nextCursor, no More")
	}
	flag := func(s MCPServer) string {
		if s.IsLatest == nil {
			return "nil"
		}
		return fmt.Sprint(*s.IsLatest)
	}
	got := []string{flag(res.Servers[0]), flag(res.Servers[1]), flag(res.Servers[2]), flag(res.Servers[3])}
	if strings.Join(got, ",") != "nil,false,true,nil" {
		t.Errorf("isLatest: %v", got)
	}
}

// Skipped folders

func TestGitHubArchiveReadsDistAndBuild(t *testing.T) {
	data := buildTar(t, []tarEntry{
		{name: "r/dist/index.js", body: "compiled"},
		{name: "r/build/lib/x.py", body: "built"},
		{name: "r/src/a.ts", body: "source"},
		{name: "r/node_modules/dep/i.js", body: "dep"},
		{name: "r/.git/config", body: "[core]"},
		{name: "r/venv/x.py", body: "venv"},
	})
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		resp := reply(r, 200, "")
		resp.Body = io.NopCloser(bytes.NewReader(data))
		return resp, nil
	})
	c := clientFor(t, rt, Options{Lookups: true})
	b, info, err := c.Archive(ctxBG, UserCheck, Link{Kind: KindGitHub, Owner: "o", Repo: "r"})
	if err != nil {
		t.Fatal(err)
	}
	got := bundlePaths(b)
	if strings.Join(got, ",") != "build/lib/x.py,dist/index.js,src/a.ts" || info.SkippedIgnored != 3 {
		t.Errorf("kept %v, %+v", got, info)
	}
}
