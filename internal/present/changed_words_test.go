package present

import (
	"slices"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
)

// What stands under the title of a changed thing adds to it and never says it again, and an update
// that is a question says why it is one.
func TestUnderTheTitleOfAChange(t *testing.T) {
	const unread = "Частину нових файлів не вдалося прочитати, тому рішення за тобою."
	for _, c := range []struct {
		name   string
		reason model.Reason
		short  string
		under  []string
	}{
		{"a command and keys", model.Reason{Changed: []string{"command", "keys"}}, "інша команда запуску, інші ключі", nil},
		{"a command and named files", model.Reason{Changed: []string{"command", "files"}, Files: &model.FileChange{Changed: []string{"a.md"}}},
			"інша команда запуску, інші файли", []string{"У файлах: змінено a.md."}},
		{"a version not read to the end", model.Reason{Changed: []string{"version"}, Unread: true}, "нова версія", []string{unread}},
		{"files not read to the end", model.Reason{Changed: []string{"files"}, Files: &model.FileChange{Added: []string{"b.wasm"}}, Unread: true},
			"змінився файл b.wasm", []string{unread}},
	} {
		c.reason.ID = model.ReasonChanged
		got := Reason(i18n.Loc{Lang: i18n.UK}, c.reason, "Codex", time.Time{})
		if got.Short != c.short || !slices.Equal(got.Under(), c.under) {
			t.Errorf("%s: %q, under it %q; want %q, %q", c.name, got.Short, got.Under(), c.short, c.under)
		}
		if len(got.Lines) != len(c.under)+1 {
			t.Errorf("%s: the card says %q", c.name, got.Lines)
		}
	}
	for f := range i18n.ChangedFields {
		if i18n.ShortChangedFields[f] == nil {
			t.Errorf("no short words for %q", f)
		}
	}
}
