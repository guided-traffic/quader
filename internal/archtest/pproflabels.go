package archtest

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/packages"
)

// pprofLabelsRule is the requirement the check enforces: a support bundle's heap and CPU profiles pass without redaction
// (R-OPS-027), which holds only while no code puts a value into a profile.
const pprofLabelsRule = "R-OPS-027"

// pprofLabelFuncs are the functions of runtime/pprof that attach labels to a goroutine, and so to every sample of the profiles.
var pprofLabelFuncs = map[string]bool{"Labels": true, "Do": true, "SetGoroutineLabels": true, "WithLabels": true}

// CheckPprofLabels finds a use of a function of runtime/pprof that sets a profiling label, anywhere in the module: a label's value
// reaches heap.pb.gz and cpu.pb.gz of a support bundle unredacted (data-and-secret-flow.md H-3631), and the profiles hold function
// names, file paths and line numbers alone only while nothing sets one. The check resolves what an identifier is, so an alias of the
// package does not get around it. Test files are not loaded.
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
					Detail: "a profiling label's value reaches a support bundle's profiles unredacted (H-3631); keep request data out of the profiles",
				})
				return true
			})
		}
	}
	sortViolations(out)
	return out
}
