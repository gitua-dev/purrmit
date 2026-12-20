package fetch

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
)

// The replay and stub transports live in envtest, shared with the tests of internal/check.
type replayTransport = envtest.Replay

func newReplay(t testing.TB) *replayTransport { return envtest.NewReplay(t) }

func parseHeaderFile(s string) http.Header { return envtest.ParseHeaderFile(s) }

type roundTripFunc = envtest.RoundTripFunc

func reply(req *http.Request, status int, body string, headers ...string) *http.Response {
	return envtest.Reply(req, status, body, headers...)
}

func blockingTransport(t testing.TB) http.RoundTripper { return envtest.Blocking(t) }

// clientFor builds a Client over a jailed environment whose transport is rt.
func clientFor(t testing.TB, rt http.RoundTripper, o Options) *Client {
	t.Helper()
	e := envtest.Home(t, "", envtest.FetchTransport(rt))
	return New(e, o)
}

// replayClient is a Client with lookups on over the recorded answers.
func replayClient(t testing.TB) (*Client, *replayTransport) {
	t.Helper()
	rt := newReplay(t)
	return clientFor(t, rt, Options{Lookups: true, Version: "dev"}), rt
}

// fixtureBytes reads one fixture file.
func fixtureBytes(t testing.TB, dir, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(envtest.RepoRoot(t), "tests", "fixtures", dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

var ctxBG = context.Background()
