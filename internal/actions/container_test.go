package actions_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/actions"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/install"
	"github.com/gitua-dev/purrmit/internal/model"
)

// The settings files of apps that never had a server, as the apps leave them: no server map at all.
var noServers = map[model.ClientID]struct{ file, text string }{
	install.ClaudeCode:    {".claude.json", "{\n  \"numStartups\": 3\n}"},
	install.ClaudeDesktop: {".config/Claude/claude_desktop_config.json", "{\n  \"preferences\": {\n    \"a\": 1\n  }\n}\n"},
	install.Codex:         {".codex/config.toml", "model = \"o4\"\n"},
}

func writeNoServers(t *testing.T) *env.Env {
	t.Helper()
	e := envtest.Home(t, "")
	for _, f := range noServers {
		path := filepath.Join(e.Home, filepath.FromSlash(f.file))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(f.text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

func applied(t *testing.T, e *env.Env, c *actions.Change, err error) string {
	t.Helper()
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	row, err := c.Apply(e)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	return row.ID
}

func act(t *testing.T, e *env.Env, app model.ClientID, r *install.Request, name string, a actions.Action) string {
	t.Helper()
	ext := installedRecord(e, app, r, name)
	if ext == nil {
		t.Fatalf("%s: %s is not found", app, name)
	}
	c, err := actions.Prepare(e, ext, a)
	return applied(t, e, c, err)
}

// What an install made goes with the last thing in it, whichever way it leaves: the file is as
// it was before the install, byte for byte. Turning it on again gives the installed file back.
func TestLeavingTakesTheContainerOfAnInstall(t *testing.T) {
	for app, f := range noServers {
		t.Run(string(app), func(t *testing.T) {
			e := writeNoServers(t)
			path := filepath.Join(e.Home, filepath.FromSlash(f.file))
			fs, fetch := fsRequest(e), pypiRequest()
			applyInstall(t, e, fs, app, nil)
			installed := readFile(t, path)

			off := act(t, e, app, fs, "filesystem", actions.Off)
			// Codex has a switch of its own: the entry stays, turned off.
			if got := readFile(t, path); got != f.text && app != install.Codex {
				t.Fatalf("after off:\n%s", got)
			}
			c, err := actions.PrepareUndo(e, off, false)
			applied(t, e, c, err)
			if got := readFile(t, path); got != installed {
				t.Fatalf("after on:\n%s\nwant:\n%s", got, installed)
			}
			// A second server goes into the same map: the one that leaves last takes it along.
			applyInstall(t, e, fetch, app, nil)
			act(t, e, app, fs, "filesystem", actions.Remove)
			if got := readFile(t, path); !strings.Contains(got, "mcp-server-fetch") {
				t.Fatalf("the other server went too:\n%s", got)
			}
			act(t, e, app, fetch, "fetch-server", actions.Remove)
			if got := readFile(t, path); got != f.text {
				t.Fatalf("after both removals:\n%s", got)
			}
		})
	}
}

// The same when the installs themselves are undone, in either order.
func TestUndoneInstallsTakeTheirContainer(t *testing.T) {
	for app, f := range noServers {
		for _, firstGoesFirst := range []bool{true, false} {
			e := writeNoServers(t)
			path := filepath.Join(e.Home, filepath.FromSlash(f.file))
			_, a := applyInstall(t, e, fsRequest(e), app, nil)
			_, b := applyInstall(t, e, pypiRequest(), app, nil)
			ids := []string{a.ID, b.ID}
			if !firstGoesFirst {
				ids = []string{b.ID, a.ID}
			}
			for _, id := range ids {
				c, err := actions.PrepareUndo(e, id, false)
				applied(t, e, c, err)
			}
			if got := readFile(t, path); got != f.text {
				t.Errorf("%s, first first %v:\n%s", app, firstGoesFirst, got)
			}
		}
	}
}

// A map purrmit did not make stays, empty or not: the user's own empty map, and the map around a
// server purrmit did not install.
func TestAContainerOfTheUserStays(t *testing.T) {
	e, path, _ := setup(t, `{"mcpServers": {}}`)
	r := fsRequest(e)
	applyInstall(t, e, r, install.ClaudeCode, nil)
	act(t, e, install.ClaudeCode, r, "filesystem", actions.Remove)
	if got := strings.Join(strings.Fields(readFile(t, path)), ""); got != `{"mcpServers":{}}` {
		t.Errorf("the empty map of the user: %s", got)
	}

	e = writeNoServers(t)
	path = filepath.Join(e.Home, ".claude.json")
	r = fsRequest(e)
	applyInstall(t, e, r, install.ClaudeCode, nil)
	act(t, e, install.ClaudeCode, r, "filesystem", actions.Remove)
	if err := os.WriteFile(path, []byte(`{"mcpServers": {"mine": {"command": "mine-mcp"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := actions.Prepare(e, find(t, e, "mine", model.ScopeUser), actions.Off)
	applied(t, e, c, err)
	if got := strings.Join(strings.Fields(readFile(t, path)), ""); got != `{"mcpServers":{}}` {
		t.Errorf("the map the user wrote anew: %s", got)
	}
}
