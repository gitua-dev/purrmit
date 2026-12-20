package env_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

// Functions that reach the real machine. Outside internal/env they are forbidden in every file;
// the file-system ones are allowed in tests, which build their own fixtures in temp directories.
var (
	forbiddenEverywhere = map[string]bool{
		"os.Getenv": true, "os.LookupEnv": true, "os.Environ": true, "os.ExpandEnv": true,
		"os.Expand": true, "os.UserHomeDir": true, "os.UserConfigDir": true,
		"os.UserCacheDir": true, "os.Getwd": true, "os.Hostname": true, "os.Executable": true,
		"os.StartProcess": true, "user.Current": true, "user.Lookup": true,
	}
	forbiddenOutsideTests = map[string]bool{
		"os.ReadFile": true, "os.WriteFile": true, "os.Open": true, "os.OpenFile": true,
		"os.Create": true, "os.CreateTemp": true, "os.ReadDir": true, "os.Stat": true,
		"os.Lstat": true, "os.Remove": true, "os.RemoveAll": true, "os.Rename": true,
		"os.Mkdir": true, "os.MkdirAll": true, "os.MkdirTemp": true, "os.Symlink": true,
		"os.Link": true, "os.Readlink": true, "os.Chmod": true, "os.Chown": true,
		"os.Chtimes": true, "os.Truncate": true, "os.DirFS": true, "os.TempDir": true,
		"os.CopyFS": true, "os.OpenRoot": true, "os.OpenInRoot": true,
		"filepath.Walk": true, "filepath.WalkDir": true, "filepath.Glob": true,
		"filepath.EvalSymlinks": true, "filepath.Abs": true,
	}
	forbiddenImports = map[string]bool{"os/exec": true, "syscall": true, "plugin": true}

	// The network goes through envnet.Client: no other HTTP client, transport or socket.
	// These names are refused everywhere, tests included (a test uses envtest.FetchTransport).
	forbiddenNetwork = map[string]bool{
		"http.DefaultClient": true, "http.DefaultTransport": true, "http.Get": true,
		"http.Post": true, "http.PostForm": true, "http.Head": true,
		"http.ProxyFromEnvironment": true,
		"net.Dial":                  true, "net.DialTimeout": true, "net.DialTCP": true,
		"net.DialUDP": true, "net.DialIP": true, "net.DialUnix": true, "net.Dialer": true,
		"net.Listen": true, "net.ListenTCP": true, "net.ListenUDP": true,
		"net.LookupHost": true, "net.LookupIP": true, "net.Resolver": true,
		"tls.Dial": true, "tls.DialWithDialer": true,
	}
	// Types that may be named (a parameter of type *http.Client is fine) but not constructed.
	forbiddenNetworkLiterals = map[string]bool{
		"http.Client": true, "http.Transport": true, "net.Dialer": true, "tls.Dialer": true,
	}
)

// TestNoDirectMachineAccess checks that only internal/env may
// read the environment, the home directory or the file system, or start a process.
func TestNoDirectMachineAccess(t *testing.T) {
	root := envtest.RepoRoot(t)
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			switch rel {
			case ".git", ".claude", "design", "dist", "bin", "internal/env", "scripts", "tests":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(rel, ".go") {
			return nil
		}
		isTest := strings.HasSuffix(rel, "_test.go")
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Errorf("%s: %v", rel, err)
			return nil
		}
		for _, msg := range guardViolations(fset, file, rel, isTest) {
			t.Error(msg)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// guardViolations lists what one parsed file does that only internal/env may do.
func guardViolations(fset *token.FileSet, file *ast.File, rel string, isTest bool) []string {
	var out []string
	report := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	// Local name of each imported package we care about.
	names := map[string]string{}
	for _, imp := range file.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		if forbiddenImports[p] && !isTest {
			report("%s imports %q: only internal/env may do that", rel, p)
		}
		base := p[strings.LastIndexByte(p, '/')+1:]
		switch p {
		case "os", "os/user", "path/filepath", "net/http", "net", "crypto/tls":
		default:
			continue
		}
		local := base
		if imp.Name != nil {
			local = imp.Name.Name
		}
		names[local] = base
	}
	// byValueType names the forbidden type an expression spells by value (not behind a pointer);
	// a slice, array or map of it counts, because its elements are values too.
	var byValueType func(e ast.Expr) (string, bool)
	byValueType = func(e ast.Expr) (string, bool) {
		switch t := e.(type) {
		case *ast.SelectorExpr:
			if pkg, ok := t.X.(*ast.Ident); ok && names[pkg.Name] != "" {
				name := names[pkg.Name] + "." + t.Sel.Name
				return name, forbiddenNetworkLiterals[name]
			}
		case *ast.ParenExpr:
			return byValueType(t.X)
		case *ast.ArrayType:
			return byValueType(t.Elt)
		case *ast.MapType:
			return byValueType(t.Value)
		}
		return "", false
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.CompositeLit:
			if name, bad := byValueType(node.Type); bad {
				report("%s: %s{} is built outside internal/env; use envnet.Client",
					fset.Position(node.Pos()), name)
			}
			return true
		case *ast.CallExpr:
			// new(http.Client) builds a client as surely as a literal does.
			if fn, ok := node.Fun.(*ast.Ident); ok && fn.Name == "new" && len(node.Args) == 1 {
				if name, bad := byValueType(node.Args[0]); bad {
					report("%s: new(%s) is built outside internal/env; use envnet.Client",
						fset.Position(node.Pos()), name)
				}
			}
			return true
		case *ast.ValueSpec:
			// "var c http.Client" is a usable client over the default transport.
			if node.Type != nil {
				if name, bad := byValueType(node.Type); bad {
					report("%s: a value of type %s is declared outside internal/env; use envnet.Client",
						fset.Position(node.Pos()), name)
				}
			}
			return true
		case *ast.TypeSpec:
			// A new or aliased name for the type would hide every later use from this guard.
			if name, bad := byValueType(node.Type); bad {
				report("%s: type %s is defined or aliased outside internal/env as %s",
					fset.Position(node.Pos()), node.Name.Name, name)
			}
			return true
		case *ast.StructType:
			for _, f := range node.Fields.List {
				if name, bad := byValueType(f.Type); bad {
					report("%s: a struct field holds %s by value; keep a *%s from envnet.Client",
						fset.Position(f.Pos()), name, name)
				}
			}
			return true
		}
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		pkg, ok := sel.X.(*ast.Ident)
		if !ok {
			return true
		}
		base, ok := names[pkg.Name]
		if !ok {
			return true
		}
		name := base + "." + sel.Sel.Name
		if forbiddenNetwork[name] || strings.HasPrefix(name, "net.Dial") {
			report("%s: %s is used outside internal/env; go through envnet.Client",
				fset.Position(sel.Pos()), name)
		}
		if forbiddenEverywhere[name] || (!isTest && forbiddenOutsideTests[name]) {
			report("%s: %s is used outside internal/env; go through *env.Env",
				fset.Position(sel.Pos()), name)
		}
		return true
	})
	return out
}

// TestGuardRefusesNetwork proves the network half of the guard bites: each snippet must be
// reported, and naming the types or building a request must stay allowed.
func TestGuardRefusesNetwork(t *testing.T) {
	refused := map[string]string{
		"client literal":           `package x; import "net/http"; var c = &http.Client{}`,
		"transport literal":        `package x; import "net/http"; var t = http.Transport{}`,
		"default client":           `package x; import "net/http"; var c = http.DefaultClient`,
		"default transport":        `package x; import "net/http"; var c = http.DefaultTransport`,
		"get":                      `package x; import "net/http"; func f() { _, _ = http.Get("") }`,
		"post":                     `package x; import "net/http"; func f() { _, _ = http.Post("", "", nil) }`,
		"dial":                     `package x; import "net"; func f() { _, _ = net.Dial("tcp", "") }`,
		"dial timeout":             `package x; import "net"; func f() { _, _ = net.DialTimeout("tcp", "", 0) }`,
		"dialer":                   `package x; import "net"; var d = net.Dialer{}`,
		"renamed import":           `package x; import h "net/http"; var c = &h.Client{}`,
		"in a test file":           `package x; import "net/http"; var c = http.DefaultClient`,
		"new client":               `package x; import "net/http"; func f() *http.Client { return new(http.Client) }`,
		"new transport":            `package x; import "net/http"; var t = new(http.Transport)`,
		"client value":             `package x; import "net/http"; var c http.Client`,
		"transport value":          `package x; import "net/http"; func f() { var t http.Transport; _ = t }`,
		"client in a group":        `package x; import "net/http"; var ( a int; c http.Client )`,
		"client type":              `package x; import "net/http"; type myClient http.Client`,
		"client alias":             `package x; import "net/http"; type myClient = http.Client`,
		"transport type":           `package x; import "net/http"; type myTransport http.Transport`,
		"transport alias":          `package x; import "net/http"; type myTransport = http.Transport`,
		"client field":             `package x; import "net/http"; type s struct{ c http.Client }`,
		"client slice declaration": `package x; import "net/http"; var cs []http.Client`,
		"new dialer":               `package x; import "net"; var d = new(net.Dialer)`,
	}
	allowed := map[string]string{
		"a parameter":    `package x; import "net/http"; func f(c *http.Client) *http.Client { return c }`,
		"a request":      `package x; import "net/http"; func f() { _, _ = http.NewRequest("GET", "", nil) }`,
		"a status":       `package x; import "net/http"; var s = http.StatusNotFound`,
		"round tripper":  `package x; import "net/http"; type rt struct{}; func (rt) RoundTrip(*http.Request) (*http.Response, error) { return nil, nil }; var _ http.RoundTripper = rt{}`,
		"a net error":    `package x; import "net"; func f(err error) bool { _, ok := err.(net.Error); return ok }`,
		"a pointer var":  `package x; import "net/http"; var c *http.Client`,
		"a field":        `package x; import "net/http"; type s struct{ c *http.Client; rt http.RoundTripper }`,
		"a pointer type": `package x; import "net/http"; type p = *http.Client`,
		"new request":    `package x; import "net/http"; func f() *http.Request { return new(http.Request) }`,
	}
	check := func(name, src string, isTest bool) []string {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, name+".go", src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return guardViolations(fset, file, name+".go", isTest)
	}
	for name, src := range refused {
		if got := check(name, src, name == "in a test file"); len(got) == 0 {
			t.Errorf("%s: not refused: %s", name, src)
		}
	}
	for name, src := range allowed {
		if got := check(name, src, false); len(got) != 0 {
			t.Errorf("%s: wrongly refused: %v", name, got)
		}
	}
}

// TestNoHiddenCharactersInSources keeps invisible characters (zero-width, direction overrides,
// control codes) out of Go sources and golden files: they must be written as escapes. A tool
// that decodes an escape on the way to the file would otherwise plant a character no reviewer
// can see, in a program whose job is to find exactly those.
func TestNoHiddenCharactersInSources(t *testing.T) {
	root := envtest.RepoRoot(t)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			switch rel {
			case ".git", ".claude", "design", "dist", "bin", "tests":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(rel, ".go") && !strings.HasSuffix(rel, ".golden") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		line := 1
		for _, r := range string(data) {
			switch {
			case r == '\n':
				line++
			case r == '\t' || r == '\r':
			case sanitize.Hidden(r):
				t.Errorf("%s:%d: hidden character %U; write it as an escape", rel, line, r)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
