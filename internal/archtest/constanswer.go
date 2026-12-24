package archtest

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/packages"
)

// constantAnswerRule is the requirement the check enforces: a format's constant answer is the same for every request, so its fields
// are fixed when the program is compiled (architecture.md R-ARCH-008, Q-ARCH-1500).
const constantAnswerRule = "R-ARCH-008"

// CheckConstantAnswers finds a formats.ConstantAnswer (formats.Route.Constant, ADR-907) whose content type, body or page is not a constant
// expression: a field of a composite literal of the type whose value the compiler does not know, and an assignment to a field of the
// type anywhere. The dispatcher answers such a route before any decision, for every caller of every repository name, so nothing of the
// answer may come from a request, a repository, the configuration or the clock. formats.Validate holds the route itself to one literal
// path without a parameter. The check resolves the type, so an alias of the package does not get around it. Test files are not loaded.
func CheckConstantAnswers(module string, pkgs []*packages.Package) []Violation {
	var out []Violation
	for _, p := range pkgs {
		if p.TypesInfo == nil {
			continue
		}
		r := rel(module, p.PkgPath)
		for _, f := range p.Syntax {
			file := r + "/" + fileBase(p, f)
			ast.Inspect(f, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.CompositeLit:
					if isConstantAnswer(p.TypesInfo.TypeOf(n)) {
						out = append(out, nonConstantFields(p.TypesInfo, file, n)...)
					}
				case *ast.AssignStmt:
					for _, lhs := range n.Lhs {
						if sel, ok := ast.Unparen(lhs).(*ast.SelectorExpr); ok && isConstantAnswer(p.TypesInfo.TypeOf(sel.X)) {
							out = append(out, Violation{
								Rule: constantAnswerRule, From: file, To: "ConstantAnswer." + sel.Sel.Name,
								Detail: "a constant answer is written once, as a literal of constant expressions: an assignment to its field could give it a value of the request or the process",
							})
						}
					}
				}
				return true
			})
		}
	}
	sortViolations(out)
	return out
}

// nonConstantFields names each field of a ConstantAnswer literal whose value is not a constant expression.
func nonConstantFields(info *types.Info, file string, lit *ast.CompositeLit) []Violation {
	var out []Violation
	for i, el := range lit.Elts {
		name, value := "", el
		if kv, ok := el.(*ast.KeyValueExpr); ok {
			if id, ok := kv.Key.(*ast.Ident); ok {
				name = id.Name
			}
			value = kv.Value
		}
		if st, ok := info.TypeOf(lit).Underlying().(*types.Struct); ok && name == "" && i < st.NumFields() {
			name = st.Field(i).Name() // an unkeyed literal
		}
		if tv, ok := info.Types[value]; ok && tv.Value != nil {
			continue
		}
		out = append(out, Violation{
			Rule: constantAnswerRule, From: file, To: "ConstantAnswer." + name,
			Detail: "the field of a constant answer must be a constant expression: the dispatcher gives it to every caller of every repository name",
		})
	}
	return out
}

// isConstantAnswer reports whether t is formats.ConstantAnswer or a pointer to it.
func isConstantAnswer(t types.Type) bool {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	n, ok := types.Unalias(t).(*types.Named)
	if !ok || n.Obj().Name() != "ConstantAnswer" || n.Obj().Pkg() == nil {
		return false
	}
	path := n.Obj().Pkg().Path()
	return path == "internal/formats" || strings.HasSuffix(path, "/internal/formats")
}
