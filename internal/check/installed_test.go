package check

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
)

// Lookups of installed packages use recorded answers from tests/fixtures/registries.

// corpusLaunch is the launch of a sample of the extension corpus (entry.json).
func corpusLaunch(t *testing.T, sample string) model.Launch {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "tests", "fixtures", "extensions", "malicious", sample, "entry.json"))
	if err != nil {
		t.Fatal(err)
	}
	var l model.Launch
	if err := json.Unmarshal(data, &l); err != nil {
		t.Fatal(err)
	}
	return l
}

func server(id string, l model.Launch) model.Extension {
	return model.Extension{ID: id, Kind: model.KindLocalServer, Name: id, Launch: &l}
}

func ids(fs []model.Finding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.ID)
	}
	return out
}

// The corpus samples 017 and 018 are packages npm took down for being malicious: an installed
// `npx -y <name>` is named malicious by the lists. A pinned version, an unpinned one (the newest
// release is asked about) and a PyPI package get the facts of their version. Two records of one
// package are one question.
func TestLookupInstalled(t *testing.T) {
	w := newWorld(t)
	// The newest release of the deprecated server-github, asked about the lists.
	w.rt.AddPost("https://api.osv.dev/v1/query", `{"package":{"name":"@modelcontextprotocol/server-github","ecosystem":"npm"},"version":"2025.4.8"}`, 200, []byte(`{}`))
	apps := []clients.AppResult{
		{Extensions: []model.Extension{
			server("postmark", corpusLaunch(t, "017-postmark-mcp-npm-backdoor")),
			server("github", corpusLaunch(t, "018-mcp-server-github-name-squat")),
			server("fs", model.Launch{Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-filesystem@2.4.1"}}),
			{ID: "skill", Kind: model.KindSkill, Name: "pdf"},
		}},
		{Extensions: []model.Extension{
			server("fs-again", model.Launch{Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-filesystem@2.4.1", "/tmp"}}),
			server("gh-official", model.Launch{Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-github"}}),
			server("fetch", model.Launch{Command: "uvx", Args: []string{"mcp-server-fetch==2025.1.17"}}),
			server("docker", model.Launch{Command: "docker", Args: []string{"run", "-i", "mcp/fetch"}}),
		}},
	}
	targets := Targets(apps)
	if len(targets) != 6 {
		t.Fatalf("targets %+v", targets)
	}
	got := LookupInstalled(context.Background(), w.env, targets, true, "test")
	if got.Packages != 5 || got.Missing != 0 {
		t.Errorf("packages %d, missing %d", got.Packages, got.Missing)
	}
	want := map[string][]string{
		"0/postmark":    {checks.KnownMalicious},
		"0/github":      {checks.KnownMalicious},
		"1/gh-official": {checks.Deprecated},
		"1/fetch":       nil,
	}
	for key, w := range want {
		if g := ids(got.Of[key].Findings); !slices.Equal(g, w) {
			t.Errorf("%s: findings %v, want %v", key, g, w)
		}
	}
	if !slices.Equal(ids(got.Of["0/fs"].Findings), ids(got.Of["1/fs-again"].Findings)) {
		t.Errorf("one package, two answers: %v %v", got.Of["0/fs"], got.Of["1/fs-again"])
	}
	for _, key := range []string{"0/skill", "1/docker"} {
		if _, ok := got.Of[key]; ok {
			t.Errorf("%s was asked about", key)
		}
	}

	// The answers go on the records, in place of an earlier round's; other findings stay.
	apps[0].Extensions[0].Findings = []model.Finding{{ID: checks.Unpinned}, {ID: checks.Deprecated}}
	Apply(apps, got)
	if g := ids(apps[0].Extensions[0].Findings); !slices.Equal(g, []string{checks.Unpinned, checks.KnownMalicious}) {
		t.Errorf("applied: %v", g)
	}
	Apply(apps, got)
	if g := ids(apps[0].Extensions[0].Findings); !slices.Equal(g, []string{checks.Unpinned, checks.KnownMalicious}) {
		t.Errorf("applied twice: %v", g)
	}
}

// Without user consent the lookup makes no requests and reports no answers.
func TestLookupInstalledWithoutConsent(t *testing.T) {
	w := newWorld(t)
	targets := []Target{{Key: "0/x", Launch: corpusLaunch(t, "017-postmark-mcp-npm-backdoor")}}
	got := LookupInstalled(context.Background(), w.env, targets, false, "test")
	if n := len(w.rt.Seen()); n != 0 {
		t.Errorf("%d requests without consent", n)
	}
	if got.Missing != 0 || len(got.Of["0/x"].Findings) != 0 {
		t.Errorf("got %+v", got)
	}
}

// No connection: every package lacks its facts, and nothing is claimed about it.
func TestLookupInstalledNoConnection(t *testing.T) {
	w := newWorld(t)
	w.env.Transport = envtest.RoundTripFunc(func(*http.Request) (*http.Response, error) { return nil, &netOpError{} })
	targets := []Target{
		{Key: "0/a", Launch: corpusLaunch(t, "017-postmark-mcp-npm-backdoor")},
		{Key: "0/b", Launch: model.Launch{Command: "uvx", Args: []string{"mcp-server-fetch"}}},
	}
	got := LookupInstalled(context.Background(), w.env, targets, true, "test")
	if got.Packages != 2 || got.Missing != 2 || len(got.Of["0/a"].Findings) != 0 {
		t.Errorf("got %+v", got)
	}
}

// A cancelled round asks nothing more and claims nothing.
func TestLookupInstalledCancelled(t *testing.T) {
	w := newWorld(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w.env.Transport = envtest.RoundTripFunc(func(r *http.Request) (*http.Response, error) {
		return nil, errors.New("asked after the cancel: " + r.URL.String())
	})
	got := LookupInstalled(ctx, w.env, []Target{{Key: "0/a", Launch: corpusLaunch(t, "018-mcp-server-github-name-squat")}}, true, "test")
	if len(got.Of["0/a"].Findings) != 0 || got.Missing != 1 {
		t.Errorf("got %+v", got)
	}
}

// A package an installed hook starts from its line is asked about like one a server starts; with
// two packages in one record, what is found of one is not taken away by the other's clean answer.
func TestLookupInstalledBehindALine(t *testing.T) {
	w := newWorld(t)
	line := "npx -y @modelcontextprotocol/server-filesystem@2.4.1 && npx -y postmark-mcp"
	hook := model.Extension{ID: "h", Kind: model.KindHook, Name: "h", Launch: &model.Launch{Command: line}, Events: []model.HookEvent{{Name: "Stop", Command: line}}}
	apps := []clients.AppResult{{Extensions: []model.Extension{hook}}}
	for round := range 2 {
		got := LookupInstalled(context.Background(), w.env, Targets(apps), true, "test")
		Apply(apps, got)
		found := ids(apps[0].Extensions[0].Findings)
		if got.Packages != 2 || !slices.Contains(found, checks.KnownMalicious) || len(found) != len(slices.Compact(slices.Clone(found))) {
			t.Errorf("round %d: %d packages, %v", round, got.Packages, found)
		}
	}
}
