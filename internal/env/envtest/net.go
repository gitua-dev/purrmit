package envtest

import (
	"net/http"

	"github.com/gitua-dev/purrmit/internal/env"
)

// FetchTransport makes the environment's HTTP client send every request through rt, a replay or a
// stub of the test's own. Without it (or with a nil rt) a jailed environment's client fails every
// request (envnet.ErrNetworkInTest): a test never reaches the real network by accident.
func FetchTransport(rt http.RoundTripper) Option {
	return func(o *env.Options) { o.Transport = rt }
}
