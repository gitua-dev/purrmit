package verdict

import (
	"time"

	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
)

// If discovery matches a newly found item to a remembered pre-install check, the item
// is known and does not get a new-item reason. That launch shows the match once and
// asks no question about it. The check supplies no user answer, so the item's own
// findings are still judged as usual.

// newestFor is how long a check of a package's newest release covers an unpinned launch of it.
// The newest release moves on: an old check says nothing of what such a launch starts now.
const newestFor = 7 * 24 * time.Hour

// checkedAt returns when a thing first found now was checked before it was installed; nil when no
// remembered check matches. A check matches a thing of its kind when its files are the thing's
// files and both readings were complete (a skill, a folder), or when it was of the package and
// release the thing's launch starts (launch.PackageIdentity): the same exact release, or the newest
// one for a launch of the newest, checked by name within newestFor. A launch whose release is
// unresolved (a range, a tag, another registry or index) or that selects a separate program
// matches nothing. The newest matching
// check decides: when its verdict was bad, an older good one does not count, and the thing stays
// new and asks.
func (s *Session) checkedAt(ext *model.Extension, fp map[string]string) *time.Time {
	if len(s.checked) == 0 {
		return nil
	}
	var exact, newest string
	if ext.Launch != nil {
		info := launch.Parse(ext.Launch)
		if id, ok := info.PackageIdentity(); ok && info.Eligible() {
			switch id.Release {
			case launch.ReleaseExact:
				exact = store.CheckedDigest(id.Source())
			case launch.ReleaseNewest:
				newest = store.CheckedDigest(id.Source())
			}
		}
	}
	files := ""
	if ext.Bundle.Complete() {
		files = fp[FieldFiles]
	}
	kind := ext.Kind.Code()
	now := s.env.Now()
	for i := len(s.checked) - 1; i >= 0; i-- {
		c := &s.checked[i]
		if c.Kind != kind {
			continue
		}
		if (files != "" && !c.Partial && c.Fingerprint[FieldFiles] == files) ||
			(exact != "" && c.Source == exact) ||
			(newest != "" && c.Newest == newest && now.Sub(c.At) <= newestFor) {
			if c.Verdict == model.VerdictBad.Code() {
				return nil
			}
			at := c.At
			return &at
		}
	}
	return nil
}

// notice says that a record was checked before it was installed, in the session that found it
// only (Session.noticed): a later launch says nothing, even at the same clock time. Something the
// app does not load says nothing either.
func (s *Session) notice(ext *model.Extension, k string, item *store.SeenItem) {
	if s.noticed[k] && item.Checked != nil && !ext.Judgement.Off {
		ext.Judgement.Checked = *item.Checked
	}
}
