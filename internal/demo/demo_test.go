package demo

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/knowledge"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/tui"
	"github.com/gitua-dev/purrmit/internal/verdict"
)

// The demo shows every kind, level, source, state and badge the interface can draw.
// A known access level always has a source. An unknown level never has a source or detail.
func TestDemoCoversEveryCase(t *testing.T) {
	kinds := map[model.Kind]bool{}
	levels := map[model.Level]bool{}
	sources := map[model.Source]bool{}
	states := map[model.State]bool{}
	outcomes := map[model.Outcome]bool{}
	alsoIn, managed, readOnly, children := false, false, false, false
	inv := Inventory()
	if len(inv.Apps) != 5 {
		t.Errorf("%d apps", len(inv.Apps))
	}
	for _, app := range inv.Apps {
		if !app.Spec.Writable {
			readOnly = true
		}
		for _, e := range app.Extensions {
			kinds[e.Kind] = true
			states[e.State] = true
			if !e.Access.Valid() {
				t.Errorf("%s: invalid access label. Known levels require a source. Unknown levels allow neither a source nor a detail.", e.Name)
			}
			for _, l := range e.Access {
				levels[l.Level] = true
				sources[l.Source] = true
			}
			for _, f := range e.Findings {
				outcomes[f.Outcome] = true
			}
			alsoIn = alsoIn || len(e.AlsoIn) > 0
			managed = managed || e.Scope == model.ScopeManaged
			children = children || e.Parent != ""
		}
	}
	for k := model.KindLocalServer; k <= model.KindSetting; k++ {
		// The demo omits Desktop extensions because discovery does not list them in v0.1.
		if k == model.KindDesktopExtension {
			if kinds[k] {
				t.Errorf("the demo shows a Desktop extension")
			}
			continue
		}
		if !kinds[k] {
			t.Errorf("no kind %v", k)
		}
	}
	for _, l := range []model.Level{model.LevelUnknown, model.LevelNone, model.LevelLimited, model.LevelWide} {
		if !levels[l] {
			t.Errorf("no level %v", l)
		}
	}
	for _, s := range []model.Source{model.SourceConfig, model.SourceReference, model.SourceAuthor} {
		if !sources[s] {
			t.Errorf("no source %v", s)
		}
	}
	for _, s := range []model.State{model.StateEnabled, model.StateDisabled, model.StateDisabledByPurrmit} {
		if !states[s] {
			t.Errorf("no state %v", s)
		}
	}
	if !outcomes[model.OutcomeBad] || !outcomes[model.OutcomeWorthALook] || !outcomes[model.OutcomeNote] {
		t.Error("findings of the three outcomes")
	}
	if !alsoIn || !managed || !readOnly || !children {
		t.Errorf("also in %v, managed %v, read-only app %v, plugin parts %v", alsoIn, managed, readOnly, children)
	}
}

// The demo tells the story of the frames, judged by the real verdict function: one bad skill,
// four things worth a look (a hook program on 26 events in two apps that appeared yesterday, an
// allow rule left for a server that is gone, the switch of Claude Desktop, a server new since
// yesterday), a plugin and two skills that were updated, a plugin from the account that is fine
// with a note, and a known server that is fine. Answers work in memory.
func TestDemoStory(t *testing.T) {
	var in tui.Input
	Fill(&in)
	inv := in.Load(nil)
	sum := verdict.Machine(inv.Apps)
	if sum.Bad != 1 || sum.Look != 4 || sum.Kept != 0 || sum.Updated != 3 {
		t.Fatalf("verdict %+v", sum)
	}
	items := verdict.Items(inv.Apps)
	reasons := map[string]bool{}
	for _, it := range items {
		reasons[it.Reasons[0].ID] = true
	}
	for _, id := range []string{checks.HiddenInstruction, checks.AllowWithoutServer, checks.AppNoConfirmations, model.ReasonNew} {
		if !reasons[id] {
			t.Errorf("no item for %s", id)
		}
	}
	hub := items[1]
	if len(hub.Refs) != 2 || len(inv.Apps[hub.Refs[0].App].Extensions[hub.Refs[0].Ext].Events) != 26 {
		t.Errorf("the hook program: %+v", hub)
	}
	var github *model.Extension
	for i := range inv.Apps[3].Extensions {
		if e := &inv.Apps[3].Extensions[i]; e.Name == "github" {
			github = e
		}
	}
	if github == nil || github.Judgement.Verdict != model.VerdictOK || knowledge.Lookup(github) == nil {
		t.Errorf("a known server that is fine: %+v", github)
	}
	if err := in.Answer(inv.Apps, hub.Refs, store.AnswerMine); err != nil {
		t.Fatal(err)
	}
	if after := verdict.Machine(inv.Apps); after.Look != 3 {
		t.Errorf("after an answer: %+v", after)
	}
	var names, changed []string
	var refs []verdict.Ref
	for _, th := range verdict.UpdatedThings(inv.Apps) {
		e := &inv.Apps[th.Refs[0].App].Extensions[th.Refs[0].Ext]
		names, changed = append(names, e.Name), append(changed, strings.Join(e.Judgement.Update.Changed, "+"))
		refs = append(refs, th.Refs...)
	}
	if !slices.Equal(names, []string{"superpowers", UpdatedSkill, restyledSkill}) || !slices.Equal(changed, []string{"version", "files", "files"}) {
		t.Errorf("the updates: %v, changed %v", names, changed)
	}
	if err := in.AcceptUpdates(inv.Apps, refs); err != nil {
		t.Fatal(err)
	}
	if after := verdict.Machine(inv.Apps); after.Updated != 0 || after.Look != 3 {
		t.Errorf("after the answer for the updates: %+v", after)
	}
	if err := in.Answer(inv.Apps, items[0].Refs, store.AnswerMine); !errors.Is(err, verdict.ErrBad) {
		t.Errorf("bad is never answered away: %v", err)
	}
}

// The demo works without a single real file: the environment is made up and its home is a path
// on another OS, so nothing of this machine can be read through it.
func TestDemoEnvironmentIsMadeUp(t *testing.T) {
	e := Env()
	if e.Home != Home || !strings.HasPrefix(Home, "/Users/") {
		t.Errorf("home %q", e.Home)
	}
	var in tui.Input
	Fill(&in)
	if in.Save != nil || in.Load == nil || !in.FirstRun {
		t.Error("demo saves nothing, loads its own inventory, greets as a first run")
	}
}
