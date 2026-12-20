//go:build live

package envtest

import "github.com/gitua-dev/purrmit/internal/env/envnet"

// FetchRealNetwork lets the environment's client use the real network. Only the contract tests
// behind the `live` build tag can use it: the function does not exist in an ordinary build.
func FetchRealNetwork() Option { return FetchTransport(envnet.RealTransport()) }
