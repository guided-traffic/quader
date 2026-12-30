package archtest

import (
	"fmt"
	"go/ast"
	"go/types"
	"path"
	"strings"

	"golang.org/x/tools/go/packages"
)

// blobInTxRule is the requirement the check enforces: no object-store call runs inside a transaction (R-ARCH-019, Q-ARCH-150040).
const blobInTxRule = "R-ARCH-019"

// blobReads are the methods by which a data port reads a stored blob.
var blobReads = map[string]bool{"Open": true, "OpenRange": true, "ReaderAt": true}

// CheckNoBlobReadInTx finds a function of a format's data port that takes a transaction and reads a stored blob: itself, or through a
// function of the data ports that it calls. What reads the blob takes no transaction, and what takes one reads the row: the document's digest. A function
// literal that takes a transaction is held to the same. Test files are not loaded.
func CheckNoBlobReadInTx(module string, pkgs []*packages.Package) []Violation {
	c := blobInTx{module: module, reads: map[string]string{}, calls: map[string][]string{}}
	for _, p := range pkgs {
		if p.TypesInfo == nil || !under(strings.TrimPrefix(p.PkgPath, module+"/"), "internal/formatdata") {
			continue
		}
		for _, f := range p.Syntax {
			for _, d := range f.Decls {
				if fd, ok := d.(*ast.FuncDecl); ok && fd.Body != nil {
					c.declared(p, f, fd)
				}
			}
		}
	}
	var out []Violation
	for _, h := range c.holders {
		if at := c.reaches(h.fn, map[string]bool{}); at != "" {
			out = append(out, Violation{
				Rule: blobInTxRule, From: h.where, To: at,
				Detail: "a function that takes a transaction reads no stored blob: read the document before the transaction and compare its digest in it",
			})
		}
	}
	sortViolations(out)
	return out
}

// txHolder is a function or a function literal that takes a transaction.
type txHolder struct{ fn, where string }

type blobInTx struct {
	module  string
	reads   map[string]string   // function -> the blob read it makes itself
	calls   map[string][]string // function -> the functions it calls
	holders []txHolder
}

func (c *blobInTx) declared(p *packages.Package, f *ast.File, fd *ast.FuncDecl) {
	fn, ok := p.TypesInfo.Defs[fd.Name].(*types.Func)
	if !ok {
		return
	}
	at := func(n ast.Node) string {
		return fmt.Sprintf("%s:%d", syntaxFile(c.module, p, f), p.Fset.Position(n.Pos()).Line)
	}
	name := fn.FullName()
	if c.takesTx(p, fd.Type) {
		c.holders = append(c.holders, txHolder{fn: name, where: syntaxFile(c.module, p, f) + " " + fd.Name.Name})
	}
	c.body(p, name, fd.Body)
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		lit, ok := n.(*ast.FuncLit)
		if ok && c.takesTx(p, lit.Type) {
			own := name + "@" + at(lit)
			c.holders = append(c.holders, txHolder{fn: own, where: syntaxFile(c.module, p, f) + " " + fd.Name.Name + " (function literal)"})
			c.body(p, own, lit.Body)
		}
		return true
	})
}

// body records what the statements of one function read and call, those of its function literals among them.
func (c *blobInTx) body(p *packages.Package, name string, body *ast.BlockStmt) {
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		fn := calleeOf(p.TypesInfo, call)
		if fn == nil || fn.Pkg() == nil {
			return true
		}
		if r := c.blobRead(p, call, fn); r != "" {
			c.reads[name] = r
		} else {
			c.calls[name] = append(c.calls[name], fn.Origin().FullName())
		}
		return true
	})
}

// blobRead names the read of a stored blob that a call makes, "" for any other call: a method of *blob.Store, or of a data port's own
// interface over it, whose name says so (BlobReader, BlobOpener, BlobRanges).
func (c *blobInTx) blobRead(p *packages.Package, call *ast.CallExpr, fn *types.Func) string {
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok || !blobReads[fn.Name()] {
		return ""
	}
	t := p.TypesInfo.TypeOf(sel.X)
	if ptr, ok := t.(*types.Pointer); ok {
		t = ptr.Elem()
	}
	full := namedType(t)
	if full == c.module+"/internal/blob.Store" ||
		strings.HasPrefix(full, c.module+"/internal/formatdata/") && strings.Contains(path.Ext(full), "Blob") {
		return strings.TrimPrefix(path.Base(full), ".") + "." + fn.Name()
	}
	return ""
}

// takesTx reports whether a function has a parameter of the transaction type.
func (c *blobInTx) takesTx(p *packages.Package, ft *ast.FuncType) bool {
	for _, f := range ft.Params.List {
		if namedType(p.TypesInfo.TypeOf(f.Type)) == c.module+"/internal/meta.Tx" {
			return true
		}
	}
	return false
}

// reaches is the blob read a function makes, itself or through what it calls; "" for none.
func (c *blobInTx) reaches(fn string, seen map[string]bool) string {
	if seen[fn] {
		return ""
	}
	seen[fn] = true
	if r := c.reads[fn]; r != "" {
		return r
	}
	for _, callee := range c.calls[fn] {
		if r := c.reaches(callee, seen); r != "" {
			return r
		}
	}
	return ""
}
