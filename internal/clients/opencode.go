package clients

import (
	"regexp"
	"strings"

	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
)

// OpenCode. Facts from opencode.ai/docs (config, mcp-servers, migrate-v1, skills) and
// opencode.ai/v1/docs/mcp-servers, read 2026-12-04:
//   - config: ~/.config/opencode/opencode.json(c), <project>/opencode.json(c),
//     <project>/.opencode/opencode.json(c), and the system directory /etc/opencode,
//     /Library/Application Support/opencode or %ProgramData%\opencode. JSON with comments;
//   - V2 puts servers under "mcp.servers.<name>" and switches one off with "disabled": true;
//     V1 put the names directly under "mcp" and used "enabled": false. OpenCode reads files that
//     mix both inside "mcp", so purrmit does too;
//   - "type": "local" has "command" as an array (program first), "environment", "cwd";
//     "type": "remote" has "url" and "headers". An entry without a known type is ignored by the
//     app (the V1 "enabled-only" override), and so it is here;
//   - values may be {env:NAME} or {file:path};
//   - skills: ~/.config/opencode/skills, ~/.claude/skills, ~/.agents/skills,
//     <project>/.opencode/skills, <project>/.claude/skills, <project>/.agents/skills.
//
// Not confirmed: the Windows user folder (the docs name only the system one); purrmit uses
// %XDG_CONFIG_HOME% or ~/.config there as well. Parent folders of the working directory are not
// searched for settings and skills, only the folder itself; for plugins they are
// (opencode_plugins.go).
func openCode() Client {
	return Client{Spec: loadSpec("opencode"), Discover: discoverOpenCode}
}

var openCodeRef = regexp.MustCompile(`\{(env|file):[^}]+\}`)

func discoverOpenCode(ctx *Context) {
	for _, f := range ctx.readMCPFiles() {
		forEachOpenCodeServer(f.doc.Root.Get("mcp"), func(name string, entry *formats.Node) {
			if ext, ok := openCodeEntry(name, entry); ok {
				ctx.Add(f.place(ext))
			}
		})
	}
	ctx.readSkillDirs([]skillDir{
		{"{xdg_config}/opencode/skills", model.ScopeUser},
		{"{home}/.claude/skills", model.ScopeUser},
		{"{home}/.agents/skills", model.ScopeUser},
		{"{cwd}/.opencode/skills", model.ScopeProject},
		{"{cwd}/.claude/skills", model.ScopeProject},
		{"{cwd}/.agents/skills", model.ScopeProject},
	})
	openCodePlugins(ctx)
}

// forEachOpenCodeServer walks the servers of an "mcp" object in file order: the members of
// "servers" (V2) first, then the members of "mcp" itself that are servers (V1). "timeout" holds
// the V2 defaults and is not a server.
func forEachOpenCodeServer(mcp *formats.Node, visit func(name string, entry *formats.Node)) {
	if mcp == nil || mcp.Kind != formats.Object {
		return
	}
	container := mcp.Get("servers")
	if container != nil && container.Kind == formats.Object && !isOpenCodeEntry(container) {
		container.Each(visit)
	} else {
		container = nil
	}
	mcp.Each(func(name string, entry *formats.Node) {
		if name == "timeout" || (name == "servers" && container != nil) {
			return
		}
		visit(name, entry)
	})
}

// isOpenCodeEntry reports whether an object is a server entry: it names a transport type.
func isOpenCodeEntry(n *formats.Node) bool {
	t, _ := n.Get("type").Str()
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "local", "remote":
		return true
	}
	return false
}

func openCodeEntry(name string, entry *formats.Node) (model.Extension, bool) {
	if entry == nil || entry.Kind != formats.Object || !isOpenCodeEntry(entry) {
		return model.Extension{}, false
	}
	var ext model.Extension
	t, _ := entry.Get("type").Str()
	if strings.ToLower(strings.TrimSpace(t)) == "remote" {
		url, _ := entry.Get("url").Str()
		ext = remoteServer(name, url, "http", entry, openCodeRef.MatchString)
	} else {
		command, args := openCodeCommand(entry.Get("command"))
		ext = localServer(name, command, args, entry, openCodeRef.MatchString)
		// OpenCode names the variables "environment", not "env".
		ext.Launch.Env = vars(entry.Get("environment"), openCodeRef.MatchString)
	}
	if disabledFlag(entry) {
		ext.State = model.StateDisabled
	}
	if v := entry.Get("enabled"); v != nil && v.Kind == formats.Bool && !v.Bool {
		ext.State = model.StateDisabled
	}
	return ext, true
}

// openCodeCommand splits the "command" array into the program and its arguments. A plain string
// is taken as the program alone.
func openCodeCommand(n *formats.Node) (command string, args []string) {
	if s, ok := n.Str(); ok {
		return s, nil
	}
	items, ok := n.Strings()
	if !ok || len(items) == 0 {
		return "", nil
	}
	return items[0], items[1:]
}
