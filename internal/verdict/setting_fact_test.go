package verdict

import (
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
)

// A switch of an app is the user's own choice: whatever the memory holds about it, it has no
// verdict, no reason and no place among the counted things.
func TestSwitchOfAnAppIsNeverJudged(t *testing.T) {
	apps := func() []clients.AppResult {
		sw := model.Extension{ID: "claude-desktop:user:setting:" + model.SettingBypassMode, Client: "claude-desktop", Scope: model.ScopeUser,
			Kind: model.KindSetting, Name: model.SettingBypassMode, State: model.StateEnabled, File: "/h/.config/Claude/claude_desktop_config.json"}
		sw.Findings = checks.Run(&sw, checks.Context{})
		app := clients.AppResult{Spec: clients.Spec{ID: "claude-desktop", Name: "Claude Desktop"}, Present: true, Extensions: []model.Extension{sw}}
		return []clients.AppResult{app}
	}
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	answered := &store.SeenAnswer{Kind: store.AnswerMine, At: now.Add(-time.Hour), Reasons: []string{"app-no-confirmations"}}
	old := map[string]string{FieldCommand: "something else"}
	// What the memory may hold of the switch from earlier launches.
	memories := map[string]*store.SeenItem{
		"never seen":              nil,
		"known":                   {Known: true},
		"recorded as new":         {Known: false},
		"answered":                {Known: true, Answer: answered},
		"answered and new":        {Known: false, Answer: answered},
		"differs from the answer": {Known: true, Answer: answered, Accepted: old},
		"differs, not answered":   {Known: true, Accepted: old},
	}
	for name, item := range memories {
		for _, launch := range []string{"first", "later"} {
			s := Memory(envtest.Home(t, "empty"), launch == "later")
			list := apps()
			if item != nil {
				c := *item
				c.FirstSeen, c.LastSeen = now, now
				s.seen.Items[key(s.env, &list[0].Extensions[0], &list[0].Extensions[0])] = &c
			}
			s.Judge(list)
			assertNotJudged(t, launch+", "+name, list)
			if err := s.Answer(list, []Ref{{App: 0, Ext: 0}}, store.AnswerMine); err != nil {
				t.Fatalf("%s, %s: answer: %v", launch, name, err)
			}
			assertNotJudged(t, launch+", "+name+", after an answer", list)
		}
	}
}

func assertNotJudged(t *testing.T, name string, apps []clients.AppResult) {
	t.Helper()
	j := apps[0].Extensions[0].Judgement
	if j.Verdict != model.VerdictNone || len(j.Reasons)+len(j.Settled)+len(j.Notes) != 0 || j.Open() || j.Updated() || !j.Answered.IsZero() {
		t.Errorf("%s: judgement %+v", name, j)
	}
	if items := Items(apps); len(items) != 0 {
		t.Errorf("%s: items %+v", name, items)
	}
	for _, sum := range []Summary{Machine(apps), App(&apps[0])} {
		if sum.Verdict != model.VerdictOK || sum.Look+sum.Bad+sum.Kept+sum.Fine+sum.Updated+sum.Off != 0 {
			t.Errorf("%s: summary %+v", name, sum)
		}
	}
	if len(ThingList(apps)) != 0 {
		t.Errorf("%s: a switch is no thing", name)
	}
}
