package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
)

// Found on a real Windows machine: the line under "cannot read its
// settings" showed the full path with the user's name, while every other path used "~". No
// output of the list names the home folder, whatever the home holds.
func TestListNeverShowsTheHomeFolder(t *testing.T) {
	for _, set := range []string{"claude-code-broken", "claude-code-broken-settings", "claude-desktop-broken", "codex-broken", "vscode-broken", "readonly-broken", "claude-code-hooks", "claude-code-plugin"} {
		e := envtest.Home(t, set)
		for _, args := range [][]string{{"list", "--lang", "uk"}, {"list", "--json"}, {"doctor"}} {
			_, out, errOut := run(t, e, args...)
			if strings.Contains(out+errOut, e.Home) {
				t.Errorf("%s, purrmit %s: the home folder is in the output", set, strings.Join(args, " "))
			}
		}
	}
}

// No output of any fixture home carries a made-up key: the list, its JSON form and the bug
// report, in both languages (run asserts it for everything it prints).
func TestNoOutputShowsASecret(t *testing.T) {
	sets, err := os.ReadDir(filepath.Join(envtest.RepoRoot(t), "tests", "fixtures", "homes"))
	if err != nil {
		t.Fatal(err)
	}
	for _, set := range sets {
		if !set.IsDir() {
			continue
		}
		e := envtest.Home(t, set.Name())
		for _, args := range [][]string{{"list"}, {"list", "--json"}, {"doctor"}} {
			for _, lang := range []string{"uk", "en"} {
				run(t, e, append(args, "--lang", lang)...)
			}
		}
	}
}

// Every hook in the JSON list says what kind of handler it is; a command hook
// said nothing, so a reader could not tell it from a hook purrmit forgot to describe.
func TestListJSONNamesTheHandlerOfEveryHook(t *testing.T) {
	for set, want := range map[string]map[string]bool{
		"claude-code-hooks": {"command": true},
		"hooks-handlers":    {"http": true, "mcp_tool": true, "prompt": true, "agent": true, "unread": true},
	} {
		e := envtest.Home(t, set)
		code, out, errOut := run(t, e, "list", "--json")
		if code != ExitOK {
			t.Fatalf("%s: code %d, stderr %q", set, code, errOut)
		}
		var doc struct {
			Apps []struct {
				Extensions []struct {
					Name    string `json:"name"`
					Kind    string `json:"kind"`
					Handler string `json:"handler"`
				} `json:"extensions"`
			} `json:"apps"`
		}
		if err := json.Unmarshal([]byte(out), &doc); err != nil {
			t.Fatalf("%s: %v", set, err)
		}
		seen := map[string]bool{}
		for _, app := range doc.Apps {
			for _, ext := range app.Extensions {
				if ext.Kind != "hook" {
					continue
				}
				if ext.Handler == "" {
					t.Errorf("%s: hook %q has no handler", set, ext.Name)
				}
				seen[ext.Handler] = true
			}
		}
		for h := range want {
			if !seen[h] {
				t.Errorf("%s: no hook with handler %q; saw %v", set, h, seen)
			}
		}
	}
}
