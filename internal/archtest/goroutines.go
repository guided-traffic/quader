package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"sort"
)

// goroutineRule is the requirement the check enforces: a panic in a format's code or in the request path is the request's failure, and
// one in the check of a stored file its row's, never the end of the process (architecture.md R-ARCH-028). net/http recovers a handler's
// goroutine only, as the job worker does a job's; a goroutine the handler, the engines or the job start is recovered by nothing unless
// it is started through internal/panics.
const goroutineRule = "R-ARCH-028"

// GoroutineTrees are the trees whose goroutines run in a request's path or run a format's code: the formats and their host, the remote
// and virtual engines, the mirror passes, the package views and their renderer, the listeners, the API and the web interface, the
// authentication and the authorization, the Bastion, and the signature verifiers; and the job that checks stored files for malware,
// whose parsers read what anyone pushed (malware-scanning.md R-MAL-047).
var GoroutineTrees = []string{
	"internal/formats", "internal/formathost", "internal/proxy", "internal/virtual", "internal/mirror", "internal/packages",
	"internal/httpserver", "internal/api", "internal/webui", "internal/files", "internal/auth", "internal/authz", "internal/bastion",
	"internal/signatures/scheme", "internal/malware/job",
}

// GoroutineExempt are trees under GoroutineTrees that are no code of a request: the conformance kit, which runs in the formats' tests.
var GoroutineExempt = []string{"internal/formats/formattest"}

// GoroutineAllowed are the go statements left bare on purpose, by "<file> <function>", each with its reason. Two kinds qualify: a
// loop of the replica's or a listener's life, started once at start-up, which reads no request and runs no format's code (a panic there
// is a defect of the replica's own code, and a process that ends and is restarted is safer than a replica that runs on without the
// loop); and a goroutine that only waits on channels or a WaitGroup, where nothing can panic. Every other go statement in the trees
// goes through panics.Go.
var GoroutineAllowed = map[string]string{
	"internal/proxy/engine.go Stop":              "waits for the background WaitGroup and closes a channel",
	"internal/proxy/invalidation/set.go Start":   "the reload loop of the replica's life",
	"internal/mirror/throttle.go acquire":        "a select on the halt and the end of the wait",
	"internal/httpserver/server.go Serve":        "the certificate reloader of the listener's life",
	"internal/webui/shared/keeper.go Start":      "the rebuild loop of the replica's life",
	"internal/auth/oidc/service.go Start":        "the discovery loops of the providers, of the replica's life",
	"internal/auth/oidc/service.go Stop":         "waits for the loops' WaitGroup and closes a channel",
	"internal/authz/engine.go Start":             "the build, watch and hint loops of the replica's life",
	"internal/bastion/guard/instance.go New":     "the flood guard's loop of the role's life",
	"internal/bastion/downloads/reporter.go Run": "the adoption loop of the download report, of the role's life",
	"internal/bastion/engine/engine.go Start":    "the janitor of the role's life",
	"internal/bastion/engine/engine.go Drain":    "waits for the background WaitGroup and closes a channel",
	"internal/bastion/server/server.go Start":    "the ops listener's health loop of the role's life",
	"internal/bastion/server/server.go runLink":  "the link, reloader, sweeper, catalogue and download loops of the role's life",
	"internal/bastion/server/server.go serve":    "a listener's accept loop; its error ends the role through the fatal channel",
}

// CheckBareGoroutines finds every go statement in the non-test files of trees (but exempt) under root that is not in allowed, and every
// entry of allowed that names no go statement any more (an allowance outlives nothing it allowed). A go statement is named by its file
// and the function it stands in; a function literal at the top of a file is named "<file>".
func CheckBareGoroutines(root string, trees, exempt []string, allowed map[string]string) ([]Violation, error) {
	used := map[string]bool{}
	var out []Violation
	for _, tree := range trees {
		err := walkSources(root, tree, false, func(rel string, content []byte) {
			if underAny(rel, exempt) {
				return
			}
			f, err := parser.ParseFile(token.NewFileSet(), rel, content, parser.SkipObjectResolution)
			if err != nil {
				out = append(out, Violation{Rule: goroutineRule, From: rel, Detail: "the file does not parse: " + err.Error()})
				return
			}
			for _, name := range bareGoroutines(rel, f) {
				if _, ok := allowed[name]; ok {
					used[name] = true
					continue
				}
				out = append(out, Violation{
					Rule: goroutineRule, From: name, To: "go",
					Detail: "start the goroutine with panics.Go, so that a panic in it is logged and contained, not the end of the process",
				})
			}
		})
		if err != nil {
			return nil, err
		}
	}
	for name := range allowed {
		if !used[name] && underAny(name, trees) {
			out = append(out, Violation{Rule: goroutineRule, From: name, Detail: "the allowance names no bare go statement any more; remove it"})
		}
	}
	sortViolations(out)
	return out, nil
}

// bareGoroutines names every go statement of f by "<file> <function>", once per function.
func bareGoroutines(rel string, f *ast.File) []string {
	var names []string
	seen := map[string]bool{}
	add := func(name string) {
		if !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok {
			ast.Inspect(d, func(n ast.Node) bool {
				if _, ok := n.(*ast.GoStmt); ok {
					add(rel)
				}
				return true
			})
			continue
		}
		ast.Inspect(fn, func(n ast.Node) bool {
			if _, ok := n.(*ast.GoStmt); ok {
				add(rel + " " + fn.Name.Name)
			}
			return true
		})
	}
	sort.Strings(names)
	return names
}
