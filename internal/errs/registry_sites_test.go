package errs

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// TestR_API_009_EveryCodeASiteSendsIsRegistered: a code that a site hands errs.E, or names with Answering for the top of a refusal, as
// a constant or a literal is in the registry, so that /api/v1/problems/<code> describes it and the manual's list of error codes names
// it; and every registered code is named by some site outside the registry, so that the list names no code the server never sends
// (Q-ARCH-1514). A code a site computes (a variable, a parameter, a member of a struct) is not followed (H-4699): its constants are
// found where they are declared and referenced, which is what the second half reads. About 2 s over the source files of internal and
// cmd.
func TestR_API_009_EveryCodeASiteSendsIsRegistered(t *testing.T) {
	src := readSource(t)
	registered := map[string]bool{}
	for _, c := range Codes() {
		registered[c.Code] = true
	}
	sent := 0
	for _, s := range src.sent {
		sent++
		if !registered[s.code] {
			t.Errorf("R-API-009 %s sends the code %q, which the registry of codes.go does not hold: add it there with its kind, title and meaning", s.at, s.code)
		}
	}
	if sent < 2500 {
		t.Errorf("R-API-009 the walk found %d sites that send a constant code, want the code's (3,311 on 2026-12-22): is it reading the code?", sent)
	}
	for _, c := range Codes() {
		if !src.named[c.Code] {
			t.Errorf("R-API-009 the registry holds %q, which no site outside codes.go names: the server never sends it, so it leaves the registry", c.Code)
		}
	}
}

// sentCode is a site that sends a constant code, with the status it answers as read from the site (0 where the site hands on options
// it does not name, so that the status cannot be read), and whether it names entries for errors[] (WithFields).
type sentCode struct {
	at, code string
	status   int
	fields   bool
}

// source is what the walk of internal and cmd read: the codes sent as constants, and every value a site names (a literal, or a
// constant it references), outside the registry's file.
type source struct {
	sent  []sentCode
	named map[string]bool
	// loose holds every value named outside a site's code, a comparison, a case and a census list (a struct's member, a variable,
	// the argument of another function): such a code may be sent by a way the walk does not read.
	loose map[string]bool
	// funcs are the functions and methods by directory, receiver type and name ("../../internal/api/v1.Server.GetLimitCeilings"), with
	// what each sends, uses loosely and calls by name.
	funcs map[string]*function
}

// function is what one function's body sends, the codes it uses loosely, and the functions it calls by name: one of its package or of a
// package it imports, a method of its own receiver, or a method on a value the walk cannot type, by the rule at the end of readSource.
// A function value is not followed.
type function struct {
	sent  []sentCode
	loose map[string]bool
	calls []string
}

// recvType is the name of a method's receiver type without its star, "" for a function.
func recvType(d ast.Decl) string {
	fd, ok := d.(*ast.FuncDecl)
	if !ok || fd.Recv == nil || len(fd.Recv.List) != 1 {
		return ""
	}
	t := fd.Recv.List[0].Type
	if st, isStar := t.(*ast.StarExpr); isStar {
		t = st.X
	}
	if id, isID := t.(*ast.Ident); isID {
		return id.Name
	}
	return ""
}

const module = "github.com/guided-traffic/quader/"

// readSource walks the non-test Go files of internal and cmd (internal/tools sends nothing) and resolves the constants each names,
// through its own package and the packages it imports. The walk runs once per test binary; the checks that read it share it.
func readSource(t *testing.T) source {
	t.Helper()
	src, err := walkedSource()
	if err != nil {
		t.Fatal(err)
	}
	return src
}

var walkedSource = sync.OnceValues(walkSource)

// censusLists are the functions that only list codes for a census of the tests, by directory and name: a code they name is no loose
// use, since what they list is sent by its own sites and handed on at the status it was sent with.
var censusLists = map[string]string{
	"../../internal/repository.entryCodes": "the refusals of a batch's entry, which batchFailure.err answers with the first entry's " +
		"kind and code at the status it was sent with",
}

func walkSource() (source, error) {
	type file struct {
		path    string
		dir     string
		fset    *token.FileSet
		f       *ast.File
		imports map[string]string // name in the file -> directory
	}
	var files []file
	consts := map[string]map[string]ast.Expr{} // directory -> name -> value expression
	constFile := map[string]map[string]*file{}
	for _, root := range []string{"../../internal", "../../cmd"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "testdata" || d.Name() == "node_modules" || path == "../../internal/tools" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			fl := file{path: path, dir: filepath.Dir(path), fset: fset, f: f, imports: map[string]string{}}
			for _, imp := range f.Imports {
				p, _ := strconv.Unquote(imp.Path.Value)
				if !strings.HasPrefix(p, module) {
					continue
				}
				name := p[strings.LastIndex(p, "/")+1:]
				if imp.Name != nil {
					name = imp.Name.Name
				}
				fl.imports[name] = filepath.Join("../..", strings.TrimPrefix(p, module))
			}
			files = append(files, fl)
			return nil
		})
		if err != nil {
			return source{}, err
		}
	}
	for i := range files {
		fl := &files[i]
		if consts[fl.dir] == nil {
			consts[fl.dir], constFile[fl.dir] = map[string]ast.Expr{}, map[string]*file{}
		}
		for _, d := range fl.f.Decls {
			if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.CONST {
				for _, s := range g.Specs {
					vs := s.(*ast.ValueSpec)
					for j, n := range vs.Names {
						if j < len(vs.Values) {
							consts[fl.dir][n.Name], constFile[fl.dir][n.Name] = vs.Values[j], fl
						}
					}
				}
			}
		}
	}
	// value resolves a constant's expression to its string, through the file that declares or names it.
	var value func(fl *file, e ast.Expr, depth int) (string, bool)
	lookup := func(dir, name string, depth int) (string, bool) {
		if e, ok := consts[dir][name]; ok && depth < 8 {
			return value(constFile[dir][name], e, depth+1)
		}
		return "", false
	}
	value = func(fl *file, e ast.Expr, depth int) (string, bool) {
		switch x := e.(type) {
		case *ast.BasicLit:
			if x.Kind == token.STRING {
				s, err := strconv.Unquote(x.Value)
				return s, err == nil
			}
		case *ast.Ident:
			return lookup(fl.dir, x.Name, depth)
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok {
				if dir, ok := fl.imports[id.Name]; ok {
					return lookup(dir, x.Sel.Name, depth)
				}
			}
		case *ast.CallExpr: // a conversion: Reason("x"), string(reason.X)
			if len(x.Args) == 1 {
				return value(fl, x.Args[0], depth)
			}
		case *ast.ParenExpr:
			return value(fl, x.X, depth)
		}
		return "", false
	}
	out := source{named: map[string]bool{}, loose: map[string]bool{}, funcs: map[string]*function{}}
	const errsDir = "../../internal/errs"
	// errsCall reads a call of errs.E in a file: its code argument and the status its kind and options give (siteStatus), and whether
	// an option is WithFields; ok is false for any other call.
	errsCall := func(fl *file, x *ast.CallExpr) (code ast.Expr, status int, fields, ok bool) {
		if len(x.Args) < 2 {
			return nil, 0, false, false
		}
		name := func(e ast.Expr) (string, bool) { return errsName(e, fl.imports, errsDir) }
		switch fn := x.Fun.(type) {
		case *ast.SelectorExpr:
			if id, isID := fn.X.(*ast.Ident); isID && fl.imports[id.Name] == errsDir && fn.Sel.Name == "E" {
				return x.Args[1], siteStatus(x, name), withFields(x, name), true
			}
		case *ast.Ident:
			if fl.dir == errsDir && fn.Name == "E" {
				name = func(e ast.Expr) (string, bool) {
					id, isID := e.(*ast.Ident)
					return ident(id), isID
				}
				return x.Args[1], siteStatus(x, name), withFields(x, name), true
			}
		}
		return nil, 0, false, false
	}
	// helpers are the functions that hand a parameter to errs.E as its code (ttlErr(code, detail) of the tokens' lifetimes): a call
	// of one with a constant is a site of that code, with the status of the helper's errs.E. Keyed by directory and function name;
	// the calls of a helper that hands the parameter on at two statuses (-1) are sites whose status is not read.
	type helper struct {
		param, status int
		fields        bool
	}
	helpers := map[string]helper{}
	for i := range files {
		fl := &files[i]
		for _, d := range fl.f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Recv != nil || fd.Body == nil {
				continue
			}
			params := map[string]int{}
			idx := 0
			for _, f := range fd.Type.Params.List {
				for _, name := range f.Names {
					params[name.Name] = idx
					idx++
				}
				if len(f.Names) == 0 {
					idx++
				}
			}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				x, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				code, status, fields, ok := errsCall(fl, x)
				id, isID := code.(*ast.Ident)
				if !ok || !isID {
					return true
				}
				if p, isParam := params[id.Name]; isParam {
					key := fl.dir + "." + fd.Name.Name
					if h, seen := helpers[key]; seen && (h.param != p || h.status != status) {
						status = -1
					}
					helpers[key] = helper{p, status, fields}
				}
				return true
			})
		}
	}
	for i := range files {
		fl := &files[i]
		registryFile := fl.path == filepath.Join(errsDir, "codes.go")
		inConst := map[ast.Node]bool{}
		for _, d := range fl.f.Decls {
			if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.CONST {
				ast.Inspect(g, func(n ast.Node) bool { inConst[n] = true; return true })
			}
		}
		// sends holds the code argument of each site, compared the operands of == and != and the values of a case, and inner the
		// name a selector selects: none of them is a loose use of a code.
		sends, compared, inner := map[ast.Node]bool{}, map[ast.Node]bool{}, map[ast.Node]bool{}
		at := func(x ast.Node) string { return fl.path + ":" + strconv.Itoa(fl.fset.Position(x.Pos()).Line) }
		for _, d := range fl.f.Decls {
			fn := &function{loose: map[string]bool{}}
			rtype, recv := recvType(d), ""
			census := false
			if fd, ok := d.(*ast.FuncDecl); ok {
				key := fl.dir + "." + fd.Name.Name
				census = rtype == "" && censusLists[key] != ""
				if rtype != "" {
					key = fl.dir + "." + rtype + "." + fd.Name.Name
					if names := fd.Recv.List[0].Names; len(names) == 1 {
						recv = names[0].Name
					}
				}
				out.funcs[key] = fn
			}
			// callee is the function a call names: one of the file's package, of a package it imports, or a method of the receiver.
			callee := func(x *ast.CallExpr) string {
				switch f := x.Fun.(type) {
				case *ast.Ident:
					return fl.dir + "." + f.Name
				case *ast.SelectorExpr:
					if id, isID := f.X.(*ast.Ident); isID {
						if dir, imported := fl.imports[id.Name]; imported {
							return dir + "." + f.Sel.Name
						}
						if recv != "" && id.Name == recv {
							return fl.dir + "." + rtype + "." + f.Sel.Name
						}
					}
					return "?" + fl.dir + "?" + f.Sel.Name
				}
				return ""
			}
			ast.Inspect(d, func(n ast.Node) bool {
				if inConst[n] {
					return true
				}
				switch x := n.(type) {
				case *ast.CallExpr:
					if c := callee(x); c != "" {
						fn.calls = append(fn.calls, c)
					}
					arg, status, fields, ok := errsCall(fl, x)
					if !ok {
						switch f := x.Fun.(type) {
						case *ast.SelectorExpr:
							if f.Sel.Name == "Answering" && len(x.Args) == 1 {
								arg = x.Args[0]
							} else if id, isID := f.X.(*ast.Ident); isID {
								if h, isHelper := helpers[fl.imports[id.Name]+"."+f.Sel.Name]; isHelper && h.param < len(x.Args) {
									arg, status, fields = x.Args[h.param], max(h.status, 0), h.fields
								}
							}
						case *ast.Ident:
							if h, isHelper := helpers[fl.dir+"."+f.Name]; isHelper && h.param < len(x.Args) {
								arg, status, fields = x.Args[h.param], max(h.status, 0), h.fields
							}
						}
					}
					if arg != nil {
						if v, ok := value(fl, arg, 0); ok {
							s := sentCode{at(x), v, status, fields}
							out.sent = append(out.sent, s)
							fn.sent = append(fn.sent, s)
							sends[arg] = true
						}
					}
				case *ast.BinaryExpr:
					if x.Op == token.EQL || x.Op == token.NEQ {
						compared[x.X], compared[x.Y] = true, true
					}
				case *ast.CaseClause:
					for _, e := range x.List {
						compared[e] = true
					}
				}
				switch x := n.(type) {
				case *ast.BasicLit, *ast.Ident, *ast.SelectorExpr:
					if sel, ok := x.(*ast.SelectorExpr); ok {
						inner[sel.Sel] = true
					}
					if registryFile || inner[x] {
						return true
					}
					if v, ok := value(fl, x.(ast.Expr), 0); ok {
						out.named[v] = true
						if !sends[x] && !compared[x] && !census {
							out.loose[v], fn.loose[v] = true, true
						}
					}
				}
				return true
			})
		}
	}
	// A call of a method on a value the walk cannot type (a variable, a field, an interface) goes to the methods of that name of the
	// caller's own package where it declares any, else to those of the module where it declares at most three (an interface's few
	// implementations); a name many types declare (Get, ByName) is not followed.
	methods := map[string][]string{} // name -> keys; "dir?name" -> keys of the package
	for k := range out.funcs {
		dot := strings.LastIndex(k, "/")
		if parts := strings.Split(k[dot+1:], "."); len(parts) == 3 {
			dir := k[:dot+1] + parts[0]
			methods[parts[2]] = append(methods[parts[2]], k)
			methods[dir+"?"+parts[2]] = append(methods[dir+"?"+parts[2]], k)
		}
	}
	for _, fn := range out.funcs {
		var calls []string
		for _, c := range fn.calls {
			if rest, ok := strings.CutPrefix(c, "?"); ok {
				dir, name, _ := strings.Cut(rest, "?")
				switch own, all := methods[dir+"?"+name], methods[name]; {
				case len(own) > 0:
					calls = append(calls, own...)
				case len(all) <= 3:
					calls = append(calls, all...)
				}
				continue
			}
			calls = append(calls, c)
		}
		fn.calls = calls
	}
	for key := range censusLists {
		if out.funcs[key] == nil {
			return source{}, fmt.Errorf("the census list %s is not declared any more: take it off censusLists", key)
		}
	}
	slices.SortFunc(out.sent, func(a, b sentCode) int { return strings.Compare(a.at, b.at) })
	return out, nil
}

// errsName is the name an expression selects from the package errs (errs.Invalid, errs.WithFields), if it selects from it.
func errsName(e ast.Expr, imports map[string]string, errsDir string) (string, bool) {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	id, ok := sel.X.(*ast.Ident)
	return sel.Sel.Name, ok && imports[id.Name] == errsDir
}

// withFields reports whether a call of errs.E names WithFields among its options.
func withFields(x *ast.CallExpr, name func(ast.Expr) (string, bool)) bool {
	return slices.ContainsFunc(x.Args[2:], func(o ast.Expr) bool {
		call, ok := o.(*ast.CallExpr)
		if !ok {
			return false
		}
		n, ok := name(call.Fun)
		return ok && n == "WithFields"
	})
}

func ident(id *ast.Ident) string {
	if id == nil {
		return ""
	}
	return id.Name
}

// kindNamed maps the name of each Kind's constant (Invalid, MethodNotAllowed) to the Kind, through String's snake_case of it.
var kindNamed = func() map[string]Kind {
	out := map[string]Kind{}
	for k := Internal; k < 64; k++ {
		s := k.String()
		if strings.HasPrefix(s, "kind(") {
			continue
		}
		var name strings.Builder
		for _, part := range strings.Split(s, "_") {
			name.WriteString(strings.ToUpper(part[:1]) + part[1:])
		}
		out[name.String()] = k
	}
	return out
}()

// siteStatus is the status a call of errs.E answers, read from its kind and its options: an Invalid error with fields (WithFields) is
// 422 and without them 400, WithBadRequest keeps it at 400, and every other kind answers its own. It is 0 where the kind is not a named
// constant or an option is handed on (opts...) or is not a call of the package errs, since such an option may carry fields.
func siteStatus(x *ast.CallExpr, name func(ast.Expr) (string, bool)) int {
	kn, ok := name(x.Args[0])
	k, known := kindNamed[kn]
	if !ok || !known || x.Ellipsis.IsValid() || len(x.Args) < 3 {
		return 0
	}
	e := &Error{Kind: k}
	for _, o := range x.Args[3:] {
		call, ok := o.(*ast.CallExpr)
		if !ok {
			return 0
		}
		on, ok := name(call.Fun)
		switch {
		case !ok:
			return 0
		case on == "WithFields":
			e.Fields = []FieldError{{}}
		case on == "WithBadRequest":
			WithBadRequest()(e)
		}
	}
	return e.Status()
}
