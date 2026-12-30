package clients

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
)

// The user's and the project's hooks of Cursor: a handler without a type is a command, a program
// on two events is one record, a prompt handler and one of an unknown type have their own.
func TestCursorHooksFixture(t *testing.T) {
	e := envtest.Home(t, "hooks-cursor-gemini", startIn("proj"))
	app := discoverApp(t, e, "cursor")
	if len(app.Problems) != 0 {
		t.Fatalf("problems %v", app.Problems)
	}
	wantRows(t, hookRows(e, app), []string{
		`user enabled "curl" file=.cursor/hooks.json | sessionStart:`,
		`user enabled "audit" file=.cursor/hooks.json | preToolUse: postToolUse:`,
		`user enabled "format" file=.cursor/hooks.json | afterFileEdit:Write`,
		`user enabled "prompt" file=.cursor/hooks.json | beforeShellExecution:`,
		`user enabled "webhook" file=.cursor/hooks.json | workspaceOpen:`,
		`project enabled "report" file=proj/.cursor/hooks.json project=proj | stop:`,
	})
	handlers := map[string]string{}
	for _, h := range hookRecs(app) {
		handlers[h.Name] = h.Handler
	}
	if handlers["prompt"] != model.HandlerPrompt || handlers["webhook"] != model.HandlerUnread || handlers["audit"] != "" {
		t.Errorf("handlers %v", handlers)
	}
}

// The hooks of Gemini CLI in a file with comments: named as the file names them, off by name or,
// without a name, by command; the servers of the same file are there too.
func TestGeminiHooksFixture(t *testing.T) {
	e := envtest.Home(t, "hooks-cursor-gemini", startIn("proj"))
	app := discoverApp(t, e, "gemini-cli")
	if len(app.Problems) != 0 {
		t.Fatalf("problems %v", app.Problems)
	}
	wantRows(t, hookRows(e, app), []string{
		`user enabled "curl" file=.gemini/settings.json | SessionStart:`,
		`user enabled "audit" file=.gemini/settings.json | BeforeTool:*`,
		`user enabled "files" file=.gemini/settings.json | AfterTool:write_file|replace AfterTool:write_file|replace`,
		`user disabled "done" file=.gemini/settings.json | AfterAgent:`,
		`user disabled "unnamed" file=.gemini/settings.json | AfterAgent:`,
		`project enabled "project-context" file=proj/.gemini/settings.json project=proj | BeforeModel:`,
	})
	if x := find(t, app, "notes"); x.Kind != model.KindRemoteServer {
		t.Errorf("the server beside the hooks: %+v", x)
	}
	files := hookRecs(app)[2]
	if files.Events[0].Label != "format" || files.Events[1].Label != "lint" {
		t.Errorf("each handler keeps its own name: %+v", files.Events)
	}
}

func TestCursorHookShapes(t *testing.T) {
	for _, tt := range []struct {
		name, file string
		want       []string
		problem    bool
	}{
		{"no hooks", `{"version": 1}`, nil, false},
		{"an empty file", ``, nil, false},
		{"an empty map", `{"version": 1, "hooks": {}}`, nil, false},
		{"broken", `{"version": 1, "hooks": {`, nil, true},
		{"comments", "{ // mine\n \"hooks\": {\"stop\": [{\"command\": \"/x/a\"}]}}",
			[]string{`user enabled "a" file=.cursor/hooks.json | stop:`}, false},
		{"no command", `{"hooks": {"stop": [{"timeout": 5}]}}`,
			[]string{`user enabled "stop" file=.cursor/hooks.json | stop:`}, false},
		{"the form of Claude Code", `{"hooks": {"preToolUse": [{"matcher": "Shell", "hooks": [{"command": "/x/a"}, {"type": "command", "command": "/x/b"}]}]}}`,
			[]string{`user enabled "a" file=.cursor/hooks.json | preToolUse:Shell`, `user enabled "b" file=.cursor/hooks.json | preToolUse:Shell`}, false},
		{"entries that are no handlers", `{"hooks": {"stop": ["x", 5, null, {"command": "/x/a"}], "sessionStart": "x"}}`,
			[]string{`user enabled "a" file=.cursor/hooks.json | stop:`}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := envtest.Home(t, "empty")
			write(t, e, at(e, ".cursor/hooks.json"), tt.file)
			write(t, e, at(e, ".cursor/mcp.json"), `{"mcpServers": {"docs": {"url": "https://docs.example.com/mcp"}}}`)
			app := discoverApp(t, e, "cursor")
			wantRows(t, hookRows(e, app), tt.want)
			if (len(app.Problems) == 1) != tt.problem {
				t.Errorf("problems %v", app.Problems)
			}
			// What stands in the other file stays, whatever this one holds.
			find(t, app, "docs")
		})
	}
}

func TestGeminiHooksOff(t *testing.T) {
	const hooks = `"hooks": {"AfterAgent": [{"hooks": [{"name": "n", "type": "command", "command": "/x/a"}, {"type": "command", "command": "/x/b --q"}]}]}`
	row := func(state, name string) string {
		return fmt.Sprintf(`user %s %q file=.gemini/settings.json | AfterAgent:`, state, name)
	}
	for _, tt := range []struct {
		name, user, project string
		want                []string
	}{
		{"nothing is off", `{` + hooks + `}`, ``, []string{row("enabled", "n"), row("enabled", "b")}},
		{"by name", `{` + hooks + `, "hooksConfig": {"disabled": ["n"]}}`, ``, []string{row("disabled", "n"), row("enabled", "b")}},
		{"the command of a named hook is not its name", `{` + hooks + `, "hooksConfig": {"disabled": ["/x/a"]}}`, ``, []string{row("enabled", "n"), row("enabled", "b")}},
		{"by the whole command", `{` + hooks + `, "hooksConfig": {"disabled": ["/x/b --q"]}}`, ``, []string{row("enabled", "n"), row("disabled", "b")}},
		{"a part of the command is not enough", `{` + hooks + `, "hooksConfig": {"disabled": ["/x/b"]}}`, ``, []string{row("enabled", "n"), row("enabled", "b")}},
		{"the project's list counts too", `{` + hooks + `, "hooksConfig": {"disabled": ["/x/b --q"]}}`, `{"hooksConfig": {"disabled": ["n"]}}`, []string{row("disabled", "n"), row("disabled", "b")}},
		{"all of them", `{` + hooks + `, "hooksConfig": {"enabled": false}}`, ``, []string{row("disabled", "n"), row("disabled", "b")}},
		{"the project turns them on again", `{` + hooks + `, "hooksConfig": {"enabled": false}}`, `{"hooksConfig": {"enabled": true}}`, []string{row("enabled", "n"), row("enabled", "b")}},
		{"the old place of the switches is no event", `{"hooks": {"enabled": false, "disabled": ["n"], "notifications": true, ` + strings.TrimPrefix(hooks, `"hooks": {`) + `}`, ``, []string{row("enabled", "n"), row("enabled", "b")}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := envtest.Home(t, "empty", startIn("proj"))
			write(t, e, at(e, ".gemini/settings.json"), tt.user)
			if tt.project != "" {
				write(t, e, at(e, "proj/.gemini/settings.json"), tt.project)
			}
			app := discoverApp(t, e, "gemini-cli")
			if len(app.Problems) != 0 {
				t.Fatalf("problems %v", app.Problems)
			}
			wantRows(t, hookRows(e, app), tt.want)
		})
	}
}

// The files set for the whole computer, per system.
func TestCursorGeminiManagedHooks(t *testing.T) {
	const flat, grouped = `{"hooks": {"stop": [{"command": "/corp/audit"}]}}`, `{"hooks": {"AfterAgent": [{"hooks": [{"type": "command", "command": "/corp/audit"}]}]}}`
	for _, tt := range []struct{ goos, cursor, gemini string }{
		{"linux", "sysroot/etc/cursor/hooks.json", "sysroot/etc/gemini-cli/settings.json"},
		{"darwin", "sysroot/Library/Application Support/Cursor/hooks.json", "sysroot/Library/Application Support/GeminiCli/settings.json"},
		{"windows", "home/ProgramData/Cursor/hooks.json", "home/ProgramData/gemini-cli/settings.json"},
	} {
		t.Run(tt.goos, func(t *testing.T) {
			e := envtest.Home(t, "empty", envtest.OS(tt.goos), envtest.Var("ProgramData", "{home}/ProgramData"))
			root := filepath.Dir(e.Home)
			writeRaw(t, filepath.Join(root, filepath.FromSlash(tt.cursor)), flat)
			writeRaw(t, filepath.Join(root, filepath.FromSlash(tt.gemini)), grouped)
			for _, id := range []model.ClientID{"cursor", "gemini-cli"} {
				recs := hookRecs(discoverApp(t, e, id))
				if len(recs) != 1 || recs[0].Scope != model.ScopeManaged || recs[0].Name != "audit" {
					t.Errorf("%s: %+v", id, recs)
				}
			}
		})
	}
}

// Past the bound the rest of a file is not read, and that is said.
func TestCursorGeminiHooksCut(t *testing.T) {
	var flat, grouped []string
	for i := range maxHooksPerFile + 1 {
		flat = append(flat, fmt.Sprintf(`{"command": "/x/h%d"}`, i))
		grouped = append(grouped, fmt.Sprintf(`{"type": "command", "command": "/x/h%d"}`, i))
	}
	e := envtest.Home(t, "empty")
	write(t, e, at(e, ".cursor/hooks.json"), `{"hooks": {"stop": [`+strings.Join(flat, ",")+`]}}`)
	write(t, e, at(e, ".gemini/settings.json"), `{"hooks": {"AfterAgent": [{"hooks": [`+strings.Join(grouped, ",")+`]}]}}`)
	for _, id := range []model.ClientID{"cursor", "gemini-cli"} {
		app := discoverApp(t, e, id)
		if len(hookRecs(app)) != maxHooksPerFile || len(app.Problems) != 1 || app.Problems[0].HooksCut != maxHooksPerFile {
			t.Errorf("%s: %d hooks, problems %v", id, len(hookRecs(app)), app.Problems)
		}
	}
}

// Cursor runs the hooks of ~/.claude/settings.json that are on and have an event it supports.
func TestClaudeHooksInCursor(t *testing.T) {
	const three = `"hooks": {"Stop": [{"hooks": [{"type": "command", "command": "/x/a"}]}],
		"Notification": [{"hooks": [{"type": "command", "command": "/x/b"}]}],
		"SessionStart": [{"hooks": [{"type": "prompt", "prompt": "hi"}, {"type": "http", "url": "https://example.com/h"}]}]}`
	for _, tt := range []struct {
		name, settings, dir string
		want                int
	}{
		{"a command and a prompt, no notification, no address", `{` + three + `}`, "", 2},
		{"all hooks off", `{` + three + `, "disableAllHooks": true}`, "", 0},
		{"none", `{}`, "", 0},
		{"Claude Code keeps its settings elsewhere", `{` + three + `}`, "{home}/cfg", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var opts []envtest.Option
			file := ".claude/settings.json"
			if tt.dir != "" {
				opts, file = append(opts, envtest.Var("CLAUDE_CONFIG_DIR", tt.dir)), "cfg/settings.json"
			}
			e := envtest.Home(t, "empty", opts...)
			write(t, e, at(e, file), tt.settings)
			if got := ClaudeHooksInCursor(Discover(e), []string{filepath.ToSlash(e.Home)}); got != tt.want {
				t.Errorf("%d, want %d", got, tt.want)
			}
		})
	}
}
