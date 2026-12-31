package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"slices"
	"strconv"
)

// clientWriterRule is the requirement the check serves: what RemoteFetcher.Artifact writes is recorded as the caller's download
// (R-STOR-015), so a format hands it the client's response; a file it reads itself it fetches with FetchOwn.
const clientWriterRule = "R-STOR-015"

// CheckClientWriters finds, in the source files of a format's package by their names, each call of a remote's Artifact whose writer does not
// come from an http.ResponseWriter the function was handed: that parameter itself, or a value a wrapper of it was assigned to. A function
// that hands its own parameter on is one more such call: a caller in the package that gives it the address of another value is found too.
func CheckClientWriters(files map[string][]byte) ([]Violation, error) {
	fset := token.NewFileSet()
	var decls []*ast.FuncDecl
	for _, name := range slices.Sorted(maps.Keys(files)) {
		f, err := parser.ParseFile(fset, name, files[name], parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Body != nil {
				decls = append(decls, fd)
			}
		}
	}
	forwards := map[string]int{} // the position of the writer among the parameters of a function that calls Remote().Artifact
	for _, fd := range decls {
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok && callsRemoteArtifact(call) {
				if i := writerParam(fd.Type); i >= 0 {
					forwards[fd.Name.Name] = i
				}
			}
			return true
		})
	}
	var out []Violation
	for _, fd := range decls {
		client := clientWriters(fd)
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			w := -1
			if callsRemoteArtifact(call) {
				w = len(call.Args) - 1
			} else if i, ok := forwards[calledName(call)]; ok && i < len(call.Args) {
				if _, address := call.Args[i].(*ast.UnaryExpr); address { // functions of one name are not told apart, so an address alone counts
					w = i
				}
			}
			if w >= 0 && !names(call.Args[w], client) {
				at := fset.Position(call.Pos())
				out = append(out, Violation{
					Rule: clientWriterRule, From: at.Filename + ":" + strconv.Itoa(at.Line), To: "Remote().Artifact",
					Detail: "its writer is not the client's response: a file the format reads itself is fetched with FetchOwn",
				})
			}
			return true
		})
	}
	return out, nil
}

// calledName is the name of the function or method a call calls, "" for any other expression.
func calledName(call *ast.CallExpr) string {
	switch f := call.Fun.(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		return f.Sel.Name
	}
	return ""
}

// writerParam is the position of a function's http.ResponseWriter among its parameters, -1 for none.
func writerParam(t *ast.FuncType) int {
	i := 0
	for _, p := range t.Params.List {
		if isResponseWriter(p.Type) {
			return i
		}
		i += max(len(p.Names), 1)
	}
	return -1
}

func isResponseWriter(e ast.Expr) bool {
	s, ok := e.(*ast.SelectorExpr)
	return ok && s.Sel.Name == "ResponseWriter"
}

// callsRemoteArtifact reports whether call is x.Remote().Artifact(…), or the same call of a fetcher held in a variable, a parameter or a
// field: RemoteFetcher.Artifact and Resolver.Artifact alone take five arguments, and a resolver is asked for where it is used.
func callsRemoteArtifact(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Artifact" || len(call.Args) != 5 {
		return false
	}
	on, ok := sel.X.(*ast.CallExpr)
	return !ok || calledName(on) != "Resolver"
}

// clientWriters are the names of a function that hold the client's response: its parameters of the type http.ResponseWriter, those of
// its closures, and the variables assigned an expression that names one, in the order of the source.
func clientWriters(fd *ast.FuncDecl) map[string]bool {
	out := map[string]bool{}
	params := func(t *ast.FuncType) {
		for _, p := range t.Params.List {
			if isResponseWriter(p.Type) {
				for _, n := range p.Names {
					out[n.Name] = true
				}
			}
		}
	}
	params(fd.Type)
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			params(n.Type)
		case *ast.AssignStmt:
			for i, l := range n.Lhs {
				if id, ok := l.(*ast.Ident); ok && len(n.Lhs) == len(n.Rhs) && wraps(n.Rhs[i], out) {
					out[id.Name] = true
				}
			}
		}
		return true
	})
	return out
}

// wraps reports whether e is a name of set, or a literal of a wrapper, or its address, that holds one.
func wraps(e ast.Expr, set map[string]bool) bool {
	switch e := e.(type) {
	case *ast.UnaryExpr:
		return wraps(e.X, set)
	case *ast.CompositeLit:
		return names(e, set)
	case *ast.Ident:
		return set[e.Name]
	}
	return false
}

// names reports whether e names one of set, a field's key in a literal aside.
func names(e ast.Expr, set map[string]bool) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.KeyValueExpr:
			found = found || names(n.Value, set)
			return false
		case *ast.Ident:
			found = found || set[n.Name]
		}
		return !found
	})
	return found
}
