package verdict

import (
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
)

const (
	// bundleTextEpoch is the first epoch whose bundle digests ignore CRLF and a BOM.
	bundleTextEpoch = 3
	// legacyNewEpoch is the first epoch to stop using file modification times to infer
	// new items during an upgrade. Apps can rewrite files for items that were there all along,
	// so the upgrade clears new marks based on that older rule.
	legacyNewEpoch = 4
	// hookIDEpoch is the first epoch that keys a hook by a digest of its program
	// (model.IDName). Earlier epochs used its display name.
	hookIDEpoch = 13
	// unreadFilesEpoch is the first epoch whose bundle digests count the entries that were not
	// read (bundleDigest with unread).
	unreadFilesEpoch = 16
	// windowsSideIDEpoch is the first epoch whose Windows-side records seen from WSL keep their
	// project and their plugin parent in their identities (clients.WindowsSideLegacyID).
	windowsSideIDEpoch = 16
)

// legacyHookKey gives a hook's key before hookIDEpoch, with the display name in place
// of the program digest. It returns "" for records that have no such key.
func legacyHookKey(e *env.Env, ext, root *model.Extension) string {
	if ext.Kind != model.KindHook || ext.Program == "" {
		return ""
	}
	id, ok := strings.CutSuffix(ext.ID, "|"+model.IDName(ext))
	if !ok {
		return ""
	}
	old := *ext
	old.ID = id + "|" + ext.Name
	return key(e, &old, root)
}

// Migrate a baseline only when it matches the pre-normalization digest of the current
// bundle. An already outstanding change cannot be reconstructed from a digest alone.
func migrateBundleDigest(item *store.SeenItem, bundle *model.Bundle, fp map[string]string) bool {
	accepted := item.Accepted[FieldFiles]
	current, hasFiles := fp[FieldFiles]
	if !hasFiles || accepted != current && accepted != bundleDigest(bundle, nil, false) {
		return false
	}
	item.Accepted[FieldFiles] = current
	item.LegacyFiles = false
	return true
}

// migrateUnreadDigest carries a baseline taken before unreadFilesEpoch over to the digest that
// counts the entries not read, when the files that were read are what the user accepted. The
// entries not read then are taken as they are now: the earlier memory did not keep them, so a
// change among them before the upgrade cannot be told. A baseline whose read files differ stays
// as it is, an open change.
func migrateUnreadDigest(item *store.SeenItem, bundle *model.Bundle, fp map[string]string) bool {
	current, hasFiles := fp[FieldFiles]
	accepted, had := item.Accepted[FieldFiles]
	if !hasFiles || !had || accepted == current || len(bundle.Unread) == 0 ||
		accepted != bundleDigest(bundle, normalizeBundleText, false) {
		return false
	}
	item.Accepted[FieldFiles] = current
	item.AcceptedFiles = FileDigests(bundle)
	return true
}

// migrateWindowsSide carries what the memory kept under the identity a Windows-side record had
// before windowsSideIDEpoch over to its identity now, on the scan that upgrades the memory.
//
// One record now taking an older key takes its memory whole: what was seen and answered, and the
// fingerprint then accepted, so a launch that changed since reads "changed". Several records now
// taking one older key (a server of one project is now told from the same server of another
// project) are ambiguous: nobody knows which of them the answer was about, so none takes it, and
// one approval never passes to another project. Each is then reviewed again (new), unless the old
// memory held no answer and the record is as it was accepted: then it was only seen, and stays
// known. A key that some record has now is never taken from it.
//
// Hook keys changed in this epoch too, but only for commands written with escape sequences (the
// program a hook is keyed by is now taken from its command line without them). No migration is
// needed for those: such a key is not rebuilt here, and the rule that a key first found on an
// upgrade is known covers it.
func (s *Session) migrateWindowsSide(apps []clients.AppResult) {
	homes := clients.WindowsSideHomes(s.env)
	if len(homes) == 0 {
		return
	}
	type taker struct {
		key string
		ext *model.Extension
	}
	current := map[string]bool{}
	var candidates []string
	takers := map[string][]taker{}
	for a := range apps {
		app := &apps[a]
		byID := indexByID(app)
		for i := range app.Extensions {
			ext := &app.Extensions[i]
			k := key(s.env, ext, root(ext, byID))
			current[k] = true
			if s.seen.Items[k] != nil {
				continue
			}
			oldID, ok := clients.WindowsSideLegacyID(homes, ext)
			if !ok {
				continue
			}
			old := *ext
			old.ID = oldID
			var oldRoot *model.Extension
			if ext.Kind == model.KindPlugin {
				oldRoot = &old
			}
			lk := key(s.env, &old, oldRoot)
			if lk == k || s.seen.Items[lk] == nil {
				continue
			}
			if len(takers[lk]) == 0 {
				candidates = append(candidates, lk)
			}
			if !slices.ContainsFunc(takers[lk], func(t taker) bool { return t.key == k }) {
				takers[lk] = append(takers[lk], taker{k, ext})
			}
		}
	}
	for _, lk := range candidates {
		if current[lk] {
			continue
		}
		old := s.seen.Items[lk]
		delete(s.seen.Items, lk)
		s.dirty = true
		if ts := takers[lk]; len(ts) == 1 {
			s.seen.Items[ts[0].key] = old
			continue
		}
		for _, t := range takers[lk] {
			fp := Fingerprint(s.env, t.ext)
			s.seen.Items[t.key] = &store.SeenItem{
				FirstSeen: old.FirstSeen, LastSeen: old.LastSeen,
				Known:    old.Known && old.Answer == nil && len(changedFields(old.Accepted, fp)) == 0,
				Accepted: fp, AcceptedFiles: FileDigests(t.ext.Bundle), AcceptedLines: LineDigests(t.ext),
			}
		}
	}
}

// adoptNewFields takes, on the scan that upgrades the memory, the value of every field of the
// fingerprint the memory has no value for at all: the build that wrote it did not take that
// field (the files of a plugin, the lines of a hook), so nothing of it was ever accepted or
// changed. A field the memory has keeps its value: a change there is a change.
func adoptNewFields(item *store.SeenItem, ext *model.Extension, fp map[string]string) bool {
	adopted := false
	for f, v := range fp {
		if _, had := item.Accepted[f]; had {
			continue
		}
		if item.Accepted == nil {
			item.Accepted = map[string]string{}
		}
		item.Accepted[f] = v
		adopted = true
		switch f {
		case FieldFiles:
			item.AcceptedFiles = FileDigests(ext.Bundle)
		case FieldCommand:
			item.AcceptedLines = LineDigests(ext)
		}
	}
	return adopted
}

// filesEpoch is the last epoch that changed which files are read or how one that is not read is
// written down. A memory of that epoch or a later one holds the files as this build sees them, so
// a difference is a change of the extension, on the scan of an upgrade like on any other. Raise it
// together with Epoch when the reader changes again.
const filesEpoch = 19

// rebaseFiles takes, on the scan that upgrades the memory, the files of an extension as the
// reader of this build sees them, when the older build saw them unchanged. Each raise of the
// epoch may change what is read and how what is not read is written down (a data file known by
// its signature, a folder read deeper); such a difference says nothing about the extension, and
// only a file both builds read whole can be compared. A file that differs there keeps its old
// digest, and the files stay changed, naming just it.
//
// Nothing is taken when the older build was showing a change of the files the user has not
// answered (LastFiles differs from the accepted digest), or when the memory holds the files as
// one digest with no record of the last scan: there is nothing to compare, and a change it may
// hold is not dropped in silence (it stays "changed", named by no file). What this lets through:
// a change, between the last scan of the older build and this one, of a file only one of the two
// read whole. The checks still read the files as they are.
func rebaseFiles(item *store.SeenItem, bundle *model.Bundle, fp map[string]string) bool {
	current, has := fp[FieldFiles]
	accepted, had := item.Accepted[FieldFiles]
	if bundle == nil || !has || !had || accepted == current {
		return false
	}
	switch {
	case item.LastFiles != "" && item.LastFiles != accepted:
		return false
	case item.LastFiles == "" && item.AcceptedFiles == nil:
		return false
	}
	now := FileDigests(bundle)
	differs := false
	if item.AcceptedFiles != nil {
		cut := map[string]bool{}
		for _, u := range bundle.Unread {
			cut[u.Path] = true
		}
		for _, f := range ownFiles(bundle) {
			k := digest(f.Path)
			was, ok := item.AcceptedFiles[k]
			_, cutThen := item.AcceptedFiles[unreadKey(f.Path)]
			if !ok || cutThen || cut[f.Path] {
				// Not read whole on one side: a limit that moved changes its digest.
				continue
			}
			if was != now[k] {
				now[k], differs = was, true
			}
		}
	}
	if !differs {
		item.Accepted[FieldFiles] = current
	}
	item.AcceptedFiles = now
	return true
}
