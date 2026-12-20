package actions

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/writer"
)

// hookSwitch keeps only enablement and digests of one state table. Trust values never go into
// the copy. A nil Was means enabled was absent, and Created means the table was also absent.
// Handler is the fingerprint (handlerPrint) of the handler the key named in the hook source when
// purrmit switched it: the key is a position, so the undo checks it still names that handler.
// Copies written before it existed have none and are undone by the state tables alone.
type hookSwitch struct {
	Key     string `json:"key"`
	Was     *bool  `json:"was,omitempty"`
	Created bool   `json:"created,omitempty"`
	Before  string `json:"before"`
	After   string `json:"after"`
	Handler string `json:"handler,omitempty"`
}

func prepareCodexHook(e *env.Env, ext *model.Extension, act Action, _ string) (*Change, error) {
	paths, _ := appPaths(e, ext.Client, "mcp", "user")
	if clients.IsCodexNotifyHook(ext) {
		return nil, ErrNotOffered
	}
	if len(paths) != 1 {
		return nil, ErrGone
	}
	file := paths[0]
	before, err := writer.Read(e, file)
	if err != nil {
		return nil, err
	}
	doc, err := formats.Parse(before, formats.TOML)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", writer.ErrUnsafe, err)
	}
	handlers, source, found, writable := clients.CodexHookHandlers(e, ext, file, doc)
	if !found {
		return nil, ErrGone
	}
	if !writable || (act == On && slices.ContainsFunc(handlers, func(h clients.CodexHookSwitch) bool {
		return h.Live
	})) {
		return nil, ErrNotOffered
	}

	edits, switches, err := codexHookEdits(doc.Root, handlers, act == On)
	if err != nil {
		return nil, err
	}
	if len(edits) == 0 {
		return nil, ErrNotOffered
	}
	if err := printHookSwitches(e, ext.File, file, doc, source, switches); err != nil {
		return nil, err
	}
	plan, err := writer.Make(file, formats.TOML, before, edits...)
	if err != nil {
		return nil, err
	}
	after, err := formats.Parse(plan.After, formats.TOML)
	if err != nil {
		return nil, err
	}
	var digests strings.Builder
	for i := range switches {
		st := &switches[i]
		st.After = treeDigest(after.Root.Path("hooks", "state", st.Key))
		digests.WriteString(st.After)
	}
	u := undoFile{
		Version: undoVersion, App: string(ext.Client), Role: clients.RoleHook, Scope: ext.Scope.Code(),
		File: file, Project: ext.Project, Format: "toml", HookSwitches: switches, HookSource: ext.File,
	}
	inverse, err := hookSwitchesBack(&u, after, false)
	if err != nil {
		return nil, err
	}
	if _, err := writer.Make(file, formats.TOML, plan.After, inverse...); err != nil {
		return nil, err
	}
	copyData, err := json.Marshal(u)
	if err != nil {
		return nil, err
	}
	row := rowOf(e, ext, actionOf(act), store.HowSwitch, digest(digests.String()))
	row.File = e.TildePath(file)
	change := &Change{plan: plan, add: &row, copy: copyData}
	if ext.File != file {
		change.hookSource, change.hookSourceBefore = ext.File, source
	}
	return change, nil
}

// printHookSwitches records in each switch the fingerprint of the handler its key names in the
// hook source: hookSource, the inline [hooks] of the config file itself or a hooks.json read as
// sourceBytes. A key that names no handler there is not switched.
func printHookSwitches(e *env.Env, hookSource, file string, doc *formats.Doc, sourceBytes []byte, switches []hookSwitch) error {
	src := doc
	if hookSource != file {
		var err error
		if src, err = clients.ParseCodexHookSource(hookSource, sourceBytes); err != nil {
			return fmt.Errorf("%w: %w", writer.ErrUnsafe, err)
		}
	}
	for i := range switches {
		t, ok := clients.CodexHookKeyTarget(e.OS, hookSource, src, switches[i].Key)
		if !ok {
			return ErrNotOffered
		}
		switches[i].Handler = handlerPrint(t.Event, t.Group, t.Handler)
	}
	return nil
}

// undoHookSwitches plans the undo of a Codex hooks.state switch. The keys are positions in the
// hook source, so first every key must still name the handler purrmit switched (its fingerprint):
// handlers reordered, changed or gone since make it a conflict that «Замінити» does not resolve,
// as the switch would land on another handler. Apply checks again that a separate source file
// did not change since. Copies without fingerprints are undone by the state tables alone.
func undoHookSwitches(e *env.Env, id string, u *undoFile, before []byte, doc *formats.Doc, replace bool) (*Change, error) {
	change := &Change{undo: id}
	if u.HookSource != "" {
		src, srcBytes, err := hookSourceNow(e, u, doc)
		if err != nil {
			return nil, err
		}
		for _, st := range u.HookSwitches {
			t, ok := clients.CodexHookKeyTarget(e.OS, u.HookSource, src, st.Key)
			if !ok || handlerPrint(t.Event, t.Group, t.Handler) != st.Handler {
				return nil, ErrConflict
			}
		}
		if u.HookSource != u.File {
			change.hookSource, change.hookSourceBefore = u.HookSource, srcBytes
		}
	}
	edits, err := hookSwitchesBack(u, doc, replace)
	if errors.Is(err, errAlreadyBack) {
		return change, nil
	}
	if err != nil {
		return nil, err
	}
	if change.plan, err = writer.Make(u.File, formats.TOML, before, edits...); err != nil {
		return nil, err
	}
	return change, nil
}

// hookSourceNow is the hook source of a switch copy as it is now: the config file itself (doc), or
// the separate file read and parsed. A source that is gone or does not parse names no handler.
func hookSourceNow(e *env.Env, u *undoFile, doc *formats.Doc) (*formats.Doc, []byte, error) {
	if u.HookSource == u.File {
		return doc, nil, nil
	}
	data, err := e.ReadFile(u.HookSource)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, ErrConflict
	}
	if err != nil {
		return nil, nil, writer.Refused(err, u.HookSource)
	}
	src, err := clients.ParseCodexHookSource(u.HookSource, data)
	if err != nil {
		return nil, nil, ErrConflict
	}
	return src, data, nil
}

func codexHookEdits(root *formats.Node, handlers []clients.CodexHookSwitch, on bool) ([]writer.Edit, []hookSwitch, error) {
	var edits []writer.Edit
	var switches []hookSwitch
	var newTables strings.Builder
	for _, handler := range handlers {
		if on && !handler.Off {
			continue
		}
		for _, key := range handler.Keys {
			entry := root.Path("hooks", "state", key)
			value := entry.Get("enabled")
			if entry != nil && entry.Kind != formats.Object || value != nil && value.Kind != formats.Bool {
				return nil, nil, writer.ErrUnsafe
			}
			if on && value == nil || value != nil && value.Bool == on {
				continue
			}
			st := hookSwitch{Key: key, Before: treeDigest(entry), Created: entry == nil}
			if value != nil {
				st.Was = &value.Bool
			}
			if entry == nil {
				appendHookSwitchTable(&newTables, key, on)
			} else {
				edits = append(edits, writer.Set(writer.Keys("hooks", "state", key, "enabled"), writer.Bool(on)))
			}
			switches = append(switches, st)
		}
	}
	if newTables.Len() > 0 {
		edits = append(edits, writer.AppendText(newTables.String()))
	}
	return edits, switches, nil
}

// Append the new tables together so they can share implicit parents in the writer's plan.
// JSON basic-string quoting is also valid TOML after escaping DEL.
func appendHookSwitchTable(out *strings.Builder, key string, enabled bool) {
	quoted, _ := json.Marshal(key)
	fmt.Fprintf(out, "[hooks.state.%s]\nenabled = %t\n", strings.ReplaceAll(string(quoted), "\x7f", `\u007f`), enabled)
}

func validHookSwitchCopy(u *undoFile) bool {
	if u.App != "codex" || u.Role != clients.RoleHook || u.Format != "toml" ||
		len(u.Entry) != 0 || len(u.Hooks) != 0 || len(u.Switch) != 0 {
		return false
	}
	seen := map[string]bool{}
	printed := 0
	for _, st := range u.HookSwitches {
		if st.Key == "" || seen[st.Key] || st.Before == "" || st.After == "" || (st.Created && st.Was != nil) {
			return false
		}
		seen[st.Key] = true
		if st.Handler != "" {
			printed++
		}
	}
	// Fingerprints go with their source: all of them or, in an older copy, none.
	if u.HookSource == "" {
		return printed == 0
	}
	return printed == len(u.HookSwitches)
}

func hookSwitchesBack(u *undoFile, doc *formats.Doc, replace bool) ([]writer.Edit, error) {
	var edits []writer.Edit
	var newTables strings.Builder
	for _, st := range u.HookSwitches {
		entryPath := writer.Keys("hooks", "state", st.Key)
		entry := at(doc.Root, entryPath)
		got := treeDigest(entry)
		if got == st.Before {
			continue
		}
		if got != st.After && !replace {
			return nil, ErrConflict
		}
		key := writer.Keys("hooks", "state", st.Key, "enabled")
		switch {
		case st.Was != nil && entry == nil:
			appendHookSwitchTable(&newTables, st.Key, *st.Was)
		case st.Was != nil:
			edits = append(edits, writer.Set(key, writer.Bool(*st.Was)))
		case st.Created && onlyHolds(entry, writer.Keys("enabled")):
			edits = append(edits, writer.Delete(entryPath))
		case entry.Get("enabled") != nil:
			edits = append(edits, writer.Delete(key))
		}
	}
	if newTables.Len() > 0 {
		edits = append(edits, writer.AppendText(newTables.String()))
	}
	if len(edits) == 0 {
		return nil, errAlreadyBack
	}
	return edits, nil
}
