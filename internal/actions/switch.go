package actions

import (
	"encoding/json"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/writer"
)

// flip plans setting the switch of a located entry (HowSwitch): to the value that turns it
// off for Off, on for On. The undo file keeps what the key was before, so «Повернути» sets it back
// exactly (or takes the key away when there was none); the row's digest is of the entry as purrmit
// leaves it.
func flip(e *env.Env, ext *model.Extension, act Action, loc located) (*Change, error) {
	// A switch that is the entry itself (Claude Code enabledPlugins["name@mkt"]) may be missing
	// yet, and so may its file: setting it adds it (a new file is created readable by the user
	// alone). A switch inside an entry needs the entry.
	own := loc.entry.String() == loc.key.String()
	before, err := loc.before, error(nil)
	if !loc.read {
		before, err = writer.Read(e, loc.file)
	}
	if err != nil {
		return nil, err
	}
	source := before
	if before == nil {
		if !own {
			return nil, ErrGone
		}
		source = []byte("{}")
		if loc.format == formats.TOML {
			source = nil
		}
	}
	doc, err := formats.Parse(source, loc.format)
	if err != nil {
		return nil, ErrGone
	}
	if !own && at(doc.Root, loc.entry) == nil {
		return nil, ErrGone
	}
	value := loc.on
	if act == Off {
		value = !loc.on
	}
	u := undoOf(ext, loc)
	u.Switch, u.Now = pathOf(loc.key), value
	for i := 1; i < len(loc.key); i++ {
		if at(doc.Root, loc.key[:i]) == nil {
			u.Created = pathOf(loc.key[:i])
			break
		}
	}
	if cur := at(doc.Root, loc.key); cur != nil {
		if cur.Kind != formats.Bool {
			return nil, writer.ErrUnsafe
		}
		was := cur.Bool
		u.Was = &was
	}
	plan, err := writer.Make(loc.file, loc.format, before, writer.Set(loc.key, writer.Bool(value)))
	if err != nil {
		return nil, err
	}
	after, err := parseAfter(plan)
	if err != nil {
		return nil, err
	}
	entry := at(after, loc.entry)
	if entry == nil {
		return nil, writer.ErrUnsafe
	}
	data, err := json.Marshal(u)
	if err != nil {
		return nil, err
	}
	row := rowOf(e, ext, actionOf(act), store.HowSwitch, treeDigest(entry))
	return &Change{plan: plan, add: &row, copy: data, deps: loc.deps}, nil
}
