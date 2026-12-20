package store_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/store"
)

// A saved "yes" only counts for the current lookup consent version.
// A saved "no" counts for every version because it authorizes no requests.
func TestLookupsAnswerOfAnOlderQuestionIsAskedAgain(t *testing.T) {
	for _, tc := range []struct {
		file string
		want string
	}{
		{`{"schema": 1, "language": "uk", "lookups": "yes"}`, store.LookupsAsk},
		{`{"schema": 1, "language": "uk", "lookups": "no"}`, store.LookupsNo},
		{`{"schema": 1, "language": "uk", "lookups": "no", "lookups_consent": 99}`, store.LookupsNo},
		{`{"schema": 1, "language": "uk", "lookups": "yes", "lookups_consent": 0}`, store.LookupsAsk},
		{`{"schema": 1, "language": "uk", "lookups": "yes", "lookups_consent": 99}`, store.LookupsAsk},
		{`{"schema": 1, "language": "uk", "lookups": "yes", "lookups_consent": 1}`, store.LookupsYes},
		{`{"schema": 1, "language": "uk", "lookups": "no", "lookups_consent": 1}`, store.LookupsNo},
	} {
		e := envtest.Home(t, "")
		if err := os.MkdirAll(e.StateDir(), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(e.StateDir(), "settings.json"), []byte(tc.file), 0o600); err != nil {
			t.Fatal(err)
		}
		s, _, err := store.LoadSettings(e)
		if err != nil || s.Lookups != tc.want || s.Language != store.LanguageUK {
			t.Errorf("%s: %+v %v, want lookups %q", tc.file, s, err, tc.want)
		}
	}

	// A saved answer carries the consent it answers; "ask" carries none.
	e := envtest.Home(t, "")
	s := store.Defaults()
	s.Lookups = store.LookupsYes
	if err := store.SaveSettings(e, s); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(e.StateDir(), "settings.json"))
	if !strings.Contains(string(data), `"lookups_consent": 1`) {
		t.Errorf("saved yes without its consent: %s", data)
	}
	if got, _, _ := store.LoadSettings(e); got.Lookups != store.LookupsYes {
		t.Errorf("own answer lost: %+v", got)
	}
	s.Lookups = store.LookupsAsk
	if err := store.SaveSettings(e, s); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(e.StateDir(), "settings.json")); strings.Contains(string(data), "lookups_consent") {
		t.Errorf("no answer, yet a consent: %s", data)
	}
}
