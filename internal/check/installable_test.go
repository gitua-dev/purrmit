package check

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/model"
)

func TestInstallablePyPIArchive(t *testing.T) {
	const (
		link         = "pypi.org/project/mcp-server-fetch"
		docURL       = "https://pypi.org/pypi/mcp-server-fetch/json"
		pureFile     = "mcp_server_fetch-2026.11.27-py3-none-any.whl"
		platformFile = "mcp_server_fetch-2026.11.27-cp313-cp313-win_amd64.whl"
	)
	for _, tc := range []struct {
		name  string
		files []string
		want  string
	}{
		{"platform only", []string{"platform"}, "platform-build"},
		{"source only", []string{"sdist"}, "source-only"},
		{"prefer pure", []string{"platform", "bdist_wheel"}, ""},
		{"source with a misleading filename", []string{"mislabelled"}, "source-only"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			var doc map[string]json.RawMessage
			if err := json.Unmarshal(registryFixture(t, "pypi_mcp-server-fetch.json"), &doc); err != nil {
				t.Fatal(err)
			}
			var files []map[string]any
			if err := json.Unmarshal(doc["urls"], &files); err != nil {
				t.Fatal(err)
			}
			byKind := make(map[string]map[string]any)
			for _, file := range files {
				byKind[file["packagetype"].(string)] = file
			}
			platformURL := strings.ReplaceAll(fetchWheel, pureFile, platformFile)
			byKind["platform"] = map[string]any{"packagetype": "bdist_wheel", "filename": platformFile, "url": platformURL}
			byKind["mislabelled"] = map[string]any{"packagetype": "sdist", "filename": pureFile, "url": byKind["sdist"]["url"]}
			var selected []map[string]any
			for _, kind := range tc.files {
				selected = append(selected, byKind[kind])
			}
			var err error
			if doc["urls"], err = json.Marshal(selected); err != nil {
				t.Fatal(err)
			}
			body, err := json.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			w.rt.Add(docURL, 200, body)
			wheel, err := os.ReadFile(filepath.Join("..", "..", "tests", "fixtures", "archives", "pypi_"+pureFile))
			if err != nil {
				t.Fatal(err)
			}
			w.rt.Add(platformURL, 200, wheel)
			r, failure := run(t, w, link)
			if failure != nil {
				t.Fatal(failure)
			}
			if got := r.Installable().Code(); got != tc.want {
				t.Errorf("Installable reason = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestInstallableSkillPaths(t *testing.T) {
	bundle := &model.Bundle{
		Files:  []model.BundleFile{{Path: "README.md"}},
		Binary: []model.BundleFile{{Path: "readme.md"}},
	}
	r := Report{Ext: model.Extension{Kind: model.KindSkill, Bundle: bundle}}
	if got := r.Installable().Code(); got != "skill-paths" {
		t.Errorf("Installable reason = %q, want skill-paths", got)
	}
	bundle.Truncated = true
	if got := r.Installable(); got != NotIncomplete {
		t.Errorf("Installable reason = %q, want incomplete", got.Code())
	}
}
