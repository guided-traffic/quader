package archtest

import (
	"go/ast"
	"slices"

	"golang.org/x/tools/go/packages"
)

// processRule is the requirement the check holds: the image analyser is the one process the product starts, with arguments built in
// code and an empty environment (vulnerability-scanning.md R-VULN-036). Every other parser of untrusted content runs in process, and
// clamd is a neighbour reached over its socket, not a child.
const processRule = "R-VULN-036"

// ProcessStarters are the packages of the binary that may start a process: the analyser's runner.
var ProcessStarters = []string{"internal/vuln/imagescan"}

// processTrees are the trees of the binary the check reads, and processExempt the repository's own tools among them.
var (
	processTrees  = []string{"internal", "cmd"}
	processExempt = []string{"internal/archtest", "internal/tools"}
)

// processFuncs are the functions outside os/exec that start a process.
var processFuncs = map[string]bool{"os.StartProcess": true, "syscall.Exec": true, "syscall.ForkExec": true, "syscall.StartProcess": true}

// CheckProcesses finds every package of the binary outside starters that imports os/exec or calls a function that starts a process.
func CheckProcesses(module string, pkgs []*packages.Package, starters []string) []Violation {
	var out []Violation
	for _, p := range pkgs {
		r := rel(module, p.PkgPath)
		if !underAny(r, processTrees) || underAny(r, processExempt) || slices.Contains(starters, r) {
			continue
		}
		if _, ok := p.Imports["os/exec"]; ok {
			out = append(out, Violation{Rule: processRule, From: r, To: "os/exec", Detail: "only the image analyser's runner starts a process"})
		}
		if p.TypesInfo == nil {
			continue
		}
		for _, f := range p.Syntax {
			ast.Inspect(f, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				if fn := calledFunc(p, call); fn != nil && fn.Pkg() != nil && processFuncs[fn.Pkg().Path()+"."+fn.Name()] {
					out = append(out, Violation{
						Rule: processRule, From: r + "/" + fileBase(p, f), To: fn.Pkg().Path() + "." + fn.Name(),
						Detail: "only the image analyser's runner starts a process",
					})
				}
				return true
			})
		}
	}
	sortViolations(out)
	return out
}
