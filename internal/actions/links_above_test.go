package actions_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/actions"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/writer"
)

// linkedHome builds a jail whose home is a link to a folder elsewhere on the disk (a home kept on
// another drive): <root>/homes/bob -> <root>/data/bob. ~/.claude.json holds content ("HOME/" is
// the home as spelled through the link).
func linkedHome(t *testing.T, content string) (*env.Env, string) {
	t.Helper()
	root := t.TempDir()
	data := filepath.Join(root, "data", "bob")
	if err := os.MkdirAll(data, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "homes"), 0o700); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "homes", "bob")
	if err := os.Symlink(data, home); err != nil {
		t.Skipf("no links here: %v", err)
	}
	e := envtest.New(t, root, home)
	path := filepath.Join(home, ".claude.json")
	content = strings.ReplaceAll(content, "HOME/", filepath.ToSlash(home)+"/")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return e, path
}

// A home that is itself a link (kept on another drive) is the user's own: a change of a file in it
// is asked about and then written, and undone the same way.
func TestChangeUnderAHomeThatIsALink(t *testing.T) {
	e, path := linkedHome(t, claudeJSON)
	row := do(t, e, mustFind(t, e, "github"), actions.Off)
	if strings.Contains(readFile(t, path), "server-github") {
		t.Fatal("not taken out")
	}
	undo(t, e, row.ID, false)
	if !strings.Contains(readFile(t, path), "server-github") {
		t.Fatal("not put back")
	}
}

// A skill of a home that is a link moves out and back.
func TestSkillUnderAHomeThatIsALink(t *testing.T) {
	e, _ := linkedHome(t, "{}\n")
	dir := filepath.Join(e.Home, ".claude", "skills", "notes")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(skillMD), 0o600); err != nil {
		t.Fatal(err)
	}
	row := do(t, e, skill(t, e, "notes"), actions.Off)
	if _, err := os.Lstat(dir); err == nil {
		t.Fatal("still in place")
	}
	undo(t, e, row.ID, false)
	if _, err := os.Stat(filepath.Join(dir, "SKILL.md")); err != nil {
		t.Fatalf("not back: %v", err)
	}
}

// A folder of the home that holds projects and is a link to another drive (~/work ->
// /mnt/big/work) lies above the project: a change in the project is written through it, the
// project's own files and folders are judged as before.
func TestChangeInAProjectUnderALinkedFolder(t *testing.T) {
	e, _, _ := setup(t, claudeJSON)
	big := filepath.Join(filepath.Dir(e.Home), "mnt", "big", "work")
	if err := os.MkdirAll(filepath.Join(big, "app"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(big, filepath.Join(e.Home, "work")); err != nil {
		t.Skipf("no links here: %v", err)
	}
	projectFile(t, e, ".mcp.json", mcpJSON)
	ext := find(t, e, "team-db", model.ScopeProject)
	if ext == nil {
		t.Fatal("not listed")
	}
	c, err := actions.Prepare(e, ext, actions.Off)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	row, err := c.Apply(e)
	if err != nil {
		t.Fatalf("a question confirmed, then refused: %v", err)
	}
	local := filepath.Join(big, "app", ".claude", "settings.local.json")
	if !strings.Contains(readFile(t, local), "team-db") {
		t.Fatal("not written")
	}
	undo(t, e, row.ID, false)
	if strings.Contains(readFile(t, local), "team-db") {
		t.Fatal("not undone")
	}
}

// The project's own settings folder that is a link into another project stays refused, also when
// the folder above the project is a link.
func TestProjectSettingsLinkedAwayStaysRefusedUnderALinkedFolder(t *testing.T) {
	e, _, _ := setup(t, claudeJSON)
	big := filepath.Join(filepath.Dir(e.Home), "mnt", "big", "work")
	other := filepath.Join(big, "other", ".claude")
	if err := os.MkdirAll(other, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(big, "app"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(big, filepath.Join(e.Home, "work")); err != nil {
		t.Skipf("no links here: %v", err)
	}
	if err := os.Symlink(other, filepath.Join(big, "app", ".claude")); err != nil {
		t.Fatal(err)
	}
	projectFile(t, e, ".mcp.json", mcpJSON)
	ext := find(t, e, "team-db", model.ScopeProject)
	if ext == nil {
		t.Fatal("not listed")
	}
	// Refused before the question is asked, not after it was confirmed.
	if _, err := actions.Prepare(e, ext, actions.Off); !errors.Is(err, writer.ErrLink) {
		t.Fatalf("prepare through the project's linked settings folder: %v", err)
	}
	if entries, _ := os.ReadDir(other); len(entries) != 0 {
		t.Fatalf("written in the other project: %v", entries)
	}
}

// editState rewrites one field of a JSON object of purrmit's state: the history row id (rows[*]
// with that id) when file is history.json, else the whole object.
func editState(t *testing.T, file, id, key string, value any) {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if id == "" {
		doc[key] = value
	} else {
		for _, r := range doc["rows"].([]any) {
			if row := r.(map[string]any); row["id"] == id {
				row[key] = value
			}
		}
	}
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, out, 0o600); err != nil {
		t.Fatal(err)
	}
}

// The project an undo is anchored to (links above it are the user's own way to it) is the one the
// change was made in, read from the file the change wrote and the app's layout of a project, not
// a field of the history a later edit of purrmit's state could move. A history row that names a
// folder inside the project, with the project's settings folder replaced by a link to another
// project, is refused before any link is followed, and the other project's file stays as it was:
// whether only the row moved the project, or the row and the copy alike.
func TestUndoAnchorIsTheProjectTheChangeWasMadeIn(t *testing.T) {
	for _, forged := range []string{"row", "row and copy"} {
		t.Run(forged, func(t *testing.T) {
			e, _, _ := setup(t, claudeJSON)
			projectFile(t, e, ".mcp.json", mcpJSON)
			ext := find(t, e, "team-db", model.ScopeProject)
			if ext == nil {
				t.Fatal("not listed")
			}
			row := do(t, e, ext, actions.Off)
			app := filepath.Join(e.Home, "work", "app")
			local := filepath.Join(app, ".claude", "settings.local.json")
			after := readFile(t, local)
			// Another project holds the same bytes; the app's .claude becomes a link to it.
			sibling := filepath.Join(e.Home, "work", "sibling", ".claude")
			if err := os.MkdirAll(sibling, 0o700); err != nil {
				t.Fatal(err)
			}
			other := filepath.Join(sibling, "settings.local.json")
			if err := os.WriteFile(other, []byte(after), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.RemoveAll(filepath.Join(app, ".claude")); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(sibling, filepath.Join(app, ".claude")); err != nil {
				t.Skipf("no links here: %v", err)
			}
			moved := filepath.Join(app, ".claude")
			editState(t, filepath.Join(e.StateDir(), "history.json"), row.ID, "project", moved)
			if forged == "row and copy" {
				editState(t, filepath.Join(e.StateDir(), "copies", row.ID), "", "project", moved)
			}
			c, err := actions.PrepareUndo(e, row.ID, false)
			if err == nil {
				_, err = c.Apply(e)
			}
			if err == nil {
				t.Fatal("an undo through the moved anchor went through")
			}
			if got := readFile(t, other); got != after {
				t.Fatalf("the other project's file was written:\n%s", got)
			}
		})
	}
}
