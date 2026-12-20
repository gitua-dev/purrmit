package present

import (
	"strings"

	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
)

// authorSecretsLine words a checked package's secrets label.
func authorSecretsLine(loc i18n.Loc, line model.AccessLine) string {
	return LineName(loc, model.LineSecrets) + "  " + strings.Join([]string{
		Level(loc, line.Level), Detail(loc, line.Detail), Source(loc, line.Source),
	}, " · ")
}
