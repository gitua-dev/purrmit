package actions

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/store"
)

// An undo writes through the folders above the project of its change the way the change did: links
// above a project are the user's own way to it (env.WithProject), links in it and below it are
// judged. Which folder is that project must not come from purrmit's state alone, since a history
// row or a copy that names a folder deeper than the real project (its .claude) would let a link in
// the project pass as one above it. So the project of an undo is read from the file the change
// wrote and the app's layout of a project (the folder that holds the app's own folder), and the
// history row and the copy must both name that very folder. Anything else is refused before a
// link is looked at.

// projectLayouts are the places below a project folder where purrmit changes a file of an app (slash
// form; a trailing "/" stands for any path below that folder).
var projectLayouts = map[string][]string{
	"claude-code": {".claude/settings.json", ".claude/settings.local.json", ".claude/skills/"},
	"codex":       {".codex/config.toml", ".agents/skills/"},
	"vscode":      {".vscode/mcp.json"},
}

// errBadAnchor: the project a history row and its copy name does not hold the file the change
// wrote where the app keeps it, or the two name different folders. The row cannot be undone.
var errBadAnchor = fmt.Errorf("%w: the project of the change does not match", ErrNoCopy)

// undoAnchor is the project folder an undo of row is anchored to, "" for a change outside any
// project (or of a file outside its project, such as a project's servers kept in the user's own
// file). errBadAnchor when the row, its copy and the app's layout disagree.
func undoAnchor(e *env.Env, row store.HistoryRow, u *undoFile) (string, error) {
	if !sameFolder(e, row.Project, u.Project) {
		return "", errBadAnchor
	}
	project := u.Project
	if project == "" {
		return "", nil
	}
	if !filepath.IsAbs(project) {
		return "", errBadAnchor
	}
	file := u.File
	if !filepath.IsAbs(file) {
		return "", errBadAnchor
	}
	rel, ok := below(e, file, project)
	if !ok {
		// The change wrote no file in the project: the project is no anchor of its paths.
		return "", nil
	}
	if !inLayout(u.App, rel) {
		return "", errBadAnchor
	}
	return filepath.Clean(project), nil
}

// inLayout reports a path below a project (slash form) that is one of the places of app's layout.
func inLayout(app, rel string) bool {
	for _, place := range projectLayouts[app] {
		if dir, ok := strings.CutSuffix(place, "/"); ok {
			if rest, ok := strings.CutPrefix(rel, dir+"/"); ok && rest != "" && filepath.IsLocal(filepath.FromSlash(rest)) {
				return true
			}
			continue
		}
		if rel == place {
			return true
		}
	}
	return false
}

// below is the path of file below folder dir in slash form (letter case folded where the system
// ignores it), and whether file lies strictly below dir.
func below(e *env.Env, file, dir string) (string, bool) {
	rel, err := filepath.Rel(foldCase(e, filepath.Clean(dir)), foldCase(e, filepath.Clean(file)))
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

// sameFolder reports two spellings of one folder (both empty alike).
func sameFolder(e *env.Env, a, b string) bool {
	if a == "" || b == "" {
		return a == b
	}
	return foldCase(e, filepath.Clean(a)) == foldCase(e, filepath.Clean(b))
}

// foldCase lowers a path on the systems whose file names ignore letter case by default.
func foldCase(e *env.Env, p string) string {
	if e.OS == "windows" || e.OS == "darwin" {
		return strings.ToLower(p)
	}
	return p
}
