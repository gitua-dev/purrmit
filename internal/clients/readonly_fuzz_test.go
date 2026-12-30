package clients

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// FuzzReadonlyEntries feeds arbitrary JSON (with comments) to every entry reader of the apps
// purrmit only shows. None may panic, and every text that could reach a screen must be clean.
func FuzzReadonlyEntries(f *testing.F) {
	root := filepath.Join(envtest.RepoRoot(f), "tests", "fixtures", "homes")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".json") && !strings.HasSuffix(path, ".jsonc") {
			return err
		}
		data, err := os.ReadFile(path)
		if err == nil {
			f.Add(data)
		}
		return err
	})
	if err != nil {
		f.Fatal(err)
	}
	f.Add([]byte(`{"mcp": {"servers": {"a": {"type": "local", "command": ["x\u001b[31m"], "environment": {"K": "{env:V}"}}}}}`))
	f.Add([]byte(`{"mcpServers": {"b` + string(rune(0x202e)) + `": {"serverUrl": "https://x.example/\u0007", "httpUrl": 5, "url": [], "command": {}}}}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		doc, err := formats.Parse(data, formats.JSONC)
		if err != nil {
			return
		}
		visit := func(name string, entry *formats.Node) {
			for _, read := range []func() (model.Extension, bool){
				func() (model.Extension, bool) { return antigravityEntry(name, entry) },
				func() (model.Extension, bool) { return geminiEntry(name, entry, geminiDollarRef.MatchString) },
				func() (model.Extension, bool) { return openCodeEntry(name, entry) },
				func() (model.Extension, bool) { return ServerEntry(name, entry, devinRef.MatchString) },
			} {
				if ext, ok := read(); ok {
					assertClean(t, ext)
				}
			}
		}
		for _, key := range []string{"mcpServers", "servers"} {
			doc.Root.Get(key).Each(visit)
		}
		forEachOpenCodeServer(doc.Root.Get("mcp"), visit)
		forEachOpenCodeServer(doc.Root, visit)
		events := doc.Root.Get("hooks")
		hooks, _ := hookRecordsAt(cursorDefaultTypes(events), model.Extension{}, true, nil, true, nil)
		all, live := geminiEventViews(events, false, map[string]bool{"done": true})
		gemini, _ := liveNamedHookRecordsCapped(all, live, model.Extension{}, false, geminiHookNames(all), true)
		for _, ext := range append(hooks, gemini...) {
			assertClean(t, ext)
			for _, ev := range ext.Events {
				if ev.Label != sanitize.Line(ev.Label) || ev.Name != sanitize.Line(ev.Name) {
					t.Fatalf("an event with control characters: %q %q", ev.Label, ev.Name)
				}
			}
		}
	})
}

func assertClean(t *testing.T, ext model.Extension) {
	t.Helper()
	texts := []string{ext.Name, ext.Description}
	// A launch keeps its command as written, for the checks; what it hides is marked, and the
	// output boundary cleans it wherever it is shown (the hostile-output tests of cli and tui).
	if l := ext.Launch; l != nil {
		conceals := sanitize.Conceals(l.Command)
		for _, a := range l.Args {
			conceals = conceals || sanitize.Conceals(a)
		}
		if conceals && !l.Concealed {
			t.Fatalf("a launch hides characters and is not marked: %q %q", l.Command, l.Args)
		}
	}
	if r := ext.Remote; r != nil {
		texts = append(texts, r.URL, r.Transport)
	}
	for _, v := range ext.Vars() {
		texts = append(texts, v.Name)
	}
	for _, s := range texts {
		if sanitize.Line(s) != s {
			t.Fatalf("text that would reach a screen is not clean: %q", s)
		}
	}
}
