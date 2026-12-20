package actions

import (
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/store"
)

// The project of an undo is the folder that holds the app's own folder of the file the change
// wrote; the history row and the copy must both name it. Every other shape is refused.
func TestUndoAnchorFollowsTheAppsLayout(t *testing.T) {
	const p = "/home/u/work/app"
	tests := []struct {
		name, os, app, rowProject, copyProject, file, want string
		bad                                                bool
	}{
		{name: "claude local settings", app: "claude-code", rowProject: p, copyProject: p, file: p + "/.claude/settings.local.json", want: p},
		{name: "claude team settings", app: "claude-code", rowProject: p, copyProject: p, file: p + "/.claude/settings.json", want: p},
		{name: "claude skill folder", app: "claude-code", rowProject: p, copyProject: p, file: p + "/.claude/skills/notes", want: p},
		{name: "codex config", app: "codex", rowProject: p, copyProject: p, file: p + "/.codex/config.toml", want: p},
		{name: "codex skill folder", app: "codex", rowProject: p, copyProject: p, file: p + "/.agents/skills/notes", want: p},
		{name: "vscode servers", app: "vscode", rowProject: p, copyProject: p, file: p + "/.vscode/mcp.json", want: p},
		{name: "no project", app: "claude-code", file: "/home/u/.claude.json"},
		{name: "a project's servers kept in the user's file", app: "claude-code", rowProject: p, copyProject: p, file: "/home/u/.claude.json"},
		{name: "windows spelling", os: "windows", app: "claude-code", rowProject: "/Users/U/Work/App", copyProject: "/users/u/work/app/", file: "/Users/U/Work/App/.Claude/Settings.local.json", want: "/users/u/work/app"},
		{name: "case matters on linux", app: "claude-code", rowProject: "/Users/U/Work/App", copyProject: "/users/u/work/app", file: "/users/u/work/app/.claude/settings.json", bad: true},
		{name: "row moved into the app folder", app: "claude-code", rowProject: p + "/.claude", copyProject: p, file: p + "/.claude/settings.local.json", bad: true},
		{name: "row and copy moved into the app folder", app: "claude-code", rowProject: p + "/.claude", copyProject: p + "/.claude", file: p + "/.claude/settings.local.json", bad: true},
		{name: "row moved above the project", app: "claude-code", rowProject: "/home/u/work", copyProject: p, file: p + "/.claude/settings.local.json", bad: true},
		{name: "row and copy moved above the project", app: "claude-code", rowProject: "/home/u/work", copyProject: "/home/u/work", file: p + "/.claude/settings.local.json", bad: true},
		{name: "row without the project", app: "claude-code", copyProject: p, file: p + "/.claude/settings.local.json", bad: true},
		{name: "another app's place", app: "vscode", rowProject: p, copyProject: p, file: p + "/.claude/settings.json", bad: true},
		{name: "the skills folder itself", app: "claude-code", rowProject: p, copyProject: p, file: p + "/.claude/skills", bad: true},
		{name: "an app that writes no project file", app: "claude-desktop", rowProject: p, copyProject: p, file: p + "/claude_desktop_config.json", bad: true},
		{name: "relative project", app: "claude-code", rowProject: "work/app", copyProject: "work/app", file: "work/app/.claude/settings.json", bad: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			goos := tt.os
			if goos == "" {
				goos = "linux"
			}
			e := envtest.Home(t, "", envtest.OS(goos))
			if runtime.GOOS == "windows" {
				// On a real Windows host a path is absolute only with its volume.
				for _, s := range []*string{&tt.rowProject, &tt.copyProject, &tt.file} {
					if strings.HasPrefix(*s, "/") {
						*s = "C:" + *s
					}
				}
				if tt.want != "" {
					tt.want = filepath.Clean("C:" + tt.want)
				}
			}
			got, err := undoAnchor(e, store.HistoryRow{Project: tt.rowProject}, &undoFile{App: tt.app, Project: tt.copyProject, File: tt.file})
			if tt.bad {
				if !errors.Is(err, errBadAnchor) || !errors.Is(err, ErrNoCopy) {
					t.Fatalf("got %q, %v; want errBadAnchor", got, err)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("got %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}
