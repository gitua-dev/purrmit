package check

import (
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/model"
)

// A lookup answer is about one release. After a write, the record with the same ID may
// start another release (a replaced version, an entry put back); the old answer does not go on it,
// and a round that names its release is kept apart by Merge.
func TestApplyOnlyToTheReleaseAsked(t *testing.T) {
	server := func(version string) []clients.AppResult {
		return []clients.AppResult{{Extensions: []model.Extension{{
			ID: "fs", Kind: model.KindLocalServer, Name: "fs",
			Launch: &model.Launch{Command: "npx", Args: []string{"-y", "pkg@" + version}},
		}}}}
	}
	old := server("1.0.0")
	rel, ok := ReleaseOf(old[0].Extensions[0].Launch)
	if !ok {
		t.Fatal("no release")
	}
	fresh := checks.RegistryFindings(checks.RegistryFacts{Published: ptr(time.Now()), Now: time.Now()})
	l := &Lookups{Of: map[string]Lookup{TargetKey(0, "fs"): {Findings: fresh, Registry: true, Release: rel}}}

	now := server("2.0.0")
	Apply(now, l)
	if len(now[0].Extensions[0].Findings) != 0 {
		t.Errorf("the answer about 1.0.0 went on 2.0.0: %+v", now[0].Extensions[0].Findings)
	}
	Apply(old, l)
	if len(old[0].Extensions[0].Findings) == 0 {
		t.Error("the answer did not go on the release it was about")
	}

	rel2, _ := ReleaseOf(now[0].Extensions[0].Launch)
	l.Merge(&Lookups{Of: map[string]Lookup{TargetKey(0, "fs"): {Findings: fresh, Registry: true, Release: rel2}}, Packages: 1})
	Apply(now, l)
	if len(now[0].Extensions[0].Findings) == 0 || l.Packages != 1 {
		t.Errorf("the merged answer about 2.0.0: %+v, packages %d", now[0].Extensions[0].Findings, l.Packages)
	}
}

func ptr[T any](v T) *T { return &v }

func TestRegistryReleaseWithNamedProgram(t *testing.T) {
	const spec = "@modelcontextprotocol/server-filesystem@2.4.1"
	for _, tc := range []struct {
		command string
		args    []string
		want    string
	}{
		{"npx", []string{"-y", "-p", spec, "mcp-server-filesystem"}, "npm:" + spec},
		{"npx", []string{"--package=" + spec, "other"}, "npm:" + spec},
		{"uvx", []string{"--from", "mcp-server-fetch==0.6.2", "fetch-cli"}, "pypi:mcp-server-fetch@0.6.2"},
		{"npx", []string{"-p", spec, "-p", "other", "other"}, ""},
		{"npx", []string{"-p", spec, "-c", "other"}, ""},
		{"npx", []string{"-p", spec, "--call=other"}, ""},
		{"npx", []string{"-p", spec, "--unknown", "value", "other"}, ""},
		{"npx", []string{"-p", spec}, ""},
		{"uvx", []string{"--from", "mcp-server-fetch==0.6.2", "--from", "other", "python"}, ""},
	} {
		got, ok := ReleaseOf(&model.Launch{Command: tc.command, Args: tc.args})
		if ok != (tc.want != "") || ok && got != tc.want {
			t.Errorf("%s %v: registry release %q, resolved %v", tc.command, tc.args, got, ok)
		}
	}
}
