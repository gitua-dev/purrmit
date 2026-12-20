package actions_test

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/actions"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
	"github.com/gitua-dev/purrmit/internal/writer"
)

// snapshot is every file of the home outside purrmit's own state folder.
func snapshot(t *testing.T, e *env.Env) map[string][]byte {
	t.Helper()
	state := e.StateDir()
	out := map[string][]byte{}
	err := filepath.WalkDir(e.Home, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == state {
			return filepath.SkipDir
		}
		if d.Type().IsRegular() {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			out[path] = data
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func formatOf(path string) (formats.Format, bool) {
	switch {
	case strings.HasSuffix(path, ".toml"):
		return formats.TOML, true
	case strings.HasSuffix(path, ".json"):
		return formats.JSONC, true
	}
	return 0, false
}

// sameFiles fails unless every file is as it was: the same bytes, or for a settings file the same
// tree (an entry put back at the end of its map). A file the action created may stay behind
// holding only empty maps and lists.
func sameFiles(t *testing.T, what string, before, after map[string][]byte) {
	t.Helper()
	for path, old := range before {
		now, ok := after[path]
		switch {
		case !ok:
			t.Errorf("%s: %s is gone", what, path)
		case string(now) == string(old):
		default:
			f, isConfig := formatOf(path)
			a, errA := formats.Parse(old, f)
			b, errB := formats.Parse(now, f)
			if errA == nil && errB == nil && ccSettings(path) {
				normalHooks(a.Root)
				normalHooks(b.Root)
			}
			if !isConfig || errA != nil || errB != nil || !sameTree(a.Root, b.Root) {
				t.Errorf("%s: %s changed", what, path)
			}
		}
	}
	for path, now := range after {
		if _, ok := before[path]; ok {
			continue
		}
		f, _ := formatOf(path)
		doc, err := formats.Parse(now, f)
		if err != nil || !empty(doc.Root) {
			t.Errorf("%s: %s was left behind", what, path)
		}
	}
}

// ccSettings reports a Claude Code settings file, whose hooks the undo puts back as one group
// per handler at the end of its event.
func ccSettings(path string) bool {
	base := filepath.Base(path)
	return (base == "settings.json" || base == "settings.local.json") && filepath.Base(filepath.Dir(path)) == ".claude"
}

// normalHooks rewrites the hook map of a settings root into what Claude Code runs: per event, one
// group per handler (the group's other members with that handler alone), in a fixed order. Two
// files with the same normal hooks run the same hooks.
func normalHooks(root *formats.Node) {
	hooks := root.Get("hooks")
	if hooks == nil || hooks.Kind != formats.Object {
		return
	}
	for i, m := range hooks.Members {
		if m.Value.Kind != formats.Array {
			continue
		}
		var items []*formats.Node
		for _, group := range m.Value.Items {
			list := group.Get("hooks")
			if group.Kind != formats.Object || list == nil || list.Kind != formats.Array {
				items = append(items, group)
				continue
			}
			for _, h := range list.Items {
				one := &formats.Node{Kind: formats.Object}
				for _, gm := range group.Members {
					if gm.Key != "hooks" {
						one.Members = append(one.Members, gm)
					}
				}
				one.Members = append(one.Members, formats.Member{Key: "hooks", Value: &formats.Node{Kind: formats.Array, Items: []*formats.Node{h}}})
				items = append(items, one)
			}
		}
		slices.SortStableFunc(items, func(a, b *formats.Node) int { return strings.Compare(canon(a), canon(b)) })
		hooks.Members[i].Value = &formats.Node{Kind: formats.Array, Items: items}
	}
}

// canon is a node as text with object keys in order, for sorting.
func canon(n *formats.Node) string {
	var b strings.Builder
	var walk func(*formats.Node)
	walk = func(n *formats.Node) {
		fmt.Fprintf(&b, "%d:%q:%t", n.Kind, n.Text, n.Bool)
		b.WriteString("[")
		for _, it := range n.Items {
			walk(it)
		}
		b.WriteString("]{")
		ms := slices.Clone(n.Members)
		slices.SortStableFunc(ms, func(a, b formats.Member) int { return strings.Compare(a.Key, b.Key) })
		for _, m := range ms {
			fmt.Fprintf(&b, "%q=", m.Key)
			walk(m.Value)
		}
		b.WriteString("}")
	}
	walk(n)
	return b.String()
}

func empty(n *formats.Node) bool {
	switch n.Kind {
	case formats.Object:
		for _, m := range n.Members {
			if !empty(m.Value) {
				return false
			}
		}
		return true
	case formats.Array:
		return len(n.Items) == 0
	}
	return false
}

// checkFootprint checks the actual filesystem changes after a single action or undo. Only the
// plan's original byte splices may change a config. A move may affect its source and destination.
func checkFootprint(t *testing.T, c *actions.Change, before, after map[string][]byte) {
	t.Helper()
	plan, from, to := actions.ChangeFootprint(c)
	if plan != nil {
		old, hadFile := before[plan.Path]
		got, hasFile := after[plan.Path]
		if hadFile != (plan.Before != nil) || !bytes.Equal(old, plan.Before) || !hasFile ||
			!plan.PreservesUntouchedBytes(old, got) || !bytes.Equal(got, plan.After) {
			t.Errorf("written bytes differ from planned splices in %s", plan.Path)
		}
	}
	canChange := func(path string) bool {
		if plan != nil && path == plan.Path {
			return true
		}
		for _, dir := range []string{from, to} {
			if dir != "" && (path == dir || strings.HasPrefix(path, dir+string(filepath.Separator))) {
				return true
			}
		}
		return false
	}
	for path, old := range before {
		got, exists := after[path]
		if !canChange(path) && (!exists || !bytes.Equal(old, got)) {
			t.Errorf("unrelated file changed: %s", path)
		}
	}
	for path := range after {
		if _, existed := before[path]; !existed && !canChange(path) {
			t.Errorf("unrelated file created: %s", path)
		}
	}
}

// states is the state of every record by ID.
func states(e *env.Env) map[string]model.State {
	out := map[string]model.State{}
	for _, app := range inventory.Load(e).Apps {
		for _, x := range app.Extensions {
			out[x.ID] = x.State
		}
	}
	return out
}

func recordByID(e *env.Env, id string) *model.Extension {
	for _, app := range inventory.Load(e).Apps {
		for i := range app.Extensions {
			if app.Extensions[i].ID == id {
				return &app.Extensions[i]
			}
		}
	}
	return nil
}

// Every record of every fixture home that purrmit offers an action for: the action does what it
// says in the next scan, and its undo leaves every file and every state as it was.
func TestEveryOfferedActionAndItsUndo(t *testing.T) {
	narrowed := 0
	for _, goos := range []string{"linux", "darwin", "windows"} {
		t.Run(goos, func(t *testing.T) { narrowed += everyAction(t, envtest.OS(goos)) })
	}
	if narrowed == 0 {
		t.Fatal("no server of the fixture homes was narrowed")
	}
}

// everyAction tries every offered action of every fixture home; it returns how many servers it
// narrowed.
func everyAction(t *testing.T, opts ...envtest.Option) int {
	homes, err := os.ReadDir(filepath.Join(envtest.RepoRoot(t), "tests", "fixtures", "homes"))
	if err != nil {
		t.Fatal(err)
	}
	tried, applied, refused, narrowed := 0, 0, 0, 0
	for _, home := range homes {
		if !home.IsDir() {
			continue
		}
		var offered []struct {
			id  string
			act actions.Action
		}
		probe := envtest.Home(t, home.Name(), opts...)
		for _, app := range inventory.Load(probe).Apps {
			for i := range app.Extensions {
				x := &app.Extensions[i]
				for _, act := range actions.Offered(probe, x) {
					offered = append(offered, struct {
						id  string
						act actions.Action
					}{x.ID, act})
				}
			}
		}
		for _, o := range offered {
			tried++
			t.Run(home.Name()+"/"+o.id+"/"+map[actions.Action]string{actions.Off: "off", actions.On: "on", actions.Remove: "remove", actions.Narrow: "narrow"}[o.act], func(t *testing.T) {
				e := envtest.Home(t, home.Name(), opts...)
				files, before := snapshot(t, e), states(e)
				ext := recordByID(e, o.id)
				var c *actions.Change
				var err error
				notes := filepath.Join(e.Home, "Notes")
				if o.act == actions.Narrow {
					if err := os.MkdirAll(notes, 0o700); err != nil {
						t.Fatal(err)
					}
					c, err = actions.PrepareNarrow(e, ext, "~/Notes")
				} else {
					c, err = actions.Prepare(e, ext, o.act)
				}
				if home.Name() == "codex-edge" && ext.Client == "codex" && ext.Name == "wrong-types" && o.act == actions.Off {
					// The card offers a specific refusal for this malformed enabled value.
					if !errors.Is(err, writer.ErrUnsafe) {
						t.Fatalf("wrong-types should refuse the switch with ErrUnsafe, got %v", err)
					}
					refused++
					return
				}
				if err != nil {
					t.Fatalf("offered action could not be prepared: %v", err)
				}
				row, err := c.Apply(e)
				if err != nil {
					t.Fatalf("apply: %v", err)
				}
				applied++
				written := snapshot(t, e)
				checkFootprint(t, c, files, written)
				after := recordByID(e, o.id)
				switch o.act {
				case actions.Off:
					if after == nil || (after.State != model.StateDisabled && after.State != model.StateDisabledByPurrmit) {
						t.Fatalf("turned off, listed as %+v", after)
					}
				case actions.On:
					if after == nil || after.State == model.StateDisabled || after.State == model.StateDisabledByPurrmit {
						t.Fatalf("turned on, listed as %+v", after)
					}
				case actions.Remove:
					if after != nil && after.State != model.StateDisabled {
						t.Fatalf("removed, listed as %+v", after)
					}
				case actions.Narrow:
					narrowed++
					folders, err := actions.NarrowFolders(e, after)
					if err != nil || len(folders) != 1 || folders[0] != notes {
						t.Fatalf("narrowed, the server is given %v (%v)", folders, err)
					}
					if l := after.Access[model.LineFiles]; l.Level != model.LevelLimited {
						t.Fatalf("narrowed, the files line reads %+v", l)
					}
				}
				if row.ID == "" || row.State != store.StateDone {
					t.Fatalf("row %+v", row)
				}
				u, err := actions.PrepareUndo(e, row.ID, false)
				if err != nil {
					t.Fatalf("prepare undo: %v", err)
				}
				if _, err := u.Apply(e); err != nil {
					t.Fatalf("undo: %v", err)
				}
				restored := snapshot(t, e)
				checkFootprint(t, u, written, restored)
				if o.act == actions.Narrow && !maps.EqualFunc(files, restored, bytes.Equal) {
					t.Error("narrowing did not restore the original bytes")
				}
				sameFiles(t, "after undo", files, restored)
				now := states(e)
				for id, st := range before {
					if now[id] != st {
						t.Errorf("after undo %s is %v, was %v", id, now[id], st)
					}
				}
			})
		}
	}
	if applied < 10 || applied+refused != tried {
		t.Fatalf("fixture coverage: %d tried, %d applied, %d expected refusals", tried, applied, refused)
	}
	return narrowed
}
