package check

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
)

func lookupRound(t *testing.T, w *world, apps []clients.AppResult) *Lookups {
	t.Helper()
	l := LookupInstalled(context.Background(), w.env, Targets(apps), true, "test")
	Apply(apps, l)
	return l
}

// failing answers every request to host with no connection and passes the rest to the replay.
func failing(w *world, host string) http.RoundTripper {
	return envtest.RoundTripFunc(func(r *http.Request) (*http.Response, error) {
		if host == "" || r.URL.Host == host {
			return nil, &netOpError{}
		}
		return w.rt.RoundTrip(r)
	})
}

// A lookup that got no answer preserves existing findings. Each half (the
// registry's document, the open lists) is replaced only by an answer of its own service.
func TestFailedRefreshKeepsFindings(t *testing.T) {
	for _, tc := range []struct {
		name, sample, version string
		fail                  string // host that fails in the second round; "" for all
		want                  string
	}{
		{"no connection, malicious", "017-postmark-mcp-npm-backdoor", "", "", checks.KnownMalicious},
		{"lists down, malicious", "017-postmark-mcp-npm-backdoor", "", "api.osv.dev", checks.KnownMalicious},
		{"lists down, vulnerable", "", "0.6.2", "api.osv.dev", checks.KnownVulnerable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			l := model.Launch{Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-filesystem@" + tc.version}}
			if tc.sample != "" {
				l = corpusLaunch(t, tc.sample)
			}
			apps := []clients.AppResult{{Extensions: []model.Extension{server("x", l)}}}
			lookupRound(t, w, apps)
			if !slices.Contains(ids(apps[0].Extensions[0].Findings), tc.want) {
				t.Fatalf("first round: %v, want %s", ids(apps[0].Extensions[0].Findings), tc.want)
			}
			w.env.Transport = failing(w, tc.fail)
			if got := lookupRound(t, w, apps); got.Missing != 1 {
				t.Fatalf("second round: missing %d, want 1", got.Missing)
			}
			if g := ids(apps[0].Extensions[0].Findings); !slices.Contains(g, tc.want) || len(g) != len(slices.Compact(slices.Clone(g))) {
				t.Errorf("after a failed refresh: %v, want %s kept once", g, tc.want)
			}
		})
	}
}

// An answered half does replace: a clean answer of the lists takes their finding away, and an
// answer of the registry alone leaves the lists' finding as it was.
func TestApplyReplacesAnsweredHalves(t *testing.T) {
	apps := []clients.AppResult{{Extensions: []model.Extension{{ID: "x", Launch: &model.Launch{Command: "npx", Args: []string{"p@1.0.0"}}, Findings: []model.Finding{
		{ID: checks.KnownVulnerable}, {ID: checks.Deprecated}, {ID: checks.Unpinned},
	}}}}}
	Apply(apps, &Lookups{Of: map[string]Lookup{"0/x": {Registry: true}}})
	if g := ids(apps[0].Extensions[0].Findings); !slices.Equal(g, []string{checks.KnownVulnerable, checks.Unpinned}) {
		t.Errorf("registry answered: %v", g)
	}
	Apply(apps, &Lookups{Of: map[string]Lookup{"0/x": {Registry: true, Lists: true}}})
	if g := ids(apps[0].Extensions[0].Findings); !slices.Equal(g, []string{checks.Unpinned}) {
		t.Errorf("both answered: %v", g)
	}
}

// A launch that does not identify a public release (a range, a tag, another
// registry or index) is not asked about: the newest release's facts are not its facts.
func TestUnresolvedReleasesAreNotLookedUp(t *testing.T) {
	w := newWorld(t)
	apps := []clients.AppResult{{Extensions: []model.Extension{
		server("range", model.Launch{Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-filesystem@^0.6.0"}}),
		server("tag", model.Launch{Command: "npx", Args: []string{"-y", "postmark-mcp@next"}}),
		server("registry", model.Launch{Command: "npx", Args: []string{"--registry", "https://npm.example.test", "-y", "left-pad@1.3.0"}}),
		server("index", model.Launch{Command: "uvx", Args: []string{"--index-url", "https://pypi.example.test/simple", "mcp-server-fetch==2025.1.17"}}),
		server("env", model.Launch{Command: "uvx", Args: []string{"other-tool==1.0.0"}, Env: []model.EnvVar{{Name: "UV_INDEX_URL"}}}),
	}}}
	if n := len(Targets(apps)); n != 5 {
		t.Fatalf("targets %d, want 5", n)
	}
	got := LookupInstalled(context.Background(), w.env, Targets(apps), true, "test")
	if keys := w.rt.SeenKeys(); len(keys) != 0 {
		t.Errorf("asked about unresolved releases: %v", keys)
	}
	if got.Packages != 0 || got.Unresolved != 5 || len(got.Of) != 0 {
		t.Errorf("got %+v", got)
	}
}

// Two spellings of one PyPI project share the same requests. The lookup asks
// must: the release's document, the project's history and the lists about the release, once each.
func TestLookupAsksOncePerProject(t *testing.T) {
	w := newWorld(t)
	apps := []clients.AppResult{
		{Extensions: []model.Extension{server("a", model.Launch{Command: "uvx", Args: []string{"mcp-server-fetch==2025.1.17"}})}},
		{Extensions: []model.Extension{server("b", model.Launch{Command: "uvx", Args: []string{"Mcp_Server.Fetch==2025.1.17"}})}},
	}
	got := LookupInstalled(context.Background(), w.env, Targets(apps), true, "test")
	if got.Packages != 1 || got.Missing != 0 {
		t.Errorf("packages %d, missing %d, want 1 and 0", got.Packages, got.Missing)
	}
	for _, key := range []string{"0/a", "1/b"} {
		if l, ok := got.Of[key]; !ok || !l.Registry || !l.Lists {
			t.Errorf("%s: %+v, want an answer of both services", key, l)
		}
	}
	want := []string{
		"GET https://pypi.org/pypi/mcp-server-fetch/2025.1.17/json ",
		"GET https://pypi.org/pypi/mcp-server-fetch/json ",
		`POST https://api.osv.dev/v1/query {"package":{"name":"mcp-server-fetch","ecosystem":"PyPI"},"version":"2025.1.17"}`,
	}
	if keys := w.rt.SeenKeys(); !slices.Equal(keys, want) {
		t.Errorf("requests:\n%s\nwant:\n%s", strings.Join(keys, "\n"), strings.Join(want, "\n"))
	}
}
