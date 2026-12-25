package verdict

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"

	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
	"github.com/gitua-dev/purrmit/internal/store"
)

// FileDigests gives each file's digest, keyed by a digest of its path, and each entry that was
// not read its fact (unreadFact), keyed apart (unreadKey).
// Only digests: the memory is a file on disk, and a path is a name that came from the extension.
// The content is normalized as for the bundle digest, so a CRLF or BOM rewrite is no change.
func FileDigests(bundle *model.Bundle) map[string]string {
	if bundle == nil {
		return nil
	}
	out := make(map[string]string, len(bundle.Files)+len(bundle.Unread))
	for _, f := range ownFiles(bundle) {
		sum := sha256.Sum256(normalizeBundleText(f.Data))
		out[digest(f.Path)] = hex.EncodeToString(sum[:])[:16]
	}
	for _, u := range bundle.TrackedUnread() {
		out[unreadKey(u.Path)] = unreadFact(u)
	}
	return out
}

// unreadKey keys an entry that was not read: apart from a file of the same path, since a file
// over the size limit is both read in part and not read in full.
func unreadKey(path string) string { return digest(path, "unread") }

// unreadChange reports a change of files that no check could look at to the end: an entry not
// read, or not read in full, is new or differs. Without a digest per file, or with a listing cut
// short, nothing tells which entry changed, so any unread part that could matter counts.
func unreadChange(fc *model.FileChange, bundle *model.Bundle) bool {
	if bundle == nil {
		return false
	}
	if fc == nil || bundle.Truncated {
		return bundle.UnreadCouldChange()
	}
	return fc.Unread
}

// fileChange compares the files of an extension with the ones the user accepted. Nil when the
// memory has a whole-bundle digest but lacks per-file digests. A path is one file however it was
// read: read in part and later whole, or no text and later text, it changed, and is neither removed
// nor added. A file read in part that is gone counts as two: its two keys cannot be told to be one.
func fileChange(item *store.SeenItem, bundle *model.Bundle) *model.FileChange {
	accepted := item.AcceptedFiles
	if accepted == nil {
		if _, had := item.Accepted[FieldFiles]; had {
			return nil
		}
		// No files were accepted at all: every file there now is added.
		accepted = map[string]string{}
	}
	fc := &model.FileChange{}
	seen := map[string]bool{}
	named := map[string]bool{}
	known := func(path string) bool {
		_, file := accepted[digest(path)]
		_, unread := accepted[unreadKey(path)]
		return file || unread
	}
	compare := func(k, path, now string) (differs bool) {
		seen[k] = true
		was, ok := accepted[k]
		if ok && was == now {
			return false
		}
		if named[path] {
			return true
		}
		named[path] = true
		if ok || known(path) {
			fc.Changed = append(fc.Changed, sanitize.Line(path))
		} else {
			fc.Added = append(fc.Added, sanitize.Line(path))
		}
		return true
	}
	reread := func(other, path string) {
		if _, had := accepted[other]; !had || seen[other] {
			return
		}
		seen[other] = true
		if !named[path] {
			named[path] = true
			fc.Changed = append(fc.Changed, sanitize.Line(path))
		}
	}
	if bundle != nil {
		for _, f := range ownFiles(bundle) {
			sum := sha256.Sum256(normalizeBundleText(f.Data))
			compare(digest(f.Path), f.Path, hex.EncodeToString(sum[:])[:16])
		}
		for _, u := range bundle.TrackedUnread() {
			if compare(unreadKey(u.Path), u.Path, unreadFact(u)) && u.CouldChange() {
				fc.Unread = true
			}
		}
		// What is still there but no longer read as it was, by the key of the other reading.
		for _, f := range ownFiles(bundle) {
			reread(unreadKey(f.Path), f.Path)
		}
		for _, u := range bundle.TrackedUnread() {
			reread(digest(u.Path), u.Path)
		}
	}
	for k := range accepted {
		if !seen[k] {
			fc.Removed++
		}
	}
	sort.Strings(fc.Changed)
	sort.Strings(fc.Added)
	if len(fc.Changed)+len(fc.Added)+fc.Removed == 0 {
		// Only the listing differs in a way no single file shows (a cut listing): nothing to name.
		return nil
	}
	return fc
}
