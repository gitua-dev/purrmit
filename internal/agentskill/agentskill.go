// Package agentskill manages the bundled `purrmit-check` skill, which asks agents to run
// `purrmit check` before installing an extension. It reports each app's skill status and
// builds the install request for the writer. The card's «Прибрати» moves the skill folder
// into purrmit's store, where it can be restored.
package agentskill

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/install"
	"github.com/gitua-dev/purrmit/internal/model"
)

// Name is the folder the skill is written as in an app's skill folder.
const Name = "purrmit-check"

//go:embed purrmit-check/SKILL.md
var skillText []byte

// Files are the files of the skill of this release.
func Files() []model.BundleFile {
	return []model.BundleFile{{Path: "SKILL.md", Data: append([]byte(nil), skillText...)}}
}

// Digest is the digest of the skill's text of this release (sha256 of SKILL.md).
func Digest() string { return digestOf(skillText) }

func digestOf(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

//go:embed earlier/1.md
var earlierText1 []byte

// earlier holds the texts of SKILL.md from earlier releases, newest last. A folder that
// holds one of them is purrmit's own skill gone stale: «Оновити» replaces it. A release that
// changes the text adds the previous one here.
var earlier = [][]byte{earlierText1}

// Request builds the same install request as a checked skill folder.
func Request(id string) *install.Request {
	files := Files()
	return &install.Request{ID: id, Skill: &install.Skill{Name: Name, Files: files, Text: files}}
}

// State is where an app stands with the skill.
type State uint8

const (
	// Missing: the app takes skills from purrmit and has no folder of the name: it can be ticked.
	Missing State = iota + 1
	// Added: the app has the folder with the text of this release.
	Added
	// Stale: the app has the folder with the text of an earlier release.
	Stale
	// Occupied: a folder of the name holds the user's own files and is left alone.
	Occupied
	// AccountOnly: the app takes skills only inside itself (Claude Desktop): not tickable.
	AccountOnly
	// NotYet: purrmit does not write skills into this app in this version: not tickable.
	NotYet
)

// AppState is one app on the skill screen.
type AppState struct {
	App   model.ClientID
	State State
	// Record is the installed folder's record (Added, Stale, Occupied): what «Прибрати» and
	// «Оновити» act on.
	Record *model.Extension
}

// Tickable reports an app the skill can be written into now.
func (s AppState) Tickable() bool { return s.State == Missing }

// States lists every app found on this computer with where it stands: the apps purrmit writes
// skills into first, in the order of install.Apps, then the rest in the order of the scan.
func States(apps []clients.AppResult) []AppState {
	var takers, rest []AppState
	for _, id := range install.Apps {
		for a := range apps {
			if apps[a].Spec.ID == id && apps[a].Present && install.TakesSkills(id) {
				takers = append(takers, stateOf(&apps[a]))
			}
		}
	}
	for a := range apps {
		if apps[a].Present && !install.TakesSkills(apps[a].Spec.ID) {
			rest = append(rest, stateOf(&apps[a]))
		}
	}
	return append(takers, rest...)
}

func stateOf(app *clients.AppResult) AppState {
	st := AppState{App: app.Spec.ID}
	if !install.TakesSkills(app.Spec.ID) {
		st.State = NotYet
		if app.Spec.ID == install.ClaudeDesktop {
			st.State = AccountOnly
		}
		return st
	}
	files := Files()
	s := install.SkillStatus(app, &install.Skill{Name: Name, Files: files, Text: files})
	st.Record = s.Record
	switch s.State {
	case install.Same:
		st.State = Added
	case install.Occupied:
		st.State = Occupied
		for _, text := range earlier {
			old := []model.BundleFile{{Path: "SKILL.md", Data: text}}
			if install.SkillStatus(app, &install.Skill{Name: Name, Files: old, Text: old}).State == install.Same {
				st.State = Stale
			}
		}
	default:
		st.State = Missing
	}
	return st
}

// AddedTo lists the apps that have the skill of this release, in the order of states.
func AddedTo(states []AppState) []model.ClientID {
	var out []model.ClientID
	for _, s := range states {
		if s.State == Added {
			out = append(out, s.App)
		}
	}
	return out
}

// Offer reports whether home shows the card `порада`: the user has not
// answered it, no app has the skill, and an app it can go into is on this computer.
func Offer(answered bool, states []AppState) bool {
	if answered {
		return false
	}
	can := false
	for _, s := range states {
		switch s.State {
		case Added, Stale:
			return false
		case Missing:
			can = true
		}
	}
	return can
}
