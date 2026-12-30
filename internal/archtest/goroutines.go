package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"sort"
	"strconv"
	"strings"
)

// goroutineRule is the requirement the check enforces: a panic in a format's code or in the request path is the request's failure, and
// one in an item's work of a job that item's, never the end of the process (architecture.md R-ARCH-028). net/http recovers a handler's
// goroutine only, as the job worker does a job's; a goroutine the handler, the engines or the job start is recovered by nothing unless
// it is started through internal/panics.
const goroutineRule = "R-ARCH-028"

// GoroutineTrees are the trees whose goroutines run in a request's path or run a format's code: the formats and their host, the remote
// and virtual engines, the mirror passes, the package views and their renderer, the listeners, the API and the web interface, the
// authentication and the authorization, the Bastion, and the signature verifiers; and the jobs of the worker, whose parsers read what
// anyone pushed or an upstream sent.
var GoroutineTrees = []string{
	"internal/formats", "internal/formathost", "internal/proxy", "internal/virtual", "internal/mirror", "internal/packages",
	"internal/httpserver", "internal/api", "internal/webui", "internal/files", "internal/auth", "internal/authz", "internal/bastion",
	"internal/malware/job", "internal/vuln", "internal/signatures", "internal/signing", "internal/backup", "internal/blob", "internal/ci",
	"internal/jobs",
}

// GoroutineExempt are trees under GoroutineTrees that are no code of a request or a job: the formats' conformance kit, which runs in
// tests, and the reader of a command that runs without the server.
var GoroutineExempt = []string{"internal/formats/formattest", "internal/blob/offline"}

// GoroutineAllowed are the goroutines left bare on purpose, by "<file> <function>", and the callbacks of time.AfterFunc and
// context.AfterFunc, by "<file> <function> AfterFunc", each with its reason. Three kinds qualify: a
// loop of the replica's or a listener's life, started once at start-up, which reads no request and runs no format's code (a panic there
// is a defect of the replica's own code, and a process that ends and is restarted is safer than a replica that runs on without the
// loop); and a goroutine that only waits on channels or a WaitGroup, or reports or compares a time until the work beside it ends, where
// nothing can panic; and a callback that only cancels, closes, signals or sets a flag. Every other goroutine in the trees goes through
// panics.Go, and every other callback through panics.Contain.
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

	"internal/bastion/shared/valkey.go watch":         "the loop of a gauge, of the role's life",
	"internal/blob/fence.go Start":                    "the write fence's loop of the replica's life",
	"internal/blob/usagefold.go Start":                "the loop that folds the usage, of the replica's life",
	"internal/blob/gc_released.go Start":              "the loop that enqueues the collection, of the replica's life",
	"internal/blob/reconcile/signal.go Start":         "the loop that enqueues the reconciliation, of the replica's life",
	"internal/blob/history/recorder.go Start":         "the recorder's loop of the replica's life",
	"internal/signing/job/watcher.go Start":           "the loop that looks at the key files, of the replica's life",
	"internal/jobs/worker.go Start":                   "the claim, heartbeat and reaper loops of the replica's life; a run starts through panics.Go",
	"internal/jobs/worker.go Stop":                    "waits for the loops and the runs and closes a channel",
	"internal/backup/create/run.go whileTicking":      "reports progress on a timer until the wait beside it ends",
	"internal/backup/restore/restore.go whileTicking": "reports progress on a timer until the statement beside it ends",
	"internal/backup/restore/restore.go Restore":      "compares the last progress with the stall timeout until the restore ends",
	"internal/backup/verify/verify.go watchStall":     "compares the last progress with the stall timeout until the verification ends",

	"internal/blob/conformance.go checkConcurrentSameBytes": "the writers of the store's conformance kit, which tests and a command run; no replica does",

	"internal/authz/engine.go buildOnce AfterFunc":                "signals the build loop after its back-off",
	"internal/bastion/catalogue/catalogue.go Feed AfterFunc":      "signals the catalogue's loop",
	"internal/bastion/engine/disable.go bind AfterFunc":           "cancels a context",
	"internal/bastion/engine/fill.go run AfterFunc":               "cancels a fill that stalls, or sets its timer again",
	"internal/bastion/engine/forward.go newHold AfterFunc":        "cancels a context",
	"internal/bastion/engine/forward.go follow AfterFunc":         "cancels a context",
	"internal/bastion/engine/handover.go startCooldown AfterFunc": "sets a gauge",
	"internal/blob/s3/idle.go Touch AfterFunc":                    "sets a flag and cancels a context",
	"internal/formathost/name_indexes.go askSets AfterFunc":       "cancels a context",
	"internal/httpserver/server.go holdFlushing AfterFunc":        "takes an entry out of a set",
	"internal/proxy/authenticator.go leadToken AfterFunc":         "cancels a context",
	"internal/proxy/background.go link AfterFunc":                 "cancels a context with its cause",
	"internal/proxy/body.go newIdleBody AfterFunc":                "sets a flag and cancels a context",
	"internal/proxy/exchange.go underCut AfterFunc":               "cancels a context",
	"internal/proxy/flight.go detached AfterFunc":                 "cancels a context",
	"internal/proxy/flight.go runFlight AfterFunc":                "cancels a context with its cause",
	"internal/virtual/shadow_config.go askUntil AfterFunc":        "cancels a context",
	"internal/vuln/scanner/detect.go detect AfterFunc":            "cancels a context with its cause",
	"internal/vuln/scanner/scanner.go analyse AfterFunc":          "cancels a context with its cause",
	"internal/vuln/sync/fetch.go newPartTimer AfterFunc":          "its one caller sets a flag and cancels a context",
	"internal/vuln/sync/records.go acquire AfterFunc":             "wakes the waiters of a gate",
}

// CheckBareGoroutines finds every go statement, every function given to a WaitGroup's Go and every callback of time.AfterFunc and
// context.AfterFunc that does not run through internal/panics, in the non-test files of trees (but exempt) under root that is not in
// allowed, and every entry of allowed that names none any more (an allowance outlives nothing it allowed). Each is named by its file and
// the function it stands in, a callback with " AfterFunc" after it; one at the top of a file is named "<file>".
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
					Detail: "start the goroutine with panics.Go, and run a callback's work through panics.Contain, so that a panic in it is logged and contained, not the end of the process",
				})
			}
		})
		if err != nil {
			return nil, err
		}
	}
	for name := range allowed {
		if !used[name] && underAny(name, trees) {
			out = append(out, Violation{Rule: goroutineRule, From: name, Detail: "the allowance names no bare goroutine or callback any more; remove it"})
		}
	}
	sortViolations(out)
	return out, nil
}

// callback is what the name of a timer's or a context's callback ends with: an allowance for it allows no goroutine beside it.
const callback = " AfterFunc"

// bareStarts finds what a file starts on a goroutine that nothing recovers. times, contexts and helpers are the names under which the file
// imports time, context and internal/panics, empty for none.
type bareStarts struct {
	times, contexts, helpers string
	// passed are the selectors time.AfterFunc and context.AfterFunc that are the function of a call, judged there.
	passed map[*ast.SelectorExpr]bool
}

func newBareStarts(f *ast.File) *bareStarts {
	b := &bareStarts{passed: map[*ast.SelectorExpr]bool{}}
	for _, imp := range f.Imports {
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		name := path.Base(p)
		if imp.Name != nil {
			name = imp.Name.Name
		}
		switch {
		case p == "time":
			b.times = name
		case p == "context":
			b.contexts = name
		case strings.HasSuffix(p, "/internal/panics"):
			b.helpers = name
		}
	}
	return b
}

// startsBare reports what n starts bare: a go statement; a call x.Go(func() {…}) or x.Go(work), since a sync.WaitGroup recovers nothing (a
// helper that contains a panic takes more than one argument, as panics.Go does, or another kind of function); or, with what [callback], a
// function that time.AfterFunc or context.AfterFunc runs on a goroutine of its own, unless it is a literal that only calls internal/panics.
// AfterFunc handed on as a value is one as well: the callbacks it gets are not seen here.
func (b *bareStarts) startsBare(n ast.Node) (bare bool, what string) {
	switch n := n.(type) {
	case *ast.GoStmt:
		return true, ""
	case *ast.SelectorExpr:
		return b.afterFunc(n) && !b.passed[n], callback
	case *ast.CallExpr:
		sel, ok := n.Fun.(*ast.SelectorExpr)
		switch {
		case !ok:
			return false, ""
		case b.afterFunc(sel):
			b.passed[sel] = true
			return !b.contained(n.Args[len(n.Args)-1]), callback
		case sel.Sel.Name != "Go" || len(n.Args) != 1:
			return false, ""
		}
		lit, ok := n.Args[0].(*ast.FuncLit)
		return !ok || len(lit.Type.Params.List) == 0 && lit.Type.Results == nil, ""
	}
	return false, ""
}

// afterFunc reports time.AfterFunc and context.AfterFunc.
func (b *bareStarts) afterFunc(sel *ast.SelectorExpr) bool {
	x, ok := sel.X.(*ast.Ident)
	return ok && sel.Sel.Name == "AfterFunc" && x.Name != "" && (x.Name == b.times || x.Name == b.contexts)
}

// contained reports a function literal whose one statement is a call of internal/panics.
func (b *bareStarts) contained(fn ast.Expr) bool {
	lit, ok := fn.(*ast.FuncLit)
	if !ok || len(lit.Body.List) != 1 {
		return false
	}
	var e ast.Expr
	switch st := lit.Body.List[0].(type) {
	case *ast.ExprStmt:
		e = st.X
	case *ast.AssignStmt:
		e = st.Rhs[0]
	}
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	x, ok := sel.X.(*ast.Ident)
	return ok && x.Name != "" && x.Name == b.helpers
}

// bareGoroutines names every goroutine f starts bare by "<file> <function>", and every callback a timer or a context runs bare by the same
// with [callback], once per function.
func bareGoroutines(rel string, f *ast.File) []string {
	var names []string
	seen := map[string]bool{}
	b := newBareStarts(f)
	for _, d := range f.Decls {
		in := rel
		if fn, ok := d.(*ast.FuncDecl); ok {
			in = rel + " " + fn.Name.Name
		}
		ast.Inspect(d, func(n ast.Node) bool {
			if bare, what := b.startsBare(n); bare && !seen[in+what] {
				seen[in+what] = true
				names = append(names, in+what)
			}
			return true
		})
	}
	sort.Strings(names)
	return names
}
