package archtest

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/packages"
)

// scriptWritesRule is the requirement the check enforces: the scripts of a stored file have one writer, which holds the file before the
// rows that hang on it (R-UI-221, docs/developer/database.md).
const scriptWritesRule = "R-UI-221"

// scriptWriteCallers are the packages that may name a write of a file's scripts besides internal/packages/scripts itself: for its Put
// internal/packages, whose SetScripts writes in the transaction that stores the file; for the generated statements none.
func scriptWriteCallers() map[string][]string {
	return map[string][]string{
		"internal/packages/scripts.Put":            {"internal/packages"},
		"internal/meta/postgres/q.ItemScriptsMark": nil,
		"internal/meta/postgres/q.ItemScriptsPut":  nil,
		"internal/meta/postgres/q.ItemScriptsHold": nil,
	}
}

// CheckScriptWrites finds a package that writes the scripts of a stored file past the two ways there are: PackageWriter.SetScripts, in the
// transaction that stores the file, and scripts.Beside, for a job, which holds the file's item before the job's first write. Every use of
// scripts.Put or of a statement behind it counts, a method value and an alias of the package too. Test files are not loaded.
func CheckScriptWrites(module string, pkgs []*packages.Package) []Violation {
	callers := scriptWriteCallers()
	var out []Violation
	for _, p := range pkgs {
		from := rel(module, p.PkgPath)
		if p.TypesInfo == nil || from == "internal/packages/scripts" || underAny(from, unchecked()) {
			continue
		}
		for _, f := range p.Syntax {
			ast.Inspect(f, func(n ast.Node) bool {
				id, ok := n.(*ast.Ident)
				if !ok {
					return true
				}
				fn, ok := p.TypesInfo.Uses[id].(*types.Func)
				if !ok || fn.Pkg() == nil {
					return true
				}
				name := rel(module, fn.Pkg().Path()) + "." + fn.Name()
				if allowed, guarded := callers[name]; guarded && !contains(allowed, from) {
					out = append(out, Violation{
						Rule: scriptWritesRule, From: from + "/" + fileBase(p, f), To: name,
						Detail: "a job writes a file's scripts with scripts.Beside, which holds the file's item first, and a commit with PackageWriter.SetScripts",
					})
				}
				return true
			})
		}
	}
	sortViolations(out)
	return out
}
