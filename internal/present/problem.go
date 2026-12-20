package present

import (
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/i18n"
)

// ProblemLine describes an unreadable settings or plugin file, or a folder of skills or hooks
// file read only up to its limit. For a plugin file it names the plugin.
func ProblemLine(loc i18n.Loc, app string, p clients.Problem) string {
	args := i18n.Args{"app": app, "line": p.Line, "plugin": p.Plugin}
	switch {
	case p.SkillsCut > 0:
		return loc.N(i18n.SkillsCut, p.SkillsCut, args)
	case p.HooksCut > 0:
		return loc.N(i18n.HooksCut, p.HooksCut, args)
	case p.Plugin != "" && p.Line > 0:
		return loc.T(i18n.PluginConfigBroken, args)
	case p.Plugin != "":
		return loc.T(i18n.PluginConfigUnreadable, args)
	case p.Line > 0:
		return loc.T(i18n.ConfigBroken, args)
	}
	return loc.T(i18n.ConfigUnreadable, args)
}

// ProblemShort is the short reason of a problem in a list of things to look at.
func ProblemShort(loc i18n.Loc, p clients.Problem) string {
	if p.SkillsCut > 0 {
		return loc.T(i18n.ShortSkillsCut)
	}
	if p.HooksCut > 0 {
		return loc.T(i18n.ShortHooksCut)
	}
	if p.Plugin != "" {
		return loc.T(i18n.ShortPluginBroken, i18n.Args{"plugin": p.Plugin})
	}
	return loc.T(i18n.ShortConfigBroken)
}

// AppNoProgram is the line under an app found by its settings only: an app that is above all a
// terminal program (clients.Spec.SayNoProgram) with none of its programs on PATH. Empty
// otherwise.
func AppNoProgram(loc i18n.Loc, app *clients.AppResult) string {
	if !app.Present || !app.Spec.SayNoProgram || len(app.OnPath) > 0 || len(app.Spec.Programs) == 0 {
		return ""
	}
	return loc.T(i18n.AppNoProgram, i18n.Args{"program": app.Spec.Programs[0]})
}
