package archtest

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/packages"
)

// pprofLabelsRule is the requirement the check serves: a support bundle carries no profiling label (R-OPS-027, Q-OPS-494). The
// bundle's writer drops every label code sets; the check is the second door, and it keeps a label's value out of a crash's traceback
// on standard error, where Go 1.27 prints a goroutine's labels and nothing drops them.
const pprofLabelsRule = "R-OPS-027"

// pprofLabelFuncs are the functions of runtime/pprof that attach labels to a goroutine, and so to every sample of the profiles.
var pprofLabelFuncs = map[string]bool{"Labels": true, "Do": true, "SetGoroutineLabels": true, "WithLabels": true}

// CheckPprofLabels finds a use of a function of runtime/pprof that sets a profiling label, anywhere in the module: a label's value
// would stand in every CPU sample and goroutine header of the goroutine, and in a crash's traceback. The check resolves what an
// identifier is, so an alias of the package does not get around it. Test files are not loaded: a test sets a label to show that the
// bundle drops it.
func CheckPprofLabels(module string, pkgs []*packages.Package) []Violation {
	var out []Violation
	for _, p := range pkgs {
		if p.TypesInfo == nil {
			continue
		}
		r := rel(module, p.PkgPath)
		for _, f := range p.Syntax {
			file := r + "/" + fileBase(p, f)
			seen := map[string]bool{}
			ast.Inspect(f, func(n ast.Node) bool {
				id, ok := n.(*ast.Ident)
				if !ok {
					return true
				}
				fn, ok := p.TypesInfo.Uses[id].(*types.Func)
				if !ok || fn.Pkg() == nil || fn.Pkg().Path() != "runtime/pprof" || !pprofLabelFuncs[fn.Name()] || seen[fn.Name()] {
					return true
				}
				seen[fn.Name()] = true
				out = append(out, Violation{
					Rule: pprofLabelsRule, From: file, To: "runtime/pprof." + fn.Name(),
					Detail: "a profiling label's value reaches a crash's traceback on standard error unredacted (Q-OPS-494); keep request data out of labels",
				})
				return true
			})
		}
	}
	sortViolations(out)
	return out
}
