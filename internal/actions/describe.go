package actions

import (
	"errors"
	"io/fs"
	pathpkg "path"
	"strings"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/model"
)

// The interface uses these details to describe a prepared change before asking for confirmation
// and to explain unavailable actions on the card.

// How is the way of the change (store.HowSwitch, HowTakeOut, HowMove, HowRule, HowArgs); "" for
// an undo.
func (c *Change) How() string {
	if c.add != nil {
		return c.add.How
	}
	return ""
}

// File is the file the change writes, or the folder it moves.
func (c *Change) File() string {
	switch {
	case c.plan != nil:
		return c.plan.Path
	case c.move != nil:
		return c.move.from
	}
	return ""
}

// Team reports a change of what lies in a project's folder and is not the user's own: the team
// sees it if the folder is in git. A project's settings.local.json is the user's own
// (Claude Code keeps it out of git).
func (c *Change) Team() bool {
	if c.add == nil || c.add.Project == "" {
		return false
	}
	file := c.File()
	return inside(file, c.add.Project) && !strings.EqualFold(base(file), "settings.local.json")
}

// Wider reports a narrowing to a folder that is not inside any folder the server has now: the
// interface warns and asks for a second Enter.
func (c *Change) Wider() bool { return c.wider }

// inside reports that p is dir or lies inside it, on the path rules of any system (a file of
// another system may be read from WSL, and tests use other systems' rules).
func inside(p, dir string) bool {
	return dir != "" && pathWithin(slash(p), slash(dir))
}

func pathWithin(p, dir string) bool {
	dir = strings.TrimSuffix(dir, "/")
	if dir == "" {
		return strings.HasPrefix(p, "/")
	}
	return p == dir || strings.HasPrefix(p, dir+"/")
}

func slash(p string) string { return strings.ReplaceAll(p, `\`, "/") }

func base(p string) string { return pathpkg.Base(slash(p)) }

// folderLocation is the agreed identity of a folder when the plan was prepared.
type folderLocation struct {
	path          string
	known, exists bool
}

func expandFolder(e *env.Env, folder string) string {
	folder = strings.TrimSpace(folder)
	if folder == "~" || strings.HasPrefix(folder, "~/") || (e.OS == "windows" && strings.HasPrefix(folder, `~\`)) {
		rest := folder[1:]
		if e.OS == "windows" && strings.Contains(e.Home, `\`) {
			// Use the home's separator throughout a path expanded from "~/", such as "~/Notes".
			rest = strings.ReplaceAll(rest, "/", `\`)
		}
		return e.Home + rest
	}
	return folder
}

func cleanFolder(goos, folder string) string {
	if goos != "windows" {
		return pathpkg.Clean(folder)
	}
	folder = slash(folder)
	clean := pathpkg.Clean(folder)
	if strings.HasPrefix(folder, "//") {
		return "/" + clean // retain the UNC prefix
	}
	if len(clean) == 2 && clean[1] == ':' && strings.HasPrefix(folder[2:], "/") {
		return clean + "/"
	}
	return clean
}

func locateFolder(e *env.Env, folder string) folderLocation {
	folder = expandFolder(e, folder)
	if !absoluteFolder(e.OS, folder) {
		return folderLocation{}
	}
	resolved, err := e.ResolveFolder(folder)
	known, exists := err == nil || errors.Is(err, fs.ErrNotExist), err == nil
	if exists {
		folder = resolved
	}
	folder = cleanFolder(e.OS, folder)
	if e.OS == "windows" || e.OS == "darwin" {
		folder = strings.ToLower(folder)
	}
	return folderLocation{path: folder, known: known, exists: exists}
}

// Limit is why a card lacks an action purrmit has for records of other kinds or places.
type Limit uint8

// The limits a card says.
const (
	// LimitTeamServer: a Claude Code server of .mcp.json is turned off for this user alone and
	// never removed.
	LimitTeamServer Limit = iota + 1
	// LimitSharedFolder: a Claude Code skill folder other apps read cannot be moved.
	LimitSharedFolder
	// LimitSharedFolderRemove: a Codex skill folder other apps read is turned off by a rule but
	// cannot be removed.
	LimitSharedFolderRemove
	// LimitSynced: the extension came from the account.
	LimitSynced
	// LimitPluginRemove: a Claude Code plugin is uninstalled in the app.
	LimitPluginRemove
	// LimitPluginRemoveCodex: a Codex plugin is uninstalled in Codex.
	LimitPluginRemoveCodex
	// LimitReview: a Codex hook waits for the user's review in Codex.
	LimitReview
)

// Limits are the limits that apply to a record, in the order the card says them. Nothing is
// read: they follow from the record as discovery found it.
func Limits(ext *model.Extension) []Limit {
	if ext.Parent != "" || ext.Scope == model.ScopeManaged || ext.State == model.StateDisabledByPurrmit {
		return nil
	}
	if ext.Synced != nil {
		return []Limit{LimitSynced}
	}
	server := ext.Kind == model.KindLocalServer || ext.Kind == model.KindRemoteServer
	var out []Limit
	switch ext.Client {
	case "claude-code":
		switch {
		case server && ext.Scope == model.ScopeProject:
			out = append(out, LimitTeamServer)
		case ext.Kind == model.KindSkill && len(ext.AlsoIn) > 0:
			out = append(out, LimitSharedFolder)
		case ext.Kind == model.KindPlugin:
			out = append(out, LimitPluginRemove)
		}
	case "codex":
		switch {
		case ext.Kind == model.KindSkill && len(ext.AlsoIn) > 0:
			out = append(out, LimitSharedFolderRemove)
		case ext.Kind == model.KindPlugin:
			out = append(out, LimitPluginRemoveCodex)
		case ext.Kind == model.KindHook && ext.State == model.StateNotApproved:
			out = append(out, LimitReview)
		}
	}
	return out
}
