// Package fetch looks at a link without running anything: it classifies what the user pasted,
// downloads a GitHub repository or a package archive into memory under hard limits, lists the
// files of a repository of any size and fetches the wanted ones (Tree, Files), and asks
// the public registries for the facts a check shows (who published, how old, which version,
// whether it is on a list of malicious or vulnerable packages).
//
// It is plumbing only. It writes nothing to disk, starts no process, builds no HTTP client of
// its own (the environment's client carries the timeouts and the test transport) and words no
// text for the user: every outcome is a typed error or a plain struct, and a fact that could
// not be obtained is absent (a nil pointer), never zero.
package fetch

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envnet"
	"github.com/gitua-dev/purrmit/internal/textfile"
)

// Purpose is why a request is made. It decides what the saved "lookups" setting allows.
type Purpose int

const (
	// Background: purrmit looks up installed extensions by itself. The zero value, so a request
	// built without thinking is the restricted kind. With lookups off nothing is sent.
	Background Purpose = iota
	// UserCheck: the user pasted a link and asked. The download and the registry document of the
	// pasted thing and its MCP metadata are requested even with lookups off.
	UserCheck
)

// Limits of one download and of one JSON answer.
const (
	// MaxCompressedBytes bounds the compressed stream (the file as it comes over the wire).
	MaxCompressedBytes = 50 << 20
	// MaxUnpackedBytes bounds the sum of the unpacked file sizes of an archive.
	MaxUnpackedBytes = textfile.MaxBundleBytes
	// MaxEntries bounds the number of entries of an archive.
	MaxEntries = textfile.MaxBundleEntries
	// MaxJSONBytes bounds the answer of every JSON endpoint except an npm package document.
	MaxJSONBytes = 2 << 20
	// MaxNPMDocBytes bounds an npm package document, which lists every version: the one of
	// @types/node measured 11.2 MB on 2026-12-04, the recorded @modelcontextprotocol/server-filesystem
	// is 107 KB.
	MaxNPMDocBytes = 24 << 20
)

// allowedHosts is the whole list of hosts purrmit talks to, always over HTTPS.
var allowedHosts = map[string]string{
	"registry.npmjs.org":               "npm",
	"api.npmjs.org":                    "npm",
	"pypi.org":                         "PyPI",
	"files.pythonhosted.org":           "PyPI",
	"api.osv.dev":                      "OSV",
	"api.github.com":                   "GitHub",
	"codeload.github.com":              "GitHub",
	"raw.githubusercontent.com":        "GitHub",
	"registry.modelcontextprotocol.io": "MCP registry",
}

// maxRedirects bounds a redirect chain.
const maxRedirects = 5

// Options builds a Client.
type Options struct {
	// Lookups is the saved setting (store.Settings.Lookups): false means purrmit makes no
	// request by itself and, for a link the user pasted, only the download and the registry
	// document of that thing.
	Lookups bool
	// Version is put into the User-Agent as "purrmit/<Version>"; "dev" when empty.
	Version string
}

// Client makes the requests. It is safe for concurrent use.
type Client struct {
	http    *http.Client
	lookups bool
	ua      string
	now     func() time.Time
}

// New builds a Client over the environment's HTTP client. The client is the only one in the
// program; here only its redirect rule is set.
func New(e *env.Env, o Options) *Client {
	hc := *envnet.Client(e)
	hc.CheckRedirect = checkRedirect
	v := o.Version
	if v == "" {
		v = "dev"
	}
	return &Client{http: &hc, lookups: o.Lookups, ua: "purrmit/" + v, now: e.Now}
}

// checkRedirect follows a redirect only to the same host as the request before it, over HTTPS,
// without a port or userinfo, and not past the chain limit. The consent rule is checked per
// request (see gate), so a redirect must not turn an allowed request into one of another class:
// another host of the list is refused like any other host. None of the recorded answers
// (tests/fixtures/registries and archives, requests.tsv) is a redirect, so no cross-host hop is
// allowed for any operation.
//
// Go sets the Referer of the new request before this runs; it is dropped, so the second request
// tells the next host nothing about the first.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) == 0 || len(via) >= maxRedirects {
		return ErrRedirectRefused
	}
	if req.URL.Scheme != "https" || req.URL.Port() != "" || req.URL.User != nil {
		return ErrRedirectRefused
	}
	host := strings.ToLower(req.URL.Hostname())
	if _, ok := allowedHosts[host]; !ok || host != strings.ToLower(via[len(via)-1].URL.Hostname()) {
		return ErrRedirectRefused
	}
	req.Header.Del("Referer")
	return nil
}

// LookupsOn reports whether the user agreed to lookups about things purrmit found by itself.
func (c *Client) LookupsOn() bool { return c.lookups }

// class tells the consent rule what a request is.
type class int

const (
	// classOwn: the download or registry metadata of the thing the user asked to check.
	classOwn class = iota
	// classList: a lookup about a thing (the open lists, download counts).
	classList
)

// gate enforces lookup consent: with lookups off a Background request, and a list
// request of any purpose, is refused before anything touches the transport.
func (c *Client) gate(p Purpose, cl class) error {
	if c.lookups {
		return nil
	}
	if p != UserCheck || cl == classList {
		return ErrLookupsOff
	}
	return nil
}

// registryName is the name shown for a host.
func registryName(host string) string {
	if n, ok := allowedHosts[host]; ok {
		return n
	}
	return host
}

// request is one HTTP exchange.
type request struct {
	method string
	url    string
	body   []byte
	// accept is the Accept header.
	accept string
	// missing is one more status with which this service says that the thing is not there; 0 for none.
	missing int
}

// do sends the request and returns the response for a 2xx answer. Everything else becomes a
// typed error. The caller closes the body.
func (c *Client) do(ctx context.Context, rq request) (*http.Response, error) {
	u, err := url.Parse(rq.url)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return nil, ErrNotALink
	}
	host := strings.ToLower(u.Hostname())
	if _, ok := allowedHosts[host]; !ok {
		return nil, &UnsupportedSiteError{Host: safeHost(host)}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var body io.Reader
	if rq.body != nil {
		body = bytes.NewReader(rq.body)
	}
	req, err := http.NewRequestWithContext(ctx, rq.method, rq.url, body)
	if err != nil {
		return nil, ErrNotALink
	}
	req.Header.Set("User-Agent", c.ua)
	if rq.accept != "" {
		req.Header.Set("Accept", rq.accept)
	}
	if rq.body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if cerr := ctx.Err(); cerr != nil {
			return nil, cerr
		}
		return nil, c.transportError(host, err)
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return resp, nil
	}
	defer func() { _ = resp.Body.Close() }()
	if rq.missing != 0 && resp.StatusCode == rq.missing {
		return nil, &NotFoundError{Host: host}
	}
	return nil, c.statusError(host, resp)
}

// transportError sorts a failed exchange: a host that cannot be reached is "no connection"; a
// host that was reached but stopped answering, or refused a redirect, is "registry down".
//
// The *url.Error the HTTP client wraps every failure in is peeled off: its text holds the whole
// address, query string included (the MCP registry search carries the user's words there), and
// no error of this package may carry it.
func (c *Client) transportError(host string, err error) error {
	for {
		var ue *url.Error
		if !errors.As(err, &ue) || ue.Err == nil {
			break
		}
		err = ue.Err
	}
	if errors.Is(err, ErrRedirectRefused) {
		return &RegistryDownError{Registry: registryName(host), Cause: ErrRedirectRefused}
	}
	var opErr *net.OpError
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) || (errors.As(err, &opErr) && opErr.Op == "dial") {
		return &NoConnectionError{Host: host, Cause: err}
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return &RegistryDownError{Registry: registryName(host), Cause: err}
	}
	return &NoConnectionError{Host: host, Cause: err}
}

// maxErrorBody bounds how much of an error answer is read to tell a rate limit from a refusal.
const maxErrorBody = 4 << 10

// maxRetryAfter bounds a Retry-After that is believed.
const maxRetryAfter = 24 * time.Hour

// statusError turns a non-2xx answer into a typed error. The host named in it is the one that
// answered (the last request of a redirect chain), not the first.
func (c *Client) statusError(host string, resp *http.Response) error {
	if resp.Request != nil && resp.Request.URL != nil {
		if h := strings.ToLower(resp.Request.URL.Hostname()); h != "" {
			host = h
		}
	}
	code := resp.StatusCode
	switch code {
	case http.StatusTooManyRequests:
		return &RateLimitedError{Host: host, Reset: c.resetTime(resp)}
	case http.StatusForbidden:
		if resp.Header.Get("X-RateLimit-Remaining") == "0" || resp.Header.Get("Retry-After") != "" {
			return &RateLimitedError{Host: host, Reset: c.resetTime(resp)}
		}
		if registryName(host) != "GitHub" {
			// A refusal by the site's protection is not "no such package".
			return &RegistryDownError{Registry: registryName(host), Cause: errors.New("status 403")}
		}
		// GitHub also answers 403 for a limit without saying so in the headers, and for a
		// private repository: the text of the answer tells them apart.
		body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
		if bytes.Contains(bytes.ToLower(body), []byte("rate limit")) {
			return &RateLimitedError{Host: host, Reset: c.resetTime(resp)}
		}
		return &NotFoundError{Host: host}
	case http.StatusNotFound, http.StatusGone, http.StatusUnauthorized, http.StatusUnavailableForLegalReasons:
		return &NotFoundError{Host: host}
	default:
		return &RegistryDownError{Registry: registryName(host), Cause: errors.New("status " + strconv.Itoa(code))}
	}
}

// resetTime reads when a limit lifts. Retry-After (seconds or an HTTP date, at most a day away)
// wins over X-RateLimit-Reset (epoch seconds); one that cannot be believed is passed over. The
// zero time when nothing is there or readable.
func (c *Client) resetTime(resp *http.Response) time.Time {
	now := c.now()
	if v := strings.TrimSpace(resp.Header.Get("Retry-After")); v != "" {
		if sec, err := strconv.ParseInt(v, 10, 64); err == nil {
			if sec >= 0 && time.Duration(sec) < maxRetryAfter/time.Second {
				return now.Add(time.Duration(sec) * time.Second).UTC()
			}
		} else if t, err := http.ParseTime(v); err == nil {
			if t.Before(now) {
				return now.UTC()
			}
			if t.Sub(now) <= maxRetryAfter {
				return t.UTC()
			}
		}
	}
	if v := resp.Header.Get("X-RateLimit-Reset"); v != "" {
		if sec, err := strconv.ParseInt(v, 10, 64); err == nil && sec > 0 {
			return time.Unix(sec, 0).UTC()
		}
	}
	return time.Time{}
}

// readJSON sends the request and reads the body, at most limit bytes. Reading problems of a
// body that arrived (cut off, too long) are the registry's.
func (c *Client) readJSON(ctx context.Context, rq request, limit int64) ([]byte, error) {
	resp, err := c.do(ctx, rq)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	host := hostOf(rq.url)
	data, err := io.ReadAll(io.LimitReader(&ctxReader{ctx: ctx, r: resp.Body}, limit+1))
	if err != nil {
		if cerr := ctx.Err(); cerr != nil {
			return nil, cerr
		}
		return nil, &RegistryDownError{Registry: registryName(host), Cause: errors.Join(ErrBadBody, err)}
	}
	if int64(len(data)) > limit {
		return nil, &RegistryDownError{Registry: registryName(host), Cause: ErrBodyTooLarge}
	}
	return data, nil
}

// ctxReader stops reading as soon as the context is done, so a cancelled download frees its
// buffers at once.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c *ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

// badBody is the error for an answer that is not the expected shape.
func badBody(host string) error {
	return &RegistryDownError{Registry: registryName(host), Cause: ErrBadBody}
}

// hostOf is the lower-case host name of an address that do() already accepted.
func hostOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}
