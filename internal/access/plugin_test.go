package access

import (
	"testing"

	"github.com/gitua-dev/purrmit/internal/model"
)

// A plugin card gathers its parts' access: a line a loaded part has wide is wide for the
// plugin; a narrower or unknown line of a part is not passed on, and a part that is off counts
// for nothing.
func TestPluginGathersWideParts(t *testing.T) {
	wide := model.AccessLine{Level: model.LevelWide, Source: model.SourceConfig, Detail: model.Detail{Kind: model.DetailInProcess}}
	none := model.AccessLine{Level: model.LevelNone, Source: model.SourceFiles}
	module := &model.Extension{Kind: model.KindHook, Module: true, State: model.StateEnabled}
	module.Access[model.LineFiles], module.Access[model.LineInternet] = wide, wide
	skill := &model.Extension{Kind: model.KindSkill, State: model.StateEnabled}
	for line := range skill.Access {
		skill.Access[line] = none
	}
	off := &model.Extension{Kind: model.KindHook, State: model.StateDisabled}
	off.Access[model.LineCommands] = wide

	got := Plugin(model.Access{}, []*model.Extension{skill, module, off})
	for line, l := range got {
		want := model.LevelUnknown
		if model.Line(line) == model.LineFiles || model.Line(line) == model.LineInternet {
			want = model.LevelWide
		}
		if l.Level != want {
			t.Errorf("line %d: %+v, want level %d", line, l, want)
		}
	}
	if !got.Valid() {
		t.Errorf("label not valid: %+v", got)
	}
}
