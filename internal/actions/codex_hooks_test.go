package actions_test

import (
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/actions"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/writer"
)

const fixtureHookHash = `trusted_hash = "sha256:test"` + "\n"

func hookStateTable(key, body string) string {
	return "[hooks.state." + strconv.Quote(key) + "]\n" + body
}

func TestCodexHookMixedSwitchTables(t *testing.T) {
	e := envtest.Home(t, "codex-hooks", envtest.OS("windows"))
	file := codexUserConfig(e)
	src := filepath.ToSlash(filepath.Join(e.Home, ".codex", "hooks.json"))
	back := strings.ReplaceAll(src, "/", `\`)
	existing := src + ":session_start:0:0"
	alternate := back + ":session_start:0:0"
	hashOnly := src + ":pre_tool_use:0:0"
	created := src + ":stop:0:0"
	// The file has keys in both spellings, so a new key is written in both.
	createdBack := back + ":stop:0:0"
	original := hookStateTable(existing, "enabled = true # keep\n"+fixtureHookHash) +
		hookStateTable(alternate, "enabled = true\n"+fixtureHookHash) +
		hookStateTable(hashOnly, fixtureHookHash)
	original = "\xef\xbb\xbf" + strings.ReplaceAll(original, "\n", "\r\n")
	codexWrite(t, e, file, original)
	ext := codexRecord(t, e, "notes-sync", model.ScopeUser)
	codexOffered(t, e, ext, actions.Off)
	off := do(t, e, ext, actions.Off)
	disabled := codexByID(e, ext.ID)
	if disabled == nil || disabled.State != model.StateDisabled || off.How != store.HowSwitch {
		t.Fatal("Off did not preserve identity or record the switch")
	}
	if len(history(t, e)) != 1 || len(copiesLeft(t, e)) != 1 {
		t.Fatal("the program's handlers must share one row and one copy")
	}
	offBytes := readFile(t, file)
	states := codexToml(t, offBytes).Path("hooks", "state")
	for _, key := range []string{existing, alternate, hashOnly, created, createdBack} {
		entry := states.Get(key)
		if value := entry.Get("enabled"); value == nil || value.Bool {
			t.Fatalf("Off missed a spelling or handler: %s", key)
		}
		if _, ok := entry.Get("trusted_hash").Str(); ok != (key != created && key != createdBack) {
			t.Fatal("Off changed trust")
		}
	}
	codexOffered(t, e, disabled, actions.On)
	// «Увімкнути» undoes purrmit's own turn-off without adding a history row.
	if on := do(t, e, disabled, actions.On); on.ID != "" {
		t.Fatalf("On made a row of its own: %+v", on)
	}
	if !sameTree(codexToml(t, original), codexToml(t, readFile(t, file))) {
		t.Fatal("undo of Off did not restore missing keys and tables")
	}
	// Turned off by hand (the same bytes, no row of purrmit's): «Увімкнути» is a switch of its own.
	codexWrite(t, e, file, offBytes)
	codexRoundTrip(t, e, file, codexByID(e, ext.ID), actions.On, store.HowSwitch, "")
	if readFile(t, file) != offBytes {
		t.Fatal("undo of On changed bytes outside the original switches")
	}
	if srcBytes := readFile(t, src); !strings.Contains(srcBytes, "notes-sync.cmd") {
		t.Fatal("hook source changed")
	}
}

func TestCodexHookProjectPersonalState(t *testing.T) {
	for _, goos := range []string{"linux", "darwin", "windows"} {
		t.Run(goos, func(t *testing.T) {
			e := envtest.Home(t, "codex-hooks", envtest.OS(goos), envtest.InProject("work"))
			user := codexUserConfig(e)
			project := filepath.Join(e.Cwd, ".codex", "config.toml")
			key := filepath.ToSlash(project) + ":stop:0:0"
			// Reuse the inline Stop example, including an opposing project state entry.
			inline := strings.Split(readFile(t, user), "# Every hook")[0]
			projectBytes := inline + hookStateTable(key, "enabled = false\n")
			codexWrite(t, e, project, projectBytes)
			trust := "[projects." + strconv.Quote(filepath.ToSlash(e.Cwd)) + "]\ntrust_level = \"trusted\"\n"
			codexWrite(t, e, user, trust+hookStateTable(key, fixtureHookHash))
			ext := codexRecord(t, e, "Stop", model.ScopeProject)
			if ext.State != model.StateEnabled {
				t.Fatal("project hook state must come from the user config")
			}
			codexRoundTrip(t, e, user, ext, actions.Off, store.HowSwitch, "")
			if readFile(t, project) != projectBytes {
				t.Fatal("project settings were changed")
			}
			codexWrite(t, e, user, strings.Replace(trust, "\"trusted\"", "\"untrusted\"", 1))
			if _, err := actions.Prepare(e, ext, actions.Off); !errors.Is(err, actions.ErrGone) {
				t.Fatalf("stale trusted project hook: %v", err)
			}
		})
	}
}

func TestCodexHookNewTablesAndReview(t *testing.T) {
	e := envtest.Home(t, "codex-hooks")
	file := codexUserConfig(e)
	original := "[features]\nhooks = true\n"
	codexWrite(t, e, file, original)
	ext := codexRecord(t, e, "guardian", model.ScopeUser)
	if ext.State != model.StateNotApproved {
		t.Fatal("fixture guardian should await review")
	}
	codexOffered(t, e, ext, actions.Off)
	row := do(t, e, ext, actions.Off)
	if count := len(codexToml(t, readFile(t, file)).Path("hooks", "state").Members); count != 3 {
		t.Fatalf("created %d tables for three handlers", count)
	}
	disabled := codexByID(e, ext.ID)
	codexOffered(t, e, disabled, actions.On)
	if on := do(t, e, disabled, actions.On); on.ID != "" {
		t.Fatalf("On of purrmit's own turn-off made a row: %+v", on)
	}
	if back := codexByID(e, ext.ID); back == nil || back.State != model.StateNotApproved {
		t.Fatal("On must leave the review to Codex")
	}
	if !sameTree(codexToml(t, original), codexToml(t, readFile(t, file))) {
		t.Fatal("On left state tables behind")
	}
	if _, err := actions.PrepareUndo(e, row.ID, false); !errors.Is(err, actions.ErrUndone) {
		t.Fatalf("the turn-off is not marked undone: %v", err)
	}
	codexWrite(t, e, file, "[features]\nhooks = false\n")
	codexOffered(t, e, codexByID(e, ext.ID))
}

func TestCodexHookUndoConflictAndAlreadyBack(t *testing.T) {
	for _, alreadyBack := range []bool{false, true} {
		t.Run(strconv.FormatBool(alreadyBack), func(t *testing.T) {
			e := envtest.Home(t, "codex-hooks")
			file := codexUserConfig(e)
			original := readFile(t, file)
			ext := codexRecord(t, e, "guardian", model.ScopeUser)
			row := do(t, e, ext, actions.Off)
			changed := original
			if !alreadyBack {
				// One handler has a new trust value. Conflicts are detected across all switches.
				changed = strings.Replace(readFile(t, file), "enabled = false\ntrusted_hash", "enabled = false\n# user edit\ntrusted_hash", 1)
				changed = strings.Replace(changed, "enabled = false\n# user edit\ntrusted_hash = \"sha256:", "enabled = false\n# user edit\ntrusted_hash = \"sha256:123", 1)
			}
			codexWrite(t, e, file, changed)
			if !alreadyBack {
				if _, err := actions.PrepareUndo(e, row.ID, false); !errors.Is(err, actions.ErrConflict) {
					t.Fatalf("changed switch table: %v", err)
				}
				undo(t, e, row.ID, true)
				want := strings.Replace(changed, "enabled = false\n", "enabled = true\n", 3)
				if readFile(t, file) != want {
					t.Fatal("replacement must restore switches and preserve the user's other edits")
				}
			} else {
				change, err := actions.PrepareUndo(e, row.ID, false)
				if err != nil || change.Restart() {
					t.Fatalf("already back should prepare without a file write: %v", err)
				}
				if _, err := change.Apply(e); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestCodexHookSourceChangedAfterPrepare(t *testing.T) {
	e := envtest.Home(t, "codex-hooks")
	file := codexUserConfig(e)
	original := readFile(t, file)
	ext := codexRecord(t, e, "guardian", model.ScopeUser)
	change, err := actions.Prepare(e, ext, actions.Off)
	if err != nil {
		t.Fatal(err)
	}
	codexWrite(t, e, ext.File, readFile(t, ext.File)+"\n")
	if _, err := change.Apply(e); !errors.Is(err, writer.ErrChanged) {
		t.Fatalf("source changed after Prepare: %v", err)
	}
	if len(history(t, e)) != 0 || readFile(t, file) != original {
		t.Fatal("stale action changed state")
	}
}

func TestCodexHookWindowsOverrideKeepsSourceIndexes(t *testing.T) {
	e := envtest.Home(t, "codex-hooks", envtest.OS("windows"))
	file := codexUserConfig(e)
	src := filepath.Join(e.Home, ".codex", "hooks.json")
	original := readFile(t, src)
	// Put a skipped handler before bash-audit and give bash-audit a Windows command.
	// Its state key must use the command's position in the file, including that skipped slot.
	edited := strings.Replace(original, `"command": "~/tools/bash-audit.sh",`, `"command": "~/tools/bash-audit.sh", "commandWindows": "~/tools/audit-win.cmd",`, 1)
	edited = strings.Replace(edited, `"matcher": "Bash",
        "hooks": [`, `"matcher": "Bash",
        "hooks": [
          {"type": "prompt", "prompt": "Is this fine?"},`, 1)
	codexWrite(t, e, src, edited)
	back := strings.ReplaceAll(filepath.ToSlash(src), "/", `\`)
	config := hookStateTable(back+":session_start:0:0", fixtureHookHash)
	codexWrite(t, e, file, config)
	ext := codexRecord(t, e, "audit-win", model.ScopeUser)
	row := do(t, e, ext, actions.Off)
	states := codexToml(t, readFile(t, file)).Path("hooks", "state")
	if states.Get(back+":pre_tool_use:2:1").Get("enabled") == nil || len(states.Members) != 2 {
		t.Fatal("created the wrong key for the Windows program")
	}
	undo(t, e, row.ID, false)
	if !sameTree(codexToml(t, config), codexToml(t, readFile(t, file))) {
		t.Fatal("undo left a state entry")
	}
}
