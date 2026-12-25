package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
)

// The hooks an agent manager writes for Antigravity on Windows: cmd code that is not quoted, with
// the redirection and the `||` escaped by carets. Each is one calm row named by its script.
func TestHooksWithEscapedCmdOperators(t *testing.T) {
	line := func(file string, tail string) map[string]any {
		p := `C:\Users\u\.notes\agent-hooks\` + file + `.cmd`
		return map[string]any{"type": "command", "timeout": 30,
			"command": `C:\WINDOWS\System32\cmd.exe /d /v:off /c if exist ` + p + ` (call ` + p + ` 2^>nul ^|^| exit /b 0)` + tail}
	}
	echo := ` else (echo {})`
	body, err := json.Marshal(map[string]any{"notes companion": map[string]any{
		"PreInvocation":  []any{line("agy-pre-invocation", echo)},
		"PostInvocation": []any{line("agy-post-invocation", echo)},
		"Stop":           []any{line("agy-stop", echo)},
		"PreToolUse":     []any{map[string]any{"matcher": "*", "hooks": []any{line("agy-pre-tool-use", "")}}},
		"PostToolUse":    []any{map[string]any{"matcher": "*", "hooks": []any{line("agy-post-tool-use", echo)}}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	e := envtest.Home(t, "antigravity-hooks")
	if err := os.WriteFile(filepath.Join(e.Home, ".gemini", "config", "hooks.json"), body, 0o600); err != nil {
		t.Fatal(err)
	}
	_, out, _ := run(t, e, "list", "--lang", "uk")
	for _, name := range []string{"agy-pre-invocation", "agy-post-invocation", "agy-stop", "agy-pre-tool-use", "agy-post-tool-use"} {
		if !strings.Contains(out, "\n    "+name+" (notes") {
			t.Errorf("no calm row of %s in\n%s", name, out)
		}
	}
	if strings.Contains(out, "▲") || strings.Contains(out, "✗") {
		t.Errorf("a mark in\n%s", out)
	}
	_, raw, _ := run(t, e, "list", "--json")
	if strings.Contains(raw, "launch-not-read") || strings.Count(raw, `"outcome": "nothing-found"`) < 5 {
		t.Errorf("findings in\n%s", raw)
	}
}
