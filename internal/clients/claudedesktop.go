package clients

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
)

// Claude Desktop. Facts and where they were read (2026-12-04):
//   - the file is claude_desktop_config.json with a top-level "mcpServers" map, in
//     ~/Library/Application Support/Claude (macOS), %APPDATA%\Claude (Windows) and
//     ~/.config/Claude (Linux): modelcontextprotocol.io/docs/develop/connect-local-servers;
//   - on Linux the folder follows $XDG_CONFIG_HOME when it is set: the discovery table of
//     code.visualstudio.com/docs/agents/reference/mcp-configuration;
//   - the entry shape is the common one ("command", "args", "env"); the file has no off switch
//     and no reference syntax, so every value of env and headers is a literal;
//   - the Microsoft Store (MSIX) install keeps the live file under
//     %LOCALAPPDATA%\Packages\Claude_<hash>\LocalCache\Roaming\Claude\, and the classic folder
//     can be a stale copy: github.com/anthropics/claude-code/issues/25579 (a user report, not a
//     vendor page).
//
// Desktop Extensions (.mcpb) are not read: neither the mcpb repository nor the vendor pages say
// where Claude Desktop unpacks them.
func claudeDesktop() Client {
	return Client{Spec: loadSpec("claude-desktop"), Discover: discoverClaudeDesktop}
}

// Parts of the Microsoft Store location. The folder is found by listing Packages and matching
// the prefix; nothing wider is searched.
const (
	storePackagesDir = "{localappdata}/Packages"
	storePackagePfx  = "claude_"
	maxStorePackages = 8
)

var storeConfigTail = []string{"LocalCache", "Roaming", "Claude", "claude_desktop_config.json"}

func discoverClaudeDesktop(ctx *Context) {
	paths, spec := ctx.Paths("mcp", "user")
	paths = append(paths, ctx.claudeStoreConfigs()...)
	format, ok := spec.ParseFormat()
	if !ok {
		return
	}
	for _, path := range paths {
		doc := ctx.ReadDoc(path, format)
		if doc == nil {
			continue
		}
		doc.Root.Get(spec.ServersKey).Each(func(name string, entry *formats.Node) {
			// No reference syntax: Claude Desktop passes every value on as written.
			ext, ok := ServerEntry(name, entry, nil)
			if !ok {
				return
			}
			ext.Scope = spec.ParseScope()
			ext.File = path
			ctx.Add(ext)
		})
		desktopSwitches(ctx, doc.Root, spec.ParseScope(), path)
	}
}

// desktopSwitches lists the switches of the app itself that are worth telling the user about.
//
// "preferences.bypassPermissionsModeEnabled": true is what the setting "Allow bypass permissions
// mode" writes (the key is in no page; the real file of tests/fixtures/real/windows,
// has it next to "bypassPermissionsGateByAccount"). The setting makes the mode "Bypass
// permissions" available in the Code tab; a session set to that mode "runs without permission
// prompts", and the vendor says to use it only in sandboxed containers or VMs
// (code.claude.com/docs/en/desktop, "Choose a permission mode", read 2026-12-04). So the switch
// is listed as allowing the mode, not as every session running in it. Only a boolean true
// counts; the per-account gate next to it is not documented and not read.
func desktopSwitches(ctx *Context, root *formats.Node, scope model.Scope, path string) {
	on := root.Get("preferences").Get("bypassPermissionsModeEnabled")
	if on == nil || on.Kind != formats.Bool || !on.Bool {
		return
	}
	ctx.Add(model.Extension{Kind: model.KindSetting, Name: model.SettingBypassMode, Scope: scope, File: path})
}

// claudeStoreConfigs lists the config files of Microsoft Store installs: one per folder of
// %LOCALAPPDATA%\Packages whose name starts with "Claude_". Windows only.
func (c *Context) claudeStoreConfigs() []string {
	if c.Env.OS != "windows" {
		return nil
	}
	packages, ok := c.Env.Expand(storePackagesDir)
	if !ok {
		return nil
	}
	entries, err := c.Env.ReadDir(packages)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		c.look(packages, LookMissing)
		return nil
	case err != nil:
		c.look(packages, LookUnreadable)
		return nil
	}
	c.look(packages, LookFound)
	var out []string
	for _, entry := range entries {
		if !strings.HasPrefix(strings.ToLower(entry.Name()), storePackagePfx) || len(out) == maxStorePackages {
			continue
		}
		// The package folder itself tells that the app is installed, with or without a config.
		c.res.Present, c.res.installed = true, true
		parts := append([]string{packages, entry.Name()}, storeConfigTail...)
		out = append(out, filepath.Join(parts...))
	}
	return out
}
