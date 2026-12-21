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
	"slices"
	"strconv"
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

// TestR_API_009_EveryFieldRefusalIsMadeByItsConstructor is the census of Q-ARCH-1499: outside package errs and outside tests, no
// site writes one of the field codes a screen words (required, not_one_of, out_of_range, duplicate, invalid_value) as a string of
// its own, and none makes a Reason or a Unit; the refusal is made by errs.Required, NotOneOf, Between, AtMost, AtLeast, Duplicate or
// InvalidValue, whose members the screens word, so a new refusal the web cannot word does not compile or fails here. About 2 s over
// the source files of internal and cmd.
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
			if err != nil || !mayHoldFieldSite(src) {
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
	if sites < 250 {
		t.Errorf("R-API-009 the census found %d calls of the constructors, want the code's (304 on 2026-12-21): is the walk reading the code?", sites)
	}
}

// fieldCodeLiterals are the codes no site outside errs writes as a string of its own. invalid_value and not_one_of are refused
// anywhere; the other three are words of their own elsewhere too (a log key, a keyword, a mode), so they are refused where a code
// stands: the member Code of a literal, an argument of a call, a value assigned or declared.
var fieldCodeLiterals = map[string]bool{
	strconv.Quote(FieldInvalid): true, strconv.Quote(FieldNotOneOf): true,
	strconv.Quote(FieldRequired): false, strconv.Quote(FieldOutOfRange): false, strconv.Quote(FieldDuplicate): false,
}

// codeWordElsewhere are the untyped declarations that hold one of the words for another meaning: a reason of the exposure check,
// which is no field code. A declaration of a type of its own (the reason of a refused token exchange) is a word of that type's list.
var codeWordElsewhere = map[string]bool{"ExposureOutOfRange": true}

// logCalls are the methods whose arguments are a message and key-value pairs, where a word is a key and no code.
var logCalls = map[string]bool{"Debug": true, "Info": true, "Warn": true, "Error": true, "Log": true, "With": true}

// constructors are the functions of fields.go that make a field refusal.
var constructors = map[string]bool{
	"Required": true, "NotOneOf": true, "Between": true, "AtMost": true, "AtLeast": true, "Duplicate": true, "InvalidValue": true,
}

// fieldSites counts the calls of the constructors in one file and lists every site that writes a field code or makes a Reason or a
// Unit of its own.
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
	n := 0
	var bad []string
	report := func(node ast.Node, what string) {
		bad = append(bad, fset.Position(node.Pos()).String()+" "+what)
	}
	isCode := func(e ast.Expr) bool {
		lit, ok := e.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return false
		}
		_, ok = fieldCodeLiterals[lit.Value]
		return ok
	}
	allowed := map[ast.Node]bool{}
	ast.Inspect(f, func(node ast.Node) bool {
		switch x := node.(type) {
		case *ast.ValueSpec:
			for i, v := range x.Values {
				if isCode(v) && i < len(x.Names) && !codeWordElsewhere[x.Names[i].Name] && !typedOtherThanString(x.Type) {
					report(v, "declares the field code "+v.(*ast.BasicLit).Value+": refuse with the constructor of errs")
				}
				allowed[v] = true
			}
		case *ast.KeyValueExpr:
			if k, ok := x.Key.(*ast.Ident); ok && k.Name == "Code" && isCode(x.Value) {
				report(x.Value, "writes the field code "+x.Value.(*ast.BasicLit).Value+": refuse with the constructor of errs")
			}
			allowed[x.Value] = true
		case *ast.AssignStmt:
			for _, v := range x.Rhs {
				if isCode(v) {
					report(v, "assigns the field code "+v.(*ast.BasicLit).Value+": refuse with the constructor of errs")
				}
				allowed[v] = true
			}
		case *ast.CallExpr:
			sel, _ := x.Fun.(*ast.SelectorExpr)
			if sel != nil && errsName != "" {
				if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == errsName && constructors[sel.Sel.Name] {
					n++
				}
			}
			if id, ok := x.Fun.(*ast.Ident); ok && id.Name == "delete" {
				return true
			}
			if sel != nil && logCalls[sel.Sel.Name] {
				return true
			}
			for i, a := range x.Args {
				// A code stands between a pointer and a detail; a word first or last is a key or a value of another call.
				strict := fieldCodeLiterals[litValue(a)]
				if isCode(a) && (strict || (i > 0 && i < len(x.Args)-1)) {
					report(a, "passes the field code "+a.(*ast.BasicLit).Value+": refuse with the constructor of errs")
					allowed[a] = true
				}
			}
		case *ast.CompositeLit:
			if sel, ok := x.Type.(*ast.SelectorExpr); ok && errsName != "" {
				if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == errsName && (sel.Sel.Name == "Reason" || sel.Sel.Name == "Unit") {
					report(x, "makes an errs."+sel.Sel.Name+" of its own: name one of the list in fields.go, or add it there")
				}
			}
		case *ast.BasicLit:
			if strict, ok := fieldCodeLiterals[x.Value]; ok && strict && !allowed[x] {
				report(x, "writes the field code "+x.Value+": refuse with the constructor of errs")
			}
		}
		return true
	})
	slices.Sort(bad)
	return n, slices.Compact(bad)
}

// litValue is the source text of a literal, "" for any other expression.
func litValue(e ast.Expr) string {
	if lit, ok := e.(*ast.BasicLit); ok {
		return lit.Value
	}
	return ""
}

// mayHoldFieldSite reports whether a file names package errs or one of the codes, the files the census parses.
func mayHoldFieldSite(src []byte) bool {
	if bytes.Contains(src, []byte("errs.")) {
		return true
	}
	for code := range fieldCodeLiterals {
		if bytes.Contains(src, []byte(code)) {
			return true
		}
	}
	return false
}

// typedOtherThanString reports whether a declaration names a type other than string: a word of another closed list.
func typedOtherThanString(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return e != nil && (!ok || id.Name != "string")
}
