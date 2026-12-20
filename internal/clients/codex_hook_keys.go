package clients

import (
	"path/filepath"
	"strings"

	"github.com/gitua-dev/purrmit/internal/formats"
)

// CodexHookTarget is the handler a hooks.state key names in its source file: the event's key as
// the source writes it, the group the handler sits in and the handler itself, as parsed.
type CodexHookTarget struct {
	Event          string
	Group, Handler *formats.Node
}

// ParseCodexHookSource parses a file Codex reads hook handlers from: the inline [hooks] of a
// config.toml or a hooks.json, the way discovery reads each (an empty hooks.json is an empty map).
func ParseCodexHookSource(file string, data []byte) (*formats.Doc, error) {
	format := formats.JSON
	if strings.EqualFold(filepath.Ext(file), ".toml") {
		format = formats.TOML
	}
	return formats.Parse(emptyAsNothing(data, format), format)
}

// CodexHookKeyTarget finds the handler a hooks.state key "<file>:<event>:<group>:<handler>" names
// in source, the parsed sourceFile. The indexes count every handler and group of the file, those
// Codex skips included, as Codex numbers them (CodexHookHandlers). ok is false when the key names
// another file, no handler, or an event two keys of the map spell alike.
func CodexHookKeyTarget(goos, sourceFile string, source *formats.Doc, key string) (CodexHookTarget, bool) {
	k, ok := parseHookStateKey(goos, key)
	if !ok || source == nil || k.file != normalizeProjectPath(goos, sourceFile) {
		return CodexHookTarget{}, false
	}
	events := source.Root.Get("hooks")
	if events == nil || events.Kind != formats.Object {
		return CodexHookTarget{}, false
	}
	var out CodexHookTarget
	found := 0
	for _, m := range events.Members {
		if eventLabel(m.Key) != k.event {
			continue
		}
		found++
		groups := m.Value
		if groups == nil || groups.Kind != formats.Array || k.group >= len(groups.Items) {
			continue
		}
		group := groups.Items[k.group]
		list := group.Get("hooks")
		if group.Kind != formats.Object || list == nil || list.Kind != formats.Array || k.handler >= len(list.Items) {
			continue
		}
		out = CodexHookTarget{Event: m.Key, Group: group, Handler: list.Items[k.handler]}
	}
	if found != 1 || out.Handler == nil {
		return CodexHookTarget{}, false
	}
	return out, true
}
