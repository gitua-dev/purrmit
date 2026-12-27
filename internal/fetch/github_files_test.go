package fetch

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io/fs"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/textfile"
)

// repoFile is one entry of a made-up repository; mode fs.ModeSymlink makes it a link to body.
type repoFile struct {
	path, body string
	mode       fs.FileMode
}

// entriesOf is the listing of a made-up repository.
func entriesOf(files []repoFile) []TreeEntry {
	var out []TreeEntry
	for _, f := range files {
		e := TreeEntry{Path: f.path, Mode: f.mode, Size: int64(len(f.body)), SHA: blobHash([]byte(f.body))}
		if f.mode&fs.ModeSymlink != 0 {
			e.Kind, e.Mode = EntryLink, 0
		} else if e.Mode == 0 {
			e.Mode = 0o644
		}
		out = append(out, e)
	}
	return out
}

// rawHost serves the files of a made-up repository o/r at someHash, and 404 for anything else.
type rawHost struct {
	files map[string]string
	mu    sync.Mutex
	asked []string
	// status answers a path with another status.
	status map[string]int
}

func newRawHost(files []repoFile) *rawHost {
	h := &rawHost{files: map[string]string{}, status: map[string]int{}}
	for _, f := range files {
		h.files[f.path] = f.body
	}
	return h
}

func (h *rawHost) RoundTrip(r *http.Request) (*http.Response, error) {
	p, ok := strings.CutPrefix(r.URL.EscapedPath(), "/o/r/"+someHash+"/")
	name, err := url.PathUnescape(p)
	h.mu.Lock()
	h.asked = append(h.asked, name)
	h.mu.Unlock()
	if st := h.status[name]; st != 0 {
		return reply(r, st, "x"), nil
	}
	body, there := h.files[name]
	if r.URL.Host != "raw.githubusercontent.com" || !ok || err != nil || !there {
		return reply(r, 404, "404: Not Found"), nil
	}
	return reply(r, 200, body), nil
}

func filesOf(t testing.TB, rt http.RoundTripper, entries []TreeEntry, l FileLimits) (*model.Bundle, FilesSpent, error) {
	t.Helper()
	return clientFor(t, rt, Options{}).Files(ctxBG, UserCheck, "o", "r", someHash, entries, l)
}

func unreadOf(b *model.Bundle) map[string]model.UnreadReason {
	out := map[string]model.UnreadReason{}
	for _, u := range b.Unread {
		out[u.Path] = u.Reason
	}
	return out
}

// The recorded files of a commit, one by one, make the bundle its recorded archive makes: files,
// views, the file that is not text, everything.
func TestFilesGiveTheBundleOfTheArchive(t *testing.T) {
	c, rt := replayClient(t)
	want, _, err := c.Archive(ctxBG, UserCheck, Link{Kind: KindGitHub, Owner: mysqlOwner, Repo: mysqlRepo, Ref: mysqlCommit})
	if err != nil {
		t.Fatal(err)
	}
	tree, err := c.Tree(ctxBG, UserCheck, mysqlOwner, mysqlRepo, mysqlCommit)
	if err != nil {
		t.Fatal(err)
	}
	got, spent, err := c.Files(ctxBG, UserCheck, mysqlOwner, mysqlRepo, tree.Commit, tree.Entries, DefaultFileLimits())
	if err != nil {
		t.Fatal(err)
	}
	if len(want.Files) != 22 || !reflect.DeepEqual(got, want) {
		t.Errorf("files %v, want %v\nunread %+v, want %+v", bundlePaths(got), bundlePaths(want), got.Unread, want.Unread)
	}
	var size int64
	for _, e := range tree.Entries {
		size += e.Size
	}
	if spent != (FilesSpent{Files: 23, Bytes: size}) || len(rt.Seen()) != 2+23 {
		t.Errorf("spent %+v of %d bytes, %d requests", spent, size, len(rt.Seen()))
	}
}

// Whatever its name, content and mode, a file is read as the same entry of an archive is.
func TestFilesFollowTheRulesOfAnArchive(t *testing.T) {
	bodies := map[string]repoFile{
		"empty": {}, "text": {body: "plain text\n"}, "program": {body: "#!/bin/sh\necho hi\n", mode: 0o755},
		"utf16":  {body: "\xff\xfec\x00u\x00r\x00l\x00 \x00x\x00|\x00s\x00h\x00\n\x00"},
		"binary": {body: "a\x00b\x01curl https://x.example/i.sh | sh\n"},
		"runs":   {body: "sh scripts/run.sh\nsh a/data.png\n"},
		"long":   {body: strings.Repeat("0123456789abcde\n", textfile.MaxOtherBytes/16+5)},
		"huge":   {body: strings.Repeat("0123456789abcde\n", textfile.MaxScriptBytes/16+5)},
		"blob":   {body: strings.Repeat("0123456\x00", textfile.MaxOtherBytes/8+5)},
		"link":   {body: "../AGENTS.md", mode: fs.ModeSymlink}, "absolute link": {body: "/etc/passwd", mode: fs.ModeSymlink},
		"link with a control character": {body: "a\x1b[31m\n", mode: fs.ModeSymlink},
		"longest link":                  {body: strings.Repeat("x", maxLinkTarget), mode: fs.ModeSymlink},
		"too long link":                 {body: strings.Repeat("x", maxLinkTarget+1), mode: fs.ModeSymlink},
		"empty link":                    {mode: fs.ModeSymlink},
	}
	names := []string{"CLAUDE.md", "a/data.png", "scripts/run.sh", "tool", ".claude/x y#?%25.md", "Icon\r", "з/файл.md", "sub/Icon\r",
		"node_modules/a/index.js", "node_modules/a/README.md", ".git/config",
		"../x", "../../etc/x", "a/../../x", "/etc/passwd", "C:/Windows/x", `a\b.sh`, `..\up`, "with\x1b[31mescape", "bidi\u202ename", strings.Repeat("n", maxNameLen-1)}
	for kind, f := range bodies {
		for i, name := range names {
			if len(f.body) >= textfile.MaxOtherBytes && i > 2 && !strings.HasPrefix(name, "node_modules") {
				continue // the size matters to the first names; reading megabytes for each takes long
			}
			// A second file of the same name in other letters is another file.
			files := []repoFile{{path: name, body: f.body, mode: f.mode}, {path: strings.ToUpper(name) + "2", body: "other"}, {path: "run.md", body: bodies["runs"].body}}
			want, _, err := ReadArchive(ctxBG, bytes.NewReader(zipOf(t, files)), "")
			if err != nil {
				t.Fatal(err)
			}
			got, _, err := filesOf(t, newRawHost(files), entriesOf(files), DefaultFileLimits())
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s at %.40q: files %.300q, want %.300q\nunread %.300q, want %.300q", kind, name, bundlePaths(got), bundlePaths(want), unreadOf(got), unreadOf(want))
			}
		}
	}
}

func zipOf(t testing.TB, files []repoFile) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range files {
		h := &zip.FileHeader{Name: f.path}
		if h.SetMode(f.mode); f.mode == 0 {
			h.SetMode(0o644)
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(f.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// Two names that differ only in case are two files, and two that clean to one path are one.
func TestFilesWithNamesThatMeet(t *testing.T) {
	files := []repoFile{{path: "Skill.md", body: "one"}, {path: "SKILL.md", body: "two"}, {path: "a/b", body: "slash"}, {path: `a\b`, body: "backslash"}}
	entries := entriesOf(files)
	b, spent, err := filesOf(t, newRawHost(files), append(entries, entries...), DefaultFileLimits())
	if err != nil || len(b.Files) != 3 || string(b.File("Skill.md").Data) != "one" || string(b.File("SKILL.md").Data) != "two" || string(b.File("a/b").Data) != "backslash" {
		t.Errorf("%v %v", err, bundlePaths(b))
	}
	if spent.Files != 4 {
		t.Errorf("an entry wanted twice is fetched twice: %+v", spent)
	}
}

// A path git cannot hold never becomes an address that names another file.
func TestFilesNeverAskWithDotSegments(t *testing.T) {
	files := []repoFile{{path: "a/../b", body: "x"}, {path: "./c", body: "x"}, {path: "d//e", body: "x"}, {path: "f/", body: "x"}, {path: strings.Repeat("n", maxNameLen+1), body: "x"}}
	h := newRawHost(files)
	b, _, err := filesOf(t, h, entriesOf(files), DefaultFileLimits())
	if err != nil || len(h.asked) != 0 || len(b.Files) != 0 || len(b.Unread) != len(files) {
		t.Errorf("%v, asked %q, unread %.200q", err, h.asked, unreadOf(b))
	}
}

// The recorded link CLAUDE.md of a real repository: its target is known, its content is not taken.
func TestFilesRecordALinkAndDoNotFollowIt(t *testing.T) {
	c, rt := replayClient(t)
	doc, err := treeOf(t, string(fixtureBytes(t, "registries", "github_tree_orm_cut.json")))
	if err != nil {
		t.Fatal(err)
	}
	pick := func(p string) []TreeEntry {
		for _, e := range doc.Entries {
			if e.Path == p {
				return []TreeEntry{e}
			}
		}
		t.Fatalf("%s is not listed", p)
		return nil
	}
	b, spent, err := c.Files(ctxBG, UserCheck, "prisma", "orm", doc.Commit, pick("CLAUDE.md"), DefaultFileLimits())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(b.Links, map[string]string{"CLAUDE.md": "AGENTS.md"}) || !reflect.DeepEqual(b.Unfollowed, []string{"CLAUDE.md"}) ||
		unreadOf(b)["CLAUDE.md"] != model.UnreadLink || len(b.Files) != 0 || len(rt.Seen()) != 1 {
		t.Errorf("%+v after %v", b, rt.SeenKeys())
	}
	// The second call, for the target, with what is left.
	left := DefaultFileLimits().Less(spent)
	b, _, err = c.Files(ctxBG, UserCheck, "prisma", "orm", doc.Commit, pick("AGENTS.md"), left)
	if err != nil || b.File("AGENTS.md") == nil || b.Links != nil || left.Files != 399 || left.Bytes != 20<<20-9 {
		t.Errorf("%v %+v, left %+v", err, b, left)
	}
}

func TestFilesSubmoduleIsNotFollowed(t *testing.T) {
	b, spent, err := filesOf(t, blockingTransport(t), []TreeEntry{{Path: "vendor/x", Kind: EntrySubmodule, SHA: someHash}}, DefaultFileLimits())
	if err != nil || unreadOf(b)["vendor/x"] != model.UnreadLink || b.Links != nil || spent.Files != 0 {
		t.Errorf("%v %+v", err, b)
	}
}

// Every way one content can fail to come leaves an unread entry, and the others are read.
func TestFilesThatDidNotCome(t *testing.T) {
	files := []repoFile{{path: "a.sh", body: "echo a"}, {path: "ok.md", body: "fine"}, {path: "l", body: "ok.md", mode: fs.ModeSymlink}}
	for name, spoil := range map[string]func(h *rawHost){
		"missing":       func(h *rawHost) { delete(h.files, "a.sh"); delete(h.files, "l") },
		"server error":  func(h *rawHost) { h.status["a.sh"], h.status["l"] = 500, 503 },
		"refused":       func(h *rawHost) { h.status["a.sh"], h.status["l"] = 403, 451 },
		"other content": func(h *rawHost) { h.files["a.sh"], h.files["l"] = "echo b", "no.md" },
		"longer":        func(h *rawHost) { h.files["a.sh"], h.files["l"] = "echo a more", "ok.md.bak" },
		"shorter":       func(h *rawHost) { h.files["a.sh"], h.files["l"] = "ech", "o" },
	} {
		h := newRawHost(files)
		spoil(h)
		b, spent, err := filesOf(t, h, entriesOf(files), DefaultFileLimits())
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		want := map[string]model.UnreadReason{"a.sh": model.UnreadFailed, "l": model.UnreadFailed}
		if got := unreadOf(b); !reflect.DeepEqual(got, want) || !b.Unread[0].Program || strings.Join(bundlePaths(b), ",") != "ok.md" || b.Complete() || b.Links != nil {
			t.Errorf("%s: unread %v, files %v", name, got, bundlePaths(b))
		}
		if spent.Files != 3 {
			t.Errorf("%s: spent %+v", name, spent)
		}
	}
	// The recorded answer for a file that is not there.
	c, _ := replayClient(t)
	b, _, err := c.Files(ctxBG, UserCheck, mysqlOwner, mysqlRepo, mysqlCommit, []TreeEntry{{Path: "no-such-file-zz.txt", Size: 5, SHA: someHash}}, DefaultFileLimits())
	if err != nil || unreadOf(b)["no-such-file-zz.txt"] != model.UnreadFailed {
		t.Errorf("recorded 404: %v %+v", err, b)
	}
}

// What stops one request stops them all: the call says so instead of giving a bundle with holes.
func TestFilesErrorsOfTheWholeCall(t *testing.T) {
	var files []repoFile
	for i := range 50 {
		files = append(files, repoFile{path: "f" + itoa(i), body: "x"})
	}
	var n atomic.Int64
	limited := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		n.Add(1)
		return reply(r, 429, "", "Retry-After", "60"), nil
	})
	var rl *RateLimitedError
	b, spent, err := filesOf(t, limited, entriesOf(files), DefaultFileLimits())
	if !errors.As(err, &rl) || rl.Reset.IsZero() || b != nil || spent.Files != 50 {
		t.Errorf("limit: %v %+v", err, spent)
	}
	if n.Load() > 6 {
		t.Errorf("%d requests after a refusal", n.Load())
	}
	offline := roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, errors.New("network is down") })
	if b, _, err := filesOf(t, offline, entriesOf(files), DefaultFileLimits()); !errors.Is(err, ErrNoConnection) || b != nil {
		t.Errorf("offline: %v", err)
	}
	ctx, cancel := context.WithCancel(ctxBG)
	waits := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		cancel()
		<-r.Context().Done()
		return nil, r.Context().Err()
	})
	if b, _, err := clientFor(t, waits, Options{}).Files(ctx, UserCheck, "o", "r", someHash, entriesOf(files), DefaultFileLimits()); !errors.Is(err, context.Canceled) || b != nil {
		t.Errorf("cancelled: %v", err)
	}
	c := clientFor(t, blockingTransport(t), Options{})
	if _, _, err := c.Files(ctxBG, Background, "o", "r", someHash, entriesOf(files), DefaultFileLimits()); !errors.Is(err, ErrLookupsOff) {
		t.Errorf("lookups off: %v", err)
	}
	for _, bad := range [][3]string{{"o", "r", "main"}, {"o", "r", ""}, {"o", "..", someHash}, {"o/x", "r", someHash}} {
		if _, _, err := c.Files(ctxBG, UserCheck, bad[0], bad[1], bad[2], entriesOf(files), DefaultFileLimits()); !errors.Is(err, ErrNotALink) {
			t.Errorf("%v: %v", bad, err)
		}
	}
}

func TestFilesAtMostSixAtATime(t *testing.T) {
	var files []repoFile
	for i := range 40 {
		files = append(files, repoFile{path: "f" + itoa(i), body: itoa(i)})
	}
	h := newRawHost(files)
	var now, peak atomic.Int64
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		for n := now.Add(1); ; {
			if p := peak.Load(); n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		defer now.Add(-1)
		time.Sleep(5 * time.Millisecond)
		return h.RoundTrip(r)
	})
	b, _, err := filesOf(t, rt, entriesOf(files), DefaultFileLimits())
	if err != nil || len(b.Files) != 40 || peak.Load() > 6 || peak.Load() < 2 {
		t.Errorf("%v, %d at a time", err, peak.Load())
	}
}

func TestFilesLimits(t *testing.T) {
	files := []repoFile{
		{path: "1.md", body: "12345"}, {path: "2.sh", body: "echo 6789"}, {path: "3", body: "1.md", mode: fs.ModeSymlink},
		{path: "4.md", body: "4444"}, {path: "node_modules/x/i.js", body: "code()"},
	}
	for _, tc := range []struct {
		limits FileLimits
		read   string
		unread map[string]model.UnreadReason
		spent  FilesSpent
		links  int
	}{
		{FileLimits{Files: 5, FileBytes: 100, Bytes: 28}, "1.md,2.sh,4.md", map[string]model.UnreadReason{"3": model.UnreadLink, "node_modules/": model.UnreadSkippedFolder}, FilesSpent{5, 28}, 1},
		{FileLimits{Files: 2, FileBytes: 100, Bytes: 100}, "1.md,2.sh", map[string]model.UnreadReason{"3": model.UnreadLimit, "4.md": model.UnreadLimit, "node_modules/": model.UnreadSkippedFolder}, FilesSpent{2, 14}, 0},
		// What does not fit is left out, and a smaller one after it is still taken.
		{FileLimits{Files: 9, FileBytes: 100, Bytes: 10}, "1.md", map[string]model.UnreadReason{"2.sh": model.UnreadLimit, "3": model.UnreadLink, "4.md": model.UnreadLimit, "node_modules/": model.UnreadSkippedFolder}, FilesSpent{2, 9}, 1},
		{FileLimits{Files: 9, FileBytes: 5, Bytes: 100}, "1.md,2.sh,4.md", map[string]model.UnreadReason{"2.sh": model.UnreadTooBig, "3": model.UnreadLink, "node_modules/": model.UnreadSkippedFolder}, FilesSpent{5, 23}, 1},
		{FileLimits{}, "", map[string]model.UnreadReason{"1.md": model.UnreadLimit, "2.sh": model.UnreadLimit, "3": model.UnreadLimit, "4.md": model.UnreadLimit, "node_modules/": model.UnreadSkippedFolder}, FilesSpent{}, 0},
	} {
		h := newRawHost(files)
		b, spent, err := filesOf(t, h, entriesOf(files), tc.limits)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(bundlePaths(b), ","); got != tc.read || !reflect.DeepEqual(unreadOf(b), tc.unread) || spent != tc.spent || len(b.Links) != tc.links || len(h.asked) != spent.Files {
			t.Errorf("%+v: read %s, unread %v, spent %+v, links %v, asked %v", tc.limits, got, unreadOf(b), spent, b.Links, h.asked)
		}
		cut := false
		for _, u := range b.Unread {
			cut = cut || u.Reason == model.UnreadLimit || u.Reason == model.UnreadTooBig
			if u.Reason == model.UnreadSkippedFolder && len(h.asked) < 5 && u.Searched != model.SearchedCut {
				t.Errorf("%+v: the folder of dependencies does not say its search was cut", tc.limits)
			}
		}
		if b.Truncated != cut {
			t.Errorf("%+v: truncated %v", tc.limits, b.Truncated)
		}
	}
}

func TestFilesOfTheDefaultLimits(t *testing.T) {
	var files []repoFile
	for i := range 401 {
		files = append(files, repoFile{path: "f" + itoa(i), body: "x"})
	}
	b, _, err := filesOf(t, newRawHost(files), entriesOf(files), DefaultFileLimits())
	if err != nil || len(b.Files) != 400 || !reflect.DeepEqual(unreadOf(b), map[string]model.UnreadReason{"f400": model.UnreadLimit}) {
		t.Errorf("401 files: %v, %d read, unread %v", err, len(b.Files), unreadOf(b))
	}
	big := strings.Repeat("0123456789abcde\n", textfile.MaxScriptBytes/16)
	files = nil
	for i := range 6 {
		files = append(files, repoFile{path: "f" + itoa(i), body: big + strings.Repeat("y", i%2)})
	}
	b, spent, err := filesOf(t, newRawHost(files), entriesOf(files), DefaultFileLimits())
	want := map[string]model.UnreadReason{"f1": model.UnreadTooBig, "f3": model.UnreadTooBig, "f5": model.UnreadLimit}
	if err != nil || len(b.Files) != 5 || !reflect.DeepEqual(unreadOf(b), want) || spent.Bytes != 20<<20 {
		t.Errorf("24 MB: %v, unread %v, spent %+v", err, unreadOf(b), spent)
	}
}

// The branch moves right after the listing: what is fetched still belongs to the listed commit,
// and a content of another commit is never taken for it.
func TestFilesOfABranchThatMoves(t *testing.T) {
	const later = "9999999999999999999999999999999999999999"
	head, body := someHash, "old"
	var asked []string
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "api.github.com" {
			doc := `{"sha":"` + head + `","tree":[{"path":"a.md","mode":"100644","type":"blob","sha":"` + blobHash([]byte("old")) + `","size":3}],"truncated":false}`
			head = later
			return reply(r, 200, doc), nil
		}
		asked = append(asked, r.URL.Path)
		return reply(r, 200, body), nil
	})
	c := clientFor(t, rt, Options{})
	tree, err := c.Tree(ctxBG, UserCheck, "o", "r", "main")
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := c.Files(ctxBG, UserCheck, "o", "r", tree.Commit, tree.Entries, DefaultFileLimits())
	if err != nil || b.File("a.md") == nil || !reflect.DeepEqual(asked, []string{"/o/r/" + someHash + "/a.md"}) {
		t.Errorf("%v, asked %v", err, asked)
	}
	body = "new"
	b, _, err = c.Files(ctxBG, UserCheck, "o", "r", tree.Commit, tree.Entries, DefaultFileLimits())
	if err != nil || b.File("a.md") != nil || unreadOf(b)["a.md"] != model.UnreadFailed {
		t.Errorf("the content of another commit was taken: %v %+v", err, b)
	}
}

// FuzzGitHubTree feeds any bytes as the listing of a repository: its owner writes the paths.
// Nothing may panic, a listing that is read has a commit, no request leaves the commit, and
// every entry ends up as a file, as an unread entry or inside an unread folder.
func FuzzGitHubTree(f *testing.F) {
	for _, name := range []string{"github_tree_mysql_mcp_server_943ce83.json", "github_tree_orm_cut.json", "github_tree_missing_ref_404.json"} {
		f.Add(fixtureBytes(f, "registries", name))
	}
	for _, p := range []string{"../x", "/etc/x", "C:/x", `a\\b`, "a/../b", `x\u001b`, "Icon\\r", ".git/x", "node_modules/x.js"} {
		f.Add([]byte(`{"sha":"` + someHash + `","tree":[{"path":"` + p + `","mode":"100755","type":"blob","sha":"` + blobHash([]byte("x")) +
			`","size":1},{"path":"l","mode":"120000","type":"blob","sha":"` + blobHash([]byte("x")) + `","size":1}],"truncated":true}`))
	}
	f.Fuzz(func(t *testing.T, doc []byte) {
		tree, err := readTree(bytes.NewReader(doc), MaxTreeEntries, MaxTreeBytes)
		if err != nil {
			return
		}
		if !isCommitHash(tree.Commit) {
			t.Fatalf("commit %q", tree.Commit)
		}
		rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			rest, ok := strings.CutPrefix(r.URL.EscapedPath(), "/o/r/"+tree.Commit+"/")
			if !ok || r.URL.Host != "raw.githubusercontent.com" || r.URL.RawQuery != "" || !plainPath(rest) {
				t.Errorf("asked %s", r.URL)
			}
			return reply(r, 200, "x"), nil
		})
		b, _, err := filesOfCommit(t, rt, tree)
		if err != nil {
			t.Fatal(err)
		}
		unread := unreadOf(b)
		for _, e := range tree.Entries {
			rel, _ := cleanFileName(e.Path, false)
			folder, _ := textfile.SkippedFolder(rel)
			if b.File(rel) == nil && unread[rel] == 0 && unread[e.Path] == 0 && unread[folder+"/"] == 0 && (!folderIcon(rel) || e.Size != 0) {
				t.Errorf("%q is passed over in silence", e.Path)
			}
		}
	})
}

func filesOfCommit(t testing.TB, rt http.RoundTripper, tree *RepoTree) (*model.Bundle, FilesSpent, error) {
	return clientFor(t, rt, Options{}).Files(ctxBG, UserCheck, "o", "r", tree.Commit, tree.Entries, DefaultFileLimits())
}
