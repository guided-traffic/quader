package archtest

import (
	"go/ast"
	"go/constant"
	"strings"

	"golang.org/x/tools/go/packages"
)

// wholeSplitRule is the requirement the check holds: a count of what a foreign document holds is compared before anything is allocated
// per counted thing (architecture.md R-ARCH-028, Q-ARCH-1556). A split into lines or paragraphs allocates a string header per piece before
// anybody can count them, 256 MiB for 16 MiB of line feeds.
const wholeSplitRule = "R-ARCH-028"

// WholeSplitTrees are the trees whose code reads what an upstream sent or anyone pushed: the formats, their data ports and their host.
var WholeSplitTrees = []string{"internal/formats", "internal/formatdata", "internal/formathost"}

// WholeSplitAllowed are the functions that split a whole text into lines or paragraphs on purpose, by "<file> <function>", each with its
// reason: one that needs the pieces as a slice and whose text is bounded and small. An entry that names a finding of the security review
// (SR) is no reason but a debt: the package that closes the finding removes it.
var WholeSplitAllowed = map[string]string{
	"internal/formatdata/deb/remote_descriptions.go longDescription": "goes over the lines twice, of one field of at most 1 MiB (R-DEB-034)",
	"internal/formats/formattest/checks_twice.go lineDiff":           "the conformance kit's failure text, over answers of at most 1 MiB",
	"internal/formats/terraform/providerdocs/callouts.go Callouts":   "changes lines in place, of one page of at most MaxPageBytes",
	"internal/formats/apk/apkindex/apkindex.go parse":                "SR-054: the paragraphs of an index of up to 64 MiB",
	"internal/formats/cargo/remote_index.go readIndex":               "SR-052: the lines of an upstream's index file",
	"internal/formats/rubygems/held.go upstreamEntries":              "SR-050: the lines of an upstream's info file",
	"internal/formats/rubygems/remote.go infoLines":                  "SR-050: the lines of an upstream's info file",
	"internal/formats/rubygems/index/index.go ParseInfo":             "SR-050: called by tests alone",
	"internal/formats/rubygems/index/index.go ParseNames":            "SR-050: called by tests alone",
	"internal/formats/rubygems/index/index.go ParseVersions":         "SR-050: called by tests alone",
}

// CheckWholeSplits finds every call of Split and SplitAfter of the packages strings and bytes in trees whose separator is a constant that
// starts with a line feed or a carriage return, in a function that allowed does not name; and every entry of allowed that names no such
// call any more. The Seq forms, SplitN with its bound and a Split at any other separator are no concern of the rule. The packages of a
// load without their tests.
func CheckWholeSplits(module string, pkgs []*packages.Package, trees []string, allowed map[string]string) []Violation {
	used := map[string]bool{}
	var out []Violation
	for _, p := range pkgs {
		r := rel(module, p.PkgPath)
		if p.TypesInfo == nil || !underAny(r, trees) {
			continue
		}
		for _, f := range p.Syntax {
			file := r + "/" + fileBase(p, f)
			for _, d := range f.Decls {
				owner := file
				if fn, ok := d.(*ast.FuncDecl); ok {
					owner = file + " " + fn.Name.Name
				}
				ast.Inspect(d, func(n ast.Node) bool {
					how := wholeSplit(p, n)
					switch _, ok := allowed[owner]; {
					case how == "":
					case ok:
						used[owner] = true
					default:
						out = append(out, Violation{
							Rule: wholeSplitRule, From: owner, To: how,
							Detail: "a foreign document is counted before it is taken apart: untrusted.WalkText with a bound, or " + how + "Seq for a text that is bounded and small",
						})
					}
					return true
				})
			}
		}
	}
	for owner := range allowed {
		if !used[owner] {
			out = append(out, Violation{Rule: wholeSplitRule, From: owner, Detail: "the allowance names no split of a whole text any more; remove it"})
		}
	}
	sortViolations(out)
	return out
}

// wholeSplit is the function n calls ("strings.Split") when it splits a text at a constant separator that starts with a line's end.
func wholeSplit(p *packages.Package, n ast.Node) string {
	call, ok := n.(*ast.CallExpr)
	if !ok || len(call.Args) != 2 {
		return ""
	}
	fn := calledFunc(p, call)
	if fn == nil || fn.Pkg() == nil {
		return ""
	}
	name := fn.Pkg().Path() + "." + fn.Name()
	switch name {
	case "strings.Split", "strings.SplitAfter", "bytes.Split", "bytes.SplitAfter":
	default:
		return ""
	}
	sep := ast.Unparen(call.Args[1])
	if conv, ok := sep.(*ast.CallExpr); ok && len(conv.Args) == 1 { // []byte("\n")
		sep = conv.Args[0]
	}
	if v := p.TypesInfo.Types[sep].Value; v != nil && v.Kind() == constant.String && strings.IndexAny(constant.StringVal(v), "\n\r") == 0 {
		return name
	}
	return ""
}
