package cli

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/store"
)

// A registry that accepts and never answers kept `purrmit list` silent for up to
// 45 s, and the interface waited 60-85 s on the same seam. Both share one bound now, and the
// list says on stderr that it is waiting.
func TestSlowLookupsAreBoundedAndSaid(t *testing.T) {
	oldTimeout, oldSlow := lookupsTimeout, lookupsSlowAfter
	lookupsTimeout, lookupsSlowAfter = 400*time.Millisecond, 50*time.Millisecond
	t.Cleanup(func() { lookupsTimeout, lookupsSlowAfter = oldTimeout, oldSlow })

	silent := envtest.RoundTripFunc(func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done()
		return nil, r.Context().Err()
	})
	e := envtest.Home(t, "real-shapes", envtest.FetchTransport(silent))
	s := store.Defaults()
	s.Lookups = store.LookupsYes
	if err := store.SaveSettings(e, s); err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	code, out, errOut := run(t, e, "list", "--lang", "uk")
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("list took %v past its bound", took)
	}
	if code != ExitOK || !strings.Contains(errOut, "Онлайн-перевірка пакетів") {
		t.Errorf("code %d, stderr %q: want the waiting line", code, errOut)
	}
	if !strings.Contains(out, "Не вдалося перевірити онлайн") {
		t.Errorf("the list does not say some packages lacked an answer:\n%s", out)
	}

	// The interface's seam has the same bound with no deadline of its own.
	in := tuiInput(&invocation{env: e, settings: s})
	targets := []check.Target{{Key: "0/a", Launch: model.Launch{Command: "npx", Args: []string{"-y", "postmark-mcp@1.0.16"}}}}
	start = time.Now()
	l := in.Lookup(context.Background(), targets, true)
	if took := time.Since(start); took > 5*time.Second || l.Missing == 0 {
		t.Errorf("the interface's round took %v, missing %d", took, l.Missing)
	}
}
