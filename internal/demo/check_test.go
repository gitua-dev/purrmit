package demo

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/tui"
)

// Demo links cover the three verdicts, several separately checkable skills and a
// connection failure. They use the regular verdict function and wording. Unknown links
// are reported as "not found". Lookup settings and cancellation work as in a regular check.
func TestDemoCheck(t *testing.T) {
	do := Checker(Env(), 0)
	run := func(link string, lookups bool) (*check.Report, *check.Failure) {
		t.Helper()
		var steps []check.Step
		r, err := do(context.Background(), link, lookups, func(s check.Step) { steps = append(steps, s) })
		if len(steps) != 3 {
			t.Errorf("%s: progress %v", link, steps)
		}
		if err == nil {
			return r, nil
		}
		var f *check.Failure
		if !errors.As(err, &f) {
			t.Fatalf("%s: %v", link, err)
		}
		return nil, f
	}
	for link, want := range map[string]model.Verdict{LinkOK: model.VerdictOK, LinkLook: model.VerdictLook, LinkBad: model.VerdictBad} {
		r, f := run("https://www."+link+"/", true)
		if f != nil || r.Verdict() != want {
			t.Errorf("%s: %+v %+v", link, r, f)
		}
	}
	r, _ := run(LinkLook, true)
	ids := map[string]bool{}
	for _, f := range r.Ext.Findings {
		ids[f.ID] = true
	}
	if !ids[checks.FreshRelease] || !ids[checks.DownloadAndRunID] || r.Lists != check.ListsClean || r.Publisher.Downloads == nil {
		t.Errorf("fresh package check: findings %v, lists %v", ids, r.Lists)
	}
	if r, _ := run(LinkOK, false); r.Lists != check.ListsOff || r.Publisher.Downloads != nil {
		t.Errorf("lookups off: lists %v", r.Lists)
	}
	if r, _ := run(LinkBad, true); len(r.Ext.Findings) == 0 || r.Ext.Findings[0].ID != checks.HiddenInstruction || r.Lists != check.ListsNotApplicable {
		t.Errorf("skill with hidden instructions: %+v", r.Ext.Findings)
	}
	_, f := run(LinkSeveral, true)
	if f == nil || f.State != check.StateSeveral || len(f.Choices) != 4 {
		t.Fatalf("several: %+v", f)
	}
	for _, c := range f.Choices {
		if r, f := run(c.Link, true); f != nil || r.Ext.Name != c.Name || r.Verdict() != model.VerdictOK {
			t.Errorf("%s: %+v %+v", c.Link, r, f)
		}
	}
	if _, f := run(LinkOffline, true); f == nil || f.State != check.StateNoConnection || f.Host != "pypi.org" {
		t.Errorf("offline: %+v", f)
	}
	// The demo looks nothing up: it must not say of a link or a folder of the user that it is not there.
	for _, own := range []string{"github.com/nobody/nothing", "npmjs.com/package/express", "~/work/shop", `C:\work\shop`} {
		if _, f := run(own, true); f == nil || f.State != check.StateDemo {
			t.Errorf("%s: %+v", own, f)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	slow := Checker(Env(), time.Hour)
	if _, err := slow(ctx, LinkOK, true, nil); err == nil {
		t.Error("a cancelled made-up check finished")
	}
	var in tui.Input
	Fill(&in)
	if in.Check == nil || len(in.CheckExamples) != 7 {
		t.Error("the demo checks links and shows them")
	}
	// No made-up report carries a secret.
	for _, l := range Links {
		if r, _ := run(l, true); r != nil {
			envtest.AssertNoSecrets(t, l, r.Ext.Description+r.Address)
		}
	}
}

// The demo has no packages to look up, so it never prompts for or performs lookups.
func TestDemoHasNoLookups(t *testing.T) {
	in := tui.Input{Lookups: true}
	Fill(&in)
	if in.Lookups || in.Lookup != nil {
		t.Errorf("demo lookups: %v %v", in.Lookups, in.Lookup != nil)
	}
}
