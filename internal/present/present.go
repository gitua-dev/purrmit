// Package present formats displayed values in one place, used by
// the screens and by plain output alike, so a name, a level or a count reads the same everywhere.
//
// Nothing here parses files or decides anything; it only turns model values into text.
package present

import (
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
)

// Sep joins the parts of a summary ("Файли широко · Секрети обмежено").
const Sep = " · "

// Kind words the kind of an extension. Local and remote servers share one word.
func Kind(loc i18n.Loc, k model.Kind) string {
	switch k {
	case model.KindLocalServer, model.KindRemoteServer:
		return loc.T(i18n.KindServer)
	case model.KindSkill:
		return loc.T(i18n.KindSkill)
	case model.KindPlugin:
		return loc.T(i18n.KindPlugin)
	case model.KindHook:
		return loc.T(i18n.KindHook)
	case model.KindAllowRule:
		return loc.T(i18n.KindAllowRule)
	case model.KindSetting:
		return loc.T(i18n.KindSetting)
	case model.KindDesktopExtension:
		return loc.T(i18n.KindDesktopExtension)
	}
	return ""
}

// LineName words an access line.
func LineName(loc i18n.Loc, l model.Line) string {
	switch l {
	case model.LineFiles:
		return loc.T(i18n.LineFiles)
	case model.LineCommands:
		return loc.T(i18n.LineCommands)
	case model.LineInternet:
		return loc.T(i18n.LineInternet)
	case model.LineAccounts:
		return loc.T(i18n.LineAccounts)
	case model.LineSecrets:
		return loc.T(i18n.LineSecrets)
	}
	return ""
}

// Level words an access level. Anything that is not one of the three known levels reads as
// "unknown": there is no path from an unset value to "none" or "wide".
func Level(loc i18n.Loc, l model.Level) string {
	switch l {
	case model.LevelWide:
		return loc.T(i18n.LevelWide)
	case model.LevelLimited:
		return loc.T(i18n.LevelLimited)
	case model.LevelNone:
		return loc.T(i18n.LevelNone)
	}
	return loc.T(i18n.LevelUnknown)
}

// Source words where a line's level comes from; "" when there is no source.
func Source(loc i18n.Loc, s model.Source) string {
	switch s {
	case model.SourceConfig:
		return loc.T(i18n.SourceConfig)
	case model.SourceReference:
		return loc.T(i18n.SourceReference)
	case model.SourceAuthor:
		return loc.T(i18n.SourceAuthor)
	case model.SourceFiles:
		return loc.T(i18n.SourceFiles)
	}
	return ""
}

// State words whether an extension is on.
func State(loc i18n.Loc, s model.State) string {
	switch s {
	case model.StateEnabled:
		return loc.T(i18n.StateEnabled)
	case model.StateDisabled, model.StateDisabledByPurrmit:
		return loc.T(i18n.StateDisabled)
	case model.StateNotApproved:
		// Not off: the app has it and asks the user before the first start (a server of a
		// project file in Claude Code, a hook not yet reviewed in Codex).
		return loc.T(i18n.StateNotApproved)
	}
	return ""
}

// Outcome words the outcome of a check; "" when nothing was checked.
func Outcome(loc i18n.Loc, o model.Outcome) string {
	switch o {
	case model.OutcomeBad:
		return loc.T(i18n.OutcomeBad)
	case model.OutcomeWorthALook:
		return loc.T(i18n.OutcomeLook)
	case model.OutcomeNothingFound:
		return loc.T(i18n.OutcomeNothing)
	}
	return ""
}

// detailListMax is how many names a detail shows before it says "ще N".
const detailListMax = 3

// list joins names, at most detailListMax of them, then "ще N".
func list(loc i18n.Loc, values []string) string {
	if len(values) <= detailListMax {
		return strings.Join(values, ", ")
	}
	return strings.Join(values[:detailListMax], ", ") + ", " + loc.T(i18n.SummaryMore, i18n.Args{"n": len(values) - detailListMax})
}

// Detail words the short explanation next to a level ("1 ключ: GITHUB_TOKEN"). Its values come
// from the user's files (folders and hosts of launch arguments, names of keys and scripts): each
// is cleaned and masked here, so no writer or frame gets one raw.
func Detail(loc i18n.Loc, d model.Detail) string {
	if len(d.Values) > 0 {
		values := make([]string, len(d.Values))
		for i, v := range d.Values {
			values[i] = checks.MaskValue(v)
		}
		d.Values = values
	}
	switch d.Kind {
	case model.DetailKeys:
		return loc.N(i18n.CountKeys, len(d.Values), i18n.Args{"names": list(loc, d.Values)})
	case model.DetailHost:
		if len(d.Values) > 0 {
			return d.Values[0]
		}
	case model.DetailText:
		if loc.Lang == i18n.UK {
			return d.Text.UK
		}
		return d.Text.EN
	case model.DetailHome:
		return loc.T(i18n.DetailHome)
	case model.DetailRoot, model.DetailFolders, model.DetailHosts:
		return list(loc, d.Values)
	case model.DetailAccounts:
		if len(d.Values) == 1 {
			return loc.T(i18n.DetailAccount, i18n.Args{"service": d.Values[0]})
		}
		return loc.T(i18n.DetailAccounts, i18n.Args{"services": list(loc, d.Values)})
	case model.DetailScripts:
		return loc.N(i18n.DetailScripts, len(d.Values), i18n.Args{"names": list(loc, d.Values)})
	case model.DetailShell:
		return loc.T(i18n.DetailShell)
	case model.DetailInProcess:
		return loc.T(i18n.DetailInProcess)
	case model.DetailAgentData:
		return loc.T(i18n.DetailAgentData)
	case model.DetailSomewhere:
		return loc.T(i18n.DetailSomewhere)
	}
	return ""
}

// Extensions words a count of extensions ("14 розширень").
func Extensions(loc i18n.Loc, n int) string { return loc.N(i18n.CountExtensions, n) }

// Apps words a count of apps ("5 застосунків").
func Apps(loc i18n.Loc, n int) string { return loc.N(i18n.CountApps, n) }

// Width is the number of terminal cells a text takes.
func Width(s string) int { return ansi.StringWidth(s) }

// Truncate cuts a text to at most width cells, ending it with "…" when something was cut.
// Lists cut long names; cards show them in full.
func Truncate(s string, width int) string {
	if width <= 0 {
		return ""
	}
	return ansi.Truncate(s, width, "…")
}

// Pad fills a text with spaces up to width cells (after cutting it if it is longer).
func Pad(s string, width int) string {
	s = Truncate(s, width)
	if w := Width(s); w < width {
		s += strings.Repeat(" ", width-w)
	}
	return s
}

// Date formats a moment relative to now: "сьогодні 14:05", "вчора о 14:02",
// "12 жовтня", and "12 жовтня 2025" when the year is not the current one. Both times are taken
// in the time zone of now.
func Date(loc i18n.Loc, t, now time.Time) string {
	t = t.In(now.Location())
	clock := t.Format("15:04")
	y, m, d := t.Date()
	ny, nm, nd := now.Date()
	today := time.Date(ny, nm, nd, 0, 0, 0, 0, now.Location())
	day := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	switch {
	case day.Equal(today):
		return loc.T(i18n.DateToday, i18n.Args{"time": clock})
	case day.Equal(today.AddDate(0, 0, -1)):
		return loc.T(i18n.DateYesterday, i18n.Args{"time": clock})
	}
	args := i18n.Args{"day": d, "month": loc.T(i18n.Months[m-1]), "year": y}
	if y == ny {
		return loc.T(i18n.DateDay, args)
	}
	return loc.T(i18n.DateDayYear, args)
}
