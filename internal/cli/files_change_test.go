package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// A change of files is named in the JSON and in the plain list.
func TestListNamesChangedFiles(t *testing.T) {
	e := envtest.Home(t, "real-shapes")
	// The interface's first look remembers what is there.
	verdict.Open(e).Judge(inventory.LoadProgress(e, nil).Apps)
	dir, _ := e.Expand("{home}/.claude/skills/release-notes")
	body := "---\nname: release-notes\ndescription: Writes release notes.\n---\nchanged\n"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "scripts"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "scripts", "pack.py"), []byte("print(1)\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, raw, _ := run(t, e, "list", "--json")
	var doc struct {
		Apps []struct {
			Extensions []struct {
				Name    string `json:"name"`
				Reasons []struct {
					ID    string     `json:"id"`
					Files *listFiles `json:"files"`
				} `json:"reasons"`
			} `json:"extensions"`
		} `json:"apps"`
	}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		t.Fatal(err)
	}
	var got *listFiles
	for _, a := range doc.Apps {
		for _, x := range a.Extensions {
			for _, r := range x.Reasons {
				if x.Name == "release-notes" && r.ID == "changed" {
					got = r.Files
				}
			}
		}
	}
	want := &listFiles{Changed: []string{"SKILL.md"}, Added: []string{"scripts/pack.py"}, Removed: 0}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("JSON files: %+v, want %+v", got, want)
	}

	_, text, _ := run(t, e, "list", "--lang", "uk")
	if !strings.Contains(text, "release-notes: змінились файли: SKILL.md, scripts/pack.py") {
		t.Errorf("the plain list does not name the files:\n%s", text)
	}
}
