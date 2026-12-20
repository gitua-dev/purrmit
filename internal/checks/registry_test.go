package checks

import (
	"strings"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/model"
)

func TestRegistryFindings(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	at := func(d time.Duration) *time.Time { v := now.Add(-d); return &v }
	empty, note := "", "use \x1b[31mString.prototype.padStart()\x1b[0m\ninstead"

	t.Run("nothing", func(t *testing.T) {
		if got := RegistryFindings(RegistryFacts{Published: at(73 * time.Hour), Now: now}); len(got) != 0 {
			t.Errorf("got %+v", got)
		}
	})
	t.Run("malicious is bad", func(t *testing.T) {
		got := RegistryFindings(RegistryFacts{Malicious: []string{"MAL-2026-5479", "MAL-2026-5479", ""}, Now: now})
		if len(got) != 1 || got[0].ID != KnownMalicious || got[0].Outcome != model.OutcomeBad || got[0].Params[ParamID] != "MAL-2026-5479" {
			t.Errorf("got %+v", got)
		}
	})
	t.Run("vulnerable names CVEs, at most five", func(t *testing.T) {
		var list []Advisory
		for i := range 7 {
			list = append(list, Advisory{ID: "GHSA-" + string(rune('a'+i)), Aliases: []string{"PYSEC-1", "CVE-2026-000" + string(rune('0'+i))}})
		}
		list = append(list, Advisory{ID: "GHSA-only"})
		got := RegistryFindings(RegistryFacts{Vulnerable: list, Now: now})
		if len(got) != 1 || got[0].ID != KnownVulnerable || got[0].Outcome != model.OutcomeWorthALook {
			t.Fatalf("got %+v", got)
		}
		if ids := got[0].Params[ParamIDs]; ids != "CVE-2026-0000, CVE-2026-0001, CVE-2026-0002, CVE-2026-0003, CVE-2026-0004" {
			t.Errorf("ids %q", ids)
		}
		if got[0].Params[ParamMore] != "3" {
			t.Errorf("more %q", got[0].Params[ParamMore])
		}
	})
	t.Run("deprecated quotes a clean note", func(t *testing.T) {
		got := RegistryFindings(RegistryFacts{Deprecated: &note, Now: now})
		if len(got) != 1 || got[0].ID != Deprecated || got[0].Evidence != "use String.prototype.padStart() instead" {
			t.Errorf("got %+v", got)
		}
		got = RegistryFindings(RegistryFacts{Deprecated: &empty, Now: now})
		if len(got) != 1 || got[0].Evidence != "" {
			t.Errorf("without a note: %+v", got)
		}
		long := strings.Repeat("я", 500)
		got = RegistryFindings(RegistryFacts{Deprecated: &long, Now: now})
		if n := len([]rune(got[0].Evidence)); n != maxNoteRunes+1 {
			t.Errorf("note of %d runes", n)
		}
	})
	t.Run("yanked", func(t *testing.T) {
		got := RegistryFindings(RegistryFacts{Yanked: true, YankedReason: "broken build", Deprecated: &note, Now: now})
		if len(got) != 1 || got[0].ID != Deprecated || got[0].Params[ParamYanked] != "1" || got[0].Evidence != "broken build" {
			t.Errorf("got %+v", got)
		}
	})
	t.Run("fresh release", func(t *testing.T) {
		prev := at(30 * 24 * time.Hour)
		for _, tc := range []struct {
			age   time.Duration
			fresh bool
			hours string
		}{
			{-time.Hour, true, "0"}, {0, true, "0"}, {5 * time.Hour, true, "5"}, {FreshReleaseWindow - time.Second, true, "71"},
			{FreshReleaseWindow, false, ""}, {400 * time.Hour, false, ""},
		} {
			got := RegistryFindings(RegistryFacts{Published: at(tc.age), Previous: "1.4.1", PreviousPublished: prev, Now: now})
			if (len(got) == 1) != tc.fresh {
				t.Errorf("%v: %+v", tc.age, got)
				continue
			}
			if !tc.fresh {
				continue
			}
			f := got[0]
			if f.ID != FreshRelease || f.Params[ParamHours] != tc.hours || f.Params[ParamPrevious] != "1.4.1" ||
				f.Params[ParamPreviousDate] != prev.Format(time.RFC3339) {
				t.Errorf("%v: %+v", tc.age, f)
			}
		}
		// No previous release: the finding stands, without one to offer.
		got := RegistryFindings(RegistryFacts{Published: at(time.Hour), Now: now})
		if len(got) != 1 || got[0].Params[ParamPrevious] != "" {
			t.Errorf("no previous: %+v", got)
		}
	})
}
