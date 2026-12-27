package fetch

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/textfile"
)

// maxFetches is how many files of a repository are fetched at the same time.
const maxFetches = 6

// FileLimits bounds one call of Files. The zero value allows nothing.
type FileLimits struct {
	// Files is how many files and links are fetched.
	Files int
	// FileBytes is how much of one file is read; a longer file is read in part.
	FileBytes int64
	// Bytes is how much is read of all files together.
	Bytes int64
}

// DefaultFileLimits are the limits for all the files taken from one repository.
func DefaultFileLimits() FileLimits {
	return FileLimits{Files: 400, FileBytes: textfile.MaxScriptBytes, Bytes: 20 << 20}
}

// FilesSpent is what a call of Files took of its limits: every file and link it asked for, with
// the bytes it meant to read of them, those that failed included.
type FilesSpent struct {
	Files int
	Bytes int64
}

// Less is what is left of the limits after a call that spent s: the limits of the next call for
// the same repository.
func (l FileLimits) Less(s FilesSpent) FileLimits {
	l.Files -= s.Files
	l.Bytes -= s.Bytes
	return l
}

// rawFileURL is the address of the content of a file at a commit.
func rawFileURL(owner, repo, commit, file string) string {
	return "https://raw.githubusercontent.com/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/" + commit + "/" + escapePath(file)
}

// fileJob is one content to fetch: what becomes of it is decided when all of them are there.
type fileJob struct {
	entry TreeEntry
	// rel is the cleaned path.
	rel string
	// size is how much of the content is read; less than entry.Size for a file read in part.
	size int64
	data []byte
	err  error
}

// Files fetches the wanted entries of a repository (as Tree lists them) at a commit, at most six
// at a time, into a bundle like the one Archive gives: the same rules for names, texts, byte views,
// folders of dependencies and files that are not text. The contents are those git keeps; an archive
// may differ from them where the repository asks git to change line endings or to fill in
// placeholders on export.
//
// Everything comes from that one commit: its full hash is part of every address, and a content
// that does not have the hash of its entry counts as failed.
//
// Nothing wanted is passed over in silence. Every entry is a file of the bundle or an unread entry
// with its reason: a file GitHub did not give (model.UnreadFailed), one left out at a limit
// (model.UnreadLimit, and the bundle is Truncated), one read in part, a name that hides something
// or leaves the repository. A link is not followed: its target goes to model.Bundle.Links and the
// link stays an unread entry. A submodule is an unread entry of the same kind, without a target.
//
// Entries are taken in the order given, so the first ones win when a limit is reached. The
// requests do not count against the limit of the GitHub API. When GitHub stops answering for a
// while, cannot be reached, or ctx is done, the call fails as a whole with that error. What was
// spent of the limits comes back in every case.
func (c *Client) Files(ctx context.Context, p Purpose, owner, repo, commit string, entries []TreeEntry, limits FileLimits) (*model.Bundle, FilesSpent, error) {
	var spent FilesSpent
	if !isCommitHash(commit) {
		return nil, spent, ErrNotALink
	}
	if err := (Link{Owner: owner, Repo: repo}).validForArchive(); err != nil {
		return nil, spent, err
	}
	if err := c.gate(p, classOwn); err != nil {
		return nil, spent, err
	}
	files := newFileSet("", &ArchiveInfo{}, ArchiveOptions{})
	jobs := planFiles(files, entries, limits, &spent)
	if err := c.fetchAll(ctx, owner, repo, commit, jobs); err != nil {
		return nil, spent, err
	}
	for _, j := range jobs {
		switch {
		case j.err != nil:
			files.failed(j.rel, j.entry.Mode)
		case j.entry.Kind == EntryLink:
			files.link(j.rel, string(j.data))
		default:
			files.add(j.rel, j.data, j.entry.Mode, j.size < j.entry.Size)
		}
	}
	return files.bundle(), spent, nil
}

// planFiles sorts the wanted entries: what needs no content is recorded in files at once, the rest
// comes back as jobs within the limits. The sizes of the listing decide, so the outcome does not
// depend on the order the answers come in.
func planFiles(files *fileSet, entries []TreeEntry, limits FileLimits, spent *FilesSpent) []*fileJob {
	var jobs []*fileJob
	wanted := map[string]bool{}
	// planned finds the job of a path, for a second name that reads as the same path ("a\b", "a/b"):
	// the later entry decides, as in an archive.
	planned := map[string]*fileJob{}
	fits := func(size int64) bool {
		if spent.Files >= limits.Files || size > limits.Bytes-spent.Bytes {
			return false
		}
		spent.Files++
		spent.Bytes += size
		return true
	}
	plan := func(e TreeEntry, rel string, size int64) {
		j := &fileJob{entry: e, rel: rel, size: size}
		jobs = append(jobs, j)
		planned[rel] = j
	}
	for _, e := range entries {
		if wanted[e.Path] {
			continue
		}
		wanted[e.Path] = true
		clean := cleanFileName
		if e.Kind != EntryFile {
			clean = cleanEntryName
		}
		rel, why := clean(e.Path, false)
		if why == 0 && !plainPath(e.Path) {
			why = model.UnreadUnsafePath
		}
		if why != 0 {
			if rel == "" {
				rel = e.Path
			}
			files.unsafe(rel, why, e.Mode)
			continue
		}
		if j := planned[rel]; j != nil {
			delete(planned, rel)
			for i := range jobs {
				if jobs[i] == j {
					jobs = append(jobs[:i], jobs[i+1:]...)
					break
				}
			}
		}
		if e.Kind != EntryFile {
			files.supersede(e.Path, false, true)
			switch {
			case e.Kind != EntryLink || e.Size == 0 || e.Size > maxLinkTarget:
			case fits(e.Size):
				plan(e, rel, e.Size)
			default:
				files.leftOut(rel, e.Mode)
			}
			continue
		}
		files.enter(rel)
		size, read := files.accept(rel, e.Size, e.Mode)
		if !read {
			continue
		}
		size = max(min(size, limits.FileBytes), 0)
		if !fits(size) {
			files.leftOut(rel, e.Mode)
			continue
		}
		plan(e, rel, size)
	}
	return jobs
}

// plainPath reports a path without empty, "." and ".." segments. Git keeps no other, and in an
// address such a segment would name another file.
func plainPath(p string) bool {
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

// leftOut records an entry, already entered, that a limit left out.
func (s *fileSet) leftOut(rel string, mode fs.FileMode) {
	if u := s.dependencies(rel); u != nil {
		u.Searched = model.SearchedCut
		return
	}
	n, _ := s.narrow(rel)
	s.cut = true
	s.unread[n] = &model.UnreadEntry{Path: n, Reason: model.UnreadLimit, Files: 1, Program: textfile.Program(n, mode, nil)}
}

// fetchAll fetches the contents of the jobs. A content that did not come is the error of its job;
// an error that would meet every other one too stops them all and is returned.
func (c *Client) fetchAll(ctx context.Context, owner, repo, commit string, jobs []*fileJob) error {
	run, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		wg    sync.WaitGroup
		next  atomic.Int64
		once  sync.Once
		first error
	)
	for range min(maxFetches, len(jobs)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for run.Err() == nil {
				i := int(next.Add(1)) - 1
				if i >= len(jobs) {
					return
				}
				j := jobs[i]
				j.data, j.err = c.file(run, rawFileURL(owner, repo, commit, j.entry.Path), j)
				if errors.Is(j.err, ErrRateLimited) || errors.Is(j.err, ErrNoConnection) {
					once.Do(func() { first = j.err })
					cancel()
				}
			}
		}()
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return err
	}
	return first
}

// file fetches one content: exactly the size its entry says, or its first part for a file read in
// part.
func (c *Client) file(ctx context.Context, address string, j *fileJob) ([]byte, error) {
	data := make([]byte, j.size)
	if j.size > 0 {
		resp, err := c.do(ctx, request{method: "GET", url: address, accept: "application/octet-stream"})
		if err != nil {
			return nil, err
		}
		defer func() { _ = resp.Body.Close() }()
		body := &ctxReader{ctx: ctx, r: resp.Body}
		if _, err := io.ReadFull(body, data); err != nil {
			return nil, &RegistryDownError{Registry: "GitHub", Cause: errors.Join(ErrBadBody, err)}
		}
		if j.size == j.entry.Size {
			if n, err := io.ReadFull(body, make([]byte, 1)); n != 0 || !errors.Is(err, io.EOF) {
				return nil, badBody(hostOf(address))
			}
		}
	}
	if j.size == j.entry.Size && blobHash(data) != j.entry.SHA {
		return nil, badBody(hostOf(address))
	}
	return data, nil
}

// blobHash is the name git gives a content: the SHA-1 of its size and its bytes. It tells whether
// the content is the one the listing means; it proves nothing about who wrote it.
func blobHash(data []byte) string {
	h := sha1.New()
	_, _ = io.WriteString(h, "blob "+strconv.Itoa(len(data))+"\x00")
	_, _ = h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}
