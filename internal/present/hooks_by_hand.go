package present

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
)

// HowOffHook says how a hook that is on is turned off by hand, for the apps purrmit only shows and
// whose own way is known (clients: cursor_hooks.go, gemini_hooks.go); nil for every other record.
func HowOffHook(loc i18n.Loc, e *env.Env, app *clients.AppResult, ext *model.Extension) []string {
	if ext.Kind != model.KindHook || ext.Parent != "" || ext.State == model.StateDisabled {
		return nil
	}
	args := i18n.Args{"app": app.Spec.Name, "file": e.ShowPath(ext.File)}
	switch app.Spec.ID {
	case "cursor":
		return []string{loc.T(i18n.HowOffHookFile, args)}
	case "gemini-cli":
		if ext.Scope == model.ScopeManaged {
			// The lists of all files add up, and the computer's file is not the user's to change.
			if own, ok := e.Expand("{env:GEMINI_CLI_HOME}/.gemini/settings.json || {home}/.gemini/settings.json"); ok {
				args["file"] = e.ShowPath(own)
			}
		}
		// The app switches a handler off by its name, else by its command: a hook of several
		// handlers needs every one of them in the list.
		var names []string
		unnamed := 0
		for _, ev := range ext.Events {
			name := ev.Label
			if name == "" {
				unnamed++
				name = HookLine(e, ev.Command, ev.Args)
			}
			if name != "" && !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
		if unnamed == len(ext.Events) || len(names) == 0 {
			return []string{loc.T(i18n.HowOffHookNoName, args)}
		}
		args["name"] = strings.Join(names, ", ")
		if len(names) > 1 {
			return []string{loc.T(i18n.HowOffHookEverywhere, args)}
		}
		inFolder := loc.T(i18n.HowOffHookCommand, args)
		if ext.Scope == model.ScopeProject {
			// The hook is of this folder alone.
			return []string{inFolder}
		}
		return []string{inFolder, loc.T(i18n.HowOffHookEverywhere, args)}
	}
	return nil
}

// ClaudeHooksToo tells that the app runs hooks of Claude Code's settings as well; "" for every app
// but Cursor and when there are none.
func ClaudeHooksToo(loc i18n.Loc, e *env.Env, apps []clients.AppResult, app *clients.AppResult) string {
	if app.Spec.ID != "cursor" {
		return ""
	}
	homes := append([]string{strings.TrimRight(filepath.ToSlash(e.Home), "/")}, clients.WindowsSideHomes(e)...)
	n := clients.ClaudeHooksInCursor(apps, homes)
	if n == 0 {
		return ""
	}
	return loc.T(i18n.ListClaudeHooksToo, i18n.Args{"app": app.Spec.Name, "n": n})
}
