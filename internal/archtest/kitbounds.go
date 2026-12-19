package archtest

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// kitBoundsRule is the requirement the check serves: the conformance kit's time bounds hold for the code as it ships (R-ARCH-028),
// which only `make test-kit-bounds` measures; the race run of `make test` stretches them fivefold (Q-ARCH-1278). A format's kit test
// the target's pattern does not select keeps only the stretched bound (Q-ARCH-1396).
const kitBoundsRule = "R-ARCH-028"

// formattestPath is the import path's tail of the conformance kit.
const formattestPath = "/internal/formats/formattest"

// KitTest is a top-level function of a test file that runs the conformance kit (formattest.Run).
type KitTest struct {
	File string // slash-separated, relative to the module's root
	Func string // the top-level function the call stands in, a closure of it included
	Test bool   // Func is a test function go test runs by its name
}

// KitTests finds every function of a test file below root that calls formattest.Run, the kit's package itself and a dot import
// included. It skips what go skips (testdata, directories beginning with "." or "_") and node_modules, and parses only the files
// that name the kit's package.
func KitTests(root string) ([]KitTest, error) {
	var out []KitTest
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if p != root && (name == "testdata" || name == "node_modules" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(p) //nolint:gosec // G304: walking the module's own source tree
		if err != nil {
			return err
		}
		if !bytes.Contains(src, []byte("formattest")) {
			return nil
		}
		r, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		found, err := kitTestsIn(filepath.ToSlash(r), src)
		out = append(out, found...)
		return err
	})
	return out, err
}

// kitTestsIn returns the top-level functions of one test file that call the kit's Run: through the name the file imports
// formattest under, or bare in the kit's own package or behind a dot import.
func kitTestsIn(file string, src []byte) ([]KitTest, error) {
	f, err := parser.ParseFile(token.NewFileSet(), file, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	qual, bare := "", f.Name.Name == "formattest"
	for _, imp := range f.Imports {
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil || !strings.HasSuffix(p, formattestPath) {
			continue
		}
		switch {
		case imp.Name == nil:
			qual = "formattest"
		case imp.Name.Name == ".":
			bare = true
		case imp.Name.Name != "_":
			qual = imp.Name.Name
		}
	}
	var out []KitTest
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Body == nil || !callsKitRun(fd.Body, qual, bare) {
			continue
		}
		out = append(out, KitTest{File: file, Func: fd.Name.Name, Test: fd.Recv == nil && isTestName(fd.Name.Name)})
	}
	return out, nil
}

// callsKitRun reports whether body calls Run of the kit, qualified by qual or, with bare, unqualified.
func callsKitRun(body ast.Node, qual string, bare bool) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || found {
			return !found
		}
		switch fn := call.Fun.(type) {
		case *ast.SelectorExpr:
			x, ok := fn.X.(*ast.Ident)
			found = ok && qual != "" && x.Name == qual && fn.Sel.Name == "Run"
		case *ast.Ident:
			found = bare && fn.Name == "Run"
		}
		return !found
	})
	return found
}

// isTestName is go test's rule for a test function's name: Test, then nothing or a rune that is not lower case.
func isTestName(name string) bool {
	rest, ok := strings.CutPrefix(name, "Test")
	if !ok {
		return false
	}
	if rest == "" {
		return true
	}
	r, _ := utf8.DecodeRuneInString(rest)
	return !unicode.IsLower(r)
}

var (
	kitBoundsRunFlag = regexp.MustCompile(`-run '([^']*)'`)
	kitBoundsPkg     = regexp.MustCompile(`(?:^|\s)(\./\S*)`)
)

// KitBoundsRun reads the go test line of the Makefile's target test-kit-bounds: the pattern of its -run flag, in single quotes and
// with make's $$ undone, and its package patterns (./dir or ./dir/...).
func KitBoundsRun(makefile []byte) (run string, pkgs []string, err error) {
	lines := strings.Split(string(makefile), "\n")
	for i, l := range lines {
		if !strings.HasPrefix(l, "test-kit-bounds:") {
			continue
		}
		for _, r := range lines[i+1:] {
			if !strings.HasPrefix(r, "\t") {
				break
			}
			if !strings.Contains(r, "go test") {
				continue
			}
			m := kitBoundsRunFlag.FindStringSubmatch(r)
			if m == nil {
				return "", nil, fmt.Errorf("the go test line of test-kit-bounds has no -run '…': %q", r)
			}
			for _, p := range kitBoundsPkg.FindAllStringSubmatch(r, -1) {
				pkgs = append(pkgs, p[1])
			}
			return strings.ReplaceAll(m[1], "$$", "$"), pkgs, nil
		}
		break
	}
	return "", nil, fmt.Errorf("the Makefile has no target test-kit-bounds with a go test line")
}

// CheckKitBounds implements Q-ARCH-1396 over the kit tests KitTests found and the -run pattern and package patterns of
// test-kit-bounds: every call of the kit stands in a test function whose name the pattern selects, in a package the target tests. A
// call from a helper is named as well, since the check cannot follow it to the test that runs it.
func CheckKitBounds(tests []KitTest, run string, pkgs []string) []Violation {
	var out []Violation
	add := func(k KitTest, detail string) {
		out = append(out, Violation{Rule: kitBoundsRule, From: k.File, To: k.Func, Detail: detail})
	}
	re, err := regexp.Compile(run)
	if err != nil || strings.Contains(run, "/") {
		return []Violation{{
			Rule: kitBoundsRule, From: "Makefile", To: "test-kit-bounds",
			Detail: fmt.Sprintf("-run %q must be one regular expression over top-level test names (a / selects subtests, and the kit's checks are subtests)", run),
		}}
	}
	for _, k := range tests {
		switch {
		case !inPackages(path.Dir(k.File), pkgs):
			add(k, fmt.Sprintf("runs the conformance kit outside the packages make test-kit-bounds tests (%s), so its time bounds are held only under the race detector", strings.Join(pkgs, " ")))
		case !k.Test:
			add(k, "calls formattest.Run but is no test function: call the kit from the format's test, whose name make test-kit-bounds selects")
		case !re.MatchString(k.Func):
			add(k, fmt.Sprintf("runs the conformance kit, but make test-kit-bounds selects -run '%s': name it so the pattern selects it, or its time bounds are held only under the race detector", run))
		}
	}
	sortViolations(out)
	return out
}

// inPackages reports whether dir, slash-separated and relative to the module's root, is one of go's package patterns ./dir or
// below one of ./dir/....
func inPackages(dir string, pkgs []string) bool {
	for _, p := range pkgs {
		p = strings.TrimPrefix(p, "./")
		if p == "..." {
			return true
		}
		if tree, ok := strings.CutSuffix(p, "/..."); ok {
			if dir == tree || strings.HasPrefix(dir, tree+"/") {
				return true
			}
		} else if dir == p {
			return true
		}
	}
	return false
}
