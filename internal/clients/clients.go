// Package clients knows the AI apps: where each keeps its settings and how to read the
// extensions out of them. It only reads. Changing an app's files is the writer's job.
//
// An app is one data file (data/<id>.json: names, paths per system, formats, keys) plus one Go
// file with whatever the data cannot express, listed in registry.go. A renamed product or a
// moved path is a change to the data file only.
package clients

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

//go:embed data/*.json
var dataFS embed.FS

// Spec is the declarative record of one app.
type Spec struct {
	ID   model.ClientID `json:"id"`
	Name string         `json:"name"`
	// FormerNames are earlier product names, for search and for explaining legacy paths.
	FormerNames []string `json:"formerNames,omitempty"`
	// Writable is true for the apps purrmit can change in this version; the others are shown only.
	Writable bool `json:"writable"`
	// Detect lists path templates; the app counts as present when any of them exists.
	Detect []string   `json:"detect"`
	Files  []FileSpec `json:"files"`
	// Programs are the names of the app's own commands; the app counts as present when one of
	// them is on PATH (env.OnPath, nothing is run).
	Programs []string `json:"programs,omitempty"`
	// SayNoProgram marks an app that is above all a terminal program: when it is present but none
	// of its programs is on PATH, the app's header says only its settings were found (another
	// tool wrote ~/.config/opencode on a computer without OpenCode). It states what
	// was looked at, not that the app is missing.
	SayNoProgram bool `json:"sayNoProgram,omitempty"`
}

// FileSpec describes one settings file of an app.
type FileSpec struct {
	// Role says what the file holds: "mcp" (a map of MCP servers).
	Role string `json:"role"`
	// Scope is "user", "project", "local" or "managed".
	Scope string `json:"scope"`
	// Format is "json", "jsonc" or "toml".
	Format string `json:"format"`
	// ServersKey is the key holding the map of servers ("mcpServers", "servers", "mcp_servers").
	ServersKey string `json:"serversKey,omitempty"`
	// Paths maps a system ("linux", "darwin", "windows", or "all") to path templates in the
	// syntax of env.Expand. Every template that resolves is looked at.
	Paths map[string][]string `json:"paths"`
}

// ParseFormat maps the format name of a data file to a formats.Format.
func (f FileSpec) ParseFormat() (formats.Format, bool) {
	switch f.Format {
	case "json":
		return formats.JSON, true
	case "jsonc":
		return formats.JSONC, true
	case "toml":
		return formats.TOML, true
	}
	return 0, false
}

// ParseScope maps the scope name of a data file to a model.Scope.
func (f FileSpec) ParseScope() model.Scope {
	switch f.Scope {
	case "user":
		return model.ScopeUser
	case "project":
		return model.ScopeProject
	case "local":
		return model.ScopeLocal
	case "managed":
		return model.ScopeManaged
	}
	return model.ScopeUnknown
}

// Client is one app: its data and its reader.
type Client struct {
	Spec Spec
	// Discover reads the app's settings through ctx and adds what it finds.
	Discover func(ctx *Context)
}

// loadSpec reads data/<id>.json. The data is ours, so a mistake in it is a programming error
// caught by the registry test; it panics at start-up rather than hiding an app.
func loadSpec(id string) Spec {
	raw, err := dataFS.ReadFile("data/" + id + ".json")
	if err != nil {
		panic(fmt.Sprintf("clients: no data file for %q: %v", id, err))
	}
	var s Spec
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		panic(fmt.Sprintf("clients: data file of %q: %v", id, err))
	}
	return s
}

// LookStatus is what happened when a path was looked at.
type LookStatus uint8

// Outcomes of looking at a path.
const (
	LookMissing LookStatus = iota + 1
	LookFound
	// LookUnreadable: exists but could not be read (permissions, too large, not a file).
	LookUnreadable
	// LookBroken: read, but not valid in its format.
	LookBroken
)

// Looked records one path discovery looked at; `purrmit doctor` prints these.
type Looked struct {
	Path   string
	Status LookStatus
	// Project is the project folder the path is in, when the app lists that project and it is
	// not the folder purrmit runs in: `doctor` does not show the names of such folders.
	Project string
	// Line is where a broken file breaks (LookBroken), 0 when not known.
	Line int
}

// Problem is a settings file that could not be used.
type Problem struct {
	File string
	// Line of the syntax error; 0 when the file could not be read at all.
	Line int
	// Plugin names the plugin the file belongs to (its manifest or server file); empty for the
	// app's own settings. A broken file of a plugin is not the app's settings.
	Plugin string
	// SkillsCut is set when File is a folder of skills that holds more skills than purrmit
	// lists: it is how many were listed, and the rest were not read.
	SkillsCut int
	// HooksCut is set when File is a settings or hooks file that holds more hooks than purrmit
	// lists: it is how many were read, and the rest were not checked.
	HooksCut int
}

// Code is the stable name of a problem in JSON.
func (p Problem) Code() string {
	switch {
	case p.SkillsCut > 0:
		return "skills-cut"
	case p.HooksCut > 0:
		return "hooks-cut"
	}
	return "settings-unreadable"
}

// AppResult is everything discovery learned about one app.
type AppResult struct {
	Spec Spec
	// Present is true when the app seems to be installed for this user.
	Present bool
	// installed is true when a trace of the app itself was found (a folder or a file of its
	// own), as opposed to extensions in a place that several apps read.
	installed  bool
	Extensions []model.Extension
	Problems   []Problem
	Looked     []Looked
	// OnPath are the app's own programs found on PATH (by name, never run; `doctor` says them).
	OnPath []string
}

// TopLevel returns the indexes of the records that are not part of a plugin of the same app: the
// rows of its list. A record whose parent is not in the app counts as top level.
func (a *AppResult) TopLevel() []int {
	ids := make(map[string]bool, len(a.Extensions))
	for i := range a.Extensions {
		ids[a.Extensions[i].ID] = true
	}
	var out []int
	for i := range a.Extensions {
		if p := a.Extensions[i].Parent; p == "" || !ids[p] {
			out = append(out, i)
		}
	}
	return out
}

// Context is what a client's Discover works with.
type Context struct {
	Env  *env.Env
	Spec Spec
	res  *AppResult
	// project marks the paths looked at now as the paths of a listed project (Looked.Project).
	project string
}

// Paths returns the resolved paths of the files with the given role and scope on this system.
func (c *Context) Paths(role, scope string) (paths []string, spec FileSpec) {
	for _, f := range c.Spec.Files {
		if f.Role != role || f.Scope != scope {
			continue
		}
		spec = f
		for _, key := range []string{"all", c.Env.OS} {
			for _, tmpl := range f.Paths[key] {
				if p, ok := c.Env.Expand(tmpl); ok {
					paths = append(paths, p)
				}
			}
		}
	}
	return paths, spec
}

// emptyAsNothing gives an empty JSON file the content it stands for: no settings. Apps create
// such files and run with them (Antigravity leaves a 0-byte mcp_config.json), so it is not a
// broken file. An empty TOML file is valid as it is.
func emptyAsNothing(data []byte, format formats.Format) []byte {
	if format == formats.TOML {
		return data
	}
	if len(bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))) == 0 {
		return []byte("{}")
	}
	return data
}

// ReadDoc reads and parses one settings file. A missing file is normal and gives nil; an
// unreadable or broken one gives nil and is recorded as a Problem. Every call is recorded for
// `purrmit doctor`.
func (c *Context) ReadDoc(path string, format formats.Format) *formats.Doc {
	return c.readDoc(path, format, true, "")
}

// readPluginDoc reads a JSON file of a plugin (its manifest, its server file) like ReadDoc; a
// Problem it records names the plugin.
func (c *Context) readPluginDoc(path, plugin string) *formats.Doc {
	return c.readDoc(path, formats.JSON, true, plugin)
}

// readPluginHookDoc reads a hook file of a plugin like ReadDoc, except that a file that cannot be
// read is no Problem of the app: the plugin says it (checks.HooksNotRead), once (a broken
// hooks.json of a plugin also read "Claude Code cannot read its settings").
func (c *Context) readPluginHookDoc(path string) *formats.Doc {
	return c.readDoc(path, formats.JSON, false, "")
}

func (c *Context) readDoc(path string, format formats.Format, problem bool, plugin string) *formats.Doc {
	data, err := c.Env.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		c.look(path, LookMissing)
		return nil
	case err != nil:
		c.look(path, LookUnreadable)
		if problem {
			c.res.Problems = append(c.res.Problems, Problem{File: path, Plugin: plugin})
		}
		return nil
	}
	doc, err := formats.Parse(emptyAsNothing(data, format), format)
	if err != nil {
		p := Problem{File: path, Line: 1, Plugin: plugin}
		var se *formats.SyntaxError
		if errors.As(err, &se) && se.Line > 0 {
			p.Line = se.Line
		}
		c.res.Looked = append(c.res.Looked, Looked{Path: path, Status: LookBroken, Project: c.project, Line: p.Line})
		if problem {
			c.res.Problems = append(c.res.Problems, p)
		}
		return nil
	}
	c.look(path, LookFound)
	return doc
}

// relook changes what the last look at a path found: a hook file that was read but has a shape
// purrmit does not know is not "found" in `doctor`.
func (c *Context) relook(path string, status LookStatus) {
	for i := len(c.res.Looked) - 1; i >= 0; i-- {
		if c.res.Looked[i].Path == path {
			c.res.Looked[i].Status = status
			return
		}
	}
	c.look(path, status)
}

// pluginInside reports whether a path stays in a plugin folder once links (and junctions) are
// resolved, the folder's own included. A path that does not exist resolves to itself and is
// judged by its place under the resolved folder.
func pluginInside(e *env.Env, root, path string) bool {
	realRoot := e.RealPath(root)
	real := e.RealPath(path)
	if real == path && realRoot != root {
		if rel, err := filepath.Rel(root, path); err == nil {
			real = filepath.Join(realRoot, rel)
		}
	}
	return real == realRoot || strings.HasPrefix(real, realRoot+string(filepath.Separator))
}

// pluginHookFile reads a hook file of a plugin as discovery does for every app:
// absent, not followed (a link out of the plugin: doctor says "не читається"), or read
// (root nil when it is not JSON).
func (c *Context) pluginHookFile(root, path string) (*formats.Node, FileState) {
	switch {
	case !c.Env.Exists(path):
		return nil, FileAbsent
	case !pluginInside(c.Env, root, path):
		c.look(path, LookUnreadable)
		return nil, FileUnread
	}
	if doc := c.readPluginHookDoc(path); doc != nil {
		return doc.Root, FilePresent
	}
	return nil, FilePresent
}

func (c *Context) look(path string, status LookStatus) {
	c.res.Looked = append(c.res.Looked, Looked{Path: path, Status: status, Project: c.project})
}

// Add records a found extension. It fills the client and the ID.
func (c *Context) Add(ext model.Extension) {
	ext.Client = c.Spec.ID
	// The project is often the working folder, whose name the user did not choose either (a
	// cloned repository): it is cleaned here once for every reader.
	ext.Project = sanitize.Line(ext.Project)
	if ext.State == model.StateUnknown {
		ext.State = model.StateEnabled
	}
	ext.ID = model.MakeID(ext.Client, ext.Scope, c.Env.TildePath(ext.File), model.IDName(&ext))
	c.res.Extensions = append(c.res.Extensions, ext)
}

// hooksNotRead marks the plugin record with the given ID: it has hooks purrmit did not read
// (model.Extension.HooksNotRead).
func (c *Context) hooksNotRead(pluginID string) {
	for i := range c.res.Extensions {
		if c.res.Extensions[i].ID == pluginID {
			c.res.Extensions[i].HooksNotRead = true
			return
		}
	}
}

// Discover runs every registered client against the environment, in display order.
func Discover(e *env.Env) []AppResult {
	out := make([]AppResult, 0, len(Registry))
	for _, cl := range Registry {
		out = append(out, DiscoverOne(e, cl))
	}
	linkShared(e, out)
	return out
}

// linkShared settles what several apps read from one place (a skill folder such as
// ~/.agents/skills or ~/.claude/skills). An app with no trace of its own does not count as
// installed because of such a place: ~/.claude/skills alone says nothing about OpenCode. Then
// every shared extension names the other installed apps that load it ("також у").
func linkShared(e *env.Env, apps []AppResult) {
	type key struct {
		kind       model.Kind
		file, name string
	}
	// A folder is known by where it really is: a link to it (a junction on Windows) is the same
	// folder under another name.
	real := map[string]string{}
	of := func(ext *model.Extension) key {
		file := ext.File
		switch {
		case ext.Kind == model.KindSkill:
			if _, ok := real[file]; !ok {
				real[file] = e.RealPath(file)
			}
			file = real[file]
		case ext.Kind == model.KindHook && ext.Program != "" && ext.Parent == "":
			// A hook is known by the program it starts: two apps (or two settings files) that
			// start the same program have the same hook. Never by its name.
			return key{ext.Kind, "", hookIdentity(e, ext)}
		}
		return key{ext.Kind, file, ext.Name}
	}
	// Inside one app the same folder reached twice is one extension: the first place stays.
	for i := range apps {
		seen := map[key]bool{}
		kept := apps[i].Extensions[:0]
		for j := range apps[i].Extensions {
			ext := apps[i].Extensions[j]
			if k := of(&ext); ext.Kind == model.KindSkill && ext.Parent == "" {
				if seen[k] {
					continue
				}
				seen[k] = true
			}
			kept = append(kept, ext)
		}
		apps[i].Extensions = kept
	}
	// Two folders of one app can hold a skill of the same name (the app reads several skill
	// folders, a copy was left in the old one). Both are loaded or one hides the other, which the
	// files do not say: both stay, and each names the folder of the other.
	for i := range apps {
		byName := map[string][]int{}
		for j := range apps[i].Extensions {
			if ext := &apps[i].Extensions[j]; ext.Kind == model.KindSkill && ext.Parent == "" {
				byName[ext.Name] = append(byName[ext.Name], j)
			}
		}
		for _, same := range byName {
			if len(same) < 2 {
				continue
			}
			for _, j := range same {
				for _, other := range same {
					if other != j {
						apps[i].Extensions[j].Copies = append(apps[i].Extensions[j].Copies, e.TildePath(filepath.Dir(apps[i].Extensions[other].File)))
					}
				}
			}
		}
	}
	readers := map[key][]int{}
	for i := range apps {
		for j := range apps[i].Extensions {
			k := of(&apps[i].Extensions[j])
			if r := readers[k]; len(r) == 0 || r[len(r)-1] != i {
				readers[k] = append(r, i)
			}
		}
	}
	// An app is shown when it left a trace that is its own, or a settings file of its own
	// that cannot be read. A folder it would read is not a trace: other apps keep things there.
	for i := range apps {
		if app := &apps[i]; !app.installed && len(app.Problems) == 0 {
			app.Present, app.Extensions = false, nil
		}
	}
	for i := range apps {
		for j := range apps[i].Extensions {
			ext := &apps[i].Extensions[j]
			k := of(ext)
			for _, r := range readers[k] {
				if r != i && apps[r].Present {
					ext.AlsoIn = append(ext.AlsoIn, apps[r].Spec.ID)
				}
			}
			// The same thing in several places is one group; a part of a plugin and anything
			// that is alone keeps its own identity.
			ext.Group = ext.ID
			if ext.Parent == "" && (ext.Kind == model.KindSkill || ext.Kind == model.KindHook) {
				ext.Group = k.kind.Code() + "|" + e.TildePath(k.file) + "|" + k.name
			}
		}
	}
}

// hookIdentity is what makes two hook records one hook: the program's path when the command
// names one by an absolute path (launch.HookProgram's key), else every command line the record
// runs. A program found on PATH by name (`git pull`, `mytool`), a line that names nothing (`:`)
// and a relative path (`./hook.sh` after a `cd`, `run.cmd`, `$CLAUDE_PROJECT_DIR/x.sh`) are not
// one file wherever they stand, so only the same command lines are the same hook: two apps whose
// lines merely start with the same word or the same relative path are two hooks. The lines are
// kept as a digest: they may hold keys. Links are not followed: a link and its target are two
// programs here.
func hookIdentity(e *env.Env, ext *model.Extension) string {
	if !strings.HasPrefix(ext.Program, "cmd:") && absoluteProgram(e, ext.Program) {
		return ext.Program
	}
	lines := make([]string, 0, len(ext.Events))
	for _, ev := range ext.Events {
		lines = append(lines, strings.Join(append([]string{ev.Command}, ev.Args...), "\x00"))
		if ext.Handler != "" {
			// A hook that starts no program is what it is given.
			lines[len(lines)-1] = ext.Handler + "\x00" + ev.Target
		}
	}
	if len(lines) == 0 && ext.Launch != nil {
		lines = append(lines, strings.Join(append([]string{ext.Launch.Command}, ext.Launch.Args...), "\x00"))
	}
	sort.Strings(lines)
	lines = slices.Compact(lines)
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return "lines:" + hex.EncodeToString(sum[:16])
}

// leadingVar matches a variable at the start of a program key: `%APPDATA%/`, `$VAR/`, `${VAR}/`
// (with a default, `${VAR:-x}/`).
var leadingVar = regexp.MustCompile(`^(?:%([A-Za-z_][A-Za-z0-9_()]*)%|\$\{([A-Za-z_][A-Za-z0-9_]*)(?::?-[^}]*)?\}|\$([A-Za-z_][A-Za-z0-9_]*))(/|$)`)

// absoluteProgram reports whether a program key (launch.HookProgram's, forward slashes, the home
// folder as `~`) names one file wherever the command is run: an absolute path once `~` and a
// leading variable are expanded through the environment. The user's folders of Windows
// (%APPDATA%, %LOCALAPPDATA%, %USERPROFILE%) expand as the environment places them, also where
// the variable is not set (a Windows file read from WSL, a test). Any other variable this
// environment does not have (`$CLAUDE_PROJECT_DIR`, set by an app for one project) does not lead
// anywhere fixed.
func absoluteProgram(e *env.Env, key string) bool {
	if key == "~" || strings.HasPrefix(key, "~/") {
		return true
	}
	m := leadingVar.FindStringSubmatch(key)
	if m == nil {
		return isAbsPath(key)
	}
	name := m[1] + m[2] + m[3]
	tmpl := "{env:" + name + "}"
	switch strings.ToUpper(name) {
	case "APPDATA":
		tmpl = "{appdata}"
	case "LOCALAPPDATA":
		tmpl = "{localappdata}"
	case "USERPROFILE", "HOME":
		tmpl = "{home}"
	}
	p, ok := e.Expand(tmpl)
	return ok && (filepath.IsAbs(p) || isAbsPath(filepath.ToSlash(p)))
}

// ownSettingsExist reports whether a settings file (or folder) of the app for the whole user or
// the whole computer holds something (ownTrace): a trace of the app as good as its folder (a
// file an administrator rolled out). A file inside a project is not one: it comes with the
// project, whoever opens it.
func ownSettingsExist(e *env.Env, spec Spec) bool {
	for _, f := range spec.Files {
		if f.Scope != "user" && f.Scope != "managed" {
			continue
		}
		for _, key := range []string{"all", e.OS} {
			for _, tmpl := range f.Paths[key] {
				if p, ok := e.Expand(tmpl); ok && ownTrace(e, p) {
					return true
				}
			}
		}
	}
	return false
}

// DiscoverOne runs one client against the environment.
func DiscoverOne(e *env.Env, cl Client) AppResult {
	res := AppResult{Spec: cl.Spec}
	for _, tmpl := range cl.Spec.Detect {
		if p, ok := e.Expand(tmpl); ok && ownTrace(e, p) {
			res.Present, res.installed = true, true
			break
		}
	}
	if !res.installed && ownSettingsExist(e, cl.Spec) {
		res.Present, res.installed = true, true
	}
	res.OnPath = programsOnPath(e, cl.Spec)
	if !res.installed && len(res.OnPath) > 0 {
		res.Present, res.installed = true, true
	}
	cl.Discover(&Context{Env: e, Spec: cl.Spec, res: &res})
	if len(res.Extensions) > 0 || len(res.Problems) > 0 {
		res.Present = true
	}
	mergeWindowsSide(e, cl, &res)
	return res
}
