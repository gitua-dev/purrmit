package present

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
)

// Wording of registry findings and package facts.
func TestRegistryFindingWords(t *testing.T) {
	uk, en := i18n.Loc{Lang: i18n.UK}, i18n.Loc{Lang: i18n.EN}
	cases := []struct {
		f      model.Finding
		uk, en string
	}{
		{model.Finding{ID: checks.FreshRelease, Params: map[string]string{checks.ParamHours: "5"}},
			"Цій версії 5 годин. Щойно випущені версії інколи виявляються підробленими.", "This version is 5 hours old."},
		{model.Finding{ID: checks.FreshRelease, Params: map[string]string{checks.ParamHours: "0"}},
			"Цій версії менше години.", "under an hour"},
		{model.Finding{ID: checks.FreshRelease, Params: map[string]string{checks.ParamHours: "50"}},
			"Цій версії 50 годин.", "50 hours old"},
		{model.Finding{ID: checks.KnownVulnerable, Params: map[string]string{checks.ParamIDs: "CVE-1, CVE-2", checks.ParamMore: "3"}},
			"відомі вразливості: CVE-1, CVE-2 і ще 3.", "CVE-1, CVE-2 and 3 more."},
		{model.Finding{ID: checks.Deprecated, Evidence: "use padStart"},
			"Автор більше не підтримує цей пакет. Автор пише: «use padStart»", "The author writes: \"use padStart\""},
		{model.Finding{ID: checks.Deprecated, Params: map[string]string{checks.ParamYanked: "1"}},
			"Автор відкликав цю версію.", "The author has yanked this version."},
		{model.Finding{ID: checks.KnownMalicious, Params: map[string]string{checks.ParamID: "MAL-2026-5479"}},
			"у відкритому списку шкідливих: MAL-2026-5479.", "MAL-2026-5479"},
	}
	for _, tc := range cases {
		gotUK := strings.Join(FindingLines(uk, tc.f, ""), " ")
		gotEN := strings.Join(FindingLines(en, tc.f, ""), " ")
		if !strings.Contains(gotUK, tc.uk) || !strings.Contains(gotEN, tc.en) {
			t.Errorf("%s %v:\n uk %q\n en %q", tc.f.ID, tc.f.Params, gotUK, gotEN)
		}
		if strings.Contains(gotUK, "{") || strings.Contains(gotEN, "{") {
			t.Errorf("%s: a placeholder left: %q / %q", tc.f.ID, gotUK, gotEN)
		}
	}
}

func TestDownloads(t *testing.T) {
	uk, en := i18n.Loc{Lang: i18n.UK}, i18n.Loc{Lang: i18n.EN}
	for _, tc := range []struct {
		n      int64
		uk, en string
	}{
		{1, "1 завантаження за тиждень", "1 download a week"},
		{25, "25 завантажень за тиждень", "25 downloads a week"},
		{12_340, "12 тис. завантажень за тиждень", "12k downloads a week"},
		{1_311_433, "1,3 млн завантажень за тиждень", "1.3M downloads a week"},
		{2_000_000, "2 млн завантажень за тиждень", "2M downloads a week"},
		{45_000_000, "45 млн завантажень за тиждень", "45M downloads a week"},
	} {
		if got := Downloads(uk, tc.n); got != tc.uk {
			t.Errorf("uk %d: %q", tc.n, got)
		}
		if got := Downloads(en, tc.n); got != tc.en {
			t.Errorf("en %d: %q", tc.n, got)
		}
	}
}
