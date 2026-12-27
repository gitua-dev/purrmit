package fetch

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Limits of the listing of a repository (Tree).
const (
	// MaxTreeEntries bounds the entries of a listing, folders included. It is the number GitHub
	// cuts its own answer at (https://docs.github.com/en/rest/git/trees).
	MaxTreeEntries = 100_000
	// MaxTreeBytes bounds the listing as sent. An entry takes about 270 bytes (n8n-io/n8n: 48,579
	// entries in 13.1 MB, prisma/orm: 21,560 in 6.0 MB), so the longest listing takes about 28 MB;
	// this leaves room for paths several times longer. The document is read as a stream: only the
	// entries stay in memory, never the document.
	MaxTreeBytes = 64 << 20
)

// EntryKind is what an entry of a repository is.
type EntryKind uint8

// The kinds of a TreeEntry.
const (
	// EntryFile: a regular file.
	EntryFile EntryKind = iota
	// EntryLink: a symbolic link; its content is the text of its target.
	EntryLink
	// EntrySubmodule: another repository at a commit; it has no content here.
	EntrySubmodule
)

// TreeEntry is one file, link or submodule of a repository. Folders are not listed.
type TreeEntry struct {
	// Path is the path from the root of the repository as GitHub gives it: not cleaned and not
	// sanitized. Files applies the rules of an archive to it.
	Path string
	Kind EntryKind
	// Mode holds the permission bits git keeps: 0o755 for an executable file, else 0o644; 0 for a
	// link and a submodule.
	Mode fs.FileMode
	// Size is the size of the content in bytes; 0 for a submodule.
	Size int64
	// SHA is the hash git names the content by: Files checks what it fetched against it. For a
	// submodule it is the commit of the other repository.
	SHA string
}

// RepoTree is the listing of a repository at one commit.
type RepoTree struct {
	// Commit is the full hash of the commit the listing belongs to.
	Commit string
	// Entries are the files, links and submodules, in the order of the listing.
	Entries []TreeEntry
	// Cut is true when the listing is not whole: GitHub cut it, or it went over MaxTreeEntries or
	// MaxTreeBytes. A file that is not in Entries may then exist all the same.
	Cut bool
}

// errTreeLimit stops the reading of a listing at its limit of bytes.
var errTreeLimit = errors.New("listing over its size limit")

// githubTreeURL is the address of the listing of a repository at a ref, folders opened. A ref may
// hold slashes and is escaped segment by segment.
func githubTreeURL(owner, repo, ref string) string {
	return githubRepoURL(owner, repo) + "/git/trees/" + escapePath(ref) + "?recursive=1"
}

// escapePath escapes each segment of a path with forward slashes.
func escapePath(p string) string {
	parts := strings.Split(p, "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	return strings.Join(parts, "/")
}

// Tree lists the files of a repository at a ref: a branch, a tag, a commit hash, or "" for the
// default branch. It takes one request of the GitHub API, which gives 60 an hour without a token.
//
// The commit comes from the same answer as the listing, so a branch that moves cannot come
// between them: asked for a branch, a tag (an annotated one too), HEAD or a short hash, GitHub
// answers with the full hash of the commit as the "sha" of the listing. Asked for a full hash it
// repeats that hash, also when it is one of a folder or of an annotated tag: no file can be fetched
// at such a hash, so Files then reports every file as failed.
//
// A missing or private repository and a missing ref give a *NotFoundError, a used-up request limit
// a *RateLimitedError with its reset time.
func (c *Client) Tree(ctx context.Context, p Purpose, owner, repo, ref string) (*RepoTree, error) {
	if err := (Link{Owner: owner, Repo: repo, Ref: ref}).validForArchive(); err != nil {
		return nil, err
	}
	if err := c.gate(p, classOwn); err != nil {
		return nil, err
	}
	if ref == "" {
		ref = "HEAD"
	}
	rq := request{method: "GET", url: githubTreeURL(owner, repo, ref), accept: "application/vnd.github+json"}
	if isCommitHash(ref) {
		// The answer to a full hash the repository does not have.
		rq.missing = http.StatusUnprocessableEntity
	}
	resp, err := c.do(ctx, rq)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	tree, err := readTree(&ctxReader{ctx: ctx, r: resp.Body}, MaxTreeEntries, MaxTreeBytes)
	if err != nil {
		if cerr := ctx.Err(); cerr != nil {
			return nil, cerr
		}
		return nil, &RegistryDownError{Registry: "GitHub", Cause: errors.Join(ErrBadBody, err)}
	}
	if isCommitHash(ref) && tree.Commit != ref {
		return nil, badBody("api.github.com")
	}
	return tree, nil
}

// treeLimitReader fails with errTreeLimit instead of giving more than n bytes.
type treeLimitReader struct {
	r io.Reader
	n int64
}

func (l *treeLimitReader) Read(p []byte) (int, error) {
	if l.n <= 0 {
		// Something may be left, or the document ends exactly here.
		var one [1]byte
		n, err := l.r.Read(one[:])
		if n > 0 {
			return 0, errTreeLimit
		}
		return 0, err
	}
	n, err := l.r.Read(p[:min(int64(len(p)), l.n)])
	l.n -= int64(n)
	return n, err
}

// readTree reads the document of a listing entry by entry. Over a limit it stops and gives what
// was listed so far, marked as cut; the entries come after the hash in the document, so a
// listing cut there still has its commit. Any other shape is an error, never a shorter listing.
func readTree(r io.Reader, maxEntries int, maxBytes int64) (*RepoTree, error) {
	dec := json.NewDecoder(&treeLimitReader{r: r, n: maxBytes})
	out := &RepoTree{}
	var truncated *bool
	listed, stopped := false, false
	err := func() error {
		if err := wantDelim(dec, '{'); err != nil {
			return err
		}
		for dec.More() {
			key, err := dec.Token()
			if err != nil {
				return err
			}
			switch key {
			case "sha":
				err = dec.Decode(&out.Commit)
			case "truncated":
				err = dec.Decode(&truncated)
			case "tree":
				if listed {
					return errors.New("two listings")
				}
				listed = true
				if stopped, err = readEntries(dec, out, maxEntries); stopped {
					return nil
				}
			default:
				var skip json.RawMessage
				err = dec.Decode(&skip)
			}
			if err != nil {
				return err
			}
		}
		if err := wantDelim(dec, '}'); err != nil {
			return err
		}
		if _, err := dec.Token(); !errors.Is(err, io.EOF) {
			return errors.New("text after the document")
		}
		return nil
	}()
	switch {
	case errors.Is(err, errTreeLimit) && listed:
		stopped = true
	case err != nil:
		return nil, err
	}
	if !isCommitHash(out.Commit) || !listed || truncated == nil && !stopped {
		return nil, errors.New("not a listing")
	}
	out.Cut = stopped || *truncated
	return out, nil
}

// wantDelim reads the next token, which must be d.
func wantDelim(dec *json.Decoder, d json.Delim) error {
	t, err := dec.Token()
	if err != nil {
		return err
	}
	if t != d {
		return errors.New("not a listing")
	}
	return nil
}

// readEntries reads the array of entries; stopped is true when it holds more than maxEntries.
func readEntries(dec *json.Decoder, out *RepoTree, maxEntries int) (stopped bool, err error) {
	if err := wantDelim(dec, '['); err != nil {
		return false, err
	}
	for n := 0; dec.More(); n++ {
		if n == maxEntries {
			return true, nil
		}
		var raw struct {
			Path string `json:"path"`
			Mode string `json:"mode"`
			Type string `json:"type"`
			SHA  string `json:"sha"`
			Size *int64 `json:"size"`
		}
		if err := dec.Decode(&raw); err != nil {
			return false, err
		}
		mode, err := strconv.ParseUint(raw.Mode, 8, 32)
		if err != nil || raw.Path == "" || !isCommitHash(raw.SHA) {
			return false, errors.New("an entry without its path, mode or hash")
		}
		e := TreeEntry{Path: raw.Path, SHA: raw.SHA}
		switch {
		case raw.Type == "tree":
			continue
		case raw.Type == "commit":
			e.Kind = EntrySubmodule
		case raw.Type != "blob" || raw.Size == nil || *raw.Size < 0:
			return false, errors.New("an entry of an unknown type or without its size")
		case mode == 0o120000:
			e.Kind, e.Size = EntryLink, *raw.Size
		default:
			e.Mode, e.Size = 0o644, *raw.Size
			if mode&0o111 != 0 {
				e.Mode = 0o755
			}
		}
		out.Entries = append(out.Entries, e)
	}
	return false, wantDelim(dec, ']')
}
