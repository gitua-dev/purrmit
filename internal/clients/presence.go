package clients

import (
	"errors"
	"io/fs"
	"path/filepath"

	"github.com/gitua-dev/purrmit/internal/env"
)

// Whether an app is on this computer. One rule
// for every app: the app is present when something of its own is there. That is a place of its
// own that holds something, or one of its programs on PATH (`programs` in its data file, found
// through env.OnPath without running it; OpenCode on PATH with only a
// project's opencode.json was not shown). A place of its own is a path of `detect` in its data
// file or one of its settings files or folders for the whole user or the whole computer. It
// counts when it is a file (an empty settings file too) or a folder with a file
// somewhere in it. An empty folder, or one with empty folders only, is not a trace: another
// program may have made it (seen on a real macOS machine: "OpenCode · 11 розширень" on a computer
// without OpenCode, from its config folder and the skill folders it shares with other apps). A
// folder an app only shares with others (~/.agents/skills, and ~/.claude/skills for every app but
// Claude Code) is never one of its own places, so it never counts (linkShared); nor is a folder
// another product writes into as well (~/.codeium, see data/devin-desktop.json).
//
// Not looked at, so not a trace: the app's bundle in /Applications. An app used but never
// configured has written its own folder anyway; one that has not shows nothing to list.

// programsOnPath are the app's own programs that are on PATH.
func programsOnPath(e *env.Env, spec Spec) []string {
	var out []string
	for _, p := range spec.Programs {
		if e.OnPath(p) {
			out = append(out, p)
		}
	}
	return out
}

// Limits of the look into a folder: deep enough for <app>/plugins/<plugin>/<file>, small enough
// to stay instant in a folder of thousands of files.
const (
	traceDepth   = 4
	traceEntries = 512
)

// noTrace are files that systems leave in any folder they show.
var noTrace = map[string]bool{".DS_Store": true, "Thumbs.db": true, "desktop.ini": true, ".localized": true}

// ownTrace reports whether a place of an app holds something.
func ownTrace(e *env.Env, path string) bool {
	info, err := e.Stat(path)
	switch {
	case err == nil:
	case errors.Is(err, fs.ErrNotExist) || errors.Is(err, env.ErrOutsideJail):
		return false
	default:
		// There but not readable: something is there.
		return true
	}
	if !info.IsDir() {
		return true
	}
	budget := traceEntries
	return holdsFile(e, path, traceDepth, &budget)
}

// holdsFile reports whether a folder has a file within depth levels. A folder too big to look
// through holds something.
func holdsFile(e *env.Env, dir string, depth int, budget *int) bool {
	entries, err := e.ReadDir(dir)
	if err != nil {
		return !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, env.ErrOutsideJail)
	}
	var folders []string
	for _, entry := range entries {
		if *budget--; *budget < 0 {
			return true
		}
		if noTrace[entry.Name()] {
			continue
		}
		if !entry.IsDir() {
			return true
		}
		folders = append(folders, filepath.Join(dir, entry.Name()))
	}
	if depth <= 1 {
		return false
	}
	for _, f := range folders {
		if holdsFile(e, f, depth-1, budget) {
			return true
		}
	}
	return false
}
