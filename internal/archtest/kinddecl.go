package archtest

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/packages"
)

// kindDeclRule is the requirement the check enforces: a job kind written outside the replica's registry is declared once, as a package
// variable, so the declaration stands before any registry is filled and checked against it (R-ARCH-016, Q-ARCH-1392).
const kindDeclRule = "R-ARCH-016"

// CheckKindDeclarations finds a declaration of a job kind that is not a package-level variable's initialiser: a call of
// jobs.DeclareKind, or of a declarer that wraps it, inside a function, an init function or a function literal. A declaration made
// inside a function is recorded only when the function runs, so a registration made before it is not checked against it. A declarer is
// jobs.DeclareKind and a function without a receiver whose one result is a jobs.Kind and whose body calls a declarer (indexjob's
// DeclareKind, which fills in the index job's spec): its own call is the declaration of its caller, which must stand at package level in
// turn. The check resolves what an identifier is, so an alias of the package does not get around it. Test files are not loaded.
func CheckKindDeclarations(module string, pkgs []*packages.Package) []Violation {
	declarers := kindDeclarers(pkgs)
	var out []Violation
	for _, p := range pkgs {
		if p.TypesInfo == nil {
			continue
		}
		r := rel(module, p.PkgPath)
		for _, f := range p.Syntax {
			file := r + "/" + fileBase(p, f)
			for _, d := range f.Decls {
				switch d := d.(type) {
				case *ast.FuncDecl:
					if d.Body == nil || declarers[funcKey(p.TypesInfo.Defs[d.Name])] {
						continue
					}
					for _, name := range declarerCalls(p.TypesInfo, d.Body, declarers) {
						out = append(out, Violation{
							Rule: kindDeclRule, From: file, To: name,
							Detail: "declare the kind in a package-level var initialiser: inside " + d.Name.Name + " it is recorded only when " + d.Name.Name + " runs",
						})
					}
				case *ast.GenDecl:
					if d.Tok != token.VAR {
						continue
					}
					ast.Inspect(d, func(n ast.Node) bool {
						lit, ok := n.(*ast.FuncLit)
						if !ok {
							return true
						}
						for _, name := range declarerCalls(p.TypesInfo, lit.Body, declarers) {
							out = append(out, Violation{
								Rule: kindDeclRule, From: file, To: name,
								Detail: "declare the kind in a package-level var initialiser, not in a function literal: it is recorded only when the literal runs",
							})
						}
						return false
					})
				}
			}
		}
	}
	sortViolations(out)
	return out
}

// kindDeclarers is jobs.DeclareKind with every function that wraps it, by funcKey: found again until no function is added, so a
// wrapper of a wrapper counts.
func kindDeclarers(pkgs []*packages.Package) map[string]bool {
	declarers := map[string]bool{}
	for _, p := range pkgs {
		if p.Types == nil || !isJobsPackage(p.Types) {
			continue
		}
		if fn, ok := p.Types.Scope().Lookup("DeclareKind").(*types.Func); ok {
			declarers[funcKey(fn)] = true
		}
	}
	for added := true; added; {
		added = false
		for _, p := range pkgs {
			if p.TypesInfo == nil {
				continue
			}
			for _, f := range p.Syntax {
				for _, d := range f.Decls {
					fd, ok := d.(*ast.FuncDecl)
					if !ok || fd.Recv != nil || fd.Body == nil {
						continue
					}
					fn, _ := p.TypesInfo.Defs[fd.Name].(*types.Func)
					if fn == nil || declarers[funcKey(fn)] || !returnsKind(fn) || len(declarerCalls(p.TypesInfo, fd.Body, declarers)) == 0 {
						continue
					}
					declarers[funcKey(fn)] = true
					added = true
				}
			}
		}
	}
	return declarers
}

// declarerCalls names the calls of a declarer in body, by funcKey.
func declarerCalls(info *types.Info, body ast.Node, declarers map[string]bool) []string {
	var out []string
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		var id *ast.Ident
		switch fun := ast.Unparen(call.Fun).(type) {
		case *ast.Ident:
			id = fun
		case *ast.SelectorExpr:
			id = fun.Sel
		}
		if id != nil {
			if key := funcKey(info.Uses[id]); declarers[key] {
				out = append(out, key)
			}
		}
		return true
	})
	return out
}

// funcKey is "<package path>.<name>" of a function without a receiver, and "" for anything else.
func funcKey(obj types.Object) string {
	fn, ok := obj.(*types.Func)
	if !ok || fn.Pkg() == nil || fn.Type().(*types.Signature).Recv() != nil {
		return ""
	}
	return fn.Pkg().Path() + "." + fn.Name()
}

// returnsKind reports whether fn's one result is the type Kind of the jobs package.
func returnsKind(fn *types.Func) bool {
	res := fn.Type().(*types.Signature).Results()
	if res.Len() != 1 {
		return false
	}
	named, ok := res.At(0).Type().(*types.Named)
	return ok && named.Obj().Name() == "Kind" && isJobsPackage(named.Obj().Pkg())
}

func isJobsPackage(p *types.Package) bool {
	return p != nil && strings.HasSuffix(p.Path(), "/internal/jobs")
}
