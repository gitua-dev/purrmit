package model

import "time"

// Verdict is the answer to "is this fine?" for an extension, an app or the whole computer.
// The zero value means nobody judged yet.
type Verdict uint8

// The three verdicts, ordered so that a greater value is worse.
const (
	VerdictNone Verdict = iota
	// VerdictOK: nothing bad was found and nothing waits for the user. It never means "safe".
	VerdictOK
	// VerdictLook: there is a reason the user has not answered.
	VerdictLook
	// VerdictBad: a finding of the level "bad" exists. No answer takes it away.
	VerdictBad
)

// Code returns the stable code of a verdict.
func (v Verdict) Code() string {
	switch v {
	case VerdictOK:
		return "ok"
	case VerdictLook:
		return "worth-a-look"
	case VerdictBad:
		return "bad"
	}
	return "not-judged"
}

// Reason IDs that are not findings.
const (
	// ReasonNew: the extension appeared after the first run and the user has not said it is theirs.
	ReasonNew = "new"
	// ReasonChanged: a meaningful field differs from what the user last accepted.
	ReasonChanged = "changed"
)

// Reason is one thing behind a verdict.
type Reason struct {
	// ID is a finding ID, ReasonNew or ReasonChanged.
	ID      string
	Verdict Verdict
	// Finding is set when the reason is a finding.
	Finding *Finding
	// ExtID is the record the reason is about: the extension itself or a part of a plugin.
	ExtID string
	// Changed lists the fields that differ (codes of internal/verdict), for ReasonChanged.
	Changed []string
	// Files says which files changed, for ReasonChanged with "files" in Changed; nil when the
	// memory has no digest per file to compare with.
	Files *FileChange
	// KnownLines are the digests of the command lines the user accepted (verdict.LineDigest), for
	// ReasonChanged with "command" in Changed: a line not among them is the new one. Nil when the
	// memory has none to compare with.
	KnownLines []string
	// Since is when the extension was first seen, for ReasonNew.
	Since time.Time
}

// Judgement is the verdict of one extension with everything behind it.
type Judgement struct {
	Verdict Verdict
	// Reasons are the open reasons, worst first. Empty for VerdictOK.
	Reasons []Reason
	// Settled are the reasons the user answered ("Знаю, це моє"); they no longer count.
	Settled []Reason
	// Notes are the findings worth knowing (model.OutcomeNote): shown on the card, never counted.
	Notes []Reason
	// Answered is when the user last answered about this extension; zero when never.
	Answered time.Time
	// Kept is true for a bad extension the user chose to keep. The verdict stays bad.
	Kept bool
	// Checked records when purrmit checked the extension before installation. The launch
	// that first finds it installed shows the match once. The match adds no reason to
	// the verdict and never prompts for an answer.
	Checked time.Time
	// Off is true when the app does not load the extension now. Its reasons are still listed
	// (they matter again if it is turned on) but the verdict is VerdictOK.
	Off bool
}

// Open reports whether something still waits for the user's answer.
func (j Judgement) Open() bool { return j.Verdict > VerdictOK && !j.Kept }

// FileChange is what changed among the files of an extension since the user last accepted them:
// paths inside its folder, sorted and sanitized. A removed file is only counted: the memory keeps
// a digest of its path, not the path.
type FileChange struct {
	Changed []string
	Added   []string
	Removed int
}
