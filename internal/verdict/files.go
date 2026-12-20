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
	for _, f := range bundle.Files {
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

// fileChange compares the files of an extension with the ones the user accepted. Nil when the
// memory has a whole-bundle digest but lacks per-file digests.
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
	compare := func(k, path, now string) {
		seen[k] = true
		was, ok := accepted[k]
		if named[path] || ok && was == now {
			return
		}
		named[path] = true
		if ok {
			fc.Changed = append(fc.Changed, sanitize.Line(path))
		} else {
			fc.Added = append(fc.Added, sanitize.Line(path))
		}
	}
	if bundle != nil {
		for _, f := range bundle.Files {
			sum := sha256.Sum256(normalizeBundleText(f.Data))
			compare(digest(f.Path), f.Path, hex.EncodeToString(sum[:])[:16])
		}
		for _, u := range bundle.TrackedUnread() {
			compare(unreadKey(u.Path), u.Path, unreadFact(u))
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
