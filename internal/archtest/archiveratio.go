package archtest

import (
	"go/ast"
	"go/types"
	"maps"
	"slices"

	"golang.org/x/tools/go/packages"
)

// archiveRatioOption is the option of untrusted's tar reader that leaves the ratio of the archive as a whole out of a walk.
const archiveRatioOption = "WithoutArchiveRatio"

// ArchiveRatioAllowed are the packages that take the option, each with the reason (architecture.md R-ARCH-028, Q-ARCH-219290). A package not
// listed is a violation, and so is an entry that names a package that takes it no more.
var ArchiveRatioAllowed = map[string]string{
	"internal/formats/conda/condapkg": "the walks of info/, whose real members compress further (Q-CONDA-86)",
}

// CheckArchiveRatio finds every package of the binary outside untrusted that names the option, called or handed on, unless allowed lists
// it with a reason.
func CheckArchiveRatio(module string, pkgs []*packages.Package, allowed map[string]string) []Violation {
	var out []Violation
	takes := map[string]bool{}
	for _, p := range pkgs {
		r := rel(module, p.PkgPath)
		if p.TypesInfo == nil || r == decoderHome || !underAny(r, decoderTrees) || underAny(r, decoderExempt) || !takesArchiveRatioOption(module, p) {
			continue
		}
		takes[r] = true
		if _, ok := allowed[r]; !ok {
			out = append(out, Violation{
				Rule: decoderRule, From: r, To: archiveRatioOption,
				Detail: "the walk leaves out the ratio of the archive as a whole; drop the option, or list the package with what was measured",
			})
		}
	}
	for _, r := range slices.Sorted(maps.Keys(allowed)) {
		if !takes[r] {
			out = append(out, Violation{Rule: decoderRule, From: r, Detail: "the allowance names a package that takes the option no more; remove it"})
		}
	}
	sortViolations(out)
	return out
}

func takesArchiveRatioOption(module string, p *packages.Package) bool {
	return slices.ContainsFunc(p.Syntax, func(f *ast.File) bool {
		found := false
		ast.Inspect(f, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				fn, ok := p.TypesInfo.Uses[id].(*types.Func)
				found = found || ok && fn.Name() == archiveRatioOption && fn.Pkg() != nil && rel(module, fn.Pkg().Path()) == decoderHome
			}
			return !found
		})
		return found
	})
}
