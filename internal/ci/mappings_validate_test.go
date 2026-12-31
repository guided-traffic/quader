package ci

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/ci/claims"
	"github.com/guided-traffic/quader/internal/ci/reason"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// TestR_CI_013_TheNamesOfAMappingAreCountedBeforeOneIsRead: a save of more policies or groups than a mapping names is refused at the list,
// before the database is asked for a name: the test has none. Unit, literals.
func TestR_CI_013_TheNamesOfAMappingAreCountedBeforeOneIsRead(t *testing.T) {
	names := slices.Repeat([]string{"npm-read"}, 257)
	for pointer, grants := range map[string]claims.Spec{"/grants/policies": {Policies: names}, "/grants/groups": {Groups: names}} {
		_, err := (&MappingService{}).checkRules(t.Context(), q.New(noDatabase{}), Issuer{}, systemTier(), "", "", MappingInput{Grants: grants})
		if e, ok := errs.As(err); !ok || e.Status() != 422 || len(e.Fields) != 1 || e.Fields[0].Pointer != pointer {
			t.Errorf("%s: %v, want 422 there alone", pointer, err)
		}
	}
}

// noDatabase answers every question with an error.
type noDatabase struct{ q.DBTX }

func (noDatabase) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("the database was asked")
}

// TestR_API_009_EveryRefusalOfTheClaimEngineHasAnEntry: FieldOfClaims hands on no code it is given. Every reason the claim engine
// refuses with (each refuse(reason.X, …) and Error{Reason: reason.X} of internal/ci/claims) is one of its two reading rules, a rule the
// specification names (namedMappingCodes, the census of the screens' words reads that list), a grant beyond a delegation or the
// author's own rights (refused with errs' constant), or a reason of the exchange, which no save meets and which reads as a member whose
// writing the detail names. About 20 ms over the engine's source.
func TestR_API_009_EveryRefusalOfTheClaimEngineHasAnEntry(t *testing.T) {
	refused := engineRefusals(t)
	if len(refused) < 20 {
		t.Fatalf("R-API-009 the engine refuses with %d reasons, want the code's (26 on 2026-12-22): is the scan reading it?", len(refused))
	}
	for r, at := range refused {
		f := FieldOfClaims(&claims.Error{Reason: r, Pointer: "/match", Detail: "d"})
		switch {
		case r == reason.InvalidPattern || r == reason.InvalidValue:
			if f.Code != errs.FieldInvalid || f.Reason == errs.ReasonRefused {
				t.Errorf("R-API-009 %s: the reading rule %s is %+v, want the rule's entry", at, r, f)
			}
		case r == reason.OutsideDelegation || r == reason.OutsideOwnRights:
			if f.Problem != string(r) || f.Answers() != "" {
				t.Errorf("R-API-009 %s: %s is %+v, want the member refused with it", at, r, f)
			}
		case slices.Contains(namedMappingCodes(), string(r)):
			if f.Problem != string(r) || f.Answers() != string(r) {
				t.Errorf("R-API-009 %s: the named rule %s is %+v, want it refused and answered", at, r, f)
			}
		default:
			if status, _ := r.OAuth(); status == 500 {
				t.Errorf("R-API-009 %s: the engine refuses with %s, which is neither a rule of a save nor a reason of the exchange: "+
					"name it in FieldOfClaims or namedMappingCodes", at, r)
			}
			if f.Reason != errs.ReasonSyntax || f.Problem != "" {
				t.Errorf("R-API-009 %s: the exchange's reason %s is %+v, want no code handed on", at, r, f)
			}
		}
	}
}

// engineRefusals are the reasons internal/ci/claims refuses with, by where one stands.
func engineRefusals(t *testing.T) map[reason.Reason]string {
	t.Helper()
	files, err := filepath.Glob("claims/*.go")
	if err != nil {
		t.Fatal(err)
	}
	consts := reasonConsts(t)
	out := map[reason.Reason]string{}
	fset := token.NewFileSet()
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		take := func(e ast.Expr) {
			sel, ok := e.(*ast.SelectorExpr)
			if !ok {
				return
			}
			if id, ok := sel.X.(*ast.Ident); !ok || id.Name != "reason" {
				return
			}
			v, ok := consts[sel.Sel.Name]
			if !ok {
				t.Errorf("%s: reason.%s is no constant of the reason package", fset.Position(sel.Pos()), sel.Sel.Name)
				return
			}
			out[reason.Reason(v)] = fset.Position(sel.Pos()).String()
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.CallExpr:
				if id, ok := x.Fun.(*ast.Ident); ok && id.Name == "refuse" && len(x.Args) > 0 {
					take(x.Args[0])
				}
			case *ast.CompositeLit:
				if id, ok := x.Type.(*ast.Ident); ok && id.Name == "Error" {
					for _, el := range x.Elts {
						if kv, ok := el.(*ast.KeyValueExpr); ok && isIdentNamed(kv.Key, "Reason") {
							take(kv.Value)
						}
					}
				}
			}
			return true
		})
	}
	return out
}

func isIdentNamed(e ast.Expr, name string) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == name
}

// reasonConsts are the string constants of the reason package, by name.
func reasonConsts(t *testing.T) map[string]string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), "reason/reason.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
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
