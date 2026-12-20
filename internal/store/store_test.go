package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/store"
)

func TestSettingsRoundTrip(t *testing.T) {
	e := envtest.Home(t, "")
	s, exists, err := store.LoadSettings(e)
	if err != nil || exists || s != store.Defaults() {
		t.Fatalf("first run: %+v, %v, %v", s, exists, err)
	}
	if e.Exists(e.StateDir()) {
		t.Fatal("loading must not create the state directory")
	}
	s.Language, s.Lookups, s.SkillOffer = store.LanguageUK, store.LookupsNo, true
	if err := store.SaveSettings(e, s); err != nil {
		t.Fatal(err)
	}
	got, exists, err := store.LoadSettings(e)
	if err != nil || !exists || got != s {
		t.Fatalf("after save: %+v, %v, %v; want %+v", got, exists, err, s)
	}
	info, err := os.Stat(filepath.Join(e.StateDir(), "settings.json"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("settings file mode = %v, %v; want 0600", info.Mode().Perm(), err)
	}
	dir, _ := os.Stat(e.StateDir())
	if dir.Mode().Perm() != 0o700 {
		t.Errorf("state directory mode = %v, want 0700", dir.Mode().Perm())
	}
}

func TestSettingsDamagedOrOdd(t *testing.T) {
	e := envtest.Home(t, "")
	if err := os.MkdirAll(e.StateDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(e.StateDir(), "settings.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, exists, err := store.LoadSettings(e)
	if err == nil || !exists || s != store.Defaults() {
		t.Errorf("damaged file: %+v, %v, %v", s, exists, err)
	}
	if err := os.WriteFile(path, []byte(`{"schema": 9, "language": "fr", "lookups": 5, "extra": 1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if s, _, _ := store.LoadSettings(e); s != store.Defaults() {
		t.Errorf("unknown values must fall back to the defaults: %+v", s)
	}
	if err := os.WriteFile(path, []byte(`{"language": "fr", "lookups": "no", "lookups_consent": 1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if s, _, _ := store.LoadSettings(e); s.Language != store.LanguageSystem || s.Lookups != store.LookupsNo {
		t.Errorf("unknown language must fall back, known lookups stay: %+v", s)
	}
}
