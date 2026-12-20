package store_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/store"
)

func TestViewRoundTrip(t *testing.T) {
	e := envtest.Home(t, "")
	if v := store.LoadView(e); len(v.Groups) != 0 {
		t.Fatalf("missing file: %+v", v)
	}
	if e.Exists(e.StateDir()) {
		t.Fatal("loading must not create the state directory")
	}
	want := store.View{Groups: map[string]store.GroupState{
		"home/fine":             {Open: false},
		"home/look":             {Open: false, Held: []string{"0123456789abcdef0123456789abcdef"}},
		"app/claude-code/hooks": {Open: true},
	}}
	if err := store.SaveView(e, want); err != nil {
		t.Fatal(err)
	}
	got := store.LoadView(e)
	want.Schema = store.SchemaVersion
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("after save: %+v, want %+v", got, want)
	}
	info, err := os.Stat(filepath.Join(e.StateDir(), "view.json"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("view file mode = %v, %v; want 0600", info.Mode().Perm(), err)
	}
	dir, _ := os.Stat(e.StateDir())
	if dir.Mode().Perm() != 0o700 {
		t.Errorf("state directory mode = %v, want 0700", dir.Mode().Perm())
	}
	// The file holds what it was given and nothing else (the screens' test checks that what
	// they give holds no name: internal/tui, TestGroupMemory).
	data, _ := os.ReadFile(filepath.Join(e.StateDir(), "view.json"))
	if strings.Count(string(data), "\"open\"") != 3 {
		t.Errorf("unexpected content:\n%s", data)
	}
}

// Anything but a readable file of this schema means the defaults, never an error; the file is
// left as it is until the next save.
func TestViewMalformed(t *testing.T) {
	for _, tc := range []struct{ name, data string }{
		{"empty", ""},
		{"not json", "{not json"},
		{"array", "[1, 2]"},
		{"no schema", `{"groups": {"home/fine": {"open": true}}}`},
		{"newer schema", `{"schema": 99, "groups": {"home/fine": {"open": true}}}`},
		{"older schema", `{"schema": 0, "groups": {"home/fine": {"open": true}}}`},
		{"wrong types", `{"schema": 1, "groups": {"home/fine": {"open": "yes"}}}`},
		{"groups not a map", `{"schema": 1, "groups": 5}`},
		{"binary", "\x00\xff\xfe"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := envtest.Home(t, "")
			if err := os.MkdirAll(e.StateDir(), 0o700); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(e.StateDir(), "view.json")
			if err := os.WriteFile(path, []byte(tc.data), 0o600); err != nil {
				t.Fatal(err)
			}
			if v := store.LoadView(e); len(v.Groups) != 0 {
				t.Errorf("%q gives %+v, want the defaults", tc.data, v)
			}
			if data, _ := os.ReadFile(path); string(data) != tc.data {
				t.Error("loading changed the file")
			}
		})
	}
}

// An open group keeps no list of what it held; an empty key and a held item that is no digest
// are dropped.
func TestViewTidy(t *testing.T) {
	e := envtest.Home(t, "")
	if err := os.MkdirAll(e.StateDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	data := `{"schema": 1, "groups": {"": {"open": true}, "home/look": {"open": true, "held": ["x"]}, "home/fine": {"open": false, "held": ["y"]}}}`
	if err := os.WriteFile(filepath.Join(e.StateDir(), "view.json"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	v := store.LoadView(e)
	want := map[string]store.GroupState{"home/look": {Open: true}, "home/fine": {}}
	if !reflect.DeepEqual(v.Groups, want) {
		t.Errorf("%+v, want %+v", v.Groups, want)
	}
}

// A bad value neither overrides a default nor gets written back. Only known group keys
// whose objects hold an explicit "open" field survive. "held" keeps only digests.
func TestViewEntries(t *testing.T) {
	const d1, d2 = "0123456789abcdef0123456789abcdef", "fedcba9876543210fedcba9876543210"
	for _, tc := range []struct {
		name, groups string
		want         map[string]store.GroupState
	}{
		{"null value", `{"home/apps": null}`, nil},
		{"open missing", `{"home/apps": {}}`, nil},
		{"open null", `{"home/apps": {"open": null}}`, nil},
		{"open not a bool", `{"home/apps": {"open": 0}}`, nil},
		{"value not an object", `{"home/apps": false}`, nil},
		{"value an array", `{"home/apps": [true]}`, nil},
		{"unknown home key", `{"home/other": {"open": false}}`, nil},
		{"unknown kind", `{"app/codex/agents": {"open": false}}`, nil},
		{"bad app id", `{"app/Codex X/hooks": {"open": false}}`, nil},
		{"too many parts", `{"app/codex/hooks/x": {"open": false}}`, nil},
		{"plain text key", `{"agent-hub": {"open": false, "held": ["agent-hub"]}}`, nil},
		{"held plain text dropped", `{"home/look": {"open": false, "held": ["agent-hub", "` + d1 + `", 7, null, "~/.claude"]}}`,
			map[string]store.GroupState{"home/look": {Held: []string{d1}}}},
		{"held problem key kept", `{"home/look": {"open": false, "held": ["problem:` + d2 + `"]}}`,
			map[string]store.GroupState{"home/look": {Held: []string{"problem:" + d2}}}},
		{"held not an array", `{"home/look": {"open": false, "held": "` + d1 + `"}}`,
			map[string]store.GroupState{"home/look": {}}},
		{"held duplicates", `{"home/look": {"open": false, "held": ["` + d1 + `", "` + d1 + `"]}}`,
			map[string]store.GroupState{"home/look": {Held: []string{d1}}}},
		{"good next to bad", `{"home/apps": null, "home/fine": {"open": true}, "app/claude-code/allow-rules": {"open": false}}`,
			map[string]store.GroupState{"home/fine": {Open: true}, "app/claude-code/allow-rules": {}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := envtest.Home(t, "")
			if err := os.MkdirAll(e.StateDir(), 0o700); err != nil {
				t.Fatal(err)
			}
			data := `{"schema": 1, "groups": ` + tc.groups + `}`
			if err := os.WriteFile(filepath.Join(e.StateDir(), "view.json"), []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
			v := store.LoadView(e)
			if len(v.Groups) != len(tc.want) || len(tc.want) > 0 && !reflect.DeepEqual(v.Groups, tc.want) {
				t.Fatalf("%s gives %+v, want %+v", tc.groups, v.Groups, tc.want)
			}
			// A save writes back only what survived.
			if err := store.SaveView(e, v); err != nil {
				t.Fatal(err)
			}
			if again := store.LoadView(e); len(again.Groups) != len(tc.want) {
				t.Errorf("after a save: %+v", again.Groups)
			}
		})
	}
}
