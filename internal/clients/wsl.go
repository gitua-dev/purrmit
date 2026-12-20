package clients

import (
	"path/filepath"
	"strings"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/model"
)

// mergeWindowsSide adds what the app keeps on the Windows side of a WSL machine: the client runs
// once more against every Windows user folder with Windows path rules, and the results join the
// result of the Linux side. Outside WSL there are no views and nothing happens.
func mergeWindowsSide(e *env.Env, cl Client, res *AppResult) {
	for _, view := range e.WindowsViews() {
		side := DiscoverOne(view, cl)
		res.Present = res.Present || side.Present
		res.installed = res.installed || side.installed
		// The home of a view is not the home of the Linux side: "~/..." would collide with a Linux
		// file of the same name, so the identity carries the full path of the view's home. Parts
		// of a plugin name their plugin by its identity, so they follow it.
		home := filepath.ToSlash(view.Home)
		for _, ext := range side.Extensions {
			ext.ID = windowsSideID(ext.ID, home)
			if ext.Parent != "" {
				ext.Parent = windowsSideID(ext.Parent, home)
			}
			res.Extensions = append(res.Extensions, ext)
		}
		res.Problems = append(res.Problems, side.Problems...)
		for _, looked := range side.Looked {
			// Paths a Windows view cannot place (system folders named by drive letter) stay
			// relative on this side; they say nothing about the machine.
			if filepath.IsAbs(looked.Path) {
				res.Looked = append(res.Looked, looked)
			}
		}
	}
}

// windowsSideID spells a record's identity with the view's home in place of "~": the file part,
// and the project part of a record kept per project ("file#project"), the name as it is.
func windowsSideID(id, home string) string {
	parts := strings.SplitN(id, "|", 4)
	if len(parts) != 4 {
		return id
	}
	file, project, perProject := strings.Cut(parts[2], "#")
	file = untilde(file, home)
	if perProject {
		file += "#" + untilde(project, home)
	}
	parts[2] = file
	return strings.Join(parts, "|")
}

func untilde(p, home string) string {
	switch {
	case p == "~":
		return home
	case strings.HasPrefix(p, "~/"):
		return strings.TrimRight(home, "/") + p[1:]
	}
	return p
}

// WindowsSideHomes are the homes of the Windows side of a WSL machine as record identities spell
// them (forward slashes); nil outside WSL.
func WindowsSideHomes(e *env.Env) []string {
	var homes []string
	for _, view := range e.WindowsViews() {
		homes = append(homes, strings.TrimRight(filepath.ToSlash(view.Home), "/"))
	}
	return homes
}

// WindowsSideLegacyID is the identity a Windows-side record had before identities kept the
// project of a record kept per project: the full path of its file and its name. ok is false for a
// record of the Linux side (its identity does not name one of homes). The plugin parent of a part
// was kept in its view's spelling then, so it never led to the plugin: whoever rebuilds the old
// memory key of a part does it without its plugin.
func WindowsSideLegacyID(homes []string, ext *model.Extension) (string, bool) {
	parts := strings.SplitN(ext.ID, "|", 4)
	if len(parts) != 4 {
		return "", false
	}
	file, _, _ := strings.Cut(parts[2], "#")
	for _, home := range homes {
		if file == home || strings.HasPrefix(file, home+"/") {
			return model.MakeID(ext.Client, ext.Scope, filepath.ToSlash(ext.File), model.IDName(ext)), true
		}
	}
	return "", false
}
