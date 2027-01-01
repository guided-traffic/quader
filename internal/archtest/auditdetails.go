package archtest

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/packages"
)

// auditDetailsRule is the requirement the check serves: the tests hold every event to the schema its type publishes (R-OPS-014).
const auditDetailsRule = "R-OPS-014"

// CheckAuditDetailsCheck finds a use of internal/audit.SetDetailsCheck outside the tree test/: the check refuses an event, and with it the
// change it records, so it belongs to tests alone and the product never sets one. Test files are not loaded.
func CheckAuditDetailsCheck(module string, pkgs []*packages.Package) []Violation {
	var out []Violation
	for _, p := range pkgs {
		r := rel(module, p.PkgPath)
		if p.TypesInfo == nil || underAny(r, []string{"test"}) {
			continue
		}
		for _, f := range p.Syntax {
			ast.Inspect(f, func(n ast.Node) bool {
				id, ok := n.(*ast.Ident)
				if !ok {
					return true
				}
				fn, ok := p.TypesInfo.Uses[id].(*types.Func)
				if !ok || fn.Pkg() == nil || fn.Name() != "SetDetailsCheck" || rel(module, fn.Pkg().Path()) != "internal/audit" {
					return true
				}
				out = append(out, Violation{
					Rule: auditDetailsRule, From: r + "/" + fileBase(p, f), To: "internal/audit.SetDetailsCheck",
					Detail: "the check of an event's details is for tests; a producer whose event does not fit its schema mends the schema or the event",
				})
				return true
			})
		}
	}
	sortViolations(out)
	return out
}
