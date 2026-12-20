package verdict

import (
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/model"
)

// Thing is one extension on the computer however many apps load it: the records of it (the
// first one is where it was seen first) and the worst of their verdicts.
type Thing struct {
	Refs    []Ref
	Verdict model.Verdict
}

// ThingList is every extension on the computer, one entry per thing, in the order of the apps
// and of their lists. Records of the same thing share its group (or, without one, its ID); a
// switch of an app is not an extension and is not here. It is the one source of Things, of the
// count of fine things in Machine and of the rows of "У порядку" on home.
func ThingList(apps []clients.AppResult) []Thing {
	var out []Thing
	at := map[string]int{}
	for a := range apps {
		app := &apps[a]
		if !app.Present {
			continue
		}
		for _, i := range app.TopLevel() {
			ext := &app.Extensions[i]
			if ext.Kind == model.KindSetting {
				continue
			}
			key := ext.Group
			if key == "" {
				key = ext.ID
			}
			ref := Ref{App: a, Ext: i}
			if k, seen := at[key]; seen {
				out[k].Refs = append(out[k].Refs, ref)
				out[k].Verdict = max(out[k].Verdict, ext.Judgement.Verdict)
				continue
			}
			at[key] = len(out)
			out = append(out, Thing{Refs: []Ref{ref}, Verdict: ext.Judgement.Verdict})
		}
	}
	return out
}
