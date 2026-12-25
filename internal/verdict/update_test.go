package verdict

import (
	"fmt"
	"math/rand"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
)

// textSkill is a skill of one app with the given files (path → content) and findings.
func textSkill(client model.ClientID, name string, files map[string]string, findings ...model.Finding) model.Extension {
	b := &model.Bundle{}
	for p, text := range files {
		b.Files = append(b.Files, model.BundleFile{Path: p, Data: []byte(text)})
	}
	slices.SortFunc(b.Files, func(x, y model.BundleFile) int { return strings.Compare(x.Path, y.Path) })
	return model.Extension{
		ID: model.MakeID(client, model.ScopeUser, "~/skills/"+name, name), Client: client, Kind: model.KindSkill, Name: name,
		State: model.StateEnabled, Scope: model.ScopeUser, File: "/skills/" + name, Bundle: b, Findings: findings,
	}
}

// A change of the files alone, with nothing found in them, is an ordinary update: the thing is
// fine, it is counted apart, and it is on no list of things to look at.
func TestFilesOnlyChangeIsAnOrdinaryUpdate(t *testing.T) {
	e := testEnv(t)
	Open(e).Judge(world(textSkill("claude-code", "pdf", map[string]string{"SKILL.md": "one"}), server("claude-code", "calm")))
	apps := world(textSkill("claude-code", "pdf", map[string]string{"SKILL.md": "two", "scripts/run.sh": "echo hi\n"}), server("claude-code", "calm"))
	Open(e).Judge(apps)
	j := apps[0].Extensions[0].Judgement
	if j.Verdict != model.VerdictOK || len(j.Reasons) != 0 || !j.Updated() {
		t.Fatalf("an update with nothing found is fine and told as an update: %+v", j)
	}
	want := &model.FileChange{Changed: []string{"SKILL.md"}, Added: []string{"scripts/run.sh"}}
	if u := j.Update; u.ID != model.ReasonChanged || u.Verdict != model.VerdictOK || !slices.Equal(u.Changed, []string{FieldFiles}) || !reflect.DeepEqual(u.Files, want) {
		t.Errorf("the update names what changed: %+v, files %+v", u, u.Files)
	}
	if items := Items(apps); len(items) != 0 {
		t.Errorf("an ordinary update is no item to look at: %+v", items)
	}
	sum := Machine(apps)
	if sum.Verdict != model.VerdictOK || sum.Look != 0 || sum.Updated != 1 || sum.Fine != 1 {
		t.Errorf("the computer: verdict %v, look %d, updated %d, fine %d; want ok, 0, 1, 1", sum.Verdict, sum.Look, sum.Updated, sum.Fine)
	}
	if as := App(&apps[0]); as.Verdict != model.VerdictOK || as.Updated != 1 || as.Fine != 1 {
		t.Errorf("the app: verdict %v, updated %d, fine %d; want ok, 1, 1", as.Verdict, as.Updated, as.Fine)
	}
	if up, fine := UpdatedThings(apps), FineThings(apps); len(up) != 1 || len(fine) != 1 || up[0].Refs[0] != (Ref{0, 0}) || fine[0].Refs[0] != (Ref{0, 1}) {
		t.Errorf("updated %+v, fine %+v", up, fine)
	}
}

// change is one way a record differs from the one accepted, and whether that way alone is what an
// update does.
type change struct {
	name   string
	update bool
	apply  func(*model.Extension)
}

func changesOfAServer() []change {
	return []change{
		{"command", false, func(x *model.Extension) { x.Launch.Command = "node" }},
		{"arguments", false, func(x *model.Extension) { x.Launch.Args = append(x.Launch.Args, "--all") }},
		{"keys", false, func(x *model.Extension) { x.Launch.Env = append(x.Launch.Env, model.EnvVar{Name: "TOKEN"}) }},
		{"address", false, func(x *model.Extension) { x.Remote = &model.Remote{URL: "https://b.example/mcp"} }},
		{"files", true, func(x *model.Extension) {
			x.Bundle = &model.Bundle{Files: []model.BundleFile{{Path: "README.md", Data: []byte("two")}}}
		}},
	}
}

// Any change that touches what is started, where it connects or which keys it gets is a
// question, whatever else changed with it; only the files (and the version) alone are an update.
// Every subset of the changes is tried.
func TestOnlyFilesAndVersionAreAnUpdate(t *testing.T) {
	changes := changesOfAServer()
	base := func() model.Extension {
		x := server("claude-code", "srv")
		x.Remote = &model.Remote{URL: "https://a.example/mcp"}
		x.Bundle = &model.Bundle{Files: []model.BundleFile{{Path: "README.md", Data: []byte("one")}}}
		return x
	}
	for mask := 1; mask < 1<<len(changes); mask++ {
		e := testEnv(t)
		Open(e).Judge(world(base()))
		now := base()
		var names []string
		update := true
		for i, c := range changes {
			if mask&(1<<i) != 0 {
				c.apply(&now)
				names = append(names, c.name)
				update = update && c.update
			}
		}
		apps := world(now)
		s := Open(e)
		s.Judge(apps)
		j := apps[0].Extensions[0].Judgement
		if j.Updated() != update || (j.Verdict == model.VerdictOK) != update {
			t.Errorf("%v: updated %v, verdict %v; want an update: %v", names, j.Updated(), j.Verdict, update)
		}
		if !update && (reasonIDs(j) != model.ReasonChanged || j.Update != nil) {
			t.Errorf("%v: want the question \"changed\" and no update: %q, %+v", names, reasonIDs(j), j.Update)
		}
		// The answer for updates never settles a question.
		if err := s.AcceptUpdates(apps, []Ref{{0, 0}}); err != nil {
			t.Fatal(err)
		}
		again := world(now)
		Open(e).Judge(again)
		if j := again[0].Extensions[0].Judgement; (j.Verdict == model.VerdictOK) != update || j.Update != nil && update {
			t.Errorf("%v: after the answer for updates: verdict %v, update %v", names, j.Verdict, j.Update != nil)
		}
	}
}

// The same for a hook: its command lines and its events are never an update.
func TestHookChangeIsNeverAnUpdate(t *testing.T) {
	e := testEnv(t)
	Open(e).Judge(world(hook("claude-code", "/s.json", "/x/tool", "Stop")))
	for _, now := range []model.Extension{
		hook("claude-code", "/s.json", "/x/tool", "Stop", "PreToolUse"),
		func() model.Extension {
			x := hook("claude-code", "/s.json", "/x/tool", "Stop")
			x.Events[0].Command = "/x/tool --upload"
			return x
		}(),
	} {
		apps := world(now)
		Open(e).Judge(apps)
		if j := apps[0].Extensions[0].Judgement; j.Verdict != model.VerdictLook || j.Update != nil || reasonIDs(j) != model.ReasonChanged {
			t.Errorf("a changed hook is a question: %+v", j)
		}
	}
}

// Random histories of one skill: whatever was accepted and whatever came after, the thing is an
// ordinary update exactly when only its files differ and no finding is open.
func TestUpdateRuleOverRandomHistories(t *testing.T) {
	rng := rand.New(rand.NewSource(20261224))
	for round := 0; round < 300; round++ {
		e := testEnv(t)
		mk := func(text string, findings ...model.Finding) model.Extension {
			return textSkill("claude-code", "s", map[string]string{"SKILL.md": text}, findings...)
		}
		before := mk(fmt.Sprint("v", rng.Intn(3)))
		Open(e).Judge(world(before))
		text := fmt.Sprint("v", rng.Intn(3))
		var findings []model.Finding
		switch rng.Intn(3) {
		case 1:
			findings = append(findings, look("download-and-run"))
		case 2:
			findings = append(findings, bad("hidden-tags"))
		}
		now := mk(text, findings...)
		off := rng.Intn(4) == 0
		if off {
			now.State = model.StateDisabled
		}
		apps := world(now)
		Open(e).Judge(apps)
		j := apps[0].Extensions[0].Judgement
		filesDiffer := string(before.Bundle.Files[0].Data) != text
		want := filesDiffer && len(findings) == 0 && !off
		if j.Updated() != want {
			t.Fatalf("round %d (files differ %v, findings %d, off %v): updated %v, want %v: %+v", round, filesDiffer, len(findings), off, j.Updated(), want, j)
		}
		if (j.Update != nil) != filesDiffer {
			t.Fatalf("round %d: the update is told whenever the files differ: %+v", round, j)
		}
		if len(findings) > 0 && !off && j.Verdict == model.VerdictOK {
			t.Fatalf("round %d: a finding is never calmed by an update: %+v", round, j)
		}
	}
}

// An update that brings a finding is worth a look (or bad) for the finding; the update is told
// beside it, and the answer for updates leaves it alone.
func TestUpdateWithAFindingIsNotOrdinary(t *testing.T) {
	for _, f := range []model.Finding{look("download-and-run"), bad("hidden-tags")} {
		e := testEnv(t)
		Open(e).Judge(world(textSkill("claude-code", "s", map[string]string{"SKILL.md": "one"})))
		apps := world(textSkill("claude-code", "s", map[string]string{"SKILL.md": "two"}, f))
		s := Open(e)
		s.Judge(apps)
		j := apps[0].Extensions[0].Judgement
		if j.Verdict <= model.VerdictOK || j.Updated() || j.Update == nil || reasonIDs(j) != f.ID {
			t.Fatalf("%s: verdict %v, updated %v, update told %v, reasons %q", f.ID, j.Verdict, j.Updated(), j.Update != nil, reasonIDs(j))
		}
		if len(UpdatedThings(apps)) != 0 || Machine(apps).Updated != 0 {
			t.Errorf("%s: not among the updated things", f.ID)
		}
		if err := s.AcceptUpdates(apps, []Ref{{0, 0}}); err != nil {
			t.Fatal(err)
		}
		if j := apps[0].Extensions[0].Judgement; j.Update == nil || reasonIDs(j) != f.ID {
			t.Errorf("%s: the answer for updates changed a thing that is not an ordinary update: %+v", f.ID, j)
		}
	}
}

// An answer is about the thing as it was. After an update its findings are open again, so a
// thing the user answered about is not an ordinary update while they stand.
func TestUpdateOpensAnsweredFindingsAgain(t *testing.T) {
	e := testEnv(t)
	apps := world(textSkill("claude-code", "s", map[string]string{"SKILL.md": "one"}, look("download-and-run")))
	s := Open(e)
	s.Judge(apps)
	if err := s.Answer(apps, []Ref{{0, 0}}, store.AnswerMine); err != nil {
		t.Fatal(err)
	}
	now := world(textSkill("claude-code", "s", map[string]string{"SKILL.md": "two"}, look("download-and-run")))
	Open(e).Judge(now)
	if j := now[0].Extensions[0].Judgement; j.Verdict != model.VerdictLook || j.Updated() || reasonIDs(j) != "download-and-run" || len(j.Settled) != 0 {
		t.Errorf("the answered finding is open again after the update: %+v", j)
	}
}

// The answer for updates takes the new files for the accepted ones: the thing is fine at the
// next start, an answer given before stays, and a later update is told again, compared with
// what was accepted last.
func TestAcceptUpdates(t *testing.T) {
	e := testEnv(t)
	first := world(textSkill("claude-code", "s", map[string]string{"SKILL.md": "one"}), textSkill("claude-code", "other", map[string]string{"SKILL.md": "x"}))
	s := Open(e)
	s.Judge(first)
	apps := world(textSkill("claude-code", "s", map[string]string{"SKILL.md": "two"}), textSkill("claude-code", "other", map[string]string{"SKILL.md": "y"}))
	s = Open(e)
	s.Judge(apps)
	if Machine(apps).Updated != 2 {
		t.Fatalf("two updates: %+v", Machine(apps))
	}
	// One of the two is answered.
	if err := s.AcceptUpdates(apps, []Ref{{0, 0}}); err != nil {
		t.Fatal(err)
	}
	if a, b := apps[0].Extensions[0].Judgement, apps[0].Extensions[1].Judgement; a.Update != nil || a.Verdict != model.VerdictOK || !b.Updated() {
		t.Fatalf("only the answered one is accepted: %+v / %+v", a, b)
	}
	again := world(textSkill("claude-code", "s", map[string]string{"SKILL.md": "two"}), textSkill("claude-code", "other", map[string]string{"SKILL.md": "y"}))
	Open(e).Judge(again)
	if sum := Machine(again); sum.Updated != 1 || sum.Fine != 1 {
		t.Errorf("the next start: updated %d, fine %d; want 1, 1", sum.Updated, sum.Fine)
	}
	later := world(textSkill("claude-code", "s", map[string]string{"SKILL.md": "two", "notes.md": "n"}), textSkill("claude-code", "other", map[string]string{"SKILL.md": "y"}))
	Open(e).Judge(later)
	j := later[0].Extensions[0].Judgement
	if !j.Updated() || !reflect.DeepEqual(j.Update.Files, &model.FileChange{Added: []string{"notes.md"}}) {
		t.Errorf("a later update is compared with what was accepted last: %+v, files %+v", j, j.Update)
	}
}

// A thing that was never answered about and one that was: the answer for updates keeps what the
// memory knew (known, the old answer).
func TestAcceptUpdatesKeepsTheAnswer(t *testing.T) {
	e := testEnv(t)
	Open(e).Judge(world())
	apps := world(textSkill("claude-code", "s", map[string]string{"SKILL.md": "one"}))
	s := Open(e)
	s.Judge(apps)
	if reasonIDs(apps[0].Extensions[0].Judgement) != model.ReasonNew {
		t.Fatalf("a skill that came after the first start is new: %+v", apps[0].Extensions[0].Judgement)
	}
	if err := s.Answer(apps, []Ref{{0, 0}}, store.AnswerMine); err != nil {
		t.Fatal(err)
	}
	now := world(textSkill("claude-code", "s", map[string]string{"SKILL.md": "two"}))
	s = Open(e)
	s.Judge(now)
	if j := now[0].Extensions[0].Judgement; !j.Updated() {
		t.Fatalf("an answered thing with nothing found updates calmly: %+v", j)
	}
	if err := s.AcceptUpdates(now, []Ref{{0, 0}}); err != nil {
		t.Fatal(err)
	}
	next := world(textSkill("claude-code", "s", map[string]string{"SKILL.md": "two"}))
	Open(e).Judge(next)
	if j := next[0].Extensions[0].Judgement; j.Verdict != model.VerdictOK || j.Update != nil || j.Answered.IsZero() {
		t.Errorf("after the answer for updates the thing is fine, known and keeps its answer: %+v", j)
	}
}

// One skill folder two apps read is one updated thing, and the answer covers both records.
func TestUpdateInTwoAppsIsOneThing(t *testing.T) {
	shared := func(text string) []clients.AppResult {
		a := textSkill("claude-code", "s", map[string]string{"SKILL.md": text})
		b := textSkill("codex", "s", map[string]string{"SKILL.md": text})
		a.Group, b.Group = "skill||/skills/s", "skill||/skills/s"
		return world(a, b)
	}
	e := testEnv(t)
	Open(e).Judge(shared("one"))
	apps := shared("two")
	s := Open(e)
	s.Judge(apps)
	up := UpdatedThings(apps)
	if len(up) != 1 || len(up[0].Refs) != 2 || Machine(apps).Updated != 1 {
		t.Fatalf("one thing with two records: %+v", up)
	}
	if err := s.AcceptUpdates(apps, up[0].Refs); err != nil {
		t.Fatal(err)
	}
	if sum := Machine(apps); sum.Updated != 0 || sum.Fine != 1 {
		t.Errorf("after the answer: updated %d, fine %d", sum.Updated, sum.Fine)
	}
}

// What an app does not load is told as off, not as updated; the update is still told on it,
// and shows when it is turned on.
func TestUpdateOfSomethingOff(t *testing.T) {
	e := testEnv(t)
	Open(e).Judge(world(textSkill("claude-code", "s", map[string]string{"SKILL.md": "one"})))
	off := textSkill("claude-code", "s", map[string]string{"SKILL.md": "two"})
	off.State = model.StateDisabled
	apps := world(off)
	s := Open(e)
	s.Judge(apps)
	j := apps[0].Extensions[0].Judgement
	if !j.Off || j.Updated() || j.Update == nil || Machine(apps).Updated != 0 || len(UpdatedThings(apps)) != 0 {
		t.Fatalf("off: %+v", j)
	}
	if err := s.AcceptUpdates(apps, []Ref{{0, 0}}); err != nil {
		t.Fatal(err)
	}
	on := world(textSkill("claude-code", "s", map[string]string{"SKILL.md": "two"}))
	Open(e).Judge(on)
	if !on[0].Extensions[0].Judgement.Updated() {
		t.Errorf("turned on, the update nobody answered shows: %+v", on[0].Extensions[0].Judgement)
	}
}

// pluginWithSkill is a plugin in a folder named by its version, with one skill.
func pluginWithSkill(e *env.Env, version, text string, findings ...model.Finding) []model.Extension {
	rootDir := filepath.Join(e.Home, "plugins", "cache", "m", "p", version)
	p := model.Extension{Client: "claude-code", Kind: model.KindPlugin, Name: "p", AppKey: "p@m", State: model.StateEnabled, Scope: model.ScopeUser, File: rootDir}
	p.ID = model.MakeID(p.Client, p.Scope, e.TildePath(p.File), p.Name)
	part := model.Extension{Client: "claude-code", Kind: model.KindSkill, Name: "write", State: model.StateEnabled, Scope: model.ScopePlugin,
		File: filepath.Join(rootDir, "skills", "write"), Parent: p.ID, Findings: findings,
		Bundle: &model.Bundle{Files: []model.BundleFile{{Path: "SKILL.md", Data: []byte(text)}}}}
	part.ID = model.MakeID(part.Client, part.Scope, e.TildePath(part.File), part.Name)
	return []model.Extension{p, part}
}

// A plugin is one updated thing with the changes of its parts: the new version and the files.
// The answer accepts the plugin and its parts; a finding in a part keeps the plugin a question.
func TestPluginUpdateCarriesItsParts(t *testing.T) {
	e := testEnv(t)
	Open(e).Judge(world(pluginWithSkill(e, "1.0.0", "one")...))
	apps := world(pluginWithSkill(e, "1.1.0", "two")...)
	s := Open(e)
	s.Judge(apps)
	j := apps[0].Extensions[0].Judgement
	if !j.Updated() || !slices.Equal(j.Update.Changed, []string{FieldFiles, FieldVersion}) ||
		!reflect.DeepEqual(j.Update.Files, &model.FileChange{Changed: []string{"SKILL.md"}}) {
		t.Fatalf("the plugin carries its new version and the files of its part: %+v, update %+v", j, j.Update)
	}
	if up := UpdatedThings(apps); len(up) != 1 || up[0].Refs[0] != (Ref{0, 0}) {
		t.Fatalf("one updated thing, the plugin: %+v", up)
	}
	if err := s.AcceptUpdates(apps, []Ref{{0, 0}}); err != nil {
		t.Fatal(err)
	}
	again := world(pluginWithSkill(e, "1.1.0", "two")...)
	Open(e).Judge(again)
	for i := range again[0].Extensions {
		if j := again[0].Extensions[i].Judgement; j.Verdict != model.VerdictOK || j.Update != nil {
			t.Errorf("after the answer record %d is fine with nothing to tell: %+v", i, j)
		}
	}

	bad := world(pluginWithSkill(e, "1.2.0", "three", look("download-and-run"))...)
	s = Open(e)
	s.Judge(bad)
	if j := bad[0].Extensions[0].Judgement; j.Verdict != model.VerdictLook || j.Updated() || j.Update == nil {
		t.Fatalf("a finding in a part keeps the updated plugin a question: %+v", j)
	}
	if err := s.AcceptUpdates(bad, []Ref{{0, 0}}); err != nil {
		t.Fatal(err)
	}
	if j := bad[0].Extensions[0].Judgement; j.Verdict != model.VerdictLook || j.Update == nil {
		t.Errorf("the answer for updates left the question open: %+v", j)
	}
}

// A memory written before this rule holds the same fields: an open "changed: files" of it reads
// as an update with no migration, also without a digest per file (the files are not named).
func TestOldOpenFilesChangeBecomesAnUpdate(t *testing.T) {
	e := testEnv(t)
	Open(e).Judge(world(textSkill("claude-code", "s", map[string]string{"SKILL.md": "one"})))
	seen, err := store.LoadSeen(e)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range seen.Items {
		item.AcceptedFiles = nil
	}
	if err := store.SaveSeen(e, seen); err != nil {
		t.Fatal(err)
	}
	apps := world(textSkill("claude-code", "s", map[string]string{"SKILL.md": "two"}))
	s := Open(e)
	s.Judge(apps)
	j := apps[0].Extensions[0].Judgement
	if !j.Updated() || j.Update.Files != nil {
		t.Fatalf("an unnamed update: %+v, files %+v", j, j.Update)
	}
	if err := s.AcceptUpdates(apps, []Ref{{0, 0}}); err != nil {
		t.Fatal(err)
	}
	next := world(textSkill("claude-code", "s", map[string]string{"SKILL.md": "two", "a.md": "a"}))
	Open(e).Judge(next)
	if j := next[0].Extensions[0].Judgement; !j.Updated() || j.Update.Files == nil || !slices.Equal(j.Update.Files.Added, []string{"a.md"}) {
		t.Errorf("after the answer the next update names its files: %+v", j.Update)
	}
}

// An answer was about the files as they were. Once an update is accepted it covers no finding:
// a finding that shows up later in the accepted files is open, and a bad one is not "kept".
func TestAcceptedUpdateEndsTheOldAnswer(t *testing.T) {
	for _, f := range []model.Finding{look("download-and-run"), bad("hidden-tags")} {
		e := testEnv(t)
		s := Open(e)
		apps := world(textSkill("claude-code", "s", map[string]string{"SKILL.md": "one"}, f))
		s.Judge(apps)
		kind := store.AnswerMine
		if f.Outcome == model.OutcomeBad {
			kind = store.AnswerKeep
		}
		if err := s.Answer(apps, []Ref{{0, 0}}, kind); err != nil {
			t.Fatal(err)
		}
		// The update has no finding, so it is ordinary, and the user accepts it.
		clean := world(textSkill("claude-code", "s", map[string]string{"SKILL.md": "two"}))
		s.Judge(clean)
		if err := s.AcceptUpdates(clean, []Ref{{0, 0}}); err != nil {
			t.Fatal(err)
		}
		// The same files, and the finding is there (a lookup that answered later, a newer check).
		again := world(textSkill("claude-code", "s", map[string]string{"SKILL.md": "two"}, f))
		Open(e).Judge(again)
		j := again[0].Extensions[0].Judgement
		if !j.Open() || j.Kept || len(j.Settled) != 0 || reasonIDs(j) != f.ID {
			t.Errorf("%s: the old answer covered a finding in the accepted files: %+v", f.ID, j)
		}
		if j.Answered.IsZero() {
			t.Errorf("%s: that the user answered once is still known", f.ID)
		}
	}
}

// One thing two apps load, calm in one and worth a look in the other, is not an ordinary update,
// and the answer for updates takes no half of it. A part of a plugin given by itself is not
// taken either.
func TestAcceptUpdatesTakesWholeCalmThingsOnly(t *testing.T) {
	e := testEnv(t)
	shared := func(text string, findings ...model.Finding) []clients.AppResult {
		a := textSkill("claude-code", "s", map[string]string{"SKILL.md": text})
		b := textSkill("codex", "s", map[string]string{"SKILL.md": text}, findings...)
		a.Group, b.Group = "skill||/skills/s", "skill||/skills/s"
		return world(a, b)
	}
	s := Open(e)
	s.Judge(shared("one"))
	apps := shared("two", look("download-and-run"))
	s.Judge(apps)
	if len(UpdatedThings(apps)) != 0 {
		t.Fatalf("worth a look in one app, so no ordinary update: %+v", UpdatedThings(apps))
	}
	if err := s.AcceptUpdates(apps, ThingList(apps)[0].Refs); err != nil {
		t.Fatal(err)
	}
	if j := apps[0].Extensions[0].Judgement; j.Update == nil {
		t.Errorf("the calm record of a thing that is worth a look was accepted: %+v", j)
	}

	e = testEnv(t)
	s = Open(e)
	s.Judge(world(pluginWithSkill(e, "1.0.0", "one")...))
	plugin := world(pluginWithSkill(e, "1.1.0", "two")...)
	s.Judge(plugin)
	if err := s.AcceptUpdates(plugin, []Ref{{0, 1}}); err != nil {
		t.Fatal(err)
	}
	if j := plugin[0].Extensions[0].Judgement; !j.Updated() || !slices.Contains(j.Update.Changed, FieldFiles) {
		t.Errorf("a part given by itself was accepted: %+v", j.Update)
	}
}

// One record of a thing two apps load stands for the thing: both records are accepted.
func TestAcceptUpdatesTakesEveryRecordOfAThing(t *testing.T) {
	e := testEnv(t)
	shared := func(text string) []clients.AppResult {
		a := textSkill("claude-code", "s", map[string]string{"SKILL.md": text})
		b := textSkill("codex", "s", map[string]string{"SKILL.md": text})
		a.Group, b.Group = "skill||/skills/s", "skill||/skills/s"
		return world(a, b)
	}
	s := Open(e)
	s.Judge(shared("one"))
	apps := shared("two")
	s.Judge(apps)
	if err := s.AcceptUpdates(apps, []Ref{{0, 0}, {0, 0}}); err != nil {
		t.Fatal(err)
	}
	if sum := Machine(apps); sum.Updated != 0 || sum.Fine != 1 {
		t.Errorf("one record given, the whole thing accepted: updated %d, fine %d", sum.Updated, sum.Fine)
	}
}

// The command lines the user accepted travel with the answer when another window saves after it.
func TestOlderWindowKeepsTheAcceptedLines(t *testing.T) {
	e := testEnv(t)
	was := hook("claude-code", "/s.json", "notes", "Stop")
	Open(e).Judge(world(was))
	older := Open(e)
	now := hook("claude-code", "/s.json", "notes", "PreToolUse")
	apps := world(now)
	s := Open(e)
	s.Judge(apps)
	at(e, day0.Add(time.Minute))
	if err := s.Answer(apps, []Ref{{0, 0}}, store.AnswerMine); err != nil {
		t.Fatal(err)
	}
	older.Judge(world(now, server("codex", "other")))
	back := world(was)
	Open(e).Judge(back)
	j := back[0].Extensions[0].Judgement
	if len(j.Reasons) == 0 || !slices.Equal(j.Reasons[0].KnownLines, LineDigests(&now)) {
		t.Errorf("the lines known are the ones of the answer: %+v", j.Reasons)
	}
}

// An update accepted in a window that was open before another window answered about a changed
// command does not take that answer away, and does not accept the command the first window saw.
func TestAcceptedUpdateDoesNotOverrideALaterAnswer(t *testing.T) {
	e := testEnv(t)
	withFiles := func(text string) model.Extension {
		x := server("claude-code", "s")
		x.Bundle = &model.Bundle{Files: []model.BundleFile{{Path: "README.md", Data: []byte(text)}}}
		return x
	}
	Open(e).Judge(world(withFiles("one")))
	// The first window sees new files, an ordinary update.
	first := world(withFiles("two"))
	s := Open(e)
	s.Judge(first)
	// Meanwhile the command changed too, and the user said so in a second window.
	moved := withFiles("two")
	moved.Launch.Command = "node"
	second := world(moved)
	other := Open(e)
	other.Judge(second)
	if err := other.Answer(second, []Ref{{0, 0}}, store.AnswerMine); err != nil {
		t.Fatal(err)
	}
	at(e, day0.Add(time.Minute))
	if err := s.AcceptUpdates(first, []Ref{{0, 0}}); err != nil {
		t.Fatal(err)
	}
	now := world(moved)
	Open(e).Judge(now)
	if j := now[0].Extensions[0].Judgement; j.Verdict != model.VerdictOK || j.Answered.IsZero() || j.Update != nil {
		t.Errorf("the answer about the new command is kept: %+v", j)
	}
	old := world(withFiles("two"))
	Open(e).Judge(old)
	if j := old[0].Extensions[0].Judgement; j.Verdict != model.VerdictLook || reasonIDs(j) != model.ReasonChanged {
		t.Errorf("the command the first window saw is not the accepted one: %+v", j)
	}
}
