package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"

	"golang.org/x/tools/go/packages"
)

// skipIdents are the identifiers of a file that never name a package-level object (a selector's selection, a label, an
// import's name) and, apart, the keys of composite literals, which name a field unless the literal is a map's.
func skipIdents(file *ast.File) (skip, keys map[*ast.Ident]bool) {
	skip, keys = map[*ast.Ident]bool{file.Name: true}, map[*ast.Ident]bool{}
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.SelectorExpr:
			skip[n.Sel] = true
		case *ast.CompositeLit:
			for _, e := range n.Elts {
				if kv, ok := e.(*ast.KeyValueExpr); ok {
					if id, ok := kv.Key.(*ast.Ident); ok {
						keys[id] = true
					}
				}
			}
		case *ast.BranchStmt:
			if n.Label != nil {
				skip[n.Label] = true
			}
		case *ast.LabeledStmt:
			skip[n.Label] = true
		case *ast.ImportSpec:
			if n.Name != nil {
				skip[n.Name] = true
			}
		}
		return true
	})
	return skip, keys
}

// visit is one file's visit with the type information of its package.
type visit struct {
	s        *state
	f        *fileState
	tf       *token.File
	fset     *token.FileSet
	info     *types.Info
	internal bool // the file belongs to the package of its directory, not to its external test package
	pkg      *types.Package
}

// visitTyped records the edits of one file with the type information of its package.
func (s *state) visitTyped(p *packages.Package, file *ast.File, f *fileState) {
	s.prepare(p.Fset, file, f)
	v := &visit{s: s, f: f, tf: p.Fset.File(file.Pos()), fset: p.Fset, info: p.TypesInfo, internal: !f.external, pkg: p.Types}
	if p.Types != nil {
		scope := p.Types.Scope()
		f.lookup = func(name string, pos token.Pos) types.Object {
			if inner := scope.Innermost(pos); inner != nil {
				_, obj := inner.LookupParent(name, pos)
				return obj
			}
			return scope.Lookup(name)
		}
	}
	skip, keys := skipIdents(file)
	docs := declDocs(file)
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CompositeLit:
			v.wrap(n)
		case *ast.SelectorExpr:
			x, ok := n.X.(*ast.Ident)
			if !ok {
				return true
			}
			if pn, ok := v.info.Uses[x].(*types.PkgName); ok {
				v.qualified(x, n.Sel, pn.Imported().Path())
			}
		case *ast.Ident:
			if n.Name == "_" || n == file.Name {
				return true
			}
			// Uses before Defs: an embedded field is in both, and its type is what may move.
			if obj := v.info.Uses[n]; obj != nil {
				v.use(n, obj, skip[n])
				return true
			}
			if obj := v.info.Defs[n]; obj != nil {
				if nn, ok := s.renameOf(p.Fset, obj); ok {
					f.edits = append(f.edits, edit{start: v.off(n), end: v.off(n) + len(n.Name), text: nn})
					v.renameDoc(docs[n], n.Name, nn)
				}
				return true
			}
			if !skip[n] && !keys[n] {
				v.unresolved(n)
			}
		}
		return true
	})
}

func (v *visit) off(n ast.Node) int { return v.tf.Offset(n.Pos()) }

// qualified handles x.Sel where x names the package path ip.
func (v *visit) qualified(x, sel *ast.Ident, ip string) {
	s, f := v.s, v.f
	off := v.off(x)
	sd := s.sideAt(f, off)
	// A use the type checker resolved takes a renamed name in use; an unresolved one is a rebased branch's old name.
	if nn, ok := s.movedRename(sel.Name); ok && ip == s.fromPath && v.info.Uses[sel] == nil {
		f.edits = append(f.edits, edit{start: v.off(sel), end: v.off(sel) + len(sel.Name), text: nn})
	}
	switch {
	case ip == s.fromPath && s.moved[sel.Name] && sd == sideTo && v.internal:
		f.edits = append(f.edits, edit{start: off, end: v.off(sel)})
	case ip == s.fromPath && s.moved[sel.Name]:
		f.edits = append(f.edits, edit{start: off, end: off + len(x.Name), qual: qualTo})
		f.qualPos[qualTo] = append(f.qualPos[qualTo], x.Pos())
	case ip == s.toPath && sd == sideTo && v.internal:
		f.edits = append(f.edits, edit{start: off, end: v.off(sel)})
	}
}

// pkgLevel reports an object declared at the package level, and its package's path.
func pkgLevel(obj types.Object) (string, bool) {
	if obj.Pkg() == nil || obj.Parent() != obj.Pkg().Scope() {
		return "", false
	}
	return obj.Pkg().Path(), true
}

// use handles a resolved identifier: a package-level name of the from-package on the other side of the split is qualified,
// a renamed declaration takes its new name, and an unexported one used across the split is reported.
func (v *visit) use(id *ast.Ident, obj types.Object, isSel bool) {
	s, f := v.s, v.f
	off := v.off(id)
	if v.testHelperAcross(obj, off) {
		s.problems = append(s.problems, fmt.Sprintf("%s: %s is declared in a test file on the other side of the split; copy it or move that file too", s.pos(f, off), id.Name))
		return
	}
	if nn, ok := v.embeddedRename(obj); ok && nn != id.Name {
		f.edits = append(f.edits, edit{start: off, end: off + len(id.Name), text: nn})
		return
	}
	nn, renamed := s.renameOf(v.fset, obj)
	name := id.Name
	if renamed {
		name = nn
	}
	if pp, ok := pkgLevel(obj); ok && !isSel && v.internal && pp == s.fromPath {
		sd := s.sideAt(f, off)
		switch {
		case sd == sideStay && s.moved[id.Name]:
			v.qualify(id, name, qualTo)
			return
		case sd == sideTo && !s.moved[id.Name]:
			v.qualify(id, name, qualFrom)
			return
		}
	}
	if obj.Pkg() == nil || obj.Pkg().Path() != s.fromPath {
		return
	}
	switch {
	case renamed:
		f.edits = append(f.edits, edit{start: off, end: off + len(id.Name), text: nn})
	case !obj.Exported() && v.across(obj, off):
		if _, isPkg := obj.(*types.PkgName); !isPkg {
			s.problems = append(s.problems, fmt.Sprintf("%s: %s is unexported and used across the split", s.pos(f, off), id.Name))
		}
	}
}

// embeddedRename returns the new name of an embedded field whose type m.Export renames: the field is named by its type.
func (v *visit) embeddedRename(obj types.Object) (string, bool) {
	fv, ok := obj.(*types.Var)
	if !ok || !fv.Embedded() {
		return "", false
	}
	t := types.Unalias(fv.Type())
	if p, ok := t.(*types.Pointer); ok {
		t = types.Unalias(p.Elem())
	}
	n, ok := t.(*types.Named)
	if !ok {
		return "", false
	}
	return v.s.renameOf(v.fset, n.Obj())
}

// across reports whether a use and the declaration of an object of the from-package are on different sides of the split.
// A package-level object is decided by use; here only fields and methods count.
func (v *visit) across(obj types.Object, off int) bool {
	if _, ok := pkgLevel(obj); ok {
		return false
	}
	switch o := obj.(type) {
	case *types.Var:
		if !o.IsField() {
			return false
		}
	case *types.Func:
		if o.Signature().Recv() == nil {
			return false
		}
	default:
		return false
	}
	dp := v.fset.Position(obj.Pos())
	df, ok := v.s.files[dp.Filename]
	if !ok || !df.fromDone {
		return false
	}
	return v.s.sideAt(df, dp.Offset) != v.s.sideAt(v.f, off)
}

// testHelperAcross reports a package-level object of the from-package or its external test package that a test file declares
// and that is used on the other side of the split: no package can import a test file's declaration, so it cannot be qualified.
func (v *visit) testHelperAcross(obj types.Object, off int) bool {
	pp, ok := pkgLevel(obj)
	if !ok || (pp != v.s.fromPath && pp != v.s.fromPath+"_test") {
		return false
	}
	dp := v.fset.Position(obj.Pos())
	if !strings.HasSuffix(dp.Filename, "_test.go") {
		return false
	}
	df, ok := v.s.files[dp.Filename]
	if !ok || !df.fromDone {
		return false
	}
	return v.s.sideAt(df, dp.Offset) != v.s.sideAt(v.f, off)
}

// unresolved handles an identifier the type checker resolved to nothing: on a branch rebased onto a split, a use of a name
// that has moved to the other side.
func (v *visit) unresolved(id *ast.Ident) {
	s := v.s
	if !v.internal {
		return
	}
	off := v.off(id)
	name := id.Name
	nn, renamed := s.movedRename(id.Name)
	if renamed {
		name = nn
	}
	switch sd := s.sideAt(v.f, off); {
	case sd == sideStay && s.moved[id.Name]:
		v.qualify(id, name, qualTo)
	case sd == sideTo && s.staying[id.Name] && filepath.Dir(v.f.path) == s.toDir:
		v.qualify(id, id.Name, qualFrom)
	case sd == sideTo && renamed && filepath.Dir(v.f.path) == s.toDir:
		v.f.edits = append(v.f.edits, edit{start: off, end: off + len(id.Name), text: nn})
	}
}

// qualify replaces an identifier by its name in the package of q, qualified.
func (v *visit) qualify(id *ast.Ident, name string, q qualifier) {
	off := v.off(id)
	if !ast.IsExported(name) {
		v.s.problems = append(v.s.problems, fmt.Sprintf("%s: %s is unexported and used across the split", v.s.pos(v.f, off), id.Name))
		return
	}
	v.f.edits = append(v.f.edits, edit{start: off, end: off + len(id.Name), text: name, qual: q, dot: true})
	v.f.qualPos[q] = append(v.f.qualPos[q], id.Pos())
}

// declDocs maps the name of every declaration of a file (a top-level name, a method, a field) to its doc comment.
func declDocs(file *ast.File) map[*ast.Ident]*ast.CommentGroup {
	out := map[*ast.Ident]*ast.CommentGroup{}
	for _, d := range file.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			out[d.Name] = d.Doc
		case *ast.GenDecl:
			for _, sp := range d.Specs {
				switch sp := sp.(type) {
				case *ast.TypeSpec:
					out[sp.Name] = sp.Doc
					if sp.Doc == nil && len(d.Specs) == 1 {
						out[sp.Name] = d.Doc
					}
					if st, ok := sp.Type.(*ast.StructType); ok {
						for _, fl := range st.Fields.List {
							for _, n := range fl.Names {
								out[n] = fl.Doc
							}
						}
					}
				case *ast.ValueSpec:
					for _, n := range sp.Names {
						out[n] = sp.Doc
						if sp.Doc == nil && len(d.Specs) == 1 {
							out[n] = d.Doc
						}
					}
				}
			}
		}
	}
	return out
}

// renameDoc renames the first word of a doc comment that names the declaration, as Go's doc comments start.
func (v *visit) renameDoc(doc *ast.CommentGroup, old, nn string) {
	if doc == nil || len(doc.List) == 0 {
		return
	}
	c := doc.List[0]
	if rest, ok := strings.CutPrefix(c.Text, "// "+old); ok && (rest == "" || !isIdentByte(rest[0])) {
		start := v.off(c) + len("// ")
		v.f.edits = append(v.f.edits, edit{start: start, end: start + len(old), text: nn})
	}
}

func isIdentByte(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

// renameOf returns the new name m.Export gives an object of the from-package.
func (s *state) renameOf(fset *token.FileSet, obj types.Object) (string, bool) {
	if len(s.m.Export) == 0 || obj.Pkg() == nil || obj.Pkg().Path() != s.fromPath {
		return "", false
	}
	dp := fset.Position(obj.Pos())
	key, ok := s.declKey[dp.Filename][dp.Offset]
	if !ok {
		return "", false
	}
	nn, ok := s.m.Export[key]
	if ok {
		s.renamed[key] = true
	}
	return nn, ok
}

// wrap wraps the value of a field m.Wrap names in a composite literal of its type, once.
func (v *visit) wrap(lit *ast.CompositeLit) {
	if len(v.s.m.Wrap) == 0 {
		return
	}
	tv, ok := v.info.Types[lit]
	if !ok {
		return
	}
	t := tv.Type
	if ptr, ok := t.(*types.Pointer); ok {
		t = ptr.Elem()
	}
	named, ok := t.(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return
	}
	typeName := strings.TrimPrefix(named.Obj().Pkg().Path(), v.s.modPath+"/") + "." + named.Obj().Name()
	for _, w := range v.s.m.Wrap {
		if w.Type != typeName || v.s.sideAt(v.f, v.off(lit)) == sideStay {
			continue
		}
		for _, e := range lit.Elts {
			kv, ok := e.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			if k, ok := kv.Key.(*ast.Ident); !ok || k.Name != w.Field || v.wrapped(kv.Value, w.Func) || v.wrapsAlready(kv.Value, w.Func) {
				continue
			}
			start, end := v.off(kv.Value), v.tf.Offset(kv.Value.End())
			q := qualTo
			if v.s.sideAt(v.f, start) == sideTo && v.internal {
				q = qualNone
			}
			v.f.edits = append(v.f.edits, edit{start: start, end: start, text: w.Func + "(", qual: q, dot: q != qualNone}, edit{start: end, end: end, text: ")"})
			if q != qualNone {
				v.f.qualPos[q] = append(v.f.qualPos[q], kv.Value.Pos())
			}
		}
	}
}

// wrapsAlready reports a value whose type is the result of the to-package's function fn: a variable that holds a
// wrapped value already (stage := caller.Stage(f); Chain{Authenticate: stage}).
func (v *visit) wrapsAlready(e ast.Expr, fn string) bool {
	if v.pkg == nil {
		return false
	}
	var f *types.Func
	for _, p := range append([]*types.Package{v.pkg}, v.pkg.Imports()...) {
		if p.Path() == v.s.toPath || p.Path() == v.s.fromPath && v.s.moved[fn] {
			if o, ok := p.Scope().Lookup(fn).(*types.Func); ok {
				f = o
			}
		}
	}
	if f == nil {
		return false
	}
	sig, ok := f.Type().(*types.Signature)
	t := v.info.TypeOf(e)
	return ok && t != nil && sig.Results().Len() == 1 && types.Identical(t, sig.Results().At(0).Type())
}

// wrapped reports a value that is a call of the to-package's function fn already.
func (v *visit) wrapped(e ast.Expr, fn string) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	switch f := call.Fun.(type) {
	case *ast.Ident:
		return f.Name == fn
	case *ast.SelectorExpr:
		if f.Sel.Name != fn {
			return false
		}
		x, ok := f.X.(*ast.Ident)
		if !ok {
			return false
		}
		pn, ok := v.info.Uses[x].(*types.PkgName)
		return ok && (pn.Imported().Path() == v.s.toPath || pn.Imported().Path() == v.s.fromPath && v.s.moved[fn])
	}
	return false
}

// visitUnloaded rewrites, from the syntax alone, the files of the candidate directories that no configuration type-checked
// (a file of another operating system): a use x.Name through the from-package's import of a name that moved. A file of the
// from- or the to-package that names a moved name is reported.
func (s *state) visitUnloaded(dirs []string) error {
	for _, d := range dirs {
		files, err := goFiles(d)
		if err != nil {
			return err
		}
		for _, p := range files {
			f, err := s.file(p)
			if err != nil {
				return err
			}
			if f.processed {
				continue
			}
			f.processed = true
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, p, f.src, parser.ParseComments|parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			s.prepare(fset, file, f)
			if d == s.fromDir || d == s.toDir {
				if namesAny(file, s.moved) {
					s.problems = append(s.problems, fmt.Sprintf("%s: no build configuration type-checks it and it names a moved declaration; check it by hand", rel(s.root, p)))
				}
				continue
			}
			local, ok := f.imports[s.fromPath]
			if !ok {
				continue
			}
			tf := fset.File(file.Pos())
			ast.Inspect(file, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok {
					if x, ok := sel.X.(*ast.Ident); ok && x.Name == local && s.moved[sel.Sel.Name] {
						f.edits = append(f.edits, edit{start: tf.Offset(x.Pos()), end: tf.Offset(x.End()), qual: qualTo})
						if nn, ok := s.movedRename(sel.Sel.Name); ok {
							start := tf.Offset(sel.Sel.Pos())
							f.edits = append(f.edits, edit{start: start, end: start + len(sel.Sel.Name), text: nn})
						}
					}
				}
				return true
			})
		}
	}
	return nil
}

// namesAny reports whether a file has an identifier of the set.
func namesAny(file *ast.File, names map[string]bool) bool {
	found := false
	ast.Inspect(file, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && names[id.Name] && id != file.Name {
			found = true
		}
		return !found
	})
	return found
}
