package clients

import (
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// Helpers of the apps purrmit only shows (Antigravity, Gemini CLI, OpenCode, Cursor, Devin
// Desktop). They read; nothing here changes a file.

// mcpFile is one readable MCP settings file and where it sits.
type mcpFile struct {
	doc  *formats.Doc
	path string
	// serversKey is the key of the data file that holds the map of servers.
	serversKey string
	scope      model.Scope
	// project is the folder purrmit was started in for project and local scope, "" otherwise.
	project string
}

// readMCPFiles reads every MCP settings file of the app in the order user, project, local,
// managed. A path that two entries of the data file name is read once, which also covers a
// project folder that is the home folder. A Windows view from WSL has no project folder (the
// working folder belongs to the Linux side); its system-wide files are read through /mnt/<drive>.
func (c *Context) readMCPFiles() []mcpFile {
	var out []mcpFile
	seen := map[string]bool{}
	for _, name := range []string{"user", "project", "local", "managed"} {
		paths, spec := c.Paths("mcp", name)
		format, ok := spec.ParseFormat()
		if !ok {
			continue
		}
		scope := spec.ParseScope()
		project := ""
		if scope == model.ScopeProject || scope == model.ScopeLocal {
			project = c.Env.Cwd
		}
		for _, path := range paths {
			if seen[path] {
				continue
			}
			seen[path] = true
			if doc := c.ReadDoc(path, format); doc != nil {
				out = append(out, mcpFile{doc: doc, path: path, serversKey: spec.ServersKey, scope: scope, project: project})
			}
		}
	}
	return out
}

// servers is the map of servers of the file, nil when the key is absent.
func (f mcpFile) servers() *formats.Node { return f.doc.Root.Get(f.serversKey) }

// place fills the fields that say where a record came from.
func (f mcpFile) place(ext model.Extension) model.Extension {
	ext.Scope = f.scope
	ext.Project = sanitize.Line(f.project)
	ext.File = f.path
	return ext
}

// skillDir is a folder of skills named by a path template of env.Expand.
type skillDir struct {
	template string
	scope    model.Scope
}

// readSkillDirs adds the skills of every folder of the list. A folder that two templates resolve
// to is read once.
func (c *Context) readSkillDirs(dirs []skillDir) {
	seen := map[string]bool{}
	for _, d := range dirs {
		path, ok := c.Env.Expand(d.template)
		if !ok || seen[path] {
			continue
		}
		seen[path] = true
		project := ""
		if d.scope == model.ScopeProject {
			project = c.Env.Cwd
		}
		c.ReadSkills(path, d.scope, project)
	}
}

// disabledFlag reports whether an entry carries "disabled": true.
func disabledFlag(entry *formats.Node) bool {
	v := entry.Get("disabled")
	return v != nil && v.Kind == formats.Bool && v.Bool
}

// localServer and remoteServer build the record of a server entry whose shape is already known.
// The environment and headers are read in file order; isRef tells which values only point at a
// variable instead of holding the text.
func localServer(name, command string, args []string, entry *formats.Node, isRef func(string) bool) model.Extension {
	// The command and its arguments stay as written: the checks read what the app passes to the
	// program, and every place that shows them cleans and masks them on the way out.
	concealed := sanitize.Conceals(command)
	for i := range args {
		concealed = concealed || sanitize.Conceals(args[i])
	}
	return model.Extension{
		Kind: model.KindLocalServer,
		Name: sanitize.Line(name),
		Launch: &model.Launch{
			Command:   command,
			Args:      args,
			Env:       vars(entry.Get("env"), isRef),
			Concealed: concealed,
		},
	}
}

func remoteServer(name, url, transport string, entry *formats.Node, isRef func(string) bool) model.Extension {
	return model.Extension{
		Kind: model.KindRemoteServer,
		Name: sanitize.Line(name),
		Remote: &model.Remote{
			URL:       sanitize.Line(url),
			Transport: sanitize.Line(transport),
			Headers:   vars(entry.Get("headers"), isRef),
		},
	}
}
