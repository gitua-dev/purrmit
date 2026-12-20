package clients

import (
	"regexp"
	"strings"

	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// Devin Desktop (formerly Windsurf, renamed 2026-06-02). Facts from docs.devin.ai, read 2026-12-04
// (desktop/devin-local/customizations, cli/extensibility/mcp/configuration, the
// Devin Desktop FAQ):
//   - user servers: ~/.config/devin/mcp_config.json, %APPDATA%\devin\mcp_config.json on Windows;
//     project servers: <project>/.devin/mcp_config.json (shared); private overrides:
//     <project>/.devin/mcp_config.local.json (not shared). JSON, key "mcpServers";
//   - a local entry has command, args, env; a remote one has url, optional transport ("http" or
//     "sse"), headers; "disabled": true skips the server;
//   - values may use ${env:VAR} and ${file:/path};
//   - the FAQ lists ~/.codeium/mcp_config.json as the "MCP config" of the legacy per-user
//     directory, which Devin Desktop still reads. The older ~/.codeium/windsurf/mcp_config.json
//     appears on no current page and is not read (unconfirmed).
//
// Presence: ~/.codeium as a whole is not Devin Desktop's own. The Vim
// extension writes ~/.codeium/config.json (its API key) and ~/.codeium/bin/<sha>/language_server_*
// (github.com/Exafunction/windsurf.vim at c5c027c, autoload/codeium/command.vim HomeDir and
// LoadConfig, autoload/codeium/server.vim), and other Codeium editor extensions share the folder.
// The desktop app's own places (docs.devin.ai, read 2026-12-05): ~/.codeium/windsurf (stable;
// global_workflows, bin/ with the legacy `surf` and `windsurf` commands: desktop/devin-desktop-faq,
// desktop/cascade) and ~/.codeium/windsurf-next (Next; windsurf/plugins/cascade/mcp), ~/.windsurf
// (worktrees: desktop/cascade), and its commands `devin-desktop` and the legacy `windsurf` on PATH
// (devin-desktop-faq). The Devin CLI's `devin` is another product and is not one of them.
func devinDesktop() Client {
	return Client{Spec: loadSpec("devin-desktop"), Discover: discoverDevin}
}

// devinRef matches ${env:VAR} and ${file:path}: the value lives outside the config file.
var devinRef = regexp.MustCompile(`\$\{(env|file):[^}]+\}`)

func discoverDevin(ctx *Context) {
	for _, f := range ctx.readMCPFiles() {
		f.servers().Each(func(name string, entry *formats.Node) {
			ext, ok := ServerEntry(name, entry, devinRef.MatchString)
			if !ok {
				return
			}
			if ext.Remote != nil {
				// Devin names the transport "transport", not "type"; without it the server is
				// reached over Streamable HTTP.
				if t, ok := entry.Get("transport").Str(); ok && strings.TrimSpace(t) != "" {
					ext.Remote.Transport = sanitize.Line(strings.ToLower(strings.TrimSpace(t)))
				}
			}
			if disabledFlag(entry) {
				ext.State = model.StateDisabled
			}
			ctx.Add(f.place(ext))
		})
	}
}
