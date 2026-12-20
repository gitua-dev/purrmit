package clients

import (
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
)

// Antigravity (the app, the IDE and the CLI share one config). Facts from
// antigravity.google/docs/mcp, read 2026-12-04:
//   - servers live in ~/.gemini/config/mcp_config.json and <workspace>/.agents/mcp_config.json,
//     JSON, key "mcpServers"; plugins bring their own <plugin-root>/mcp_config.json (not read);
//   - a local entry has command, args, env, cwd; a remote one has serverUrl ("url" also works)
//     and headers, over Streamable HTTP only;
//   - "disabled": true suspends a server without removing it;
//   - the docs show no syntax for referring to an environment variable, so no value counts as
//     a reference.
//
// ~/.gemini/antigravity/mcp_config.json is read too: the docs do not name it (antigravity.google/
// docs/mcp, read again 2026-12-05, names only the two files above), but a real machine has it
// (seen on a real macOS machine), in the folder the docs call the legacy place of the IDE's
// skills. Whether the IDE still loads it is not known; a server there is listed like the others.
func antigravity() Client {
	return Client{Spec: loadSpec("antigravity"), Discover: discoverAntigravity}
}

func discoverAntigravity(ctx *Context) {
	for _, f := range ctx.readMCPFiles() {
		f.servers().Each(func(name string, entry *formats.Node) {
			ext, ok := antigravityEntry(name, entry)
			if !ok {
				return
			}
			if disabledFlag(entry) {
				ext.State = model.StateDisabled
			}
			ctx.Add(f.place(ext))
		})
	}
	antigravityHooks(ctx)
	discoverAntigravityPlugins(ctx)
}

// antigravityEntry reads one server. "serverUrl" is the documented name of the address; an
// entry that also names a command is a local server, as in the other apps.
func antigravityEntry(name string, entry *formats.Node) (model.Extension, bool) {
	if entry == nil || entry.Kind != formats.Object {
		return model.Extension{}, false
	}
	_, hasCommand := entry.Get("command").Str()
	if url, ok := entry.Get("serverUrl").Str(); ok && !hasCommand {
		return remoteServer(name, url, "http", entry, nil), true
	}
	return ServerEntry(name, entry, nil)
}
