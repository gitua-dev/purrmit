package present

import (
	"slices"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/i18n"
)

func TestCheckedAt(t *testing.T) {
	now := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	uk, en := i18n.Loc{Lang: i18n.UK}, i18n.Loc{Lang: i18n.EN}
	for _, tc := range []struct {
		at     time.Time
		uk, en string
	}{
		{time.Date(2026, 12, 5, 8, 7, 0, 0, time.UTC), "перевірено о 08:07", "checked at 08:07"},
		{time.Date(2026, 12, 4, 14, 32, 0, 0, time.UTC), "перевірено вчора, 14:32", "checked yesterday, 14:32"},
		{time.Date(2026, 12, 1, 14, 32, 0, 0, time.UTC), "перевірено 1 грудня, 14:32", "checked December 1, 14:32"},
		{time.Date(2025, 12, 1, 14, 32, 0, 0, time.UTC), "перевірено 1 грудня 2025, 14:32", "checked December 1, 2025, 14:32"},
	} {
		if got := CheckedAt(uk, tc.at, now); got != tc.uk {
			t.Errorf("uk %v: %q, want %q", tc.at, got, tc.uk)
		}
		if got := CheckedAt(en, tc.at, now); got != tc.en {
			t.Errorf("en %v: %q, want %q", tc.at, got, tc.en)
		}
	}
}

// The sidebar's form: today one line, another day the day and the time on two.
func TestCheckedAtLines(t *testing.T) {
	now := time.Date(2026, 12, 5, 0, 30, 0, 0, time.UTC)
	uk, en := i18n.Loc{Lang: i18n.UK}, i18n.Loc{Lang: i18n.EN}
	for _, tc := range []struct {
		at     time.Time
		uk, en []string
	}{
		{time.Date(2026, 12, 5, 0, 10, 0, 0, time.UTC), []string{"перевірено о 00:10"}, []string{"checked at 00:10"}},
		{time.Date(2026, 12, 4, 23, 50, 0, 0, time.UTC), []string{"перевірено вчора", "о 23:50"}, []string{"checked yesterday", "at 23:50"}},
		{time.Date(2026, 12, 2, 14, 32, 0, 0, time.UTC), []string{"перевірено 2 грудня", "о 14:32"}, []string{"checked December 2", "at 14:32"}},
	} {
		if got := CheckedAtLines(uk, tc.at, now); !slices.Equal(got, tc.uk) {
			t.Errorf("uk %v: %q, want %q", tc.at, got, tc.uk)
		}
		if got := CheckedAtLines(en, tc.at, now); !slices.Equal(got, tc.en) {
			t.Errorf("en %v: %q, want %q", tc.at, got, tc.en)
		}
	}
}

func TestGroupName(t *testing.T) {
	uk := i18n.Loc{Lang: i18n.UK}
	want := []string{"Скіли", "Хуки", "MCP-сервери", "Плагіни", "Дозволи", "Налаштування застосунку"}
	for i, g := range Groups {
		if got := GroupName(uk, g); got != want[i] {
			t.Errorf("%d: %q, want %q", g, got, want[i])
		}
	}
	if GroupName(uk, Group(99)) != "" {
		t.Error("an unknown group has no name")
	}
}
