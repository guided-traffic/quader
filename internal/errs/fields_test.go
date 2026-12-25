package errs

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestR_API_009_AFieldErrorCarriesWhatAScreenWordsIt: each constructor of fields.go answers its code with the members a screen
// words the refusal from (Q-ARCH-1499), and an English detail for a client; the members of another code stay absent on the wire.
func TestR_API_009_AFieldErrorCarriesWhatAScreenWordsIt(t *testing.T) {
	type wire map[string]any
	for _, c := range []struct {
		name string
		f    FieldError
		want wire
	}{
		{"required", Required("/name", ""), wire{"pointer": "/name", "code": "required", "detail": "is required"}},
		{"not_one_of", NotOneOf("/mode", "normal", "read_only"), wire{
			"pointer": "/mode", "code": "not_one_of", "detail": `must be one of "normal", "read_only"`, "allowed": []any{"normal", "read_only"},
		}},
		{"between", Between("/limit", 0, 10, UnitSeconds), wire{
			"pointer": "/limit", "code": "out_of_range", "detail": "must be 0 to 10 seconds", "min": 0.0, "max": 10.0, "unit": "seconds",
		}},
		{"at most", AtMost("/note", 1000, UnitCharacters), wire{
			"pointer": "/note", "code": "out_of_range", "detail": "must be at most 1000 characters", "max": 1000.0, "unit": "characters",
		}},
		{"at least", AtLeast("/quota", 1048576, UnitBytes), wire{
			"pointer": "/quota", "code": "out_of_range", "detail": "must be at least 1048576 bytes", "min": 1048576.0, "unit": "bytes",
		}},
		{"a number", Between("/priority", 1, 9, UnitNumber), wire{
			"pointer": "/priority", "code": "out_of_range", "detail": "must be 1 to 9", "min": 1.0, "max": 9.0, "unit": "number",
		}},
		{"duplicate", Duplicate("/hosts/1", "listed twice"), wire{"pointer": "/hosts/1", "code": "duplicate", "detail": "listed twice"}},
		{"invalid_value", InvalidValue("/url", ReasonURL, "is an absolute URL"), wire{
			"pointer": "/url", "code": "invalid_value", "detail": "is an absolute URL", "reason": "url",
		}},
		{"naming", InvalidValue("/rpm/upstreamKeys", ReasonExpired, "has expired").Naming([]string{"Vendor 2020", "Vendor 2022"}), wire{
			"pointer": "/rpm/upstreamKeys", "code": "invalid_value", "detail": "has expired", "reason": "expired", "names": []any{"Vendor 2020", "Vendor 2022"},
		}},
		{"saying", AtMost("/files", 32, UnitEntries).Saying("A file has at most 32 coordinates.").WithPointer("/coordinates"), wire{
			"pointer": "/coordinates", "code": "out_of_range", "detail": "A file has at most 32 coordinates.", "max": 32.0, "unit": "entries",
		}},
	} {
		b, err := json.Marshal(c.f)
		if err != nil {
			t.Fatal(err)
		}
		var got wire
		if err := json.Unmarshal(b, &got); err != nil {
			t.Fatal(err)
		}
		gb, _ := json.Marshal(got)
		wb, _ := json.Marshal(c.want)
		if !bytes.Equal(gb, wb) {
			t.Errorf("R-API-009 %s: %s, want %s", c.name, gb, wb)
		}
	}
}

// TestR_API_009_TheReasonsAndUnitsAreListedOnce: every reason and unit fields.go declares is listed once by Reasons and Units, with a
// key of its own, and found again by its key; a key nobody declared is not found.
func TestR_API_009_TheReasonsAndUnitsAreListedOnce(t *testing.T) {
	declared := declaredLiterals(t, "fields.go")
	seen := map[string]bool{}
	for _, r := range Reasons() {
		if r.key == "" || seen[r.key] {
			t.Errorf("R-API-009 Reasons lists %q twice or empty", r.key)
		}
		seen[r.key] = true
		if got, ok := ReasonOf(r.key); !ok || got != r {
			t.Errorf("R-API-009 ReasonOf(%q) = %v, %t", r.key, got, ok)
		}
	}
	if declared["Reason"] != len(Reasons()) {
		t.Errorf("R-API-009 fields.go declares %d reasons and Reasons lists %d", declared["Reason"], len(Reasons()))
	}
	seen = map[string]bool{}
	for _, u := range Units() {
		if u.name == "" || seen[u.name] {
			t.Errorf("R-API-009 Units lists %q twice or empty", u.name)
		}
		seen[u.name] = true
		if got, ok := UnitOf(u.name); !ok || got != u {
			t.Errorf("R-API-009 UnitOf(%q) = %v, %t", u.name, got, ok)
		}
	}
	if declared["Unit"] != len(Units()) {
		t.Errorf("R-API-009 fields.go declares %d units and Units lists %d", declared["Unit"], len(Units()))
	}
	if _, ok := ReasonOf("a_reason_of_nobody"); ok {
		t.Error("R-API-009 ReasonOf found a key that is not in the list")
	}
	if _, ok := UnitOf("furlongs"); ok {
		t.Error("R-API-009 UnitOf found a unit that is not in the list")
	}
}

// declaredLiterals counts the package-level variables of file whose value is a composite literal, by the literal's type.
func declaredLiterals(t *testing.T, file string) map[string]int {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int{}
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.VAR {
			continue
		}
		for _, s := range g.Specs {
			for _, v := range s.(*ast.ValueSpec).Values {
				if cl, ok := v.(*ast.CompositeLit); ok {
					if id, ok := cl.Type.(*ast.Ident); ok {
						out[id.Name]++
					}
				}
			}
		}
	}
	return out
}

// TestR_API_009_EveryFieldRefusalIsMadeByItsConstructor is the census of Q-ARCH-1499. The compiler holds most of it: a field code, a
// reason and a unit are types of fields.go whose values only errs makes, so a refusal names one of the five codes, and a reason or a
// unit of the lists the screens word (field-words.ts is typed over them). What the compiler cannot see is an entry written as a literal
// of its own, which could leave out the member a screen words it from (an invalid_value without its reason), or a zero code, reason or
// unit used as a value. So outside package errs and outside tests: no errs.FieldError literal with members, whether written with its
// type or inside a list or a map of entries; no errs.FieldCode, errs.Reason or errs.Unit literal but an empty one compared against.
// The refusal is made by errs.Required, NotOneOf, Between, AtMost, AtLeast, Duplicate, InvalidValue or Refused. About 2 s over the
// source files of internal and cmd.
func TestR_API_009_EveryFieldRefusalIsMadeByItsConstructor(t *testing.T) {
	sites := 0
	for _, root := range []string{"..", "../../cmd"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "testdata" || d.Name() == "node_modules" || path == "../errs" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil || !bytes.Contains(src, []byte("errs.")) {
				return err
			}
			n, bad := fieldSites(t, path, src)
			sites += n
			for _, b := range bad {
				t.Errorf("R-API-009 %s: %s", path, b)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if sites < 500 {
		t.Errorf("R-API-009 the census found %d calls of the constructors, want the code's (597 on 2026-12-22): is the walk reading the code?", sites)
	}
}

// TestR_API_009_TheCensusRefusesAnEntryOfItsOwn: the census finds each shape that would bypass the constructors in a file of its own,
// and takes the zero value compared against. Microseconds.
func TestR_API_009_TheCensusRefusesAnEntryOfItsOwn(t *testing.T) {
	src := []byte(`package x

import "github.com/guided-traffic/quader/internal/errs"

func f(r errs.Reason) []errs.FieldError {
	_ = errs.FieldError{Pointer: "/a", Code: errs.FieldInvalid}
	_ = map[string]errs.FieldError{"a": {Pointer: "/a"}}
	_ = errs.Reason{}
	_ = r == errs.Reason{}
	_ = errs.FieldError{}
	return []errs.FieldError{{Pointer: "/b"}, errs.Required("/c", "")}
}
`)
	n, bad := fieldSites(t, "x.go", src)
	if n != 1 || len(bad) != 4 {
		t.Fatalf("R-API-009 %d constructors, refusals %q; want 1 and 4", n, bad)
	}
	for i, want := range []string{"x.go:11:27 writes", "x.go:6:6 writes", "x.go:7:38 writes", "x.go:8:6 makes"} {
		if !strings.HasPrefix(bad[i], want) {
			t.Errorf("R-API-009 refusal %d = %q, want %q", i, bad[i], want)
		}
	}
}

// constructors are the functions of fields.go that make a field refusal.
var constructors = map[string]bool{
	"Required": true, "NotOneOf": true, "Between": true, "AtMost": true, "AtLeast": true, "Duplicate": true, "InvalidValue": true,
	"Refused": true,
}

// wordTypes are the types of fields.go whose values a screen words: made in fields.go only.
var wordTypes = map[string]bool{"FieldCode": true, "Reason": true, "Unit": true}

// fieldSites counts the calls of the constructors in one file and lists every entry written as a literal and every code, reason or
// unit made outside fields.go.
func fieldSites(t *testing.T, path string, src []byte) (int, []string) {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, 0)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	errsName := ""
	for _, imp := range f.Imports {
		if strings.Trim(imp.Path.Value, `"`) == "github.com/guided-traffic/quader/internal/errs" {
			errsName = "errs"
			if imp.Name != nil {
				errsName = imp.Name.Name
			}
		}
	}
	if errsName == "" {
		return 0, nil
	}
	ofErrs := func(e ast.Expr) string {
		if st, ok := e.(*ast.StarExpr); ok {
			e = st.X
		}
		if sel, ok := e.(*ast.SelectorExpr); ok {
			if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == errsName {
				return sel.Sel.Name
			}
		}
		return ""
	}
	n := 0
	var bad []string
	report := func(node ast.Node, what string) {
		bad = append(bad, fset.Position(node.Pos()).String()+" "+what)
	}
	compared := map[ast.Expr]bool{}
	ast.Inspect(f, func(node ast.Node) bool {
		if b, ok := node.(*ast.BinaryExpr); ok && (b.Op == token.EQL || b.Op == token.NEQ) {
			compared[unparen(b.X)], compared[unparen(b.Y)] = true, true
		}
		return true
	})
	ast.Inspect(f, func(node ast.Node) bool {
		switch x := node.(type) {
		case *ast.CallExpr:
			if sel, ok := x.Fun.(*ast.SelectorExpr); ok && ofErrs(sel) != "" && constructors[sel.Sel.Name] {
				n++
			}
		case *ast.CompositeLit:
			name := ofErrs(x.Type)
			switch {
			case name == "FieldError" && len(x.Elts) > 0:
				report(x, "writes an errs.FieldError of its own: refuse with a constructor of errs")
			case wordTypes[name] && (len(x.Elts) > 0 || !compared[x]):
				report(x, "makes an errs."+name+" of its own: name one of the list in fields.go, or add it there")
			}
			var elt ast.Expr
			switch tt := x.Type.(type) {
			case *ast.ArrayType:
				elt = tt.Elt
			case *ast.MapType:
				elt = tt.Value
			}
			if elt != nil && ofErrs(elt) == "FieldError" {
				for _, e := range x.Elts {
					if kv, ok := e.(*ast.KeyValueExpr); ok {
						e = kv.Value
					}
					if cl, ok := e.(*ast.CompositeLit); ok && cl.Type == nil && len(cl.Elts) > 0 {
						report(cl, "writes an errs.FieldError of its own: refuse with a constructor of errs")
					}
				}
			}
		}
		return true
	})
	slices.Sort(bad)
	return n, slices.Compact(bad)
}

func unparen(e ast.Expr) ast.Expr {
	for {
		p, ok := e.(*ast.ParenExpr)
		if !ok {
			return e
		}
		e = p.X
	}
}

// forwardedRefusals are the sites that refuse a member with a problem code they are handed rather than name: each forwards the
// refusal of another check, whose codes the census reads from the list named here.
var forwardedRefusals = map[string]string{
	"../ci/issuers_validate.go": "named: the issuer rules of R-CI-002, each a reason.X at a call of named, and namedMappingCodes",
	"../ci/issuers_write.go":    "fetchFailure: the classes of FetchError.code in keys_fetch.go",
	"../repository/batch.go":    "an entry refused without a member, at the entry: entryCodes, which its own test holds to the package's refusals",
}

// TestR_API_009_EveryRefusalHasTheScreensWords: a member refused with a problem code of its own (errs.Refused, the reason refused) is
// worded by the screens from that code (describeProblem of web/src/app/core/http/problem-messages*.ts), so every code a refusal names
// has a sentence there: the census reads each errs.Refused, resolves its code (a constant of errs or of its file, or a literal), and
// takes a code it cannot resolve only at the forwarders above, whose lists of codes it reads where they are written down (the issuer
// rules, the fetch classes, the mapping rules, the refusals of a batch's entry). About 2 s over the source files of internal and cmd.
func TestR_API_009_EveryRefusalHasTheScreensWords(t *testing.T) {
	errsConsts := stringConsts(t, "codes.go")
	reasons := stringConsts(t, "../ci/reason/reason.go")
	worded := screenProblemCodes(t)
	need := map[string]string{} // code -> where
	forwarded := map[string]bool{}
	for _, root := range []string{"..", "../../cmd"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "testdata" || d.Name() == "node_modules" || path == "../errs" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil || !bytes.Contains(src, []byte("errs.Refused(")) {
				return err
			}
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, path, src, 0)
			if err != nil {
				return err
			}
			own := fileStringConsts(f)
			ast.Inspect(f, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok || len(call.Args) != 3 {
					return true
				}
				if sel, ok := call.Fun.(*ast.SelectorExpr); !ok || !isIdent(sel.X, "errs") || sel.Sel.Name != "Refused" {
					return true
				}
				at := fset.Position(call.Pos()).String()
				switch a := unparen(call.Args[1]).(type) {
				case *ast.BasicLit:
					need[strings.Trim(a.Value, `"`)] = at
					return true
				case *ast.SelectorExpr:
					if v, ok := errsConsts[a.Sel.Name]; ok && isIdent(a.X, "errs") {
						need[v] = at
						return true
					}
				case *ast.Ident:
					if v, ok := own[a.Name]; ok {
						need[v] = at
						return true
					}
				}
				if _, ok := forwardedRefusals[path]; !ok {
					t.Errorf("R-API-009 %s: errs.Refused names a code the census cannot read: name a constant, or list the site as a forwarder", at)
				}
				forwarded[path] = true
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for path := range forwardedRefusals {
		if !forwarded[path] {
			t.Errorf("R-API-009 %s forwards no refusal any more: take it off forwardedRefusals", path)
		}
	}
	// The lists the forwarders take their codes from.
	for name, at := range selectorsIn(t, "../ci/mappings_validate.go", "namedMappingCodes", "errs") {
		need[errsConsts[name]] = at
	}
	for name, at := range selectorsIn(t, "../ci/issuers_validate.go", "", "reason") {
		need[reasons[name]] = at
	}
	for name, at := range selectorsIn(t, "../ci/keys_fetch.go", "code", "reason") {
		need[reasons[name]] = at
	}
	for name, at := range selectorsIn(t, "../repository/batch.go", "entryCodes", "errs") {
		need[errsConsts[name]] = at
	}
	if len(need) < 30 {
		t.Errorf("R-API-009 the census found %d codes of refusals, want the code's (36 on 2026-12-22): is the walk reading the code?", len(need))
	}
	for code, at := range need {
		if !worded[code] {
			t.Errorf("R-API-009 %s refuses a member with %q, which no case of problem-messages*.ts words", at, code)
		}
	}
}

// stringConsts are the string constants a Go file declares, by name.
func stringConsts(t *testing.T, path string) map[string]string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	return fileStringConsts(f)
}

func fileStringConsts(f *ast.File) map[string]string {
	out := map[string]string{}
	for _, decl := range f.Decls {
		g, ok := decl.(*ast.GenDecl)
		if !ok || g.Tok != token.CONST {
			continue
		}
		for _, spec := range g.Specs {
			vs := spec.(*ast.ValueSpec)
			for i, n := range vs.Names {
				if i < len(vs.Values) {
					if lit, ok := vs.Values[i].(*ast.BasicLit); ok && lit.Kind == token.STRING {
						out[n.Name] = strings.Trim(lit.Value, "`\"")
					}
				}
			}
		}
	}
	return out
}

// selectorsIn are the names pkg.X a file uses, in the function fn (every function when fn is empty), with where each stands.
func selectorsIn(t *testing.T, path, fn, pkg string) map[string]string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, decl := range f.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok || (fn != "" && fd.Name.Name != fn) {
			continue
		}
		ast.Inspect(fd, func(node ast.Node) bool {
			if call, ok := node.(*ast.CallExpr); ok && fn == "" {
				// In a file of many rules, only what is handed to named is a forwarded code.
				if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "named" && len(call.Args) == 3 {
					if sel, ok := call.Args[1].(*ast.SelectorExpr); ok && isIdent(sel.X, pkg) {
						out[sel.Sel.Name] = fset.Position(sel.Pos()).String()
					}
				}
				return true
			}
			if sel, ok := node.(*ast.SelectorExpr); ok && fn != "" && isIdent(sel.X, pkg) {
				out[sel.Sel.Name] = fset.Position(sel.Pos()).String()
			}
			return true
		})
	}
	if len(out) == 0 {
		t.Errorf("R-API-009 %s %s names no %s.X: has the list moved?", path, fn, pkg)
	}
	return out
}

// screenProblemCodes are the codes describeProblem words: the cases of web/src/app/core/http/problem-messages*.ts.
func screenProblemCodes(t *testing.T) map[string]bool {
	t.Helper()
	files, err := filepath.Glob("../../web/src/app/core/http/problem-messages*.ts")
	if err != nil || len(files) < 2 {
		t.Fatalf("the problem messages of the web: %v %v", files, err)
	}
	out := map[string]bool{}
	for _, file := range files {
		if strings.HasSuffix(file, ".spec.ts") {
			continue
		}
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range caseLabel.FindAllSubmatch(src, -1) {
			out[string(m[1])] = true
		}
	}
	return out
}

var caseLabel = regexp.MustCompile(`case '([a-z0-9_]+)':`)
