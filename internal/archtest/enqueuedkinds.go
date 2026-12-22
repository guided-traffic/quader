package archtest

import (
	"go/ast"
	"go/constant"
	"go/types"
	"strings"

	"golang.org/x/tools/go/packages"
)

// enqueuedKindRule is the requirement the check enforces: a replayed entry of the revocation journal never stops the replay at the work
// a format queues for it (R-HA-054, Q-ARCH-1513).
const enqueuedKindRule = "R-HA-054"

// formatCode are the package trees of a format's code: the format itself and its data port. The restore commands compose every format's
// data port over jobs.DeclaredQueue, and a replayed entry reaches the format's hooks through it (Q-ARCH-1512).
var formatCode = []string{"internal/formats", "internal/formatdata"}

// CheckEnqueuedKindsDeclared finds a job kind that a format's code enqueues and no package declares with jobs.DeclareKind (or a declarer
// that wraps it, kindDeclarers). The replay of `quader backup restore` and `quader admin post-restore` runs a format's hooks over data
// ports whose queue writes only declared kinds (jobs.DeclaredQueue): an undeclared kind fails the entry, and the replay stops there, also
// when it runs again. A kind is what the member Kind of a jobs.EnqueueSpec literal names: a constant, or a parameter of the function
// that holds the literal, whose callers' arguments are then read the same way (indexjob.Spec, a format's own spec builder). Anything else
// in a format's code is named as a kind the check cannot read. Test files are not loaded.
func CheckEnqueuedKindsDeclared(module string, pkgs []*packages.Package) []Violation {
	declared := declaredKindNames(pkgs, kindDeclarers(pkgs))
	s := enqueueScan{module: module, params: map[string]map[int]bool{}}
	for {
		s.found, s.added = nil, false
		for _, p := range pkgs {
			s.scan(p)
		}
		if !s.added {
			break
		}
	}
	seen := map[string]bool{}
	var out []Violation
	for _, f := range s.found {
		if f.kind != "" && declared[f.kind] || seen[f.file+" "+f.kind] {
			continue
		}
		seen[f.file+" "+f.kind] = true
		v := Violation{
			Rule: enqueuedKindRule, From: f.file, To: f.kind,
			Detail: "declare the kind with jobs.DeclareKind and register its handler with Registry.Register: the replay of a restore " +
				"queues a format's work through jobs.DeclaredQueue, which refuses a kind only a replica's registry knows",
		}
		if f.kind == "" {
			v.To, v.Detail = f.expr, "the kind of an enqueue in a format's code is no constant and no parameter the check can follow"
		}
		out = append(out, v)
	}
	sortViolations(out)
	return out
}

// declaredKindNames are the names every declarer call of the module declares with a constant.
func declaredKindNames(pkgs []*packages.Package, declarers map[string]bool) map[string]bool {
	out := map[string]bool{}
	for _, p := range pkgs {
		if p.TypesInfo == nil {
			continue
		}
		for _, f := range p.Syntax {
			ast.Inspect(f, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || len(call.Args) == 0 {
					return true
				}
				if fn := calleeOf(p.TypesInfo, call); fn == nil || !declarers[funcKey(fn)] {
					return true
				}
				if name, ok := constString(p.TypesInfo, call.Args[0]); ok {
					out[name] = true
				}
				return true
			})
		}
	}
	return out
}

// enqueueScan is one pass over the module: the kinds found in a format's code, and the parameters known to carry a kind, by the
// function's full name and the parameter's index. A pass that adds a parameter is followed by another.
type enqueueScan struct {
	module string
	params map[string]map[int]bool
	found  []enqueuedKind
	added  bool
}

// enqueuedKind is a kind a format's code enqueues: its constant, or "" with the expression the check could not read.
type enqueuedKind struct{ file, kind, expr string }

func (s *enqueueScan) scan(p *packages.Package) {
	if p.TypesInfo == nil {
		return
	}
	r := rel(s.module, p.PkgPath)
	inFormat := isFormatCode(r)
	for _, f := range p.Syntax {
		file := r + "/" + fileBase(p, f)
		for _, d := range f.Decls {
			var fn *types.Func
			var body ast.Node = d
			if fd, ok := d.(*ast.FuncDecl); ok {
				fn, _ = p.TypesInfo.Defs[fd.Name].(*types.Func)
				if fd.Body == nil {
					continue
				}
				body = fd.Body
			}
			ast.Inspect(body, func(n ast.Node) bool {
				var kind ast.Expr
				switch n := n.(type) {
				case *ast.CompositeLit:
					kind = specKind(p.TypesInfo, n)
				case *ast.CallExpr:
					s.calls(p.TypesInfo, fn, n, inFormat, file)
				}
				if kind != nil {
					s.read(p.TypesInfo, fn, kind, inFormat, file)
				}
				return true
			})
		}
	}
}

// calls reads the arguments a call passes to the parameters known to carry a kind.
func (s *enqueueScan) calls(info *types.Info, caller *types.Func, call *ast.CallExpr, inFormat bool, file string) {
	callee := calleeOf(info, call)
	if callee == nil {
		return
	}
	for i := range s.params[callee.Origin().FullName()] {
		if i < len(call.Args) {
			s.read(info, caller, call.Args[i], inFormat, file)
		}
	}
}

// read records what an expression that names a kind holds: a constant, or a parameter of the function around it, which then carries a
// kind as well.
func (s *enqueueScan) read(info *types.Info, fn *types.Func, e ast.Expr, inFormat bool, file string) {
	if name, ok := constString(info, e); ok {
		if inFormat && name != "" {
			s.found = append(s.found, enqueuedKind{file: file, kind: name})
		}
		return
	}
	if i, ok := paramIndex(info, fn, e); ok {
		key := fn.Origin().FullName()
		if s.params[key] == nil {
			s.params[key] = map[int]bool{}
		}
		if !s.params[key][i] {
			s.params[key][i] = true
			s.added = true
		}
		return
	}
	if inFormat {
		s.found = append(s.found, enqueuedKind{file: file, expr: types.ExprString(e)})
	}
}

// specKind is the expression of the member Kind of a jobs.EnqueueSpec literal, nil for another literal or one without it.
func specKind(info *types.Info, lit *ast.CompositeLit) ast.Expr {
	named, ok := types.Unalias(info.TypeOf(lit)).(*types.Named)
	if !ok || named.Obj().Name() != "EnqueueSpec" || !isJobsPackage(named.Obj().Pkg()) {
		return nil
	}
	for _, el := range lit.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if id, isID := kv.Key.(*ast.Ident); ok && isID && id.Name == "Kind" {
			return kv.Value
		}
	}
	return nil
}

// calleeOf is the function or method a call names statically, nil for a call of a value.
func calleeOf(info *types.Info, call *ast.CallExpr) *types.Func {
	switch fun := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		fn, _ := info.Uses[fun].(*types.Func)
		return fn
	case *ast.SelectorExpr:
		fn, _ := info.Uses[fun.Sel].(*types.Func)
		return fn
	case *ast.IndexExpr:
		return calleeOf(info, &ast.CallExpr{Fun: fun.X})
	}
	return nil
}

// paramIndex is the index of the parameter of fn that e names.
func paramIndex(info *types.Info, fn *types.Func, e ast.Expr) (int, bool) {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok || fn == nil {
		return 0, false
	}
	obj := info.Uses[id]
	params := fn.Type().(*types.Signature).Params()
	for i := range params.Len() {
		if params.At(i) == obj {
			return i, true
		}
	}
	return 0, false
}

// constString is the value of a constant string expression.
func constString(info *types.Info, e ast.Expr) (string, bool) {
	tv, ok := info.Types[e]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(tv.Value), true
}

// isFormatCode reports whether a package path relative to the module lies in a format's code.
func isFormatCode(r string) bool {
	for _, root := range formatCode {
		if r == root || strings.HasPrefix(r, root+"/") {
			return true
		}
	}
	return false
}
