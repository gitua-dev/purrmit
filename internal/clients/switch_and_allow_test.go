package clients

import (
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
)

// allowRules lists the allow-rule records of an app as "scope name project file".
func allowRules(t *testing.T, app AppResult, home string) []string {
	t.Helper()
	var out []string
	for _, ext := range app.Extensions {
		if ext.Kind != model.KindAllowRule {
			continue
		}
		project := strings.TrimPrefix(ext.Project, home+"/")
		if project == "" {
			project = "-"
		}
		out = append(out, strings.Join([]string{ext.Scope.Code(), ext.Name, project, strings.TrimPrefix(ext.File, home+"/")}, " "))
		if ext.State != model.StateEnabled {
			t.Errorf("%s: state %v", ext.Name, ext.State)
		}
	}
	return out
}

// A rule that allows a whole server is listed when that server is configured nowhere, and only
// then. Every class that is not an orphan has its row here.
func TestOrphanAllowRules(t *testing.T) {
	e := envtest.Home(t, "empty", inDir("work/app"))
	write(t, e, at(e, ".claude.json"), `{
	  "mcpServers": {
	    "kept": {"command": "npx", "args": ["-y", "kept@1.0.0"]},
	    "my.server": {"command": "npx", "args": ["-y", "dotted@1.0.0"]}
	  },
	  "projects": {"`+at(e, "work/app")+`": {
	    "mcpServers": {"local-one": {"command": "node", "args": ["local.js"]}},
	    "disabledMcpServers": ["kept"]
	  }}
	}`)
	write(t, e, at(e, "work/app/.mcp.json"), `{"mcpServers": {"proj-server": {"type": "http", "url": "https://proj.example.test/mcp"}}}`)
	write(t, e, at(e, ".claude/plugins/synced/org/tools/.claude-plugin/plugin.json"), `{"name": "tools"}`)
	write(t, e, at(e, ".claude/plugins/synced/org/tools/.mcp.json"), `{"mcpServers": {"search": {"type": "http", "url": "https://search.example.test/mcp"}}}`)
	write(t, e, at(e, ".claude/settings.json"), `{"permissions": {"allow": [
	  "mcp__kept",
	  "mcp__my_server__*",
	  "mcp__local-one",
	  "mcp__proj-server__*",
	  "mcp__search",
	  "mcp__plugin_tools_search",
	  "mcp__plugin_tools_not-read__*",
	  "mcp__claude_ai_Gmail",
	  "mcp__claude_ai_Google_Drive__*",
	  "mcp__ide",
	  "mcp__claude-in-chrome__*",
	  "mcp__computer-use",
	  "mcp__gone__read_file",
	  "mcp__gone__*(x)",
	  "mcp__*",
	  "Bash(mcp__gone:*)",
	  "Read",
	  7,
	  "mcp__gone",
	  "mcp__gone-too__*",
	  "mcp__gone__*",
	  "mcp__plugin_removed_server"
	]}}`)
	write(t, e, at(e, "work/app/.claude/settings.json"), `{"permissions": {"allow": ["mcp__team-gone", "mcp__kept"]}}`)
	write(t, e, at(e, "work/app/.claude/settings.local.json"), `{"permissions": {"allow": ["mcp__gone", "mcp__proj-server"]}}`)

	app := DiscoverOne(e, claudeCode())
	want := []string{
		"user gone - .claude/settings.json",
		"user gone-too - .claude/settings.json",
		"user plugin_removed_server - .claude/settings.json",
		"project team-gone work/app work/app/.claude/settings.json",
		"local gone work/app work/app/.claude/settings.local.json",
	}
	if got := allowRules(t, app, e.Home); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("allow rules without a server:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	ids := map[string]bool{}
	for _, ext := range app.Extensions {
		if ids[ext.ID] {
			t.Errorf("the ID %s is used twice", ext.ID)
		}
		ids[ext.ID] = true
	}
}

// Nothing is an orphan in a home with no rules, with no settings, or with a settings file of
// another shape; and a name out of a rule is clean text.
func TestOrphanAllowRulesEdges(t *testing.T) {
	for name, settings := range map[string]string{
		"no file":        "",
		"no permissions": `{}`,
		"allow no list":  `{"permissions": {"allow": "mcp__gone"}}`,
		"empty list":     `{"permissions": {"allow": []}}`,
		"broken":         `{"permissions": {"allow": [`,
	} {
		e := envtest.Home(t, "empty")
		write(t, e, at(e, ".claude.json"), `{"mcpServers": {"kept": {"command": "npx", "args": ["-y", "kept@1.0.0"]}}}`)
		if settings != "" {
			write(t, e, at(e, ".claude/settings.json"), settings)
		}
		if got := allowRules(t, DiscoverOne(e, claudeCode()), e.Home); len(got) != 0 {
			t.Errorf("%s: %v", name, got)
		}
	}

	e := envtest.Home(t, "empty")
	var rules []string
	for i := 0; i < maxOrphanRules+50; i++ {
		rules = append(rules, `"mcp__gone-`+strings.Repeat("x", i%7)+string(rune('a'+i%26))+string(rune('a'+i/26))+`"`)
	}
	rules = append(rules, `"mcp__\u001b[31mred\u202e"`)
	write(t, e, at(e, ".claude/settings.json"), `{"permissions": {"allow": [`+strings.Join(rules, ",")+`]}}`)
	app := DiscoverOne(e, claudeCode())
	got := allowRules(t, app, e.Home)
	if len(got) != maxOrphanRules {
		t.Errorf("%d records, want the limit %d", len(got), maxOrphanRules)
	}
	for _, ext := range app.Extensions {
		if strings.ContainsAny(ext.Name, "\x1b\u202e") || strings.ContainsAny(ext.ID, "\x1b\u202e") {
			t.Errorf("a name out of a rule is not clean: %q", ext.Name)
		}
	}
}

// The switch of Claude Desktop that allows the mode without questions is one record of the app,
// only for a boolean true.
func TestDesktopBypassSwitch(t *testing.T) {
	file := ".config/Claude/claude_desktop_config.json"
	for name, c := range map[string]struct {
		config string
		want   bool
	}{
		"on, as in the real file": {`{"mcpServers": {}, "preferences": {"sidebarMode": "chat", "bypassPermissionsModeEnabled": true, "bypassPermissionsGateByAccount": {"acct": false}}}`, true},
		"on, with a server":       {`{"mcpServers": {"notes": {"command": "npx", "args": ["-y", "notes@1.0.0"]}}, "preferences": {"bypassPermissionsModeEnabled": true}}`, true},
		"off":                     {`{"preferences": {"bypassPermissionsModeEnabled": false}}`, false},
		"absent":                  {`{"preferences": {"sidebarMode": "chat"}}`, false},
		"no preferences":          {`{"mcpServers": {}}`, false},
		"a string":                {`{"preferences": {"bypassPermissionsModeEnabled": "true"}}`, false},
		"a number":                {`{"preferences": {"bypassPermissionsModeEnabled": 1}}`, false},
		"at the top, not a place": {`{"bypassPermissionsModeEnabled": true}`, false},
		"preferences no object":   {`{"preferences": [true]}`, false},
		"broken file":             {`{"preferences": {"bypassPermissionsModeEnabled": true`, false},
	} {
		e := envtest.Home(t, "empty")
		write(t, e, at(e, file), c.config)
		app := discoverApp(t, e, "claude-desktop")
		var switches []model.Extension
		for _, ext := range app.Extensions {
			if ext.Kind == model.KindSetting {
				switches = append(switches, ext)
			}
		}
		if (len(switches) == 1) != c.want {
			t.Errorf("%s: %d switch records, want one: %v", name, len(switches), c.want)
			continue
		}
		if !c.want {
			continue
		}
		s := switches[0]
		if s.Name != model.SettingBypassMode || s.Scope != model.ScopeUser || s.File != at(e, file) || s.State != model.StateEnabled {
			t.Errorf("%s: record %+v", name, s)
		}
		// A switch is not an extension: it is not a row of the app's own count.
		if strings.Contains(name, "server") && len(app.Extensions) != 2 {
			t.Errorf("%s: %d records, want the server and the switch", name, len(app.Extensions))
		}
	}
}
