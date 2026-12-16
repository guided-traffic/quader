package archtest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/tools/go/packages"
)

// subtestRule is the decision the check enforces: a helper bound to a parent test is not called inside a subtest, which takes its own
// view first (Q-ARCH-1327). testing's FailNow ends the goroutine it runs on and marks the test it is called on, so a parent-bound
// helper's Fatal in a subtest ends the subtest's goroutine, fails the parent and stands under the parent's name.
const subtestRule = "Q-ARCH-1327"

// SubtestTrees are the trees whose test files the check reads, with the build tag of the integration areas: the areas and their
// harness, and the measurements beside them.
var SubtestTrees = []string{"test", "perf"}

// LoadTests loads the packages of patterns in dir with their test files and the build tags, with syntax and types. Only the files
// below keep (directories) keep the bodies of their functions: every other file, the module's own included, is type-checked from its
// declarations, which is all a check of the test trees needs of it and a fraction of the work.
func LoadTests(dir, tags string, keep []string, patterns ...string) ([]*packages.Package, error) {
	cfg := &packages.Config{
		Dir:        dir,
		Tests:      true,
		BuildFlags: []string{"-tags=" + tags},
		Mode:       packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo | packages.NeedImports | packages.NeedModule | packages.NeedDeps,
		Fset:       token.NewFileSet(),
		ParseFile: func(fset *token.FileSet, filename string, src []byte) (*ast.File, error) {
			if underAnyDir(filename, keep) {
				return parser.ParseFile(fset, filename, src, parser.AllErrors|parser.ParseComments)
			}
			f, err := parser.ParseFile(fset, filename, src, parser.SkipObjectResolution)
			if f != nil {
				for _, d := range f.Decls {
					if fd, ok := d.(*ast.FuncDecl); ok {
						fd.Body = nil
					}
				}
			}
			return f, err
		},
	}
	pkgs, err := packages.Load(cfg, patterns...)
	if err != nil {
		return nil, err
	}
	var bad []string
	for _, p := range pkgs {
		if strings.HasSuffix(p.ID, ".test") {
			continue // the generated main of a test binary, which no check reads
		}
		for _, e := range p.Errors {
			bad = append(bad, e.Error())
		}
	}
	if len(bad) > 0 {
		return nil, fmt.Errorf("loading packages: %s", strings.Join(bad, "; "))
	}
	return pkgs, nil
}

// CheckSubtestHelpers implements Q-ARCH-1327 over packages loaded with their test files (LoadTests): inside the function of a
// t.Run(name, func(t *testing.T) {...}), a method of a parent-bound helper on a value from outside that function is named, and so
// is such a value handed to a function that calls a parent-bound method on it (doThing(e, ...)). A method is parent-bound when it
// reaches a test its receiver keeps: it reads a field of type testing.TB, *testing.T or *testing.B through its receiver, or calls
// such a method through it, the harness's testenv.Stack and every area's env that keeps a t included. A parameter is parent-bound
// when its function calls a parent-bound method on it or hands it to a parent-bound parameter, unless the function rebinds it to
// a view first. The subtest takes its own view first (st := st.For(t), e := e.at(t)) and calls on that. Not seen: a value made
// inside the subtest from the parent's, a value reached through a function value or a closure, and what a view starts that a
// later subtest reads only through the database (a replica's row): that a view's cleanup ends with its subtest is no call.
func CheckSubtestHelpers(pkgs []*packages.Package) []Violation {
	bound := parentBoundMethods(pkgs)
	params := parentBoundParams(pkgs, bound)
	var out []Violation
	seen := map[string]bool{}
	for _, p := range pkgs {
		if p.TypesInfo == nil {
			continue
		}
		for _, f := range p.Syntax {
			pos := p.Fset.Position(f.Pos())
			if filepath.Ext(pos.Filename) != ".go" {
				continue
			}
			ast.Inspect(f, func(n ast.Node) bool {
				lit := subtestFunc(p.TypesInfo, n)
				if lit == nil {
					return true
				}
				for _, v := range append(parentCalls(p, lit, bound), parentArgs(p, lit, params)...) {
					k := v.From + " " + v.To
					if !seen[k] {
						seen[k] = true
						v.From = relFile(p, v.From)
						out = append(out, v)
					}
				}
				return true
			})
		}
	}
	sortViolations(out)
	return out
}

// relFile turns the position "file:line" into the path relative to the module root of the package's module.
func relFile(p *packages.Package, at string) string {
	if p.Module == nil || p.Module.Dir == "" {
		return at
	}
	if r, err := filepath.Rel(p.Module.Dir, at); err == nil {
		return filepath.ToSlash(r)
	}
	return at
}

// subtestFunc is the function literal of a call t.Run(name, func(t *testing.T) {...}) (or b.Run on a *testing.B), nil for any other
// node.
func subtestFunc(info *types.Info, n ast.Node) *ast.FuncLit {
	call, ok := n.(*ast.CallExpr)
	if !ok || len(call.Args) != 2 {
		return nil
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Run" {
		return nil
	}
	if tv, ok := info.Types[sel.X]; !ok || !isTestingTB(tv.Type) {
		return nil
	}
	lit, _ := call.Args[1].(*ast.FuncLit)
	return lit
}

// parentCalls are the selections of a parent-bound method inside lit whose receiver is rooted at a variable declared outside lit.
func parentCalls(p *packages.Package, lit *ast.FuncLit, bound map[string]bool) []Violation {
	var out []Violation
	ast.Inspect(lit.Body, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		s := p.TypesInfo.Selections[sel]
		if s == nil || s.Kind() != types.MethodVal {
			return true
		}
		fn, ok := s.Obj().(*types.Func)
		if !ok || !bound[fn.FullName()] {
			return true
		}
		id := rootIdent(sel.X)
		if id == nil {
			return true
		}
		obj, ok := p.TypesInfo.Uses[id].(*types.Var)
		if !ok || (obj.Pos() >= lit.Pos() && obj.Pos() < lit.End()) {
			return true
		}
		at := p.Fset.Position(sel.Pos())
		out = append(out, Violation{
			Rule: subtestRule, From: at.Filename + ":" + strconv.Itoa(at.Line), To: id.Name + "." + fn.Name(),
			Detail: "a helper bound to the parent test inside a subtest reports against the parent and stops the wrong goroutine; take " +
				"the subtest's view first (st := st.For(t), e := e.at(t)) and call on it",
		})
		return true
	})
	return out
}

// parentArgs are the arguments of the calls inside lit that are rooted at a variable declared outside lit and stand in a
// parent-bound parameter of the function called (parentBoundParams).
func parentArgs(p *packages.Package, lit *ast.FuncLit, params map[string]bool) []Violation {
	var out []Violation
	ast.Inspect(lit.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		fn := calledFunc(p, call)
		if fn == nil {
			return true
		}
		for i, a := range call.Args {
			if !params[paramKey(fn, i)] {
				continue
			}
			id := rootIdent(a)
			if id == nil {
				continue
			}
			obj, ok := p.TypesInfo.Uses[id].(*types.Var)
			if !ok || (obj.Pos() >= lit.Pos() && obj.Pos() < lit.End()) {
				continue
			}
			at := p.Fset.Position(a.Pos())
			out = append(out, Violation{
				Rule: subtestRule, From: at.Filename + ":" + strconv.Itoa(at.Line), To: fn.Name() + "(" + id.Name + ")",
				Detail: "a helper bound to the parent test handed to a function inside a subtest reports against the parent and stops " +
					"the wrong goroutine; hand it the subtest's view (st.For(t), e.at(t))",
			})
		}
		return true
	})
	return out
}

// paramKey names the parameter of fn that the argument at index i fills: the last one for every argument of a variadic tail.
func paramKey(fn *types.Func, i int) string {
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Params().Len() == 0 {
		return ""
	}
	if n := sig.Params().Len(); i >= n {
		if !sig.Variadic() {
			return ""
		}
		i = n - 1
	}
	return fn.FullName() + "#" + strconv.Itoa(i)
}

// parentBoundParams are the parameters, by paramKey, of the functions and methods that call a parent-bound method on a value
// rooted at the parameter, or hand such a value to a parent-bound parameter, to the fixpoint. A parameter the function assigns
// a view to (e = e.at(t)) is its own from there and does not count.
func parentBoundParams(pkgs []*packages.Package, bound map[string]bool) map[string]bool {
	params := map[string]bool{}
	type handOn struct{ from, to string }
	var edges []handOn
	packages.Visit(pkgs, nil, func(p *packages.Package) {
		if p.TypesInfo == nil {
			return
		}
		for _, f := range p.Syntax {
			for _, d := range f.Decls {
				fd, ok := d.(*ast.FuncDecl)
				if !ok || fd.Body == nil {
					continue
				}
				fn, ok := p.TypesInfo.Defs[fd.Name].(*types.Func)
				if !ok {
					continue
				}
				keyOf := paramObjects(p.TypesInfo, fd, fn)
				if len(keyOf) == 0 {
					continue
				}
				for _, o := range rebound(p.TypesInfo, fd.Body) {
					delete(keyOf, o)
				}
				param := func(e ast.Expr) string {
					if id := rootIdent(e); id != nil {
						return keyOf[p.TypesInfo.Uses[id]]
					}
					return ""
				}
				ast.Inspect(fd.Body, func(n ast.Node) bool {
					switch x := n.(type) {
					case *ast.SelectorExpr:
						if s := p.TypesInfo.Selections[x]; s != nil && s.Kind() == types.MethodVal {
							if m, ok := s.Obj().(*types.Func); ok && bound[m.FullName()] {
								if k := param(x.X); k != "" {
									params[k] = true
								}
							}
						}
					case *ast.CallExpr:
						if callee := calledFunc(p, x); callee != nil {
							for i, a := range x.Args {
								if k := param(a); k != "" {
									edges = append(edges, handOn{k, paramKey(callee, i)})
								}
							}
						}
					}
					return true
				})
			}
		}
	})
	for changed := true; changed; {
		changed = false
		for _, e := range edges {
			if !params[e.from] && params[e.to] {
				params[e.from], changed = true, true
			}
		}
	}
	return params
}

// paramObjects maps the named parameters of a declared function to their paramKey.
func paramObjects(info *types.Info, fd *ast.FuncDecl, fn *types.Func) map[types.Object]string {
	out := map[types.Object]string{}
	i := 0
	for _, field := range fd.Type.Params.List {
		if len(field.Names) == 0 {
			i++
			continue
		}
		for _, n := range field.Names {
			if o := info.Defs[n]; o != nil {
				out[o] = fn.FullName() + "#" + strconv.Itoa(i)
			}
			i++
		}
	}
	return out
}

// rebound are the variables a body assigns a view to with = (e = e.at(t), st = st.For(t)).
func rebound(info *types.Info, body *ast.BlockStmt) []types.Object {
	var out []types.Object
	ast.Inspect(body, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok || as.Tok != token.ASSIGN || len(as.Lhs) != len(as.Rhs) {
			return true
		}
		for i, r := range as.Rhs {
			call, ok := r.(*ast.CallExpr)
			if !ok {
				continue
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || (sel.Sel.Name != "at" && sel.Sel.Name != "For") {
				continue
			}
			if id, ok := as.Lhs[i].(*ast.Ident); ok {
				out = append(out, info.Uses[id])
			}
		}
		return true
	})
	return out
}

// parentBoundMethods are the methods, by types.Func.FullName, that reach a test their receiver keeps (CheckSubtestHelpers): a method
// whose body reads a field of a testing type through its receiver, or calls a method of package testing through it, and every
// method that calls such a method through its receiver, to the fixpoint. The full name is the same for a package and its test
// variant, which are type-checked apart.
func parentBoundMethods(pkgs []*packages.Package) map[string]bool {
	bound := map[string]bool{}
	calls := map[string][]string{} // method -> the methods it calls through its receiver
	packages.Visit(pkgs, nil, func(p *packages.Package) {
		if p.TypesInfo == nil {
			return
		}
		for _, f := range p.Syntax {
			for _, d := range f.Decls {
				fd, ok := d.(*ast.FuncDecl)
				if !ok || fd.Recv == nil || fd.Body == nil || len(fd.Recv.List) == 0 || len(fd.Recv.List[0].Names) == 0 {
					continue
				}
				fn, ok := p.TypesInfo.Defs[fd.Name].(*types.Func)
				recv := p.TypesInfo.Defs[fd.Recv.List[0].Names[0]]
				if !ok || recv == nil {
					continue
				}
				name := fn.FullName()
				if direct, callees := receiverUses(p.TypesInfo, fd.Body, recv); direct {
					bound[name] = true
				} else {
					calls[name] = append(calls[name], callees...)
				}
			}
		}
	})
	for changed := true; changed; {
		changed = false
		for m, callees := range calls {
			if bound[m] {
				continue
			}
			for _, c := range callees {
				if bound[c] {
					bound[m], changed = true, true
					break
				}
			}
		}
	}
	return bound
}

// receiverUses reads a method's body: direct is true when it reads a field of a testing type through the receiver or calls a method
// of package testing through it; callees are the other methods it calls through the receiver.
func receiverUses(info *types.Info, body *ast.BlockStmt, recv types.Object) (direct bool, callees []string) {
	ast.Inspect(body, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok || direct {
			return !direct
		}
		s := info.Selections[sel]
		if s == nil {
			return true
		}
		if id := rootIdent(sel.X); id == nil || info.Uses[id] != recv {
			return true
		}
		switch s.Kind() {
		case types.FieldVal:
			direct = isTestingTB(s.Type())
		case types.MethodVal:
			if fn, ok := s.Obj().(*types.Func); ok {
				if fn.Pkg() != nil && fn.Pkg().Path() == "testing" {
					direct = true
				} else {
					callees = append(callees, fn.FullName())
				}
			}
		}
		return true
	})
	return direct, callees
}

// isTestingTB reports whether t is testing.TB, *testing.T or *testing.B.
func isTestingTB(t types.Type) bool {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	n, ok := t.(*types.Named)
	if !ok || n.Obj().Pkg() == nil || n.Obj().Pkg().Path() != "testing" {
		return false
	}
	switch n.Obj().Name() {
	case "TB", "T", "B":
		return true
	}
	return false
}

// rootIdent is the variable an expression of selections, method calls, dereferences and indexes starts at, nil for a literal or the
// call of a function value.
func rootIdent(e ast.Expr) *ast.Ident {
	for {
		switch x := e.(type) {
		case *ast.Ident:
			return x
		case *ast.SelectorExpr:
			e = x.X
		case *ast.ParenExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.CallExpr:
			// A method's result is the receiver's: e.browser().get() starts at e. A call of a function value starts nowhere:
			// next(t) is the function's to make right.
			sel, ok := x.Fun.(*ast.SelectorExpr)
			if !ok {
				return nil
			}
			e = sel
		default:
			return nil
		}
	}
}
