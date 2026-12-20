package actions_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/actions"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
)

// hookSettings has the program /opt/guard.sh in a group shared with another handler
// (PreToolUse, Bash), in a group of its own next to another group (PreToolUse, Write), alone in
// an event (Stop), and two `echo` lines that both fall back to the name of their event, so they
// are shown as "PreToolUse" and "PreToolUse #2".
const hookSettings = `{
  "model": "opus",
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "Bash",
        "hooks": [
          { "type": "command", "command": "/opt/guard.sh bash", "timeout": 5 },
          { "type": "command", "command": "/usr/bin/logger bash" }
        ]
      },
      {
        "matcher": "Write",
        "hooks": [
          { "type": "command", "command": "/opt/guard.sh write" }
        ]
      },
      {
        "matcher": "Edit",
        "hooks": [
          { "type": "command", "command": "echo first" }
        ]
      },
      { "matcher": "Read", "hooks": [ { "type": "command", "command": "echo second" } ] }
    ],
    "Stop": [
      { "hooks": [ { "type": "command", "command": "/opt/guard.sh stop" } ] }
    ]
  }
}
`

// The guard's handlers after the take-out: the shared group keeps the logger, the Write group
// goes, the Stop event goes; nothing else changes by a byte.
const hookSettingsWithoutGuard = `{
  "model": "opus",
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "Bash",
        "hooks": [
          { "type": "command", "command": "/usr/bin/logger bash" }
        ]
      },
      {
        "matcher": "Edit",
        "hooks": [
          { "type": "command", "command": "echo first" }
        ]
      },
      { "matcher": "Read", "hooks": [ { "type": "command", "command": "echo second" } ] }
    ]
  }
}
`

func hookHome(t *testing.T, settings string, opts ...envtest.Option) (*env.Env, string) {
	t.Helper()
	e := envtest.Home(t, "", opts...)
	if err := os.WriteFile(filepath.Join(e.Home, ".claude.json"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(e.Home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	return e, path
}

func hookRecords(t *testing.T, e *env.Env) map[string]*model.Extension {
	t.Helper()
	out := map[string]*model.Extension{}
	for _, app := range loadApps(e) {
		for i := range app.Extensions {
			if x := &app.Extensions[i]; x.Client == "claude-code" && x.Kind == model.KindHook {
				out[x.Name] = x
			}
		}
	}
	return out
}

func TestHookTakeOutAndBack(t *testing.T) {
	for _, tc := range []struct{ name, nl, bom string }{{"lf", "\n", ""}, {"crlf-bom", "\r\n", "\xef\xbb\xbf"}} {
		t.Run(tc.name, func(t *testing.T) {
			conv := func(s string) string { return tc.bom + strings.ReplaceAll(s, "\n", tc.nl) }
			e, path := hookHome(t, conv(hookSettings))
			before := hookRecords(t, e)
			guard := before["guard"]
			if guard == nil || len(guard.Events) != 3 {
				t.Fatalf("guard: %+v", guard)
			}
			if got := actions.Offered(e, guard); !slices.Equal(got, []actions.Action{actions.Off, actions.Remove}) {
				t.Fatalf("offered %v", got)
			}
			row := do(t, e, guard, actions.Off)
			if got := readFile(t, path); got != conv(hookSettingsWithoutGuard) {
				t.Fatalf("after the take-out:\n%s", got)
			}
			after := hookRecords(t, e)
			off := after["guard"]
			if off == nil || off.State != model.StateDisabledByPurrmit || off.ID != guard.ID || off.TakenOut != row.ID || len(off.Events) != 3 {
				t.Fatalf("taken out, listed as %+v", off)
			}
			if fmt.Sprint(off.Access) != fmt.Sprint(guard.Access) {
				t.Fatalf("access %v, was %v", off.Access, guard.Access)
			}
			for name, x := range before {
				if name != "guard" && (after[name] == nil || after[name].ID != x.ID) {
					t.Errorf("%s changed: %+v", name, after[name])
				}
			}
			// «Увімкнути»: every handler back, one group each with its matcher and timeout.
			do(t, e, off, actions.On)
			back := hookRecords(t, e)["guard"]
			if back == nil || back.State == model.StateDisabledByPurrmit || back.ID != guard.ID || !sameEventSet(back.Events, guard.Events) {
				t.Fatalf("back as %+v", back)
			}
			doc, err := formats.Parse([]byte(readFile(t, path)), formats.JSON)
			if err != nil {
				t.Fatal(err)
			}
			pre := doc.Root.Path("hooks", "PreToolUse")
			last := pre.Items[len(pre.Items)-1]
			if m, _ := last.Get("matcher").Str(); m != "Write" || len(last.Get("hooks").Items) != 1 {
				t.Fatalf("the Write handler came back as %s", readFile(t, path))
			}
			if bash := pre.Items[len(pre.Items)-2]; bash.Get("hooks").Items[0].Get("timeout").Text != "5" {
				t.Fatalf("the timeout of the Bash handler was lost: %s", readFile(t, path))
			}
			if strings.Contains(readFile(t, path), "\r\n") != (tc.nl == "\r\n") {
				t.Fatalf("line endings changed")
			}
		})
	}
}

func sameEventSet(a, b []model.HookEvent) bool {
	key := func(evs []model.HookEvent) []string {
		var out []string
		for _, ev := range evs {
			out = append(out, fmt.Sprint(ev))
		}
		slices.Sort(out)
		return out
	}
	return slices.Equal(key(a), key(b))
}

// Two programs that share a shown name keep their identities whatever happens to the other:
// taking out the first `echo` does not pass its ID (and what was seen and answered about it) to
// the second, and a hook added before them does not take theirs.
func TestHookIdentityIsTheProgram(t *testing.T) {
	e, path := hookHome(t, hookSettings)
	before := hookRecords(t, e)
	first, second := before["PreToolUse"], before["PreToolUse #2"]
	if first == nil || second == nil || first.ID == second.ID {
		t.Fatalf("records %v", before)
	}
	// The same file with a new echo before both, in the first event.
	added := strings.Replace(hookSettings, `"PreToolUse": [`, `"PreToolUse": [
      { "hooks": [ { "type": "command", "command": "echo new" } ] },`, 1)
	if err := os.WriteFile(path, []byte(added), 0o600); err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, x := range hookRecords(t, e) {
		ids[x.ID] = true
	}
	if !ids[first.ID] || !ids[second.ID] || len(ids) != len(before)+1 {
		t.Fatalf("a hook added before others changed their identities: %v", ids)
	}
	if err := os.WriteFile(path, []byte(hookSettings), 0o600); err != nil {
		t.Fatal(err)
	}
	do(t, e, first, actions.Off)
	rest := recordByID(e, second.ID)
	if rest == nil || rest.State == model.StateDisabledByPurrmit {
		t.Fatalf("the other echo after the take-out: %+v", rest)
	}
	if off := recordByID(e, first.ID); off == nil || off.State != model.StateDisabledByPurrmit || off.Name != "PreToolUse #2" || rest.Name != "PreToolUse" {
		t.Fatalf("the taken-out echo: %+v", off)
	}
}

// The only hook of a file: the hook map goes, and comes back.
func TestHookTakeOutOfTheLastHook(t *testing.T) {
	const one = `{
  "hooks": {
    "Stop": [ { "hooks": [ { "type": "command", "command": "/opt/guard.sh stop" } ] } ]
  },
  "model": "opus"
}
`
	e, path := hookHome(t, one)
	guard := hookRecords(t, e)["guard"]
	row := do(t, e, guard, actions.Remove)
	if got := readFile(t, path); got != "{\n  \"model\": \"opus\"\n}\n" {
		t.Fatalf("after the take-out:\n%s", got)
	}
	if x := hookRecords(t, e)["guard"]; x != nil {
		t.Fatalf("removed, listed as %+v", x)
	}
	undo(t, e, row.ID, false)
	back := hookRecords(t, e)["guard"]
	if back == nil || back.ID != guard.ID || back.State == model.StateDisabledByPurrmit {
		t.Fatalf("back as %+v", back)
	}
}

// The user put the hook back by hand: the undo finds it there and writes nothing. A hook of the
// same program with other handlers is a conflict that «Замінити» does not resolve.
func TestHookUndoWhenTheProgramIsBack(t *testing.T) {
	e, path := hookHome(t, hookSettings)
	guard := hookRecords(t, e)["guard"]
	row := do(t, e, guard, actions.Off)
	other := strings.Replace(hookSettingsWithoutGuard, `"PreToolUse": [`, `"Stop": [ { "hooks": [ { "type": "command", "command": "/opt/guard.sh other" } ] } ],
    "PreToolUse": [`, 1)
	if err := os.WriteFile(path, []byte(other), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, replace := range []bool{false, true} {
		if _, err := actions.PrepareUndo(e, row.ID, replace); !errors.Is(err, actions.ErrConflict) {
			t.Fatalf("replace %v: %v", replace, err)
		}
	}
	if err := os.WriteFile(path, []byte(hookSettings), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := actions.PrepareUndo(e, row.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if c.Restart() {
		t.Fatal("an undo of a hook already back writes")
	}
	if _, err := c.Apply(e); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, path); got != hookSettings {
		t.Fatalf("the file changed:\n%s", got)
	}
	h, err := store.LoadHistory(e)
	if err != nil || h.Rows[0].State != store.StateUndone {
		t.Fatalf("history %+v %v", h, err)
	}
}

// A file with more handlers than discovery reads: the program may have more handlers than the
// record shows, so nothing is offered.
func TestHookOfACappedFileNotOffered(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{"hooks": {"Stop": [{"hooks": [{"type": "command", "command": "/opt/guard.sh"}`)
	for i := range 5000 {
		fmt.Fprintf(&b, `, {"type": "command", "command": "/opt/x%d.sh"}`, i)
	}
	b.WriteString("]}]}}\n")
	e, _ := hookHome(t, b.String())
	guard := hookRecords(t, e)["guard"]
	if guard == nil {
		t.Fatal("guard is not listed")
	}
	if got := actions.Offered(e, guard); len(got) != 0 {
		t.Fatalf("offered %v", got)
	}
}

func loadApps(e *env.Env) []clients.AppResult { return inventory.Load(e).Apps }

// Every hook of the user's settings of two real machines (scrubbed samples): taken out, listed as
// turned off with its identity, put back; the file then runs the same hooks as before.
func TestHookRoundTripOnRealSamples(t *testing.T) {
	for _, tc := range []struct{ set, goos string }{
		{"macos", "darwin"},
		{"windows", "windows"},
	} {
		t.Run(tc.set, func(t *testing.T) {
			src := filepath.Join(envtest.RepoRoot(t), "tests", "fixtures", "real", tc.set, "home", ".claude", "settings.json")
			original, err := os.ReadFile(src)
			if err != nil {
				t.Fatal(err)
			}
			e, path := hookHome(t, string(original), envtest.OS(tc.goos))
			tried := 0
			for _, x := range hookRecords(t, e) {
				if x.Scope != model.ScopeUser || x.Parent != "" {
					continue
				}
				tried++
				t.Run(x.Name, func(t *testing.T) {
					if err := os.WriteFile(path, original, 0o600); err != nil {
						t.Fatal(err)
					}
					row := do(t, e, x, actions.Off)
					if off := recordByID(e, x.ID); off == nil || off.State != model.StateDisabledByPurrmit || len(off.Events) != len(x.Events) {
						t.Fatalf("taken out, listed as %+v", off)
					}
					undo(t, e, row.ID, false)
					sameFiles(t, "after undo", map[string][]byte{path: original}, map[string][]byte{path: []byte(readFile(t, path))})
					if back := recordByID(e, x.ID); back == nil || back.State != x.State {
						t.Fatalf("back as %+v", back)
					}
				})
			}
			if tried == 0 {
				t.Fatal("the sample has no hooks of the user's settings")
			}
		})
	}
}
