package actions_test

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/actions"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
)

// The user re-added the hook's program with a field the card omits changed. The undo
// treats this as a conflict instead of "already back" and preserves both the history
// row and the handler in the file.
func TestHookUndoWhenTheProgramIsBackChanged(t *testing.T) {
	const command = `{"hooks": {"PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "/opt/guard.sh bash", "timeout": 10}]}]}}` + "\n"
	const http = `{"hooks": {"PostToolUse": [{"matcher": "*", "hooks": [{"type": "http", "url": "https://hooks.example.com/log", "headers": {"X-Team": "core"}, "timeout": 10}]}]}}` + "\n"
	for _, tc := range []struct{ name, settings, back string }{
		{"timeout", command, strings.Replace(command, `"timeout": 10`, `"timeout": 30`, 1)},
		{"header", http, strings.Replace(http, `"X-Team": "core"`, `"X-Team": "core", "X-Extra": "1"`, 1)},
		{"group-field", command, strings.Replace(command, `"matcher": "Bash",`, `"matcher": "Bash", "comment": "re-added",`, 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, path := hookHome(t, tc.settings)
			recs := hookRecords(t, e)
			if len(recs) != 1 {
				t.Fatalf("hooks %v", recs)
			}
			var hook *model.Extension
			for _, x := range recs {
				hook = x
			}
			row := do(t, e, hook, actions.Off)
			if err := os.WriteFile(path, []byte(tc.back), 0o600); err != nil {
				t.Fatal(err)
			}
			if back := recordByID(e, hook.ID); back == nil || back.State != hook.State {
				t.Fatal("the re-added handler is not listed as the same program")
			}
			for _, replace := range []bool{false, true} {
				if _, err := actions.PrepareUndo(e, row.ID, replace); !errors.Is(err, actions.ErrConflict) {
					t.Fatalf("replace %v: %v", replace, err)
				}
			}
			if got := readFile(t, path); got != tc.back || history(t, e)[0].State != store.StateDone {
				t.Fatal("a refused undo changed something")
			}
			// Exactly as taken out, in another formatting: already back.
			if err := os.WriteFile(path, []byte(strings.ReplaceAll(tc.settings, ", ", ",\n  ")), 0o600); err != nil {
				t.Fatal(err)
			}
			undo(t, e, row.ID, false)
			if history(t, e)[0].State != store.StateUndone {
				t.Fatal("the same handler back is not marked undone")
			}
		})
	}
}
