package errs

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestR_CUR_034_EveryBoundNamesAKeyOfTheList: every errs.WithBound of the code outside tests names a key of the closed list (Q-CUR-330):
// a declared key (errs.BoundX), or a value of type BoundKey a caller passes on (a parameter, a field), which the type keeps to a declared
// one, since a key is made in bounds.go alone; no site writes a key of its own (a BoundKey literal outside bounds.go, the zero key
// included). Every key declared there is listed by BoundKeys once, with its own key and words, and names a setting where an operator or a
// repository raises it. Every raise of upstream_item_too_large and every refusal of internal/formats/untrusted's TooLarge marks its bound or
// keeps the cause that does, and a reader that says in its own words which bound was crossed asks for that one (BoundIs). About 0.5 s over
// the source files that name one of them.
func TestR_CUR_034_EveryBoundNamesAKeyOfTheList(t *testing.T) {
	declared := declaredKeys(t)
	listed := map[string]bool{}
	words := map[string]bool{}
	for _, k := range BoundKeys() {
		if k.key == "" || k.words == "" || k.raised.By == "" || listed[k.key] || words[k.words] {
			t.Errorf("R-CUR-034 BoundKeys lists %+v: a key, words and who raises it, each never empty, the first two once", k)
		}
		listed[k.key], words[k.words] = true, true
		if got, ok := BoundKeyOf(k.key); !ok || got != k {
			t.Errorf("R-CUR-034 BoundKeyOf(%q) = %+v, %t", k.key, got, ok)
		}
		if r := k.raised; (r.By == RaisedByOperator || r.By == RaisedByRepository) != (r.Setting != "") {
			t.Errorf("R-CUR-034 %s: raised by %q with the setting %q: an operator or a repository raises a setting, nobody none", k.key, r.By, r.Setting)
		}
		if strings.Contains(k.words, "bytes") {
			t.Errorf("R-CUR-034 the words of %s, %q, name bytes: the unit of the key, %s, says what its numbers are", k.key, k.words, k.Unit())
		}
		if k.OfArchive() && k.raised.By != RaisedByNobody {
			t.Errorf("R-CUR-034 %s says %q raises it: an archive's bound is no setting, and a format's that is one says so at its mark", k.key, k.raised.By)
		}
	}
	if len(declared) != len(BoundKeys()) {
		t.Errorf("R-CUR-034 bounds.go declares %d keys and BoundKeys lists %d: a declared key must be listed", len(declared), len(BoundKeys()))
	}
	if _, ok := BoundKeyOf("a_key_of_nobody"); ok {
		t.Error("R-CUR-034 BoundKeyOf found a key that is not in the list")
	}

	sites, refusals := 0, 0
	for _, root := range []string{"..", "../../cmd"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "testdata" || d.Name() == "node_modules" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || filepath.ToSlash(path) == "../errs/bounds.go" {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil || (!bytes.Contains(src, []byte("WithBound(")) && !bytes.Contains(src, []byte("BoundKey{")) &&
				!bytes.Contains(src, []byte("BoundOf(")) && !bytes.Contains(src, []byte("CodeUpstreamItemTooLarge")) && !bytes.Contains(src, []byte("TooLarge("))) {
				return err
			}
			n, raised, bad := boundSites(t, path, src, declared)
			sites, refusals = sites+n, refusals+raised
			for _, b := range bad {
				t.Errorf("R-CUR-034 %s: %s", path, b)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if sites < 100 || refusals < 40 {
		t.Errorf("R-CUR-034 the census found %d sites of WithBound and %d raises of upstream_item_too_large, want the code's (114 and 50 on "+
			"2026-12-30): is the walk reading the code?", sites, refusals)
	}
}

// declaredKeys are the names of the keys bounds.go declares: each package-level variable whose value is a BoundKey literal.
func declaredKeys(t *testing.T) map[string]bool {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), "bounds.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.VAR {
			continue
		}
		for _, s := range g.Specs {
			v := s.(*ast.ValueSpec)
			for i, name := range v.Names {
				if c, ok := v.Values[i].(*ast.CompositeLit); ok && isIdent(c.Type, "BoundKey") {
					out[name.Name] = true
				}
			}
		}
	}
	return out
}

// unmarked are the files whose raise of upstream_item_too_large is no failed download: a signal the caller reads, an advisory provider's
// answer.
var unmarked = map[string]bool{"../formats/oci/catalogue_tags.go": true, "../formats/npm/handlers_audit.go": true}

// anyBound are the files that ask whether any bound was crossed, each with what they say of it.
var anyBound = map[string]string{
	"../formats/ansible/galaxydoc/decode.go":   "that a bound was crossed, with the error as it is",
	"../formats/composer/rewrite.go":           "the words of the reader that refused",
	"../formats/formattest/checks_tamper.go":   "that a damaged document is refused for what it holds, not for a bound",
	"../remotecuration/catalogue/catalogue.go": "the words of whoever applied the bound",
}

// noDownload are the files whose calls of untrusted.TooLarge no failed download shows, each with the reason.
var noDownload = map[string]string{
	"../formats/apk/dirindex/bounds.go":          "a package uploaded into a local directory, whose index Quader builds",
	"../formats/apk/merge.go":                    "an index file Quader built itself",
	"../formats/formattest/testformat/format.go": "the format of the tests",
	"../formats/npm/handlers_audit.go":           "the body of a client's audit request",
	"../formats/terraform/provider_files.go":     "the form of a provider's upload",
	"../formats/terraform/provider_upload.go":    "a provider's upload",
	"../formats/terraform/providerdocs/read.go":  "the documentation of a provider's upload",
}

// boundSites counts the calls of WithBound in one file and names what is wrong with each: a first argument that is no declared key
// and no value of the type passed on, and any BoundKey literal. It counts the raises of upstream_item_too_large too, each of which marks
// its bound or keeps the cause that does: a download's failure names the limit from the mark alone.
func boundSites(t *testing.T, path string, src []byte, declared map[string]bool) (int, int, []string) {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, 0)
	if err != nil {
		t.Fatal(err)
	}
	n, raised, bad := 0, 0, []string(nil)
	ast.Inspect(f, func(node ast.Node) bool {
		switch x := node.(type) {
		case *ast.CompositeLit:
			if isIdent(x.Type, "BoundKey") || isSelector(x.Type, "BoundKey") {
				bad = append(bad, fset.Position(x.Pos()).String()+" writes a BoundKey of its own")
			}
		case *ast.AssignStmt:
			if c, ok := x.Rhs[0].(*ast.CallExpr); ok && isSelector(c.Fun, "BoundOf") && isIdent(x.Lhs[0], "_") && anyBound[filepath.ToSlash(path)] == "" {
				bad = append(bad, fset.Position(x.Pos()).String()+" takes any bound for the one it means: ask errs.BoundIs")
			}
		case *ast.CallExpr:
			if len(x.Args) > 2 && isSelector(x.Fun, "E") && isSelector(x.Args[1], "CodeUpstreamItemTooLarge") {
				raised++
				if !unmarked[filepath.ToSlash(path)] && !x.Ellipsis.IsValid() && !slices.ContainsFunc(x.Args[2:], marksOrKeeps) {
					bad = append(bad, fset.Position(x.Pos()).String()+" raises upstream_item_too_large without errs.WithBound and without a cause")
				}
			}
			if refusesAtABound(f, x) && noDownload[filepath.ToSlash(path)] == "" && !slices.ContainsFunc(x.Args[1:], marksOrKeeps) {
				bad = append(bad, fset.Position(x.Pos()).String()+" refuses at a limit of a reader without errs.WithBound and without a cause")
			}
			if !isIdent(x.Fun, "WithBound") && !isSelector(x.Fun, "WithBound") || len(x.Args) == 0 {
				return true
			}
			n++
			switch a := x.Args[0].(type) {
			case *ast.SelectorExpr:
				if pkg, ok := a.X.(*ast.Ident); ok && pkg.Name == "errs" && !declared[a.Sel.Name] {
					bad = append(bad, fset.Position(a.Pos()).String()+" names errs."+a.Sel.Name+", which bounds.go does not declare")
				}
			case *ast.Ident:
				// a value of type BoundKey passed on (a parameter, a variable): the compiler keeps it to a declared key
			default:
				bad = append(bad, fset.Position(a.Pos()).String()+" names no key of the list")
			}
		}
		return true
	})
	return n, raised, bad
}

// refusesAtABound says that c calls TooLarge of internal/formats/untrusted, from another package or its own.
func refusesAtABound(f *ast.File, c *ast.CallExpr) bool {
	if s, ok := c.Fun.(*ast.SelectorExpr); ok {
		return isIdent(s.X, "untrusted") && s.Sel.Name == "TooLarge" && len(c.Args) > 0
	}
	return f.Name.Name == "untrusted" && isIdent(c.Fun, "TooLarge") && len(c.Args) > 0
}

// marksOrKeeps says that an option of errs.E marks a bound (a helper that returns the mark is named crossed or PastRatio) or keeps the
// cause.
func marksOrKeeps(e ast.Expr) bool {
	c, ok := e.(*ast.CallExpr)
	return ok && (isSelector(c.Fun, "WithBound") || isSelector(c.Fun, "WithCause") || isSelector(c.Fun, "crossed") ||
		isSelector(c.Fun, "PastRatio") || isIdent(c.Fun, "PastRatio"))
}

func isIdent(e ast.Expr, name string) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == name
}

func isSelector(e ast.Expr, name string) bool {
	s, ok := e.(*ast.SelectorExpr)
	return ok && s.Sel.Name == name
}

// TestR_CUR_034_ABoundReadsAsASizeOrACount: the last word of a key is its unit, and a limit reads in it. Microseconds.
func TestR_CUR_034_ABoundReadsAsASizeOrACount(t *testing.T) {
	for _, c := range []struct {
		key   BoundKey
		limit int64
		unit  BoundUnit
		past  string
	}{
		{BoundUpstreamDocumentBytes, 16 << 20, BoundInBytes, "a document of the upstream is larger than 16 MiB"},
		{BoundSignatureBytes, 1000, BoundInBytes, "a signature is larger than 1,000 bytes"},
		{BoundReadBytes, 4608, BoundInBytes, "what Quader reads at once is larger than 4.5 KiB"},
		{BoundArchiveRatio, 100, BoundAsRatio, "more than 100 times its packed size, and 64 MiB for the archive as a whole, that an archive or one file in it unpacks to"},
		{BoundUpstreamDocumentDepth, 64, BoundCounted, "more than 64 nested levels in one document of the upstream"},
		{BoundReadSeconds, 1200, BoundCounted, "more than 1,200 seconds reading a file may take"},
	} {
		if got := c.key.Past(c.limit); c.key.Unit() != c.unit || got != c.past {
			t.Errorf("R-CUR-034 %s counts %s and reads %q, want %s and %q", c.key, c.key.Unit(), got, c.unit, c.past)
		}
	}
}
