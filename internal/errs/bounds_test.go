package errs

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestR_CUR_034_EveryBoundNamesAKeyOfTheList: every errs.WithBound of the code outside tests names a key of the closed list (Q-CUR-330):
// a declared key (errs.BoundX), or a value of type BoundKey a caller passes on (a parameter, a field), which the type keeps to a declared
// one, since a key is made in bounds.go alone; no site writes a key of its own (a BoundKey literal outside bounds.go, the zero key
// included). Every key declared there is listed by BoundKeys once, with its own key and words. About 0.3 s over the source files that
// name WithBound or BoundKey.
func TestR_CUR_034_EveryBoundNamesAKeyOfTheList(t *testing.T) {
	declared := declaredKeys(t)
	listed := map[string]bool{}
	words := map[string]bool{}
	for _, k := range BoundKeys() {
		if k.key == "" || k.words == "" || listed[k.key] || words[k.words] {
			t.Errorf("R-CUR-034 BoundKeys lists %+v: a key and words each once and never empty", k)
		}
		listed[k.key], words[k.words] = true, true
		if got, ok := BoundKeyOf(k.key); !ok || got != k {
			t.Errorf("R-CUR-034 BoundKeyOf(%q) = %+v, %t", k.key, got, ok)
		}
	}
	if len(declared) != len(BoundKeys()) {
		t.Errorf("R-CUR-034 bounds.go declares %d keys and BoundKeys lists %d: a declared key must be listed", len(declared), len(BoundKeys()))
	}
	if _, ok := BoundKeyOf("a_key_of_nobody"); ok {
		t.Error("R-CUR-034 BoundKeyOf found a key that is not in the list")
	}

	sites := 0
	for _, root := range []string{"..", "../../cmd"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "testdata" || d.Name() == "node_modules" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || filepath.Base(path) == "bounds.go" {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil || (!bytes.Contains(src, []byte("WithBound(")) && !bytes.Contains(src, []byte("BoundKey{"))) {
				return err
			}
			n, bad := boundSites(t, path, src, declared)
			sites += n
			for _, b := range bad {
				t.Errorf("R-CUR-034 %s: %s", path, b)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if sites < 30 {
		t.Errorf("R-CUR-034 the census found %d sites of WithBound, want the code's (33 on 2026-12-21): is the walk reading the code?", sites)
	}
}

// declaredKeys are the names of the keys bounds.go declares: each package-level variable whose value is a BoundKey literal.
func declaredKeys(t *testing.T) map[string]bool {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), "bounds.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.VAR {
			continue
		}
		for _, s := range g.Specs {
			v := s.(*ast.ValueSpec)
			for i, name := range v.Names {
				if c, ok := v.Values[i].(*ast.CompositeLit); ok && isIdent(c.Type, "BoundKey") {
					out[name.Name] = true
				}
			}
		}
	}
	return out
}

// boundSites counts the calls of WithBound in one file and names what is wrong with each: a first argument that is no declared key
// and no value of the type passed on, and any BoundKey literal.
func boundSites(t *testing.T, path string, src []byte, declared map[string]bool) (int, []string) {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, 0)
	if err != nil {
		t.Fatal(err)
	}
	n, bad := 0, []string(nil)
	ast.Inspect(f, func(node ast.Node) bool {
		switch x := node.(type) {
		case *ast.CompositeLit:
			if isIdent(x.Type, "BoundKey") || isSelector(x.Type, "BoundKey") {
				bad = append(bad, fset.Position(x.Pos()).String()+" writes a BoundKey of its own")
			}
		case *ast.CallExpr:
			if !isIdent(x.Fun, "WithBound") && !isSelector(x.Fun, "WithBound") || len(x.Args) == 0 {
				return true
			}
			n++
			switch a := x.Args[0].(type) {
			case *ast.SelectorExpr:
				if pkg, ok := a.X.(*ast.Ident); ok && pkg.Name == "errs" && !declared[a.Sel.Name] {
					bad = append(bad, fset.Position(a.Pos()).String()+" names errs."+a.Sel.Name+", which bounds.go does not declare")
				}
			case *ast.Ident:
				// a value of type BoundKey passed on (a parameter, a variable): the compiler keeps it to a declared key
			default:
				bad = append(bad, fset.Position(a.Pos()).String()+" names no key of the list")
			}
		}
		return true
	})
	return n, bad
}

func isIdent(e ast.Expr, name string) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == name
}

func isSelector(e ast.Expr, name string) bool {
	s, ok := e.(*ast.SelectorExpr)
	return ok && s.Sel.Name == name
}
