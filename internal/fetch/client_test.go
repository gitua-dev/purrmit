package fetch

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// stubErr is a timeout error that is not a failed dial.
type stubTimeout struct{}

func (stubTimeout) Error() string   { return "i/o timeout" }
func (stubTimeout) Timeout() bool   { return true }
func (stubTimeout) Temporary() bool { return true }

const npmDocJSON = `{"name":"x","dist-tags":{"latest":"1.0.0"},"versions":{"1.0.0":{"dist":{"tarball":"https://registry.npmjs.org/x/-/x-1.0.0.tgz"}}},"time":{"created":"2026-01-01T00:00:00.000Z","1.0.0":"2026-01-01T00:00:00.000Z"}}`

func TestTypedErrorsOfTheNetwork(t *testing.T) {
	dialFailed := &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}
	tests := []struct {
		name    string
		rt      roundTripFunc
		want    error
		inspect func(t *testing.T, err error)
	}{
		{"connection refused", func(r *http.Request) (*http.Response, error) { return nil, dialFailed }, ErrNoConnection,
			func(t *testing.T, err error) {
				var nc *NoConnectionError
				if !errors.As(err, &nc) || nc.Host != "registry.npmjs.org" {
					t.Errorf("host: %v", err)
				}
			}},
		{"dns failure", func(r *http.Request) (*http.Response, error) {
			return nil, &net.DNSError{Err: "no such host", Name: r.URL.Host, IsNotFound: true}
		}, ErrNoConnection, nil},
		{"timeout", func(r *http.Request) (*http.Response, error) { return nil, stubTimeout{} }, ErrRegistryDown,
			func(t *testing.T, err error) {
				var rd *RegistryDownError
				if !errors.As(err, &rd) || rd.Registry != "npm" {
					t.Errorf("registry name: %v", err)
				}
			}},
		{"not found", func(r *http.Request) (*http.Response, error) {
			return reply(r, 404, `{"error":"Not found"}`), nil
		}, ErrNotFound, nil},
		{"unauthorised is closed", func(r *http.Request) (*http.Response, error) { return reply(r, 401, ""), nil }, ErrNotFound, nil},
		// A 403 of a registry that is not GitHub is the site's protection, not a missing package.
		{"forbidden without limit headers", func(r *http.Request) (*http.Response, error) { return reply(r, 403, "no"), nil }, ErrRegistryDown, nil},
		{"rate limit 429", func(r *http.Request) (*http.Response, error) {
			return reply(r, 429, "slow down", "Retry-After", "120"), nil
		}, ErrRateLimited,
			func(t *testing.T, err error) {
				var rl *RateLimitedError
				if !errors.As(err, &rl) || !rl.Reset.Equal(time.Date(2026, 12, 4, 14, 7, 0, 0, time.UTC)) {
					t.Errorf("reset from Retry-After: %v", err)
				}
			}},
		{"server error", func(r *http.Request) (*http.Response, error) { return reply(r, 500, "oops"), nil }, ErrRegistryDown, nil},
		{"bad gateway", func(r *http.Request) (*http.Response, error) { return reply(r, 502, "oops"), nil }, ErrRegistryDown, nil},
		{"unexpected 4xx", func(r *http.Request) (*http.Response, error) { return reply(r, 400, "bad"), nil }, ErrRegistryDown, nil},
		{"truncated json", func(r *http.Request) (*http.Response, error) {
			return reply(r, 200, npmDocJSON[:60]), nil
		}, ErrRegistryDown, nil},
		{"html with status 200", func(r *http.Request) (*http.Response, error) {
			return reply(r, 200, "<!doctype html><html><body>Maintenance</body></html>"), nil
		}, ErrRegistryDown,
			func(t *testing.T, err error) {
				if !errors.Is(err, ErrBadBody) {
					t.Errorf("cause: %v", err)
				}
			}},
		{"empty body", func(r *http.Request) (*http.Response, error) { return reply(r, 200, ""), nil }, ErrRegistryDown, nil},
		{"json of another shape", func(r *http.Request) (*http.Response, error) { return reply(r, 200, `{"ok":true}`), nil }, ErrRegistryDown, nil},
		{"json array", func(r *http.Request) (*http.Response, error) { return reply(r, 200, `[]`), nil }, ErrRegistryDown, nil},
		{"body over the limit", func(r *http.Request) (*http.Response, error) {
			return reply(r, 200, `{"name":"`+strings.Repeat("a", MaxNPMDocBytes)+`"}`), nil
		}, ErrRegistryDown,
			func(t *testing.T, err error) {
				if !errors.Is(err, ErrBodyTooLarge) {
					t.Errorf("cause: %v", err)
				}
			}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := clientFor(t, tc.rt, Options{Lookups: true})
			pkg, err := c.NPMPackage(ctxBG, UserCheck, "x", "")
			if !errors.Is(err, tc.want) {
				t.Fatalf("want %v, got %v", tc.want, err)
			}
			if pkg != nil {
				t.Errorf("an error must come without a result, got %+v", pkg)
			}
			if tc.inspect != nil {
				tc.inspect(t, err)
			}
		})
	}
}

// The recorded headers of a GitHub answer carry x-ratelimit-reset as epoch seconds. The answer
// over the limit itself was not recorded (60 requests an hour would have had to be spent): its
// status and "remaining: 0" follow GitHub's documentation, the header names and the epoch form
// come from the recording.
func TestGitHubRateLimitFromRecordedHeaders(t *testing.T) {
	hdr := parseHeaderFile(string(fixtureBytes(t, "registries", "github_rate_limit.headers")))
	if hdr.Get("X-RateLimit-Reset") == "" || hdr.Get("X-RateLimit-Remaining") == "" {
		t.Fatalf("the recording lacks the rate-limit headers: %v", hdr)
	}
	for _, status := range []int{403, 429} {
		rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			resp := reply(r, status, `{"message":"API rate limit exceeded"}`)
			resp.Header = hdr.Clone()
			resp.Header.Set("X-RateLimit-Remaining", "0")
			return resp, nil
		})
		c := clientFor(t, rt, Options{Lookups: true})
		_, err := c.GitHubRepository(ctxBG, UserCheck, "anthropics", "skills")
		var rl *RateLimitedError
		if !errors.Is(err, ErrRateLimited) || !errors.As(err, &rl) {
			t.Fatalf("status %d: want a RateLimitedError, got %v", status, err)
		}
		if rl.Host != "api.github.com" || !rl.Reset.Equal(time.Unix(1796406309, 0)) {
			t.Errorf("status %d: %+v", status, rl)
		}
	}
}

func TestCodeloadNotFoundAnswers(t *testing.T) {
	c, _ := replayClient(t)
	for name, l := range map[string]Link{
		"missing repository": {Kind: KindGitHub, Owner: "designcomputer", Repo: "does-not-exist-zz"},
		"missing ref":        {Kind: KindGitHub, Owner: "designcomputer", Repo: "mysql_mcp_server", Ref: "no-such-ref-zz"},
	} {
		b, _, err := c.Archive(ctxBG, UserCheck, l)
		var nf *NotFoundError
		if !errors.Is(err, ErrNotFound) || !errors.As(err, &nf) || nf.Host != "codeload.github.com" || b != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestRedirectsOutsideTheListAreRefused(t *testing.T) {
	for name, target := range map[string]string{
		"other host":     "https://evil.example/x.tgz",
		"plain http":     "http://registry.npmjs.org/x.tgz",
		"lookalike":      "https://registry.npmjs.org.evil.example/x",
		"with userinfo":  "https://user@registry.npmjs.org/x",
		"with a port":    "https://registry.npmjs.org:8443/x",
		"on the s3 side": "https://s3.amazonaws.com/bucket/x",
	} {
		var hits []string
		rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			hits = append(hits, r.URL.String())
			if len(hits) == 1 {
				return reply(r, 302, "", "Location", target), nil
			}
			t.Errorf("%s: the redirect was followed to %s", name, r.URL)
			return reply(r, 200, "{}"), nil
		})
		c := clientFor(t, rt, Options{Lookups: true})
		_, err := c.NPMPackage(ctxBG, UserCheck, "x", "")
		if !errors.Is(err, ErrRegistryDown) || !errors.Is(err, ErrRedirectRefused) {
			t.Errorf("%s: %v", name, err)
		}
		if len(hits) != 1 {
			t.Errorf("%s: requests made: %v", name, hits)
		}
	}
}

func TestRedirectWithinTheListIsFollowed(t *testing.T) {
	n := 0
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		n++
		if n == 1 {
			return reply(r, 301, "", "Location", "https://registry.npmjs.org/x-renamed"), nil
		}
		return reply(r, 200, npmDocJSON), nil
	})
	c := clientFor(t, rt, Options{Lookups: true})
	if _, err := c.NPMPackage(ctxBG, UserCheck, "x", ""); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("requests: %d", n)
	}
}

func TestRedirectLoopStops(t *testing.T) {
	n := 0
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		n++
		return reply(r, 302, "", "Location", "https://registry.npmjs.org/loop"), nil
	})
	c := clientFor(t, rt, Options{Lookups: true})
	_, err := c.NPMPackage(ctxBG, UserCheck, "x", "")
	if !errors.Is(err, ErrRegistryDown) || n > maxRedirects+1 {
		t.Errorf("%v after %d requests", err, n)
	}
}

func TestRequestsCarryOnlyTheUserAgent(t *testing.T) {
	var seen []*http.Request
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		seen = append(seen, r)
		switch r.URL.Host {
		case "api.osv.dev":
			return reply(r, 200, `{}`), nil
		case "pypi.org":
			return reply(r, 200, `{"info":{"name":"x","version":"1"},"releases":{}}`), nil
		case "api.github.com":
			return reply(r, 200, `{"full_name":"o/r","default_branch":"main","archived":false}`), nil
		case "raw.githubusercontent.com":
			return reply(r, 200, "x"), nil
		}
		return reply(r, 200, npmDocJSON), nil
	})
	c := clientFor(t, rt, Options{Lookups: true, Version: "1.2.3"})
	_, _ = c.NPMPackage(ctxBG, UserCheck, "x", "")
	_, _ = c.PyPIPackage(ctxBG, UserCheck, "x", "")
	_, _ = c.OSVQuery(ctxBG, UserCheck, EcosystemNPM, "x", "1.0.0")
	_, _ = c.GitHubRepository(ctxBG, UserCheck, "o", "r")
	_, _ = c.Tree(ctxBG, UserCheck, "o", "r", "main")
	_, _, _ = c.Files(ctxBG, UserCheck, "o", "r", mysqlCommit, []TreeEntry{{Path: "a", Size: 1}}, DefaultFileLimits())
	if len(seen) != 6 {
		t.Fatalf("requests: %d", len(seen))
	}
	allowed := map[string]bool{"User-Agent": true, "Accept": true, "Content-Type": true}
	for _, r := range seen {
		if r.URL.Scheme != "https" {
			t.Errorf("not https: %s", r.URL)
		}
		if got := r.Header.Get("User-Agent"); got != "purrmit/1.2.3" {
			t.Errorf("User-Agent %q", got)
		}
		for k := range r.Header {
			if !allowed[k] {
				t.Errorf("unexpected header %s on %s", k, r.URL)
			}
		}
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Referer") != "" {
			t.Errorf("identifying header on %s", r.URL)
		}
	}
}

func TestUserAgentDefaultsToDev(t *testing.T) {
	var ua string
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		ua = r.Header.Get("User-Agent")
		return reply(r, 200, npmDocJSON), nil
	})
	c := clientFor(t, rt, Options{Lookups: true})
	_, _ = c.NPMPackage(ctxBG, UserCheck, "x", "")
	if ua != "purrmit/dev" {
		t.Errorf("User-Agent %q", ua)
	}
}

func TestOnlyTheFixedHostsAreReachable(t *testing.T) {
	c := clientFor(t, blockingTransport(t), Options{Lookups: true})
	for _, u := range []string{
		"https://evil.example/x", "http://registry.npmjs.org/x", "https://registry.npmjs.org:444/x",
		"https://user@registry.npmjs.org/x", "ftp://registry.npmjs.org/x", "https://github.com/o/r",
	} {
		if resp, err := c.do(ctxBG, request{method: "GET", url: u}); err == nil {
			_ = resp.Body.Close()
			t.Errorf("%s was requested", u)
		}
	}
}

// With lookups off the client sends only requests needed for the user's explicit check.
func TestLookupsOffSendsNothingUnlessTheUserAsked(t *testing.T) {
	c := clientFor(t, blockingTransport(t), Options{Lookups: false})
	link := Link{Kind: KindGitHub, Owner: "o", Repo: "r"}
	calls := map[string]func(p Purpose) error{
		"Archive":     func(p Purpose) error { _, _, err := c.Archive(ctxBG, p, link); return err },
		"NPMPackage":  func(p Purpose) error { _, err := c.NPMPackage(ctxBG, p, "x", ""); return err },
		"PyPIPackage": func(p Purpose) error { _, err := c.PyPIPackage(ctxBG, p, "x", ""); return err },
		"GitHubRepository": func(p Purpose) error {
			_, err := c.GitHubRepository(ctxBG, p, "o", "r")
			return err
		},
		"Tree": func(p Purpose) error { _, err := c.Tree(ctxBG, p, "o", "r", ""); return err },
		"Files": func(p Purpose) error {
			_, _, err := c.Files(ctxBG, p, "o", "r", mysqlCommit, []TreeEntry{{Path: "a", Size: 1}}, DefaultFileLimits())
			return err
		},
		"PackageArchive": func(p Purpose) error {
			_, _, err := c.PackageArchive(ctxBG, p, "https://registry.npmjs.org/x/-/x-1.0.0.tgz")
			return err
		},
		"NPMWeeklyDownloads": func(p Purpose) error { _, err := c.NPMWeeklyDownloads(ctxBG, p, "x"); return err },
		"OSVQuery":           func(p Purpose) error { _, err := c.OSVQuery(ctxBG, p, EcosystemNPM, "x", ""); return err },
		"MCPRegistrySearch":  func(p Purpose) error { _, err := c.MCPRegistrySearch(ctxBG, p, "x", 3); return err },
	}
	for name, call := range calls {
		if err := call(Background); !errors.Is(err, ErrLookupsOff) {
			t.Errorf("%s under Background: %v", name, err)
		}
	}
	// The zero Purpose is the restricted one.
	if _, err := c.NPMPackage(ctxBG, 0, "x", ""); !errors.Is(err, ErrLookupsOff) {
		t.Errorf("zero Purpose: %v", err)
	}
	// Under UserCheck the lists stay closed.
	for _, name := range []string{"NPMWeeklyDownloads", "OSVQuery"} {
		if err := calls[name](UserCheck); !errors.Is(err, ErrLookupsOff) {
			t.Errorf("%s under UserCheck: %v", name, err)
		}
	}
}

func TestLookupsOffStillRunsWhatTheUserAsked(t *testing.T) {
	rt := newReplay(t)
	c := clientFor(t, rt, Options{Lookups: false, Version: "dev"})
	if _, err := c.MCPRegistrySearch(ctxBG, UserCheck, "filesystem", 3); err != nil {
		t.Errorf("MCP registry document: %v", err)
	}
	if _, err := c.NPMPackage(ctxBG, UserCheck, "@modelcontextprotocol/server-filesystem", ""); err != nil {
		t.Errorf("npm document: %v", err)
	}
	if _, err := c.PyPIPackage(ctxBG, UserCheck, "mcp-server-fetch", ""); err != nil {
		t.Errorf("pypi document: %v", err)
	}
	if _, err := c.GitHubRepository(ctxBG, UserCheck, "anthropics", "skills"); err != nil {
		t.Errorf("github document: %v", err)
	}
	l := Link{Kind: KindGitHub, Owner: "designcomputer", Repo: "mysql_mcp_server", Ref: "943ce83816372a03e5872be5424ebfcf252aa5ac"}
	if b, info, err := c.Archive(ctxBG, UserCheck, l); err != nil || b == nil || info.FilesRead == 0 {
		t.Errorf("download: %v", err)
	}
	if len(rt.Seen()) != 5 {
		t.Errorf("requests: %d", len(rt.Seen()))
	}
}

func TestLookupsOnAllowsBackground(t *testing.T) {
	c, rt := replayClient(t)
	if _, err := c.NPMWeeklyDownloads(ctxBG, Background, "@modelcontextprotocol/server-filesystem"); err != nil {
		t.Fatal(err)
	}
	if len(rt.Seen()) != 1 {
		t.Errorf("requests: %d", len(rt.Seen()))
	}
}

// Cancelling the context stops a download that is in progress and returns the context's error.
func TestCancelStopsADownload(t *testing.T) {
	data := fixtureBytes(t, "archives", "github_mysql_mcp_server_943ce83.tar.gz")
	ctx, cancel := context.WithCancel(ctxBG)
	var delivered atomic.Int64
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		pr, pw := io.Pipe()
		go func() {
			// Send a first part, then cancel while the rest is still to come.
			_, _ = pw.Write(data[:len(data)/3])
			delivered.Store(int64(len(data) / 3))
			cancel()
			time.Sleep(50 * time.Millisecond)
			_, _ = pw.Write(data[len(data)/3:])
			_ = pw.Close()
		}()
		resp := reply(r, 200, "")
		resp.Body = pr
		resp.ContentLength = -1
		return resp, nil
	})
	c := clientFor(t, rt, Options{Lookups: true})
	start := time.Now()
	b, info, err := c.Archive(ctx, UserCheck, Link{Kind: KindGitHub, Owner: "o", Repo: "r"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
	if b != nil {
		t.Error("a cancelled download must return no bundle")
	}
	if info.FilesRead != 0 {
		t.Errorf("info: %+v", info)
	}
	if time.Since(start) > 5*time.Second {
		t.Error("cancel was slow")
	}
}

func TestCancelledBeforeTheRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(ctxBG)
	cancel()
	c := clientFor(t, blockingTransport(t), Options{Lookups: true})
	if _, err := c.NPMPackage(ctx, UserCheck, "x", ""); !errors.Is(err, context.Canceled) {
		t.Errorf("want context.Canceled, got %v", err)
	}
}

func TestDeadlineIsTheContextsError(t *testing.T) {
	ctx, cancel := context.WithTimeout(ctxBG, 20*time.Millisecond)
	defer cancel()
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done()
		return nil, r.Context().Err()
	})
	c := clientFor(t, rt, Options{Lookups: true})
	if _, err := c.NPMPackage(ctx, UserCheck, "x", ""); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("want DeadlineExceeded, got %v", err)
	}
}

func TestTooLargeContentLengthStopsAtOnce(t *testing.T) {
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		resp := reply(r, 200, "")
		resp.ContentLength = MaxCompressedBytes + 1
		resp.Body = io.NopCloser(&neverRead{t})
		return resp, nil
	})
	c := clientFor(t, rt, Options{Lookups: true})
	_, _, err := c.Archive(ctxBG, UserCheck, Link{Kind: KindGitHub, Owner: "o", Repo: "r"})
	var tl *TooLargeError
	if !errors.Is(err, ErrTooLarge) || !errors.As(err, &tl) || tl.Limit != LimitCompressed {
		t.Fatalf("got %v", err)
	}
}

type neverRead struct{ t *testing.T }

func (n *neverRead) Read([]byte) (int, error) {
	n.t.Error("the body was read although its declared length is over the limit")
	return 0, io.EOF
}

func TestBrokenConnectionDuringDownload(t *testing.T) {
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		resp := reply(r, 200, "")
		resp.ContentLength = -1
		resp.Body = io.NopCloser(io.MultiReader(strings.NewReader("\x1f\x8b\x08"), errReader{&net.OpError{Op: "read", Err: errors.New("connection reset by peer")}}))
		return resp, nil
	})
	c := clientFor(t, rt, Options{Lookups: true})
	_, _, err := c.Archive(ctxBG, UserCheck, Link{Kind: KindGitHub, Owner: "o", Repo: "r"})
	if !errors.Is(err, ErrNoConnection) {
		t.Fatalf("a dropped connection is not a damaged archive: %v", err)
	}
}

type errReader struct{ err error }

func (e errReader) Read([]byte) (int, error) { return 0, e.err }
