// Package store is the only place that reads and writes purrmit's own state: settings, the
// snapshot of what was seen, check records and the history of changes.
// State lives as plain JSON in env.StateDir, readable by the user alone.
package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"

	"github.com/gitua-dev/purrmit/internal/env"
)

// SchemaVersion is written into every state file.
const SchemaVersion = 1

// Language setting values.
const (
	LanguageSystem = "system"
	LanguageUK     = "uk"
	LanguageEN     = "en"
)

// Lookups setting values: whether package names may be sent to the public registries.
const (
	LookupsAsk = "ask"
	LookupsYes = "yes"
	LookupsNo  = "no"
)

// LookupsConsent is the version of what a "yes" to lookups allows. 1: the names (and pinned
// versions) of installed npm and PyPI packages go to npm, PyPI and OSV.
// Raise it whenever lookups send more information or contact more services. An older "yes"
// requires renewed consent. A "no" stands across versions because it allows no requests.
const LookupsConsent = 1

// Settings holds the user's choices.
type Settings struct {
	Schema   int    `json:"schema"`
	Language string `json:"language"`
	Lookups  string `json:"lookups"`
	// SkillOffer is set once the agent skill's `порада` card was answered, with
	// «Додати скіл» or «Не зараз»: the card does not come back; the skill stays in settings.
	SkillOffer bool `json:"skill_offer_answered,omitempty"`
}

// Defaults are the settings of a first run.
func Defaults() Settings {
	return Settings{Schema: SchemaVersion, Language: LanguageSystem, Lookups: LookupsAsk}
}

func settingsPath(e *env.Env) string { return filepath.Join(e.StateDir(), "settings.json") }

// LoadSettings reads the settings. exists is false on a first run. A damaged file gives the
// defaults and an error; the caller may go on with the defaults.
func LoadSettings(e *env.Env) (s Settings, exists bool, err error) {
	data, err := e.ReadFile(settingsPath(e))
	if errors.Is(err, fs.ErrNotExist) {
		return Defaults(), false, nil
	}
	if err != nil {
		return Defaults(), true, err
	}
	s = Defaults()
	if err := json.Unmarshal(data, &s); err != nil {
		return Defaults(), true, err
	}
	var consent struct {
		Version int `json:"lookups_consent"`
	}
	if s.Lookups == LookupsYes && (json.Unmarshal(data, &consent) != nil || consent.Version != LookupsConsent) {
		// A yes to another question is no answer. A no sends nothing, so it stands.
		s.Lookups = LookupsAsk
	}
	if s.Language != LanguageUK && s.Language != LanguageEN {
		s.Language = LanguageSystem
	}
	if s.Lookups != LookupsYes && s.Lookups != LookupsNo {
		s.Lookups = LookupsAsk
	}
	s.Schema = SchemaVersion
	return s, true, nil
}

// SaveSettings writes the settings, creating the state directory if needed.
func SaveSettings(e *env.Env, s Settings) error {
	s.Schema = SchemaVersion
	disk := struct {
		Settings
		// Consent is the LookupsConsent an answer was given to; absent while nobody answered.
		Consent int `json:"lookups_consent,omitempty"`
	}{Settings: s}
	if s.Lookups == LookupsYes || s.Lookups == LookupsNo {
		disk.Consent = LookupsConsent
	}
	data, err := json.MarshalIndent(disk, "", "  ")
	if err != nil {
		return err
	}
	if err := e.MkdirAll(e.StateDir(), 0o700); err != nil {
		return err
	}
	return e.WriteFileAtomic(settingsPath(e), append(data, '\n'), 0o600)
}
