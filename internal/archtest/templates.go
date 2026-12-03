package archtest

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/packages"
)

// templateRule is the requirement the check holds: a template is the code's own text, and stored or package content only ever enters
// one as data (api-and-ui.md R-API-030: a setup template is text/template over a data type with no credential field). A template parsed
// from anything a user, a publisher or an upstream wrote would evaluate their text with the product's data in reach.
const templateRule = "R-API-030"

// templateTrees are the trees of the binary the check reads, and templateExempt the repository's own tools among them.
var (
	templateTrees  = []string{"internal", "cmd"}
	templateExempt = []string{"internal/archtest", "internal/tools"}
)

// TemplateFields are the fields of the format contract that hold a template's text, by "<package>.<type>.<field>". A Parse of such a
// field is admitted because the field is written in a format's code only: every write of it lies below internal/formats, where the
// formats declare their templates from constants and embedded files.
var TemplateFields = map[string]bool{
	"internal/formats.GuideSection.Markdown":              true,
	"internal/formats.SetupTemplate.Template":             true,
	"internal/formats.SetupTemplate.WildcardNameTemplate": true,
}

// templateFieldNames are the last elements of TemplateFields: a field of another name is no template field, and its owner is not looked
// up (which walks the scope of the field's package).
var templateFieldNames = map[string]bool{"Markdown": true, "Template": true, "WildcardNameTemplate": true}

// CheckTemplates finds, in the code of the binary (test doubles, whose last path element ends in "test", are none):
//   - every Parse of a text/template or html/template whose text is not a constant, a package-level variable filled by go:embed, or a
//     field of TemplateFields;
//   - every ParseFS whose file system is not a package-level embed.FS, and every ParseFiles and ParseGlob (files read at run time);
//   - every write of a field of TemplateFields outside internal/formats.
func CheckTemplates(module string, pkgs []*packages.Package) []Violation {
	var out []Violation
	for _, p := range pkgs {
		r := rel(module, p.PkgPath)
		if p.TypesInfo == nil || !underAny(r, templateTrees) || underAny(r, templateExempt) || testDouble(r) {
			continue
		}
		embedded := embeddedVars(p)
		for _, f := range p.Syntax {
			file := r + "/" + fileBase(p, f)
			bad := func(to, detail string) {
				out = append(out, Violation{Rule: templateRule, From: file, To: to, Detail: detail})
			}
			ast.Inspect(f, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.CallExpr:
					checkTemplateCall(p, module, x, embedded, bad)
				case *ast.CompositeLit:
					for _, el := range x.Elts {
						if kv, ok := el.(*ast.KeyValueExpr); ok {
							if key, ok := kv.Key.(*ast.Ident); ok {
								checkTemplateWrite(r, fieldOf(p, module, key), bad)
							}
						}
					}
				case *ast.AssignStmt:
					for i, lhs := range x.Lhs {
						if sel, ok := lhs.(*ast.SelectorExpr); ok && i < len(x.Rhs) {
							checkTemplateWrite(r, fieldOf(p, module, sel.Sel), bad)
						}
					}
				}
				return true
			})
		}
	}
	sortViolations(out)
	return out
}

// checkTemplateCall checks one call of a template package's parse function or method.
func checkTemplateCall(p *packages.Package, module string, call *ast.CallExpr, embedded map[types.Object]bool, bad func(to, detail string)) {
	fn := calledFunc(p, call)
	if fn == nil || fn.Pkg() == nil || (fn.Pkg().Path() != "text/template" && fn.Pkg().Path() != "html/template") {
		return
	}
	switch fn.Name() {
	case "Parse":
		if len(call.Args) != 1 {
			return
		}
		arg := call.Args[0]
		if isConstant(p, arg) || embedded[objectOf(p, arg)] {
			return
		}
		if sel, ok := ast.Unparen(arg).(*ast.SelectorExpr); ok && TemplateFields[fieldOf(p, module, sel.Sel)] {
			return
		}
		bad(fn.Name(), "a template's text is a constant, an embedded file or a template field of the format contract; stored and package content is data")
	case "ParseFS":
		if len(call.Args) == 0 || !embedded[objectOf(p, call.Args[0])] {
			bad(fn.Name(), "a template is parsed from a package-level embed.FS only")
		}
	case "ParseFiles", "ParseGlob":
		bad(fn.Name(), "a template is never read from a file at run time")
	}
}

// checkTemplateWrite checks a write of the field named field (as fieldOf names it) in the package at r.
func checkTemplateWrite(r, field string, bad func(to, detail string)) {
	if !TemplateFields[field] {
		return
	}
	if !under(r, "internal/formats") {
		bad(field, "a template field of the format contract is written in a format's code only, never from stored or package content")
	}
}

// fieldOf names the struct field id refers to as "<module-relative package>.<type>.<field>", "" when id is no field of a named struct.
func fieldOf(p *packages.Package, module string, id *ast.Ident) string {
	obj := p.TypesInfo.Uses[id]
	if obj == nil {
		obj = p.TypesInfo.Defs[id]
	}
	v, ok := obj.(*types.Var)
	if !ok || !v.IsField() || v.Pkg() == nil || !templateFieldNames[v.Name()] {
		return ""
	}
	owner := fieldOwner(v)
	if owner == "" {
		return ""
	}
	return rel(module, v.Pkg().Path()) + "." + owner + "." + v.Name()
}

// fieldOwner is the name of the named struct type of the package of v that declares the field v, "" when none does.
func fieldOwner(v *types.Var) string {
	scope := v.Pkg().Scope()
	for _, name := range scope.Names() {
		tn, ok := scope.Lookup(name).(*types.TypeName)
		if !ok {
			continue
		}
		st, ok := tn.Type().Underlying().(*types.Struct)
		if !ok {
			continue
		}
		for i := range st.NumFields() {
			if st.Field(i) == v {
				return name
			}
		}
	}
	return ""
}

// objectOf is the object an identifier or a selector's name refers to, nil for anything else.
func objectOf(p *packages.Package, e ast.Expr) types.Object {
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		return p.TypesInfo.Uses[x]
	case *ast.SelectorExpr:
		return p.TypesInfo.Uses[x.Sel]
	}
	return nil
}

// embeddedVars are the package-level variables of p filled by a go:embed directive.
func embeddedVars(p *packages.Package) map[types.Object]bool {
	out := map[types.Object]bool{}
	for _, f := range p.Syntax {
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, s := range g.Specs {
				vs, ok := s.(*ast.ValueSpec)
				if !ok || (!embedDirective(g.Doc) && !embedDirective(vs.Doc)) {
					continue
				}
				for _, n := range vs.Names {
					out[p.TypesInfo.Defs[n]] = true
				}
			}
		}
	}
	return out
}

// embedDirective reports whether a comment group holds a go:embed directive.
func embedDirective(g *ast.CommentGroup) bool {
	if g == nil {
		return false
	}
	for _, c := range g.List {
		if strings.HasPrefix(c.Text, "//go:embed ") {
			return true
		}
	}
	return false
}
