package clients

import (
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
)

// Roles of an entry purrmit took out of an app's file (Copied.Role).
const (
	RoleServer = "server"
	// RoleSkill: a skill folder purrmit moved into its state folder (Copied.Dir).
	RoleSkill = "skill"
	// RoleHook: the handlers of one hook program purrmit took out of a settings file; Entry is
	// an event map of them as the file writes one, Key the record's name.
	RoleHook = "hook"
)

// Copied is an entry purrmit took out of an app's settings file, as its copy keeps it
// (internal/actions): where it was and its text, parsed.
type Copied struct {
	App   model.ClientID
	Role  string
	Scope model.Scope
	// File is the settings file the entry was taken out of; Project the project folder for
	// project and local scope.
	File, Project string
	// Key is the entry's key as written in the file.
	Key   string
	Entry *formats.Node
	// Dir is where a moved skill folder lies now; File is where it was.
	Dir string
}

// FromCopy rebuilds the record of an entry purrmit took out, with the app's own entry reader,
// so its card shows the same access as before. The
// record has the ID discovery gave the entry while it was in the file: what was seen and answered
// about it stays with it. ok is false when the copy does not read as such an entry.
func FromCopy(e *env.Env, c Copied) (model.Extension, bool) {
	var cl *Client
	for i := range Registry {
		if Registry[i].Spec.ID == c.App {
			cl = &Registry[i]
		}
	}
	if cl == nil || !cl.Spec.Writable {
		return model.Extension{}, false
	}
	if c.Role == RoleSkill {
		return fromMoved(e, cl, c)
	}
	var ext model.Extension
	ok := false
	switch {
	case c.Role == RoleServer && c.App == "claude-code":
		ext, ok = ServerEntry(c.Key, c.Entry, HasDollarBraceRef)
	case c.Role == RoleServer && c.App == "claude-desktop":
		ext, ok = ServerEntry(c.Key, c.Entry, nil)
	case c.Role == RoleServer && c.App == "vscode":
		ext, ok = ServerEntry(c.Key, c.Entry, HasVSCodeRef)
	case c.Role == RoleHook && c.App == "claude-code":
		// The copy holds the handlers of one program only, so the reader makes one record of
		// them; it gets the name it had in its file (" #2" when another program shared it).
		recs := ownHookRecords(c.Entry, model.Extension{})
		if ok = len(recs) == 1 && c.Key != ""; ok {
			ext = recs[0]
			ext.Name = c.Key
		}
	}
	if !ok {
		return model.Extension{}, false
	}
	ext.Scope, ext.Project, ext.File = c.Scope, c.Project, c.File
	ext.State = model.StateDisabledByPurrmit
	res := AppResult{Spec: cl.Spec}
	ctx := &Context{Env: e, Spec: cl.Spec, res: &res}
	ctx.Add(ext)
	out := res.Extensions[0]
	if c.App == "claude-code" {
		// The ID of a local server joins its project when it lies in ~/.claude.json, as
		// discovery gives it; a local hook of settings.local.json keeps the plain form.
		global := ""
		if paths, _ := ctx.Paths("mcp", "user"); len(paths) > 0 {
			global = paths[0]
		}
		(&ccDiscovery{ctx: ctx, globalPath: global}).fixID(&out)
	}
	out.Group = out.ID
	return out, true
}

// SpecPaths returns the resolved paths of an app's files with the given role and scope on this
// system: what Context.Paths gives its reader, for code that changes those files.
func SpecPaths(e *env.Env, spec Spec, role, scope string) ([]string, FileSpec) {
	return (&Context{Env: e, Spec: spec}).Paths(role, scope)
}

// SameProject reports whether a project key an app wrote (a key of ~/.claude.json "projects")
// names the project folder of a record, the way discovery merges spellings that differ only by
// case or slash on Windows.
func SameProject(e *env.Env, key, project string) bool {
	if !isAbsPath(key) {
		return false
	}
	a := cleanPath(e.HostPath(key))
	return a != "" && pathKey(e.OS, a) == pathKey(e.OS, cleanPath(project))
}

// ServerFiles returns the files an app keeps servers of a scope in, as its reader looks at them
// (for Claude Desktop also the files of Microsoft Store installs), and the FileSpec of those files.
func ServerFiles(e *env.Env, app model.ClientID, scope string) ([]string, FileSpec) {
	for _, cl := range Registry {
		if cl.Spec.ID != app {
			continue
		}
		ctx := &Context{Env: e, Spec: cl.Spec, res: &AppResult{Spec: cl.Spec}}
		paths, spec := ctx.Paths("mcp", scope)
		if app == "claude-desktop" && scope == "user" {
			paths = append(paths, ctx.claudeStoreConfigs()...)
		}
		return paths, spec
	}
	return nil, FileSpec{}
}

// fromMoved reads a skill folder purrmit moved with the skill reader every app uses, and gives it
// the ID it had where it was. Its File is where its files lie now and are read from: the moved
// folder, or, for a link written relative to the folder it lay in (from purrmit's folder it points
// elsewhere), where the link pointed before the move. A folder whose SKILL.md cannot be read is
// still listed by its name: what purrmit turned off stays on the list with «Увімкнути».
func fromMoved(e *env.Env, cl *Client, c Copied) (model.Extension, bool) {
	if c.Dir == "" || c.File == "" {
		return model.Extension{}, false
	}
	info, err := e.Lstat(c.Dir)
	if err != nil {
		return model.Extension{}, false
	}
	folder := MovedFolder(e, info, c.Dir, c.File)
	data, err := e.ReadFile(filepath.Join(folder, SkillFile))
	if err != nil {
		data = nil
	}
	res := AppResult{Spec: cl.Spec}
	ctx := &Context{Env: e, Spec: cl.Spec, res: &res}
	ctx.Add(skillRecord(filepath.Base(c.Dir), folder, c.Scope, c.Project, data))
	ext := res.Extensions[0]
	ext.State = model.StateDisabledByPurrmit
	ext.ID = model.MakeID(ext.Client, ext.Scope, e.TildePath(c.File), model.IDName(&ext))
	ext.Group = ext.ID
	return ext, true
}

// MovedFolder is where the files of a skill lie that was at was and that purrmit moved to dir (info
// is dir's own, links not followed): dir, or for a relative link where it pointed from was.
func MovedFolder(e *env.Env, info fs.FileInfo, dir, was string) string {
	if info.Mode()&fs.ModeSymlink != 0 {
		if target, err := e.Readlink(dir); err == nil && relativeLink(target) {
			return filepath.Join(filepath.Dir(was), target)
		}
	}
	return dir
}

// relativeLink reports a link target that resolves against the folder the link lies in: not
// absolute, and not rooted at a drive or at the root of the link's drive (Windows) either.
func relativeLink(target string) bool {
	return target != "" && !filepath.IsAbs(target) && filepath.VolumeName(target) == "" &&
		!strings.ContainsRune(`/\`, rune(target[0]))
}

// CodexRulePath resolves the path of a [[skills.config]] rule the way Codex does (see
// codexRulePath): what the writer compares a skill's SKILL.md with.
func CodexRulePath(e *env.Env, path, base string) string {
	return codexRulePath(&Context{Env: e}, path, base)
}

// CodexSkillName is the name Codex knows a skill by (see codexSkillName).
func CodexSkillName(e *env.Env, ext *model.Extension) string {
	return codexSkillName(&Context{Env: e}, ext)
}
