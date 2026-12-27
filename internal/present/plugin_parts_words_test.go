package present

import (
	"strings"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/model"
)

// A plugin whose parts could not all be read is never "no skills, hooks or MCP servers found".
func TestPluginWithUnreadPartsIsNotEmpty(t *testing.T) {
	for _, id := range []string{checks.InstructionsNotRead, checks.FileNotRead, checks.ReadCut, checks.PartsNotRead, checks.ProgramNotRead} {
		r := &check.Report{
			Ext:    model.Extension{Kind: model.KindPlugin, Name: "notes", Findings: []model.Finding{{ID: id}}},
			Plugin: &check.Plugin{App: check.PluginClaudeCode},
		}
		got := CheckWhat(en, r)[0]
		if strings.Contains(got, "no skills, hooks or MCP servers found") {
			t.Errorf("%s: %q", id, got)
		}
	}
	empty := &check.Report{Ext: model.Extension{Kind: model.KindPlugin, Name: "notes"}, Plugin: &check.Plugin{App: check.PluginClaudeCode}}
	if got := CheckWhat(en, empty)[0]; !strings.Contains(got, "no skills, hooks or MCP servers found") {
		t.Errorf("a plugin read in full with no parts: %q", got)
	}
}

// A search of a folder cut at a limit says there may be more, in the list of several things
// and when nothing was found.
func TestSearchCutIsSaid(t *testing.T) {
	several := &check.Failure{State: check.StateSeveral, Local: "~/work", Cut: true, Choices: []check.Choice{
		{Name: "a", Link: "~/work/a", Kind: model.KindSkill}, {Name: "b", Link: "~/work/b", Kind: model.KindSkill},
	}}
	nothing := &check.Failure{State: check.StateNothing, Local: "~/work", Cut: true}
	for _, f := range []*check.Failure{several, nothing} {
		uk0 := CheckFailure(uk, f, time.Time{})[0]
		en0 := CheckFailure(en, f, time.Time{})[0]
		if !strings.Contains(en0, "purrmit searched only up to a limit of 5000 files") || !strings.Contains(uk0, "до ліміту в 5000 файлів") {
			t.Errorf("%v: %q / %q", f.State, en0, uk0)
		}
		f.Cut = false
		if got := CheckFailure(en, f, time.Time{})[0]; strings.Contains(got, "limit") {
			t.Errorf("%v without a cut: %q", f.State, got)
		}
	}
	if got := CheckSeveralTitle(en, &check.Failure{State: check.StateSeveral, Local: "~/w", Cut: true}); !strings.Contains(got, "may hold more") {
		t.Errorf("title: %q", got)
	}
}
