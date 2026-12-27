package present

import (
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
)

var uk, en = i18n.Loc{Lang: i18n.UK}, i18n.Loc{Lang: i18n.EN}

func label(levels ...model.Level) model.Access {
	var a model.Access
	for i, l := range levels {
		a[i].Level = l
		if l != model.LevelUnknown {
			a[i].Source = model.SourceConfig
		}
	}
	return a
}

const (
	w = model.LevelWide
	l = model.LevelLimited
	n = model.LevelNone
	u = model.LevelUnknown
)

// An unknown level must never be worded as "none" or "wide", whatever the raw value is.
func TestUnknownNeverReadsAsNoneOrWide(t *testing.T) {
	for raw := 0; raw < 256; raw++ {
		level := model.Level(raw)
		if level == model.LevelNone || level == model.LevelLimited || level == model.LevelWide {
			continue
		}
		for _, loc := range []i18n.Loc{uk, en} {
			if got := Level(loc, level); got != loc.T(i18n.LevelUnknown) {
				t.Fatalf("Level(%d) = %q", raw, got)
			}
		}
	}
}

func TestDetailAndWords(t *testing.T) {
	keys := model.Detail{Kind: model.DetailKeys, Values: []string{"GITHUB_TOKEN"}}
	if got := Detail(uk, keys); got != "1 ключ: GITHUB_TOKEN" {
		t.Errorf("one key: %q", got)
	}
	keys.Values = []string{"A_KEY", "B_TOKEN", "C_SECRET"}
	if got := Detail(uk, keys); got != "3 ключі: A_KEY, B_TOKEN, C_SECRET" {
		t.Errorf("three keys: %q", got)
	}
	if got := Detail(en, keys); got != "3 keys: A_KEY, B_TOKEN, C_SECRET" {
		t.Errorf("three keys en: %q", got)
	}
	if got := Detail(uk, model.Detail{Kind: model.DetailHost, Values: []string{"clipper.example"}}); got != "clipper.example" {
		t.Errorf("host: %q", got)
	}
	if got := Detail(uk, model.Detail{Kind: model.DetailText, Text: model.LocalText{UK: "уся домашня папка", EN: "the whole home folder"}}); got != "уся домашня папка" {
		t.Errorf("text: %q", got)
	}
	if Kind(uk, model.KindLocalServer) != "MCP-сервер" || Kind(uk, model.KindRemoteServer) != "MCP-сервер" || Kind(uk, model.KindDesktopExtension) != "розширення Claude Desktop" {
		t.Error("kind words")
	}
	if State(uk, model.StateEnabled) != "увімкнено" || State(uk, model.StateDisabledByPurrmit) != "вимкнено" {
		t.Error("state words")
	}
	if Source(uk, model.SourceNone) != "" || Source(uk, model.SourceAuthor) != "зі слів автора" {
		t.Error("source words")
	}
	if Extensions(uk, 14) != "14 розширень" || Apps(uk, 5) != "5 застосунків" {
		t.Error("counts")
	}
}

func TestTruncateAndPad(t *testing.T) {
	tests := []struct {
		in    string
		width int
		want  string
	}{
		{"filesystem", 20, "filesystem"},
		{"a-very-long-server-name", 10, "a-very-lo…"},
		{"нотатки-синхронізація", 8, "нотатки…"},
		{"日本語サーバー", 7, "日本語…"},
		{"x", 0, ""},
	}
	for _, tt := range tests {
		got := Truncate(tt.in, tt.width)
		if got != tt.want || Width(got) > tt.width {
			t.Errorf("Truncate(%q, %d) = %q (width %d), want %q", tt.in, tt.width, got, Width(got), tt.want)
		}
	}
	if got := Pad("кіт", 6); got != "кіт   " {
		t.Errorf("Pad = %q", got)
	}
	if got := Pad("日本", 5); Width(got) != 5 {
		t.Errorf("Pad wide = %q", got)
	}
}

func TestDate(t *testing.T) {
	kyiv := time.FixedZone("EET", 2*3600)
	now := time.Date(2026, 12, 4, 16, 5, 0, 0, kyiv)
	tests := []struct {
		t      time.Time
		uk, en string
	}{
		{time.Date(2026, 12, 4, 14, 5, 0, 0, kyiv), "сьогодні о 14:05", "today at 14:05"},
		{time.Date(2026, 12, 3, 14, 2, 0, 0, kyiv), "вчора о 14:02", "yesterday at 14:02"},
		{time.Date(2026, 12, 3, 22, 30, 0, 0, time.UTC), "сьогодні о 00:30", "today at 00:30"},
		{time.Date(2026, 10, 12, 9, 0, 0, 0, kyiv), "12 жовтня", "October 12"},
		{time.Date(2026, 8, 3, 9, 0, 0, 0, kyiv), "3 серпня", "August 3"},
		{time.Date(2025, 10, 12, 9, 0, 0, 0, kyiv), "12 жовтня 2025", "October 12, 2025"},
		{time.Date(2026, 12, 2, 23, 59, 0, 0, kyiv), "2 грудня", "December 2"},
	}
	for _, tt := range tests {
		if got := Date(uk, tt.t, now); got != tt.uk {
			t.Errorf("uk %v: %q, want %q", tt.t, got, tt.uk)
		}
		if got := Date(en, tt.t, now); got != tt.en {
			t.Errorf("en %v: %q, want %q", tt.t, got, tt.en)
		}
	}
}
