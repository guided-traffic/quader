package repository

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// notEntryRefusals are the refusals of this package without a member that never stand at an entry of a batch, with why.
var notEntryRefusals = map[string]string{
	"CodeBatchTooLarge":        "the size of the whole batch, answered before any entry",
	"CodeShadowingUnconfirmed": "answered whole by batchFailure.add: its confirmation is the caller's way on",
	"CodeShadowingWithheld":    "answered whole as the missing confirmation is (batchFailure.end), with the names the caller is told",
}

// TestR_API_009_AnEntryRefusedAsAWholeIsListed: batchFailure.fields hands on the code of an entry refused without a member, so every
// such refusal this package makes (an errs.E of a client error, 401 and 429 aside, without errs.WithFields, and errs.NotFoundBecause)
// names a code of entryCodes, the list the census of the screens' words reads; and an entry refused so stands at its pointer with that
// code. A refusal another package makes inside an entry (a format's hook, the caller's reading of the entry) is not seen here
// (H-4671). About 30 ms over the package's source.
func TestR_API_009_AnEntryRefusedAsAWholeIsListed(t *testing.T) {
	listed := entryCodes()
	codes := errsCodes(t)
	found := 0
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			name := errsName(call.Fun)
			if name == "NotFoundBecause" {
				found++
				if !slices.Contains(listed, errs.CodeNotFound) {
					t.Errorf("R-API-009 %s: not_found is not in entryCodes", fset.Position(call.Pos()))
				}
				return true
			}
			if name != "E" || len(call.Args) < 2 || !clientKind(errsName(call.Args[0])) || withFields(call.Args[2:]) {
				return true
			}
			code := errsName(call.Args[1])
			if code == "" || notEntryRefusals[code] != "" {
				return true
			}
			found++
			if v, ok := codes[code]; !ok || !slices.Contains(listed, v) {
				t.Errorf("R-API-009 %s: an entry may be refused as a whole with errs.%s, which entryCodes does not list", fset.Position(call.Pos()), code)
			}
			return true
		})
	}
	if found < 20 {
		t.Errorf("R-API-009 the scan found %d refusals without a member, want the code's (23 on 2026-12-22): is it reading the package?", found)
	}

	b := batchFailure{member: "repositories", total: 1, verb: "created"}
	if err := b.add(0, errs.E(errs.Conflict, errs.CodeManagedByProduct, "declared by Quader")); err != nil {
		t.Fatal(err)
	}
	e, _ := errs.As(b.err())
	if e == nil || len(e.Fields) != 1 || e.Fields[0].Pointer != "/repositories/0" || e.Fields[0].Problem != errs.CodeManagedByProduct {
		t.Fatalf("R-API-009 an entry refused as a whole: %+v", e)
	}
}

// errsName is X of an expression errs.X, "" for anything else.
func errsName(e ast.Expr) string {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	if id, ok := sel.X.(*ast.Ident); !ok || id.Name != "errs" {
		return ""
	}
	return sel.Sel.Name
}

// clientKind reports whether the kind errs.<name> answers a client error that refuses an entry: 4xx, but 401 and 429.
func clientKind(name string) bool {
	switch name {
	case "Invalid", "Forbidden", "NotFound", "MethodNotAllowed", "Conflict", "PreconditionFailed", "TooLarge", "Unsupported",
		"Unprocessable", "PreconditionRequired", "RangeNotSatisfiable":
		return true
	}
	return false
}

// withFields reports whether one of the options is errs.WithFields(…).
func withFields(opts []ast.Expr) bool {
	for _, o := range opts {
		if call, ok := o.(*ast.CallExpr); ok && errsName(call.Fun) == "WithFields" {
			return true
		}
	}
	return false
}

// errsCodes are the constants of codes.go, by name.
func errsCodes(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	f, err := parser.ParseFile(token.NewFileSet(), "../errs/codes.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.CONST {
			continue
		}
		for _, s := range g.Specs {
			vs := s.(*ast.ValueSpec)
			for i, n := range vs.Names {
				if i < len(vs.Values) {
					if lit, ok := vs.Values[i].(*ast.BasicLit); ok && lit.Kind == token.STRING {
						out[n.Name] = strings.Trim(lit.Value, `"`)
					}
				}
			}
		}
	}
	return out
}
