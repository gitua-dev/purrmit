package verdict

import (
	"errors"
	"slices"
	"sort"
	"time"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
)

// forgetAfter is how long an extension that is no longer found stays remembered. It is not
// forgotten at once: what a scan finds depends on the folder purrmit runs in and on files that
// may be unreadable for a moment, and coming back must not make a known thing "new".
const forgetAfter = 180 * 24 * time.Hour

// Errors of Answer.
var (
	// ErrBad: "Підтвердити" was given for something with a bad finding. Bad is never answered
	// away. The only answer it takes is store.AnswerKeep, and the verdict stays bad.
	ErrBad = errors.New("verdict: a bad finding cannot be settled by an answer")
	// ErrAnswer: an answer kind nobody knows.
	ErrAnswer = errors.New("verdict: unknown answer")
)

// Session is one launch's view of what purrmit remembers. Open it once, Judge every scan with
// it, give it the user's answers.
type Session struct {
	env     *env.Env
	seen    *store.Seen
	persist bool
	// dirty: something changed that is not on disk yet. It outlives a failed write, so the next
	// Judge tries again.
	dirty bool
	// loadErr is the error of reading the memory. It is reported for the whole launch: a write
	// that then succeeds replaces the damaged file, and the user is still told the memory began
	// anew.
	loadErr error
	// Err is the error of reading the memory or, after a failed write, of that write. Judging
	// goes on without it: the verdicts of this launch are right, they are just not remembered.
	Err error
	// notSaved is why the memory on disk does not hold what this session knows; nil when it does.
	notSaved error
	// checked is the memory of link checks (store.Checked), to recognise a thing checked before
	// it was installed; noticed holds the keys this session itself recognised so, the only ones
	// that show the notice, once in the launch that found them.
	checked []store.CheckedItem
	noticed map[string]bool
	// first: the memory held nothing when this session judged for the first time.
	first bool
}

// First reports a session that began without a memory: there was no launch before it.
func (s *Session) First() bool { return s.first }

// Open reads the memory of the environment. A memory written by a newer purrmit is never written
// over: the session judges as on a first run and saves nothing.
func Open(e *env.Env) *Session {
	seen, err := store.LoadSeen(e)
	// A memory of checks that cannot be read only makes a checked thing look unchecked (new).
	checked, _ := store.LoadChecked(e)
	s := &Session{
		env: e, seen: seen, persist: !errors.Is(err, store.ErrNewerState), loadErr: err, Err: err,
		checked: checked.Items, noticed: map[string]bool{},
	}
	if !s.persist {
		s.notSaved = err
	}
	return s
}

// NotSaved is why what this session remembers ends with it: the last write of the memory failed,
// or the memory is of a newer purrmit (store.ErrNewerState). nil when the memory is written.
func (s *Session) NotSaved() error { return s.notSaved }

// Peek reads the memory and never writes it: for the plain list and JSON, which change nothing
// on the computer. What such a launch sees for the first time is judged, not remembered.
func Peek(e *env.Env) *Session {
	s := Open(e)
	s.persist = false
	return s
}

// Memory is a session that remembers only while it lives: for made-up data and for tests. With
// known false it behaves like a launch after the first one, so what it has not seen is new.
func Memory(e *env.Env, known bool) *Session {
	seen := &store.Seen{Items: map[string]*store.SeenItem{}, Fresh: known, Epoch: Epoch}
	return &Session{env: e, seen: seen, noticed: map[string]bool{}}
}

func off(ext *model.Extension) bool {
	return ext.State == model.StateDisabled || ext.State == model.StateDisabledByPurrmit
}

// A hook program can run unrelated commands in different projects. Share
// recognition only with a command line the user has already seen.
type knownRecord struct{ group, command string }

func recordGroup(ext *model.Extension, fp map[string]string) knownRecord {
	r := knownRecord{group: ext.Group}
	if ext.Kind == model.KindHook {
		r.command = fp[FieldCommand]
	}
	return r
}

// Judge fills the Judgement of every extension from its findings, from what was seen before and
// from the user's answers, and remembers what is seen for the first time. The Judgement of a
// plugin includes the reasons of its parts.
func (s *Session) Judge(apps []clients.AppResult) {
	now := s.env.Now()
	s.first = s.first || s.seen.Fresh
	upgrade := !s.seen.Fresh && s.seen.Epoch < Epoch
	if upgrade && s.seen.Epoch < bundleTextEpoch {
		for _, item := range s.seen.Items {
			_, item.LegacyFiles = item.Accepted[FieldFiles]
		}
	}
	if upgrade && s.seen.Epoch < windowsSideIDEpoch {
		s.migrateWindowsSide(apps)
	}
	// The same thing loaded by one more app (a skill folder another app starts to read) is not a
	// new thing: it is known as soon as one of its records is.
	knownGroup := map[knownRecord]bool{}
	for a := range apps {
		app := &apps[a]
		byID := indexByID(app)
		for i := range app.Extensions {
			ext := &app.Extensions[i]
			if item := s.seen.Items[key(s.env, ext, root(ext, byID))]; item != nil && item.Known && ext.Group != "" {
				knownGroup[recordGroup(ext, item.Accepted)] = true
			}
		}
	}
	for a := range apps {
		app := &apps[a]
		byID := indexByID(app)
		for i := range app.Extensions {
			ext := &app.Extensions[i]
			k := key(s.env, ext, root(ext, byID))
			fp := Fingerprint(s.env, ext)
			item := s.seen.Items[k]
			if item == nil && upgrade && s.seen.Epoch < hookIDEpoch {
				// Carry the hook's answers and open changes from its display-name key to its program key.
				if lk := legacyHookKey(s.env, ext, root(ext, byID)); lk != "" && lk != k && s.seen.Items[lk] != nil {
					item = s.seen.Items[lk]
					delete(s.seen.Items, lk)
					s.seen.Items[k] = item
					s.dirty = true
				}
			}
			switch {
			case item == nil:
				// A key first found during a discovery upgrade may represent an item that was there all
				// along. Treat it as known.
				known := s.seen.Fresh || knownGroup[recordGroup(ext, fp)] || upgrade || ext.Shipped
				item = &store.SeenItem{FirstSeen: now, LastSeen: now, Known: known, Accepted: fp, AcceptedFiles: FileDigests(ext.Bundle), AcceptedLines: LineDigests(ext)}
				if !known {
					// Treat an item checked before installation as known.
					if at := s.checkedAt(ext, fp); at != nil {
						item.Known, item.Checked = true, at
						s.noticed[k] = true
					}
				}
				s.seen.Items[k] = item
				s.dirty = true
			case ext.Shipped && !item.Known && item.Answer == nil:
				// Clear a new mark left by discovery before it could recognize the app's shipped root.
				item.Known = true
				s.dirty = true
			case upgrade && s.seen.Epoch < legacyNewEpoch && !item.Known && item.Answer == nil:
				// Recorded as new by a build that guessed it (legacyNewEpoch).
				item.Known = true
				s.dirty = true
			}
			if upgrade && adoptNewFields(item, ext, fp) {
				s.dirty = true
			}
			if item.LegacyFiles && migrateBundleDigest(item, ext.Bundle, fp) {
				s.dirty = true
			}
			if upgrade && s.seen.Epoch < notesEpoch && forgetNotes(item, ext, fp) {
				s.dirty = true
			}
			if upgrade && s.seen.Epoch < filesEpoch && rebaseFiles(item, ext.Bundle, fp) {
				s.dirty = true
			}
			if upgrade && s.seen.Epoch < unreadFilesEpoch && ext.Bundle != nil && migrateUnreadDigest(item, ext.Bundle, fp) {
				s.dirty = true
			}
			if item.AcceptedFiles == nil && ext.Bundle != nil && item.Accepted[FieldFiles] == fp[FieldFiles] {
				// Fill in missing per-file digests when the bundle matches the accepted state.
				// Without that baseline, an open change cannot name the files.
				item.AcceptedFiles = FileDigests(ext.Bundle)
				s.dirty = true
			}
			if item.AcceptedLines == nil && item.Accepted[FieldCommand] != "" && item.Accepted[FieldCommand] == fp[FieldCommand] {
				// The same for the command lines, so a later change can name the new line.
				item.AcceptedLines = LineDigests(ext)
				s.dirty = item.AcceptedLines != nil || s.dirty
			}
			if now.Sub(item.LastSeen) >= 24*time.Hour {
				item.LastSeen = now
				s.dirty = true
			}
			if files, ok := fp[FieldFiles]; ok && item.LastFiles != files {
				item.LastFiles = files
				s.dirty = true
			}
			ext.Judgement = judge(ext, item, fp)
			s.notice(ext, k, item)
		}
		for _, i := range app.TopLevel() {
			rollUp(app, i)
		}
	}
	for k, item := range s.seen.Items {
		if now.Sub(item.LastSeen) > forgetAfter {
			delete(s.seen.Items, k)
			s.dirty = true
		}
	}
	if s.seen.Fresh {
		s.seen.Baseline, s.seen.Fresh = now, false
		s.dirty = true
	}
	if s.seen.Epoch != Epoch {
		s.seen.Epoch = Epoch
		s.dirty = true
	}
	if s.dirty {
		_ = s.save()
	}
}

// save writes the memory. Another purrmit may have written the file since this session read it
// (two windows open at once): what it recorded and this session did not is taken over first, so
// neither loses an answer, a scan or a check. The read and the write hold the memory's lock
// (store.Locked). The returned error is the one of this write.
func (s *Session) save() error {
	if !s.persist {
		return nil
	}
	s.notSaved = store.Locked(s.env, "seen.json", s.mergeAndSave)
	return s.notSaved
}

func (s *Session) mergeAndSave() error {
	disk, err := store.LoadSeen(s.env)
	if errors.Is(err, store.ErrNewerState) {
		s.persist, s.Err = false, err
		return err
	}
	if err == nil && !disk.Fresh {
		now := s.env.Now()
		for k, theirs := range disk.Items {
			if disk.Epoch < bundleTextEpoch {
				_, theirs.LegacyFiles = theirs.Accepted[FieldFiles]
			}
			ours := s.seen.Items[k]
			if ours == nil {
				if now.Sub(theirs.LastSeen) <= forgetAfter {
					s.seen.Items[k] = theirs
				}
				continue
			}
			// What either window learned of the thing stays: the latest scan, the first
			// discovery, that it is known and that it was checked before install.
			if theirs.LastSeen.After(ours.LastSeen) {
				ours.LastSeen = theirs.LastSeen
			}
			if !theirs.FirstSeen.IsZero() && theirs.FirstSeen.Before(ours.FirstSeen) {
				ours.FirstSeen = theirs.FirstSeen
			}
			ours.Known = ours.Known || theirs.Known
			if ours.Checked == nil {
				ours.Checked = theirs.Checked
			}
			if theirs.Answer != nil && (ours.Answer == nil || theirs.Answer.At.After(ours.Answer.At)) {
				// The accepted state goes with the answer about it, whole.
				ours.Answer, ours.Accepted, ours.Known = theirs.Answer, theirs.Accepted, true
				ours.AcceptedFiles, ours.AcceptedLines = theirs.AcceptedFiles, theirs.AcceptedLines
				ours.LegacyFiles = theirs.LegacyFiles
			}
		}
	}
	if err := store.SaveSeen(s.env, s.seen); err != nil {
		s.Err = err
		return err
	}
	s.dirty, s.Err = false, s.loadErr
	return nil
}

func indexByID(app *clients.AppResult) map[string]*model.Extension {
	byID := make(map[string]*model.Extension, len(app.Extensions))
	for i := range app.Extensions {
		byID[app.Extensions[i].ID] = &app.Extensions[i]
	}
	return byID
}

// root returns the plugin a record is remembered under: the record itself for a plugin, its
// parent for a part of one, nil otherwise.
func root(ext *model.Extension, byID map[string]*model.Extension) *model.Extension {
	if ext.Kind == model.KindPlugin {
		return ext
	}
	if p := byID[ext.Parent]; p != nil && p.Kind == model.KindPlugin {
		return p
	}
	return nil
}

// judge is the verdict of one record on its own: bad when a finding of that level
// exists, worth a look when a reason is not answered, fine otherwise.
func judge(ext *model.Extension, item *store.SeenItem, fp map[string]string) model.Judgement {
	if ext.Kind == model.KindSetting {
		// A switch of the app itself is the user's own choice: it is told as a fact, never
		// judged and never asked about, whatever the memory holds of an earlier answer.
		return model.Judgement{Verdict: model.VerdictNone}
	}
	var j model.Judgement
	changed := changedFields(item.Accepted, fp)
	// An answer is about the extension as it was then. Once a meaningful field differs, the
	// answer no longer covers it.
	var answer *store.SeenAnswer
	settled := map[string]bool{}
	if item.Answer != nil && len(changed) == 0 {
		answer = item.Answer
		for _, t := range answer.Reasons {
			settled[t] = true
		}
		j.Answered = answer.At
	}
	bad, openBad, openLook := 0, 0, 0
	// What the memory says comes before the findings of the same level: it is why the thing is
	// in the list (again), and a row shows its first reason.
	if len(changed) > 0 {
		r := model.Reason{ID: model.ReasonChanged, Verdict: model.VerdictLook, ExtID: ext.ID, Changed: changed}
		if slices.Contains(changed, FieldFiles) {
			r.Files = fileChange(item, ext.Bundle)
		}
		if slices.Contains(changed, FieldCommand) && item.AcceptedLines != nil {
			r.KnownLines = item.AcceptedLines
		}
		r.Unread = onlyUpdate(changed) && unreadChange(r.Files, ext.Bundle)
		if onlyUpdate(changed) && !r.Unread {
			// New files or a new version, and the same command, address, keys and events: an
			// update. It is told, not asked about; what the checks find in the new files decides.
			// Files not read to the end decide nothing, so a change among them stays a question.
			r.Verdict = model.VerdictOK
			j.Update = &r
		} else {
			openLook++
			j.Reasons = append(j.Reasons, r)
		}
	}
	if !item.Known {
		openLook++
		j.Reasons = append(j.Reasons, model.Reason{ID: model.ReasonNew, Verdict: model.VerdictLook, ExtID: ext.ID, Since: item.FirstSeen})
	}
	for i := range ext.Findings {
		f := &ext.Findings[i]
		switch f.Outcome {
		case model.OutcomeBad:
			bad++
			j.Reasons = append(j.Reasons, model.Reason{ID: f.ID, Verdict: model.VerdictBad, Finding: f, ExtID: ext.ID})
			// Only "keep it anyway" covers a bad finding, and it does not change the verdict.
			if answer == nil || answer.Kind != store.AnswerKeep || !settled[token(f)] {
				openBad++
			}
		case model.OutcomeNote:
			j.Notes = append(j.Notes, model.Reason{ID: f.ID, Verdict: model.VerdictOK, Finding: f, ExtID: ext.ID})
		case model.OutcomeWorthALook:
			r := model.Reason{ID: f.ID, Verdict: model.VerdictLook, Finding: f, ExtID: ext.ID}
			if settled[token(f)] {
				j.Settled = append(j.Settled, r)
				continue
			}
			openLook++
			j.Reasons = append(j.Reasons, r)
		}
	}
	sort.SliceStable(j.Reasons, func(a, b int) bool { return j.Reasons[a].Verdict > j.Reasons[b].Verdict })
	switch {
	case bad > 0:
		j.Verdict = model.VerdictBad
		j.Kept = openBad == 0 && openLook == 0
	case openLook > 0:
		j.Verdict = model.VerdictLook
	default:
		j.Verdict = model.VerdictOK
	}
	if off(ext) {
		// What the app does not load cannot act. Its reasons stay listed for the card.
		j.Off, j.Verdict, j.Kept = true, model.VerdictOK, false
	}
	return j
}

// onlyUpdate reports a change that an update of an extension makes and nothing more: every
// changed field is the files or the version. What an extension starts, where it connects, which
// keys it gets and when it runs are never among them.
func onlyUpdate(changed []string) bool {
	for _, f := range changed {
		if f != FieldFiles && f != FieldVersion {
			return false
		}
	}
	return len(changed) > 0
}

// mergeUpdate adds the update of a part to the one of its plugin: the fields and the file
// names of both, each once.
func mergeUpdate(into, part *model.Reason) *model.Reason {
	if part == nil {
		return into
	}
	if into == nil {
		r := *part
		return &r
	}
	r := *into
	r.Changed = nil
	for _, f := range Fields {
		if slices.Contains(into.Changed, f) || slices.Contains(part.Changed, f) {
			r.Changed = append(r.Changed, f)
		}
	}
	if into.Files != nil || part.Files != nil {
		fc := &model.FileChange{}
		for _, src := range []*model.FileChange{into.Files, part.Files} {
			if src == nil {
				continue
			}
			fc.Changed = append(fc.Changed, src.Changed...)
			fc.Added = append(fc.Added, src.Added...)
			fc.Removed += src.Removed
		}
		slices.Sort(fc.Changed)
		slices.Sort(fc.Added)
		fc.Changed, fc.Added = slices.Compact(fc.Changed), slices.Compact(fc.Added)
		r.Files = fc
	}
	return &r
}

// Check is the verdict of a thing looked at before it is installed (a link check): its findings
// alone. Nothing about it is new or changed, and no answer of the user covers it.
func Check(ext *model.Extension) model.Judgement {
	return judge(ext, &store.SeenItem{Known: true}, nil)
}

// rollUp adds the reasons of a plugin's parts to the plugin: the row of a list stands for all
// of it, and worst wins.
func rollUp(app *clients.AppResult, top int) {
	ext := &app.Extensions[top]
	var parts []*model.Extension
	for i := range app.Extensions {
		if part := &app.Extensions[i]; i != top && part.Parent == ext.ID {
			parts = append(parts, part)
		}
	}
	ext.Judgement = RolledUp(ext, parts)
}

// RolledUp is the judgement of a plugin with the reasons and the verdict of its parts, the one
// every report of the plugin carries (home, the list, JSON, the check of its link). Anything but
// a plugin, or a plugin that is off, keeps its own.
func RolledUp(ext *model.Extension, parts []*model.Extension) model.Judgement {
	j := ext.Judgement
	if ext.Kind != model.KindPlugin || j.Off {
		return j
	}
	j.Reasons = slices.Clone(j.Reasons)
	j.Settled = slices.Clone(j.Settled)
	j.Notes = slices.Clone(j.Notes)
	open := j.Open()
	for _, part := range parts {
		if part.Judgement.Off {
			continue
		}
		pj := part.Judgement
		j.Reasons = append(j.Reasons, pj.Reasons...)
		j.Settled = append(j.Settled, pj.Settled...)
		j.Notes = append(j.Notes, pj.Notes...)
		if pj.Verdict > j.Verdict {
			j.Verdict = pj.Verdict
		}
		if pj.Answered.After(j.Answered) {
			j.Answered = pj.Answered
		}
		j.Update = mergeUpdate(j.Update, pj.Update)
		open = open || pj.Open()
	}
	sort.SliceStable(j.Reasons, func(a, b int) bool { return j.Reasons[a].Verdict > j.Reasons[b].Verdict })
	j.Kept = j.Verdict == model.VerdictBad && !open
	return j
}

// Covered reports whether an answer given while looking at shown may cover other, another
// record of the same thing: every finding and every reason of other is one shown has too.
func Covered(shown, other *model.Extension) bool {
	if shown == other {
		return true
	}
	have := map[string]bool{}
	for i := range shown.Findings {
		have[token(&shown.Findings[i])] = true
	}
	for _, r := range shown.Judgement.Reasons {
		if r.Finding == nil {
			have[r.ID] = true
		}
	}
	for i := range other.Findings {
		if !have[token(&other.Findings[i])] {
			return false
		}
	}
	for _, r := range other.Judgement.Reasons {
		if r.Finding == nil && !have[r.ID] {
			return false
		}
	}
	return true
}

// Ref points at one record: an app of the scan and an extension in it.
type Ref struct{ App, Ext int }

// Answer records the user's answer about an item (every record of it, in every app, with the
// parts of a plugin) and judges the scan again. kind is store.AnswerMine or store.AnswerKeep.
//
// AnswerMine settles the reasons of the level "worth a look" until the thing changes. It is
// refused with ErrBad when the item has a bad finding. AnswerKeep is the answer for something
// bad: it is remembered, the item reads as kept, and its verdict stays bad.
func (s *Session) Answer(apps []clients.AppResult, refs []Ref, kind string) error {
	if kind != store.AnswerMine && kind != store.AnswerKeep {
		return ErrAnswer
	}
	type target struct {
		ext  *model.Extension
		root *model.Extension
	}
	var targets []target
	hasBad := false
	for _, r := range refs {
		if r.App < 0 || r.App >= len(apps) || r.Ext < 0 || r.Ext >= len(apps[r.App].Extensions) {
			continue
		}
		app := &apps[r.App]
		byID := indexByID(app)
		top := &app.Extensions[r.Ext]
		for i := range app.Extensions {
			ext := &app.Extensions[i]
			if i != r.Ext && (ext.Parent != top.ID || top.Kind != model.KindPlugin) {
				continue
			}
			targets = append(targets, target{ext, root(ext, byID)})
			for _, f := range ext.Findings {
				hasBad = hasBad || f.Outcome == model.OutcomeBad
			}
		}
	}
	if kind == store.AnswerMine && hasBad {
		return ErrBad
	}
	now := s.env.Now()
	for _, t := range targets {
		k := key(s.env, t.ext, t.root)
		item := s.seen.Items[k]
		if item == nil {
			item = &store.SeenItem{FirstSeen: now, LastSeen: now}
			s.seen.Items[k] = item
		}
		answer := &store.SeenAnswer{At: now, Kind: kind}
		for i := range t.ext.Findings {
			answer.Reasons = append(answer.Reasons, token(&t.ext.Findings[i]))
		}
		item.Known, item.Accepted, item.Answer = true, Fingerprint(s.env, t.ext), answer
		item.AcceptedFiles, item.AcceptedLines = FileDigests(t.ext.Bundle), LineDigests(t.ext)
		item.LegacyFiles = false
	}
	s.dirty = true
	err := s.save()
	s.Judge(apps)
	return err
}

// AcceptUpdates takes the things at refs as they are now for the accepted state: the answer to
// an ordinary update (model.Judgement.Updated), for one thing or for all of them at once. Each
// ref is a top-level record of a thing that is an ordinary update as a whole (UpdatedThings),
// and stands for every record of that thing; a plugin goes with its parts that are on. Only the files and the version are accepted, and only
// where nothing else changed. Anything else is left as it is: a record of a thing that is bad or
// worth a look in some app, a part given by itself, a record that is off. So this never settles
// a question, and never takes half of a thing.
//
// An answer given before stays as the fact that the user answered, and covers no finding any
// more: it was about the files as they were, and a finding that shows up in the accepted files
// later is a new one. Then the scan is judged again.
func (s *Session) AcceptUpdates(apps []clients.AppResult, refs []Ref) error {
	// A ref stands for its whole thing: every record of it, in every app, is accepted together.
	whole := map[Ref][]Ref{}
	for _, th := range UpdatedThings(apps) {
		for _, r := range th.Refs {
			whole[r] = th.Refs
		}
	}
	var take []Ref
	for _, r := range refs {
		for _, w := range whole[r] {
			if !slices.Contains(take, w) {
				take = append(take, w)
			}
		}
	}
	for _, r := range take {
		app := &apps[r.App]
		top := &app.Extensions[r.Ext]
		if !top.Judgement.Updated() {
			continue
		}
		byID := indexByID(app)
		for i := range app.Extensions {
			ext := &app.Extensions[i]
			if i != r.Ext && (ext.Parent != top.ID || top.Kind != model.KindPlugin || ext.Judgement.Off) {
				continue
			}
			item := s.seen.Items[key(s.env, ext, root(ext, byID))]
			if item == nil {
				continue
			}
			fp := Fingerprint(s.env, ext)
			changed := changedFields(item.Accepted, fp)
			if !onlyUpdate(changed) || unreadChange(fileChange(item, ext.Bundle), ext.Bundle) {
				continue
			}
			if item.Accepted == nil {
				item.Accepted = map[string]string{}
			}
			for _, f := range changed {
				if v, ok := fp[f]; ok {
					item.Accepted[f] = v
				} else {
					delete(item.Accepted, f)
				}
			}
			if slices.Contains(changed, FieldFiles) {
				item.AcceptedFiles, item.LegacyFiles = FileDigests(ext.Bundle), false
			}
			if item.Answer != nil {
				item.Answer = &store.SeenAnswer{At: item.Answer.At, Kind: item.Answer.Kind}
			}
			s.dirty = true
		}
	}
	var err error
	if s.dirty {
		err = s.save()
	}
	s.Judge(apps)
	return err
}

// Acknowledge remembers a change the user made through purrmit. before holds the
// fingerprints of the changed records, by ID, as they were just before the write. A field that was
// accepted then takes its new value as accepted, so the card does not report purrmit's own change
// as "changed since you saw it"; a field that was already changed before the write stays open (a
// change nobody looked at is never swallowed by an unrelated action). A nil entry of before is a
// record purrmit added itself: it is known as it is now, so it reads neither
// "new" nor "checked before it was installed". Then the scan is judged again.
func (s *Session) Acknowledge(apps []clients.AppResult, before map[string]map[string]string) error {
	for a := range apps {
		app := &apps[a]
		byID := indexByID(app)
		for i := range app.Extensions {
			ext := &app.Extensions[i]
			was, ok := before[ext.ID]
			if !ok {
				continue
			}
			k := key(s.env, ext, root(ext, byID))
			item := s.seen.Items[k]
			if was == nil {
				now := s.env.Now()
				if item == nil {
					item = &store.SeenItem{FirstSeen: now, LastSeen: now}
					s.seen.Items[k] = item
				}
				// An answer stays: it settles only the reasons it named, so it covers nothing new
				// (and the merge of two windows could not take it away).
				item.Known = true
				item.Accepted, item.AcceptedFiles, item.AcceptedLines = Fingerprint(s.env, ext), FileDigests(ext.Bundle), LineDigests(ext)
				item.LegacyFiles = false
				delete(s.noticed, k)
				s.dirty = true
				continue
			}
			if item == nil {
				continue
			}
			for field, v := range Fingerprint(s.env, ext) {
				if old, seen := item.Accepted[field]; seen && old == was[field] && old != v {
					item.Accepted[field] = v
					s.dirty = true
					if field == FieldFiles {
						item.AcceptedFiles = FileDigests(ext.Bundle)
					}
					if field == FieldCommand {
						item.AcceptedLines = LineDigests(ext)
					}
				}
			}
		}
	}
	var err error
	if s.dirty {
		err = s.save()
	}
	s.Judge(apps)
	return err
}

// Item is one thing the home screen and the plain list name before everything else: an
// extension that is not fine, once, however many apps load it; or an app whose settings cannot
// be read.
type Item struct {
	// Refs are the records of the item, in the order of the apps. Empty for an app problem.
	Refs    []Ref
	Verdict model.Verdict
	// Kept: bad, and the user chose to keep it.
	Kept bool
	// Reasons are the open reasons of the first record, worst first.
	Reasons []model.Reason
	// Checked is set for a thing that is fine and was checked before it was installed: it is
	// listed once, in the launch that found it, with no question.
	Checked time.Time
	// Problem and ProblemApp are set for an app whose settings file cannot be read.
	Problem    *clients.Problem
	ProblemApp int
}

// rank orders items: bad first, then worth a look, then bad things the user kept, then fine
// things checked before they were installed.
func (it Item) rank() int {
	switch {
	case it.Verdict == model.VerdictBad && !it.Kept:
		return 0
	case it.Verdict == model.VerdictLook:
		return 1
	case it.Verdict == model.VerdictBad:
		return 2
	}
	return 3
}

// Items returns what is not fine on this computer, worst first, then in the order of the apps,
// and after it what was found for the first time in this launch having been checked before it
// was installed (Item.Checked).
// The same thing in several apps (a skill folder two apps read, a hook program two apps start)
// is one item.
func Items(apps []clients.AppResult) []Item {
	var out []Item
	byGroup := map[string]int{}
	for a := range apps {
		app := &apps[a]
		if !app.Present {
			continue
		}
		for p := range app.Problems {
			out = append(out, Item{Verdict: model.VerdictLook, Problem: &app.Problems[p], ProblemApp: a})
		}
		for _, i := range app.TopLevel() {
			ext := &app.Extensions[i]
			j := ext.Judgement
			if j.Verdict <= model.VerdictOK && (j.Checked.IsZero() || offBad(app, ext)) {
				// Something bad that is off is told among the turned off, never as checked.
				continue
			}
			group := ext.Group
			if group == "" {
				group = ext.ID
			}
			if at, seen := byGroup[group]; seen {
				it := &out[at]
				it.Refs = append(it.Refs, Ref{a, i})
				if j.Verdict > it.Verdict {
					it.Verdict, it.Reasons = j.Verdict, j.Reasons
				}
				it.Kept = it.Kept && j.Kept
				if it.Checked.IsZero() {
					it.Checked = j.Checked
				}
				continue
			}
			byGroup[group] = len(out)
			out = append(out, Item{Refs: []Ref{{a, i}}, Verdict: j.Verdict, Kept: j.Kept, Reasons: j.Reasons, Checked: j.Checked})
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].rank() < out[b].rank() })
	return out
}

// Summary is the verdict of an app or of the whole computer with the counts behind it.
type Summary struct {
	Verdict model.Verdict
	// Bad, Look and Kept count the things that are bad, worth a look, and bad but kept by the
	// user. For the computer they count items (one thing in two apps is one); for an app, its rows.
	Bad, Look, Kept int
	// Fine is the number of extensions that are fine and on: for the computer things (Things),
	// for an app its rows.
	Fine int
	// Updated is the number of extensions with an ordinary update nobody answered yet: for the
	// computer things (UpdatedThings), for an app its rows. They are not among Fine.
	Updated int
	// Off is the number of extensions that are off: for the computer things (OffThings), for an
	// app its rows.
	Off int
	// OffBad is the number of those that are off and have a bad finding (OffThings).
	OffBad int
	// LastName and LastAnswered tell what the user last answered about; zero when nothing.
	LastName     string
	LastAnswered time.Time
	// The caller sets Pending while startup lookups run, so the verdict stays provisional.
	Pending bool
	// The caller sets Incomplete when startup lookups finish without list answers for every
	// package. The verdict stays provisional.
	Incomplete bool
	// NotAllRead counts, among the fine ones (Fine), the extensions whose files were not all
	// read and whose unread part could change what they say (model.Bundle.UnreadCouldChange):
	// nothing bad was found in what was read, which is less than a clean, complete reading.
	NotAllRead int
	// ListPart: something that lists extensions (a settings file, a plugin's file, a folder past
	// its limit) could not be read to the end, so what was found is not all there is.
	ListPart bool
	// The caller sets First when nothing was remembered before this launch (Session.First): what is
	// new since last time cannot be told.
	First bool
}

// notAllRead reports a record whose files were not all read in a way that could matter.
func notAllRead(ext *model.Extension) bool {
	return ext.Bundle != nil && ext.Bundle.UnreadCouldChange()
}

func (s *Summary) count(v model.Verdict, kept bool) {
	switch {
	case v == model.VerdictBad && kept:
		s.Kept++
	case v == model.VerdictBad:
		s.Bad++
	case v == model.VerdictLook:
		s.Look++
	}
}

func (s *Summary) settle() {
	switch {
	case s.Bad+s.Kept > 0:
		s.Verdict = model.VerdictBad
	case s.Look > 0:
		s.Verdict = model.VerdictLook
	default:
		s.Verdict = model.VerdictOK
	}
}

// App is the verdict of one app: the worst of its rows, and a settings file that cannot be read
// is itself worth a look.
func App(app *clients.AppResult) Summary {
	var s Summary
	s.Look += len(app.Problems)
	s.ListPart = ListPart(app)
	for _, i := range app.TopLevel() {
		ext := &app.Extensions[i]
		j := ext.Judgement
		s.count(j.Verdict, j.Kept)
		if offBad(app, ext) {
			s.OffBad++
		}
		if j.Off {
			s.Off++
		}
		switch {
		case j.Verdict > model.VerdictOK || j.Off || ext.Kind == model.KindSetting:
		case j.Updated():
			s.Updated++
		default:
			s.Fine++
			if notAllRead(ext) {
				s.NotAllRead++
			}
		}
		if j.Answered.After(s.LastAnswered) {
			s.LastName, s.LastAnswered = ext.Name, j.Answered
		}
	}
	s.OffBad += len(offBadParts(app))
	s.settle()
	return s
}

// Things counts each extension once even when several apps load it. The home header uses
// that count and excludes app switches and unreadable files because neither is an
// extension. Those entries can still appear in the verdict list.
func Things(apps []clients.AppResult) int { return len(ThingList(apps)) }

// Machine is the verdict of the whole computer: the worst of everything found.
func Machine(apps []clients.AppResult) Summary {
	var s Summary
	for _, it := range Items(apps) {
		s.count(it.Verdict, it.Kept)
	}
	s.Off, s.OffBad = len(OffThings(apps)), OffBad(apps)
	s.Updated = len(UpdatedThings(apps))
	for _, th := range FineThings(apps) {
		s.Fine++
		for _, r := range th.Refs {
			if notAllRead(&apps[r.App].Extensions[r.Ext]) {
				s.NotAllRead++
				break
			}
		}
	}
	for a := range apps {
		if !apps[a].Present {
			continue
		}
		as := App(&apps[a])
		s.ListPart = s.ListPart || as.ListPart
		if as.LastAnswered.After(s.LastAnswered) {
			s.LastName, s.LastAnswered = as.LastName, as.LastAnswered
		}
	}
	s.settle()
	return s
}
