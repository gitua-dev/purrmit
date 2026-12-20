package fetch

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"github.com/gitua-dev/purrmit/internal/model"
)

// codeloadURL is the address of the tarball of a repository at a ref ("HEAD" for the default
// branch). Each part is escaped as a path segment; ref may hold slashes (a branch such as
// "feature/x") and is escaped segment by segment.
func codeloadURL(owner, repo, ref string) string {
	if ref == "" {
		ref = "HEAD"
	}
	parts := strings.Split(ref, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return "https://codeload.github.com/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/tar.gz/" + strings.Join(parts, "/")
}

// Archive downloads the repository a GitHub link names, at its ref (the default branch when the
// link has none), into memory and reads it into a bundle. When the link names a folder
// (/tree/<ref>/<path>) or a file, the bundle holds that part only, with paths relative to the
// folder.
//
// Nothing is written to disk and nothing is executed. The limits are MaxCompressedBytes,
// MaxUnpackedBytes and MaxEntries; over one the call stops reading and returns a
// *TooLargeError. A missing or private repository, and a missing ref, give a *NotFoundError;
// cancelling ctx returns the context's error.
func (c *Client) Archive(ctx context.Context, p Purpose, l Link, opts ...ArchiveOptions) (*model.Bundle, ArchiveInfo, error) {
	if l.Kind != KindGitHub {
		return nil, ArchiveInfo{}, ErrNotALink
	}
	if err := l.validForArchive(); err != nil {
		return nil, ArchiveInfo{}, err
	}
	if err := c.gate(p, classOwn); err != nil {
		return nil, ArchiveInfo{}, err
	}
	return c.download(ctx, codeloadURL(l.Owner, l.Repo, l.Ref), l.Path, opts...)
}

// PackageArchive downloads the archive a registry document names (the tarball address of an
// npm version, the source archive or wheel of a PyPI release) and reads it into a bundle under
// the same limits and rules as Archive. The address must be on registry.npmjs.org or
// files.pythonhosted.org, over HTTPS, with a plain path (no ".." or "." segment, no control
// character, no query); anything else is ErrNotALink. A gzip tar (the first folder is stripped) and a zip (a wheel) are
// told apart by their first bytes.
func (c *Client) PackageArchive(ctx context.Context, p Purpose, archiveURL string) (*model.Bundle, ArchiveInfo, error) {
	address, err := validPackageURL(archiveURL)
	if err != nil {
		return nil, ArchiveInfo{}, err
	}
	if err := c.gate(p, classOwn); err != nil {
		return nil, ArchiveInfo{}, err
	}
	return c.download(ctx, address, "")
}

func (c *Client) download(ctx context.Context, address, sub string, opts ...ArchiveOptions) (*model.Bundle, ArchiveInfo, error) {
	resp, err := c.do(ctx, request{method: "GET", url: address, accept: "application/octet-stream"})
	if err != nil {
		return nil, ArchiveInfo{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.ContentLength > MaxCompressedBytes {
		return nil, ArchiveInfo{}, &TooLargeError{Limit: LimitCompressed, Max: MaxCompressedBytes}
	}
	b, info, err := ReadArchive(ctx, resp.Body, sub, opts...)
	if err != nil {
		var src *sourceError
		if errors.As(err, &src) {
			// The connection broke while the body was coming.
			return nil, info, c.transportError(hostOf(address), src.err)
		}
		return nil, info, err
	}
	return b, info, nil
}

// validPackageURL accepts the address of a package archive: HTTPS, one of the two package
// hosts, no userinfo, port, query or fragment, and a path of plain segments. It returns the
// address in its canonical spelling.
func validPackageURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawFragment != "" {
		return "", ErrNotALink
	}
	switch strings.ToLower(u.Hostname()) {
	case "registry.npmjs.org", "files.pythonhosted.org":
	default:
		return "", ErrNotALink
	}
	if segs, err := splitPath(u.EscapedPath(), false); err != nil || len(segs) == 0 {
		return "", ErrNotALink
	}
	return u.String(), nil
}
