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

// An update of files (nothing else changed, nothing found) is told in the JSON and in the plain
// list with the names of the files, apart from what is worth a look.
func TestListTellsAnUpdate(t *testing.T) {
	e := envtest.Home(t, "real-shapes")
	// The interface's first look remembers what is there.
	verdict.Open(e).Judge(inventory.LoadProgress(e, nil).Apps)
	_, before, _ := run(t, e, "list", "--json")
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
	// A plugin's skill changes too: the plugin is one updated thing, its part is marked under it.
	part, _ := e.Expand("{home}/.claude/plugins/synced/acct-main/writing/skills/proofread/SKILL.md")
	text, err := os.ReadFile(part)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(part, append(text, "\nOne more step.\n"...), 0o600); err != nil {
		t.Fatal(err)
	}

	type doc struct {
		Schema     int `json:"schema"`
		WorthALook int `json:"worth_a_look"`
		Updated    int `json:"updated"`
		Apps       []struct {
			Extensions []struct {
				Name    string `json:"name"`
				Verdict string `json:"verdict"`
				Reasons []struct {
					ID string `json:"id"`
				} `json:"reasons"`
				Updated *listUpdate `json:"updated"`
			} `json:"extensions"`
		} `json:"apps"`
	}
	var was, now doc
	if err := json.Unmarshal([]byte(before), &was); err != nil {
		t.Fatal(err)
	}
	_, raw, _ := run(t, e, "list", "--json")
	if err := json.Unmarshal([]byte(raw), &now); err != nil {
		t.Fatal(err)
	}
	if now.Schema != 2 || now.Updated != 2 || was.Updated != 0 || now.WorthALook != was.WorthALook {
		t.Errorf("schema %d, updated %d (before %d), worth a look %d (before %d); want 2, 2, 0 and the same count",
			now.Schema, now.Updated, was.Updated, now.WorthALook, was.WorthALook)
	}
	got := map[string]*listUpdate{}
	for _, a := range now.Apps {
		for _, x := range a.Extensions {
			if x.Updated == nil {
				continue
			}
			got[x.Name] = x.Updated
			if x.Verdict != "ok" || len(x.Reasons) != 0 {
				t.Errorf("%s: an update is fine and no reason: %s, %+v", x.Name, x.Verdict, x.Reasons)
			}
		}
	}
	want := map[string]*listUpdate{
		"release-notes": {Changed: []string{"files"}, Files: &listFiles{Changed: []string{"SKILL.md"}, Added: []string{"scripts/pack.py"}}},
		"writing":       {Changed: []string{"files"}, Files: &listFiles{Changed: []string{"SKILL.md"}, Added: []string{}}},
		"proofread":     {Changed: []string{"files"}, Files: &listFiles{Changed: []string{"SKILL.md"}, Added: []string{}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("JSON updates:\n got  %s\n want %s", mustJSON(t, got), mustJSON(t, want))
	}

	_, plain, _ := run(t, e, "list", "--lang", "uk")
	for _, line := range []string{
		"\n↑ Оновилось: 2. Підозрілого в оновленнях не знайдено.\n✓ Решта 22 у порядку.\n",
		"  ↑ release-notes   скіл         оновилось: змінено SKILL.md, додано scripts/pack.py\n",
		"  ↑ writing         плагін       оновилось: змінено SKILL.md\n",
		"  ↑   proofread     скіл         оновилось: змінено SKILL.md\n",
	} {
		if !strings.Contains(plain, line) {
			t.Errorf("the plain list lacks %q:\n%s", line, plain)
		}
	}
	if strings.Contains(plain, "▲ release-notes") || strings.Contains(plain, "▲ writing") {
		t.Errorf("an update is not worth a look:\n%s", plain)
	}
	_, english, _ := run(t, e, "list", "--lang", "en")
	for _, line := range []string{
		"\n↑ Updated: 2. Nothing suspicious found in the updates.\n",
		"updated: changed SKILL.md, added scripts/pack.py\n",
	} {
		if !strings.Contains(english, line) {
			t.Errorf("the plain list lacks %q:\n%s", line, english)
		}
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	out, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}
