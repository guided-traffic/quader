package archtest

import (
	"go/ast"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

// heldQuestionRule is the requirement the check enforces: a decision is the request for an act and records its refusal, so a read that
// only chooses what it shows asks a question instead (authorization.md R-AUTHZ-029, Q-AUTHZ-52950).
const heldQuestionRule = "R-AUTHZ-029"

// DecisionTrees are the packages whose handlers and services hold the decision point of a request and choose what an answer shows.
var DecisionTrees = []string{"internal/api/v1", "internal/files"}

// CheckDecisionsAreNoQuestions finds a decision of the decision point that is asked and thrown away for its yes or no in the packages of
// [DecisionTrees]: `….Decide(…).Allowed()` and `….Decide(…).Outcome`, on any method Decide that returns an authz.Decision. Such a call
// writes authz.denied for a caller whom nothing was refused. A question is asked with Access.Manages, Hides, Sees or MayRead, in the
// files service with Caller.quietly; a decision is returned as the refusal of the act (Err) or kept in a variable for the event of the
// act. Test files are not loaded.
func CheckDecisionsAreNoQuestions(module string, pkgs []*packages.Package) []Violation {
	var out []Violation
	for _, p := range pkgs {
		if p.TypesInfo == nil || !slices.Contains(DecisionTrees, rel(module, p.PkgPath)) {
			continue
		}
		for _, f := range p.Syntax {
			ast.Inspect(f, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "Allowed" && sel.Sel.Name != "Outcome" {
					return true
				}
				call, ok := ast.Unparen(sel.X).(*ast.CallExpr)
				if !ok || !isDecision(p.TypesInfo.TypeOf(call)) {
					return true
				}
				if fun, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok && fun.Sel.Name == "Decide" {
					out = append(out, Violation{
						Rule: heldQuestionRule, From: rel(module, p.PkgPath) + "/" + fileBase(p, f), To: "Decide." + sel.Sel.Name,
						Detail: "a decision asked for its yes or no alone records a refusal of nothing: ask Access.Manages, Hides, Sees or MayRead, in internal/files Caller.quietly",
					})
				}
				return true
			})
		}
	}
	sortViolations(out)
	return out
}

// isDecision reports whether t is authz.Decision.
func isDecision(t types.Type) bool {
	if t == nil {
		return false
	}
	n, ok := types.Unalias(t).(*types.Named)
	return ok && n.Obj().Name() == "Decision" && n.Obj().Pkg() != nil && strings.HasSuffix(n.Obj().Pkg().Path(), "internal/authz")
}
