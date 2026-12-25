package actions

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/writer"
)

// codexRule selects the available actions and file edits for a Codex record.
func codexRule(ext *model.Extension) (writeRule, bool) {
	if ext.Client != "codex" {
		return writeRule{}, false
	}
	userOrProject := ext.Scope == model.ScopeUser || ext.Scope == model.ScopeProject
	switch ext.Kind {
	case model.KindLocalServer, model.KindRemoteServer:
		if userOrProject {
			return writeRule{off: store.HowSwitch, remove: store.HowTakeOut, prepare: prepareCodexTable, locate: codexServerLoc, narrow: true}, true
		}
	case model.KindPlugin:
		if ext.Scope == model.ScopeUser && ext.AppKey != "" {
			return writeRule{off: store.HowSwitch, prepare: prepareCodexTable}, true
		}
	case model.KindHook:
		// The notify program has no switch of its own: it is a key of the settings, not a hook.
		if userOrProject && !clients.IsCodexNotifyHook(ext) {
			return writeRule{off: store.HowSwitch, prepare: prepareCodexHook}, true
		}
	case model.KindSkill:
		// Discovery exposes one disabled state for path, name and bundled rules. Without
		// that provenance Offered cannot distinguish the disabled skills eligible for On.
		if userOrProject {
			// «Прибрати» moves the skill folder if no other app reads it.
			rule := writeRule{off: store.HowRule, prepare: prepareCodexSkill}
			if len(ext.AlsoIn) == 0 {
				rule.remove = store.HowMove
			}
			return rule, true
		}
	}
	return writeRule{}, false
}

func prepareCodexTable(e *env.Env, ext *model.Extension, act Action, how string) (*Change, error) {
	paths, spec := appPaths(e, ext.Client, "mcp", ext.Scope.Code())
	if len(paths) != 1 {
		return nil, ErrGone
	}
	plugin := ext.Kind == model.KindPlugin
	if !plugin && ext.File != paths[0] {
		return nil, ErrGone
	}
	loc := located{file: paths[0], format: formats.TOML, role: clients.RoleServer, on: true}
	before, doc, err := readDoc(e, loc)
	if err != nil {
		return nil, err
	}
	if plugin {
		key, err := codexPluginTableKey(doc.Root.Get("plugins"), ext.AppKey)
		if err != nil {
			return nil, err
		}
		loc.entry = writer.Keys("plugins", key)
	} else {
		entry, err := codexServerEntry(e, ext, doc, spec.ServersKey)
		if err != nil {
			return nil, err
		}
		loc.entry = entry
	}
	// Set can replace an existing scalar even in an inline table. Refuse those tables and
	// dotted declarations for all three actions, including a switch with an existing key.
	if at(doc.Root, loc.entry).Form != formats.FormHeader {
		return nil, writer.ErrUnsafe
	}
	loc.key = append(writer.Keys(loc.entry[0].Key, loc.entry[1].Key), writer.K("enabled"))
	var change *Change
	if how == store.HowTakeOut {
		change, err = takeOut(e, ext, act, loc)
	} else {
		change, err = flip(e, ext, act, loc)
	}
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(change.plan.Before, before) {
		return nil, writer.ErrChanged
	}
	if how == store.HowSwitch && at(doc.Root, loc.key) == nil {
		if err := codexCheckUndoDelete(change.plan, loc.key); err != nil {
			return nil, err
		}
	}
	return change, nil
}

// codexServerEntry finds a server's table in its config.toml with discovery's reader.
func codexServerEntry(e *env.Env, ext *model.Extension, doc *formats.Doc, serversKey string) (writer.Path, error) {
	key, err := serverKey(doc.Root.Get(serversKey), ext, codexServerIdentity)
	if err != nil {
		return nil, err
	}
	if ext.Scope == model.ScopeProject && !codexProjectServerPresent(e, ext) {
		return nil, ErrGone
	}
	return writer.Keys(serversKey, key), nil
}

// codexServerLoc locates a server for narrowing (narrow.go): its table, written with a header
// (an inline or dotted one is refused, as for every other Codex action).
func codexServerLoc(e *env.Env, ext *model.Extension) (located, error) {
	paths, spec := appPaths(e, ext.Client, "mcp", ext.Scope.Code())
	if len(paths) != 1 || ext.File != paths[0] {
		return located{}, ErrGone
	}
	loc := located{file: paths[0], format: formats.TOML, role: clients.RoleServer}
	before, doc, err := readDoc(e, loc)
	if err != nil {
		return located{}, err
	}
	loc.before, loc.read = before, true
	entry, err := codexServerEntry(e, ext, doc, spec.ServersKey)
	if err != nil {
		return located{}, err
	}
	if at(doc.Root, entry).Form != formats.FormHeader {
		return located{}, writer.ErrUnsafe
	}
	loc.entry = entry
	return loc, nil
}

// clients.codexServer delegates name and kind to ServerEntry with no reference syntax.
// Its Codex-specific fields do not take part in serverKey's identity comparison.
func codexServerIdentity(key string, entry *formats.Node, _ func(string) bool) (model.Extension, bool) {
	return clients.ServerEntry(key, entry, nil)
}

// Codex discovery is the authority on whether the current project is still trusted.
func codexProjectServerPresent(e *env.Env, ext *model.Extension) bool {
	for _, client := range clients.Registry {
		if client.Spec.ID != ext.Client {
			continue
		}
		for _, live := range clients.DiscoverOne(e, client).Extensions {
			if live.Scope == ext.Scope && live.Project == ext.Project && live.File == ext.File &&
				live.Name == ext.Name && live.Kind == ext.Kind {
				return true
			}
		}
	}
	return false
}

// clients.readCodexPlugin uses the sanitized full marketplace key as AppKey. A cache-only
// record has no configured table and must never acquire one through this action.
func codexPluginTableKey(plugins *formats.Node, appKey string) (string, error) {
	var key string
	matches := 0
	plugins.Each(func(raw string, entry *formats.Node) {
		if entry.Kind == formats.Object && sanitize.Line(raw) == appKey {
			key = raw
			matches++
		}
	})
	switch matches {
	case 0:
		return "", ErrNotOffered
	case 1:
		return key, nil
	default:
		return "", writer.ErrUnsafe
	}
}

func prepareCodexSkill(e *env.Env, ext *model.Extension, act Action, _ string) (*Change, error) {
	paths, _ := appPaths(e, ext.Client, "mcp", "user")
	if len(paths) != 1 {
		return nil, ErrNoFile
	}
	loc := located{file: paths[0], format: formats.TOML, role: "skill"}
	before, doc, err := readDoc(e, loc)
	if err != nil {
		return nil, err
	}
	skill := filepath.Join(ext.File, clients.SkillFile)
	if _, err := e.Stat(skill); err != nil {
		return nil, ErrGone
	}
	name := clients.CodexSkillName(e, ext)
	list, err := codexSkillRuleList(doc.Root)
	if err != nil {
		return nil, err
	}
	index, winner, useTilde := codexSkillRuleMatch(e, loc.file, skill, name, list)
	if act == On {
		// Only the path rule that turns the skill off is set back on: a name rule or the switch of
		// the shipped skills is the user's own choice for more than this skill.
		return prepareCodexSkillOn(e, ext, loc, before, list, index, winner)
	}
	if act != Off {
		return nil, ErrNotOffered
	}
	if winner != nil && !winner.Get("enabled").Bool {
		return nil, ErrNotOffered
	}
	if index >= 0 && list[index] != winner {
		// A later enabled name rule overrides the path rule. Editing that earlier rule
		// would produce a successful write without switching the skill off.
		return nil, writer.ErrUnsafe
	}

	var edit writer.Edit
	var was *bool
	if index >= 0 {
		entry := list[index]
		if entry.Form != formats.FormHeader {
			return nil, writer.ErrUnsafe
		}
		edit = writer.Set(append(codexSkillRuleAt(index), writer.K("enabled")), writer.Bool(false))
		value := entry.Get("enabled").Bool
		was = &value
	} else {
		index = len(list)
		spelling := skill
		if useTilde {
			if short := e.TildePath(skill); strings.HasPrefix(short, "~/") {
				spelling = filepath.FromSlash(short)
			}
		}
		// JSON quotes are valid in TOML basic strings once DEL is escaped as well.
		quoted, err := json.Marshal(spelling)
		if err != nil {
			return nil, err
		}
		text := strings.ReplaceAll(string(quoted), "\x7f", `\u007f`)
		edit = writer.AppendText("[[skills.config]]\npath = " + text + "\nenabled = false\n")
	}
	plan, err := writer.Make(loc.file, loc.format, before, edit)
	if err != nil {
		return nil, err
	}
	if was == nil {
		if err := codexCheckUndoDelete(plan, codexSkillRuleAt(index)); err != nil {
			return nil, err
		}
	}
	after, err := parseAfter(plan)
	if err != nil {
		return nil, err
	}
	entry := at(after, codexSkillRuleAt(index))
	selector, ok := entry.Get("path").Str()
	if !ok || codexResolvedSkillPath(e, selector, filepath.Dir(loc.file)) != e.RealPath(skill) {
		return nil, writer.ErrUnsafe
	}

	// The frame's rule undo callback has no Env. Keep the written selector's digest instead
	// of an array index so relocating the rule within the file does not break undo.
	loc.entry = writer.Keys("skills", "config", digest(selector))
	u := undoOf(ext, loc)
	u.Was = was
	copyData, err := json.Marshal(u)
	if err != nil {
		return nil, err
	}
	row := rowOf(e, ext, actionOf(act), store.HowRule, treeDigest(entry))
	row.File = e.TildePath(loc.file)
	return &Change{plan: plan, add: &row, copy: copyData}, nil
}

// A TOML insertion can add separators the writer's Delete does not restore exactly.
// Refuse such a plan before writing, while its inverse can still be checked.
func codexCheckUndoDelete(plan *writer.Plan, path writer.Path) error {
	inverse, err := writer.Make(plan.Path, plan.Format, plan.After, writer.Delete(path))
	if err != nil {
		return err
	}
	if !bytes.Equal(inverse.After, plan.Before) {
		return writer.ErrUnsafe
	}
	return nil
}

// codexSkillRuleList checks the shape discovery checks in clients.codexSkillsTableValid and
// clients.codexSkillRules. An invalid table makes Codex ignore every rule in it.
func codexSkillRuleList(root *formats.Node) ([]*formats.Node, error) {
	skills := root.Get("skills")
	if skills == nil {
		return nil, nil
	}
	if skills.Kind != formats.Object {
		return nil, writer.ErrUnsafe
	}
	if b := skills.Get("bundled"); b != nil && (b.Kind != formats.Object || !codexOptionalKind(b, "enabled", formats.Bool)) {
		return nil, writer.ErrUnsafe
	}
	if !codexOptionalKind(skills, "include_instructions", formats.Bool) {
		return nil, writer.ErrUnsafe
	}
	if n := skills.Get("max_context_tokens"); n != nil {
		value, err := strconv.ParseInt(n.Text, 0, 64)
		if n.Kind != formats.Number || err != nil || value <= 0 {
			return nil, writer.ErrUnsafe
		}
	}
	list := skills.Get("config")
	if list == nil {
		return nil, nil
	}
	if list.Kind != formats.Array || list.Form != formats.FormHeader {
		return nil, writer.ErrUnsafe
	}
	for _, entry := range list.Items {
		if entry.Kind != formats.Object || entry.Get("enabled") == nil ||
			!codexOptionalKind(entry, "enabled", formats.Bool) ||
			!codexOptionalKind(entry, "name", formats.String) || !codexOptionalKind(entry, "path", formats.String) {
			return nil, writer.ErrUnsafe
		}
	}
	return list.Items, nil
}

func codexOptionalKind(n *formats.Node, key string, kind formats.Kind) bool {
	value := n.Get(key)
	return value == nil || value.Kind == kind
}

func codexSkillRuleMatch(e *env.Env, config, skill, name string, list []*formats.Node) (index int, winner *formats.Node, tilde bool) {
	target := e.RealPath(skill)
	index = -1
	for i, entry := range list {
		path, hasPath := entry.Get("path").Str()
		ruleName, hasName := entry.Get("name").Str()
		switch {
		case hasPath && !hasName:
			tilde = tilde || path == "~" || strings.HasPrefix(path, "~/") ||
				e.OS == "windows" && strings.HasPrefix(path, `~\`)
			if codexResolvedSkillPath(e, path, filepath.Dir(config)) == target {
				index, winner = i, entry
			}
		case hasName && !hasPath:
			if strings.TrimSpace(ruleName) == name {
				winner = entry
			}
		}
	}
	return index, winner, tilde
}

// codexResolvedSkillPath is discovery's own resolution of a rule's path.
func codexResolvedSkillPath(e *env.Env, path, base string) string {
	return clients.CodexRulePath(e, path, base)
}

func codexSkillRuleAt(index int) writer.Path {
	return append(writer.Keys("skills", "config"), writer.I(index))
}

func init() {
	undoers[store.HowRule] = undoCodexSkill
}

func undoCodexSkill(u *undoFile, row store.HistoryRow, doc *formats.Doc, replace bool) (writer.Edit, error) {
	if row.App != "codex" || u.App != row.App || u.Role != "skill" || doc.Format != formats.TOML {
		return writer.Edit{}, ErrUndone
	}
	list, err := codexSkillRuleList(doc.Root)
	if err != nil {
		if !replace {
			return writer.Edit{}, ErrConflict
		}
		return writer.Edit{}, err
	}
	for i := len(list) - 1; i >= 0; i-- {
		entry := list[i]
		selector, ok := entry.Get("path").Str()
		if !ok || digest(selector) != u.key() {
			continue
		}
		if treeDigest(entry) != row.Digest && !replace {
			return writer.Edit{}, ErrConflict
		}
		path := codexSkillRuleAt(i)
		if u.Was == nil {
			return writer.Delete(path), nil
		}
		return writer.Set(append(path, writer.K("enabled")), writer.Bool(*u.Was)), nil
	}
	return writer.Edit{}, ErrConflict
}

// prepareCodexSkillOn sets the winning path rule of a skill that is off to enabled = true.
func prepareCodexSkillOn(e *env.Env, ext *model.Extension, loc located, before []byte, list []*formats.Node, index int, winner *formats.Node) (*Change, error) {
	if index < 0 || winner == nil || list[index] != winner || winner.Get("enabled").Bool || winner.Form != formats.FormHeader {
		return nil, ErrNotOffered
	}
	selector, _ := winner.Get("path").Str()
	plan, err := writer.Make(loc.file, loc.format, before, writer.Set(append(codexSkillRuleAt(index), writer.K("enabled")), writer.Bool(true)))
	if err != nil {
		return nil, err
	}
	after, err := parseAfter(plan)
	if err != nil {
		return nil, err
	}
	loc.entry = writer.Keys("skills", "config", digest(selector))
	u := undoOf(ext, loc)
	was := false
	u.Was = &was
	data, err := json.Marshal(u)
	if err != nil {
		return nil, err
	}
	row := rowOf(e, ext, actionOf(On), store.HowRule, treeDigest(at(after, codexSkillRuleAt(index))))
	row.File = e.TildePath(loc.file)
	return &Change{plan: plan, add: &row, copy: data}, nil
}
