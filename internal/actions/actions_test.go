package actions_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/actions"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/writer"
)

// claudeJSON is a ~/.claude.json in the shape Claude Code writes it, with three servers of the
// user's scope (the last one with a key of its own) and one of a project's local scope.
const claudeJSON = `{
  "numStartups": 12,
  "mcpServers": {
    "notes": {
      "command": "npx",
      "args": ["-y", "notes-mcp"]
    },
    "docs": {
      "type": "http",
      "url": "https://docs.example.com/mcp"
    },
    "github": {
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-github"],
      "env": {
        "GITHUB_TOKEN": "ghp_FIXTURE-SECRET-1"
      }
    }
  },
  "projects": {
    "HOME/work/app": {
      "mcpServers": {
        "db": {"command": "db-mcp"}
      }
    }
  }
}
`

// setup writes ~/.claude.json into a jailed home ("HOME/" in content is that home) and returns
// the environment, the file's path and its content as written.
func setup(t *testing.T, content string, opts ...envtest.Option) (*env.Env, string, string) {
	t.Helper()
	e := envtest.Home(t, "", opts...)
	path := filepath.Join(e.Home, ".claude.json")
	content = strings.ReplaceAll(content, "HOME/", filepath.ToSlash(e.Home)+"/")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return e, path, content
}

// find returns the Claude Code record with the given name and scope from a fresh scan; nil when
// there is none.
func find(t *testing.T, e *env.Env, name string, scope model.Scope) *model.Extension {
	t.Helper()
	var out *model.Extension
	for _, app := range inventory.Load(e).Apps {
		if app.Spec.ID != "claude-code" {
			continue
		}
		for i := range app.Extensions {
			ext := &app.Extensions[i]
			if ext.Name == name && ext.Scope == scope {
				if out != nil {
					t.Fatalf("%s is listed twice", name)
				}
				out = ext
			}
		}
	}
	return out
}

func mustFind(t *testing.T, e *env.Env, name string) *model.Extension {
	t.Helper()
	ext := find(t, e, name, model.ScopeUser)
	if ext == nil {
		t.Fatalf("%s is not listed", name)
	}
	return ext
}

func do(t *testing.T, e *env.Env, ext *model.Extension, act actions.Action) store.HistoryRow {
	t.Helper()
	c, err := actions.Prepare(e, ext, act)
	if err != nil {
		t.Fatalf("prepare %v of %s: %v", act, ext.Name, err)
	}
	row, err := c.Apply(e)
	if err != nil {
		t.Fatalf("apply %v of %s: %v", act, ext.Name, err)
	}
	return row
}

func undo(t *testing.T, e *env.Env, id string, replace bool) {
	t.Helper()
	c, err := actions.PrepareUndo(e, id, replace)
	if err != nil {
		t.Fatalf("prepare undo: %v", err)
	}
	if _, err := c.Apply(e); err != nil {
		t.Fatalf("undo: %v", err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func parse(t *testing.T, text string) *formats.Node {
	t.Helper()
	doc, err := formats.Parse([]byte(text), formats.JSON)
	if err != nil {
		t.Fatalf("the file does not parse: %v\n%s", err, text)
	}
	return doc.Root
}

func history(t *testing.T, e *env.Env) []store.HistoryRow {
	t.Helper()
	h, err := store.LoadHistory(e)
	if err != nil {
		t.Fatal(err)
	}
	return h.Rows
}

// copiesLeft lists the files of the copies folder.
func copiesLeft(t *testing.T, e *env.Env) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(e.StateDir(), "copies"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, en := range entries {
		out = append(out, en.Name())
	}
	return out
}

// sameTree compares two parsed documents, members of objects regardless of their order.
func sameTree(a, b *formats.Node) bool {
	if a.Kind != b.Kind || a.Text != b.Text || a.Bool != b.Bool || len(a.Items) != len(b.Items) || len(a.Members) != len(b.Members) {
		return false
	}
	for i := range a.Items {
		if !sameTree(a.Items[i], b.Items[i]) {
			return false
		}
	}
	for _, m := range a.Members {
		other := b.Get(m.Key)
		if other == nil || !sameTree(m.Value, other) {
			return false
		}
	}
	return true
}

// Turn off, see it turned off with the access it had, turn on, get the file back byte for byte
// (the server was the last of its map) — on LF and on CRLF with a byte order mark.
func TestTurnOffAndOnRoundTrip(t *testing.T) {
	for _, tc := range []struct{ name, content string }{
		{"lf", claudeJSON},
		{"crlf-bom", "\uFEFF" + strings.ReplaceAll(claudeJSON, "\n", "\r\n")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, path, orig := setup(t, tc.content)
			before := mustFind(t, e, "github")
			if got := actions.Offered(e, before); !slices.Equal(got, []actions.Action{actions.Off, actions.Remove}) {
				t.Fatalf("offered %v", got)
			}
			row := do(t, e, before, actions.Off)
			if row.State != store.StateDone || row.Action != store.ActionOff || row.How != store.HowTakeOut || !row.Copy {
				t.Fatalf("row %+v", row)
			}
			if row.File != "~/.claude.json" || row.Name != "github" || row.App != "claude-code" {
				t.Fatalf("row %+v", row)
			}

			after := readFile(t, path)
			root := parse(t, after)
			if root.Path("mcpServers", "github") != nil {
				t.Fatalf("github is still in the file:\n%s", after)
			}
			want := parse(t, orig)
			want.Get("mcpServers").Members = want.Get("mcpServers").Members[:2]
			if !sameTree(root, want) {
				t.Fatalf("the rest of the file changed:\n%s", after)
			}
			if tc.name == "crlf-bom" && (!strings.HasPrefix(after, "\uFEFF") || strings.Count(after, "\n") != strings.Count(after, "\r\n")) {
				t.Fatalf("line endings or byte order mark lost:\n%q", after)
			}

			off := mustFind(t, e, "github")
			if off.State != model.StateDisabledByPurrmit || off.ID != before.ID || off.TakenOut != row.ID {
				t.Fatalf("turned off record: state %v id %q (was %q) row %q", off.State, off.ID, before.ID, off.TakenOut)
			}
			if off.Launch == nil || off.Launch.Command != "npx" || len(off.Launch.Env) != 1 || off.Launch.Env[0].Name != "GITHUB_TOKEN" {
				t.Fatalf("turned off record lost what it starts: %+v", off.Launch)
			}
			if !reflect.DeepEqual(off.Access, before.Access) {
				t.Fatalf("access changed: %+v, was %+v", off.Access, before.Access)
			}
			if got := actions.Offered(e, off); !slices.Equal(got, []actions.Action{actions.On, actions.Remove}) {
				t.Fatalf("offered on a turned off record %v", got)
			}

			do(t, e, off, actions.On)
			if got := readFile(t, path); got != orig {
				t.Fatalf("turned on, the file is not what it was:\n%q\nwant\n%q", got, orig)
			}
			on := mustFind(t, e, "github")
			if on.State != model.StateEnabled || on.ID != before.ID || on.TakenOut != "" {
				t.Fatalf("turned on record %+v", on)
			}
			rows := history(t, e)
			if len(rows) != 1 || rows[0].State != store.StateUndone {
				t.Fatalf("history %+v", rows)
			}
		})
	}
}

// A server from the middle of the map comes back at its end: the same entry, the same file
// otherwise.
func TestTurnOnFromTheMiddle(t *testing.T) {
	e, path, orig := setup(t, claudeJSON)
	do(t, e, mustFind(t, e, "notes"), actions.Off)
	do(t, e, mustFind(t, e, "notes"), actions.On)
	got := readFile(t, path)
	if !sameTree(parse(t, got), parse(t, orig)) {
		t.Fatalf("the file is not the same:\n%s", got)
	}
	if strings.Index(got, `"notes"`) < strings.Index(got, `"github"`) {
		t.Fatalf("expected notes at the end of its map:\n%s", got)
	}
}

// The history keeps no secret. The copy, readable by the user alone, keeps the entry's own secrets
// and nothing of the other entries.
func TestCopyHoldsOnlyItsOwnEntry(t *testing.T) {
	e, _, _ := setup(t, claudeJSON)
	row := do(t, e, mustFind(t, e, "github"), actions.Off)
	hist := readFile(t, filepath.Join(e.StateDir(), "history.json"))
	envtest.AssertNoSecrets(t, "history.json", hist)
	cp := filepath.Join(e.StateDir(), "copies", row.ID)
	data := readFile(t, cp)
	if !strings.Contains(data, envtest.SecretMarker) {
		t.Fatalf("the copy lost the entry's key: there is no undo without it")
	}
	for _, other := range []string{"notes-mcp", "docs.example.com", "db-mcp", "numStartups"} {
		if strings.Contains(data, other) {
			t.Fatalf("the copy holds %q of another entry", other)
		}
	}
	if info, err := os.Stat(cp); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("copy mode %v %v", info.Mode(), err)
	}
}

// «Прибрати» takes the entry out the same way, but the record leaves the list; «Повернути» in
// the history brings it back.
func TestRemoveAndUndo(t *testing.T) {
	e, path, orig := setup(t, claudeJSON)
	row := do(t, e, mustFind(t, e, "github"), actions.Remove)
	if row.Action != store.ActionRemove || !row.Copy {
		t.Fatalf("row %+v", row)
	}
	if ext := find(t, e, "github", model.ScopeUser); ext != nil {
		t.Fatalf("a removed server is listed: %+v", ext)
	}
	undo(t, e, row.ID, false)
	if got := readFile(t, path); got != orig {
		t.Fatalf("undo did not restore the file:\n%s", got)
	}
	if _, err := actions.PrepareUndo(e, row.ID, false); !errors.Is(err, actions.ErrUndone) {
		t.Fatalf("undo twice: %v", err)
	}
}

// «Прибрати» on a record purrmit turned off: the file stays, the row of the turn-off becomes the
// row of a removal with the same copy, and the record leaves the list.
func TestRemoveWhatWasTurnedOff(t *testing.T) {
	e, path, orig := setup(t, claudeJSON)
	offRow := do(t, e, mustFind(t, e, "github"), actions.Off)
	taken := readFile(t, path)
	row := do(t, e, mustFind(t, e, "github"), actions.Remove)
	if got := readFile(t, path); got != taken {
		t.Fatalf("the file changed:\n%s", got)
	}
	rows := history(t, e)
	if len(rows) != 1 || rows[0].ID != row.ID || rows[0].Action != store.ActionRemove || rows[0].State != store.StateDone {
		t.Fatalf("history %+v", rows)
	}
	if left := copiesLeft(t, e); !slices.Equal(left, []string{row.ID}) {
		t.Fatalf("copies %v (the turn-off was %s)", left, offRow.ID)
	}
	if ext := find(t, e, "github", model.ScopeUser); ext != nil {
		t.Fatalf("a removed server is listed: %+v", ext)
	}
	if !rows[0].FromOff {
		t.Fatalf("the removal does not say it came from a turn-off: %+v", rows[0])
	}
	// Removing a server purrmit turned off writes nothing to the app, and neither does its undo. The
	// server is back as turned off by purrmit, and «Увімкнути» then restores the file.
	undo(t, e, row.ID, false)
	if got := readFile(t, path); got != taken {
		t.Fatalf("undo of a removal of a turned-off server wrote the file:\n%s", got)
	}
	ext := find(t, e, "github", model.ScopeUser)
	if ext == nil || ext.State != model.StateDisabledByPurrmit {
		t.Fatalf("after the undo github is %+v, want turned off by purrmit", ext)
	}
	rows = history(t, e)
	if len(rows) != 2 || rows[0].State != store.StateUndone || rows[1].Action != store.ActionOff || rows[1].State != store.StateDone {
		t.Fatalf("history after the undo %+v", rows)
	}
	do(t, e, ext, actions.On)
	if got := readFile(t, path); !sameTree(parse(t, got), parse(t, orig)) {
		t.Fatalf("turning it on did not restore the file:\n%s", got)
	}
}

// A change prepared in one window is not applied when another window has
// put back or replaced the history row it relies on meanwhile; nothing is written.
func TestPreparedChangeChecksItsRow(t *testing.T) {
	e, path, _ := setup(t, claudeJSON)
	do(t, e, mustFind(t, e, "github"), actions.Off)
	taken := readFile(t, path)
	// Window A prepares «Прибрати» of the turned-off server; window B turns it on.
	remove, err := actions.Prepare(e, mustFind(t, e, "github"), actions.Remove)
	if err != nil {
		t.Fatal(err)
	}
	do(t, e, mustFind(t, e, "github"), actions.On)
	on := readFile(t, path)
	if on == taken {
		t.Fatal("turning on wrote nothing")
	}
	if _, err := remove.Apply(e); !errors.Is(err, actions.ErrUndone) {
		t.Fatalf("a stale removal applied: %v", err)
	}
	if got := readFile(t, path); got != on {
		t.Fatalf("the stale removal wrote the file:\n%s", got)
	}
	for _, row := range history(t, e) {
		if row.Action == store.ActionRemove {
			t.Fatalf("the stale removal left a row: %+v", row)
		}
	}
	// The same for a prepared undo whose row another window undid first.
	row := do(t, e, mustFind(t, e, "github"), actions.Remove)
	first, err := actions.PrepareUndo(e, row.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	undo(t, e, row.ID, false)
	back := readFile(t, path)
	if _, err := first.Apply(e); !errors.Is(err, actions.ErrUndone) {
		t.Fatalf("a second undo applied: %v", err)
	}
	if got := readFile(t, path); got != back {
		t.Fatalf("the second undo wrote the file:\n%s", got)
	}
}

// A row whose copy is gone or damaged reads as ErrNoCopy, never as a
// generic error.
func TestUndoWithoutItsCopy(t *testing.T) {
	for _, damage := range []string{"gone", "damaged"} {
		t.Run(damage, func(t *testing.T) {
			e, path, _ := setup(t, claudeJSON)
			row := do(t, e, mustFind(t, e, "github"), actions.Remove)
			cp := filepath.Join(e.StateDir(), "copies", row.ID)
			var err error
			if damage == "gone" {
				err = os.Remove(cp)
			} else {
				err = os.WriteFile(cp, []byte("{not json"), 0o600)
			}
			if err != nil {
				t.Fatal(err)
			}
			before := readFile(t, path)
			if _, err := actions.PrepareUndo(e, row.ID, false); !errors.Is(err, actions.ErrNoCopy) {
				t.Fatalf("undo without a copy: %v, want ErrNoCopy", err)
			}
			if got := readFile(t, path); got != before {
				t.Fatal("the file changed")
			}
		})
	}
}

// The user added a server of the same name after purrmit took one out: it is listed once (the
// live one), and the undo asks before replacing it.
func TestUndoAsksWhenTheNameIsTakenAgain(t *testing.T) {
	e, path, _ := setup(t, claudeJSON)
	row := do(t, e, mustFind(t, e, "github"), actions.Off)
	again := strings.Replace(readFile(t, path), `"docs": {`, `"github": {"command": "gh-mcp"},
    "docs": {`, 1)
	if err := os.WriteFile(path, []byte(again), 0o600); err != nil {
		t.Fatal(err)
	}
	live := mustFind(t, e, "github")
	if live.State != model.StateEnabled || live.Launch.Command != "gh-mcp" {
		t.Fatalf("listed %+v", live)
	}
	if _, err := actions.PrepareUndo(e, row.ID, false); !errors.Is(err, actions.ErrConflict) {
		t.Fatalf("undo over a new entry: %v", err)
	}
	undo(t, e, row.ID, true)
	if got := mustFind(t, e, "github"); got.Launch.Command != "npx" {
		t.Fatalf("the copy did not replace the new entry: %+v", got.Launch)
	}
}

// A file changed between the plan and the write, or protected from writing: nothing is written,
// and no row nor copy is left behind.
func TestFailedWriteLeavesNothing(t *testing.T) {
	for _, tc := range []struct {
		name   string
		break_ func(t *testing.T, path string)
		want   error
	}{
		{"changed", func(t *testing.T, path string) {
			if err := os.WriteFile(path, []byte(claudeJSON+" "), 0o600); err != nil {
				t.Fatal(err)
			}
		}, writer.ErrChanged},
		{"read-only", func(t *testing.T, path string) {
			if err := os.Chmod(path, 0o400); err != nil {
				t.Fatal(err)
			}
		}, writer.ErrProtected},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, path, _ := setup(t, claudeJSON)
			c, err := actions.Prepare(e, mustFind(t, e, "github"), actions.Off)
			if err != nil {
				t.Fatal(err)
			}
			tc.break_(t, path)
			want := readFile(t, path)
			if _, err := c.Apply(e); !errors.Is(err, tc.want) {
				t.Fatalf("apply: %v, want %v", err, tc.want)
			}
			if got := readFile(t, path); got != want {
				t.Fatalf("the file was written")
			}
			if rows := history(t, e); len(rows) != 0 {
				t.Fatalf("history %+v", rows)
			}
			if left := copiesLeft(t, e); len(left) != 0 {
				t.Fatalf("copies left %v", left)
			}
		})
	}
}

// The entry left the file after the scan: nothing to take out.
func TestGoneSinceTheScan(t *testing.T) {
	e, path, _ := setup(t, claudeJSON)
	ext := mustFind(t, e, "github")
	if err := os.WriteFile(path, []byte(`{"mcpServers": {}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := actions.Prepare(e, ext, actions.Off); !errors.Is(err, actions.ErrGone) {
		t.Fatalf("prepare: %v", err)
	}
}

// A copy does not create the app's main file when it is gone.
func TestUndoIntoAMissingFile(t *testing.T) {
	e, path, _ := setup(t, claudeJSON)
	row := do(t, e, mustFind(t, e, "github"), actions.Off)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := actions.PrepareUndo(e, row.ID, false); !errors.Is(err, actions.ErrNoFile) {
		t.Fatalf("undo: %v", err)
	}
}

// Two keys that read as one name are not guessed between.
func TestAmbiguousName(t *testing.T) {
	e, _, _ := setup(t, `{"mcpServers": {"a\u0007b": {"command": "x"}, "a\u0008b": {"command": "y"}}}`)
	var ext *model.Extension
	for _, app := range inventory.Load(e).Apps {
		for i := range app.Extensions {
			if app.Spec.ID == "claude-code" {
				ext = &app.Extensions[i]
			}
		}
	}
	if ext == nil {
		t.Skip("discovery lists neither")
	}
	if _, err := actions.Prepare(e, ext, actions.Off); !errors.Is(err, writer.ErrUnsafe) {
		t.Fatalf("prepare: %v", err)
	}
}

// Only records with a supported action are offered.
func TestNotOffered(t *testing.T) {
	e, _, _ := setup(t, claudeJSON)
	user := mustFind(t, e, "github")
	hook := *user
	hook.Kind = model.KindHook
	if got := actions.Offered(e, &hook); got != nil {
		t.Fatalf("offered %v", got)
	}
	if _, err := actions.Prepare(e, &hook, actions.Off); !errors.Is(err, actions.ErrNotOffered) {
		t.Fatalf("prepare: %v", err)
	}
	if _, err := actions.Prepare(e, user, actions.On); !errors.Is(err, actions.ErrNotOffered) {
		t.Fatalf("turn on a live entry: %v", err)
	}
	for _, change := range []func(*model.Extension){
		func(x *model.Extension) { x.Scope = model.ScopeManaged },
		func(x *model.Extension) { x.Parent = "claude-code|plugin|p" },
		func(x *model.Extension) { x.Synced = &model.SyncedInfo{} },
	} {
		other := *user
		change(&other)
		if got := actions.Offered(e, &other); got != nil {
			t.Fatalf("offered on %+v: %v", other, got)
		}
	}
}

// A server of a project's local scope: off, listed as turned off in its project, on.
func TestLocalServerRoundTrip(t *testing.T) {
	e, path, orig := setup(t, claudeJSON)
	before := find(t, e, "db", model.ScopeLocal)
	if before == nil {
		t.Fatal("the local server is not listed")
	}
	row := do(t, e, before, actions.Off)
	if got := readFile(t, path); strings.Contains(got, "db-mcp") || !strings.Contains(got, `"mcpServers": {}`) {
		t.Fatalf("not taken out:\n%s", got)
	}
	off := find(t, e, "db", model.ScopeLocal)
	if off == nil || off.State != model.StateDisabledByPurrmit || off.ID != before.ID || off.Project != before.Project || off.TakenOut != row.ID {
		t.Fatalf("turned off record %+v (was %+v)", off, before)
	}
	do(t, e, off, actions.On)
	if got := readFile(t, path); got != orig {
		t.Fatalf("the file is not what it was:\n%s", got)
	}
}

// The app wrote the project under two spellings and the server is under both: not guessed.
func TestLocalServerUnderTwoSpellings(t *testing.T) {
	twice := strings.Replace(claudeJSON, `"projects": {`, `"projects": {
    "HOME/work/app/": {"mcpServers": {"db": {"command": "db-mcp"}}},`, 1)
	e, _, _ := setup(t, twice)
	var ext *model.Extension
	for _, app := range inventory.Load(e).Apps {
		for i := range app.Extensions {
			if x := &app.Extensions[i]; app.Spec.ID == "claude-code" && x.Name == "db" {
				ext = x
			}
		}
	}
	if ext == nil {
		t.Fatal("not listed")
	}
	if _, err := actions.Prepare(e, ext, actions.Off); !errors.Is(err, writer.ErrUnsafe) {
		t.Fatalf("prepare: %v", err)
	}
}

// The state files of two real machines (tests/fixtures/real, scrubbed), each with a server of
// the user's scope written in at its end the way `claude mcp add` does: turning it off and on
// leaves every other byte of a five-thousand-line file as it was.
func TestRealStateFiles(t *testing.T) {
	for _, set := range []string{"macos", "windows"} {
		t.Run(set, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(envtest.RepoRoot(t), "tests", "fixtures", "real", set, "home", ".claude.json"))
			if err != nil {
				t.Fatal(err)
			}
			text := strings.TrimRight(string(data), "\n")
			if !strings.HasSuffix(text, "}") || strings.Contains(text, "\r") {
				t.Fatalf("unexpected shape of the sample")
			}
			server := ",\n  \"mcpServers\": {\n    \"github\": {\n      \"type\": \"stdio\",\n      \"command\": \"npx\",\n      \"args\": [\"-y\", \"@modelcontextprotocol/server-github\"],\n      \"env\": {\"GITHUB_TOKEN\": \"FIXTURE-SECRET-3\"}\n    }\n  }\n}\n"
			e, path, orig := setup(t, strings.TrimRight(text[:len(text)-1], " \n")+server)
			before := mustFind(t, e, "github")
			row := do(t, e, before, actions.Off)
			mid := readFile(t, path)
			if strings.Contains(mid, "server-github") || !strings.Contains(mid, `"mcpServers": {`) {
				t.Fatalf("not taken out")
			}
			if off := mustFind(t, e, "github"); off.State != model.StateDisabledByPurrmit || off.TakenOut != row.ID {
				t.Fatalf("turned off record %+v", off)
			}
			do(t, e, mustFind(t, e, "github"), actions.On)
			if got := readFile(t, path); got != orig {
				t.Fatalf("the file is not what it was")
			}
		})
	}
}

// projectFile writes a file of the project HOME/work/app (listed in claudeJSON).
func projectFile(t *testing.T, e *env.Env, rel, content string) string {
	t.Helper()
	path := filepath.Join(e.Home, "work", "app", filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

const mcpJSON = "{\n  \"mcpServers\": {\n    \"team-db\": {\"command\": \"team-db-mcp\"}\n  }\n}\n"

// A server of the team's .mcp.json is turned off for this user alone: .mcp.json stays as it is,
// the project's settings.local.json (created when missing) rejects it; «Повернути» and
// «Увімкнути» take the rejection out again.
func TestProjectServerTurnedOffForMeAlone(t *testing.T) {
	for _, tc := range []struct{ name, local, byHand string }{
		{"no local settings", "", "{\"disabledMcpjsonServers\": [\"team-db\"]}\n"},
		{"local settings with a list", "{\n  \"disabledMcpjsonServers\": [\"other\"],\n  \"enabledMcpjsonServers\": [\"team-db\"]\n}\n",
			"{\n  \"disabledMcpjsonServers\": [\"other\", \"team-db\"],\n  \"enabledMcpjsonServers\": [\"team-db\"]\n}\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, _, _ := setup(t, claudeJSON)
			mcp := projectFile(t, e, ".mcp.json", mcpJSON)
			local := filepath.Join(e.Home, "work", "app", ".claude", "settings.local.json")
			if tc.local != "" {
				projectFile(t, e, ".claude/settings.local.json", tc.local)
			}
			ext := find(t, e, "team-db", model.ScopeProject)
			if ext == nil {
				t.Fatal("not listed")
			}
			wantOffered := []actions.Action{actions.Off}
			if got := actions.Offered(e, ext); !slices.Equal(got, wantOffered) {
				t.Fatalf("offered %v", got)
			}
			row := do(t, e, ext, actions.Off)
			if row.How != store.HowRule || row.Action != store.ActionOff {
				t.Fatalf("row %+v", row)
			}
			if got := readFile(t, mcp); got != mcpJSON {
				t.Fatalf(".mcp.json changed:\n%s", got)
			}
			off := find(t, e, "team-db", model.ScopeProject)
			if off.State != model.StateDisabled || !slices.Equal(actions.Offered(e, off), []actions.Action{actions.On}) {
				t.Fatalf("turned off: %v, offered %v", off.State, actions.Offered(e, off))
			}
			undo(t, e, row.ID, false)
			after, err := os.ReadFile(local)
			switch {
			case tc.local == "" && (err != nil || !sameTree(parse(t, string(after)), parse(t, `{}`))):
				t.Fatalf("undo left %q %v", after, err)
			case tc.local != "" && string(after) != tc.local:
				t.Fatalf("undo left:\n%s", after)
			}
			if got := find(t, e, "team-db", model.ScopeProject); got.State != ext.State {
				t.Fatalf("state after undo %v, was %v", got.State, ext.State)
			}

			// «Увімкнути» of what purrmit turned off is the undo of that turn-off: no
			// row of its own, the list as it was (no empty list left).
			offRow := do(t, e, find(t, e, "team-db", model.ScopeProject), actions.Off)
			if on := do(t, e, find(t, e, "team-db", model.ScopeProject), actions.On); on.ID != "" {
				t.Fatalf("turning on what purrmit turned off made a row: %+v", on)
			}
			if after, err := os.ReadFile(local); tc.local != "" && string(after) != tc.local || tc.local == "" && (err != nil || !sameTree(parse(t, string(after)), parse(t, `{}`))) {
				t.Fatalf("turning on left %q %v", after, err)
			}
			for _, r := range history(t, e) {
				if r.ID == offRow.ID && r.State != store.StateUndone {
					t.Fatalf("the turn-off is %q, want undone", r.State)
				}
			}

			// Turned off by hand in the same list: «Увімкнути» takes it out, «Повернути» puts it back.
			if err := os.WriteFile(local, []byte(tc.byHand), 0o600); err != nil {
				t.Fatal(err)
			}
			onRow := do(t, e, find(t, e, "team-db", model.ScopeProject), actions.On)
			if got := find(t, e, "team-db", model.ScopeProject); got.State != ext.State {
				t.Fatalf("turned on: %v", got.State)
			}
			undo(t, e, onRow.ID, false)
			if got := find(t, e, "team-db", model.ScopeProject); got.State != model.StateDisabled {
				t.Fatalf("undo of the turn-on: %v", got.State)
			}
		})
	}
}

// Rejected in the team's settings.json too: «Увімкнути» here would change nothing, so it is not done.
func TestProjectServerRejectedByTheTeam(t *testing.T) {
	e, _, _ := setup(t, claudeJSON)
	projectFile(t, e, ".mcp.json", mcpJSON)
	projectFile(t, e, ".claude/settings.json", `{"disabledMcpjsonServers": ["team-db"]}`)
	projectFile(t, e, ".claude/settings.local.json", `{"disabledMcpjsonServers": ["team-db"]}`)
	ext := find(t, e, "team-db", model.ScopeProject)
	if _, err := actions.Prepare(e, ext, actions.On); !errors.Is(err, actions.ErrNotOffered) {
		t.Fatalf("prepare: %v", err)
	}
	if slices.Contains(actions.Offered(e, ext), actions.Remove) {
		t.Fatal("«Прибрати» offered for a team file")
	}
}

// plugin returns the Claude Code plugin record with the given short name from a fresh scan.
func plugin(t *testing.T, e *env.Env, name string) *model.Extension {
	t.Helper()
	for _, app := range inventory.Load(e).Apps {
		for i := range app.Extensions {
			if x := &app.Extensions[i]; app.Spec.ID == "claude-code" && x.Kind == model.KindPlugin && x.Name == name {
				return x
			}
		}
	}
	t.Fatalf("plugin %s is not listed", name)
	return nil
}

// Plugins can only be switched. The user's settings.json holds the user-level switch.
// When the team's settings.json decides, the switch goes into the project's personal
// settings.local.json, which takes precedence. purrmit never writes the team's file.
func TestPluginSwitch(t *testing.T) {
	e := envtest.Home(t, "claude-code-plugin")
	user := filepath.Join(e.Home, ".claude", "settings.json")
	team := filepath.Join(e.Home, "work", "app", ".claude", "settings.json")
	local := filepath.Join(e.Home, "work", "app", ".claude", "settings.local.json")
	userText, teamText := readFile(t, user), readFile(t, team)

	deploy := plugin(t, e, "deploy-tools")
	if got := actions.Offered(e, deploy); !slices.Equal(got, []actions.Action{actions.Off}) {
		t.Fatalf("offered %v", got)
	}
	row := do(t, e, deploy, actions.Off)
	if row.How != store.HowSwitch || !strings.Contains(readFile(t, user), `"deploy-tools@acme-tools": false`) {
		t.Fatalf("row %+v, file:\n%s", row, readFile(t, user))
	}
	if got := plugin(t, e, "deploy-tools"); got.State != model.StateDisabled || !slices.Equal(actions.Offered(e, got), []actions.Action{actions.On}) {
		t.Fatalf("turned off: %v", got.State)
	}
	undo(t, e, row.ID, false)
	if got := readFile(t, user); got != userText {
		t.Fatalf("undo:\n%s", got)
	}

	sleeper := plugin(t, e, "sleeper")
	if sleeper.State != model.StateDisabled {
		t.Fatalf("sleeper %v", sleeper.State)
	}
	row = do(t, e, sleeper, actions.On)
	if row.Action != store.ActionOn || plugin(t, e, "sleeper").State != model.StateEnabled {
		t.Fatalf("turned on: %+v", row)
	}
	undo(t, e, row.ID, false)
	if got := readFile(t, user); got != userText {
		t.Fatalf("undo:\n%s", got)
	}

	formatter := plugin(t, e, "formatter")
	if formatter.State != model.StateEnabled {
		t.Fatalf("formatter %v", formatter.State)
	}
	row = do(t, e, formatter, actions.Off)
	if got := plugin(t, e, "formatter").State; got != model.StateDisabled {
		t.Fatalf("formatter after off: %v", got)
	}
	if readFile(t, team) != teamText || readFile(t, user) != userText {
		t.Fatal("the team's or the user's settings changed")
	}
	if info, err := os.Stat(local); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("local settings: %v %v", info, err)
	}
	undo(t, e, row.ID, false)
	if got := plugin(t, e, "formatter").State; got != model.StateEnabled {
		t.Fatalf("formatter after undo: %v", got)
	}
	if !sameTree(parse(t, readFile(t, local)), parse(t, `{}`)) {
		t.Fatalf("local settings after undo:\n%s", readFile(t, local))
	}
}
