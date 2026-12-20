package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"time"

	"github.com/gitua-dev/purrmit/internal/env"
)

// MaxChecked bounds the memory of checks: the oldest records are dropped first.
const MaxChecked = 500

// Checked remembers completed link checks so
// a thing checked before it was installed can be recognised once discovery finds it. Like
// seen.json it holds digests and times only: no link, name or file of the thing in clear.
type Checked struct {
	Schema int           `json:"schema"`
	Items  []CheckedItem `json:"items"`
}

// CheckedItem is one finished check.
type CheckedItem struct {
	At time.Time `json:"at"`
	// Source is a digest of what was checked: the link as purrmit understood it, pinned to what
	// was downloaded (repository, commit, folder).
	Source string `json:"source"`
	// Kind is the code of the kind of the thing (model.Kind.Code).
	Kind string `json:"kind"`
	// Fingerprint is the fingerprint of the record (internal/verdict), what an installed copy is
	// compared with.
	Fingerprint map[string]string `json:"fingerprint"`
	// Verdict is the code of the verdict of the check (model.Verdict.Code).
	Verdict string `json:"verdict"`
	// Newest is set for a check of a package by its name alone (no version in the link): a
	// digest of the package without a version, what an unpinned launch of it is matched by.
	Newest string `json:"newest,omitempty"`
	// Partial is true when some file of what was checked was not read (limits, a binary file, a
	// link): its files then match no installed copy, since the unread part may differ.
	Partial bool `json:"partial,omitempty"`
	// Programs are digests (CheckedDigest) of the programs the checked package release brings
	// (launch.ProgramSource): a launch that names one of them apart from the package is read.
	Programs []string `json:"programs,omitempty"`
}

// KnownProgram returns a test of whether a remembered check listed a program (a
// launch.ProgramSource), for the checks of a launch.
func (c *Checked) KnownProgram() func(source string) bool {
	known := map[string]bool{}
	if c != nil {
		for _, item := range c.Items {
			for _, p := range item.Programs {
				known[p] = true
			}
		}
	}
	return func(source string) bool { return known[CheckedDigest(source)] }
}

// CheckedDigest is the digest a source is remembered by. The installed side takes the same digest
// of what it finds (launch.PackageSource) to recognise a thing checked before it was installed.
func CheckedDigest(source string) string {
	sum := sha256.Sum256([]byte(source))
	return hex.EncodeToString(sum[:16])
}

func checkedPath(e *env.Env) string { return filepath.Join(e.StateDir(), "checked.json") }

// LoadChecked reads the memory of checks. A missing file is an empty memory; a damaged one is
// an empty memory and an error; one of a newer purrmit is ErrNewerState (do not write over it).
func LoadChecked(e *env.Env) (*Checked, error) {
	empty := &Checked{Schema: SchemaVersion}
	data, err := e.ReadFile(checkedPath(e))
	if errors.Is(err, fs.ErrNotExist) {
		return empty, nil
	}
	if err != nil {
		return empty, err
	}
	c := &Checked{}
	if err := json.Unmarshal(data, c); err != nil {
		return empty, err
	}
	switch {
	case c.Schema > SchemaVersion:
		return empty, ErrNewerState
	case c.Schema < 1:
		return empty, errors.New("store: the memory of checks has no schema")
	}
	return c, nil
}

// RememberCheck adds one check to the memory and writes it, readable by the user alone. A
// memory written by a newer purrmit is left as it is. A damaged one is started again: it can
// only make a checked thing look unchecked, never the other way round. Two windows checking at
// once both keep their check: the read and the write hold the memory's lock (Locked).
func RememberCheck(e *env.Env, item CheckedItem) error {
	return Locked(e, "checked.json", func() error {
		c, err := LoadChecked(e)
		if errors.Is(err, ErrNewerState) {
			return err
		}
		if !slices.ContainsFunc(c.Items, item.same) {
			c.Items = append(c.Items, item)
		}
		slices.SortStableFunc(c.Items, func(a, b CheckedItem) int { return a.At.Compare(b.At) })
		if over := len(c.Items) - MaxChecked; over > 0 {
			c.Items = c.Items[over:]
		}
		c.Schema = SchemaVersion
		data, err := json.MarshalIndent(c, "", "  ")
		if err != nil {
			return err
		}
		return e.WriteFileAtomic(checkedPath(e), append(data, '\n'), 0o600)
	})
}

// same is the identity of a remembered check: its time and what was checked.
func (c CheckedItem) same(o CheckedItem) bool { return c.At.Equal(o.At) && c.Source == o.Source }
