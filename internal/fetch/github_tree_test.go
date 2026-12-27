package fetch

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"testing"
	"time"
)

const (
	mysqlOwner, mysqlRepo = "designcomputer", "mysql_mcp_server"
	ormCommit             = "2708915d16ce977bc629ab6d2f923948c70c20dc"
	someHash              = "0123456789012345678901234567890123456789"
)

// treeOf reads a listing from a stub that answers any request with doc.
func treeOf(t testing.TB, doc string) (*RepoTree, error) {
	t.Helper()
	c := clientFor(t, roundTripFunc(func(r *http.Request) (*http.Response, error) { return reply(r, 200, doc), nil }), Options{})
	return c.Tree(ctxBG, UserCheck, "o", "r", "")
}

func TestTreeOfARealRepository(t *testing.T) {
	c, rt := replayClient(t)
	tree, err := c.Tree(ctxBG, UserCheck, mysqlOwner, mysqlRepo, mysqlCommit)
	if err != nil {
		t.Fatal(err)
	}
	if tree.Commit != mysqlCommit || tree.Cut || len(tree.Entries) != 23 {
		t.Errorf("commit %s, cut %v, %d entries", tree.Commit, tree.Cut, len(tree.Entries))
	}
	want := TreeEntry{Path: ".env.example", Mode: 0o644, Size: 363, SHA: "6455fe55b0efe8c0d84cbaadfba14034aeb78ea7"}
	if tree.Entries[0] != want {
		t.Errorf("first entry %+v", tree.Entries[0])
	}
	if len(rt.Seen()) != 1 {
		t.Errorf("requests: %v", rt.SeenKeys())
	}
}

// One request gives the listing and the commit it belongs to: for the default branch, a branch
// with a slash and an annotated tag the hash in the listing is the one the commits API names.
func TestTreeNamesTheCommitOfARef(t *testing.T) {
	for _, tc := range []struct{ owner, repo, ref, commit string }{
		{mysqlOwner, mysqlRepo, "", "github_commit_mysql_mcp_server_HEAD.txt"},
		{mysqlOwner, mysqlRepo, "docs/read-only-user", "github_commit_mysql_mcp_server_branch.txt"},
		{"spf13", "cobra", "v1.9.1", "github_commit_cobra_v1.9.1.txt"},
	} {
		c, rt := replayClient(t)
		tree, err := c.Tree(ctxBG, UserCheck, tc.owner, tc.repo, tc.ref)
		if err != nil {
			t.Errorf("%q: %v", tc.ref, err)
			continue
		}
		if want := string(fixtureBytes(t, "registries", tc.commit)); tree.Commit != want {
			t.Errorf("%q: commit %s, want %s", tc.ref, tree.Commit, want)
		}
		if len(rt.Seen()) != 1 {
			t.Errorf("%q: requests %v", tc.ref, rt.SeenKeys())
		}
	}
}

func TestTreeErrors(t *testing.T) {
	c, _ := replayClient(t)
	for _, tc := range []struct{ owner, repo, ref string }{
		{mysqlOwner, "does-not-exist-zz", ""}, {mysqlOwner, mysqlRepo, "no-such-ref-zz"}, {mysqlOwner, mysqlRepo, someHash},
	} {
		if _, err := c.Tree(ctxBG, UserCheck, tc.owner, tc.repo, tc.ref); !errors.Is(err, ErrNotFound) {
			t.Errorf("%+v: %v", tc, err)
		}
	}
	limited := parseHeaderFile(string(fixtureBytes(t, "registries", "github_rate_limit.headers")))
	limited.Set("X-Ratelimit-Remaining", "0")
	c = clientFor(t, roundTripFunc(func(r *http.Request) (*http.Response, error) {
		resp := reply(r, 403, `{"message":"API rate limit exceeded"}`)
		resp.Header = limited
		return resp, nil
	}), Options{})
	var rl *RateLimitedError
	if _, err := c.Tree(ctxBG, UserCheck, "o", "r", ""); !errors.As(err, &rl) || rl.Reset.IsZero() {
		t.Errorf("request limit: %v", err)
	}
	// 422 means "not there" only for a full hash.
	c = clientFor(t, roundTripFunc(func(r *http.Request) (*http.Response, error) { return reply(r, 422, `{}`), nil }), Options{})
	if _, err := c.Tree(ctxBG, UserCheck, "o", "r", "main"); !errors.Is(err, ErrRegistryDown) {
		t.Errorf("422 for a branch: %v", err)
	}
	c = clientFor(t, blockingTransport(t), Options{})
	for _, bad := range [][3]string{{"o/x", "r", ""}, {"o", "..", ""}, {"o", "r", "../x"}, {"o", "r", "a?b"}} {
		if _, err := c.Tree(ctxBG, UserCheck, bad[0], bad[1], bad[2]); !errors.Is(err, ErrNotALink) {
			t.Errorf("%v: %v", bad, err)
		}
	}
	if _, err := c.Tree(ctxBG, Background, "o", "r", ""); !errors.Is(err, ErrLookupsOff) {
		t.Errorf("lookups off: %v", err)
	}
}

func TestTreeKinds(t *testing.T) {
	entry := func(p, mode, typ, size string) string {
		return fmt.Sprintf(`{"path":%q,"mode":%q,"type":%q,"sha":%q%s}`, p, mode, typ, someHash, size)
	}
	doc := `{"sha":"` + someHash + `","tree":[` + strings.Join([]string{
		entry("d", "040000", "tree", ""), entry("d/run", "100755", "blob", `,"size":3`), entry("f", "100644", "blob", `,"size":0`),
		entry("l", "120000", "blob", `,"size":9`), entry("m", "160000", "commit", ""),
	}, ",") + `],"truncated":false}`
	tree, err := treeOf(t, doc)
	if err != nil {
		t.Fatal(err)
	}
	want := []TreeEntry{
		{Path: "d/run", Mode: 0o755, Size: 3, SHA: someHash}, {Path: "f", Mode: 0o644, SHA: someHash},
		{Path: "l", Kind: EntryLink, Size: 9, SHA: someHash}, {Path: "m", Kind: EntrySubmodule, SHA: someHash},
	}
	if fmt.Sprint(tree.Entries) != fmt.Sprint(want) {
		t.Errorf("%+v", tree.Entries)
	}
}

// The recorded listing of a large repository, marked the way the documentation says a listing
// over GitHub's limit is ("If truncated is true in the response then the number of items in the
// tree array exceeded our maximum limit", https://docs.github.com/en/rest/git/trees).
func TestTreeCutByGitHub(t *testing.T) {
	doc := string(fixtureBytes(t, "registries", "github_tree_orm_cut.json"))
	whole, err := treeOf(t, doc)
	if err != nil || whole.Cut || whole.Commit != ormCommit {
		t.Fatalf("%v %+v", err, whole)
	}
	marked := strings.Replace(doc, `"truncated":false`, `"truncated":true`, 1)
	cut, err := treeOf(t, marked)
	if marked == doc || err != nil || !cut.Cut || len(cut.Entries) != len(whole.Entries) {
		t.Errorf("%v %+v", err, cut)
	}
}

func TestTreeDocumentOfAnotherShapeIsAnError(t *testing.T) {
	ok := `{"path":"a","mode":"100644","type":"blob","sha":"` + someHash + `","size":1}`
	head := `{"sha":"` + someHash + `","tree":`
	for name, doc := range map[string]string{
		"empty": "", "html": "<html>", "null": "null", "array": "[]", "no tree": `{"sha":"` + someHash + `","truncated":false}`,
		"no truncated": head + `[` + ok + `]}`, "truncated null": head + `[],"truncated":null}`, "tree null": head + `null,"truncated":false}`,
		"no sha": `{"tree":[],"truncated":false}`, "short sha": `{"sha":"abc","tree":[],"truncated":false}`,
		"cut off in the list": head + `[` + ok, "cut off after the list": head + `[` + ok + `]`, "two lists": head + `[],"tree":[],"truncated":false}`,
		"text after": head + `[],"truncated":false} x`, "null entry": head + `[null],"truncated":false}`,
		"entry without size": head + `[` + strings.Replace(ok, `,"size":1`, "", 1) + `],"truncated":false}`,
		"negative size":      head + `[` + strings.Replace(ok, `:1}`, ":-1}", 1) + `],"truncated":false}`,
		"unknown type":       head + `[` + strings.Replace(ok, "blob", "blub", 1) + `],"truncated":false}`,
		"bad mode":           head + `[` + strings.Replace(ok, "100644", "rw", 1) + `],"truncated":false}`,
	} {
		if tree, err := treeOf(t, doc); !errors.Is(err, ErrRegistryDown) || tree != nil {
			t.Errorf("%s: %v %+v", name, err, tree)
		}
	}
	if tree, err := treeOf(t, head+`[`+ok+`],"truncated":false}`); err != nil || len(tree.Entries) != 1 {
		t.Errorf("the right shape: %v", err)
	}
}

// treeStream writes a listing of n entries without ever holding it, and samples the live heap.
type treeStream struct {
	n, i int
	pad  string
	buf  bytes.Buffer
	sent int64
	last int64
	peak uint64
}

func liveHeap() uint64 {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

func (s *treeStream) Read(p []byte) (int, error) {
	for s.buf.Len() < len(p) && s.i <= s.n {
		switch s.i {
		case s.n:
			s.buf.WriteString(`],"truncated":false}`)
		default:
			if s.i == 0 {
				s.buf.WriteString(`{"sha":"` + someHash + `","url":"https://api.github.com/x","tree":[`)
			} else {
				s.buf.WriteByte(',')
			}
			fmt.Fprintf(&s.buf, `{"path":"packages/nodes-base/nodes/%s%d.ts","mode":"100644","type":"blob","sha":"%s","size":%d,"url":"https://api.github.com/repos/some-owner/some-repository/git/blobs/%s"}`,
				s.pad, s.i, someHash, s.i, someHash)
		}
		s.i++
	}
	n, err := s.buf.Read(p)
	s.sent += int64(n)
	if s.sent-s.last > 8<<20 {
		s.last = s.sent
		s.peak = max(s.peak, liveHeap())
	}
	return n, err
}

func TestTreeOfTheLongestListing(t *testing.T) {
	before := liveHeap()
	s := &treeStream{n: MaxTreeEntries}
	start := time.Now()
	tree, err := readTree(s, MaxTreeEntries, MaxTreeBytes)
	if err != nil || tree.Cut || len(tree.Entries) != MaxTreeEntries {
		t.Fatalf("%v", err)
	}
	if s.sent < 20<<20 || s.sent > MaxTreeBytes/2 {
		t.Errorf("the listing took %d bytes", s.sent)
	}
	if s.peak-before > 40<<20 {
		t.Errorf("%d bytes were held while reading %d", s.peak-before, s.sent)
	}
	t.Logf("%d bytes read in %v, at most %d held", s.sent, time.Since(start), s.peak-before)
	runtime.KeepAlive(tree)
}

func TestTreeOverALimitIsCutNotRefused(t *testing.T) {
	const entries, size = 500, 1 << 20
	tree, err := readTree(&treeStream{n: entries}, entries, size)
	if err != nil || tree.Cut || len(tree.Entries) != entries {
		t.Errorf("exactly at the limit: %v", err)
	}
	tree, err = readTree(&treeStream{n: entries + 1}, entries, size)
	if err != nil || !tree.Cut || len(tree.Entries) != entries || tree.Commit != someHash {
		t.Errorf("one entry too many: %v", err)
	}
	s := &treeStream{n: entries, pad: strings.Repeat("long/", 500)}
	tree, err = readTree(s, entries, size)
	if err != nil || !tree.Cut || len(tree.Entries) == 0 || len(tree.Entries) >= entries || tree.Commit != someHash {
		t.Errorf("too many bytes: %v", err)
	}
	if s.sent > size+1 {
		t.Errorf("%d bytes were read", s.sent)
	}
	// One endless value before the listing leaves nothing to show.
	endless := io.MultiReader(strings.NewReader(`{"sha":"`+someHash+`","url":"`), zeroes{})
	if _, err := readTree(endless, entries, size); !errors.Is(err, errTreeLimit) {
		t.Errorf("a document without a listing: %v", err)
	}
}

type zeroes struct{}

func (zeroes) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = '0'
	}
	return len(p), nil
}
