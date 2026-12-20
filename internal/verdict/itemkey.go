package verdict

import (
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/model"
)

// ItemKey is the identity of an item as the memory knows it: the digest seen.json keeps its first
// record under, and for an app whose settings cannot be read a digest of the app and the file.
// The screens remember by it which things a closed group held (store.View); like everything the
// memory writes, it holds no name, path or command in clear.
func ItemKey(e *env.Env, apps []clients.AppResult, it Item) string {
	return itemKey(e, apps, it, map[int]map[string]*model.Extension{})
}

// ItemKeys are the keys of items (ItemKey), "" ones left out; the index of each app's records
// is built once for all of them.
func ItemKeys(e *env.Env, apps []clients.AppResult, items []Item) []string {
	indexes := map[int]map[string]*model.Extension{}
	out := make([]string, 0, len(items))
	for _, it := range items {
		if k := itemKey(e, apps, it, indexes); k != "" {
			out = append(out, k)
		}
	}
	return out
}

// itemKey is ItemKey with the indexes of the apps built so far, by app.
func itemKey(e *env.Env, apps []clients.AppResult, it Item, indexes map[int]map[string]*model.Extension) string {
	if it.Problem != nil {
		app := ""
		if it.ProblemApp >= 0 && it.ProblemApp < len(apps) {
			app = string(apps[it.ProblemApp].Spec.ID)
		}
		return "problem:" + digest(app, e.TildePath(it.Problem.File))
	}
	if len(it.Refs) == 0 {
		return ""
	}
	r := it.Refs[0]
	if r.App < 0 || r.App >= len(apps) || r.Ext < 0 || r.Ext >= len(apps[r.App].Extensions) {
		return ""
	}
	app := &apps[r.App]
	byID, ok := indexes[r.App]
	if !ok {
		byID = indexByID(app)
		indexes[r.App] = byID
	}
	ext := &app.Extensions[r.Ext]
	return key(e, ext, root(ext, byID))
}
