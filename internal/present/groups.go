package present

import (
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
)

// Group is a group of rows on the screen of one app: what is fine there is shown by
// kind, each group with its count and one sentence on what the kind is.
type Group uint8

// The groups, in the order of the screen.
const (
	GroupSkills Group = iota
	GroupHooks
	GroupServers
	GroupPlugins
	GroupAllowRules
	GroupSettings
)

// Groups lists every group in the order of the screen.
var Groups = []Group{GroupSkills, GroupHooks, GroupServers, GroupPlugins, GroupAllowRules, GroupSettings}

// GroupOf is the group a kind is shown in. Desktop extensions are programs that give the agent
// tools, so they stand with the servers.
func GroupOf(k model.Kind) Group {
	switch k {
	case model.KindSkill:
		return GroupSkills
	case model.KindHook:
		return GroupHooks
	case model.KindPlugin:
		return GroupPlugins
	case model.KindAllowRule:
		return GroupAllowRules
	case model.KindSetting:
		return GroupSettings
	}
	return GroupServers
}

// Always reports whether the group is shown when it is empty ("Тут немає жодного."): the three
// kinds every user meets. The others appear only when there is something in them.
func (g Group) Always() bool { return g <= GroupServers }

// GroupTitle is the head of a group with its count ("Скіли · 12").
func GroupTitle(loc i18n.Loc, g Group, n int) string {
	msgs := [...]*i18n.Msg{i18n.GroupSkills, i18n.GroupHooks, i18n.GroupServers, i18n.GroupPlugins, i18n.GroupAllowRules, i18n.GroupSettings}
	if int(g) >= len(msgs) {
		return ""
	}
	return loc.T(msgs[g], i18n.Args{"n": n})
}

// GroupSentence says in one phrase what the kind of a group is; app is the app's display name.
func GroupSentence(loc i18n.Loc, g Group, app string) string {
	msgs := [...]*i18n.Msg{i18n.GroupSkillsSentence, i18n.GroupHooksSentence, i18n.GroupServersSentence,
		i18n.GroupPluginsSentence, i18n.GroupAllowRulesSentence, i18n.GroupSettingsSentence}
	if int(g) >= len(msgs) {
		return ""
	}
	return loc.T(msgs[g], i18n.Args{"app": app})
}
