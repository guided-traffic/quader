package archtest

import (
	"go/ast"
	"go/types"
	"strconv"

	"golang.org/x/tools/go/packages"
)

// servingKeysRule is the requirement the check enforces: what a format renders and remembers is keyed by serving_version (R-ARCH-012).
const servingKeysRule = "R-ARCH-012"

// CheckServingKeys finds a read of repository.Repository.Version (config_version) in the code of a format. That counter is the ETag of the
// repository's document and rises with its description too; a rendition's key, a validator and a note a format keeps take
// repository.Repository.Serving (serving_version), which rises with every change that can alter what the repository serves (R-REPO-011). The
// check resolves the field, so the name of the variable does not matter. The conformance kit, which builds repositories, is exempt; test
// files are not loaded.
func CheckServingKeys(module string, pkgs []*packages.Package) []Violation {
	var out []Violation
	for _, p := range pkgs {
		r := rel(module, p.PkgPath)
		if p.TypesInfo == nil || !underAny(r, []string{"internal/formats"}) || underAny(r, []string{"internal/formats/formattest"}) {
			continue
		}
		for _, f := range p.Syntax {
			ast.Inspect(f, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "Version" {
					return true
				}
				s, ok := p.TypesInfo.Selections[sel]
				if !ok || s.Kind() != types.FieldVal || !declaredBy(s.Obj(), module+"/internal/repository", "Repository") {
					return true
				}
				pos := p.Fset.Position(sel.Pos())
				out = append(out, Violation{
					Rule: servingKeysRule, From: r + "/" + fileBase(p, f) + ":" + strconv.Itoa(pos.Line), To: "repository.Repository.Version",
					Detail: "config_version rises with a repository's description; a format keys what it serves by Repository.Serving",
				})
				return true
			})
		}
	}
	sortViolations(out)
	return out
}

// declaredBy reports whether the field is one the struct type name of the package path declares.
func declaredBy(field types.Object, path, name string) bool {
	if field.Pkg() == nil || field.Pkg().Path() != path {
		return false
	}
	named, ok := field.Pkg().Scope().Lookup(name).(*types.TypeName)
	if !ok {
		return false
	}
	st, ok := named.Type().Underlying().(*types.Struct)
	if !ok {
		return false
	}
	for i := range st.NumFields() {
		if st.Field(i) == field {
			return true
		}
	}
	return false
}
