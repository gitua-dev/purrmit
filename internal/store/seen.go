package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/gitua-dev/purrmit/internal/env"
)

// Seen is what purrmit remembers between launches about the extensions it found: when each was
// first seen, the fingerprint the user last accepted, and the user's answers. The verdict
// function (internal/verdict) reads and updates it; this package only keeps it on disk.
//
// The file holds digests and times only: the key of an item is a digest of its identity, and no
// name, command line, address or key is ever written in clear, so it cannot leak a secret.
type Seen struct {
	Schema int `json:"schema"`
	// Epoch is the version of discovery and of the fingerprint the file was written by
	// (internal/verdict.Epoch). The verdict package uses it to reconcile old baselines
	// and newly discovered identities on upgrade.
	Epoch int `json:"epoch"`
	// Baseline is when the first scan was recorded. Everything found by it is taken as known.
	Baseline time.Time            `json:"baseline"`
	Items    map[string]*SeenItem `json:"items"`

	// Fresh is true when no file existed: this launch is the first scan.
	Fresh bool `json:"-"`
}

// SeenItem is the memory of one extension.
type SeenItem struct {
	FirstSeen time.Time `json:"first_seen"`
	LastSeen  time.Time `json:"last_seen"`
	// Known is false for an extension that appeared after the baseline and that the user has not
	// answered about.
	Known bool `json:"known"`
	// Accepted is the fingerprint the user last accepted, or the one of the first sight: a
	// digest per meaningful field.
	Accepted map[string]string `json:"accepted"`
	// AcceptedFiles is the digest of each file of the accepted fingerprint, by a digest of its
	// path inside the extension's folder so a change can name the files. Older memory lacks these
	// digests until the files are seen unchanged or accepted again.
	AcceptedFiles map[string]string `json:"accepted_files,omitempty"`
	// AcceptedLines are the digests of the command lines of the accepted fingerprint (a hook's,
	// one per line), so a change can tell a new line from the ones accepted. Older memory lacks
	// them until the lines are accepted again.
	AcceptedLines []string    `json:"accepted_lines,omitempty"`
	Answer        *SeenAnswer `json:"answer,omitempty"`
	// LastFiles is the digest of the files at the last scan, as the build that made it read them.
	// Equal to the accepted one, that scan showed no change of the files; an upgrade to a build
	// that reads otherwise uses it to tell a change already shown from one of its own reading.
	// Older memory lacks it.
	LastFiles string `json:"last_files,omitempty"`
	// LegacyFiles marks an accepted bundle digest written before text normalization.
	LegacyFiles bool `json:"legacy_files,omitempty"`
	// Checked records when the thing was checked before installation. It is set when
	// discovery first finds the thing and matches a remembered check, so it is
	// recognized as known instead of being called new.
	Checked *time.Time `json:"checked,omitempty"`
}

// Answer kinds.
const (
	// AnswerMine: "Знаю, це моє". Settles the reasons of the level "worth a look".
	AnswerMine = "mine"
	// AnswerKeep: "Лишити попри це" for something bad. The verdict stays bad.
	AnswerKeep = "keep"
)

// SeenAnswer is one answer of the user. It holds for the fingerprint in SeenItem.Accepted only.
type SeenAnswer struct {
	At   time.Time `json:"at"`
	Kind string    `json:"kind"`
	// Reasons are the findings the answer was about: an ID, with a digest of the finding's named
	// values after "#" when it has any (internal/verdict).
	Reasons []string `json:"reasons,omitempty"`
}

// ErrNewerState: the memory was written by a newer purrmit. It is left alone: this build neither
// reads it nor writes over it.
var ErrNewerState = errors.New("store: the memory was written by a newer version")

func seenPath(e *env.Env) string { return filepath.Join(e.StateDir(), "seen.json") }

// LoadSeen reads the memory. A missing file is a first run (Fresh). A damaged file is treated as
// a first run too and reported: taking everything as known again is the safe reading of it,
// since a file nobody can read must not turn every extension into "new". A file of a newer
// purrmit is a first run for this launch as well, with ErrNewerState: the caller must not save.
func LoadSeen(e *env.Env) (*Seen, error) {
	fresh := &Seen{Schema: SchemaVersion, Items: map[string]*SeenItem{}, Fresh: true}
	data, err := e.ReadFile(seenPath(e))
	if errors.Is(err, fs.ErrNotExist) {
		return fresh, nil
	}
	if err != nil {
		return fresh, err
	}
	s := &Seen{}
	if err := json.Unmarshal(data, s); err != nil {
		return fresh, err
	}
	switch {
	case s.Schema > SchemaVersion:
		return fresh, ErrNewerState
	case s.Schema < 1:
		return fresh, errors.New("store: the memory has no schema")
	}
	if s.Items == nil {
		s.Items = map[string]*SeenItem{}
	}
	for key, item := range s.Items {
		if item == nil {
			delete(s.Items, key)
		}
	}
	s.Schema = SchemaVersion
	return s, nil
}

// SaveSeen writes the memory, readable by the user alone.
func SaveSeen(e *env.Env, s *Seen) error {
	s.Schema = SchemaVersion
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := e.MkdirAll(e.StateDir(), 0o700); err != nil {
		return err
	}
	return e.WriteFileAtomic(seenPath(e), append(data, '\n'), 0o600)
}
