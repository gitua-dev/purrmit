package present

import (
	"strconv"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
)

// Notes are the lines of the block «Варто знати» of a card: the notes of the judgement (facts
// with nothing to do about them), one per kind, and, while the online check is off, that a
// package was not checked against the databases of malicious packages.
func Notes(loc i18n.Loc, ext *model.Extension, app string, lookupsOff bool) []string {
	var out []string
	seen := map[string]bool{}
	for _, r := range ext.Judgement.Notes {
		if r.Finding == nil || seen[r.ID] {
			continue
		}
		seen[r.ID] = true
		text := Finding(loc, *r.Finding, app).Text
		switch r.ID {
		case checks.Unpinned:
			text += " " + loc.T(i18n.NoteUnpinnedInstall)
		case checks.SyncedRemote:
			if n, err := strconv.Atoi(r.Finding.Params[checks.ParamCount]); err == nil && n > 0 {
				text += " " + loc.N(i18n.NoteSyncedCount, n)
			}
		}
		out = append(out, text)
	}
	if lookupsOff && IsPackage(ext) {
		out = append(out, loc.T(i18n.NoteLookupsOff))
	}
	return out
}

// IsPackage reports a record that starts a package of npm or PyPI, which the online check asks
// about.
func IsPackage(ext *model.Extension) bool {
	if ext.Launch == nil {
		return false
	}
	_, ok := launch.PackageIdentity(ext.Launch)
	return ok
}

// Packages counts the packages of npm and PyPI the records start, each package once.
func Packages(apps [][]model.Extension) int {
	seen := map[string]bool{}
	for _, exts := range apps {
		for i := range exts {
			if exts[i].Launch == nil {
				continue
			}
			if id, ok := launch.PackageIdentity(exts[i].Launch); ok {
				seen[id.Source()] = true
			}
		}
	}
	return len(seen)
}

// LookupsOffLine is the line of Overview and of the plain list while the online check is off and
// n packages are installed; "" when there are none.
func LookupsOffLine(loc i18n.Loc, n int, where *i18n.Msg) string {
	if n == 0 {
		return ""
	}
	return loc.N(i18n.LookupsOffPackages, n, i18n.Args{"where": loc.T(where)})
}

// AppPackages counts the packages of the apps (Packages).
func AppPackages(apps []clients.AppResult) int {
	exts := make([][]model.Extension, len(apps))
	for i := range apps {
		exts[i] = apps[i].Extensions
	}
	return Packages(exts)
}
