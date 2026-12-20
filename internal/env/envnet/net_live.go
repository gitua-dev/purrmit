//go:build live

package envnet

import "net/http"

// RealTransport is the transport a real Env uses. It exists only when the tests are built with
// the `live` tag, for the contract tests that ask the public services (envtest.FetchRealNetwork).
func RealTransport() http.RoundTripper { return sharedTransport() }
