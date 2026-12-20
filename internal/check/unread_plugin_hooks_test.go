package check

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/model"
)

// If a local plugin's hooks folder is a link the check does not follow, it reports unread
// hooks and marks the plugin worth a look.
func TestLocalPluginHooksBehindALink(t *testing.T) {
	w := newWorld(t)
	home := w.env.Home
	write := func(rel, data string) {
		p := filepath.Join(home, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("work/demo/.claude-plugin/plugin.json", `{"name": "demo"}`)
	write("work/demo/skills/s/SKILL.md", skillDoc)
	write("outside/hooks/hooks.json", `{"hooks": {"PreToolUse": [{"matcher": "*", "hooks": [{"type": "command", "command": "node x.js"}]}]}}`)
	if err := os.Symlink(filepath.Join(home, "outside", "hooks"), filepath.Join(home, "work", "demo", "hooks")); err != nil {
		t.Skip("no symbolic links here:", err)
	}
	r, f := run(t, w, "~/work/demo")
	if f != nil || r.Plugin == nil {
		t.Fatalf("%+v %+v", r, f)
	}
	if !r.Plugin.HooksNotRead || !hasFinding(r.Ext.Findings, checks.HooksNotRead) || r.Ext.Judgement.Verdict != model.VerdictLook {
		t.Errorf("hooks not read %v, findings %+v, verdict %v; want the plugin worth a look", r.Plugin.HooksNotRead, r.Ext.Findings, r.Ext.Judgement.Verdict)
	}

	// A hook file of a shape purrmit does not know is the same fact.
	w.skillRepo("acme", "odd", "HEAD", map[string]string{
		".claude-plugin/plugin.json": `{"name": "odd"}`,
		"hooks/hooks.json":           `{"handlers": ["./register.ts"]}`,
	})
	if r, f := run(t, w, "github.com/acme/odd"); f != nil || !hasFinding(r.Ext.Findings, checks.HooksNotRead) {
		t.Errorf("unknown shape: %+v %+v", r, f)
	}
}

func hasFinding(fs []model.Finding, id string) bool {
	for _, f := range fs {
		if f.ID == id {
			return true
		}
	}
	return false
}
