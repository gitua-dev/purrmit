package cli

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/store"
)

// The check the interface runs (tui.Input.Check), on a sandbox home and the recorded answers.

func checkedItems(t *testing.T, e *env.Env) int {
	t.Helper()
	c, err := store.LoadChecked(e)
	if err != nil {
		t.Fatal(err)
	}
	return len(c.Items)
}

// The seam checks and writes nothing; the interface remembers what it took (rememberForTUI);
// a check cancelled while it runs gives no report to remember.
func TestCheckForTUIRemembersOnlyAFinishedCheck(t *testing.T) {
	files := map[string]string{"SKILL.md": "---\nname: pdf-skill\ndescription: Fills PDF forms.\n---\nRun it.\n"}
	e, rt := checkWorld(t)
	addRepo(t, rt, "acme", "pdf-skill", files)
	var steps []check.Step
	r, err := checkForTUI(e)(context.Background(), "github.com/acme/pdf-skill", false, func(s check.Step) { steps = append(steps, s) })
	if err != nil || r.Ext.Name != "pdf-skill" {
		t.Fatalf("report %+v, err %v", r, err)
	}
	if len(steps) != 3 {
		t.Errorf("progress %v", steps)
	}
	if n := checkedItems(t, e); n != 0 {
		t.Errorf("the seam wrote %d entries in the memory of checks", n)
	}
	rememberForTUI(e)(r)
	if n := checkedItems(t, e); n != 1 {
		t.Errorf("a taken check: %d entries in the memory of checks", n)
	}

	// Cancelled as the facts are asked for (Esc in the interface): nothing is remembered.
	e, rt = checkWorld(t)
	addRepo(t, rt, "acme", "pdf-skill", files)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err = checkForTUI(e)(ctx, "github.com/acme/pdf-skill", false, func(s check.Step) {
		if s == check.StepFacts {
			cancel()
		}
	})
	if err == nil {
		t.Fatal("a cancelled check finished")
	}
	var f *check.Failure
	if !errors.As(err, &f) && !errors.Is(err, context.Canceled) {
		t.Errorf("err %v", err)
	}
	if n := checkedItems(t, e); n != 0 {
		t.Errorf("a cancelled check: %d entries in the memory of checks", n)
	}
}

// For the interface: with lookups off the check of a package asks for the package and its
// archive and MCP metadata; OSV and the download counter are blocked and never asked. With lookups
// on, the same transport is asked both (so the first half proves something).
func TestCheckForTUILookupsOff(t *testing.T) {
	const link = "npmjs.com/package/@modelcontextprotocol/server-filesystem"
	listHosts := map[string]bool{"api.osv.dev": true, "api.npmjs.org": true}
	world := func(t *testing.T, blockLists bool) (*env.Env, *[]string) {
		rt := envtest.NewReplay(t)
		var asked []string
		tr := envtest.RoundTripFunc(func(r *http.Request) (*http.Response, error) {
			asked = append(asked, r.URL.Host)
			if blockLists && listHosts[r.URL.Host] {
				t.Errorf("asked %s with lookups off", r.URL)
				return nil, errors.New("blocked")
			}
			return rt.RoundTrip(r)
		})
		at := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
		e := envtest.Home(t, "empty", envtest.FetchTransport(tr), func(o *env.Options) { o.Now = func() time.Time { return at } })
		return e, &asked
	}

	e, asked := world(t, true)
	r, err := checkForTUI(e)(context.Background(), link, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Lists != check.ListsOff || r.Publisher.Downloads != nil {
		t.Errorf("lists %v, downloads %v", r.Lists, r.Publisher.Downloads)
	}
	if got := strings.Join(*asked, " "); got != "registry.npmjs.org registry.npmjs.org registry.modelcontextprotocol.io" {
		t.Errorf("asked: %s", got)
	}

	e, asked = world(t, false)
	if _, err := checkForTUI(e)(context.Background(), link, true, nil); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(*asked, " ")
	if !strings.Contains(got, "api.osv.dev") || !strings.Contains(got, "api.npmjs.org") {
		t.Errorf("lookups on did not ask the lists: %s", got)
	}
}
