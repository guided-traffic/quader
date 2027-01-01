package v1

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
)

// TestR_STOR_019_EveryCodeACopierRefusesWithIsInTheAPIsList holds the API's list of a copy's per-item codes (CopyCode, Q-UI-2090) to
// the code: every code a format's copier names in its copy.go, or in a function of its package that copy.go calls (three calls deep),
// and every code constant of the item store's copy, is an entry of the enum. The copy dialog has a sentence for each entry (its
// Record over the generated type), so a copier's new code fails here until it is listed, and the web build until it is said. A code of
// the kind internal ends the copy with a 500 and is no item's, nor is server_busy, a replica without memory for a copier's work, which
// ends it with a 503 (items.Store.copied refuses a unit for neither kind). A code another package returns (an npm name's npm_invalid_name) is
// listed by hand. Source files only, milliseconds.
func TestR_STOR_019_EveryCodeACopierRefusesWithIsInTheAPIsList(t *testing.T) {
	listed := schemaEnum(t, "CopyCode")
	values := errsCodeValues(t)
	var want []string
	add := func(code, where string) {
		if code == errs.CodeInternal || code == errs.CodeServerBusy || code == "" {
			return
		}
		if !slices.Contains(listed, code) {
			t.Errorf("%s names the code %q, which CopyCode of api/openapi.yaml does not list (and the copy dialog cannot say)", where, code)
		}
		want = append(want, code)
	}
	copiers, err := filepath.Glob(filepath.Join("..", "..", "formats", "*", "copy.go"))
	if err != nil || len(copiers) < 10 {
		t.Fatalf("the copiers: %v %v", copiers, err)
	}
	for _, file := range copiers {
		for _, name := range reachedCodes(t, file) {
			v, ok := values[name]
			if !ok {
				t.Errorf("%s names errs.%s, which internal/errs does not declare as a string", file, name)
				continue
			}
			add(v, file)
		}
	}
	for _, v := range itemsCopyCodes(t) {
		add(v, "internal/items/copy.go")
	}
	// The host's refusal of a version whose remote marked a file, before any copier runs, and a copier's own check of a file (Q-STOR-2210).
	add(errs.CodeUploadWouldBeRefused, "internal/formathost/copy.go")
	// The ownership check a copied version runs through, as a publish does (R-AUTHZ-018): its two refusals of a version's package.
	for _, v := range []string{errs.CodePackageOwnedByOtherOwner, errs.CodeNameReserved} {
		add(v, "internal/authz (a copied version's ownership check)")
	}
	// What the source's gates answer a copy (files.sourceGates, Q-STOR-865): the codes of the serve decision's Hold, and those a format's
	// serve check refuses a stored file with.
	for _, dir := range []string{filepath.Join("..", "..", "signatures", "gate", "serve.go"), filepath.Join("..", "..", "files", "copy_source.go")} {
		for _, name := range fileCodes(t, dir) {
			add(values[name], dir)
		}
	}
	for _, v := range []string{errs.CodeOCIManifestUnknown, errs.CodeGoNotVerified, errs.CodeUnavailable, errs.CodeTooLarge, errs.CodeQuotaExceeded, errs.CodeNotAdmitted} {
		add(v, "a serve check, or internal/files/copy.go")
	}
	// NuGet's copier holds a remote's version to the rules of a push: the ID's (package id), the .nuspec's (package nuspec) and a dependency's
	// range (package version).
	for _, v := range []string{errs.CodeNuGetInvalidID, errs.CodeNuGetInvalidPackage, errs.CodeNuGetInvalidVersionRange} {
		add(v, "internal/formats/nuget/id, nuspec or version")
	}
	if len(want) < 20 {
		t.Fatalf("only %d codes found: the scan reads nothing", len(want))
	}
}

// TestR_STOR_019_EveryNoteOfACopierIsInTheAPIsList holds the API's list of what is said of a version a copy took (CopyNoteCode,
// formats/go.md Q-GO-16941) to the constants note… of the formats' copy.go and the shadowing check's note, in both directions. Source files only, milliseconds.
func TestR_STOR_019_EveryNoteOfACopierIsInTheAPIsList(t *testing.T) {
	copiers, err := filepath.Glob(filepath.Join("..", "..", "formats", "*", "copy.go"))
	if err != nil {
		t.Fatal(err)
	}
	said := []string{items.NoteShadowsRemote}
	for _, file := range copiers {
		said = append(said, stringConstants(t, file, "note")...)
	}
	listed := schemaEnum(t, "CopyNoteCode")
	slices.Sort(said)
	slices.Sort(listed)
	if !slices.Equal(said, listed) {
		t.Errorf("the copiers say %q, CopyNoteCode of api/openapi.yaml lists %q", said, listed)
	}
}

// schemaEnum is the enum of a schema of the embedded document.
func schemaEnum(t *testing.T, name string) []string {
	t.Helper()
	var doc struct {
		Components struct {
			Schemas map[string]struct {
				Enum []string `yaml:"enum"`
			} `yaml:"schemas"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal(EmbeddedYAML(), &doc); err != nil {
		t.Fatal(err)
	}
	enum := doc.Components.Schemas[name].Enum
	if len(enum) == 0 {
		t.Fatalf("api/openapi.yaml has no enum %s", name)
	}
	return enum
}

// errsCodeValues are the string constants of internal/errs by name.
func errsCodeValues(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	files, err := filepath.Glob(filepath.Join("..", "..", "errs", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		f := parseGo(t, file)
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != token.CONST {
				continue
			}
			for _, sp := range g.Specs {
				vs := sp.(*ast.ValueSpec)
				for i, n := range vs.Names {
					if i >= len(vs.Values) {
						continue
					}
					if lit, ok := vs.Values[i].(*ast.BasicLit); ok && lit.Kind == token.STRING {
						v, _ := strconv.Unquote(lit.Value)
						out[n.Name] = v
					}
				}
			}
		}
	}
	return out
}

// reachedCodes are the names of the errs.Code… constants the functions of file name, and the functions of the same package they call
// down to three calls deep, name: directly, or through a constant of the package whose value is one (Terraform's CodeVersionDeleted).
func reachedCodes(t *testing.T, file string) []string {
	t.Helper()
	bodies := map[string][]*ast.BlockStmt{}
	aliases := map[string]string{}
	pkgFiles, err := filepath.Glob(filepath.Join(filepath.Dir(file), "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	var start []string
	for _, pf := range pkgFiles {
		if strings.HasSuffix(pf, "_test.go") {
			continue
		}
		for _, d := range parseGo(t, pf).Decls {
			if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.CONST {
				for _, sp := range g.Specs {
					vs := sp.(*ast.ValueSpec)
					for i, n := range vs.Names {
						if i >= len(vs.Values) {
							continue
						}
						if sel, ok := vs.Values[i].(*ast.SelectorExpr); ok {
							if id, ok := sel.X.(*ast.Ident); ok && id.Name == "errs" && strings.HasPrefix(sel.Sel.Name, "Code") {
								aliases[n.Name] = sel.Sel.Name
							}
						}
					}
				}
				continue
			}
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			bodies[fd.Name.Name] = append(bodies[fd.Name.Name], fd.Body)
			if pf == file {
				start = append(start, fd.Name.Name)
			}
		}
	}
	seen := map[string]bool{}
	var codes []string
	var walk func(name string, depth int)
	walk = func(name string, depth int) {
		if seen[name] {
			return
		}
		seen[name] = true
		for _, b := range bodies[name] {
			ast.Inspect(b, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.SelectorExpr:
					if id, ok := x.X.(*ast.Ident); ok && id.Name == "errs" && strings.HasPrefix(x.Sel.Name, "Code") && !slices.Contains(codes, x.Sel.Name) {
						codes = append(codes, x.Sel.Name)
					}
				case *ast.Ident:
					if c, ok := aliases[x.Name]; ok && !slices.Contains(codes, c) {
						codes = append(codes, c)
					}
				case *ast.CallExpr:
					if sel, ok := x.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "UploadWouldBeRefused" {
						// The code of an upload's refusal, which the copy's own code words (untrusted.UploadWouldBeRefused).
						return false
					}
					callee := ""
					switch fn := x.Fun.(type) {
					case *ast.Ident:
						callee = fn.Name
					case *ast.SelectorExpr:
						callee = fn.Sel.Name
					}
					if callee == "listedFiles" {
						// An upstream's list that does not read counts as none to Conan's copy: its refusal is no item's (Q-CONAN-10500).
						return false
					}
					if _, ok := bodies[callee]; ok && depth < 3 {
						walk(callee, depth+1)
					}
				}
				return true
			})
		}
	}
	for _, name := range start {
		walk(name, 0)
	}
	return codes
}

// fileCodes are the names of the errs.Code… constants the file names.
func fileCodes(t *testing.T, file string) []string {
	t.Helper()
	var out []string
	ast.Inspect(parseGo(t, file), func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && strings.HasPrefix(sel.Sel.Name, "Code") {
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == "errs" {
				out = append(out, sel.Sel.Name)
			}
		}
		return true
	})
	return out
}

// itemsCopyCodes are the values of the item store's code constants of a copy (CopyExists and its neighbours).
func itemsCopyCodes(t *testing.T) []string {
	t.Helper()
	return slices.DeleteFunc(stringConstants(t, filepath.Join("..", "..", "items", "copy.go"), "Copy"), func(v string) bool { return strings.Contains(v, "-") })
}

// stringConstants are the values of the file's string constants whose name starts with prefix.
func stringConstants(t *testing.T, file, prefix string) []string {
	t.Helper()
	var out []string
	for _, d := range parseGo(t, file).Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.CONST {
			continue
		}
		for _, sp := range g.Specs {
			vs := sp.(*ast.ValueSpec)
			for i, n := range vs.Names {
				if !strings.HasPrefix(n.Name, prefix) || i >= len(vs.Values) {
					continue
				}
				if lit, ok := vs.Values[i].(*ast.BasicLit); ok && lit.Kind == token.STRING {
					v, _ := strconv.Unquote(lit.Value)
					out = append(out, v)
				}
			}
		}
	}
	return out
}

func parseGo(t *testing.T, file string) *ast.File {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	return f
}
