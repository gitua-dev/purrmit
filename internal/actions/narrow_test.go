package actions_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/actions"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/writer"
)

// narrowJSON has servers of the user's scope of Claude Code: the filesystem server with two
// folders on one line, the git server in each way of naming its repository, and servers that
// cannot be narrowed (a container, no folder, a package the reference does not know).
const narrowJSON = `{
  "mcpServers": {
    "fs": {"command": "npx", "args": ["-y", "@modelcontextprotocol/server-filesystem", "HOME/", "HOME/Downloads"], "env": {"K": "v"}},
    "git-sep": {"command": "uvx", "args": ["mcp-server-git", "--repository", "HOME/src/a"]},
    "git-eq": {"command": "uvx", "args": ["mcp-server-git", "--repository=HOME/src/a"]},
    "git-short": {"command": "uvx", "args": ["mcp-server-git", "-r", "HOME/src/a", "-r", "HOME/src/b", "--verbose"]},
    "fs-docker": {"command": "docker", "args": ["run", "-i", "--rm", "-v", "HOME:/projects", "mcp/filesystem", "/projects"]},
    "fs-roots": {"command": "npx", "args": ["-y", "@modelcontextprotocol/server-filesystem"]},
    "other": {"command": "npx", "args": ["-y", "some-unknown-server", "HOME/"]},
    "fs-cmd": {"command": "cmd", "args": ["/c", "npx", "-y", "@modelcontextprotocol/server-filesystem", "HOME/"]}
  }
}
`

func narrowHome(t *testing.T, opts ...envtest.Option) (*env.Env, string, string) {
	t.Helper()
	e, path, content := setup(t, narrowJSON, opts...)
	for _, dir := range []string{"Notes", "Downloads", "src/a", "src/b"} {
		if err := os.MkdirAll(filepath.Join(e.Home, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return e, path, content
}

func TestNarrowOffered(t *testing.T) {
	e, _, _ := narrowHome(t)
	for name, want := range map[string]bool{
		"fs": true, "git-sep": true, "git-eq": true, "git-short": true,
		"fs-docker": false, "fs-roots": false, "other": false, "fs-cmd": true,
	} {
		ext := mustFind(t, e, name)
		if got := slices.Contains(actions.Offered(e, ext), actions.Narrow); got != want {
			t.Errorf("%s: narrow offered %v, want %v", name, got, want)
		}
		if _, err := actions.NarrowFolders(e, ext); (err == nil) != want {
			t.Errorf("%s: folders %v", name, err)
		}
	}
}

func TestNarrowRewritesTheFolderArguments(t *testing.T) {
	e, path, content := narrowHome(t)
	home := filepath.ToSlash(e.Home)
	for _, tc := range []struct {
		name, folder string
		want         string // the args array as written after
	}{
		{"fs", "~/Notes", `["-y", "@modelcontextprotocol/server-filesystem", "HOME/Notes"]`},
		{"git-sep", "HOME/src/b", `["mcp-server-git", "--repository", "HOME/src/b"]`},
		{"git-eq", "~/src/b", `["mcp-server-git", "--repository=HOME/src/b"]`},
		{"git-short", "~/src/b", `["mcp-server-git", "-r", "HOME/src/b", "--verbose"]`},
		// Narrowing looks through the Windows npx wrapper and preserves it.
		{"fs-cmd", "~/Notes", `["/c", "npx", "-y", "@modelcontextprotocol/server-filesystem", "HOME/Notes"]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			ext := mustFind(t, e, tc.name)
			c, err := actions.PrepareNarrow(e, ext, strings.ReplaceAll(tc.folder, "HOME", home))
			if err != nil {
				t.Fatal(err)
			}
			row, err := c.Apply(e)
			if err != nil {
				t.Fatal(err)
			}
			// The history names the folder.
			if want := strings.ReplaceAll(tc.folder, "HOME", "~"); row.Folder != want {
				t.Errorf("history folder %q, want %s", row.Folder, want)
			}
			got := readFile(t, path)
			want := strings.ReplaceAll(tc.want, "HOME", home)
			if !strings.Contains(got, `"args": `+want) {
				t.Fatalf("args after narrowing:\n%s\nwant %s", got, want)
			}
			// Nothing else of the file changed: putting the old line back gives the file back.
			after := mustFind(t, e, tc.name)
			if l := after.Access[model.LineFiles]; l.Level != model.LevelLimited || after.ID != ext.ID {
				t.Fatalf("after: %+v %+v", l, after.ID)
			}
			undo(t, e, row.ID, false)
			if got := readFile(t, path); got != content {
				t.Fatalf("after undo:\n%s", got)
			}
		})
	}
}

// A multi-line args array is written one item per line again.
func TestNarrowKeepsTheStyleOfTheArray(t *testing.T) {
	e, path, _ := setup(t, `{
  "mcpServers": {
    "fs": {
      "command": "npx",
      "args": [
        "-y",
        "@modelcontextprotocol/server-filesystem",
        "HOME/"
      ]
    }
  }
}
`)
	if err := os.MkdirAll(filepath.Join(e.Home, "Notes"), 0o700); err != nil {
		t.Fatal(err)
	}
	c, err := actions.PrepareNarrow(e, mustFind(t, e, "fs"), "~/Notes")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Apply(e); err != nil {
		t.Fatal(err)
	}
	want := "\"args\": [\n        \"-y\",\n        \"@modelcontextprotocol/server-filesystem\",\n        \"" + filepath.ToSlash(e.Home) + "/Notes\"\n      ]"
	if got := readFile(t, path); !strings.Contains(got, want) {
		t.Fatalf("got\n%s", got)
	}
}

func TestNarrowRefusals(t *testing.T) {
	e, path, content := narrowHome(t)
	fs := mustFind(t, e, "fs")
	for _, folder := range []string{"~/Notez", "Notes", "", filepath.Join(e.Home, ".claude.json")} {
		if _, err := actions.PrepareNarrow(e, fs, folder); !errors.Is(err, actions.ErrNoFolder) {
			t.Errorf("%q: %v", folder, err)
		}
	}
	git := mustFind(t, e, "git-sep")
	if _, err := actions.PrepareNarrow(e, git, "~/src/a"); !errors.Is(err, actions.ErrSame) {
		t.Errorf("the same folder: %v", err)
	}
	if _, err := actions.Prepare(e, fs, actions.Narrow); !errors.Is(err, actions.ErrNotOffered) {
		t.Errorf("Prepare(Narrow): %v", err)
	}
	if readFile(t, path) != content {
		t.Fatal("a refusal wrote")
	}
}

// The user changed the arguments since: «Повернути» asks; the arguments put back by hand are
// already back.
func TestNarrowUndoConflict(t *testing.T) {
	e, path, content := narrowHome(t)
	row := func() string {
		c, err := actions.PrepareNarrow(e, mustFind(t, e, "git-sep"), "~/src/b")
		if err != nil {
			t.Fatal(err)
		}
		r, err := c.Apply(e)
		if err != nil {
			t.Fatal(err)
		}
		return r.ID
	}()
	narrowedText := readFile(t, path)
	home := filepath.ToSlash(e.Home)
	changed := strings.Replace(narrowedText, home+`/src/b"]`, home+`/src/c"]`, 1)
	if err := os.WriteFile(path, []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := actions.PrepareUndo(e, row, false); !errors.Is(err, actions.ErrConflict) {
		t.Fatalf("changed since: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := actions.PrepareUndo(e, row, false)
	if err != nil || c.Restart() {
		t.Fatalf("already back: %v", err)
	}
	if _, err := c.Apply(e); err != nil {
		t.Fatal(err)
	}
	if readFile(t, path) != content {
		t.Fatal("an undo of arguments already back wrote")
	}
}

// Narrow one Codex folder while preserving the other arguments, then restore the exact array.
func TestNarrowCodexServer(t *testing.T) {
	t.Run("LF", func(t *testing.T) { narrowCodexBytes(t, "\n") })
	t.Run("CRLF with BOM", func(t *testing.T) { narrowCodexBytes(t, "\r\n") })
}

func narrowCodexBytes(t *testing.T, nl string) {
	t.Helper()
	e := envtest.Home(t, "")
	file := codexUserConfig(e)
	home := filepath.ToSlash(e.Home)
	original := strings.ReplaceAll(`model = "o3"

[mcp_servers.fs]
command = "npx"
args = [
  '-y', # quiet
  "@modelcontextprotocol/server-filesystem",
  "HOME",
  # keep this note
  "HOME/Downloads",
]

[mcp_servers.fs.env]
K = "v"

[mcp_servers]
inline = { command = "npx", args = ["-y", "@modelcontextprotocol/server-filesystem", "HOME"] }
`, "HOME", home)
	if nl == "\r\n" {
		original = "\ufeff" + strings.ReplaceAll(original, "\n", nl)
	}
	codexWrite(t, e, file, original)
	if err := os.MkdirAll(filepath.Join(e.Home, "Notes"), 0o700); err != nil {
		t.Fatal(err)
	}
	if inline := codexRecord(t, e, "inline", model.ScopeUser); slices.Contains(actions.Offered(e, inline), actions.Narrow) {
		t.Fatal("narrowing offered for an inline table")
	}
	fs := codexRecord(t, e, "fs", model.ScopeUser)
	if !slices.Contains(actions.Offered(e, fs), actions.Narrow) {
		t.Fatalf("offered %v", actions.Offered(e, fs))
	}
	c, err := actions.PrepareNarrow(e, fs, "~/Notes")
	if err != nil {
		t.Fatal(err)
	}
	row, err := c.Apply(e)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(original, `"`+home+`"`, `"`+home+`/Notes"`, 1)
	want = strings.Replace(want, `"`+home+`/Downloads",`, "", 1)
	if readFile(t, file) != want {
		t.Fatal("narrowing changed bytes outside the folder arguments and separators")
	}
	copyData, err := store.ReadCopy(e, row.ID)
	if err != nil {
		t.Fatal(err)
	}
	var saved struct {
		ArgsText string `json:"args_text"`
	}
	arrayStart := strings.Index(original, "args = [") + len("args = ")
	arrayEnd := strings.Index(original[arrayStart:], nl+"]") + arrayStart + len(nl) + 1
	if json.Unmarshal(copyData, &saved) != nil || saved.ArgsText != original[arrayStart:arrayEnd] {
		t.Fatal("undo copy did not keep the original array bytes")
	}
	undo(t, e, row.ID, false)
	if readFile(t, file) != original {
		t.Fatal("undo did not restore the original TOML bytes")
	}
}

func TestNarrowResolvesFoldersBeforeConsent(t *testing.T) {
	for _, goos := range []string{"linux", "darwin", "windows"} {
		t.Run(goos, func(t *testing.T) {
			e, path, original := narrowHome(t, envtest.OS(goos))
			link := filepath.Join(e.Home, "src", "a", "linked")
			target := filepath.Join(e.Home, "Notes")
			if err := os.Symlink(target, link); err != nil {
				t.Skip("symlinks are unavailable")
			}
			ext := mustFind(t, e, "git-sep")
			change, err := actions.PrepareNarrow(e, ext, link)
			if err != nil {
				t.Fatal(err)
			}
			if !change.Wider() {
				t.Error("resolved folder is outside the original folder")
			}
			if err := os.Remove(link); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(e.Home, "src", "b"), link); err != nil {
				t.Fatal(err)
			}
			if _, err := change.Apply(e); !errors.Is(err, writer.ErrChanged) {
				t.Error("apply accepted a different folder resolution")
			}
			if readFile(t, path) != original {
				t.Error("configuration changed after the resolution changed")
			}
		})
	}
}

func TestNarrowFolderComparisonUsesClientCaseRules(t *testing.T) {
	for _, goos := range []string{"linux", "darwin", "windows"} {
		t.Run(goos, func(t *testing.T) {
			e, file, original := narrowHome(t, envtest.OS(goos))
			// A spelling of the old folder that is missing on a case-sensitive filesystem.
			source := strings.Replace(original, "/src/a", "/src/A", 1)
			if err := os.WriteFile(file, []byte(source), 0o600); err != nil {
				t.Fatal(err)
			}
			change, err := actions.PrepareNarrow(e, mustFind(t, e, "git-sep"), "~/src/a")
			if err != nil {
				t.Fatal(err)
			}
			if got, want := change.Wider(), goos == "linux"; got != want {
				t.Fatalf("wider = %v, want %v", got, want)
			}
		})
	}
}

func TestNarrowRejectsUnspliceableTOMLArguments(t *testing.T) {
	e := envtest.Home(t, "")
	file := codexUserConfig(e)
	// TOML dates have text in the shared tree but are not quoted string arguments.
	content := "[mcp_servers.fs]\ncommand = \"npx\"\nargs = [\"-y\", \"@modelcontextprotocol/server-filesystem\", 2000-01-01]\n"
	codexWrite(t, e, file, content)
	fs := codexRecord(t, e, "fs", model.ScopeUser)
	if slices.Contains(actions.Offered(e, fs), actions.Narrow) {
		t.Error("narrowing offered for an array with an unspliceable argument")
	}
	if _, err := actions.PrepareNarrow(e, fs, "~"); !errors.Is(err, writer.ErrUnsafe) {
		t.Fatalf("prepare must refuse the array with ErrUnsafe: %v", err)
	}
}
