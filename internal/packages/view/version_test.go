package view

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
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

// TestR_API_029_AVersionsReadmeIsReadFromACopyOfTheSameContent: when the copy a version page describes has no README the reader may
// read, the README is the oldest other copy's that names the same content and has one (Q-UI-2411): a copy of other content, one without a
// README, one whose text is blank and one not described (a repository whose wiki the reader may not read is not asked) are passed over,
// and a format whose copies name no content borrows none. The copy fills the licences and the metadata members the details lack, never
// one they hold, and leaves the described copy's map as it was. Unit tier, microseconds; no data.
func TestR_API_029_AVersionsReadmeIsReadFromACopyOfTheSameContent(t *testing.T) {
	rows := []q.PackageViewVersionsRow{{VersionID: 2}, {VersionID: 3}, {VersionID: 4}, {VersionID: 5}, {VersionID: 6}}
	const key = "commit c0ffee"
	got := map[int64]Data{
		2: {ContentKey: "commit other", HasReadme: true, Readme: "# other"},
		3: {ContentKey: key},
		4: {ContentKey: key, HasReadme: true, Readme: " \n"},
		6: {ContentKey: key, HasReadme: true, Readme: "# card"},
	}
	// The described copy holds a README the reader may not read.
	described := Data{ContentKey: key, HasReadme: true}
	if i, ok := firstLender(rows, got, described, true); !ok || rows[i].VersionID != 6 {
		t.Errorf("the README's text: row %d %v, want 6", rows[i].VersionID, ok)
	}
	if i, ok := firstLender(rows, got, described, false); !ok || rows[i].VersionID != 4 {
		t.Errorf("the details: row %d %v, want 4", rows[i].VersionID, ok)
	}
	if _, ok := firstLender(rows, got, Data{HasReadme: true}, false); ok {
		t.Error("a copy that names no content gave its README")
	}

	md := map[string]any{"refs": []string{"main"}, "task": "kept"}
	d := VersionDetail{Licenses: []string{}, Keywords: []string{"own"}, Metadata: md}
	fillFromCopy(&d, false, Data{HasReadme: true, Licenses: []string{"mit"}, Keywords: []string{"copy"}},
		map[string]any{"refs": []string{"copy"}, "task": "text-generation", "baseModels": []string{"t/base"}})
	if !d.HasReadme || !slices.Equal(d.Licenses, []string{"mit"}) || !slices.Equal(d.Keywords, []string{"own"}) {
		t.Errorf("filled: readme %v licences %v keywords %v", d.HasReadme, d.Licenses, d.Keywords)
	}
	if want := map[string]any{"refs": []string{"main"}, "task": "kept", "baseModels": []string{"t/base"}}; !reflect.DeepEqual(d.Metadata, want) {
		t.Errorf("metadata %v, want %v", d.Metadata, want)
	}
	if _, ok := md["baseModels"]; ok {
		t.Error("the described copy's metadata was changed in place")
	}
}

// TestR_API_029_AnIncompleteCopyIsDescribedByACompleteCopyOfTheSameContent: a page looks for another copy only where the format names the
// described copy's content and the copy is incomplete or holds a README the reader may not read; a complete copy without a README looks
// for none, and the README answer looks where the reader may not read the wiki or the copy has or may lack a README (ADR-805). An
// incomplete copy takes the oldest complete copy of the same content, with or without a README, never an incomplete one; that copy fills
// what the details lack, and the members it read from its files' content replace the incomplete copy's, unless the described copy's
// content is held; a hold of the lender's content is not taken over. Unit tier, microseconds; no data.
func TestR_API_029_AnIncompleteCopyIsDescribedByACompleteCopyOfTheSameContent(t *testing.T) {
	const key = "cksum ab12"
	for _, c := range []struct {
		described  Data
		wiki       bool
		page, text bool
	}{
		{Data{ContentKey: key, Incomplete: true}, true, true, true},
		{Data{ContentKey: key, HasReadme: true}, false, true, true},
		{Data{ContentKey: key, HasReadme: true}, true, false, true}, // a README text that is blank: another copy's
		{Data{ContentKey: key}, true, false, false},
		{Data{ContentKey: key}, false, false, true}, // the format reads the README flag with its text
		{Data{Incomplete: true, HasReadme: true}, false, false, false},
	} {
		if got := lacks(c.described, c.wiki); got != c.page {
			t.Errorf("lacks(%+v, wiki %v) = %v, want %v", c.described, c.wiki, got, c.page)
		}
		if got := lacksReadme(c.described, c.wiki); got != c.text {
			t.Errorf("lacksReadme(%+v, wiki %v) = %v, want %v", c.described, c.wiki, got, c.text)
		}
	}

	rows := []q.PackageViewVersionsRow{{VersionID: 2}, {VersionID: 3}, {VersionID: 4}}
	got := map[int64]Data{
		2: {ContentKey: key, Incomplete: true},
		3: {ContentKey: key, Licenses: []string{"MIT"}},
		4: {ContentKey: key, HasReadme: true, Readme: "# crate"},
	}
	if i, ok := firstLender(rows, got, Data{ContentKey: key, Incomplete: true}, false); !ok || rows[i].VersionID != 3 {
		t.Errorf("an incomplete copy's details: row %d %v, want the complete 3", rows[i].VersionID, ok)
	}
	if i, ok := firstLender(rows, got, Data{ContentKey: key, Incomplete: true}, true); !ok || rows[i].VersionID != 4 {
		t.Errorf("an incomplete copy's README: row %d %v, want 4", rows[i].VersionID, ok)
	}

	texts := []string{"license"}
	d := VersionDetail{Licenses: []string{}, Keywords: []string{}, Metadata: map[string]any{"kind": "model", "texts": texts}}
	lender := Data{ContentMetadata: []string{"texts", "modelFacts"}}
	fillFromCopy(&d, true, lender, map[string]any{
		"kind": "list", "texts": []string{"template", "license"}, "modelFacts": 1, MemberContentHeld: map[string]any{"code": "x"},
	})
	want := map[string]any{"kind": "model", "texts": []string{"template", "license"}, "modelFacts": 1}
	if d.HasReadme || !reflect.DeepEqual(d.Metadata, want) {
		t.Errorf("an incomplete copy filled: readme %v metadata %v, want %v", d.HasReadme, d.Metadata, want)
	}
	held := VersionDetail{Metadata: map[string]any{"kind": "model", MemberContentHeld: map[string]any{"code": "quarantined"}}}
	fillFromCopy(&held, true, lender, map[string]any{"texts": texts, "layers": 2})
	if _, ok := held.Metadata["texts"]; ok || held.Metadata["layers"] != 2 {
		t.Errorf("a held copy filled with content: %v", held.Metadata)
	}
}

// TestR_UI_221_AVersionThatDoesNotKnowWhatItRunsTakesACopysAnswer: a copy that does not know yet what it runs takes the answer of the copy
// that describes it; one that knows, nothing included, keeps its own. In memory, microseconds.
func TestR_UI_221_AVersionThatDoesNotKnowWhatItRunsTakesACopysAnswer(t *testing.T) {
	lender := []Run{{Kind: "install-script"}}
	for _, c := range []struct {
		name      string
		own, want []Run
	}{{"not known", nil, lender}, {"nothing", []Run{}, []Run{}}} {
		d := VersionDetail{Runs: c.own}
		fillFromCopy(&d, true, Data{Runs: lender}, nil)
		if (d.Runs == nil) != (c.want == nil) || len(d.Runs) != len(c.want) {
			t.Errorf("%s: the version says %+v, want %+v", c.name, d.Runs, c.want)
		}
	}
}
