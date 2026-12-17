package view

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_API_029_TopologyVersionNamesTheRepositoryByItsIDAndClass: the one constructor of a Version gives the format the repository's
// ID, name and class, which a format reads its rows by (a Cargo crate's yank, a local Hugging Face model's main, R-HF-014).
func TestR_API_029_TopologyVersionNamesTheRepositoryByItsIDAndClass(t *testing.T) {
	topo := NewTopology([]repository.Repository{repoOf("npm-a", repository.Local), repoOf("npm-remote", repository.Remote)})
	for key, class := range map[string]repository.Class{"npm-a": repository.Local, "npm-remote": repository.Remote} {
		id := idOf(topo, key)
		got := topo.Version(42, "npm", id, "left-pad", "1.0.0")
		want := Version{ID: 42, Format: "npm", Repo: qr(key).String(), RepoID: id, Class: class, Package: "left-pad", Version: "1.0.0"}
		if got != want {
			t.Errorf("%s: %+v, want %+v", key, got, want)
		}
	}
}

// TestR_API_029_EveryVersionGivenToAnAdapterIsBuiltByTheTopology: no non-test file of the package writes a Version literal but
// Topology.Version, so every version Describe, Sizes, HolderMarks, LatestOf and Embedded are given carries its repository's ID and class.
// Four calls on the package list, the version page, its size and its README once named the version without them, and Cargo's version
// page showed no yank (R-CARGO-012). It reads syntax: a literal `Version{…}`, `&Version{…}`, and an element of `[]Version{…}` or of a
// map of Versions written without its type.
func TestR_API_029_EveryVersionGivenToAnAdapterIsBuiltByTheTopology(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	constructors := 0
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, e.Name(), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range f.Decls {
			if isTopologyVersion(decl) {
				constructors++
				continue
			}
			for _, pos := range versionLiterals(decl) {
				t.Errorf("%s: a Version literal; build it with Topology.Version, which gives its repository's ID and class", fset.Position(pos))
			}
		}
	}
	if constructors != 1 {
		t.Fatalf("found %d methods Topology.Version, want 1", constructors)
	}
}

// isTopologyVersion reports whether the declaration is the method Version of Topology.
func isTopologyVersion(decl ast.Decl) bool {
	fn, ok := decl.(*ast.FuncDecl)
	if !ok || fn.Recv == nil || fn.Name.Name != "Version" || len(fn.Recv.List) != 1 {
		return false
	}
	id, ok := fn.Recv.List[0].Type.(*ast.Ident)
	return ok && id.Name == "Topology"
}

// versionLiterals lists the positions of the Version literals in a declaration, typed or elided in a slice, an array or a map.
func versionLiterals(n ast.Node) []token.Pos {
	var out []token.Pos
	ast.Inspect(n, func(n ast.Node) bool {
		lit, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		if isVersionType(lit.Type) {
			out = append(out, lit.Pos())
			return true
		}
		var elem ast.Expr
		switch t := lit.Type.(type) {
		case *ast.ArrayType:
			elem = t.Elt
		case *ast.MapType:
			elem = t.Value
		}
		if !isVersionType(elem) {
			return true
		}
		for _, el := range lit.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				el = kv.Value
			}
			if inner, ok := el.(*ast.CompositeLit); ok && inner.Type == nil {
				out = append(out, inner.Pos())
			}
		}
		return true
	})
	return out
}

// isVersionType reports whether the expression names the type Version or a pointer to it.
func isVersionType(e ast.Expr) bool {
	if star, ok := e.(*ast.StarExpr); ok {
		e = star.X
	}
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "Version"
}
