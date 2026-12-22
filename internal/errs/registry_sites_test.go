package errs

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestR_API_009_EveryCodeASiteSendsIsRegistered: a code that a site hands errs.E, or names with Answering for the top of a refusal, as
// a constant or a literal is in the registry, so that /api/v1/problems/<code> describes it and the manual's list of error codes names
// it; and every registered code is named by some site outside the registry, so that the list names no code the server never sends
// (Q-ARCH-1514). A code a site computes (a variable, a parameter, a member of a struct) is not followed (H-4699): its constants are
// found where they are declared and referenced, which is what the second half reads. About 2 s over the source files of internal and
// cmd.
func TestR_API_009_EveryCodeASiteSendsIsRegistered(t *testing.T) {
	src := readSource(t)
	registered := map[string]bool{}
	for _, c := range Codes() {
		registered[c.Code] = true
	}
	sent := 0
	for _, s := range src.sent {
		sent++
		if !registered[s.code] {
			t.Errorf("R-API-009 %s sends the code %q, which the registry of codes.go does not hold: add it there with its kind, title and meaning", s.at, s.code)
		}
	}
	if sent < 2500 {
		t.Errorf("R-API-009 the walk found %d sites that send a constant code, want the code's (3,311 on 2026-12-22): is it reading the code?", sent)
	}
	for _, c := range Codes() {
		if !src.named[c.Code] {
			t.Errorf("R-API-009 the registry holds %q, which no site outside codes.go names: the server never sends it, so it leaves the registry", c.Code)
		}
	}
}

type sentCode struct{ at, code string }

// source is what the walk of internal and cmd read: the codes sent as constants, and every value a site names (a literal, or a
// constant it references), outside the registry's file.
type source struct {
	sent  []sentCode
	named map[string]bool
}

const module = "github.com/guided-traffic/quader/"

// readSource walks the non-test Go files of internal and cmd (internal/tools sends nothing) and resolves the constants each names,
// through its own package and the packages it imports.
func readSource(t *testing.T) source {
	t.Helper()
	type file struct {
		path    string
		dir     string
		fset    *token.FileSet
		f       *ast.File
		imports map[string]string // name in the file -> directory
	}
	var files []file
	consts := map[string]map[string]ast.Expr{} // directory -> name -> value expression
	constFile := map[string]map[string]*file{}
	for _, root := range []string{"../../internal", "../../cmd"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "testdata" || d.Name() == "node_modules" || path == "../../internal/tools" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			fl := file{path: path, dir: filepath.Dir(path), fset: fset, f: f, imports: map[string]string{}}
			for _, imp := range f.Imports {
				p, _ := strconv.Unquote(imp.Path.Value)
				if !strings.HasPrefix(p, module) {
					continue
				}
				name := p[strings.LastIndex(p, "/")+1:]
				if imp.Name != nil {
					name = imp.Name.Name
				}
				fl.imports[name] = filepath.Join("../..", strings.TrimPrefix(p, module))
			}
			files = append(files, fl)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for i := range files {
		fl := &files[i]
		if consts[fl.dir] == nil {
			consts[fl.dir], constFile[fl.dir] = map[string]ast.Expr{}, map[string]*file{}
		}
		for _, d := range fl.f.Decls {
			if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.CONST {
				for _, s := range g.Specs {
					vs := s.(*ast.ValueSpec)
					for j, n := range vs.Names {
						if j < len(vs.Values) {
							consts[fl.dir][n.Name], constFile[fl.dir][n.Name] = vs.Values[j], fl
						}
					}
				}
			}
		}
	}
	// value resolves a constant's expression to its string, through the file that declares or names it.
	var value func(fl *file, e ast.Expr, depth int) (string, bool)
	lookup := func(dir, name string, depth int) (string, bool) {
		if e, ok := consts[dir][name]; ok && depth < 8 {
			return value(constFile[dir][name], e, depth+1)
		}
		return "", false
	}
	value = func(fl *file, e ast.Expr, depth int) (string, bool) {
		switch x := e.(type) {
		case *ast.BasicLit:
			if x.Kind == token.STRING {
				s, err := strconv.Unquote(x.Value)
				return s, err == nil
			}
		case *ast.Ident:
			return lookup(fl.dir, x.Name, depth)
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok {
				if dir, ok := fl.imports[id.Name]; ok {
					return lookup(dir, x.Sel.Name, depth)
				}
			}
		case *ast.CallExpr: // a conversion: Reason("x"), string(reason.X)
			if len(x.Args) == 1 {
				return value(fl, x.Args[0], depth)
			}
		case *ast.ParenExpr:
			return value(fl, x.X, depth)
		}
		return "", false
	}
	out := source{named: map[string]bool{}}
	const errsDir = "../../internal/errs"
	for i := range files {
		fl := &files[i]
		registryFile := fl.path == filepath.Join(errsDir, "codes.go")
		inConst := map[ast.Node]bool{}
		for _, d := range fl.f.Decls {
			if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.CONST {
				ast.Inspect(g, func(n ast.Node) bool { inConst[n] = true; return true })
			}
		}
		ast.Inspect(fl.f, func(n ast.Node) bool {
			if inConst[n] {
				return true
			}
			switch x := n.(type) {
			case *ast.CallExpr:
				var arg ast.Expr
				switch fn := x.Fun.(type) {
				case *ast.SelectorExpr:
					if id, ok := fn.X.(*ast.Ident); ok && fl.imports[id.Name] == errsDir && fn.Sel.Name == "E" && len(x.Args) >= 2 {
						arg = x.Args[1]
					} else if fn.Sel.Name == "Answering" && len(x.Args) == 1 {
						arg = x.Args[0]
					}
				case *ast.Ident:
					if fl.dir == errsDir && fn.Name == "E" && len(x.Args) >= 2 {
						arg = x.Args[1]
					}
				}
				if arg != nil {
					if v, ok := value(fl, arg, 0); ok {
						out.sent = append(out.sent, sentCode{fl.path + ":" + strconv.Itoa(fl.fset.Position(x.Pos()).Line), v})
					}
				}
			case *ast.BasicLit, *ast.Ident, *ast.SelectorExpr:
				if registryFile {
					return true
				}
				if v, ok := value(fl, x.(ast.Expr), 0); ok {
					out.named[v] = true
				}
			}
			return true
		})
	}
	slices.SortFunc(out.sent, func(a, b sentCode) int { return strings.Compare(a.at, b.at) })
	return out
}
