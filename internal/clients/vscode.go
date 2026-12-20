package clients

import (
	"regexp"

	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
)

// VS Code, the editor-managed MCP format. Facts and where they were read (2026-12-04):
//   - the files are JSON with comments and trailing commas, with a top-level "servers" map and
//     an optional "inputs" list: code.visualstudio.com/docs/agents/reference/mcp-configuration;
//   - values may be ${input:id} (VS Code asks the user and keeps the answer in its secret
//     storage) or ${env:NAME} (same page, table of environment-variable references);
//   - the workspace file is <folder>/.vscode/mcp.json (same page);
//   - the user file of the default profile is mcp.json inside the user data folder, the one that
//     holds settings.json: %APPDATA%\Code\User, ~/Library/Application Support/Code/User and
//     $XDG_CONFIG_HOME/Code/User or ~/.config/Code/User (code.visualstudio.com/docs/configure/
//     settings for the folders; src/vs/platform/userDataProfile/common/userDataProfile.ts and
//     src/vs/platform/environment/node/userDataPath.ts of github.com/microsoft/vscode for the
//     file name and the XDG rule). Other profiles live in User/profiles/<id>/ and are not read.
//
// Not read, because they are not in these files: servers contributed by extensions, and the
// configs of other apps that chat.mcp.discovery imports. The page above also describes the newer
// Copilot harness files (~/.copilot/mcp-config.json, a workspace-root .mcp.json with
// "mcpServers"); they are another format and are not read.
func vscode() Client {
	return Client{Spec: loadSpec("vscode"), Discover: discoverVSCode}
}

// vscodeRef matches the two reference forms of the VS Code format.
var vscodeRef = regexp.MustCompile(`\$\{(?:input|env):[^}]+\}`)

// HasVSCodeRef reports whether a value points at an input prompt or an environment variable
// instead of holding the text itself.
func HasVSCodeRef(value string) bool { return vscodeRef.MatchString(value) }

func discoverVSCode(ctx *Context) {
	for _, scope := range []string{"user", "project"} {
		paths, spec := ctx.Paths("mcp", scope)
		format, ok := spec.ParseFormat()
		if !ok {
			continue
		}
		for _, path := range paths {
			doc := ctx.ReadDoc(path, format)
			if doc == nil {
				continue
			}
			doc.Root.Get(spec.ServersKey).Each(func(name string, entry *formats.Node) {
				ext, ok := ServerEntry(name, entry, HasVSCodeRef)
				if !ok {
					return
				}
				ext.Scope = spec.ParseScope()
				ext.File = path
				if ext.Scope == model.ScopeProject {
					ext.Project = ctx.Env.Cwd
				}
				ctx.Add(ext)
			})
		}
	}
}
