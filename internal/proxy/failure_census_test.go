package proxy

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// R-CUR-034 "Every code has its row": each code the engine or a format raises with an upstream kind has its own row in the
// classification, so that a new code never falls back to a retried upstream_error silently. Unit tier, about a second: the syntax trees
// of the packages that fetch from an upstream, outside tests, read from the repository.

// censusDirs are the packages that raise the errors of a fetch.
var censusDirs = []string{"internal/formats", "internal/proxy", "internal/formathost", "internal/hopmark", "internal/outbound"}

func TestR_CUR_034_EveryUpstreamCodeHasItsClass(t *testing.T) {
	root := filepath.Join("..", "..")
	errsConsts := stringConsts(t, filepath.Join(root, "internal", "errs"))
	found := map[string][]string{} // code -> the first sites that raise it
	dynamic := 0
	for _, dir := range censusDirs {
		err := filepath.WalkDir(filepath.Join(root, dir), func(p string, d fs.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return err
			}
			local := stringConsts(t, p)
			for _, c := range upstreamCalls(t, p) {
				code, ok := c.resolve(errsConsts, local)
				if !ok {
					dynamic++ // a code passed on (e.Code) or chosen at run time from codes that are raised elsewhere as well
					continue
				}
				found[code] = append(found[code], c.pos)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	codes := make([]string, 0, len(found))
	for code := range found {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	rows := codeRows()
	for _, code := range codes {
		if _, ok := rows[code]; !ok {
			t.Errorf("%s is raised with an upstream kind (%s) and has no row in codeRows of failure.go", code, found[code][0])
		}
	}
	// 36 codes on 2026-12-21: the census must keep finding them, or it no longer reads the sites.
	if len(codes) < 30 {
		t.Errorf("the census found %d codes (%v), fewer than the 36 raised on 2026-12-21", len(codes), codes)
	}
	t.Logf("%d codes raised with an upstream kind, %d sites with a code chosen at run time", len(codes), dynamic)
}

// upstreamCall is a call errs.E(errs.UpstreamFailed | errs.UpstreamTimeout, code, ...) and where it stands.
type upstreamCall struct {
	code ast.Expr
	pos  string
}

// resolve is the code's value: a constant of package errs, a string literal or a constant of the calling package.
func (c upstreamCall) resolve(errsConsts, local map[string]string) (string, bool) {
	switch x := c.code.(type) {
	case *ast.BasicLit:
		v, err := strconv.Unquote(x.Value)
		return v, err == nil
	case *ast.SelectorExpr:
		if id, ok := x.X.(*ast.Ident); ok && id.Name == "errs" {
			v, ok := errsConsts[x.Sel.Name]
			return v, ok
		}
	case *ast.Ident:
		v, ok := local[x.Name]
		return v, ok
	}
	return "", false
}

// upstreamCalls lists the calls of errs.E with an upstream kind in the package of dir, outside its tests.
func upstreamCalls(t *testing.T, dir string) []upstreamCall {
	t.Helper()
	var out []upstreamCall
	for _, f := range parseDir(t, dir) {
		ast.Inspect(f.file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) < 2 || !isSelector(call.Fun, "errs", "E") {
				return true
			}
			if isSelector(call.Args[0], "errs", "UpstreamFailed") || isSelector(call.Args[0], "errs", "UpstreamTimeout") {
				out = append(out, upstreamCall{code: call.Args[1], pos: f.name + ":" + strconv.Itoa(f.fset.Position(call.Pos()).Line)})
			}
			return true
		})
	}
	return out
}

// stringConsts are the string constants the package of dir declares, by name.
func stringConsts(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, f := range parseDir(t, dir) {
		for _, d := range f.file.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != token.CONST {
				continue
			}
			for _, s := range g.Specs {
				vs := s.(*ast.ValueSpec)
				for i, name := range vs.Names {
					if i >= len(vs.Values) {
						continue
					}
					if lit, ok := vs.Values[i].(*ast.BasicLit); ok && lit.Kind == token.STRING {
						if v, err := strconv.Unquote(lit.Value); err == nil {
							out[name.Name] = v
						}
					}
				}
			}
		}
	}
	return out
}

type parsedFile struct {
	file *ast.File
	fset *token.FileSet
	name string
}

// parseDir parses the Go files of dir that are no tests.
func parseDir(t *testing.T, dir string) []parsedFile {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var out []parsedFile
	for _, m := range matches {
		if strings.HasSuffix(m, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, m, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, parsedFile{file: f, fset: fset, name: filepath.ToSlash(strings.TrimPrefix(m, filepath.Join("..", "..")+string(filepath.Separator)))})
	}
	return out
}

func isSelector(e ast.Expr, pkg, name string) bool {
	s, ok := e.(*ast.SelectorExpr)
	if !ok || s.Sel.Name != name {
		return false
	}
	id, ok := s.X.(*ast.Ident)
	return ok && id.Name == pkg
}
