package project

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
)

// readSample reads files of the test data as a project. at names where each stands in the project;
// with no names the folder is the project itself.
func readSample(t *testing.T, dir string, at map[string]string) *Project {
	t.Helper()
	root := filepath.Join(envtest.RepoRoot(t), "tests", "fixtures", filepath.FromSlash(dir))
	if at == nil {
		at = map[string]string{}
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, err := filepath.Rel(root, path)
			at[filepath.ToSlash(rel)] = filepath.ToSlash(rel)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	b := &model.Bundle{}
	for from, to := range at {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(from)))
		if err != nil {
			t.Fatal(err)
		}
		b.Files = append(b.Files, model.BundleFile{Path: to, Data: data})
	}
	slices.SortFunc(b.Files, func(a, c model.BundleFile) int { return strings.Compare(a.Path, c.Path) })
	return Read(Input{Bundle: b})
}

// started are the commands and addresses of a project, each with the apps that start it.
func started(p *Project) []string {
	var out []string
	for i := range p.Parts {
		part := &p.Parts[i]
		what := ""
		switch {
		case part.Ext.Remote != nil:
			what = part.Ext.Remote.URL
		case part.Ext.Launch != nil:
			what = strings.TrimSpace(part.Ext.Launch.Command + " " + strings.Join(part.Ext.Launch.Args, " "))
		}
		out = append(out, strings.Join(part.Apps(), ",")+": "+what)
	}
	return out
}

// The files that real projects and real machines keep are read in full.
func TestRecordedSettings(t *testing.T) {
	const playwright = "pnpm dlx @playwright/mcp@latest --caps=vision,verify,tracing,devtools --isolated --headless --browser chromium"
	for _, tc := range []struct {
		dir string
		at  map[string]string
		// want are some of the things started, parts their number.
		want  []string
		parts int
	}{
		{"projects/caveman", nil, []string{`Codex: node "$(git rev-parse --show-toplevel)/.codex/codex-sessionstart.js"`}, 1},
		// One server written for three apps is one server.
		{"projects/payload", nil, []string{"Codex,Cursor,VS Code: " + playwright, "Codex,Cursor,VS Code: http://localhost:3000/api/mcp?overrideAccess=true"}, 2},
		{"projects/rtk", nil, []string{"VS Code: command -v rtk >/dev/null 2>&1 || exit 0; exec rtk hook copilot", "VS Code: if (Get-Command rtk -ErrorAction SilentlyContinue) { rtk hook copilot }"}, 2},
		{"projects/planning-with-files", nil, []string{"Cursor: .cursor/hooks/session-start.sh", "Gemini CLI: $GEMINI_PROJECT_DIR/.gemini/hooks/after-tool.sh"}, 0},
		{"projects/storybook", nil, []string{"Codex: bash .github/actions/setup-node-and-install/package-managers/install.sh pnpm && pnpm install && pnpm exec nx run-many -t compile"}, 1},
		{"projects/opencode", nil, nil, 0},
		{"real/macos/home", map[string]string{
			".codex/config.toml": ".codex/config.toml", ".codex/hooks.json": ".codex/hooks.json",
			".gemini/config/hooks.json": ".agents/hooks.json", ".gemini/config/mcp_config.json": ".agents/mcp_config.json",
		}, nil, 0},
		{"homes/hooks-shared", map[string]string{
			".codex/config.toml": ".codex/config.toml", ".codex/hooks.json": ".codex/hooks.json",
			".gemini/config/hooks.json": ".agents/hooks.json",
		}, nil, 0},
	} {
		t.Run(tc.dir, func(t *testing.T) {
			p := readSample(t, tc.dir, tc.at)
			if len(p.Unread) != 0 {
				t.Errorf("not read: %+v", p.Unread)
			}
			got := started(p)
			for _, w := range tc.want {
				if !slices.Contains(got, w) {
					t.Errorf("no %q in %q", w, got)
				}
			}
			if tc.parts > 0 && len(got) != tc.parts || tc.want == nil && tc.dir != "projects/opencode" && len(got) == 0 {
				t.Errorf("%d parts: %q", len(got), got)
			}
		})
	}
}
