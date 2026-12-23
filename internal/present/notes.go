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
// with nothing to do about them), one per kind, and that a package was not checked against the
// databases of malicious packages, with the reason.
func Notes(loc i18n.Loc, ext *model.Extension, app string, online Online) []string {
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
	if note := notAsked(ext, online); note != nil {
		out = append(out, loc.T(note))
	}
	return out
}

// Online is the state of the online check of packages.
type Online uint8

const (
	// OnlineNone: this run cannot look packages up at all (the demo); nothing is said of them.
	OnlineNone Online = iota
	// OnlineOff: the user has not said yes.
	OnlineOff
	OnlineOn
)

// notAsked is why the databases are not asked about the package a record starts; nil when they
// are, or when it starts none. A launch that names no public release comes first: turning the
// online check on would not help it.
func notAsked(ext *model.Extension, online Online) *i18n.Msg {
	if online == OnlineNone {
		return nil
	}
	for _, l := range launch.Packages(ext) {
		if msg := packageNotAsked(&l, online); msg != nil {
			return msg
		}
	}
	return nil
}

// packageNotAsked is notAsked of one launch of a package.
func packageNotAsked(l *model.Launch, online Online) *i18n.Msg {
	info := launch.Parse(l)
	id, _ := info.PackageIdentity()
	switch {
	case id.Release != launch.ReleaseUnresolved:
		if online == OnlineOff {
			return i18n.NoteLookupsOff
		}
		return nil
	case info.OtherSource:
		return i18n.NoteOtherRegistry
	case info.Unread:
		return i18n.NoteLaunchNotRead
	case info.Pinned:
		// An exact version of a name the public registry cannot hold.
		return i18n.NoteOtherRegistry
	}
	return i18n.NoteNoExactVersion
}

// packages counts the packages of npm and PyPI the records of the apps start, each once: the
// ones the online check can ask about, by release, and the ones it cannot.
func packages(apps []clients.AppResult) (askable, unresolved int) {
	seen := map[string]bool{}
	for a := range apps {
		for i := range apps[a].Extensions {
			for _, l := range launch.Packages(&apps[a].Extensions[i]) {
				id, _ := launch.PackageIdentity(&l)
				known := id.Release != launch.ReleaseUnresolved
				key := id.Source()
				if !known {
					key = "?" + launch.PackageSource(id.Registry, id.Name, "")
				}
				switch {
				case seen[key]:
				case known:
					askable++
				default:
					unresolved++
				}
				seen[key] = true
			}
		}
	}
	return askable, unresolved
}

// NotAskedLines are the lines of Overview and of the plain list on the packages not checked
// against the databases of malicious packages: the ones turning the online check on would cover
// (where says how), then the ones it never covers.
func NotAskedLines(loc i18n.Loc, apps []clients.AppResult, online Online, where *i18n.Msg) []string {
	if online == OnlineNone {
		return nil
	}
	askable, unresolved := packages(apps)
	var out []string
	if online == OnlineOff && askable > 0 {
		out = append(out, loc.N(i18n.LookupsOffPackages, askable, i18n.Args{"where": loc.T(where)}))
	}
	if unresolved > 0 {
		out = append(out, loc.N(i18n.LookupsUnresolved, unresolved))
	}
	return out
}
