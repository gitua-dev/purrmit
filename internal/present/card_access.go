package present

import (
	"github.com/gitua-dev/purrmit/internal/hosts"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
)

func localHTTPHook(ext *model.Extension) bool {
	return ext.Kind == model.KindHook && ext.Handler == model.HandlerHTTP && hosts.Local(remoteAuthority(ext))
}

// CardLineName words an access line in the context of an extension.
func CardLineName(loc i18n.Loc, ext *model.Extension, line model.Line) string {
	if line == model.LineInternet && localHTTPHook(ext) {
		return loc.T(i18n.CardSends)
	}
	if line == model.LineInternet && ext.Kind == model.KindRemoteServer {
		return loc.T(i18n.CardRemoteSends)
	}
	return LineName(loc, line)
}

// CardLineLevel words the level of an access line in the context of an extension.
func CardLineLevel(loc i18n.Loc, ext *model.Extension, line model.Line) string {
	level := ext.Access[line].Level
	if line == model.LineFiles && level == model.LevelUnknown && localHTTPHook(ext) {
		return loc.T(i18n.CardFilesUnknown)
	}
	if line == model.LineInternet && ext.Access[line].Detail.Kind == model.DetailSomewhere {
		return loc.T(i18n.LevelGoes)
	}
	return Level(loc, level)
}
