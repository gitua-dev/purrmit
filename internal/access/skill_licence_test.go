package access

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
)

func TestSkillLicenceLinks(t *testing.T) {
	// Real Apache licence from the Anthropic skill corpus; the standalone URL is
	// the same shape reported on the PDF skill.
	license, err := os.ReadFile(filepath.Join(envtest.RepoRoot(t), "tests/fixtures/extensions/benign/107-skill-webapp-testing/skill/LICENSE.txt"))
	if err != nil {
		t.Fatal(err)
	}
	ext := &model.Extension{Kind: model.KindSkill, Bundle: &model.Bundle{Files: []model.BundleFile{
		{Path: "LICENSE.txt", Data: license},
		{Path: "SKILL.md", Data: []byte("# Usage\nFetch https://www.apache.org/dist/ for downloads.\n" +
			"    http://www.apache.org/licenses/LICENSE-2.0\n" +
			"Licensed under Apache 2.0 (https://opensource.org/license/apache-2-0)\n" +
			"Copyright 2026 Example, https://copyright.example/\n" +
			"**Attribution:** [Example](https://credits.example/)\n")},
	}}}
	if got := derive(ext)[model.LineInternet].Detail.Values; !slices.Equal(got, []string{"www.apache.org"}) {
		t.Errorf("skill hosts: %v", got)
	}
	ext.Bundle.Files[1].Data = []byte("    http://www.apache.org/licenses/LICENSE-2.0\n")
	if got := derive(ext)[model.LineInternet]; got.Level != model.LevelNone {
		t.Errorf("licence-only access: %+v", got)
	}
}

func FuzzSkillHosts(f *testing.F) {
	f.Add("SKILL.md", "Fetch https://www.apache.org/dist/\n  http://www.apache.org/licenses/LICENSE-2.0\n")
	f.Add("LICENSE.txt", "Attribution: https://example.org")
	f.Fuzz(func(t *testing.T, name, text string) {
		got := skillHosts(name, text)
		if !slices.Equal(got, skillHosts(name, text)) {
			t.Fatal("skill hosts are not deterministic")
		}
		all := Hosts(text)
		for _, h := range got {
			if !slices.Contains(all, h) {
				t.Fatal("skill host had no matching URL in the text")
			}
		}
	})
}
