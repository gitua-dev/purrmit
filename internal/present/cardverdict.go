package present

import (
	"slices"
	"strings"
	"time"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/knowledge"
	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
)

// Card text here supplements the verdict and reasons formatted in verdict.go.

// CardVerdict is the head of the verdict block of a card ("Варто глянути").
func CardVerdict(loc i18n.Loc, v model.Verdict) string {
	switch v {
	case model.VerdictBad:
		return loc.T(i18n.CardVerdictBad)
	case model.VerdictLook:
		return loc.T(i18n.CardVerdictLook)
	}
	return loc.T(i18n.CardVerdictOK)
}

// FineWhy says nothing bad was found and never says "safe". For a server in the built-in
// reference, it says under which name it is listed, whether its version is pinned and whether it
// is still maintained.
// For a thing with a text the agent follows it promises only what was looked for, as a check does.
func FineWhy(loc i18n.Loc, app *clients.AppResult, ext *model.Extension) string {
	if hasInstructions(app, ext) {
		return loc.T(i18n.CheckVerdictNoCommands)
	}
	s := loc.T(i18n.CardNothingBad)
	entry := knowledge.Lookup(ext)
	if entry == nil {
		return s
	}
	msg := i18n.CardKnownServer
	if ext.Launch != nil && launch.Parse(ext.Launch).Pinned {
		msg = i18n.CardKnownServerPinned
	}
	s += " " + loc.T(msg, i18n.Args{"name": entry.Name})
	if entry.Archived {
		s += " " + loc.T(i18n.CardArchived)
	}
	return s
}

// hasInstructions reports a skill, or a plugin with a skill in it.
func hasInstructions(app *clients.AppResult, ext *model.Extension) bool {
	if ext.Kind == model.KindSkill {
		return true
	}
	return ext.Kind == model.KindPlugin && slices.ContainsFunc(app.Extensions, func(part model.Extension) bool {
		return part.Parent == ext.ID && part.Kind == model.KindSkill
	})
}

// Confirmed says when the user confirmed a thing ("Підтверджено 4 грудня.").
func Confirmed(loc i18n.Loc, at, now time.Time) string {
	return loc.T(i18n.CardConfirmed, i18n.Args{"date": Day(loc, at, now)})
}

// CheckedLine gives the date of the check that preceded installation.
func CheckedLine(loc i18n.Loc, at, now time.Time) string {
	return loc.T(i18n.CheckedBefore, i18n.Args{"date": Day(loc, at, now)})
}

// KeptLine says that the user kept something bad, and when.
func KeptLine(loc i18n.Loc, at, now time.Time) string {
	return loc.T(i18n.CardKept, i18n.Args{"date": Day(loc, at, now)})
}

// cardEventsShown is how many events the card names before "та ще N".
const cardEventsShown = 6

// HookEventsLine is the sentence of a hook card on its events: all of them when all is set, else
// the first six and "та ще N". many is true when there are more than six, so that showing all of
// them is a choice.
func HookEventsLine(loc i18n.Loc, events []model.HookEvent, all bool) (text string, many bool) {
	words := EventWords(loc, events)
	if len(words) == 0 {
		return "", false
	}
	many = len(words) > cardEventsShown
	shown := strings.Join(words, ", ")
	if !all && many {
		shown = loc.T(i18n.RowEventsMore, i18n.Args{"events": strings.Join(words[:cardEventsShown], ", "), "n": len(words) - cardEventsShown})
	}
	return loc.N(i18n.CardHookEvents, len(words), i18n.Args{"events": shown}), many
}

// SettingText holds the card text for an app switch.
type SettingText struct {
	// Means are the sentences of "Що це означає".
	Means []string
	// HowOff says where to turn it off; HowOffNote, drawn dim, why purrmit does not.
	HowOff, HowOffNote string
}

// Setting words a switch of an app that purrmit knows; ok is false for one it does not.
func Setting(loc i18n.Loc, ext *model.Extension, app string) (t SettingText, ok bool) {
	if !knownSetting(ext) {
		return SettingText{}, false
	}
	return SettingText{
		Means:      []string{loc.T(i18n.NoConfirmMeans), loc.T(i18n.NoConfirmRisk)},
		HowOff:     loc.T(i18n.HowOffInApp, i18n.Args{"app": app}),
		HowOffNote: loc.T(i18n.HowOffReadOnly),
	}, true
}

// knownSetting reports a switch of an app that purrmit has words for.
func knownSetting(ext *model.Extension) bool {
	return ext.Kind == model.KindSetting && ext.Name == model.SettingBypassMode
}

// SettingFact tells what a switch of an app allows, as a fact with no verdict: the text of its row
// and of its card. "" for a record that is no switch purrmit knows.
func SettingFact(loc i18n.Loc, ext *model.Extension, app string) string {
	if !knownSetting(ext) {
		return ""
	}
	return loc.T(i18n.SettingBypassFact, i18n.Args{"app": app})
}

// SettingScope is the line under the reason of an app switch: it applies to the whole app.
func SettingScope(loc i18n.Loc) string { return loc.T(i18n.SettingScope) }
