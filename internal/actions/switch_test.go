package actions

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/writer"
)

// These tests exercise switches and TOML table removal at synthetic locations, independently
// of discovery.

func file(t *testing.T, name, content string) (*env.Env, string) {
	t.Helper()
	e := envtest.Home(t, "")
	path := filepath.Join(e.Home, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return e, path
}

func content(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func apply(t *testing.T, e *env.Env, c *Change, err error) string {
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

var ext = &model.Extension{Client: "codex", Kind: model.KindLocalServer, Name: "x", Scope: model.ScopeUser}

func TestSwitchAndBack(t *testing.T) {
	for _, tc := range []struct {
		name, file, text string
		format           formats.Format
		entry, key       writer.Path
		want             string
	}{
		{"toml key added", "config.toml", "model = \"o4\"\n\n[mcp_servers.x]\ncommand = \"x-mcp\"\n\n[mcp_servers.y]\ncommand = \"y\"\n",
			formats.TOML, writer.Keys("mcp_servers", "x"), writer.Keys("mcp_servers", "x", "enabled"), "enabled = false"},
		{"toml key set", "config.toml", "[mcp_servers.x]\ncommand = \"x-mcp\"\nenabled = true # mine\n",
			formats.TOML, writer.Keys("mcp_servers", "x"), writer.Keys("mcp_servers", "x", "enabled"), "enabled = false # mine"},
		{"json key is the entry", "settings.json", "{\n  \"enabledPlugins\": {\n    \"a@m\": true\n  }\n}\n",
			formats.JSON, writer.Keys("enabledPlugins", "x@m"), writer.Keys("enabledPlugins", "x@m"), `"x@m": false`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, path := file(t, tc.file, tc.text)
			loc := located{file: path, format: tc.format, entry: tc.entry, key: tc.key, on: true}
			c, err := flip(e, ext, Off, loc)
			id := apply(t, e, c, err)
			if got := content(t, path); !strings.Contains(got, tc.want) {
				t.Fatalf("turned off:\n%s", got)
			}
			c, err = PrepareUndo(e, id, false)
			apply(t, e, c, err)
			if got := content(t, path); got != tc.text {
				t.Fatalf("switched back:\n%q\nwant\n%q", got, tc.text)
			}
		})
	}
}

// The entry changed after purrmit switched it: the undo asks.
func TestSwitchBackAsksAfterAChange(t *testing.T) {
	text := "[mcp_servers.x]\ncommand = \"x-mcp\"\n"
	e, path := file(t, "config.toml", text)
	loc := located{file: path, format: formats.TOML, entry: writer.Keys("mcp_servers", "x"), key: writer.Keys("mcp_servers", "x", "enabled"), on: true}
	c, err := flip(e, ext, Off, loc)
	id := apply(t, e, c, err)
	changed := content(t, path) + "args = [\"--all\"]\n"
	if err := os.WriteFile(path, []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := PrepareUndo(e, id, false); !errors.Is(err, ErrConflict) {
		t.Fatalf("undo after a change: %v", err)
	}
	c, err = PrepareUndo(e, id, true)
	apply(t, e, c, err)
	if got := content(t, path); got != text+"args = [\"--all\"]\n" {
		t.Fatalf("switched back over the change:\n%s", got)
	}
}

// A TOML table taken out comes back at the end of the file with its sub-tables.
func TestTakeOutTOMLAndBack(t *testing.T) {
	text := "[mcp_servers.x]\ncommand = \"x-mcp\"\n\n[mcp_servers.x.env]\nTOKEN = \"FIXTURE-SECRET-2\"\n\n[mcp_servers.y]\ncommand = \"y\"\n"
	e, path := file(t, "config.toml", text)
	loc := located{file: path, format: formats.TOML, role: "server", entry: writer.Keys("mcp_servers", "x")}
	c, err := takeOut(e, ext, Off, loc)
	id := apply(t, e, c, err)
	if got := content(t, path); strings.Contains(got, "x-mcp") || strings.Contains(got, "FIXTURE") || !strings.Contains(got, "[mcp_servers.y]") {
		t.Fatalf("taken out:\n%s", got)
	}
	u, err := readUndo(e, id)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := u.takenOut(); err != nil || n.Get("command") == nil || n.Path("env", "TOKEN") == nil {
		t.Fatalf("the copy does not read as the entry: %v", err)
	}
	c, err = PrepareUndo(e, id, false)
	apply(t, e, c, err)
	got := content(t, path)
	before, _ := formats.Parse([]byte(text), formats.TOML)
	after, err := formats.Parse([]byte(got), formats.TOML)
	if err != nil || treeDigest(before.Root) != treeDigest(after.Root) {
		t.Fatalf("put back:\n%s", got)
	}
}
