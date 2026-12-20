package envtest

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// recorded is one real answer from the fixture folders, keyed by method, address and body.
type recorded struct {
	status  int
	headers http.Header
	body    []byte
}

// Replay serves the recorded answers of tests/fixtures/registries and tests/fixtures/archives
// (their requests.tsv files), plus any answer a test adds with Add. A request that matches no row
// (method, address and body must all match) fails the test.
type Replay struct {
	t    testing.TB
	mu   sync.Mutex
	rows map[string]recorded
	seen []*http.Request
	keys []string
}

func rowKey(method, url, body string) string { return method + " " + url + " " + body }

// NewReplay loads both requests.tsv files.
func NewReplay(tb testing.TB) *Replay {
	tb.Helper()
	rt := &Replay{t: tb, rows: map[string]recorded{}}
	for _, dir := range []string{"registries", "archives"} {
		base := filepath.Join(RepoRoot(tb), "tests", "fixtures", dir)
		f, err := os.Open(filepath.Join(base, "requests.tsv"))
		if err != nil {
			tb.Fatal(err)
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			cols := strings.Split(sc.Text(), "\t")
			if len(cols) < 4 {
				continue
			}
			status, _ := strconv.Atoi(cols[1])
			body := ""
			if len(cols) > 4 {
				body = cols[4]
			}
			data, err := os.ReadFile(filepath.Join(base, cols[0]))
			if err != nil {
				tb.Fatal(err)
			}
			r := recorded{status: status, headers: http.Header{}, body: data}
			if hdr, err := os.ReadFile(filepath.Join(base, strings.TrimSuffix(cols[0], filepath.Ext(cols[0]))+".headers")); err == nil {
				r.headers = ParseHeaderFile(string(hdr))
			}
			rt.rows[rowKey(cols[2], cols[3], body)] = r
		}
		_ = f.Close()
	}
	return rt
}

// Add serves body with status for a GET of url (an answer built by the test, such as an archive
// it made). headers are name, value pairs.
func (r *Replay) Add(url string, status int, body []byte, headers ...string) {
	h := http.Header{}
	for i := 0; i+1 < len(headers); i += 2 {
		h.Set(headers[i], headers[i+1])
	}
	r.mu.Lock()
	r.rows[rowKey("GET", url, "")] = recorded{status: status, headers: h, body: body}
	r.mu.Unlock()
}

// AddPost serves body with status for a POST of url with exactly the request body reqBody.
func (r *Replay) AddPost(url, reqBody string, status int, body []byte) {
	r.mu.Lock()
	r.rows[rowKey("POST", url, reqBody)] = recorded{status: status, headers: http.Header{}, body: body}
	r.mu.Unlock()
}

// Seen returns the requests made so far, in order.
func (r *Replay) Seen() []*http.Request {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]*http.Request(nil), r.seen...)
}

// SeenKeys returns the requests made so far as "METHOD URL BODY", in order: what a test asserts
// to be asked (a replay rejects extra requests, not missing ones).
func (r *Replay) SeenKeys() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.keys...)
}

// RoundTrip answers from the rows.
func (r *Replay) RoundTrip(req *http.Request) (*http.Response, error) {
	var body string
	if req.Body != nil {
		b, _ := io.ReadAll(req.Body)
		body = string(b)
	}
	// The request line is spelled the way the recording script wrote it: the escaped path.
	key := rowKey(req.Method, req.URL.String(), body)
	r.mu.Lock()
	r.seen = append(r.seen, req)
	r.keys = append(r.keys, key)
	row, ok := r.rows[key]
	r.mu.Unlock()
	if !ok {
		r.t.Errorf("unexpected request: %s", key)
		return nil, errors.New("replay: unexpected request " + key)
	}
	return &http.Response{
		StatusCode: row.status, Status: strconv.Itoa(row.status), Header: row.headers.Clone(),
		Body: io.NopCloser(bytes.NewReader(row.body)), ContentLength: int64(len(row.body)), Request: req,
	}, nil
}

// ParseHeaderFile reads the output of curl -D: a status line, then "Name: value" lines.
func ParseHeaderFile(s string) http.Header {
	h := http.Header{}
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimRight(line, "\r")
		if k, v, ok := strings.Cut(line, ": "); ok {
			h.Add(k, v)
		}
	}
	return h
}

// RoundTripFunc is a stub transport.
type RoundTripFunc func(*http.Request) (*http.Response, error)

// RoundTrip calls f.
func (f RoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Reply builds a stub answer; headers are name, value pairs.
func Reply(req *http.Request, status int, body string, headers ...string) *http.Response {
	h := http.Header{}
	for i := 0; i+1 < len(headers); i += 2 {
		h.Set(headers[i], headers[i+1])
	}
	return &http.Response{
		StatusCode: status, Status: strconv.Itoa(status), Header: h, Request: req,
		Body: io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body)),
	}
}

// Blocking fails the test on any request: proof that nothing was sent.
func Blocking(tb testing.TB) http.RoundTripper {
	return RoundTripFunc(func(r *http.Request) (*http.Response, error) {
		tb.Errorf("a request was sent although none may be: %s %s", r.Method, r.URL)
		return nil, errors.New("blocked")
	})
}
