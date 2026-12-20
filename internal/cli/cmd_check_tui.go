package cli

import (
	"context"

	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/env"
)

// checkForTUI is the check of a link as the interface runs it (tui.Input.Check): check.Run on the
// real environment, the lookups as the interface's settings say (the saved answer, as
// `purrmit check` follows it). The memory of checks is written by tui.Input.Remember when the
// interface takes the result, so a check cancelled with Esc is never remembered.
//
// The interface reaches the network only through this function, and only when the user presses
// Enter on a link: internal/tui imports neither internal/fetch nor its HTTP client
// (TestShippedBuildStaysOffline and TestInterfaceHasNoNetworkOfItsOwn).
func checkForTUI(e *env.Env) func(ctx context.Context, text string, lookups bool, progress func(check.Step)) (*check.Report, error) {
	return func(ctx context.Context, text string, lookups bool, progress func(check.Step)) (*check.Report, error) {
		report, err := check.Run(ctx, e, text, check.Options{Lookups: lookups, Version: Version, Progress: progress})
		if err != nil {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return report, nil
	}
}

// rememberForTUI writes a check the interface took (tui.Input.Remember). A memory that cannot be
// written does not undo the check, as in runCheck.
func rememberForTUI(e *env.Env) func(*check.Report) {
	return func(r *check.Report) { _ = check.Remember(e, r) }
}
