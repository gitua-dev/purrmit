package clients

import (
	"strconv"
	"strings"

	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
)

// Hooks of Codex. What the vendor says (read 2026-12-04):
//   - learn.chatgpt.com/docs/hooks (developers.openai.com/codex/hooks redirects there): the
//     files are /etc/codex/hooks.json (macOS, Linux) or %ProgramData%\OpenAI\Codex\hooks.json
//     (Windows), $CODEX_HOME/hooks.json (default ~/.codex/hooks.json) and, in a trusted
//     project, .codex/hooks.json; each layer may also hold hooks inline under [hooks] of its
//     config.toml. Project layers load only from trusted projects, user and system hooks load
//     anyway. Hooks are ON by default; [features] hooks = false turns them off
//     (codex_hooks is the deprecated alias). A matcher group has an optional matcher and a
//     "hooks" list; command and mcp_tool handlers run, prompt and agent are skipped. Only
//     command handlers are listed here;
//   - learn.chatgpt.com/docs/config-file/config-reference: features.hooks, the [hooks] table
//     ("same event schema as hooks.json") and, for a command handler, commandWindows
//     (alias command_windows), "a Windows-only command override";
//   - github.com/openai/codex, codex-rs/config/src/hook_config.rs and
//     codex-rs/hooks/src/engine/discovery.rs (main): [hooks.state."<key>"] holds enabled and
//     trusted_hash; the key is "<source file>:<event>:<group>:<handler>" (the test of the
//     discovery code writes it as "{source_path}:pre_tool_use:0:0"); a hook runs unless
//     "enabled" is false, a managed hook ignores the entry, and a hook whose trusted_hash is
//     missing or differs from the hash of its definition is listed but does not run.
//
// Seen on a real machine: of 15 hooks in hooks.json the 9 that
// were reviewed in Codex have an entry with enabled = true and trusted_hash = "sha256:<64 hex>",
// each written twice (the path with "\" and with "/"); the 6 that were never reviewed have no
// entry at all. The hooks page says: "Non-managed hooks must be reviewed and trusted before they
// run." So a hook without a trusted_hash is listed as waiting for the user's approval in Codex
// (model.StateNotApproved), not as on.
//
// Not settled by any page, so not done: the hash itself (what is hashed is not documented, so a
// stored hash is taken as still matching), the indexes of group and handler (read here as the
// positions in the file's own arrays, the way the test of the discovery code shows them),
// managed hooks of requirements.toml, the key of a plugin's hook (plugin hooks are listed as on).

// codexLayers is what discovery already read of the user's and the project's config.toml: the
// hooks need the same documents (the switch, the state entries, the inline tables) and must not
// look at the files a second time. projectDoc is nil for a project that is not trusted and when
// the project file is the user file (purrmit started in the home folder).
type codexLayers struct {
	userDoc, projectDoc *formats.Doc
	userCfg, projectCfg string
	trusted             bool
}

// codexHooks reads every hook file and inline table of the Codex layers that load.
func codexHooks(ctx *Context, layers codexLayers) {
	goos := ctx.Env.OS
	userDoc, userCfg, trusted := layers.userDoc, layers.userCfg, layers.trusted
	projectDoc, projectCfg := layers.projectDoc, layers.projectCfg

	off := codexHooksOff(userDoc, projectDoc)
	// Codex's hook_states_from_stack only takes state from the user and session flags.
	states := codexHookStates(goos, userDoc)

	read := map[string]bool{}
	reader := func(scope model.Scope, scopeName string) {
		paths, _ := ctx.Paths("hooks", scopeName)
		for _, path := range paths {
			if read[path] {
				continue
			}
			read[path] = true
			doc := ctx.ReadDoc(path, formats.JSON)
			if doc == nil {
				continue
			}
			base := model.Extension{Scope: scope, File: path}
			if scope == model.ScopeProject {
				base.Project = ctx.Env.Cwd
			}
			addCodexHooks(ctx, doc.Root.Get("hooks"), base, off, states)
		}
	}
	reader(model.ScopeManaged, "managed")
	reader(model.ScopeUser, "user")
	if userDoc != nil {
		addCodexHooks(ctx, userDoc.Root.Get("hooks"), model.Extension{Scope: model.ScopeUser, File: userCfg}, off, states)
	}
	if trusted {
		reader(model.ScopeProject, "project")
		if projectDoc != nil {
			addCodexHooks(ctx, projectDoc.Root.Get("hooks"), model.Extension{Scope: model.ScopeProject, Project: ctx.Env.Cwd, File: projectCfg}, off, states)
		}
	}
}

// The closest layer wins for the global feature switch.
func codexHooksOff(docs ...*formats.Doc) bool {
	off := false
	for _, doc := range docs {
		if v, ok := codexFeatureHooks(doc); ok {
			off = !v
		}
	}
	return off
}

// codexFeatureHooks reads [features] hooks (or its deprecated alias codex_hooks).
func codexFeatureHooks(doc *formats.Doc) (value, set bool) {
	if doc == nil {
		return false, false
	}
	features := doc.Root.Get("features")
	for _, key := range []string{"hooks", "codex_hooks"} {
		if n := features.Get(key); n != nil && n.Kind == formats.Bool {
			return n.Bool, true
		}
	}
	return false, false
}

// hookStateKey is a parsed key of [hooks.state."<key>"].
type hookStateKey struct {
	file, event    string
	group, handler int
}

// hookState is what [hooks.state] says about one hook.
type hookState struct {
	// off: enabled = false. trusted: a trusted_hash is stored, the user reviewed the hook.
	off, trusted bool
}

// How Codex treats a handler.
const (
	handlerLive    = iota // runs
	handlerPending        // waits for the user's review in Codex
	handlerOff            // switched off
)

// codexHookStates collects the user state for each hook. Two spellings of one path
// are one hook, and what either says counts.
func codexHookStates(goos string, doc *formats.Doc) map[hookStateKey]hookState {
	out := map[hookStateKey]hookState{}
	if doc == nil {
		return out
	}
	doc.Root.Path("hooks", "state").Each(func(key string, entry *formats.Node) {
		k, ok := parseHookStateKey(goos, key)
		if !ok || entry == nil || entry.Kind != formats.Object {
			return
		}
		st := out[k]
		if on := entry.Get("enabled"); on != nil && on.Kind == formats.Bool && !on.Bool {
			st.off = true
		}
		if hash, ok := entry.Get("trusted_hash").Str(); ok && hash != "" {
			st.trusted = true
		}
		out[k] = st
	})
	return out
}

// parseHookStateKey splits "<file>:<event>:<group>:<handler>" from the right (a Windows path has
// a colon of its own) and brings the parts to a form that two spellings of one hook share.
func parseHookStateKey(goos, key string) (hookStateKey, bool) {
	parts := strings.Split(key, ":")
	if len(parts) < 4 {
		return hookStateKey{}, false
	}
	n := len(parts)
	group, err1 := strconv.Atoi(parts[n-2])
	handler, err2 := strconv.Atoi(parts[n-1])
	if err1 != nil || err2 != nil || group < 0 || handler < 0 {
		return hookStateKey{}, false
	}
	return hookStateKey{
		file:    normalizeProjectPath(goos, strings.Join(parts[:n-3], ":")),
		event:   eventLabel(parts[n-3]),
		group:   group,
		handler: handler,
	}, true
}

// eventLabel makes "PreToolUse" and "pre_tool_use" the same text.
func eventLabel(event string) string {
	return strings.ToLower(strings.ReplaceAll(event, "_", ""))
}

// addCodexHooks records the hooks of one event map: the table of a hooks.json or an inline
// [hooks] table. Only a handler that runs stays in its record's events: one that [hooks.state]
// switches off, or that the user has not reviewed in Codex, is left out. A program with nothing
// left is listed as waiting for approval when a review would start it, as disabled otherwise.
// managed hooks ignore the entries.
func addCodexHooks(ctx *Context, events *formats.Node, base model.Extension, off bool, states map[hookStateKey]hookState) {
	if events == nil || events.Kind != formats.Object {
		return
	}
	if off {
		base.State = model.StateDisabled
	}
	file := normalizeProjectPath(ctx.Env.OS, base.File)
	classify := func(event string, group, handler int) int {
		if base.Scope == model.ScopeManaged {
			return handlerLive
		}
		switch st := states[hookStateKey{file: file, event: eventLabel(event), group: group, handler: handler}]; {
		case st.off:
			return handlerOff
		case !st.trusted:
			return handlerPending
		}
		return handlerLive
	}
	all, live, pending := codexEventViews(ctx.Env.OS, events, classify)
	waiting := map[string]bool{}
	for _, r := range hookRecords(pending, base, false) {
		waiting[r.Program] = true
	}
	recs, capped := liveHookRecordsCapped(all, live, base, false, true)
	if capped {
		ctx.res.Problems = append(ctx.res.Problems, Problem{File: base.File, HooksCut: maxHooksPerFile})
	}
	for _, ext := range recs {
		if ext.State == model.StateDisabled && !off && waiting[ext.Program] {
			ext.State = model.StateNotApproved
		}
		ctx.Add(ext)
	}
}

// codexEventViews copies an event map three times: with every handler, with those that run, and
// with those that wait for a review (classify says which is which). On Windows a handler's
// commandWindows takes the place of its command, as Codex does, so the program that is listed is
// the one that runs.
func codexEventViews(goos string, events *formats.Node, classify func(event string, group, handler int) int) (all, live, pending *formats.Node) {
	return codexEventViewsAt(goos, events, classify, nil)
}

// When places is supplied it maps the compacted all view back to indexes in the source.
func codexEventViewsAt(goos string, events *formats.Node, classify func(event string, group, handler int) int, places map[HookAt]HookAt) (all, live, pending *formats.Node) {
	a, l, p := newEventMap(), newEventMap(), newEventMap()
	events.Each(func(event string, groups *formats.Node) {
		if groups.Kind != formats.Array {
			return
		}
		for gi, group := range groups.Items {
			list := group.Get("hooks")
			if list == nil || list.Kind != formats.Array {
				continue
			}
			allList := &formats.Node{Kind: formats.Array}
			liveList := &formats.Node{Kind: formats.Array}
			pendingList := &formats.Node{Kind: formats.Array}
			viewGroup := 0
			if i, ok := a.index[event]; ok {
				viewGroup = len(a.node.Members[i].Value.Items)
			}
			for hi, handler := range list.Items {
				if !codexRuns(handler) {
					continue
				}
				handler = codexHandler(goos, handler)
				if places != nil {
					places[HookAt{event, viewGroup, len(allList.Items)}] = HookAt{event, gi, hi}
				}
				allList.Items = append(allList.Items, handler)
				switch classify(event, gi, hi) {
				case handlerLive:
					liveList.Items = append(liveList.Items, handler)
				case handlerPending:
					pendingList.Items = append(pendingList.Items, handler)
				}
			}
			a.add(event, withFields(group, map[string]*formats.Node{"hooks": allList}))
			l.add(event, withFields(group, map[string]*formats.Node{"hooks": liveList}))
			p.add(event, withFields(group, map[string]*formats.Node{"hooks": pendingList}))
		}
	})
	return a.node, l.node, p.node
}

// codexRuns reports whether Codex runs a handler: command and mcp_tool handlers run, prompt and
// agent ones are parsed and skipped (developers.openai.com/codex/hooks, read 2026-12-07), so they
// are no hooks of it. A handler of another shape is passed on: the reader skips what it does not
// know.
func codexRuns(handler *formats.Node) bool {
	typ, _ := handler.Get("type").Str()
	return !codexSkips(typ)
}

// codexSkips names the handler types Codex does not run.
func codexSkips(typ string) bool {
	return typ == model.HandlerPrompt || typ == model.HandlerAgent || typ == model.HandlerHTTP
}

// codexHandler applies the Windows override of a command handler.
func codexHandler(goos string, handler *formats.Node) *formats.Node {
	if goos != "windows" || handler == nil || handler.Kind != formats.Object {
		return handler
	}
	for _, key := range []string{"commandWindows", "command_windows"} {
		if s, ok := handler.Get(key).Str(); ok && s != "" {
			return withFields(handler, map[string]*formats.Node{"command": {Kind: formats.String, Text: s}})
		}
	}
	return handler
}
