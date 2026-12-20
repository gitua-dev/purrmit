package cli

import (
	"context"
	"sync"
	"time"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/store"
)

// lookupsTimeout bounds one round of lookups, of the plain list and of the interface alike: past
// it, what has not answered is a package without its facts (the interface had no
// bound of its own and waited on the HTTP client's timeouts). lookupsSlowAfter is when the plain
// list says on stderr that it is still waiting. Variables for the tests.
var (
	lookupsTimeout   = 45 * time.Second
	lookupsSlowAfter = 3 * time.Second
)

// lookupsOn: this build does the lookups of what is installed and the user said yes to them.
func lookupsOn(s store.Settings) bool { return lookupsReady && s.Lookups == store.LookupsYes }

// lookupInstalled is the round of lookups of what is installed: the names and
// versions of the packages the apps start, asked about in their registry and the open lists. The
// interface runs it in the background once the scan is on screen (tui.Input.Lookup); the plain
// list runs it before judging. lookups is the user's answer; with false nothing is asked.
func lookupInstalled(e *env.Env) func(ctx context.Context, targets []check.Target, lookups bool) *check.Lookups {
	return func(ctx context.Context, targets []check.Target, lookups bool) *check.Lookups {
		ctx, cancel := context.WithTimeout(ctx, lookupsTimeout)
		defer cancel()
		return check.LookupInstalled(ctx, e, targets, lookups, Version)
	}
}

// lookupScan runs the lookups on a scan that is not judged yet and puts their findings on it.
// slow, when not nil, is called once if the round is still running after lookupsSlowAfter.
func lookupScan(e *env.Env, apps []clients.AppResult, slow func()) *check.Lookups {
	if slow != nil {
		// The line is printed from the timer's goroutine; the round waits for it to be written
		// before the caller prints anything else (Stop does not wait for a callback that started).
		var said sync.WaitGroup
		said.Add(1)
		t := time.AfterFunc(lookupsSlowAfter, func() { defer said.Done(); slow() })
		defer func() {
			if t.Stop() {
				said.Done()
			}
			said.Wait()
		}()
	}
	l := lookupInstalled(e)(context.Background(), check.Targets(apps), true)
	check.Apply(apps, l)
	return l
}
