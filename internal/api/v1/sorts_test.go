package v1

import (
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/limits"
)

// TestR_API_011_EveryListsSortsAreTheDescriptions holds the sorts of every list in the code to the enum of the parameter `sort` of the
// API description, both ways and both directions of a key (Q-ARCH-1549): the web's lists compile against the description only
// (Q-UI-2607). A list's sorts are the values of Sorts in the ListSpec its handler reaches, in its own body or in a function, a method or
// a variable of this package it names; the usage lists read theirs without a ListSpec. Source files only, tenths of a second.
func TestR_API_011_EveryListsSortsAreTheDescriptions(t *testing.T) {
	code := parsePackage(t)
	usage := []string{"ListUsage", "ExportUsage", "ListProjectUsage", "ExportProjectUsage"}
	lists := 0
	for path, item := range specDocument(t).Paths.Map() {
		op := item.Get
		if op == nil {
			continue
		}
		handler := strings.ToUpper(op.OperationID[:1]) + op.OperationID[1:]
		have, orders := code.sorts(t, handler), []string(nil)
		if slices.Contains(usage, handler) {
			have, orders = usageSorts(), usageOrders()
		}
		for name, values := range map[string][]string{"sort": have, "order": orders} {
			var want []string
			if p := op.Parameters.GetByInAndName("query", name); p != nil {
				for _, v := range p.Schema.Value.Enum {
					want = append(want, v.(string))
				}
				if len(want) == 0 {
					t.Errorf("GET %s: the description's parameter %q has no enum", path, name)
				}
			}
			slices.Sort(want)
			values = slices.Sorted(slices.Values(values))
			if !slices.Equal(values, want) {
				t.Errorf("GET %s: %s takes %s=%v, api/openapi.yaml names %v", path, handler, name, values, want)
			}
			if name == "sort" && len(values) > 0 {
				lists++
			}
		}
	}
	if lists < 15 {
		t.Fatalf("%d lists with a sort: the reading of the handlers is broken", lists)
	}
}

// TestR_LIM_034_TheUsageListsNameEveryKindOfCaller: without kind= the overview shows every kind the description offers, so none is
// missing from the view a person opens.
func TestR_LIM_034_TheUsageListsNameEveryKindOfCaller(t *testing.T) {
	r, err := http.NewRequest(http.MethodGet, "/api/v1/usage", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	uq, err := parseUsageQuery(r)
	if err != nil || !slices.Contains(uq.kinds, limits.KindCertificate) {
		t.Fatalf("the default kinds %v (%v) lack the certificates", uq.kinds, err)
	}
	for _, path := range []string{"/api/v1/usage", "/api/v1/usage/export", "/api/v1/projects/{projectKey}/usage", "/api/v1/projects/{projectKey}/usage/export"} {
		var want []string
		for _, v := range specDocument(t).Paths.Find(path).Get.Parameters.GetByInAndName("query", "kind").Schema.Value.Items.Value.Enum {
			want = append(want, v.(string))
		}
		var have []string
		for _, k := range uq.kinds {
			have = append(have, k.APIName())
		}
		if !slices.Equal(have, want) {
			t.Errorf("GET %s: the default kinds are %v, the description names %v", path, have, want)
		}
	}
}

// packageCode is this package's source by name: every function, every method of Server and every package variable.
type packageCode map[string]ast.Node

func parsePackage(t *testing.T) packageCode {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	code := packageCode{}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil || receiver(d) == "Server" {
					code[d.Name.Name] = d.Body
				}
			case *ast.GenDecl:
				for _, s := range d.Specs {
					if v, ok := s.(*ast.ValueSpec); ok && len(v.Values) == len(v.Names) {
						for i, n := range v.Names {
							code[n.Name] = v.Values[i]
						}
					}
				}
			}
		}
	}
	return code
}

func receiver(d *ast.FuncDecl) string {
	x := d.Recv.List[0].Type
	if p, ok := x.(*ast.StarExpr); ok {
		x = p.X
	}
	if id, ok := x.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

// sorts are the values of Sorts in the one ListSpec with sorts that the code named by handler reaches; two that differ fail the test.
func (c packageCode) sorts(t *testing.T, handler string) []string {
	t.Helper()
	var found []string
	seen := map[string]bool{}
	var walk func(name string)
	var visit func(n ast.Node) bool
	walk = func(name string) {
		node, ok := c[name]
		if !ok || seen[name] || node == nil {
			return
		}
		seen[name] = true
		ast.Inspect(node, visit)
	}
	visit = func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CompositeLit:
			if id, ok := n.Type.(*ast.Ident); ok && id.Name == "ListSpec" {
				if s := sortsOf(t, handler, n); len(s) > 0 {
					if found != nil && !slices.Equal(found, s) {
						t.Errorf("%s reaches two lists of sorts, %v and %v", handler, found, s)
					}
					found = s
				}
			}
		case *ast.SelectorExpr:
			// A method of the server is this package's code; the name a selector ends in on any other value is not.
			if x, ok := n.X.(*ast.Ident); ok && x.Name == "s" {
				walk(n.Sel.Name)
			} else {
				ast.Inspect(n.X, visit)
			}
			return false
		case *ast.Ident:
			walk(n.Name)
		}
		return true
	}
	walk(handler)
	return found
}

// sortsOf reads the strings of a ListSpec's Sorts, which are written where the spec is.
func sortsOf(t *testing.T, handler string, spec *ast.CompositeLit) []string {
	t.Helper()
	var out []string
	for _, e := range spec.Elts {
		kv, ok := e.(*ast.KeyValueExpr)
		if !ok || kv.Key.(*ast.Ident).Name != "Sorts" {
			continue
		}
		list, ok := kv.Value.(*ast.CompositeLit)
		if !ok {
			t.Fatalf("%s: Sorts is no list of strings", handler)
		}
		for _, v := range list.Elts {
			lit, ok := v.(*ast.BasicLit)
			if !ok {
				t.Fatalf("%s: a value of Sorts is no string", handler)
			}
			s, err := strconv.Unquote(lit.Value)
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, s)
		}
	}
	return out
}
