//go:build live

package knowledge_test

import (
	"context"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/fetch"
	"github.com/gitua-dev/purrmit/internal/knowledge"
)

// Contract test: the newest release of every npm package of the reference still has a program the
// reference names. One read-only request per package (about 20). Run before a release.
func TestLiveProgramsOfTheReference(t *testing.T) {
	c := fetch.New(envtest.Home(t, "", envtest.FetchRealNetwork()), fetch.Options{Lookups: true, Version: "dev"})
	for _, e := range knowledge.All() {
		for _, name := range e.Match.Npm {
			pkg, err := c.NPMPackage(context.Background(), fetch.UserCheck, name, "")
			if err != nil {
				t.Errorf("%s: %v", name, err)
				continue
			}
			found := false
			for _, p := range e.Match.Programs {
				_, ok := pkg.Bin[p]
				found = found || ok
			}
			if !found {
				t.Errorf("%s %s: programs %v, the reference names %v", name, pkg.Version, pkg.Bin, e.Match.Programs)
			}
		}
	}
}
