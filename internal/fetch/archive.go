package fetch

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"sort"
	"strings"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/textfile"
)

// Limits of reading the files inside an archive. The skip and text rules are shared with
// internal/inventory/bundle.go through internal/textfile.
const (
	// maxNameLen bounds an entry name.
	maxNameLen = 4096
	// maxLinkTarget bounds the target of a symbolic link that is kept (model.Bundle.Links).
	maxLinkTarget = 4096
	// rawSlack is what the decompressed stream may carry above MaxUnpackedBytes: tar headers and
	// padding. The sum of the declared file sizes is the real limit.
	rawSlack = 16 << 20
)

// ArchiveInfo is what the download and the reading of an archive can tell.
type ArchiveInfo struct {
	// Commit is the full commit hash a GitHub tarball names in its header; "" for any other.
	Commit string
	// FilesRead is the number of text files kept in the bundle.
	FilesRead int
	// BinaryFiles are the paths (inside the sub-folder, if one was asked for) of files that are
	// not text. Their bytes are kept only with KeepBinary.
	BinaryFiles []string

	// The entries that were not kept, by reason. Nothing here is an error.
	SkippedLinks    int // symbolic and hard links
	SkippedSpecial  int // devices, pipes and other kinds of entry
	SkippedUnsafe   int // a path that leaves the archive root, is absolute or is not clean text
	SkippedIgnored  int // inside .git, node_modules and the other skipped folders
	SkippedTooBig   int // a text-sized entry over the per-file limit
	SkippedMismatch int // a zip entry whose declared size disagrees with what was read

	// CompressedBytes is how much of the stream was read, UnpackedBytes the sum of the sizes of
	// the regular files, Entries the number of entries seen.
	CompressedBytes int64
	UnpackedBytes   int64
	Entries         int

	// Duplicates counts the entries whose path (after the root is stripped and the sub-folder
	// applied) was already used by an earlier entry. The last one decides, as a plain extraction
	// would leave it: it replaces the earlier file, or removes it when it is not kept (a binary,
	// a link, a file over the limit).
	Duplicates int
}

// FilesSkipped is the number of entries that were seen and not kept for the reasons above
// (binary files are counted apart, in BinaryFiles).
func (i ArchiveInfo) FilesSkipped() int {
	return i.SkippedLinks + i.SkippedSpecial + i.SkippedUnsafe + i.SkippedIgnored + i.SkippedTooBig + i.SkippedMismatch
}

// capState remembers that a limit was crossed, so the error reaches the caller whatever the
// gzip, tar or zip layer made of the failed read.
type capState struct {
	err error
	// src is the first read error of the source itself (a dropped connection), as opposed to a
	// damaged archive.
	src error
}

// sourceError wraps a failure of the source stream, so a caller can tell a broken connection
// from a broken archive.
type sourceError struct{ err error }

func (e *sourceError) Error() string { return "download interrupted: " + e.err.Error() }
func (e *sourceError) Unwrap() error { return e.err }

// capReader fails the read that takes the stream past max bytes.
type capReader struct {
	r     io.Reader
	n     int64
	max   int64
	limit LimitKind
	st    *capState
}

func (c *capReader) Read(p []byte) (int, error) {
	if c.st.err != nil {
		return 0, c.st.err
	}
	n, err := c.r.Read(p)
	c.n += int64(n)
	if err != nil && !errors.Is(err, io.EOF) && c.st.src == nil && c.limit == LimitCompressed {
		c.st.src = err
	}
	if c.n > c.max {
		c.st.err = &TooLargeError{Limit: c.limit, Max: c.max}
		return 0, c.st.err
	}
	return n, err
}

// ArchiveOptions controls which regular files are retained in a bundle.
type ArchiveOptions struct {
	KeepBinary bool
}

// ReadArchive reads a gzip tar archive or a zip from r into a bundle, in memory, under the
// limits of this package. Nothing is written anywhere and nothing is run.
//
// A tar archive has its first folder component stripped (GitHub's "repo-ref/", npm's
// "package/"); a zip is read as it is (a wheel has no common folder). subPath, when not empty,
// narrows the bundle to that folder and makes the paths relative to it.
//
// Only regular files become bundle files. Links, devices and other kinds of entry, and any
// entry whose cleaned path leaves the archive root, is absolute or starts with a drive, are
// skipped and counted in the returned ArchiveInfo. Over a limit the reading stops with a
// *TooLargeError. A subPath that is absolute, has a ".." segment, a backslash or a drive prefix
// is refused with ErrNotALink. The context is checked once per entry: a cancelled call returns
// the context's error. The bundle is nil on error.
func ReadArchive(ctx context.Context, r io.Reader, subPath string, options ...ArchiveOptions) (*model.Bundle, ArchiveInfo, error) {
	var opts ArchiveOptions
	if len(options) > 0 {
		opts = options[len(options)-1]
	}
	var info ArchiveInfo
	sub, err := cleanSubPath(subPath)
	if err != nil {
		return nil, info, err
	}
	st := &capState{}
	comp := &capReader{r: &ctxReader{ctx: ctx, r: r}, max: MaxCompressedBytes, limit: LimitCompressed, st: st}
	br := bufio.NewReaderSize(comp, 64<<10)

	magic, _ := br.Peek(4)
	var bundle *model.Bundle
	switch {
	case bytes.HasPrefix(magic, []byte{0x1f, 0x8b}):
		bundle, err = readTarGz(ctx, br, sub, st, &info, opts)
	case bytes.HasPrefix(magic, []byte("PK")):
		bundle, err = readZip(ctx, br, sub, &info, opts)
	default:
		err = errors.New("neither gzip nor zip")
	}
	info.CompressedBytes = comp.n
	if err != nil {
		if st.err != nil {
			return nil, info, st.err
		}
		if cerr := ctx.Err(); cerr != nil {
			return nil, info, cerr
		}
		if st.src != nil {
			return nil, info, &sourceError{err: st.src}
		}
		var tl *TooLargeError
		if errors.As(err, &tl) {
			return nil, info, err
		}
		return nil, info, fmt.Errorf("%w: %w", ErrBadArchive, err)
	}
	if cerr := ctx.Err(); cerr != nil {
		return nil, info, cerr
	}
	return bundle, info, nil
}

// cleanSubPath checks the folder a caller narrows an archive to and returns it without slashes
// at the ends. A value that is absolute, has a ".." segment, a backslash, a drive prefix or a
// control character is an error: it must never silently become another folder.
func cleanSubPath(sub string) (string, error) {
	if sub == "" {
		return "", nil
	}
	if len(sub) > maxNameLen || strings.HasPrefix(sub, "/") || strings.ContainsRune(sub, '\\') || hasUnsafeRune(sub) {
		return "", ErrNotALink
	}
	for _, seg := range strings.Split(sub, "/") {
		if seg == ".." || hasDrivePrefix(seg) {
			return "", ErrNotALink
		}
	}
	cleaned := path.Clean(sub)
	if cleaned == "." {
		return "", nil
	}
	return cleaned, nil
}

// hasDrivePrefix reports a segment that starts with a Windows drive ("C:").
func hasDrivePrefix(seg string) bool {
	return len(seg) >= 2 && seg[1] == ':' && (seg[0]|0x20 >= 'a' && seg[0]|0x20 <= 'z')
}

func readTarGz(ctx context.Context, br *bufio.Reader, sub string, st *capState, info *ArchiveInfo, opts ArchiveOptions) (*model.Bundle, error) {
	gz, err := gzip.NewReader(br)
	if err != nil {
		return nil, err
	}
	raw := &capReader{r: gz, max: MaxUnpackedBytes + rawSlack, limit: LimitUnpacked, st: st}
	tr := tar.NewReader(raw)
	files := newFileSet(sub, info, opts)

	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		// Every header counts, the global pax header and the folders included.
		info.Entries++
		if info.Entries > MaxEntries {
			return nil, &TooLargeError{Limit: LimitEntries, Max: MaxEntries}
		}
		if hdr.Typeflag == tar.TypeXGlobalHeader {
			if c := hdr.PAXRecords["comment"]; info.Commit == "" && isCommitHash(c) {
				info.Commit = c
			}
			continue
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			files.supersede(hdr.Name, true, false)
			continue
		case tar.TypeSymlink, tar.TypeLink:
			info.SkippedLinks++
			if n := files.supersede(hdr.Name, true, true); n != "" && hdr.Typeflag == tar.TypeSymlink {
				files.link(n, hdr.Linkname)
			}
			continue
		case tar.TypeReg:
		default:
			// Devices, pipes, sparse files and anything else.
			info.SkippedSpecial++
			files.supersede(hdr.Name, true, true)
			continue
		}
		mode := hdr.FileInfo().Mode()
		if hdr.Size < 0 {
			return nil, errors.New("negative entry size")
		}
		info.UnpackedBytes += hdr.Size
		if info.UnpackedBytes > MaxUnpackedBytes {
			return nil, &TooLargeError{Limit: LimitUnpacked, Max: MaxUnpackedBytes}
		}
		rel, why := cleanFileName(hdr.Name, true)
		if why != 0 {
			info.SkippedUnsafe++
			files.unsafe(rel, why, mode)
			continue
		}
		if !files.enter(rel) {
			continue
		}
		size, read := files.accept(rel, hdr.Size, mode)
		if !read {
			continue
		}
		// The declared size has already been charged against the archive limit.
		data := make([]byte, size)
		if _, err := io.ReadFull(tr, data); err != nil {
			return nil, err
		}
		files.add(rel, data, mode, size < hdr.Size)
	}
	// Reading to the end checks the gzip trailer: a stream cut right after the last entry is
	// still a damaged download.
	if _, err := io.Copy(io.Discard, raw); err != nil {
		return nil, err
	}
	return files.bundle(), nil
}

// zipCentralRecord is the signature of a central directory record of a zip.
var zipCentralRecord = []byte("PK\x01\x02")

func readZip(ctx context.Context, br *bufio.Reader, sub string, info *ArchiveInfo, opts ArchiveOptions) (*model.Bundle, error) {
	data, err := io.ReadAll(br)
	if err != nil {
		return nil, err
	}
	// The record count of the end record is not trusted (the standard reader compares only its
	// low 16 bits, then reads records until they stop), so the records are counted in the bytes
	// before the directory is built. A signature inside stored data only makes the count higher.
	if bytes.Count(data, zipCentralRecord) > MaxEntries {
		return nil, &TooLargeError{Limit: LimitEntries, Max: MaxEntries}
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	files := newFileSet(sub, info, opts)
	for _, f := range zr.File {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		// Folders count too.
		info.Entries++
		if info.Entries > MaxEntries {
			return nil, &TooLargeError{Limit: LimitEntries, Max: MaxEntries}
		}
		if strings.HasSuffix(f.Name, "/") {
			files.supersede(f.Name, false, false)
			continue
		}
		mode := f.Mode()
		switch {
		case mode&fs.ModeSymlink != 0:
			info.SkippedLinks++
			if n := files.supersede(f.Name, false, true); n != "" {
				files.link(n, zipLinkTarget(f))
			}
			continue
		case !mode.IsRegular():
			info.SkippedSpecial++
			files.supersede(f.Name, false, true)
			continue
		}
		declared := f.UncompressedSize64
		if declared > MaxUnpackedBytes {
			return nil, &TooLargeError{Limit: LimitUnpacked, Max: MaxUnpackedBytes}
		}
		info.UnpackedBytes += int64(declared)
		if info.UnpackedBytes > MaxUnpackedBytes {
			return nil, &TooLargeError{Limit: LimitUnpacked, Max: MaxUnpackedBytes}
		}
		rel, why := cleanFileName(f.Name, false)
		if why != 0 {
			info.SkippedUnsafe++
			files.unsafe(rel, why, mode)
			continue
		}
		if !files.enter(rel) {
			continue
		}
		size, read := files.accept(rel, int64(declared), mode)
		if !read {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			info.SkippedMismatch++
			files.failed(rel, mode)
			continue
		}
		// Exactly the declared size, then one more read that must find the end: an entry that
		// lies about its size is skipped without unpacking more than it declared. An entry read
		// only in part stops at its part.
		body := make([]byte, size)
		_, err = io.ReadFull(rc, body)
		if err == nil && size == int64(declared) {
			var extra [1]byte
			if n, rerr := rc.Read(extra[:]); n != 0 || !errors.Is(rerr, io.EOF) {
				err = errSizeMismatch
			}
		}
		_ = rc.Close()
		if err != nil {
			info.SkippedMismatch++
			files.failed(rel, mode)
			continue
		}
		files.add(rel, body, mode, size < int64(declared))
	}
	return files.bundle(), nil
}

// zipLinkTarget reads the target of a symbolic link of a zip, which is the body of its entry; ""
// when it is too long or cannot be read.
func zipLinkTarget(f *zip.File) string {
	if f.UncompressedSize64 > maxLinkTarget {
		return ""
	}
	rc, err := f.Open()
	if err != nil {
		return ""
	}
	defer func() { _ = rc.Close() }()
	body, err := io.ReadAll(io.LimitReader(rc, maxLinkTarget+1))
	if err != nil || uint64(len(body)) != f.UncompressedSize64 {
		return ""
	}
	return string(body)
}

var errSizeMismatch = errors.New("entry is longer than it declares")

// fileSet collects the kept files of an archive, and the entries it did not read.
type fileSet struct {
	// imageBytes counts the bytes of the images over textfile.MaxOtherBytes read whole to parse them.
	imageBytes int64
	sub        string
	info       *ArchiveInfo
	files      map[string][]byte
	raw        map[string][]byte
	binary     map[string][]byte
	// exec holds the kept files that carry an executable bit (model.BundleFile.Exec).
	exec map[string]bool
	opts ArchiveOptions
	// seen holds every path (inside the sub-folder) an entry has used so far, kept or not.
	seen map[string]bool
	cut  bool
	// skipped is set when an entry inside the sub-folder was not read (a link, a special file, a
	// folder of dependencies, an unsafe name); binary files are told by binary.
	skipped bool
	// unfollowed holds the links and special files inside the sub-folder (model.Bundle.Unfollowed).
	unfollowed map[string]bool
	// links holds the targets of the symbolic links among them (model.Bundle.Links).
	links map[string]string
	// unread holds the entries inside the sub-folder that were not read, or not read in full
	// (model.Bundle.Unread), by path; a skipped folder is one entry, its path ending in "/".
	unread map[string]*model.UnreadEntry
	// views holds the byte views of the files (model.Bundle.Views), by path; viewBytes is their
	// size.
	views     map[string][]byte
	viewBytes int
	// cutViews holds the paths of the files whose byte view did not fit (model.Bundle.CutViews).
	cutViews map[string]bool
	// deps holds the code of the folders of dependencies (model.Bundle.Dependencies), by path;
	// depFiles and depBytes count what was read of it.
	deps     map[string][]byte
	depFiles int
	depBytes int64
}

// newFileSet starts a collection; sub is a folder already cleaned by cleanSubPath.
func newFileSet(sub string, info *ArchiveInfo, opts ArchiveOptions) *fileSet {
	return &fileSet{
		sub: sub, info: info, opts: opts,
		files: map[string][]byte{}, raw: map[string][]byte{}, binary: map[string][]byte{}, exec: map[string]bool{}, seen: map[string]bool{},
		unfollowed: map[string]bool{}, links: map[string]string{}, unread: map[string]*model.UnreadEntry{}, views: map[string][]byte{}, deps: map[string][]byte{}, cutViews: map[string]bool{},
	}
}

// enter registers the path of an entry that will be looked at and says whether it is inside the
// sub-folder. A path used before is a duplicate: the earlier file is dropped here, so whatever
// the later entry turns out to be (kept, binary, too big, a link) is what is left, as after a
// plain extraction.
func (s *fileSet) enter(rel string) bool {
	n, ok := s.narrow(rel)
	if !ok {
		return false
	}
	if s.seen[n] {
		s.info.Duplicates++
		delete(s.files, n)
		delete(s.raw, n)
		delete(s.binary, n)
		delete(s.exec, n)
		delete(s.unfollowed, n)
		delete(s.links, n)
		delete(s.unread, n)
		s.viewBytes -= len(s.views[n])
		delete(s.views, n)
		delete(s.cutViews, n)
		delete(s.deps, n)
	}
	s.seen[n] = true
	return true
}

// supersede registers an entry that has no file bytes under its name, so
// it replaces an earlier file of the same path. A folder whose name is not usable is ignored
// (the files under it carry the same name); a link or special file with such a name is an
// unread entry of its own. It returns the path a link or special file was recorded under as not
// followed, "" when it was not.
func (s *fileSet) supersede(name string, stripRoot, unfollowed bool) string {
	rel, why := cleanEntryName(name, stripRoot)
	switch {
	case why != 0:
		if unfollowed {
			s.unsafe(rel, why, 0)
		}
	case s.enter(rel) && unfollowed:
		s.skipped = true
		n, _ := s.narrow(rel)
		s.unfollowed[n] = true
		s.unread[n] = &model.UnreadEntry{Path: n, Reason: model.UnreadLink, Files: 1, Program: textfile.Program(n, 0, nil)}
		return n
	}
	return ""
}

// link keeps the target of a symbolic link recorded by supersede, as written. An empty one and
// one that is too long are left out.
func (s *fileSet) link(n, target string) {
	if target != "" && len(target) <= maxLinkTarget {
		s.links[n] = target
	}
}

// unsafe records an entry whose name is not read: one with a hidden or control character, or a
// path that leaves the archive root. shown is the name as cleanEntryName gave it back.
func (s *fileSet) unsafe(shown string, why model.UnreadReason, mode fs.FileMode) {
	if shown == "" {
		return
	}
	n, ok := s.narrow(shown)
	if !ok {
		if s.sub != "" {
			return
		}
		n = shown
	}
	s.skipped = true
	s.unread[n] = &model.UnreadEntry{Path: n, Reason: why, Files: 1, Program: textfile.Program(n, mode, nil)}
}

// failed records an entry, already entered, that could not be read.
func (s *fileSet) failed(rel string, mode fs.FileMode) {
	n, _ := s.narrow(rel)
	s.skipped = true
	if u := s.dependencies(rel); u != nil {
		u.Searched = max(u.Searched, model.SearchedPart)
	}
	s.unread[n] = &model.UnreadEntry{Path: n, Reason: model.UnreadFailed, Files: 1, Program: textfile.Program(n, mode, nil)}
}

// accept decides whether an entry of the given size, already entered, is to be read, and how
// much of it: an entry over the per-file limit is read as far as the limit. It counts and
// records the entries that are not read.
func (s *fileSet) accept(rel string, size int64, mode fs.FileMode) (int64, bool) {
	if u := s.dependencies(rel); u != nil {
		// Version control too: git and the registries do not pack it, so in an archive it is
		// never git's own and counts as any folder that is not read.
		s.info.SkippedIgnored++
		s.skipped = true
		u.Files++
		u.Program = u.Program || textfile.Program(rel, mode, nil)
		u.Searched = max(u.Searched, textfile.DependencySearched(rel, size))
		if !textfile.DependencyCode(rel, size) {
			return 0, false
		}
		if s.depFiles >= textfile.MaxDependencyFiles || s.depBytes+size > textfile.MaxDependencyBytes {
			u.Searched = model.SearchedCut
			return 0, false
		}
		s.depFiles++
		s.depBytes += size
		return size, true
	}
	if size > textfile.MaxOtherBytes && !s.opts.KeepBinary {
		if wholeImage(rel, size, mode) && s.imageBytes+size <= textfile.MaxImageTotal {
			// An image is read whole to parse it (textfile.Inert), within its own bounds.
			s.imageBytes += size
			return size, true
		}
		// As far as one text is read: whether it is one, its bytes say (add).
		return min(size, textfile.MaxScriptBytes), true
	}
	return size, true
}

// wholeImage reports an image over the limit of a file that is not text, small enough to be parsed.
func wholeImage(rel string, size int64, mode fs.FileMode) bool {
	return mode&0o111 == 0 && textfile.ImageName(rel) && size <= textfile.MaxImageBytes
}

// dependencies is the entry of the skipped folder rel lies in, made when it is the first file of
// it; nil for a file of no such folder.
func (s *fileSet) dependencies(rel string) *model.UnreadEntry {
	folder, ok := textfile.SkippedFolder(rel)
	if !ok {
		return nil
	}
	key, ok := s.narrow(folder)
	if !ok {
		key, _ = s.narrow(rel)
	}
	key += "/"
	u := s.unread[key]
	if u == nil {
		u = &model.UnreadEntry{Path: key, Reason: model.UnreadSkippedFolder}
		s.unread[key] = u
	}
	return u
}

// narrow applies the sub-folder filter and makes the path relative to it.
func (s *fileSet) narrow(rel string) (string, bool) {
	if s.sub == "" {
		return rel, true
	}
	if rel == s.sub {
		return path.Base(rel), true
	}
	if strings.HasPrefix(rel, s.sub+"/") {
		return rel[len(s.sub)+1:], true
	}
	return "", false
}

// add keeps the bytes of an entry: data is the whole entry, or only its first part when partial
// is true. A text file over the per-file limit is checked as far as the limit and recorded as
// read in part; so is one read only in part. The bytes of a file not read in full, or decoded,
// go to the command rules as its byte view (textfile.Read).
func (s *fileSet) add(rel string, data []byte, mode fs.FileMode, partial bool) {
	if textfile.InSkippedDir(rel) {
		// Read only to look for hidden commands; the folder is an unread entry already.
		if text := textfile.DependencyText(data); len(text) > 0 {
			n, _ := s.narrow(rel)
			s.deps[n] = text
		}
		return
	}
	if folderIcon(rel) {
		rel, _ = s.narrow(rel)
		s.addFolderIcon(rel, data, mode, partial)
		return
	}
	rel, _ = s.narrow(rel)
	if mode&0o111 != 0 {
		s.exec[rel] = true
	}
	limit := textfile.MaxOtherBytes
	switch {
	case len(data) <= limit:
	case textfile.Program(rel, mode, nil), textfile.LongText(data, partial):
		limit = textfile.MaxScriptBytes
	case !s.opts.KeepBinary && !wholeImage(rel, int64(len(data)), mode):
		// Neither a script nor text: no more of it is looked at.
		data, partial = data[:limit], true
	}
	cut := partial || len(data) > limit
	r := textfile.Read(data[:min(len(data), limit)], cut)
	searched := model.SearchedNone
	switch fits := s.view(rel, r.View); {
	case fits && cut:
		searched = model.SearchedCut
	case fits:
		searched = model.SearchedWhole
	}
	if !r.Read {
		program := textfile.Program(rel, mode, data)
		head := data
		if partial || !s.opts.KeepBinary {
			// Not kept: a copy would write a part of the file.
			data = nil
		}
		// An image is inert only when read whole, its parse accepts all of it and the command
		// rules find nothing in its bytes.
		// An image over the per-file limit that was read whole is parsed and its byte view read
		// whole for this.
		// A data file is known by its signature, read whole or not (textfile.DataFile).
		inert := !program && (!partial && textfile.Inert(rel, mode, head) || textfile.DataFile(rel, mode, head)) &&
			!checks.CommandsInView(textfile.ByteView(head))
		if partial {
			s.info.SkippedTooBig++
			// A data file is known by its head: leaving the rest of it cuts nothing.
			s.cut = s.cut || !inert
		}
		s.binary[rel] = data
		s.unread[rel] = &model.UnreadEntry{Path: rel, Reason: model.UnreadBinary, Files: 1, Program: program, Inert: inert, Searched: searched}
		return
	}
	if cut {
		s.info.SkippedTooBig++
		s.cut = true
		s.files[rel] = r.Text
		s.unread[rel] = &model.UnreadEntry{Path: rel, Reason: model.UnreadTooBig, Files: 1, Program: textfile.Program(rel, mode, data)}
		return
	}
	s.files[rel] = r.Text
	if !bytes.Equal(r.Text, data) {
		s.raw[rel] = data
	}
}

// addFolderIcon takes the file of a folder's icon: never a file of the extension, nothing when
// empty, else a file not read whose bytes the command rules look at.
func (s *fileSet) addFolderIcon(rel string, data []byte, mode fs.FileMode, partial bool) {
	if len(data) == 0 && !partial {
		return
	}
	s.skipped = true
	if partial {
		s.info.SkippedTooBig++
		s.cut = true
	}
	s.unread[rel] = &model.UnreadEntry{Path: rel, Reason: model.UnreadBinary, Files: 1, Program: textfile.Program(path.Base(rel), mode, data)}
	s.view(rel, textfile.ByteView(data))
}

// view keeps the byte view of a file, within textfile.MaxViewBytes; past it the reading is cut
// there and false is returned.
func (s *fileSet) view(rel string, data []byte) bool {
	if len(data) == 0 {
		return true
	}
	if s.viewBytes+len(data) > textfile.MaxViewBytes {
		s.cut = true
		s.cutViews[rel] = true
		return false
	}
	s.viewBytes += len(data)
	s.views[rel] = data
	return true
}

func (s *fileSet) bundle() *model.Bundle {
	b := &model.Bundle{Truncated: s.cut, Skipped: s.skipped || len(s.binary) > 0}
	names := make([]string, 0, len(s.files))
	for n := range s.files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		b.Files = append(b.Files, model.BundleFile{Path: n, Data: s.files[n], Raw: s.raw[n], Exec: s.exec[n]})
	}
	for n := range s.unfollowed {
		b.Unfollowed = append(b.Unfollowed, n)
	}
	sort.Strings(b.Unfollowed)
	if len(s.links) > 0 {
		b.Links = s.links
	}
	for n := range s.binary {
		s.info.BinaryFiles = append(s.info.BinaryFiles, n)
	}
	sort.Strings(s.info.BinaryFiles)
	if s.opts.KeepBinary {
		for _, n := range s.info.BinaryFiles {
			if data := s.binary[n]; data != nil {
				b.Binary = append(b.Binary, model.BundleFile{Path: n, Data: data, Exec: s.exec[n]})
			}
		}
	}
	for _, u := range s.unread {
		if u.Reason == model.UnreadSkippedFolder && textfile.DependencyDir(u.Path) {
			// The same rules as for a folder on this computer (internal/inventory).
			u.Searched = textfile.FolderSearched(u.Path, u.Searched, true)
			u.Program = u.Program && u.Searched != model.SearchedNone
		}
		b.Unread = append(b.Unread, *u)
	}
	sort.Slice(b.Unread, func(i, j int) bool { return b.Unread[i].Path < b.Unread[j].Path })
	for n, v := range s.views {
		b.Views = append(b.Views, model.BundleFile{Path: n, Data: v, Exec: s.exec[n]})
	}
	sort.Slice(b.Views, func(i, j int) bool { return b.Views[i].Path < b.Views[j].Path })
	for n, v := range s.deps {
		b.Dependencies = append(b.Dependencies, model.BundleFile{Path: n, Data: v})
	}
	sort.Slice(b.Dependencies, func(i, j int) bool { return b.Dependencies[i].Path < b.Dependencies[j].Path })
	for n := range s.cutViews {
		b.CutViews = append(b.CutViews, n)
	}
	sort.Strings(b.CutViews)
	textfile.MarkPointed(b)
	s.info.FilesRead = len(b.Files)
	return b
}

// cleanEntryName turns the name of an archive entry into a path relative to the archive root.
// A backslash is a path separator. With stripRoot the first component (the "repo-ref/" folder)
// is dropped before the path is cleaned, so "repo/../x" leaves the root. why is not 0 for an
// entry that must not be read: UnreadHiddenName for a name with a control, bidi or invisible
// character (the cleaned path is still given back, for the record), UnreadUnsafePath for a name
// that is empty, too long, absolute or leaves the root (the name as written is given back).
// A colon is no problem: the path is only read in memory, and a copy checks its own paths.
func cleanEntryName(name string, stripRoot bool) (string, model.UnreadReason) {
	if name == "" || len(name) > maxNameLen {
		return "", model.UnreadUnsafePath
	}
	name = strings.ReplaceAll(name, `\`, "/")
	hidden := strings.ContainsRune(name, 0) || hasUnsafeRune(strings.ReplaceAll(name, "\t", ""))
	if strings.HasPrefix(name, "/") {
		return name, model.UnreadUnsafePath
	}
	written := name
	for strings.HasPrefix(name, "./") {
		name = name[2:]
	}
	if stripRoot {
		_, rest, ok := strings.Cut(name, "/")
		if !ok {
			return written, model.UnreadUnsafePath
		}
		name = rest
	}
	cleaned := path.Clean(name)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return written, model.UnreadUnsafePath
	}
	if hidden {
		return cleaned, model.UnreadHiddenName
	}
	return cleaned, 0
}

// cleanFileName is cleanEntryName for a regular file: the name macOS gives the file of a
// folder's icon is read, its control character being no sign of hiding.
func cleanFileName(name string, stripRoot bool) (string, model.UnreadReason) {
	rel, why := cleanEntryName(name, stripRoot)
	if why == model.UnreadHiddenName && folderIcon(rel) {
		why = 0
	}
	return rel, why
}

// folderIcon reports the path of the file of a folder's icon (textfile.FinderIcon) in folders
// whose own names hide nothing.
func folderIcon(rel string) bool {
	return textfile.FinderIcon(path.Base(rel)) && !checks.HidesCharacters(path.Dir(rel))
}

// isCommitHash reports a full 40-character hexadecimal commit hash.
func isCommitHash(s string) bool {
	if len(s) != 40 {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}
