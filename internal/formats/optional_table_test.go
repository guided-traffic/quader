package formats_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The paragraph "Optional behaviour" of R-ARCH-008 lists every optional interface of the contract in two tables, one row per
// interface with the field of Capabilities or RemoteCaps that holds it, and states how many there are. The list once said
// twenty-two and named 25 while CapabilitiesOf read 42; this test holds the tables and the numbers to the assertions of
// CapabilitiesOf, the one place that reads an optional interface off a format (the architecture test's rule).

const (
	optionalFormatTable = "| On the format | Field of `Capabilities` |"
	optionalRemoteTable = "| On the remote adapter | Field of `RemoteCaps` |"
)

var optionalCount = regexp.MustCompile(`Today there are (\d+): (\d+) on the format and (\d+) on its remote adapter`)

// capabilitiesOfReads returns, per side ("format" for an assertion on the format, "remote" for one on its remote adapter), the
// interfaces CapabilitiesOf asserts, each with the field of Capabilities or RemoteCaps the result goes to.
func capabilitiesOfReads(t *testing.T) map[string]map[string]string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), "formats.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var fn *ast.FuncDecl
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil && fd.Name.Name == "CapabilitiesOf" {
			fn = fd
		}
	}
	if fn == nil {
		t.Fatal("formats.go declares no CapabilitiesOf")
	}
	reads := map[string]map[string]string{"format": {}, "remote": {}}
	add := func(a *ast.TypeAssertExpr, field ast.Expr) {
		side := map[string]string{"f": "format", "ra": "remote"}[identName(a.X)]
		iface, name := identName(a.Type), fieldName(field)
		if side == "" || iface == "" || name == "" {
			t.Fatalf("CapabilitiesOf asserts in a shape this test does not read: %s", exprString(a))
		}
		reads[side][iface] = name
	}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch s := n.(type) {
		case *ast.IfStmt: // if v, ok := f.(T); ok { c.Field = v }
			init, ok := s.Init.(*ast.AssignStmt)
			if !ok || len(init.Rhs) != 1 {
				return true
			}
			a, ok := init.Rhs[0].(*ast.TypeAssertExpr)
			if !ok || len(s.Body.List) == 0 {
				return true
			}
			set, ok := s.Body.List[0].(*ast.AssignStmt)
			if !ok {
				t.Fatalf("the branch of %s does not start with the assignment of its field", exprString(a))
			}
			add(a, set.Lhs[0])
			return false
		case *ast.AssignStmt: // c.Remote.Field, _ = ra.(T), or _, c.Remote.Field = ra.(T) for a bool
			if len(s.Rhs) != 1 {
				return true
			}
			a, ok := s.Rhs[0].(*ast.TypeAssertExpr)
			if !ok {
				return true
			}
			lhs := s.Lhs[0]
			if identName(lhs) == "_" && len(s.Lhs) == 2 {
				lhs = s.Lhs[1]
			}
			add(a, lhs)
		}
		return true
	})
	return reads
}

func identName(e ast.Expr) string {
	if id, ok := e.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

// fieldName is the last selector of c.Field or c.Remote.Field.
func fieldName(e ast.Expr) string {
	if s, ok := e.(*ast.SelectorExpr); ok {
		return s.Sel.Name
	}
	return ""
}

func exprString(e ast.Expr) string { return fmt.Sprintf("%T at %d", e, e.Pos()) }

// specOptionalTable reads the rows of the table whose header starts with header: the interface (the first code span of the
// first column) and the field (the code span of the second).
func specOptionalTable(t *testing.T, text, header string) map[string]string {
	t.Helper()
	i := strings.Index(text, header)
	if i < 0 {
		t.Fatalf("docs/spec/architecture.md has no table %q", header)
	}
	rows := map[string]string{}
	for _, line := range strings.Split(text[i:], "\n")[2:] {
		if !strings.HasPrefix(line, "|") {
			break
		}
		cells := strings.Split(line, "|")
		iface, field := codeSpan(cells[1]), codeSpan(cells[2])
		if iface == "" || field == "" {
			t.Fatalf("a row of the table %q names no interface or no field: %s", header, line)
		}
		if _, dup := rows[iface]; dup {
			t.Fatalf("the table %q names %s twice", header, iface)
		}
		rows[iface] = field
	}
	return rows
}

func codeSpan(cell string) string {
	_, rest, ok := strings.Cut(cell, "`")
	if !ok {
		return ""
	}
	span, _, _ := strings.Cut(rest, "`")
	return span
}

// TestR_ARCH_008_TheTablesOfOptionalInterfacesNameWhatCapabilitiesOfReads: every interface CapabilitiesOf asserts on the
// format or on its remote adapter has its row, with its field, in the table of its side in R-ARCH-008, no row names one it
// does not assert, and the sentence above the tables counts them.
func TestR_ARCH_008_TheTablesOfOptionalInterfacesNameWhatCapabilitiesOfReads(t *testing.T) {
	raw, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	code := capabilitiesOfReads(t)
	spec := map[string]map[string]string{
		"format": specOptionalTable(t, text, optionalFormatTable),
		"remote": specOptionalTable(t, text, optionalRemoteTable),
	}
	var problems []string
	for _, side := range []string{"format", "remote"} {
		for _, iface := range slices.Sorted(maps.Keys(code[side])) {
			switch got, ok := spec[side][iface]; {
			case !ok:
				problems = append(problems, fmt.Sprintf("%s: CapabilitiesOf reads it on the %s, the table has no row", iface, side))
			case got != code[side][iface]:
				problems = append(problems, fmt.Sprintf("%s: the table names the field %s, CapabilitiesOf sets %s", iface, got, code[side][iface]))
			}
		}
		for _, iface := range slices.Sorted(maps.Keys(spec[side])) {
			if _, ok := code[side][iface]; !ok {
				problems = append(problems, fmt.Sprintf("%s: the table of the %s names it, CapabilitiesOf does not read it there", iface, side))
			}
		}
	}
	nf, nr := len(code["format"]), len(code["remote"])
	if m := optionalCount.FindStringSubmatch(text); m == nil {
		problems = append(problems, "the paragraph does not say how many there are: "+optionalCount.String())
	} else if want := []string{strconv.Itoa(nf + nr), strconv.Itoa(nf), strconv.Itoa(nr)}; !slices.Equal(m[1:], want) {
		problems = append(problems, fmt.Sprintf("the paragraph counts %s (all, format, remote adapter), CapabilitiesOf reads %s", m[1:], want))
	}
	if len(problems) > 0 {
		t.Fatalf("the tables of optional interfaces in R-ARCH-008 (docs/spec/architecture.md) differ from CapabilitiesOf (%d):\n  %s",
			len(problems), strings.Join(problems, "\n  "))
	}
}
