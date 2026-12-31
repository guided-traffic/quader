package archtest

import (
	"go/ast"
	"slices"

	"golang.org/x/tools/go/packages"
)

// openersRule is the requirement the check enforces: the stored secret of a remote goes to the upstream it was given for and
// nowhere else (R-REPO-033).
const openersRule = "R-REPO-033"

// secretOpeners are the files that may name what opens a sealed value of repository_secrets, by the identifier of internal/repository:
// the function that opens one, for the build of a remote's client and for the compare of a write with what is stored, and the sealed
// column, whose name the re-encryption job checks.
var secretOpeners = map[string][]string{
	"OpenSecret":        {"internal/proxy/upstream/clients.go", "internal/repository/secrets_store.go"},
	"RepositorySecrets": {"internal/app/wire_api.go", "internal/repository/secrets_store.go"},
}

// CheckSecretOpeners finds a use of an identifier of secretOpeners in any other file of the module. The check resolves what an
// identifier is, so an alias of the package or a value of the function does not get around it. A name that internal/repository no longer
// declares is a finding too: the check would guard nothing. Test files are not loaded.
func CheckSecretOpeners(module string, pkgs []*packages.Package) []Violation {
	var out []Violation
	for name := range secretOpeners {
		if !slices.ContainsFunc(pkgs, func(p *packages.Package) bool {
			return rel(module, p.PkgPath) == "internal/repository" && p.Types != nil && p.Types.Scope().Lookup(name) != nil
		}) {
			out = append(out, Violation{
				Rule: openersRule, From: "internal/repository", To: "repository." + name,
				Detail: "the check guards a name that is not declared any more; guard the one that took its place",
			})
		}
	}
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
				obj := p.TypesInfo.Uses[id]
				if obj == nil || obj.Pkg() == nil || rel(module, obj.Pkg().Path()) != "internal/repository" || obj.Parent() != obj.Pkg().Scope() {
					return true
				}
				files, guarded := secretOpeners[obj.Name()]
				if !guarded || contains(files, file) || seen[obj.Name()] {
					return true
				}
				seen[obj.Name()] = true
				out = append(out, Violation{
					Rule: openersRule, From: file, To: "repository." + obj.Name(),
					Detail: "a remote's stored secret is opened for the build of its client and in the store of the repository's secrets only",
				})
				return true
			})
		}
	}
	sortViolations(out)
	return out
}
