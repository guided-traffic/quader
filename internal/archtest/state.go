package archtest

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/tools/go/packages"
)

// statePackages lists the packages where a package-level variable of map, slice,
// pointer or sync.Map type is permitted (R-ARCH-032): the caches, the
// cluster state and the key families of its Valkey client (internal/cluster/kv),
// the observability primitives, and the registries that are
// filled once at start-up and frozen: formats, jobs, errs, secrets, the
// revision registry of meta, the table registry of backup, the event
// registry of audit and the format catalog. The match is the exact package, never its subtree: a subpackage such as internal/meta/postgres
// or a format package has to earn its own row.
func statePackages() []string {
	return []string{
		"internal/cache", "internal/cluster", "internal/cluster/kv", "internal/observability",
		"internal/formats", "internal/formats/catalog", "internal/jobs", "internal/errs", "internal/secrets",
		"internal/meta", "internal/backup/tables", "internal/backup/fixup", "internal/journal", "internal/audit",
	}
}

// stateExempt reports whether the package at rel may hold such variables. Tooling
// and tests are not part of a replica's request path and are exempt as trees; so
// is the test support internal/api/v1/apitest, which no production package imports
// and whose parse of the API document is shared per test process (Q-ARCH-580).
func stateExempt(r string) bool {
	for _, p := range statePackages() {
		if r == p {
			return true
		}
	}
	return underAny(r, []string{"internal/archtest", "internal/tools", "internal/api/v1/apitest", "test", "tools", "perf", "web", "deploy", "hack"})
}

// LoadTyped loads every package of the module in dir with syntax and type
// information, for the checks that need real types.
//
// The dependencies (the standard library and the modules of go.sum) are type-checked from their sources too, without the bodies
// of their functions, which no check reads. Their types from export data would have `go list -export` compile every package of
// the graph, the module's own included, which a test process without a build cache (CI's unit job) pays with minutes of CPU.
func LoadTyped(dir string) ([]*packages.Package, error) {
	deps, err := dependencySources(dir)
	if err != nil {
		return nil, err
	}
	cfg := &packages.Config{
		Dir:  dir,
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo | packages.NeedImports | packages.NeedModule | packages.NeedDeps,
		Fset: loadFset,
		ParseFile: func(fset *token.FileSet, filename string, src []byte) (*ast.File, error) {
			if !underAnyDir(filename, deps) {
				// The loader's own mode for the packages a check reads.
				return parser.ParseFile(fset, filename, src, parser.AllErrors|parser.ParseComments)
			}
			return parseDependency(fset, filename, src)
		},
	}
	pkgs, err := packages.Load(cfg, "./...")
	if err != nil {
		return nil, err
	}
	var bad []string
	for _, p := range pkgs {
		for _, e := range p.Errors {
			bad = append(bad, e.Error())
		}
	}
	if len(bad) > 0 {
		return nil, fmt.Errorf("loading packages: %s", strings.Join(bad, "; "))
	}
	// No check reads the dependencies' syntax or the types of its expressions; what they declare stays in Types.
	packages.Visit(pkgs, nil, func(p *packages.Package) {
		if p.Module == nil || !p.Module.Main {
			p.Syntax, p.TypesInfo = nil, nil
		}
	})
	return pkgs, nil
}

// parseDependency parses a file of a dependency without the bodies of its functions, once per process.
func parseDependency(fset *token.FileSet, filename string, src []byte) (*ast.File, error) {
	if f, ok := depFiles.Load(filename); ok {
		return f.(*ast.File), nil
	}
	f, err := parseDeclarations(fset, filename, src)
	if err == nil {
		depFiles.Store(filename, f)
	}
	return f, err
}

// parseDeclarations parses a file and drops the bodies of its functions.
func parseDeclarations(fset *token.FileSet, filename string, src []byte) (*ast.File, error) {
	f, err := parser.ParseFile(fset, filename, src, parser.SkipObjectResolution)
	if f != nil {
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok {
				fd.Body = nil
			}
		}
	}
	return f, err
}

// loadFset and depFiles are what the loads of LoadTyped and LoadTests share in one process: the module's tree and each fixture module
// import much of the same standard library, and a file of a dependency parses to the same declarations each time. Every load files its
// sources in the one file set, so the positions of a kept file hold in each load that reads it; nothing changes a kept file.
var (
	loadFset = token.NewFileSet()
	depFiles sync.Map // file name to *ast.File, without the bodies of its functions
)

// dependencySources are the trees the dependencies of the module in dir are read from: GOROOT and GOMODCACHE. A file anywhere
// else keeps its function bodies, so a file of the module is never read without them.
func dependencySources(dir string) ([]string, error) {
	cmd := exec.CommandContext(context.Background(), "go", "env", "GOROOT", "GOMODCACHE")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go env: %w", err)
	}
	var dirs []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			dirs = append(dirs, filepath.Clean(line))
		}
	}
	return dirs, nil
}

func underAnyDir(file string, dirs []string) bool {
	for _, d := range dirs {
		if strings.HasPrefix(file, d+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// CheckPackageState implements R-ARCH-032: no package-level variable of map,
// slice, pointer or sync.Map type outside the allowed trees. A variable whose
// declared or inferred type is an interface (an error sentinel, an interface
// assertion) is not state of these kinds. Generated files and variables with an
// embed directive are skipped: they are not hand-written state.
func CheckPackageState(module string, pkgs []*packages.Package) []Violation {
	var out []Violation
	for _, p := range pkgs {
		r := rel(module, p.PkgPath)
		if p.Types == nil || stateExempt(r) {
			continue
		}
		for _, f := range p.Syntax {
			if isGenerated(f) {
				continue
			}
			for _, decl := range f.Decls {
				gd, ok := decl.(*ast.GenDecl)
				if !ok || gd.Tok.String() != "var" || hasEmbed(gd) {
					continue
				}
				for _, spec := range gd.Specs {
					vs := spec.(*ast.ValueSpec)
					for _, name := range vs.Names {
						if name.Name == "_" {
							continue
						}
						obj := p.TypesInfo.Defs[name]
						if obj == nil {
							continue
						}
						if kind := stateKind(obj.Type()); kind != "" {
							pos := p.Fset.Position(name.Pos())
							file := pos.Filename
							if i := strings.Index(file, r+"/"); i >= 0 {
								file = file[i:]
							}
							out = append(out, Violation{
								Rule:   "R-ARCH-032",
								From:   fmt.Sprintf("%s:%d", file, pos.Line),
								To:     name.Name,
								Detail: fmt.Sprintf("package-level variable of %s type %s; allowed only in %s", kind, obj.Type(), strings.Join(statePackages(), ", ")),
							})
						}
					}
				}
			}
		}
	}
	sortViolations(out)
	return out
}

// immutablePointees are pointer targets that are values in everything but
// syntax: a compiled regular expression is an immutable program shared by every
// goroutine, not state a request can leave behind. The exemption is exact, by
// package path and type name; every other pointer variable is still reported.
func immutablePointees() []string {
	return []string{"regexp.Regexp"}
}

// stateKind names the kind of state a type is, or returns "".
func stateKind(t types.Type) string {
	if n, ok := t.(*types.Named); ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "sync" && n.Obj().Name() == "Map" {
		return "sync.Map"
	}
	switch t.Underlying().(type) {
	case *types.Map:
		return "map"
	case *types.Slice:
		return "slice"
	case *types.Pointer:
		if n, ok := t.Underlying().(*types.Pointer).Elem().(*types.Named); ok && n.Obj().Pkg() != nil {
			full := n.Obj().Pkg().Path() + "." + n.Obj().Name()
			for _, ok := range immutablePointees() {
				if full == ok {
					return ""
				}
			}
		}
		return "pointer"
	}
	return ""
}

func isGenerated(f *ast.File) bool {
	for _, cg := range f.Comments {
		if cg.Pos() > f.Package {
			break
		}
		for _, c := range cg.List {
			if strings.HasPrefix(c.Text, "// Code generated") && strings.HasSuffix(c.Text, "DO NOT EDIT.") {
				return true
			}
		}
	}
	return false
}

func hasEmbed(gd *ast.GenDecl) bool {
	if gd.Doc == nil {
		return false
	}
	for _, c := range gd.Doc.List {
		if strings.HasPrefix(c.Text, "//go:embed") {
			return true
		}
	}
	return false
}
