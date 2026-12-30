package clients

import (
	"regexp"
	"strings"

	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// Gemini CLI. Facts from the repository docs (docs/reference/configuration.md, docs/tools/
// mcp-server.md, docs/cli/skills.md) and from packages/cli/src/config/mcp/mcpServerEnablement.ts,
// read 2026-12-04:
//   - settings: ~/.gemini/settings.json (GEMINI_CLI_HOME moves the .gemini folder),
//     <project>/.gemini/settings.json, and the system file /etc/gemini-cli/settings.json,
//     /Library/Application Support/GeminiCli/settings.json or C:\ProgramData\gemini-cli\
//     settings.json (GEMINI_CLI_SYSTEM_SETTINGS_PATH overrides it); servers under "mcpServers";
//   - a settings file may hold comments (stripped in packages/cli/src/config/settings.ts, read 2026-12-30);
//   - a server has "httpUrl" (streamable HTTP) or "url" (SSE) or "command"; precedence in that
//     order; "description" is the author's own line;
//   - values may be $VAR, ${VAR}, ${VAR:-default}, and %VAR% on Windows;
//   - a server is off when its name is in "mcp.excluded" of a settings file, or when
//     ~/.gemini/mcp-server-enablement.json holds {"<lowercase name>": {"enabled": false}}
//     (written by `gemini mcp disable`). "mcp.allowed" is not read: how the lists of several
//     settings files combine is not documented;
//   - skills: ~/.gemini/skills and ~/.agents/skills; <project>/.gemini/skills and
//     <project>/.agents/skills. "skills.disabled" is not applied (a known gap).
func geminiCLI() Client {
	return Client{Spec: loadSpec("gemini-cli"), Discover: discoverGemini}
}

var (
	geminiDollarRef  = regexp.MustCompile(`\$(\{[A-Za-z_][A-Za-z0-9_]*(:-[^}]*)?\}|[A-Za-z_][A-Za-z0-9_]*)`)
	geminiPercentRef = regexp.MustCompile(`%[A-Za-z_][A-Za-z0-9_]*%`)
)

func discoverGemini(ctx *Context) {
	isRef := func(v string) bool {
		return geminiDollarRef.MatchString(v) || (ctx.Env.OS == "windows" && geminiPercentRef.MatchString(v))
	}
	files := ctx.readMCPFiles()
	off := geminiDisabledNames(ctx, files)
	for _, f := range files {
		f.servers().Each(func(name string, entry *formats.Node) {
			ext, ok := geminiEntry(name, entry, isRef)
			if !ok {
				return
			}
			if off[geminiNormalize(name)] {
				ext.State = model.StateDisabled
			}
			ctx.Add(f.place(ext))
		})
	}
	geminiHooks(ctx, files)
	ctx.readSkillDirs([]skillDir{
		{"{env:GEMINI_CLI_HOME}/.gemini/skills || {home}/.gemini/skills", model.ScopeUser},
		{"{home}/.agents/skills", model.ScopeUser},
		{"{cwd}/.gemini/skills", model.ScopeProject},
		{"{cwd}/.agents/skills", model.ScopeProject},
	})
}

// geminiNormalize is how Gemini CLI compares server names with its lists: lower case, trimmed.
func geminiNormalize(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

// geminiDisabledNames collects the normalized names switched off by "mcp.excluded" in any of the
// settings files and by the enablement file.
func geminiDisabledNames(ctx *Context, files []mcpFile) map[string]bool {
	off := map[string]bool{}
	for _, f := range files {
		if list, ok := f.doc.Root.Path("mcp", "excluded").Strings(); ok {
			for _, name := range list {
				off[geminiNormalize(name)] = true
			}
		}
	}
	paths, spec := ctx.Paths("enablement", "user")
	format, ok := spec.ParseFormat()
	if !ok {
		return off
	}
	for _, path := range paths {
		doc := ctx.ReadDoc(path, format)
		if doc == nil {
			continue
		}
		doc.Root.Each(func(name string, state *formats.Node) {
			if v := state.Get("enabled"); v != nil && v.Kind == formats.Bool && !v.Bool {
				off[geminiNormalize(name)] = true
			}
		})
	}
	return off
}

// geminiEntry reads one server. At least one of httpUrl, url and command is expected; when
// several are given the first of that order wins, as in the app.
func geminiEntry(name string, entry *formats.Node, isRef func(string) bool) (model.Extension, bool) {
	if entry == nil || entry.Kind != formats.Object {
		return model.Extension{}, false
	}
	var ext model.Extension
	if url, ok := entry.Get("httpUrl").Str(); ok {
		ext = remoteServer(name, url, "http", entry, isRef)
	} else if url, ok := entry.Get("url").Str(); ok {
		ext = remoteServer(name, url, "sse", entry, isRef)
	} else {
		command, _ := entry.Get("command").Str()
		args, _ := entry.Get("args").Strings()
		ext = localServer(name, command, args, entry, isRef)
	}
	if d, ok := entry.Get("description").Str(); ok {
		ext.Description = sanitize.Line(d)
	}
	// "trust": the app skips every confirmation for the tools of the server.
	if trust := entry.Get("trust"); trust != nil && trust.Kind == formats.Bool && trust.Bool {
		ext.AutoApprove = true
	}
	return ext, true
}
