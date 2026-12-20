package cli

import (
	"bytes"
	"context"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
)

// The lookups seam the interface really gets (tuiInput), on a transport that counts
// and blocks. The interface's own handling of the seam (the first-run question, turning the
// setting off, a late answer dropped) is tested in internal/tui with a stub seam; here the seam
// itself: no request without the yes, a cancel stops the round, and --demo has no seam at all.
func TestTUILookupWiring(t *testing.T) {
	var asked atomic.Int32
	release := make(chan struct{})
	blocking := envtest.RoundTripFunc(func(r *http.Request) (*http.Response, error) {
		asked.Add(1)
		select {
		case <-r.Context().Done():
			return nil, r.Context().Err()
		case <-release:
			return envtest.Reply(r, 200, `{}`), nil
		}
	})
	e := envtest.Home(t, "empty", envtest.FetchTransport(blocking))
	inv := &invocation{env: e, stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}, settings: store.Defaults(), loc: i18n.Loc{Lang: i18n.UK}}
	in := tuiInput(inv)
	if !in.FirstRun || in.Lookup == nil || !in.Lookups {
		t.Fatalf("first run %v, seam %v, lookups %v", in.FirstRun, in.Lookup != nil, in.Lookups)
	}
	targets := []check.Target{{Key: "0/a", Launch: model.Launch{Command: "npx", Args: []string{"-y", "postmark-mcp@1.0.16"}}}}

	// The answer "offline" (or no answer yet): the seam is called with false and asks nothing.
	if l := in.Lookup(context.Background(), targets, false); asked.Load() != 0 || l.Missing != 0 {
		t.Fatalf("without the yes: %d requests, %+v", asked.Load(), l)
	}

	// With the yes a request leaves; the setting turned off cancels it mid-flight.
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan *check.Lookups)
	go func() { done <- in.Lookup(ctx, targets, true) }()
	deadline := time.Now().Add(5 * time.Second)
	for asked.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if asked.Load() != 1 {
		t.Fatalf("with the yes: %d requests, want 1 in flight", asked.Load())
	}
	cancel()
	l := <-done
	close(release)
	if l.Missing != 1 || len(l.Of["0/a"].Findings) != 0 || asked.Load() != 1 {
		t.Errorf("after the cancel: %+v, %d requests", l, asked.Load())
	}

	// --demo: even with the lookups said yes to, the interface gets no seam.
	if err := store.SaveSettings(e, func() store.Settings { s := store.Defaults(); s.Lookups = store.LookupsYes; return s }()); err != nil {
		t.Fatal(err)
	}
	inv.demo = true
	if in := tuiInput(inv); in.Lookup != nil || in.Lookups {
		t.Errorf("--demo has the lookups seam: %v %v", in.Lookup != nil, in.Lookups)
	}
}
