package inventory

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/textfile"
)

// Limits of reading an extension's own files. They bound the work on a hostile folder; a
// bundle cut short says so (Truncated) and the checks report on what was read.
const (
	bundleMaxFiles = 400
	bundleMaxTotal = 8 << 20
	bundleMaxDepth = 12
	// countMaxFiles and countMaxDepth bound the counting of the files of a folder that is not
	// read: only names are listed there, nothing is opened.
	countMaxFiles = 1000
	// maxLinkTarget bounds the target of a link that is kept (model.Bundle.Links).
	maxLinkTarget = 4096
	countMaxDepth = 32
	// gitMaxFiles bounds the files of the folders of version control of one bundle that are
	// looked at; past it the reading is cut.
	gitMaxFiles = textfile.MaxBundleEntries
	// gitMaxDataBytes bounds a data file of git whose layout is parsed, and gitMaxDataTotal all
	// of them in one bundle: a bigger one is not read.
	gitMaxDataBytes = bundleMaxTotal
	gitMaxDataTotal = 4 * bundleMaxTotal
)

// BundleOptions controls which regular files are retained in a local bundle.
type BundleOptions struct {
	// KeepBinary retains binary resources under the link-check limits.
	KeepBinary bool
}

// ReadBundle reads the text files of an extension's folder without running anything. Binary
// files are kept only on request. Every entry that is not read, or not read in full, is
// recorded in Bundle.Unread with why: a binary file, a file over the size limit (its first part
// is read), a folder of dependencies (named with its file count), a link or special file, an
// entry beyond the limits or one that could not be read. The bytes of a file that was not read
// in full, or was decoded, go to the command rules as its byte view (textfile.Read). A folder of
// version control is read (gitReader). An image read whole is inert when a parse of all of it
// accepts it (textfile.Inert) and the command rules find nothing in its bytes
// (checks.CommandsInView), unless a text of the extension runs it (textfile.MarkPointed); any
// other file that is not text could be anything. Returns nil when the folder cannot be listed.
func ReadBundle(e *env.Env, dir string, options ...BundleOptions) *model.Bundle {
	var opts BundleOptions
	if len(options) > 0 {
		opts = options[len(options)-1]
	}
	maxFiles, maxTotal := bundleMaxFiles, int64(bundleMaxTotal)
	if opts.KeepBinary {
		maxFiles, maxTotal = textfile.MaxBundleEntries, textfile.MaxBundleBytes
	}
	entriesSeen := 0
	b := &model.Bundle{}
	var total int64
	// imageBytes counts the bytes of the images over textfile.MaxOtherBytes read whole to parse them.
	var imageBytes int64
	// longBytes counts what the texts that are no scripts take past textfile.MaxOtherBytes. It is
	// bounded apart from total, so a long table leaves no other file of the bundle unread.
	var longBytes int64
	unread := func(u model.UnreadEntry) {
		u.Files = max(u.Files, 1)
		b.Unread = append(b.Unread, u)
	}
	viewBytes := 0
	// view keeps a byte view; false when it does not fit, and the reading is cut there.
	view := func(rel string, data []byte, exec bool) bool {
		if len(data) == 0 {
			return true
		}
		if viewBytes+len(data) > textfile.MaxViewBytes {
			b.Truncated = true
			b.CutViews = append(b.CutViews, rel)
			return false
		}
		viewBytes += len(data)
		b.Views = append(b.Views, model.BundleFile{Path: rel, Data: data, Exec: exec})
		return true
	}
	// folderIcon takes the file macOS keeps a folder's icon in (textfile.FinderIcon). Its name
	// holds a control character, so it is never a file of the extension: empty, it is nothing;
	// with content it is a file not read, its bytes looked at by the command rules.
	folderIcon := func(abs, rel string, info fs.FileInfo) {
		if info.Size() == 0 {
			return
		}
		b.Skipped = true
		data, err := e.ReadFileHead(abs, textfile.MaxOtherBytes)
		if err != nil {
			unread(model.UnreadEntry{Path: rel, Reason: model.UnreadFailed})
			return
		}
		sum := sha256.Sum256(data)
		digest := entryDigest(sizeFact(info), hex.EncodeToString(sum[:]))
		if info.Size() > textfile.MaxOtherBytes {
			b.Truncated = true
			digest = changeFact(info)
		}
		unread(model.UnreadEntry{Path: rel, Reason: model.UnreadBinary, Program: textfile.Program(path.Base(rel), info.Mode(), data), Digest: digest})
		view(rel, textfile.ByteView(data), info.Mode()&0o111 != 0)
	}
	deps := dependencyReader{env: e, bundle: b}
	git := gitReader{env: e, bundle: b, unread: unread, view: view, folderIcon: folderIcon}
	var walk func(abs, rel string, depth int)
	walk = func(abs, rel string, depth int) {
		entries, err := e.ReadDir(abs)
		if err != nil {
			// Not a limit: the entry says that it could not be opened.
			b.Skipped = true
			unread(model.UnreadEntry{Path: rel + "/", Reason: model.UnreadFailed, More: true})
			return
		}
		for _, entry := range entries {
			name := entry.Name()
			childAbs := filepath.Join(abs, name)
			childRel := name
			if rel != "" {
				childRel = rel + "/" + name
			}
			if entriesSeen >= maxFiles || (!opts.KeepBinary && total >= maxTotal) {
				// What is left of this folder is not read.
				b.Truncated = true
				unread(model.UnreadEntry{Path: childRel, Reason: model.UnreadLimit, More: true})
				return
			}
			if opts.KeepBinary {
				entriesSeen++
			}
			info, err := e.Lstat(childAbs)
			if err != nil {
				b.Skipped = true
				unread(model.UnreadEntry{Path: childRel, Reason: model.UnreadFailed, Program: textfile.Program(name, 0, nil)})
				continue
			}
			if !info.Mode().IsRegular() && !info.IsDir() {
				// Links and special files are not followed: they may point anywhere.
				b.Skipped = true
				b.Unfollowed = append(b.Unfollowed, childRel)
				u := model.UnreadEntry{Path: childRel, Reason: model.UnreadLink, Program: textfile.Program(name, 0, nil), Digest: sizeFact(info)}
				if target, err := e.Readlink(childAbs); err == nil {
					u.Digest = entryDigest(u.Digest, target)
					if len(target) <= maxLinkTarget {
						if b.Links == nil {
							b.Links = map[string]string{}
						}
						b.Links[childRel] = filepath.ToSlash(target)
					}
				}
				unread(u)
				continue
			}
			if info.IsDir() {
				if textfile.MetadataDir(name) {
					git.read(childAbs, childRel)
					continue
				}
				if textfile.SkippedDir(name) {
					n, more, program, names := countFiles(e, childAbs)
					if n == 0 && !more {
						continue
					}
					b.Skipped = true
					// Whatever the names say, the code in it is searched: a runtime loads a file by any name.
					searched := textfile.FolderSearched(childRel+"/", deps.read(childAbs, childRel, 0), !more)
					// Code is what the search takes for code: a folder without any holds no program,
					// whatever a name says elsewhere (a type declaration).
					program = program && searched != model.SearchedNone
					unread(model.UnreadEntry{Path: childRel + "/", Reason: model.UnreadSkippedFolder, Files: n, More: more, Program: program, Digest: names, Searched: searched})
					continue
				}
				if !opts.KeepBinary && depth >= bundleMaxDepth {
					if n, more, program, names := countFiles(e, childAbs); n > 0 || more {
						b.Truncated = true
						unread(model.UnreadEntry{Path: childRel + "/", Reason: model.UnreadLimit, Files: n, More: more, Program: program, Digest: names})
					}
					continue
				}
				walk(childAbs, childRel, depth+1)
				continue
			}
			if textfile.FinderIcon(name) && !checks.HidesCharacters(rel) {
				folderIcon(childAbs, childRel, info)
				continue
			}
			mode := info.Mode()
			exec := mode&0o111 != 0
			if !opts.KeepBinary && info.Size() > textfile.MaxOtherBytes && !exec && textfile.ImageName(name) &&
				info.Size() <= textfile.MaxImageBytes && imageBytes+info.Size() <= textfile.MaxImageTotal {
				// An image over the size limit is read whole, within its own bounds, to parse it:
				// photos and screenshots are often bigger than a text. Inert, it is done with;
				// otherwise it goes on as any file over the limit.
				if data, err := e.ReadFileLimit(childAbs, textfile.MaxImageBytes); err == nil {
					imageBytes += int64(len(data))
					if textfile.Inert(name, mode, data) && !checks.CommandsInView(textfile.ByteView(data)) {
						b.Skipped = true
						sum := sha256.Sum256(data)
						unread(model.UnreadEntry{Path: childRel, Reason: model.UnreadBinary, Digest: entryDigest(sizeFact(info), hex.EncodeToString(sum[:])), Inert: true})
						continue
					}
				}
			}
			if !opts.KeepBinary && !exec && textfile.DataName(name) {
				// A data file (a sound, a video, a font, an office document) is known by its
				// signature: only its head is read, and it spends nothing of the reading.
				if head, err := e.ReadFileHead(childAbs, textfile.DataHeadBytes); err == nil &&
					textfile.DataFile(name, mode, head) && !checks.CommandsInView(textfile.ByteView(head)) {
					b.Skipped = true
					unread(model.UnreadEntry{Path: childRel, Reason: model.UnreadBinary, Digest: changeFact(info), Inert: true})
					continue
				}
			}
			// countLimit is how much of the text counts against the whole bundle.
			fileLimit, countLimit := int64(textfile.MaxOtherBytes), int64(textfile.MaxScriptBytes)
			if info.Size() > fileLimit {
				past := min(info.Size(), textfile.MaxScriptBytes) - fileLimit
				switch {
				case textfile.Program(name, mode, nil):
					if total+info.Size() <= bundleMaxTotal {
						fileLimit = textfile.MaxScriptBytes
					}
				case (opts.KeepBinary || longBytes+past <= bundleMaxTotal) && longText(e, childAbs):
					fileLimit = textfile.MaxScriptBytes
					longBytes += past
					countLimit = textfile.MaxOtherBytes
				}
			}
			if !opts.KeepBinary && info.Size() > fileLimit {
				// Over the size limit: the first part is read and checked.
				head, err := e.ReadFileHead(childAbs, fileLimit)
				if err != nil {
					b.Skipped = true
					unread(model.UnreadEntry{Path: childRel, Reason: model.UnreadFailed, Program: textfile.Program(name, mode, nil)})
					continue
				}
				b.Truncated = true
				program := textfile.Program(name, mode, head)
				r := textfile.Read(head, true)
				searched := searchedAs(view(childRel, r.View, exec), true)
				if !r.Read {
					b.Skipped = true
					// Not read whole, so never inert.
					unread(model.UnreadEntry{Path: childRel, Reason: model.UnreadBinary, Program: program, Digest: changeFact(info), Searched: searched})
					continue
				}
				entriesSeen++
				total += min(int64(len(head)), countLimit)
				b.Files = append(b.Files, model.BundleFile{Path: childRel, Data: r.Text, Exec: exec})
				unread(model.UnreadEntry{Path: childRel, Reason: model.UnreadTooBig, Program: program, Digest: changeFact(info)})
				continue
			}
			limit := fileLimit
			if opts.KeepBinary {
				limit = min(info.Size(), maxTotal-total)
			}
			if info.Size() > limit {
				// The bytes of the whole link check are spent.
				b.Truncated = true
				unread(model.UnreadEntry{Path: childRel, Reason: model.UnreadLimit, Program: textfile.Program(name, mode, nil), Digest: changeFact(info)})
				continue
			}
			data, err := e.ReadFileLimit(childAbs, limit)
			if err != nil {
				b.Skipped = true
				unread(model.UnreadEntry{Path: childRel, Reason: model.UnreadFailed, Program: textfile.Program(name, mode, nil)})
				continue
			}
			if opts.KeepBinary {
				total += int64(len(data))
			}
			r := textfile.Read(data[:min(int64(len(data)), fileLimit)], int64(len(data)) > fileLimit)
			searched := searchedAs(view(childRel, r.View, exec), int64(len(data)) > fileLimit)
			switch {
			case !r.Read:
				b.Skipped = true
				if opts.KeepBinary {
					b.Binary = append(b.Binary, model.BundleFile{Path: childRel, Data: data, Exec: exec})
				}
				// Read whole, so its bytes are known even though they are not text.
				sum := sha256.Sum256(data)
				program := textfile.Program(name, mode, data)
				// An image over the size limit of a text is parsed whole within its own bounds.
				image := len(data) <= textfile.MaxOtherBytes
				if !image && len(data) <= textfile.MaxImageBytes && imageBytes+int64(len(data)) <= textfile.MaxImageTotal {
					image = true
					imageBytes += int64(len(data))
				}
				inert := !program && (image && textfile.Inert(name, mode, data) || textfile.DataFile(name, mode, data)) &&
					!checks.CommandsInView(textfile.ByteView(data))
				unread(model.UnreadEntry{Path: childRel, Reason: model.UnreadBinary, Program: program, Digest: entryDigest(sizeFact(info), hex.EncodeToString(sum[:])), Inert: inert, Searched: searched})
			case int64(len(data)) > fileLimit:
				// Kept whole for a copy only under the link-check limits; read as far as the
				// limit of one file.
				b.Truncated = true
				b.Files = append(b.Files, model.BundleFile{Path: childRel, Data: r.Text, Exec: exec})
				sum := sha256.Sum256(data)
				unread(model.UnreadEntry{Path: childRel, Reason: model.UnreadTooBig, Program: textfile.Program(name, mode, data), Digest: entryDigest(sizeFact(info), hex.EncodeToString(sum[:]))})
			default:
				if !opts.KeepBinary {
					entriesSeen++
					total += min(int64(len(data)), countLimit)
				}
				file := model.BundleFile{Path: childRel, Data: r.Text, Exec: exec}
				if !bytes.Equal(r.Text, data) {
					file.Raw = data
				}
				b.Files = append(b.Files, file)
			}
		}
	}
	if _, err := e.ReadDir(dir); err != nil {
		return nil
	}
	walk(dir, "", 0)
	textfile.MarkPointed(b)
	sort.Slice(b.Binary, func(i, j int) bool { return b.Binary[i].Path < b.Binary[j].Path })
	sort.SliceStable(b.Unread, func(i, j int) bool { return b.Unread[i].Path < b.Unread[j].Path })
	return b
}

// longText reports a file over textfile.MaxOtherBytes that is read as one text
// (textfile.LongText). Its first part is looked at first: most big files are not text.
func longText(e *env.Env, abs string) bool {
	for _, n := range []int64{textfile.MaxOtherBytes, textfile.MaxScriptBytes} {
		head, err := e.ReadFileHead(abs, n+1)
		if err != nil || !textfile.LongText(head[:min(int64(len(head)), n)], int64(len(head)) > n) {
			return false
		}
	}
	return true
}

// searchedAs is how far the bytes of a file that is not text were searched: kept says its byte
// view fits the bounds, cut that the view is only of the first part of the file.
func searchedAs(kept, cut bool) model.Searched {
	switch {
	case !kept:
		return model.SearchedNone
	case cut:
		return model.SearchedCut
	}
	return model.SearchedWhole
}

// countFiles counts the files under a folder that is not read, by listing names only: links
// and special files count as files and are not followed. It stops at countMaxFiles files or
// countMaxDepth levels (more is then true, as for a folder that cannot be listed). program is
// true when a name or an executable bit says one of them is a program or a script. names is a
// digest of what was listed (in listing order, with whether counting stopped): the path, the
// size and the modification time of each file, so that a file replaced by another of a different
// name, or rewritten under the same name, changes it.
func countFiles(e *env.Env, dir string) (n int, more, program bool, names string) {
	h := sha256.New()
	var walk func(abs, rel string, depth int)
	walk = func(abs, rel string, depth int) {
		entries, err := e.ReadDir(abs)
		if err != nil || depth > countMaxDepth {
			more = true
			return
		}
		for _, entry := range entries {
			if n >= countMaxFiles {
				more = true
				return
			}
			child := filepath.Join(abs, entry.Name())
			childRel := rel + "/" + entry.Name()
			if entry.IsDir() {
				walk(child, childRel, depth+1)
				continue
			}
			n++
			h.Write([]byte(childRel))
			h.Write([]byte{0})
			info, _ := e.Lstat(child)
			if info != nil {
				h.Write([]byte(changeFact(info)))
				h.Write([]byte{0})
			}
			if program {
				continue
			}
			var mode fs.FileMode
			if info != nil && path.Ext(entry.Name()) == "" && entry.Type().IsRegular() {
				// Only a name without an extension needs its executable bit.
				mode = info.Mode()
			}
			program = textfile.Program(entry.Name(), mode, nil)
		}
	}
	walk(dir, "", 0)
	if more {
		h.Write([]byte("\x01more"))
	}
	return n, more, program, hex.EncodeToString(h.Sum(nil))[:16]
}

// sizeFact is what is known of an entry that was not read, or not read in full, without
// reading more of it: its type and its size.
func sizeFact(info fs.FileInfo) string {
	return entryDigest(info.Mode().Type().String(), strconv.FormatInt(info.Size(), 10))
}

// changeFact is sizeFact with the time the entry was last written: for a file whose bytes are
// not all read, the one cheap sign of a rewrite that keeps its size. A rewrite that also puts
// the old time back is not seen.
func changeFact(info fs.FileInfo) string {
	return entryDigest(sizeFact(info), strconv.FormatInt(info.ModTime().UnixNano(), 10))
}

// entryDigest is a short digest of parts: the memory keeps only digests of what it was given.
func entryDigest(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// dependencyReader reads the code in the folders of dependencies of one bundle
// (model.Bundle.Dependencies). Links are not followed, and what cannot be read is passed over:
// the folder is recorded as not read already, and how far it was searched is recorded with it.
type dependencyReader struct {
	env    *env.Env
	bundle *model.Bundle
	files  int
	bytes  int64
}

func (d *dependencyReader) read(abs, rel string, depth int) model.Searched {
	if depth > countMaxDepth {
		return model.SearchedCut
	}
	entries, err := d.env.ReadDir(abs)
	if err != nil {
		return model.SearchedPart
	}
	searched := model.SearchedNone
	for _, entry := range entries {
		name := entry.Name()
		childAbs, childRel := filepath.Join(abs, name), rel+"/"+name
		if entry.IsDir() {
			if d.files >= textfile.MaxDependencyFiles {
				return model.SearchedCut
			}
			searched = max(searched, d.read(childAbs, childRel, depth+1))
			continue
		}
		info, err := d.env.Lstat(childAbs)
		switch {
		case err != nil:
			searched = max(searched, model.SearchedPart)
			continue
		case !info.Mode().IsRegular():
			if !d.insideLink(childAbs, childRel) {
				searched = max(searched, model.SearchedPart)
			}
			continue
		}
		searched = max(searched, textfile.DependencySearched(name, info.Size()))
		if !textfile.DependencyCode(name, info.Size()) {
			continue
		}
		if d.files >= textfile.MaxDependencyFiles {
			return model.SearchedCut
		}
		if d.bytes+info.Size() > textfile.MaxDependencyBytes {
			searched = model.SearchedCut
			continue
		}
		data, err := d.env.ReadFileLimit(childAbs, textfile.MaxScriptBytes)
		if err != nil {
			searched = max(searched, model.SearchedPart)
			continue
		}
		d.files++
		d.bytes += int64(len(data))
		if text := textfile.DependencyText(data); len(text) > 0 {
			d.bundle.Dependencies = append(d.bundle.Dependencies, model.BundleFile{Path: childRel, Data: text})
		}
	}
	return searched
}

// insideLink reports a link that points, by its text, at a place inside the extension: a package
// manager links the programs and the packages of a folder of dependencies to each other, and
// what such a link names is searched or recorded where it lies.
func (d *dependencyReader) insideLink(abs, rel string) bool {
	target, err := d.env.Readlink(abs)
	if err != nil {
		return false
	}
	target = filepath.ToSlash(target)
	if path.IsAbs(target) || filepath.VolumeName(target) != "" || strings.Contains(target, ":") {
		return false
	}
	p := path.Join(path.Dir(rel), target)
	return p != ".." && !strings.HasPrefix(p, "../")
}

// gitReader reads the folders of version control of one bundle. A folder of version control is
// read, not skipped: it is no hiding place, and a clone is no reason for a finding either.
//
//   - git's own text files (textfile.GitText) are read. A hook git runs on its own (one that is
//     no sample) is a file of the bundle that runs. A config is data only when it holds nothing
//     but what a clone writes (textfile.GitConfig.CloneOnly); otherwise git runs more than
//     itself and the config is a program not read, its text and its values checked by the
//     command rules. The others are read aside for the command rules (model.Bundle.Views); one
//     with a command line the rules find something in (checks.CommandsInView), or that a text
//     of the extension runs (textfile.MarkPointed), is a file of the bundle that runs. Git
//     rewrites them on commands that change nothing of the extension, so aside they are no part
//     of what the extension is.
//   - git's data files (textfile.GitData) are accepted, not read as text, only when a parse of
//     their whole layout does (textfile.GitDataValid) and the command rules find nothing in
//     their bytes, within gitMaxDataBytes and gitMaxDataTotal.
//   - anything else, and a file of git's that is not what its name says, is a file not read,
//     its byte view checked, its size and modification time kept to tell a rewrite.
type gitReader struct {
	env    *env.Env
	bundle *model.Bundle
	unread func(model.UnreadEntry)
	view   func(rel string, data []byte, exec bool) bool
	// folderIcon takes the file macOS keeps a folder's icon in, as anywhere in the extension.
	folderIcon func(abs, rel string, info fs.FileInfo)
	// files counts the files looked at, over all folders of version control of the bundle;
	// dataBytes the bytes of the data files read to parse their layout.
	files     int
	dataBytes int64
}

// read reads the folder of version control at abs (rel is its path in the bundle).
func (g *gitReader) read(abs, rel string) {
	g.walk(abs, rel, "", 0)
}

func (g *gitReader) walk(abs, rel, inGit string, depth int) {
	b := g.bundle
	entries, err := g.env.ReadDir(abs)
	if err != nil || depth > countMaxDepth {
		b.Skipped = true
		g.unread(model.UnreadEntry{Path: rel + "/", Reason: model.UnreadFailed, More: true})
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		childAbs := filepath.Join(abs, name)
		childRel, childGit := rel+"/"+name, name
		if inGit != "" {
			childGit = inGit + "/" + name
		}
		if g.files >= gitMaxFiles {
			b.Truncated = true
			g.unread(model.UnreadEntry{Path: childRel, Reason: model.UnreadLimit, More: true})
			return
		}
		info, err := g.env.Lstat(childAbs)
		switch {
		case err != nil:
			b.Skipped = true
			g.unread(model.UnreadEntry{Path: childRel, Reason: model.UnreadFailed, Program: textfile.Program(name, 0, nil)})
			continue
		case info.IsDir():
			g.walk(childAbs, childRel, childGit, depth+1)
			continue
		}
		g.files++
		mode := info.Mode()
		if !mode.IsRegular() {
			b.Skipped = true
			b.Unfollowed = append(b.Unfollowed, childRel)
			u := model.UnreadEntry{Path: childRel, Reason: model.UnreadLink, Program: textfile.Program(name, 0, nil) || textfile.GitHook(childGit), Digest: sizeFact(info)}
			if target, err := g.env.Readlink(childAbs); err == nil {
				u.Digest = entryDigest(u.Digest, target)
			}
			g.unread(u)
			continue
		}
		if textfile.FinderIcon(name) && !checks.HidesCharacters(rel) {
			g.folderIcon(childAbs, childRel, info)
			continue
		}
		kind := textfile.GitFile(childGit)
		if kind == textfile.GitData && info.Size() <= gitMaxDataBytes && g.dataBytes+info.Size() <= gitMaxDataTotal {
			if data, err := g.env.ReadFileLimit(childAbs, gitMaxDataBytes); err == nil {
				g.dataBytes += int64(len(data))
				if textfile.GitDataValid(childGit, data) && !checks.CommandsInView(textfile.ByteView(data)) {
					continue
				}
			}
		}
		data, err := g.env.ReadFileHead(childAbs, textfile.MaxOtherBytes)
		if err != nil {
			b.Skipped = true
			g.unread(model.UnreadEntry{Path: childRel, Reason: model.UnreadFailed, Program: textfile.Program(name, mode, nil) || textfile.GitHook(childGit)})
			continue
		}
		exec := mode&0o111 != 0
		if kind == textfile.GitText && info.Size() <= textfile.MaxOtherBytes {
			// Only text without decoding, of the shape git writes there: git writes nothing
			// else, and any other file is read by its bytes as one not read.
			if r := textfile.Read(data, false); r.Read && r.View == nil && textfile.GitTextValid(childGit, r.Text) {
				file := model.BundleFile{Path: childRel, Data: r.Text, Exec: exec, Runs: true}
				switch {
				case textfile.GitConfigFile(childGit) && !textfile.ReadGitConfig(r.Text).CloneOnly:
					g.config(childRel, info, r.Text, exec)
				case textfile.GitHook(childGit), checks.CommandsInView(r.Text):
					b.Files = append(b.Files, file)
				default:
					g.view(childRel, r.Text, exec)
				}
				continue
			}
		}
		// Not git's: not read. Its bytes are checked line by line all the same.
		b.Skipped = true
		reason := model.UnreadSkippedFolder
		if info.Size() > textfile.MaxOtherBytes {
			reason = model.UnreadTooBig
			b.Truncated = true
		}
		// Its bytes as far as they were read, and for a file read only in part the time it was
		// last written: a rewrite under the same name is a change.
		sum := sha256.Sum256(data)
		fact := sizeFact(info)
		if reason == model.UnreadTooBig {
			fact = changeFact(info)
		}
		g.unread(model.UnreadEntry{
			Path: childRel, Reason: reason, Program: textfile.Program(name, mode, data) || textfile.GitHook(childGit),
			Digest: entryDigest(fact, hex.EncodeToString(sum[:])),
		})
		g.view(childRel, textfile.ByteView(data), exec)
	}
}

// config records a config of a repository that makes git do more than a clone does: a program
// not read (its levels are unknown), its text and each value of its settings, on a line of its
// own, for the command rules.
func (g *gitReader) config(rel string, info fs.FileInfo, text []byte, exec bool) {
	g.bundle.Skipped = true
	sum := sha256.Sum256(text)
	g.unread(model.UnreadEntry{Path: rel, Reason: model.UnreadSkippedFolder, Program: true, Digest: entryDigest(sizeFact(info), hex.EncodeToString(sum[:]))})
	view := append([]byte{}, text...)
	for _, v := range textfile.ReadGitConfig(text).Values {
		// What git runs of a value: the command after "!" (an alias, a submodule update, a
		// helper), the command of the ext transport.
		v = strings.TrimPrefix(strings.TrimPrefix(v, "!"), "ext::")
		view = append(append(view, '\n'), v...)
	}
	g.view(rel, append(view, '\n'), exec)
}
