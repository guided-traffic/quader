package all

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// The steps of How to add a format (docs/developer/formats.md) that a format's own package owes and no list names: the tests read
// the Go files of internal/formats, never a stack. Milliseconds.

// packageFuncs parses the Go files of internal/formats/<dir>, the test files when tests is set and the others when not, and
// returns their declarations of a function.
func packageFuncs(t *testing.T, dir string, tests bool) []*ast.FuncDecl {
	t.Helper()
	var funcs []*ast.FuncDecl
	for _, f := range parseDir(t, dir, tests) {
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok {
				funcs = append(funcs, fn)
			}
		}
	}
	return funcs
}

// parseDir parses the Go files directly in internal/formats/<dir>, the test files when tests is set and the others when not.
func parseDir(t *testing.T, dir string, tests bool) []*ast.File {
	t.Helper()
	names, err := filepath.Glob(filepath.Join("..", dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") != tests {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	return files
}

// calls reports whether the body of fn calls a method or a function of the package by the name sel (x.sel(...)).
func calls(fn *ast.FuncDecl, sel string) bool {
	found := false
	ast.Inspect(fn, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			if s, ok := c.Fun.(*ast.SelectorExpr); ok && s.Sel.Name == sel {
				found = true
			}
		}
		return !found
	})
	return found
}

// TestR_ARCH_010_EveryFormatPackageIsRegistered: a package directly under internal/formats with a type that embeds formats.Base is a
// format (step 2 of How to add a format), and internal/formats/all registers it under the package's name (step 4). The registry cannot
// name a package it does not know, so this test reads the directories: a format that all.go does not register fails here instead of
// failing nothing.
func TestR_ARCH_010_EveryFormatPackageIsRegistered(t *testing.T) {
	entries, err := os.ReadDir("..")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, e := range entries {
		if !e.IsDir() || !embedsBase(parseDir(t, e.Name(), false)) {
			continue
		}
		found[e.Name()] = true
		if _, ok := formats.Lookup(e.Name()); !ok {
			t.Errorf("internal/formats/%s holds a format (a type embeds formats.Base) that no formats.Register of internal/formats/all/all.go registers under the ID %s", e.Name(), e.Name())
		}
	}
	for _, f := range formats.List() {
		if id := string(f.Descriptor().ID); !found[id] {
			t.Errorf("the format %s is registered and internal/formats/%s has no type that embeds formats.Base: a format's package is internal/formats/<id>", id, id)
		}
	}
}

// embedsBase reports whether a struct type of the files embeds formats.Base.
func embedsBase(files []*ast.File) bool {
	for _, f := range files {
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != token.TYPE {
				continue
			}
			for _, s := range g.Specs {
				st, ok := s.(*ast.TypeSpec).Type.(*ast.StructType)
				if !ok {
					continue
				}
				for _, field := range st.Fields.List {
					if sel, ok := field.Type.(*ast.SelectorExpr); ok && len(field.Names) == 0 && sel.Sel.Name == "Base" {
						if x, ok := sel.X.(*ast.Ident); ok && x.Name == "formats" {
							return true
						}
					}
				}
			}
		}
	}
	return false
}

// TestR_REPO_065_EveryRemoteFormatTestsItsProbes: a format with the class remote has a unit test of its probes, whose handlers tell the
// host (Host.Remote().Probed) what one request names, named TestR_REPO_065_WhatAProbeOf<…>Is; with the class virtual as well, one of
// its probes through a virtual repository, TestR_REPO_065_WhatAProbeOf<…>IsThroughAVirtualRepository (step 2 of How to add a format).
// TestR_REPO_065_EveryFormatDeclaresItsProbes holds the declaration; only the format's own test shows that its handlers call Probed.
// A format without the class remote has no probes and owes neither.
func TestR_REPO_065_EveryRemoteFormatTestsItsProbes(t *testing.T) {
	const prefix, virtual = "TestR_REPO_065_WhatAProbeOf", "ThroughAVirtualRepository"
	for _, f := range formats.List() {
		d := f.Descriptor()
		if !d.Supports(formats.Remote) {
			continue
		}
		var remoteTest, virtualTest bool
		for _, fn := range packageFuncs(t, string(d.ID), true) {
			name, ok := strings.CutPrefix(fn.Name.Name, prefix)
			if !ok || fn.Recv != nil {
				continue
			}
			if strings.HasSuffix(name, virtual) {
				virtualTest = true
			} else {
				remoteTest = true
			}
		}
		if !remoteTest {
			t.Errorf("%s has the class remote and no unit test of its probes: write %s<Format>Is in internal/formats/%s/probe_test.go, with formattest.MemRemote, whose ProbesSeen lists what the handlers told (R-REPO-065)", d.ID, prefix, d.ID)
		}
		if d.Supports(formats.Virtual) && !virtualTest {
			t.Errorf("%s has the classes remote and virtual and no unit test of its probes through a virtual repository: write %s<Format>Is%s in internal/formats/%s/probe_test.go, whose ProbedOnSeen names the repository told (R-REPO-065, Q-REPO-367)", d.ID, prefix, virtual, d.ID)
		}
	}
}

// TestR_STOR_038_EveryCleanupProtectorHasItsUnitTest: a format that implements formats.CleanupProtector has a unit test that runs the
// kit's case formattest.CheckCleanupProtector (step 2 of How to add a format): the versions it keeps from every cleanup rule are read
// from its own rows, which no kit check seeds, and its answer for a page of packages must be the union of each package's (Q-STOR-829).
// A format without a protector owes none.
func TestR_STOR_038_EveryCleanupProtectorHasItsUnitTest(t *testing.T) {
	for _, f := range formats.List() {
		d := f.Descriptor()
		if formats.CapabilitiesOf(f).CleanupProtector == nil {
			continue
		}
		tested := false
		for _, fn := range packageFuncs(t, string(d.ID), true) {
			if strings.HasPrefix(fn.Name.Name, "Test") && fn.Recv == nil && calls(fn, "CheckCleanupProtector") {
				tested = true
				break
			}
		}
		if !tested {
			t.Errorf("%s implements formats.CleanupProtector and no test of internal/formats/%s calls formattest.CheckCleanupProtector: write its unit test in internal/formats/%s/cleanup_test.go (R-STOR-038)", d.ID, d.ID, d.ID)
		}
	}
}

// TestR_UI_221_TheFormatsWhosePackagesCodeIsNotReadYet: a format's fixture says what its packages run on the machine that installs them, or
// why they run nothing (kit check 11). The formats whose packages run code Quader does not read yet say so there, and are exactly these: one
// that reads it leaves the list, and no other joins it.
func TestR_UI_221_TheFormatsWhosePackagesCodeIsNotReadYet(t *testing.T) {
	want := []string{"apk", "cargo", "conda", "rpm", "rubygems"}
	var got []string
	for _, f := range formats.List() {
		id := string(f.Descriptor().ID)
		for _, file := range parseDir(t, id, true) {
			ast.Inspect(file, func(n ast.Node) bool {
				kv, ok := n.(*ast.KeyValueExpr)
				if !ok {
					return true
				}
				key, isKey := kv.Key.(*ast.Ident)
				value, isText := kv.Value.(*ast.BasicLit)
				if isKey && isText && key.Name == "RunsNothing" && strings.HasPrefix(value.Value, `"not read yet`) {
					got = append(got, id)
				}
				return true
			})
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("the fixtures of %v say that what their packages run is not read yet, want %v", got, want)
	}
}
