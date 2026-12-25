package cli

import (
	"bytes"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/store"
)

// The Overview says on every start only what changes what it shows: inside WSL, that the Windows
// apps are there too. On Windows the distros it cannot see are named in the help.
func TestOverviewSystemNote(t *testing.T) {
	loc := i18n.Loc{Lang: i18n.UK}
	notes := func(set string, opts ...envtest.Option) []string {
		e := envtest.Home(t, set, opts...)
		in := tuiInput(&invocation{env: e, stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}, settings: store.Defaults(), loc: loc})
		var out []string
		for _, n := range in.Notes {
			out = append(out, n(loc))
		}
		return out
	}
	if got := notes("empty", envtest.OS("windows")); len(got) != 0 {
		t.Errorf("on Windows: %q", got)
	}
	if got := notes("empty", envtest.Var("WSL_DISTRO_NAME", "Ubuntu")); len(got) != 1 || got[0] != loc.T(i18n.ListNoteWSL) {
		t.Errorf("inside WSL: %q", got)
	}
}
