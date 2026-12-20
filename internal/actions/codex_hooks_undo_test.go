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
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/writer"
)

// swapPreToolUse swaps the guardian and bash-audit groups of PreToolUse in the fixture's
// hooks.json: the state key pre_tool_use:2:0 then names guardian, not bash-audit.
func swapPreToolUse(t *testing.T, e *env.Env, src string) {
	t.Helper()
	var doc map[string]map[string][]any
	if err := json.Unmarshal([]byte(readFile(t, src)), &doc); err != nil {
		t.Fatal(err)
	}
	groups := doc["hooks"]["PreToolUse"]
	groups[1], groups[2] = groups[2], groups[1]
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	codexWrite(t, e, src, string(data))
}

// A hooks.state key is a position in its source. When the handlers were reordered after
// purrmit switched one off, the unchanged state table would make the undo switch another
// handler: the undo is a conflict, also with «Замінити», and writes nothing.
func TestCodexHookUndoAfterHandlersReordered(t *testing.T) {
	e := envtest.Home(t, "codex-hooks")
	file := codexUserConfig(e)
	src := filepath.Join(e.Home, ".codex", "hooks.json")
	original := readFile(t, src)
	ext := codexRecord(t, e, "bash-audit", model.ScopeUser)
	row := do(t, e, ext, actions.Off)
	off := readFile(t, file)
	swapPreToolUse(t, e, src)
	swapped := readFile(t, src)
	for _, replace := range []bool{false, true} {
		if _, err := actions.PrepareUndo(e, row.ID, replace); !errors.Is(err, actions.ErrConflict) {
			t.Fatalf("undo after the handlers moved (replace %v): %v", replace, err)
		}
	}
	if readFile(t, file) != off || readFile(t, src) != swapped || history(t, e)[0].State != store.StateDone {
		t.Fatal("a refused undo changed something")
	}
	// The handlers back in their places: the undo goes through.
	codexWrite(t, e, src, original)
	undo(t, e, row.ID, false)
	if back := codexByID(e, ext.ID); back == nil || back.State != ext.State {
		t.Fatal("bash-audit did not come back")
	}
}

// The check holds at Apply too: the source changing between PrepareUndo and Apply writes nothing.
func TestCodexHookUndoSourceChangedAfterPrepare(t *testing.T) {
	e := envtest.Home(t, "codex-hooks")
	file := codexUserConfig(e)
	src := filepath.Join(e.Home, ".codex", "hooks.json")
	row := do(t, e, codexRecord(t, e, "bash-audit", model.ScopeUser), actions.Off)
	off := readFile(t, file)
	change, err := actions.PrepareUndo(e, row.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	swapPreToolUse(t, e, src)
	if _, err := change.Apply(e); !errors.Is(err, writer.ErrChanged) {
		t.Fatalf("source changed after PrepareUndo: %v", err)
	}
	if readFile(t, file) != off || history(t, e)[0].State != store.StateDone {
		t.Fatal("a stale undo changed something")
	}
}

// The same for an inline [hooks] table of config.toml, the file the switch is written in.
func TestCodexInlineHookUndoAfterHandlersReordered(t *testing.T) {
	e := envtest.Home(t, "codex-hooks")
	file := codexUserConfig(e)
	group := func(cmd string) string {
		return "[[hooks.Stop]]\nmatcher = \"*\"\n\n[[hooks.Stop.hooks]]\ntype = \"command\"\ncommand = \"" + cmd + "\"\n\n"
	}
	head := "[features]\nhooks = true\n\n"
	codexWrite(t, e, file, head+group("~/tools/first.sh")+group("~/tools/second.sh"))
	ext := codexRecord(t, e, "first", model.ScopeUser)
	row := do(t, e, ext, actions.Off)
	off := readFile(t, file)
	state := off[strings.Index(off, "[hooks.state."):]
	codexWrite(t, e, file, head+group("~/tools/second.sh")+group("~/tools/first.sh")+state)
	moved := readFile(t, file)
	for _, replace := range []bool{false, true} {
		if _, err := actions.PrepareUndo(e, row.ID, replace); !errors.Is(err, actions.ErrConflict) {
			t.Fatalf("undo after the inline handlers moved (replace %v): %v", replace, err)
		}
	}
	if readFile(t, file) != moved {
		t.Fatal("a refused undo changed the file")
	}
	codexWrite(t, e, file, off)
	undo(t, e, row.ID, false)
	if back := codexByID(e, ext.ID); back == nil || back.State != ext.State {
		t.Fatal("first did not come back")
	}
}

// A copy written before fingerprints were kept (no "handler", no "hook_source") is undone by its
// state tables alone, as before.
func TestCodexHookUndoOfAnOlderCopy(t *testing.T) {
	e := envtest.Home(t, "codex-hooks")
	file := codexUserConfig(e)
	original := readFile(t, file)
	row := do(t, e, codexRecord(t, e, "bash-audit", model.ScopeUser), actions.Off)
	path := filepath.Join(e.StateDir(), "copies", row.ID)
	var u map[string]any
	if err := json.Unmarshal([]byte(readFile(t, path)), &u); err != nil {
		t.Fatal(err)
	}
	if u["hook_source"] == nil {
		t.Fatal("the copy keeps no hook source")
	}
	delete(u, "hook_source")
	for _, st := range u["hook_switches"].([]any) {
		if st.(map[string]any)["handler"] == nil {
			t.Fatal("the copy keeps no fingerprint")
		}
		delete(st.(map[string]any), "handler")
	}
	data, err := json.Marshal(u)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	undo(t, e, row.ID, false)
	if !sameTree(codexToml(t, original), codexToml(t, readFile(t, file))) {
		t.Fatal("an older copy was not undone")
	}
	// A copy with a fingerprint on some switches only does not read.
	row = do(t, e, codexRecord(t, e, "guardian", model.ScopeUser), actions.Off)
	path = filepath.Join(e.StateDir(), "copies", row.ID)
	if err := json.Unmarshal([]byte(readFile(t, path)), &u); err != nil {
		t.Fatal(err)
	}
	delete(u["hook_switches"].([]any)[0].(map[string]any), "handler")
	if data, err = json.Marshal(u); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := actions.PrepareUndo(e, row.ID, false); err == nil || errors.Is(err, actions.ErrConflict) {
		t.Fatalf("a copy with fingerprints on some switches: %v", err)
	}
}
