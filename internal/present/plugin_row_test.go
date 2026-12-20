package present

import (
	"testing"

	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
)

// A plugin without parts leaves the raw description out of its row.
func TestPluginWithoutPartsHidesDescription(t *testing.T) {
	loc := i18n.Loc{Lang: i18n.UK}
	ext := &model.Extension{Kind: model.KindPlugin, Client: "codex", Description: "Browser / browser-use plugin Aliases: @browser"}
	if got := What(loc, nil, nil, ext); got != "частин не знайдено" {
		t.Errorf("codex: %q", got)
	}
	ext.Client = "opencode"
	if got := What(loc, nil, nil, ext); got != "скрипт, який застосунок запускає сам" {
		t.Errorf("opencode: %q", got)
	}
}
