package cli

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/textfile"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// Whether a file is read whole is told anew every time, by its size alone: a file that grows past
// the limit under one name reads as cut in a check of its folder and in the list, whatever earlier
// runs remembered of it. An answer about a cut file does not cover a longer file in its place.
func TestNothingRememberedHidesACut(t *testing.T) {
	const limit = textfile.MaxScriptBytes
	e := envtest.Home(t, "empty")
	dir := filepath.Join(e.Home, ".claude", "skills", "icons")
	line := "icon\t\tM232,104" + strings.Repeat("a56.06,56.06,0,0,0-56-56H136a24", 30) + "\n"
	look := func(size int) (session *verdict.Session, apps inventory.Inventory, checked, listed bool) {
		writeHome(t, e, map[string]string{
			".claude/skills/icons/SKILL.md":  "---\nname: icons\ndescription: Draws icons.\n---\nDraw the icon.\n",
			".claude/skills/icons/icons.tsv": strings.Repeat(line, size/len(line)+1)[:size],
		})
		session, apps = verdict.Open(e), inventory.Load(e)
		session.Judge(apps.Apps)
		_, check, _ := run(t, e, "check", dir, "--json")
		_, list, _ := run(t, e, "list", "--json")
		return session, apps, strings.Contains(check, `"read-cut"`), strings.Contains(list, `"read-cut"`)
	}
	if _, _, checked, listed := look(limit); checked || listed {
		t.Errorf("at the limit: cut in the check %v, in the list %v", checked, listed)
	}
	session, inv, checked, listed := look(limit + 1)
	if !checked || !listed {
		t.Errorf("grown past the limit: cut in the check %v, in the list %v", checked, listed)
	}
	var refs []verdict.Ref
	for a := range inv.Apps {
		for i := range inv.Apps[a].Extensions {
			refs = append(refs, verdict.Ref{App: a, Ext: i})
		}
	}
	if err := session.Answer(inv.Apps, refs, store.AnswerMine); err != nil {
		t.Fatal(err)
	}
	if m := verdict.Machine(inv.Apps); m.Look != 0 {
		t.Fatalf("answered: %+v", m)
	}
	if _, inv, _, _ = look(limit + 100); verdict.Machine(inv.Apps).Look != 1 {
		t.Errorf("a longer file under an answer about a shorter one: %+v", verdict.Machine(inv.Apps))
	}
}
