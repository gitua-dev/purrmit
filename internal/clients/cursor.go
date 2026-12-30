package clients

import (
	"regexp"

	"github.com/gitua-dev/purrmit/internal/formats"
)

// Cursor, being renamed Grok Build. Facts from docs.grok.com/build/agents-window/mcp, read 2026-12-04:
//   - servers live in ~/.cursor/mcp.json (every project) and <project>/.cursor/mcp.json, JSON,
//     key "mcpServers"; the Terminal UI of Grok Build reads the same files;
//   - values may use ${env:NAME}, ${userHome}, ${workspaceFolder}, ${workspaceFolderBasename},
//     ${pathSeparator} and ${/} in command, args, env, url and headers;
//   - a server is switched off in the Customize screen; no flag in the file is documented, so
//     every server read from the file counts as enabled (a known gap).
//
// Not read: ~/.grok/config.toml of the separate Grok Build terminal app (TOML, [mcp_servers.*])
// belongs to another app.
func cursor() Client {
	return Client{Spec: loadSpec("cursor"), Discover: discoverCursor}
}

// cursorRef matches ${env:NAME}, the only form that points at a secret kept elsewhere; the
// folder variables only name places.
var cursorRef = regexp.MustCompile(`\$\{env:[^}]+\}`)

func discoverCursor(ctx *Context) {
	for _, f := range ctx.readMCPFiles() {
		f.servers().Each(func(name string, entry *formats.Node) {
			if ext, ok := ServerEntry(name, entry, cursorRef.MatchString); ok {
				ctx.Add(f.place(ext))
			}
		})
	}
	cursorHooks(ctx)
}
