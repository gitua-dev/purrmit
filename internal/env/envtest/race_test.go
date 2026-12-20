package envtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Every test that skips under -race is in HeavySweeps, so the pass without -race runs it. A
// test that skips and is not listed runs nowhere in a full run.
func TestEverySweepSkippedUnderRaceRunsWithout(t *testing.T) {
	listed := regexp.MustCompile(HeavySweeps)
	repo := RepoRoot(t)
	found := 0
	err := filepath.WalkDir(filepath.Join(repo, "internal"), func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(data), "SkipUnderRace(t)") {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, data, 0)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || !callsSkipUnderRace(fn.Body) {
				continue
			}
			found++
			if !listed.MatchString(fn.Name.Name) {
				rel, _ := filepath.Rel(repo, path)
				t.Errorf("%s: %s skips under -race and is not in HeavySweeps, so no full run runs it", rel, fn.Name.Name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if found == 0 {
		t.Fatal("found no test that calls SkipUnderRace; the scan is broken")
	}
}

func callsSkipUnderRace(body *ast.BlockStmt) bool {
	called := false
	ast.Inspect(body, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "SkipUnderRace" {
			called = true
		}
		if id, ok := n.(*ast.Ident); ok && id.Name == "SkipUnderRace" {
			called = true
		}
		return !called
	})
	return called
}
