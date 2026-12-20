package cli

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestShippedBuildStaysOffline: the interface says it goes online only when the build does.
// lookupsReady may be true only when the program runs the
// lookups of what is installed: a file of internal/cli other than the link check's calls
// check.LookupInstalled. The scan, the verdict and the interface never reach the
// network themselves (TestInterfaceHasNoNetworkOfItsOwn).
func TestShippedBuildStaysOffline(t *testing.T) {
	wired := false
	for _, f := range sourceFiles(t, ".") {
		if strings.HasPrefix(filepath.Base(f.name), "cmd_check") {
			continue
		}
		ast.Inspect(f.file, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "LookupInstalled" {
				if x, ok := sel.X.(*ast.Ident); ok && x.Name == "check" {
					wired = true
				}
			}
			return true
		})
	}
	if lookupsReady != wired {
		t.Errorf("lookupsReady is %v, but the lookups of what is installed are wired into the program: %v", lookupsReady, wired)
	}
}

// TestInterfaceHasNoNetworkOfItsOwn: the interface goes online only when the user presses Enter
// on a link, through the one seam internal/cli gives it (cmd_check_tui.go). So the
// interface, the scan and the verdict import neither the network package nor its HTTP client, and
// no file of the interface calls check.Run itself (read from the call expressions, whatever name
// the package is imported under). The interface may import internal/check for its types.
func TestInterfaceHasNoNetworkOfItsOwn(t *testing.T) {
	for _, dir := range []string{"../tui", "../inventory", "../verdict"} {
		for _, f := range sourceFiles(t, dir) {
			for _, imp := range f.file.Imports {
				p, _ := strconv.Unquote(imp.Path.Value)
				if strings.HasSuffix(p, "/internal/fetch") || strings.HasSuffix(p, "/internal/env/envnet") {
					t.Errorf("%s imports %s", f.name, p)
				}
			}
		}
	}
	for _, f := range sourceFiles(t, "../tui") {
		names := map[string]bool{}
		for _, imp := range f.file.Imports {
			if p, _ := strconv.Unquote(imp.Path.Value); strings.HasSuffix(p, "/internal/check") {
				name := "check"
				if imp.Name != nil {
					name = imp.Name.Name
				}
				names[name] = true
			}
		}
		ast.Inspect(f.file, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Run" {
				return true
			}
			if x, ok := sel.X.(*ast.Ident); ok && names[x.Name] {
				t.Errorf("%s: %s.Run: the interface runs a check itself", f.name, x.Name)
			}
			return true
		})
	}
}

type sourceFile struct {
	name string
	file *ast.File
}

// sourceFiles parses the files of a package that go into the program (no tests).
func sourceFiles(t *testing.T, dir string) []sourceFile {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no Go files in %s: %v", dir, err)
	}
	var out []sourceFile
	for _, p := range paths {
		if strings.HasSuffix(p, "_test.go") {
			continue
		}
		src, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		file, err := parser.ParseFile(token.NewFileSet(), p, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, sourceFile{name: p, file: file})
	}
	return out
}
