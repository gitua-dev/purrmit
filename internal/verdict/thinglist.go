package verdict

import (
	"slices"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/model"
)

// Thing is one extension on the computer however many apps load it: the records of it (the
// first one is where it was seen first) and the worst of their verdicts.
type Thing struct {
	Refs    []Ref
	Verdict model.Verdict
	// Off: no app that has it loads it now.
	Off bool
	// OffBad: it is off, in some app at least, and has a bad finding there.
	OffBad bool
	// Update: some app that loads it shows an ordinary update of it (model.Judgement.Updated).
	Update bool
}

// calm reports a thing that is on with nothing bad and no open question.
func (th Thing) calm() bool { return th.Verdict <= model.VerdictOK && !th.Off && !th.OffBad }

// Fine reports a thing with nothing to say about it: nothing bad, no open question, on, and
// not updated since it was last accepted. What is off is told as off, not as fine.
func (th Thing) Fine() bool { return th.calm() && !th.Update }

// Updated reports a thing with an ordinary update nobody answered yet: its files or its
// version changed, and nothing about it is bad or worth a look.
func (th Thing) Updated() bool { return th.calm() && th.Update }

// ThingList is every extension on the computer, one entry per thing, in the order of the apps
// and of their lists. Records of the same thing share its group (or, without one, its ID); a
// switch of an app is not an extension and is not here. It is the one source of Things, of the
// count of fine things in Machine and of the rows of "У порядку" and "Вимкнено" on home.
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
			isOff, isOffBad := ext.Judgement.Off, offBad(app, ext)
			update := ext.Judgement.Update != nil && !isOff
			if k, seen := at[key]; seen {
				out[k].Refs = append(out[k].Refs, ref)
				out[k].Verdict = max(out[k].Verdict, ext.Judgement.Verdict)
				out[k].Off = out[k].Off && isOff
				out[k].OffBad = out[k].OffBad || isOffBad
				out[k].Update = out[k].Update || update
				continue
			}
			at[key] = len(out)
			out = append(out, Thing{Refs: []Ref{ref}, Verdict: ext.Judgement.Verdict, Off: isOff, OffBad: isOffBad, Update: update})
		}
	}
	for k := range out {
		// On and bad in another app: it is among the bad ones already.
		out[k].OffBad = out[k].OffBad && out[k].Verdict < model.VerdictBad
	}
	return out
}

// UpdatedThings are the things with an ordinary update (Thing.Updated), in the order of
// ThingList.
func UpdatedThings(apps []clients.AppResult) []Thing {
	return slices.DeleteFunc(ThingList(apps), func(th Thing) bool { return !th.Updated() })
}

// FineThings are the things that are fine (Thing.Fine).
func FineThings(apps []clients.AppResult) []Thing {
	return slices.DeleteFunc(ThingList(apps), func(th Thing) bool { return !th.Fine() })
}

// OffThings are the things that are off, those with a bad finding first. A plugin stands with its
// parts once; a part with a bad finding that is off in a plugin that is on stands by itself.
func OffThings(apps []clients.AppResult) []Thing {
	out := slices.DeleteFunc(ThingList(apps), func(th Thing) bool { return !th.Off && !th.OffBad })
	for a := range apps {
		if !apps[a].Present {
			continue
		}
		for _, i := range offBadParts(&apps[a]) {
			out = append(out, Thing{Refs: []Ref{{App: a, Ext: i}}, Verdict: model.VerdictOK, Off: true, OffBad: true})
		}
	}
	slices.SortStableFunc(out, func(x, y Thing) int {
		switch {
		case x.OffBad == y.OffBad:
			return 0
		case x.OffBad:
			return -1
		}
		return 1
	})
	return out
}
