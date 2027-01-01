package archtest

import (
	"fmt"
	"go/ast"
	"go/types"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

// lockWaitRule is the requirement the check enforces: a wait for another change says what is busy, so a statement whose only work is to
// take the lock of a row runs through postgres.LockWait (architecture.md R-ARCH-019, Q-ARCH-48850).
const lockWaitRule = "R-ARCH-019"

// unwordedWait is why a statement that only locks runs without the words of a wait: the reason, and the functions it holds for.
type unwordedWait struct{ reason, by string }

var (
	// lockClause is a row lock of a statement with what it does when another transaction holds the row.
	lockClause = regexp.MustCompile(`\bFOR\s+(?:NO\s+KEY\s+UPDATE|KEY\s+SHARE|UPDATE|SHARE)\b(?:\s+OF\s+\w+(?:\s*,\s*\w+)*)?(\s+(?:NOWAIT|SKIP\s+LOCKED)\b)?`)
	// tableLock is the statement that locks a table whole; it writes nothing.
	tableLock = regexp.MustCompile(`(?m)^\s*LOCK\s+TABLE\b`)
	// sqlWrite is a word of a statement that writes, once its lock clauses are gone.
	sqlWrite = regexp.MustCompile(`\b(?:INSERT|UPDATE|DELETE|MERGE)\b`)
	// sqlQuoted is a string literal.
	sqlQuoted = regexp.MustCompile(`'[^']*'`)
)

// lockOnlyStatements are the named statements of the queries tree below root that lock rows or a table, wait for it and write nothing.
func lockOnlyStatements(root string) (map[string]bool, error) {
	files, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(keysetQueries), "*.sql"))
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, f := range files {
		b, err := os.ReadFile(f) //nolint:gosec // G304: a file of the module's own queries tree
		if err != nil {
			return nil, err
		}
		text := string(b)
		heads := sqlcName.FindAllStringSubmatchIndex(text, -1)
		for i, h := range heads {
			end := len(text)
			if i+1 < len(heads) {
				end = heads[i+1][0]
			}
			if onlyLocks(text[h[1]:end]) {
				out[text[h[2]:h[3]]] = true
			}
		}
	}
	return out, nil
}

// onlyLocks reports whether the statement takes a lock of rows or of a table it waits for and writes nothing.
func onlyLocks(sql string) bool {
	sql = strings.ToUpper(sqlQuoted.ReplaceAllString(stripSQLComments(sql), "''"))
	if tableLock.MatchString(sql) {
		return !strings.Contains(sql, "NOWAIT")
	}
	waits := slices.ContainsFunc(lockClause.FindAllStringSubmatch(sql, -1), func(m []string) bool { return m[1] == "" })
	return waits && !sqlWrite.MatchString(lockClause.ReplaceAllString(sql, ""))
}

// CheckLockWaits finds the use of a statement that only locks rows outside LockWait.Take and postgres.TakeRows, in a function the list
// unworded does not name for it. Such a wait would answer database_timeout, which sends an administrator to a database that is well.
// Test files are not loaded. An entry that holds for no use is named too.
func CheckLockWaits(root, module string, pkgs []*packages.Package, unworded map[string][]unwordedWait) ([]Violation, error) {
	locks, err := lockOnlyStatements(root)
	if err != nil {
		return nil, err
	}
	c := lockWaitCheck{module: module, locks: locks, unworded: unworded, used: map[string]bool{}}
	for _, p := range pkgs {
		from := rel(module, p.PkgPath)
		if p.TypesInfo == nil || underAny(from, unchecked()) || from == "internal/meta/postgres/q" {
			continue
		}
		for _, f := range p.Syntax {
			for _, d := range f.Decls {
				if fn, ok := d.(*ast.FuncDecl); ok && fn.Body != nil {
					c.function(p, f, fn)
				}
			}
		}
	}
	for name, entries := range unworded {
		for _, e := range entries {
			for by := range strings.SplitSeq(e.by, ", ") {
				if !c.used[name+" "+by] {
					c.out = append(c.out, Violation{
						Rule: lockWaitRule, From: by, To: name,
						Detail: "the list of the waits without words names a use that does not exist; drop it",
					})
				}
			}
		}
	}
	sortViolations(c.out)
	return c.out, nil
}

// lockWaitCheck is one run of [CheckLockWaits].
type lockWaitCheck struct {
	module   string
	locks    map[string]bool
	unworded map[string][]unwordedWait
	used     map[string]bool // "<statement> <function>" of the list that a use matched
	out      []Violation
}

// function checks the uses of the locking statements in fn, a method value too.
func (c *lockWaitCheck) function(p *packages.Package, f *ast.File, fn *ast.FuncDecl) {
	worded := map[ast.Node]bool{} // the arguments of a Take or a TakeRows
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if worded[n] {
			return false
		}
		switch n := n.(type) {
		case *ast.CallExpr:
			if c.takes(p, n) {
				for _, a := range n.Args {
					worded[a] = true
				}
			}
		case *ast.Ident:
			obj, ok := p.TypesInfo.Uses[n].(*types.Func)
			if ok && obj.Pkg() != nil && rel(c.module, obj.Pkg().Path()) == "internal/meta/postgres/q" && c.locks[obj.Name()] {
				c.use(p, f, fn, obj.Name())
			}
		}
		return true
	})
}

// takes reports whether the call is of LockWait.Take or postgres.TakeRows.
func (c *lockWaitCheck) takes(p *packages.Package, call *ast.CallExpr) bool {
	var id *ast.Ident
	switch fun := ast.Unparen(call.Fun).(type) {
	case *ast.SelectorExpr:
		id = fun.Sel
	case *ast.Ident:
		id = fun
	default:
		return false
	}
	obj, ok := p.TypesInfo.Uses[id].(*types.Func)
	return ok && (obj.Name() == "Take" || obj.Name() == "TakeRows") && obj.Pkg() != nil && rel(c.module, obj.Pkg().Path()) == "internal/meta/postgres"
}

// use checks one use of the statement name in fn against the list.
func (c *lockWaitCheck) use(p *packages.Package, f *ast.File, fn *ast.FuncDecl, name string) {
	by := functionName(p, fn)
	for _, e := range c.unworded[name] {
		if slices.Contains(strings.Split(e.by, ", "), by) {
			c.used[name+" "+by] = true
			return
		}
	}
	c.out = append(c.out, Violation{
		Rule: lockWaitRule, From: rel(c.module, p.PkgPath) + "/" + fileBase(p, f), To: name,
		Detail: fmt.Sprintf("%s takes a row lock without words for the wait: run the statement through postgres.TakeRows or LockWait.Take, "+
			"or name the function in unwordedWaits with the reason", by),
	})
}

// functionName is how the list names a function: the package's name, the receiver's type for a method, and its name.
func functionName(p *packages.Package, fn *ast.FuncDecl) string {
	name := p.Name + "."
	if fn.Recv != nil && len(fn.Recv.List) == 1 {
		t := fn.Recv.List[0].Type
		if s, ok := t.(*ast.StarExpr); ok {
			t = s.X
		}
		if id, ok := t.(*ast.Ident); ok {
			name += id.Name + "."
		}
	}
	return name + fn.Name.Name
}
