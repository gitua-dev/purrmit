package envnet_test

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envnet"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
)

type stubTransport struct{ got *http.Request }

func (s *stubTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	s.got = r
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("ok")), Request: r}, nil
}

// get makes a request and closes the body of an answer, if there is one.
func get(e *env.Env) error {
	resp, err := envnet.Client(e).Get("https://registry.npmjs.org/x")
	if err == nil {
		_ = resp.Body.Close()
	}
	return err
}

func TestHTTPClientOfJailedEnvFailsByDefault(t *testing.T) {
	e := envtest.Home(t, "")
	if err := get(e); !errors.Is(err, envnet.ErrNetworkInTest) {
		t.Fatalf("want ErrNetworkInTest, got %v", err)
	}
}

func TestHTTPClientUsesTheTestTransport(t *testing.T) {
	st := &stubTransport{}
	e := envtest.Home(t, "", envtest.FetchTransport(st))
	resp, err := envnet.Client(e).Get("https://registry.npmjs.org/x")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if st.got == nil || st.got.URL.Host != "registry.npmjs.org" {
		t.Fatalf("transport did not see the request: %+v", st.got)
	}
	// Another environment keeps the safe default.
	other := envtest.Home(t, "")
	if err := get(other); !errors.Is(err, envnet.ErrNetworkInTest) {
		t.Fatalf("a second environment must not inherit the transport: %v", err)
	}
}

// A nil transport means "none chosen": the jailed Env refuses, it must not panic.
func TestHTTPClientWithNilTransportRefuses(t *testing.T) {
	e := envtest.Home(t, "", envtest.FetchTransport(nil))
	if err := get(e); !errors.Is(err, envnet.ErrNetworkInTest) {
		t.Fatalf("want ErrNetworkInTest, got %v", err)
	}
}

// The transport is a field of the Env, so two environments never share one by accident.
func TestHTTPClientTransportIsPerEnv(t *testing.T) {
	a, b := &stubTransport{}, &stubTransport{}
	ea := envtest.Home(t, "", envtest.FetchTransport(a))
	eb := envtest.Home(t, "", envtest.FetchTransport(b))
	if err := get(ea); err != nil {
		t.Fatal(err)
	}
	if a.got == nil || b.got != nil {
		t.Fatalf("the request went to the wrong transport: a=%v b=%v", a.got, b.got)
	}
	if err := get(eb); err != nil || b.got == nil {
		t.Fatalf("second env: %v", err)
	}
}

// The real transport is not reachable by ordinary code: the functions that hand it out exist
// only in files that carry the `live` build tag.
func TestRealTransportOnlyBehindLiveTag(t *testing.T) {
	root := envtest.RepoRoot(t)
	for _, dir := range []string{"internal/env", "internal/env/envnet", "internal/env/envtest"} {
		entries, err := os.ReadDir(filepath.Join(root, dir))
		if err != nil {
			t.Fatal(err)
		}
		for _, ent := range entries {
			if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".go") || strings.HasSuffix(ent.Name(), "_test.go") {
				continue
			}
			path := filepath.Join(root, dir, ent.Name())
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			live := strings.HasPrefix(string(data), "//go:build live\n")
			file, err := parser.ParseFile(token.NewFileSet(), path, data, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range file.Decls {
				fn, ok := d.(*ast.FuncDecl)
				if !ok || fn.Recv != nil {
					continue
				}
				switch fn.Name.Name {
				case "RealTransport", "FetchRealNetwork", "SetJailTransport":
					if !live {
						t.Errorf("%s/%s declares %s without the live build tag", dir, ent.Name(), fn.Name.Name)
					}
				}
			}
		}
	}
}

func TestHTTPClientShape(t *testing.T) {
	c := envnet.Client(envtest.Home(t, ""))
	if c.Jar != nil {
		t.Error("the client must not keep cookies")
	}
	if c.Timeout <= 0 {
		t.Error("the client needs an overall timeout")
	}
	if c2 := envnet.Client(envtest.Home(t, "")); c2 == c {
		t.Error("each call returns its own client value")
	}
}

// A Transport that is not a transport refuses every request, for a real Env too: a mistake must
// not open the real network.
func TestClientWithAWrongTransportRefuses(t *testing.T) {
	e := env.New(env.Options{Home: t.TempDir(), Transport: "not a transport"})
	if err := get(e); !errors.Is(err, envnet.ErrNetworkInTest) {
		t.Fatalf("want ErrNetworkInTest, got %v", err)
	}
}

// internal/env has no network code, so a helper built only from it cannot open a connection.
// This test checks the package's imports and names the offending file. The binary test
// covers the full dependency tree.
func TestEnvPackageImportsNoNetwork(t *testing.T) {
	dir := filepath.Join(envtest.RepoRoot(t), "internal", "env")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, ent := range entries {
		if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".go") || strings.HasSuffix(ent.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, ent.Name()), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range file.Imports {
			if p := strings.Trim(imp.Path.Value, `"`); p == "net" || strings.HasPrefix(p, "net/") && p != "net/url" && p != "net/netip" {
				t.Errorf("internal/env/%s imports %s", ent.Name(), p)
			}
		}
	}
}
