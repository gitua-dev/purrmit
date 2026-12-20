// Package envnet provides purrmit's HTTP client. It lives apart from internal/env so binaries
// built from internal/env alone have no network code.
package envnet

import (
	"errors"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/gitua-dev/purrmit/internal/env"
)

// Network timeouts of the one HTTP client purrmit uses. A download is bounded by its own size
// limit and by the caller's context; these bound a server that stops answering.
const (
	dialTimeout           = 10 * time.Second
	tlsHandshakeTimeout   = 10 * time.Second
	responseHeaderTimeout = 20 * time.Second
	clientTimeout         = 3 * time.Minute
)

// ErrNetworkInTest is what a jailed Env's HTTP client answers when the test did not choose a
// transport: a test never reaches the real network by accident.
var ErrNetworkInTest = errors.New("envnet: a jailed environment has no network transport; set Env.Transport (envtest.FetchTransport)")

var (
	realTransportOnce sync.Once
	realTransport     *http.Transport
)

// sharedTransport is the real transport. It is not exported: a real Env reaches it through
// Client, and the opt-in of the live contract tests lives in net_live.go behind the `live`
// build tag, so ordinary code (tests included) cannot ask for the real network.
func sharedTransport() *http.Transport {
	realTransportOnce.Do(func() {
		realTransport = &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			DialContext:           (&net.Dialer{Timeout: dialTimeout, KeepAlive: 30 * time.Second}).DialContext,
			TLSHandshakeTimeout:   tlsHandshakeTimeout,
			ResponseHeaderTimeout: responseHeaderTimeout,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          8,
			IdleConnTimeout:       30 * time.Second,
		}
	})
	return realTransport
}

// Client returns the HTTP client for purrmit's own requests: timeouts set, no cookie jar, the
// system's proxy settings honoured by the standard transport. Every caller gets a fresh client
// value over a shared transport and may change it (for example its redirect policy).
//
// The transport is Env.Transport when it is set. Otherwise a real Env uses the real transport
// and a jailed Env (tests) one that fails every request with ErrNetworkInTest. A Transport that
// is not an http.RoundTripper also fails every request: a mistake never opens the real network.
func Client(e *env.Env) *http.Client {
	c := &http.Client{Timeout: clientTimeout}
	switch rt, isTransport := e.Transport.(http.RoundTripper); {
	case isTransport:
		c.Transport = rt
	case e.Transport == nil && !e.Jailed():
		c.Transport = sharedTransport()
	default:
		c.Transport = failingTransport{}
	}
	return c
}

type failingTransport struct{}

func (failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, ErrNetworkInTest
}
