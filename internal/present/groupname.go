package present

import "github.com/gitua-dev/purrmit/internal/i18n"

// GroupName is the name of a group of an app's page without its count ("Скіли"): the header of a
// collapsible group, whose count stands on the right.
func GroupName(loc i18n.Loc, g Group) string {
	msgs := [...]*i18n.Msg{i18n.KindGroupSkills, i18n.KindGroupHooks, i18n.KindGroupServers,
		i18n.KindGroupPlugins, i18n.KindGroupAllowRules, i18n.KindGroupSettings}
	if int(g) >= len(msgs) {
		return ""
	}
	return loc.T(msgs[g])
}
