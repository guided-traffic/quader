package archtest

import (
	"go/ast"
	"go/constant"
	"go/token"
	"strconv"

	"golang.org/x/tools/go/packages"
)

// logComponentRule is the requirement the check enforces: every log call belongs to a registered component (R-OPS-012), so that a
// temporary override can name it and an unknown name is refused, whichever replica answers.
const logComponentRule = "R-OPS-012"

// CheckLogComponents finds a component name the code logs under that the registry does not hold: the argument after a literal
// "component" (log.With("component", x), slog.String("component", x)) whose value is a constant, in the code of the binary
// (internal/ and cmd/, without the repository's own tools). A name computed at run time (a scanner unit, an upstream purpose) is not
// seen here; its owner registers it in internal/observability/components.go by hand. Test files are not loaded.
func CheckLogComponents(module string, pkgs []*packages.Package, registered func(string) bool) []Violation {
	var out []Violation
	for _, p := range pkgs {
		r := rel(module, p.PkgPath)
		if p.TypesInfo == nil || !underAny(r, defaultLoggerTrees) || underAny(r, defaultLoggerExempt) {
			continue
		}
		for _, f := range p.Syntax {
			file := r + "/" + fileBase(p, f)
			ast.Inspect(f, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				for i := 0; i+1 < len(call.Args); i++ {
					lit, ok := call.Args[i].(*ast.BasicLit)
					if !ok || lit.Kind != token.STRING || lit.Value != strconv.Quote("component") {
						continue
					}
					tv, ok := p.TypesInfo.Types[call.Args[i+1]]
					if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
						continue
					}
					if name := constant.StringVal(tv.Value); !registered(name) {
						out = append(out, Violation{
							Rule: logComponentRule, From: file, To: name,
							Detail: "a log component is registered in internal/observability/components.go, so that an override can name it",
						})
					}
				}
				return true
			})
		}
	}
	sortViolations(out)
	return out
}
