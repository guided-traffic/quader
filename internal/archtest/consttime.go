package archtest

import (
	"go/ast"
	"go/token"
	"go/types"
	"regexp"

	"golang.org/x/tools/go/packages"
)

// constantTimeRule is the requirement the check holds: a secret a caller presents (a token, a password, a MAC, a nonce, a CSRF value, a
// browser binding) is compared in constant time or looked up by its SHA-256, never with an operator that returns at the first byte that
// differs (identity-and-authentication.md R-AUTH-023, the validation of a credential).
const constantTimeRule = "R-AUTH-023"

// secretName matches the name of a value that holds a secret, by the last identifier of an operand ("presented", "s.secret", "tok.MAC").
var secretName = regexp.MustCompile(`(?i)(secret|password|passwd|token|mac|nonce|csrf|bearer|verifier|signature)s?$`)

// byteSecretName matches the name of a byte slice that holds a secret: a derived key, a browser binding. A string of that name is a
// repository's, a project's or a map's key and no secret.
var byteSecretName = regexp.MustCompile(`(?i)(key|binding)$`)

// constantTimeTrees are the trees of the binary the check reads, and constantTimeExempt the repository's own tools among them.
var (
	constantTimeTrees  = []string{"internal", "cmd"}
	constantTimeExempt = []string{"internal/archtest", "internal/tools"}
)

// ConstantTimeAllowed are the comparisons of a value named like a secret that compare no secret, by "<file> <function>", each with its
// reason. Every other comparison of two strings or byte slices one of which is named like a secret is a violation.
var ConstantTimeAllowed = map[string]string{
	"internal/bastion/engine/pair.go pairUp":         "the SHA-256 of a published signature file, which every reader of the repository gets",
	"internal/bastion/engine/pair.go paired":         "the SHA-256 of a published signature file, which every reader of the repository gets",
	"internal/bastion/iface/wire.go valid":           "the path of a signature file in the format table, no credential",
	"internal/blob/sweep.go listAll":                 "the object store's continuation token of a listing, which the store itself handed out",
	"internal/cleanup/select.go order":               "the stored sort keys of two versions of a package, ordered for a cleanup rule",
	"internal/formats/composer/remote.go archive":    "the token of a remote Composer archive's address, the upstream's reference or its digest, no credential",
	"internal/formats/nuget/rows/reparse.go Reparse": "the stored sort key of a NuGet version and the one its package gives when it is read again",
	"internal/malware/store/store.go verdictEvents":  "the name of a malware signature in a verdict, no credential",
	"internal/packages/view/images.go earlier":       "the sort keys of two rows of a list",
	"internal/packages/view/service.go keyBatch":     "the sort keys of two rows of a list",
}

// CheckConstantTime finds, in the code of the binary, every comparison of two values of type string or []byte, neither of them a
// constant, one of them named like a secret, made with ==, !=, bytes.Equal, bytes.Compare, slices.Equal, slices.Compare,
// strings.Compare, strings.EqualFold or reflect.DeepEqual, that allowed does not name; and every entry of allowed that names no such
// comparison any more. A comparison with a constant (an empty value, a fixed prefix) compares nothing presented with anything stored.
// Test doubles (a package whose name ends in "test") are no code of the binary.
func CheckConstantTime(module string, pkgs []*packages.Package, allowed map[string]string) []Violation {
	used := map[string]bool{}
	var out []Violation
	for _, p := range pkgs {
		r := rel(module, p.PkgPath)
		if p.TypesInfo == nil || !underAny(r, constantTimeTrees) || underAny(r, constantTimeExempt) || testDouble(r) {
			continue
		}
		for _, f := range p.Syntax {
			file := r + "/" + fileBase(p, f)
			for _, d := range f.Decls {
				owner := file
				if fn, ok := d.(*ast.FuncDecl); ok {
					owner = file + " " + fn.Name.Name
				}
				ast.Inspect(d, func(n ast.Node) bool {
					name, how := secretComparison(p, n)
					if name == "" {
						return true
					}
					if _, ok := allowed[owner]; ok {
						used[owner] = true
						return true
					}
					out = append(out, Violation{
						Rule: constantTimeRule, From: owner, To: how + " " + name,
						Detail: "compare a presented secret with subtle.ConstantTimeCompare or hmac.Equal, or look it up by its SHA-256",
					})
					return true
				})
			}
		}
	}
	for owner := range allowed {
		if !used[owner] {
			out = append(out, Violation{Rule: constantTimeRule, From: owner, Detail: "the allowance names no comparison any more; remove it"})
		}
	}
	sortViolations(out)
	return out
}

// testDouble reports whether the package at rel is a test double: its last path element ends in "test" (blobtest, proxytest).
func testDouble(rel string) bool {
	last := rel
	for i := len(rel) - 1; i >= 0; i-- {
		if rel[i] == '/' {
			last = rel[i+1:]
			break
		}
	}
	return len(last) > len("test") && last[len(last)-len("test"):] == "test"
}

// secretComparison returns the secret's name and the operator when n compares two strings or byte slices, neither a constant, one named
// like a secret.
func secretComparison(p *packages.Package, n ast.Node) (name, how string) {
	a, b, how, ok := comparison(p, n)
	if !ok || !stringOrBytes(p, a) || !stringOrBytes(p, b) || isConstant(p, a) || isConstant(p, b) {
		return "", ""
	}
	if name = secretOperand(p, a); name == "" {
		name = secretOperand(p, b)
	}
	return name, how
}

// comparison returns the operands of n when n compares two values: a binary == or !=, or a call of one of the comparing functions.
func comparison(p *packages.Package, n ast.Node) (a, b ast.Expr, how string, ok bool) {
	switch x := n.(type) {
	case *ast.BinaryExpr:
		if x.Op == token.EQL || x.Op == token.NEQ {
			return x.X, x.Y, x.Op.String(), true
		}
	case *ast.CallExpr:
		fn := calledFunc(p, x)
		if fn == nil || fn.Pkg() == nil || len(x.Args) != 2 {
			return nil, nil, "", false
		}
		name := fn.Pkg().Path() + "." + fn.Name()
		switch name {
		case "bytes.Equal", "bytes.Compare", "slices.Equal", "slices.Compare", "strings.Compare", "strings.EqualFold", "reflect.DeepEqual":
			return x.Args[0], x.Args[1], name, true
		}
	}
	return nil, nil, "", false
}

// stringOrBytes reports whether e is a string or a byte slice: the values a secret is presented in. A fixed-size array is a digest.
func stringOrBytes(p *packages.Package, e ast.Expr) bool {
	t := p.TypesInfo.TypeOf(e)
	if t == nil {
		return false
	}
	switch u := t.Underlying().(type) {
	case *types.Basic:
		return u.Info()&types.IsString != 0
	case *types.Slice:
		b, ok := u.Elem().Underlying().(*types.Basic)
		return ok && b.Kind() == types.Byte
	}
	return false
}

// isConstant reports whether e is a constant or nil.
func isConstant(p *packages.Package, e ast.Expr) bool {
	tv, ok := p.TypesInfo.Types[e]
	return ok && (tv.Value != nil || tv.IsNil())
}

// secretOperand is the name that makes e a secret, "" when none does: its last identifier, or for a call its function's name or the
// first argument named like a secret ([]byte(token), Hash(token), mac(key, payload)); an argument named like a binding or a key is a
// secret whatever its type, since a call made it into the compared bytes (session.Hash(binding)).
func secretOperand(p *packages.Package, e ast.Expr) string {
	var name string
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		name = x.Name
	case *ast.SelectorExpr:
		name = x.Sel.Name
	case *ast.CallExpr:
		if n := secretOperand(p, x.Fun); n != "" {
			return n
		}
		for _, a := range x.Args {
			if n := secretOperand(p, a); n != "" {
				return n
			}
			if id, ok := ast.Unparen(a).(*ast.Ident); ok && byteSecretName.MatchString(id.Name) {
				return id.Name
			}
		}
		return ""
	case *ast.IndexExpr:
		return secretOperand(p, x.X)
	case *ast.SliceExpr:
		return secretOperand(p, x.X)
	case *ast.StarExpr:
		return secretOperand(p, x.X)
	}
	if name == "" {
		return ""
	}
	if secretName.MatchString(name) {
		return name
	}
	if t := p.TypesInfo.TypeOf(e); t != nil {
		if _, isSlice := t.Underlying().(*types.Slice); isSlice && byteSecretName.MatchString(name) {
			return name
		}
	}
	return ""
}
