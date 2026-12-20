package clients

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
)

// IsCodexNotifyHook reports the separate notify program, which has no hooks.state switch.
func IsCodexNotifyHook(ext *model.Extension) bool {
	return len(ext.Events) == 1 && ext.Events[0].Name == codexNotifyEvent
}

// CodexHookSwitch identifies one handler and all spellings of its state key in the user config.
// If no key exists, Keys holds the spelling to use for a new state table.
type CodexHookSwitch struct {
	At        HookAt
	Keys      []string
	Off, Live bool
}

// CodexHookHandlers finds the program again using the same all view and identity as discovery.
// found is false for a stale record. writable is false if the feature is globally disabled,
// discovery capped the handler list, or the handler's persisted event label is unknown.
func CodexHookHandlers(e *env.Env, ext *model.Extension, userFile string, userDoc *formats.Doc) (switches []CodexHookSwitch, sourceBytes []byte, found, writable bool) {
	ctx := &Context{Env: e, Spec: codex().Spec, res: &AppResult{}}
	trusted := codexProjectTrusted(e.OS, e.Cwd, userDoc)
	projects, _ := ctx.Paths("mcp", "project")
	var projectDoc *formats.Doc
	projectFile := ""
	if trusted && len(projects) == 1 && projects[0] != userFile {
		projectFile = projects[0]
		projectDoc = ctx.ReadDoc(projectFile, formats.TOML)
	}
	var source *formats.Doc
	switch {
	case ext.Scope == model.ScopeUser && ext.File == userFile:
		source = userDoc
	case ext.Scope == model.ScopeProject && ext.File == projectFile && projectFile != "":
		source = projectDoc
	case ext.Scope == model.ScopeUser || (ext.Scope == model.ScopeProject && trusted):
		paths, _ := ctx.Paths("hooks", ext.Scope.Code())
		if slices.Contains(paths, ext.File) {
			userHooks, _ := ctx.Paths("hooks", "user")
			if ext.Scope != model.ScopeProject || !slices.Contains(userHooks, ext.File) {
				source = ctx.ReadDoc(ext.File, formats.JSON)
			}
		}
	}
	if source == nil {
		return nil, nil, false, false
	}

	places := map[HookAt]HookAt{}
	all, _, _ := codexEventViewsAt(e.OS, source.Root.Get("hooks"), func(string, int, int) int {
		return handlerLive
	}, places)
	var byRecord [][]HookAt
	recs, capped := hookRecordsAt(all, model.Extension{}, false, nil, true, func(i int, p HookAt) {
		for len(byRecord) <= i {
			byRecord = append(byRecord, nil)
		}
		byRecord[i] = append(byRecord[i], places[p])
	})
	for i, rec := range recs {
		if rec.Program == ext.Program {
			if capped || codexHooksOff(userDoc, projectDoc) {
				return nil, nil, true, false
			}
			switches, ok := codexSwitches(e.OS, ext.File, userDoc, byRecord[i])
			return switches, source.Source, true, ok
		}
	}
	return nil, nil, false, false
}

func codexSwitches(goos, file string, userDoc *formats.Doc, places []HookAt) ([]CodexHookSwitch, bool) {
	filePath := normalizeProjectPath(goos, file)
	state := codexHookStates(goos, userDoc)
	keys := map[hookStateKey][]string{}
	var spellings []string
	if userDoc != nil {
		userDoc.Root.Path("hooks", "state").Each(func(key string, _ *formats.Node) {
			k, ok := parseHookStateKey(goos, key)
			if !ok || k.file != filePath {
				return
			}
			keys[k] = append(keys[k], key)
			source := strings.Split(key, ":")
			spelling := strings.Join(source[:len(source)-3], ":")
			if !slices.Contains(spellings, spelling) {
				spellings = append(spellings, spelling)
			}
		})
	}
	// A new key takes every spelling Codex wrote for the other keys of this file (a Windows
	// machine wrote each key with "\" and with "/", and which one it reads back is not
	// documented), else forward slashes.
	if len(spellings) == 0 {
		spellings = []string{filepath.ToSlash(file)}
	}
	out := make([]CodexHookSwitch, 0, len(places))
	seen := map[hookStateKey]bool{}
	for _, place := range places {
		key := hookStateKey{filePath, eventLabel(place.Event), place.Group, place.Handler}
		label, ok := codexStateEvents[key.event]
		if !ok || seen[key] {
			return nil, false
		}
		seen[key] = true
		raw := keys[key]
		if len(raw) == 0 {
			for _, spelling := range spellings {
				raw = append(raw, fmt.Sprintf("%s:%s:%d:%d", spelling, label, key.group, key.handler))
			}
		}
		st := state[key]
		out = append(out, CodexHookSwitch{At: place, Keys: raw, Off: st.off, Live: !st.off && st.trusted})
	}
	return out, true
}

// Persisted event labels from Codex hooks/src/lib.rs, hook_event_key_label.
var codexStateEvents = map[string]string{
	"pretooluse": "pre_tool_use", "permissionrequest": "permission_request",
	"posttooluse": "post_tool_use", "precompact": "pre_compact", "postcompact": "post_compact",
	"premodelrequest": "pre_model_request", "postmodelrequest": "post_model_request",
	"sessionstart": "session_start", "sessionend": "session_end", "userpromptsubmit": "user_prompt_submit",
	"subagentstart": "subagent_start", "subagentstop": "subagent_stop", "stop": "stop", "interrupt": "interrupt",
}
