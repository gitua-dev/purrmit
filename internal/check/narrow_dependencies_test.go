package check

import (
	"testing"

	"github.com/gitua-dev/purrmit/internal/model"
)

// A skill cut out of a repository keeps what only the command rules read of it.
func TestNarrowKeepsViewsAndDependencies(t *testing.T) {
	b := &model.Bundle{
		Views:        []model.BundleFile{{Path: "skills/a/tool"}, {Path: "skills/b/tool"}},
		Dependencies: []model.BundleFile{{Path: "skills/a/node_modules/m.js"}, {Path: "node_modules/m.js"}},
	}
	got := Narrow(b, "skills/a")
	if len(got.Views) != 1 || got.Views[0].Path != "tool" || len(got.Dependencies) != 1 || got.Dependencies[0].Path != "node_modules/m.js" {
		t.Errorf("%+v", got)
	}
}
