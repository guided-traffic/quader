package archtest

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"reflect"
	"strings"

	"golang.org/x/tools/go/packages"
)

// configKeysRule is the requirement the check serves: every key of the configuration is read by the binary whose configuration it is
// (R-HA-029, Q-HA-77060).
const configKeysRule = "R-HA-029"

// configTree is one configuration: the root of its keys in internal/config and the binary that loads it.
type configTree struct {
	root, binary string
	// except are the keys no code of the binary selects although they have an effect, each with where the effect is.
	except map[string]string
}

// ConfigTrees are the configurations of this module.
func ConfigTrees() []configTree {
	const plaintext = "the validation refuses a plaintext connection without it"
	return []configTree{
		{root: "Config", binary: "cmd/quader", except: map[string]string{
			"runtime.termination_grace_period": "Finalize derives server.shutdown_timeout from it",
			"tracing.allow_insecure":           plaintext,
			"valkey.allow_insecure":            plaintext,
		}},
		{root: "BastionConfig", binary: "cmd/quader-bastion", except: map[string]string{
			"tracing.allow_insecure": plaintext,
			"valkey.allow_insecure":  plaintext,
		}},
	}
}

// CheckConfigKeysRead finds a key of a configuration that no code of its binary reads, and an exception whose key is read after all. A
// key is a field with a yaml tag that is reachable from the tree's root. It is read where a package the binary links selects that field,
// by the field's object and not by its name, so a section two places have is one. Inside internal/config the loader, the schema, the defaults and the validation read nothing:
// they see every key. Another function of that package reads what it selects when a reader calls it, and a key whose value only becomes
// another key (a section in the form of the other tree, a conversion) is read when that one is. A section handed on whole is not read by that.
func CheckConfigKeysRead(module string, pkgs []*packages.Package, trees []configTree) []Violation {
	var out []Violation
	conf := findPackage(pkgs, module+"/internal/config")
	if conf == nil {
		return []Violation{{Rule: configKeysRule, From: "internal/config", Detail: "the package of the configuration was not found"}}
	}
	for _, tree := range trees {
		root, ok := conf.Types.Scope().Lookup(tree.root).(*types.TypeName)
		bin := findPackage(pkgs, module+"/"+tree.binary)
		if !ok || bin == nil {
			out = append(out, Violation{Rule: configKeysRule, From: "internal/config." + tree.root, To: tree.binary, Detail: "the root of the keys or the binary was not found"})
			continue
		}
		read := newKeyReads(conf).of(linkedPackages(module, bin))
		unread := map[string]bool{}
		for _, k := range configLeaves(conf.Types, root.Type(), "", nil) {
			if read[k.field] {
				continue
			}
			unread[k.path] = true
			if tree.except[k.path] == "" {
				out = append(out, Violation{
					Rule: configKeysRule, From: "internal/config." + tree.root, To: k.path,
					Detail: fmt.Sprintf("no code of %s reads the key: remove it, or give the tree a section without it (Q-HA-77060)", tree.binary),
				})
			}
		}
		for path := range tree.except {
			if !unread[path] {
				out = append(out, Violation{
					Rule: configKeysRule, From: "internal/config." + tree.root, To: path,
					Detail: "the exception names a key that is read, or none: remove the entry",
				})
			}
		}
	}
	sortViolations(out)
	return out
}

func findPackage(pkgs []*packages.Package, path string) *packages.Package {
	for _, p := range pkgs {
		if p.PkgPath == path {
			return p
		}
	}
	return nil
}

// linkedPackages are the module's packages the binary consists of.
func linkedPackages(module string, bin *packages.Package) []*packages.Package {
	var out []*packages.Package
	packages.Visit([]*packages.Package{bin}, func(p *packages.Package) bool {
		if p.PkgPath != module && !strings.HasPrefix(p.PkgPath, module+"/") {
			return false
		}
		out = append(out, p)
		return true
	}, nil)
	return out
}

type configLeaf struct {
	path  string
	field *types.Var
}

// configLeaves lists the keys below t, a struct of the configuration: a section and the elements of a list or a map are descended into.
func configLeaves(conf *types.Package, t types.Type, prefix string, stack []types.Type) []configLeaf {
	st, ok := t.Underlying().(*types.Struct)
	if !ok {
		return nil
	}
	for _, s := range stack {
		if types.Identical(s, t) {
			return nil
		}
	}
	stack = append(stack, t)
	var out []configLeaf
	for i := range st.NumFields() {
		f := st.Field(i)
		name, _, _ := strings.Cut(reflect.StructTag(st.Tag(i)).Get("yaml"), ",")
		if name == "" || name == "-" {
			continue
		}
		elem, mark := configElement(f.Type())
		if sub := configLeaves(conf, elem, prefix+name+mark+".", stack); len(sub) > 0 {
			out = append(out, sub...)
			continue
		}
		out = append(out, configLeaf{path: prefix + name, field: f.Origin()})
	}
	return out
}

// configElement unwraps pointers, lists and maps down to what they hold, with the mark the key's path gets for them.
func configElement(t types.Type) (elem types.Type, mark string) {
	for {
		switch u := types.Unalias(t).(type) {
		case *types.Pointer:
			t = u.Elem()
		case *types.Slice:
			t, mark = u.Elem(), mark+"[]"
		case *types.Map:
			t, mark = u.Elem(), mark+"[]"
		default:
			return t, mark
		}
	}
}

// keyReads collects the fields of the configuration that code selects.
type keyReads struct {
	conf *packages.Package
	read map[*types.Var]bool
	// into maps a field to the fields whose value becomes its value.
	into map[*types.Var][]*types.Var
	// bodies are the functions of internal/config that may read for a caller.
	bodies map[*types.Func]*ast.FuncDecl
	seen   map[*types.Func]bool
}

func newKeyReads(conf *packages.Package) *keyReads {
	k := &keyReads{
		conf: conf, read: map[*types.Var]bool{}, into: map[*types.Var][]*types.Var{},
		bodies: map[*types.Func]*ast.FuncDecl{}, seen: map[*types.Func]bool{},
	}
	for _, f := range conf.Syntax {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			if fn, ok := conf.TypesInfo.Defs[fd.Name].(*types.Func); ok && !seesEveryKey(fn) {
				k.bodies[fn] = fd
			}
		}
	}
	return k
}

// configMachinery are the types of internal/config whose methods handle every key alike: the loader, its result and the schema.
var configMachinery = map[string]bool{"loader": true, "Loaded": true, "BastionLoaded": true, "Schema": true, "Key": true}

// configDefaults are the functions of internal/config that start the loader or fill in what a file left out.
var configDefaults = map[string]bool{
	"Load": true, "LoadBastion": true, "loadInto": true, "Finalize": true, "fillEndpointDefaults": true, "Defaulted": true, "WithDefaults": true,
}

// seesEveryKey reports a function of internal/config whose selections are no reads: the loader, the schema, the defaults, and the
// validation, which every function with a *Report belongs to.
func seesEveryKey(fn *types.Func) bool {
	if configDefaults[fn.Name()] || strings.HasPrefix(fn.Name(), "finalize") {
		return true
	}
	sig := fn.Signature()
	if r := sig.Recv(); r != nil && configMachinery[namedOf(r.Type())] {
		return true
	}
	for i := range sig.Params().Len() {
		if p := sig.Params().At(i).Type(); namedOf(p) == "Report" {
			return true
		}
	}
	return false
}

// namedOf is the name of t's type without its package and its pointer.
func namedOf(t types.Type) string {
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		t = p.Elem()
	}
	if n, ok := types.Unalias(t).(*types.Named); ok {
		return n.Obj().Name()
	}
	return ""
}

// of returns the fields the packages read, those of internal/config through the functions the others call.
func (k *keyReads) of(pkgs []*packages.Package) map[*types.Var]bool {
	for _, p := range pkgs {
		if p == k.conf || p.TypesInfo == nil {
			continue
		}
		for _, f := range p.Syntax {
			k.walk(p.TypesInfo, f)
		}
	}
	for changed := true; changed; {
		changed = false
		for to, from := range k.into {
			if !k.read[to] {
				continue
			}
			for _, v := range from {
				if !k.read[v] {
					k.read[v], changed = true, true
				}
			}
		}
	}
	return k.read
}

// walk notes the fields n selects, and follows a call into internal/config.
func (k *keyReads) walk(info *types.Info, n ast.Node) {
	ast.Inspect(n, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			return !k.assign(info, n)
		case *ast.CompositeLit:
			return !k.literal(info, n)
		case *ast.CallExpr:
			k.conversion(info, n)
		case *ast.SelectorExpr:
			if v := k.field(info, n); v != nil {
				k.read[v] = true
			}
		case *ast.Ident:
			k.call(info, n)
		}
		return true
	})
}

// call walks the function of internal/config that id names, once.
func (k *keyReads) call(info *types.Info, id *ast.Ident) {
	fn, ok := info.Uses[id].(*types.Func)
	if !ok {
		return
	}
	fn = fn.Origin()
	if fd := k.bodies[fn]; fd != nil && !k.seen[fn] {
		k.seen[fn] = true
		k.walk(k.conf.TypesInfo, fd.Body)
	}
}

// field is the field of a struct of internal/config that e selects, or nil.
func (k *keyReads) field(info *types.Info, e ast.Expr) *types.Var {
	sel, ok := ast.Unparen(e).(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	s := info.Selections[sel]
	if s == nil || s.Kind() != types.FieldVal {
		return nil
	}
	v, ok := s.Obj().(*types.Var)
	if !ok || v.Pkg() != k.conf.Types {
		return nil
	}
	return v.Origin()
}

// assign handles an assignment to fields of the configuration: a field that is set is not read, and what it is set to is read when it
// is. It reports whether it walked the statement.
func (k *keyReads) assign(info *types.Info, n *ast.AssignStmt) bool {
	if n.Tok != token.ASSIGN {
		return false
	}
	for i, l := range n.Lhs {
		to := k.field(info, l)
		if to == nil {
			k.walk(info, l)
		} else {
			k.walk(info, ast.Unparen(l).(*ast.SelectorExpr).X)
		}
		if len(n.Rhs) == len(n.Lhs) {
			k.flow(info, n.Rhs[i], to)
		}
	}
	if len(n.Rhs) != len(n.Lhs) {
		k.walk(info, n.Rhs[0])
	}
	return true
}

// literal handles a literal of a struct of internal/config like an assignment to its fields.
func (k *keyReads) literal(info *types.Info, n *ast.CompositeLit) bool {
	st, ok := info.TypeOf(n).Underlying().(*types.Struct)
	if !ok {
		return false
	}
	for i, e := range n.Elts {
		var to *types.Var
		if i < st.NumFields() {
			to = st.Field(i)
		}
		if kv, ok := e.(*ast.KeyValueExpr); ok {
			to, _ = info.Uses[kv.Key.(*ast.Ident)].(*types.Var)
			e = kv.Value
		}
		if to == nil || to.Pkg() != k.conf.Types {
			to = nil
		} else {
			to = to.Origin()
		}
		k.flow(info, e, to)
	}
	return true
}

// flow notes that the value of e becomes the field to: a field that e is becomes read with it. Anything else is walked as it stands.
func (k *keyReads) flow(info *types.Info, e ast.Expr, to *types.Var) {
	from := k.field(info, e)
	if from == nil || to == nil {
		k.walk(info, e)
		return
	}
	k.into[to] = append(k.into[to], from)
	k.walk(info, ast.Unparen(e).(*ast.SelectorExpr).X)
}

// conversion notes a conversion between two structs of the configuration: a field is read when its counterpart is.
func (k *keyReads) conversion(info *types.Info, n *ast.CallExpr) {
	if tv, ok := info.Types[n.Fun]; !ok || !tv.IsType() || len(n.Args) != 1 {
		return
	}
	to, ok := info.TypeOf(n.Fun).Underlying().(*types.Struct)
	if !ok {
		return
	}
	from, ok := info.TypeOf(n.Args[0]).Underlying().(*types.Struct)
	if !ok || from.NumFields() != to.NumFields() {
		return
	}
	for i := range to.NumFields() {
		if f := from.Field(i); f.Pkg() == k.conf.Types {
			k.into[to.Field(i)] = append(k.into[to.Field(i)], f)
		}
	}
}
