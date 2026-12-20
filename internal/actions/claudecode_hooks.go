package actions

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/writer"
)

// Claude Code has no switch for one hook (disableAllHooks turns off every one), so a hook of a
// settings file is taken out: every handler of the record's program, found by discovery's
// own reader (clients.ClaudeCodeHookHandlers), leaves the file with a copy; a group whose handlers
// all go is taken out whole, and so is an event whose groups all go, and the "hooks" map when
// nothing is left in it. The undo adds each handler back as a group of its own, with its matcher
// and the rest of its group, at the end of its event: the app runs every handler of an event, so
// their order inside it is not kept.

// hookCopy is one taken-out handler in an undo file: its event's key as written, and the text of
// its group holding this handler alone (the matcher and anything else of the group as written).
type hookCopy struct {
	Event string `json:"event"`
	Group string `json:"group"`
}

// ccHookFile reports whether a hook record was read from a settings file purrmit changes hooks
// in: the user's settings.json, or a project's .claude/settings.json or settings.local.json.
func ccHookFile(e *env.Env, ext *model.Extension) bool {
	switch ext.Scope {
	case model.ScopeUser:
		paths, _ := appPaths(e, "claude-code", "settings", "user")
		return len(paths) > 0 && paths[0] == ext.File
	case model.ScopeProject, model.ScopeLocal:
		name := "settings.json"
		if ext.Scope == model.ScopeLocal {
			name = "settings.local.json"
		}
		return ext.Project != "" && filepath.Base(ext.File) == name && filepath.Base(filepath.Dir(ext.File)) == ".claude"
	}
	return false
}

// ccHook plans «Вимкнути» and «Прибрати» of a hook of a settings file (both take it out).
func ccHook(e *env.Env, ext *model.Extension, act Action, _ string) (*Change, error) {
	if !ccHookFile(e, ext) || ext.Program == "" {
		return nil, ErrNotOffered
	}
	loc := located{file: ext.File, format: formats.JSON, role: clients.RoleHook, entry: writer.Keys("hooks")}
	before, doc, err := readDoc(e, loc)
	if err != nil {
		return nil, err
	}
	hooks := doc.Root.Get("hooks")
	_, places, capped, ok := clients.ClaudeCodeHookHandlers(hooks, model.Extension{}, ext.Program)
	switch {
	case capped:
		// Some handlers of the file are not read: the program may have more of them.
		return nil, ErrNotOffered
	case !ok:
		return nil, ErrGone
	}
	edits, copies, err := hookTakeOut(doc.Source, hooks, places)
	if err != nil {
		return nil, err
	}
	plan, err := writer.Make(loc.file, loc.format, before, edits...)
	if errors.Is(err, writer.ErrNotFound) {
		return nil, ErrGone
	}
	if err != nil {
		return nil, err
	}
	u := undoOf(ext, loc)
	u.Name, u.Program, u.Hooks = ext.Name, ext.Program, copies
	data, err := json.Marshal(u)
	if err != nil {
		return nil, err
	}
	row := rowOf(e, ext, actionOf(act), store.HowTakeOut, hooksDigest(copies))
	return &Change{plan: plan, add: &row, copy: data}, nil
}

// hookTakeOut computes the deletions that take the handlers at places out of the hook map, each
// at the highest level that empties (a plan may not delete a container and something inside it),
// and the copy of every handler.
func hookTakeOut(src []byte, hooks *formats.Node, places []clients.HookAt) ([]writer.Edit, []hookCopy, error) {
	type groupKey struct {
		event string
		group int
	}
	taken := map[groupKey][]int{}
	var groups []groupKey
	for _, p := range places {
		k := groupKey{p.Event, p.Group}
		if _, ok := taken[k]; !ok {
			groups = append(groups, k)
		}
		taken[k] = append(taken[k], p.Handler)
	}
	var copies []hookCopy
	whole := map[string][]int{} // groups taken out whole, per event
	var events []string
	var partial []writer.Edit
	for _, k := range groups {
		group := hooks.Get(k.event).Items[k.group]
		list := group.Get("hooks")
		for _, h := range taken[k] {
			text, err := groupWith(src, group, list, h)
			if err != nil {
				return nil, nil, err
			}
			copies = append(copies, hookCopy{Event: k.event, Group: text})
		}
		if !slices.Contains(events, k.event) {
			events = append(events, k.event)
		}
		if len(taken[k]) == len(list.Items) {
			whole[k.event] = append(whole[k.event], k.group)
			continue
		}
		for _, h := range taken[k] {
			partial = append(partial, writer.Delete(writer.Path{writer.K("hooks"), writer.K(k.event), writer.I(k.group), writer.K("hooks"), writer.I(h)}))
		}
	}
	var edits []writer.Edit
	emptied := 0
	for _, ev := range events {
		if len(whole[ev]) == len(hooks.Get(ev).Items) {
			emptied++
			edits = append(edits, writer.Delete(writer.Keys("hooks", ev)))
			continue
		}
		for _, g := range whole[ev] {
			edits = append(edits, writer.Delete(writer.Path{writer.K("hooks"), writer.K(ev), writer.I(g)}))
		}
	}
	if emptied == len(hooks.Members) {
		// Nothing is left in the hook map: it goes too.
		return []writer.Edit{writer.Delete(writer.Keys("hooks"))}, copies, nil
	}
	return append(edits, partial...), copies, nil
}

// groupWith is the text of a group holding only its handler at index h: the group as written,
// with the other handlers taken out by the writer (so its matcher, comments and formatting stay).
func groupWith(src []byte, group, list *formats.Node, h int) (string, error) {
	text := []byte(string(src[group.Start:group.End]))
	if len(list.Items) == 1 {
		return string(text), nil
	}
	var edits []writer.Edit
	for i := range list.Items {
		if i != h {
			edits = append(edits, writer.Delete(writer.Path{writer.K("hooks"), writer.I(i)}))
		}
	}
	plan, err := writer.Make("", formats.JSONC, text, edits...)
	if err != nil {
		return "", err
	}
	return string(plan.After), nil
}

// hooksDigest is the digest a history row keeps of taken-out handlers.
func hooksDigest(copies []hookCopy) string {
	var b strings.Builder
	for _, c := range copies {
		fmt.Fprintf(&b, "%q\x00%s\x00", c.Event, c.Group)
	}
	return digest(b.String())
}

// hookEvents is the event map of taken-out handlers, as a settings file would write it: what
// the hooks reader rebuilds the record from.
func hookEvents(copies []hookCopy) (*formats.Node, error) {
	root := &formats.Node{Kind: formats.Object}
	byEvent := map[string]*formats.Node{}
	for _, c := range copies {
		doc, err := formats.Parse([]byte(c.Group), formats.JSONC)
		if err != nil || doc.Root.Kind != formats.Object {
			return nil, errBadUndo
		}
		list := byEvent[c.Event]
		if list == nil {
			list = &formats.Node{Kind: formats.Array}
			byEvent[c.Event] = list
			root.Members = append(root.Members, formats.Member{Key: c.Event, Value: list})
		}
		list.Items = append(list.Items, doc.Root)
	}
	return root, nil
}

// hooksBack puts taken-out handlers back: each as a group of its own at the end of its event. When
// the file has a hook of the same program again (the user added it back), the handlers are not
// added a second time. Identical handlers and group fields in any order mean it is already
// back. «Замінити» cannot resolve a different set of handlers. The user must remove
// the new hook first.
func hooksBack(u *undoFile, doc *formats.Doc) (writer.Edit, []writer.Edit, error) {
	hooks := doc.Root.Get("hooks")
	if hooks != nil && hooks.Kind != formats.Object {
		return writer.Edit{}, nil, fmt.Errorf("%w: hooks is not an object", writer.ErrUnsafe)
	}
	if _, live, capped, ok := clients.ClaudeCodeHookHandlers(hooks, model.Extension{}, u.Program); ok {
		copied, err := hookEvents(u.Hooks)
		if err != nil {
			return writer.Edit{}, nil, err
		}
		_, was, _, _ := clients.ClaudeCodeHookHandlers(copied, model.Extension{}, u.Program)
		if !capped && slices.Equal(handlerPrints(hooks, live), handlerPrints(copied, was)) {
			return writer.Edit{}, nil, errAlreadyBack
		}
		return writer.Edit{}, nil, ErrConflict
	}
	var order []string
	groups := map[string][]*writer.Value{}
	for _, c := range u.Hooks {
		v, err := writer.RawJSON(c.Group)
		if err != nil {
			return writer.Edit{}, nil, fmt.Errorf("%w: %w", errBadUndo, err)
		}
		if _, ok := groups[c.Event]; !ok {
			order = append(order, c.Event)
		}
		groups[c.Event] = append(groups[c.Event], v)
	}
	if hooks == nil {
		members := make([]writer.Member, 0, len(order))
		for _, ev := range order {
			members = append(members, writer.Member{Key: ev, Value: writer.Array(groups[ev]...)})
		}
		return writer.Set(writer.Keys("hooks"), writer.Object(members...)), nil, nil
	}
	var edits []writer.Edit
	for _, ev := range order {
		list := hooks.Get(ev)
		switch {
		case list == nil:
			edits = append(edits, writer.Set(writer.Keys("hooks", ev), writer.Array(groups[ev]...)))
		case list.Kind == formats.Array:
			for _, v := range groups[ev] {
				edits = append(edits, writer.Append(writer.Keys("hooks", ev), v))
			}
		default:
			return writer.Edit{}, nil, fmt.Errorf("%w: the event %q is not a list", writer.ErrUnsafe, ev)
		}
	}
	return edits[0], edits[1:], nil
}

// handlerPrints are the fingerprints (handlerPrint) of the handlers at places of an event map,
// sorted: the handlers as complete parsed objects with their groups, regardless of their order.
func handlerPrints(events *formats.Node, places []clients.HookAt) []string {
	out := make([]string, 0, len(places))
	for _, p := range places {
		var group, handler *formats.Node
		if groups := events.Get(p.Event); groups != nil && groups.Kind == formats.Array && p.Group < len(groups.Items) {
			group = groups.Items[p.Group]
			if list := group.Get("hooks"); list != nil && list.Kind == formats.Array && p.Handler < len(list.Items) {
				handler = list.Items[p.Handler]
			}
		}
		out = append(out, handlerPrint(p.Event, group, handler))
	}
	slices.Sort(out)
	return out
}
