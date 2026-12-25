package store

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/gitua-dev/purrmit/internal/env"
)

// View is what the screens keep between launches: which groups of a list the user opened or
// closed. It stores interface preferences:
// a missing, damaged or newer file means the defaults, and nothing is reported.
//
// Like seen.json it holds no name, path or command in clear: a group key is made of fixed words
// and an app's identifier ("home/look", "app/claude-code/hooks"), and Held lists the digests the
// verdict memory keys things by.
type View struct {
	Schema int                   `json:"schema"`
	Groups map[string]GroupState `json:"groups"`
}

// GroupState is the user's last choice about one group.
type GroupState struct {
	Open bool `json:"open"`
	// Held are the keys of the bad and worth-a-look things the group held when the user closed
	// it. A closed group that holds such a thing not in Held is shown open again.
	Held []string `json:"held,omitempty"`
}

func viewPath(e *env.Env) string { return filepath.Join(e.StateDir(), "view.json") }

// HomeGroups are the keys of Overview's groups.
var HomeGroups = []string{"home/bad", "home/look", "home/updated", "home/fine", "home/off", "home/apps"}

// GroupKinds are the identifiers of the groups of an app's page: "app/<app id>/<kind>".
var GroupKinds = []string{"skills", "hooks", "servers", "plugins", "allow-rules", "settings"}

var (
	appID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	// heldKey is the shape of verdict.ItemKey: a digest, or a digest of an unreadable file.
	heldKey = regexp.MustCompile(`^(problem:)?[0-9a-f]{32}$`)
)

// ValidGroupKey reports whether k is the key of a group the screens know.
func ValidGroupKey(k string) bool {
	if slices.Contains(HomeGroups, k) {
		return true
	}
	parts := strings.Split(k, "/")
	return len(parts) == 3 && parts[0] == "app" && appID.MatchString(parts[1]) && slices.Contains(GroupKinds, parts[2])
}

// LoadView reads the state of the screens. Anything but a readable file of this schema gives the
// empty view, which means the defaults of every group; a damaged file stays as it is until the
// next SaveView. Inside a good file every entry is checked on its own: one with an unknown key,
// a value that is not an object or no explicit "open" true or false is dropped (its group takes
// its default), and of "held" only the items shaped as verdict.ItemKey makes them are kept. A
// toggle then writes back only what survived.
func LoadView(e *env.Env) View {
	data, err := e.ReadFile(viewPath(e))
	if err != nil {
		return View{}
	}
	var raw struct {
		Schema int                        `json:"schema"`
		Groups map[string]json.RawMessage `json:"groups"`
	}
	if err := json.Unmarshal(data, &raw); err != nil || raw.Schema != SchemaVersion {
		return View{}
	}
	v := View{Schema: raw.Schema}
	for k, msg := range raw.Groups {
		g, ok := groupState(msg)
		if !ok || !ValidGroupKey(k) {
			continue
		}
		if v.Groups == nil {
			v.Groups = map[string]GroupState{}
		}
		v.Groups[k] = g
	}
	return v
}

// groupState reads one entry of the groups; ok is false when it has no explicit "open".
func groupState(msg json.RawMessage) (GroupState, bool) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(msg, &fields) != nil || fields == nil {
		return GroupState{}, false
	}
	var g GroupState
	if json.Unmarshal(fields["open"], &g.Open) != nil || fields["open"] == nil || string(fields["open"]) == "null" {
		return GroupState{}, false
	}
	if g.Open {
		return g, true
	}
	var held []json.RawMessage
	if json.Unmarshal(fields["held"], &held) != nil {
		return g, true
	}
	for _, h := range held {
		var key string
		if json.Unmarshal(h, &key) == nil && heldKey.MatchString(key) && !slices.Contains(g.Held, key) {
			g.Held = append(g.Held, key)
		}
	}
	return g, true
}

// SaveView writes the state of the screens, readable by the user alone.
func SaveView(e *env.Env, v View) error {
	v.Schema = SchemaVersion
	if v.Groups == nil {
		v.Groups = map[string]GroupState{}
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := e.MkdirAll(e.StateDir(), 0o700); err != nil {
		return err
	}
	return e.WriteFileAtomic(viewPath(e), append(data, '\n'), 0o600)
}
