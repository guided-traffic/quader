package archtest

import (
	"go/ast"
	"go/types"
	"regexp"
	"slices"

	"golang.org/x/tools/go/packages"
)

// formatKeysRule is the requirement the check holds: a format's code asks for a signature through its data port and never holds a
// value from which a private key can be read (repositories-and-proxy.md R-REPO-080, Q-ARCH-1503).
const formatKeysRule = "R-REPO-080"

// formatKeysTree is the code of the formats: the format packages and their leaves.
const formatKeysTree = "internal/formats"

// custodyPkg is the key custody, which a format's code does not import: its SigningKey carries the opened secret.
const custodyPkg = "internal/repokeys"

// formatKeyTypes are the types of an opened private key, by "<package path>.<name>"; a path of the module's own is relative to it:
// the private keys of the standard library's signature algorithms, the custody's opened key and the opened OpenPGP key.
func formatKeyTypes() []string {
	return []string{
		"crypto/rsa.PrivateKey", "crypto/ecdsa.PrivateKey", "crypto/ed25519.PrivateKey",
		custodyPkg + ".SigningKey", "internal/openpgp.Key",
	}
}

// FormatSignersAllowed are the methods of a format's interfaces (its data port) that hand the format a crypto.Signer, by
// "<package>.<interface>.<method>", each with its reason. The value is no key type (repokeys.Opaque), which a unit test of the port holds,
// since no static check sees the dynamic type behind the interface.
var FormatSignersAllowed = map[string]string{
	"internal/formats/apk.Store.Signers": "apk's own index writers (apkindex, adb) take a crypto.Signer per key and sign two files with " +
		"one set of keys; the port hands out repokeys.Opaque (TestR_APK_012_ThePortsSignersSignTheIndexesAsTheKeysDid)",
}

// CheckFormatKeys finds, in the format packages under internal/formats, an import of the custody; every expression, declaration and
// field whose type is or holds (through a pointer, a slice, an array, a map or a channel) an opened private key, one violation per file
// and type; every field of bytes named like a private key's (Secret, PrivateKey, Seed); and every method of an interface the package declares whose result is or holds a crypto.Signer (in a field of a struct, too)
// that allowed does not name, and every entry of allowed that names no such method any more. A format's code gets a signature from its
// data port, or a crypto.Signer that is no key type where its own writer takes one (apk's indexes, repokeys.Opaque). Test doubles (a
// package whose name ends in "test") hold keys to sign their fixtures and are not checked; test files are not loaded.
func CheckFormatKeys(module string, pkgs []*packages.Package, allowed map[string]string) []Violation {
	used := map[string]bool{}
	var out []Violation
	for _, p := range pkgs {
		r := rel(module, p.PkgPath)
		if p.TypesInfo == nil || !under(r, formatKeysTree) || testDouble(r) {
			continue
		}
		if _, ok := p.Imports[module+"/"+custodyPkg]; ok {
			out = append(out, Violation{
				Rule: formatKeysRule, From: r, To: custodyPkg,
				Detail: "a format reads its keys through its data port, never from the custody",
			})
		}
		seen := map[string]bool{}
		note := func(n ast.Node, t types.Type) {
			name := heldKey(module, t)
			if name == "" {
				return
			}
			from := r + "/" + baseName(p.Fset.Position(n.Pos()).Filename)
			if seen[from+" "+name] {
				return
			}
			seen[from+" "+name] = true
			out = append(out, Violation{
				Rule: formatKeysRule, From: from, To: name,
				Detail: "a format's code holds no private key: ask the data port for the signature (Q-ARCH-1503)",
			})
		}
		for e, tv := range p.TypesInfo.Types {
			note(e, tv.Type)
		}
		for id, obj := range p.TypesInfo.Defs {
			if obj == nil {
				continue
			}
			note(id, obj.Type())
			if v, ok := obj.(*types.Var); ok && v.IsField() && secretField(v) {
				out = append(out, Violation{
					Rule: formatKeysRule, From: r + "/" + baseName(p.Fset.Position(id.Pos()).Filename), To: "field " + v.Name(),
					Detail: "a format's value carries no private key's bytes: the data port signs (Q-ARCH-1503)",
				})
			}
		}
		for _, m := range signerMethods(p.Types) {
			owner := r + "." + m
			if _, ok := allowed[owner]; ok {
				used[owner] = true
				continue
			}
			out = append(out, Violation{
				Rule: formatKeysRule, From: owner, To: "crypto.Signer",
				Detail: "a data port signs and returns the signature; a crypto.Signer it hands out is repokeys.Opaque and named in FormatSignersAllowed",
			})
		}
	}
	for owner := range allowed {
		if !used[owner] {
			out = append(out, Violation{Rule: formatKeysRule, From: owner, Detail: "the allowance names no method any more; remove it"})
		}
	}
	sortViolations(out)
	return out
}

// signerMethods are "<interface>.<method>" of the interfaces the package declares whose method returns a crypto.Signer or a value that
// holds one, sorted.
func signerMethods(pkg *types.Package) []string {
	if pkg == nil {
		return nil
	}
	var out []string
	for _, name := range pkg.Scope().Names() {
		tn, ok := pkg.Scope().Lookup(name).(*types.TypeName)
		if !ok {
			continue
		}
		iface, ok := tn.Type().Underlying().(*types.Interface)
		if !ok {
			continue
		}
		for m := range iface.Methods() {
			if sig, ok := m.Type().(*types.Signature); ok && holdsSigner(sig.Results(), 0) {
				out = append(out, name+"."+m.Name())
			}
		}
	}
	return out
}

// holdsSigner reports whether t is or holds a crypto.Signer: through a pointer, a slice, an array, a map, a tuple, or the fields of a
// struct, two structs deep.
func holdsSigner(t types.Type, depth int) bool {
	switch u := types.Unalias(t).(type) {
	case *types.Pointer:
		return holdsSigner(u.Elem(), depth)
	case *types.Slice:
		return holdsSigner(u.Elem(), depth)
	case *types.Array:
		return holdsSigner(u.Elem(), depth)
	case *types.Map:
		return holdsSigner(u.Key(), depth) || holdsSigner(u.Elem(), depth)
	case *types.Tuple:
		for i := range u.Len() {
			if holdsSigner(u.At(i).Type(), depth) {
				return true
			}
		}
	case *types.Named:
		if obj := u.Obj(); obj.Pkg() != nil && obj.Pkg().Path() == "crypto" && obj.Name() == "Signer" {
			return true
		}
		if st, ok := u.Underlying().(*types.Struct); ok && depth < 2 {
			for f := range st.Fields() {
				if holdsSigner(f.Type(), depth+1) {
					return true
				}
			}
		}
	}
	return false
}

// secretFieldNames are the names of a field of bytes that would carry a private key (the custody's Secret, a key's Seed). A string of
// such a name is an upstream's credential (an AWS secret), which a format's code sends and does not sign with.
var secretFieldNames = regexp.MustCompile(`^(Secret|PrivateKey|Seed)$`)

// secretField reports whether a field is named like a private key's bytes and holds bytes.
func secretField(v *types.Var) bool {
	if !secretFieldNames.MatchString(v.Name()) {
		return false
	}
	u, ok := v.Type().Underlying().(*types.Slice)
	if !ok {
		return false
	}
	b, ok := u.Elem().Underlying().(*types.Basic)
	return ok && b.Kind() == types.Byte
}

// heldKey is the name of the private key type t is or holds, "" for none.
func heldKey(module string, t types.Type) string {
	for t != nil {
		switch u := t.(type) {
		case *types.Alias:
			t = types.Unalias(u)
		case *types.Pointer:
			t = u.Elem()
		case *types.Slice:
			t = u.Elem()
		case *types.Array:
			t = u.Elem()
		case *types.Chan:
			t = u.Elem()
		case *types.Map:
			if n := heldKey(module, u.Key()); n != "" {
				return n
			}
			t = u.Elem()
		case *types.Tuple:
			for i := range u.Len() {
				if n := heldKey(module, u.At(i).Type()); n != "" {
					return n
				}
			}
			return ""
		case *types.Named:
			obj := u.Obj()
			if obj.Pkg() == nil {
				return ""
			}
			name := rel(module, obj.Pkg().Path()) + "." + obj.Name()
			if slices.Contains(formatKeyTypes(), name) {
				return name
			}
			return ""
		default:
			return ""
		}
	}
	return ""
}
