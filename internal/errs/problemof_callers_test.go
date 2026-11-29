package errs_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// problemOfCallers are the files outside package errs that may render a problem with errs.ProblemOf, which knows no request and so
// skips the forward texts of a Bastion's forward that errs.ProblemFor applies (R-BAS-114). Neither answers a forwarded route: the
// idempotency store keeps a refusal of the management API for its replay, and the advisory sync records why a run failed.
var problemOfCallers = []string{
	"internal/api/v1/idempotency.go",
	"internal/vuln/sync/failure.go",
}

// TestR_BAS_114_AnErrorAnswerRendersThroughProblemFor: no file of the module outside package errs and the list above calls
// errs.ProblemOf, so a new writer of an error answer renders through errs.ProblemFor and its forward texts. It reads the Go files that
// name ProblemOf and parses those, tests left out (about a second).
func TestR_BAS_114_AnErrorAnswerRendersThroughProblemFor(t *testing.T) {
	root := filepath.Join("..", "..")
	var found []string
	for _, dir := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			rel, _ := filepath.Rel(root, path)
			rel = filepath.ToSlash(rel)
			if strings.HasPrefix(rel, "internal/errs/") {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil || !strings.Contains(string(src), "ProblemOf") {
				return err
			}
			if callsProblemOf(t, path, src) {
				found = append(found, rel)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range found {
		if !slices.Contains(problemOfCallers, f) {
			t.Errorf("%s calls errs.ProblemOf: render an error answer with errs.ProblemFor, or add the file with its reason", f)
		}
	}
	for _, f := range problemOfCallers {
		if !slices.Contains(found, f) {
			t.Errorf("%s no longer calls errs.ProblemOf: take it off the list", f)
		}
	}
}

// callsProblemOf reports whether a file calls ProblemOf of the import of internal/errs, under whatever name it is imported.
func callsProblemOf(t *testing.T, path string, src []byte) bool {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), path, src, 0)
	if err != nil {
		t.Fatal(err)
	}
	name := ""
	for _, imp := range f.Imports {
		if p, _ := strconv.Unquote(imp.Path.Value); p == "github.com/guided-traffic/quader/internal/errs" {
			name = "errs"
			if imp.Name != nil {
				name = imp.Name.Name
			}
		}
	}
	if name == "" {
		return false
	}
	calls := false
	ast.Inspect(f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "ProblemOf" {
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == name {
				calls = true
			}
		}
		return !calls
	})
	return calls
}
