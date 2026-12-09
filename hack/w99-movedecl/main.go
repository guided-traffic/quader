// Command w99-movedecl moves Go declarations from one package of this module into another and rewrites every use, so that a
// package split is a command and not a hand edit (W99-S of docs/projektplan/plans/w99-plan.md). It is a development aid under
// hack/: nothing of it enters the product.
//
//	go run ./hack/w99-movedecl -from internal/cluster -to internal/cluster/kv -files 'valkey*.go,limiter*.go'
//	go run ./hack/w99-movedecl -from internal/httpserver -to internal/httpserver/caller -files principal.go -decls PrincipalFrom
//	go run ./hack/w99-movedecl -all          # the whole W99-S split, in its order
//	go run ./hack/w99-movedecl -all -paths   # then the mentions of the moved files' paths in the Markdown pages
//
// A move takes the files of the from-package whose base names match -files (their tests included when the pattern matches them)
// and the top-level declarations -decls names out of the files that stay (a type with its methods). It writes them into the
// to-package's directory, qualifies every use in every package of the module (the from-package itself and the moved code's uses
// of what stays included), adds and drops the imports, and formats the files it wrote with the repository's import grouping.
// Identifiers keep their names; only the qualifier changes, except where -export renames an unexported declaration the other
// half uses or a moved one whose name would stutter in the to-package. -keep leaves a declaration of a moved file behind, and -wrap wraps a field's values in a call of the to-package.
// Every file is read whatever its build constraints: the packages are type-checked under the plain build and under Linux with
// the repository's test tags, and a file none of them includes is rewritten from its syntax.
//
// It is idempotent: a second run finds nothing to move and changes nothing. On a branch that predates the split and was rebased
// onto it, it also qualifies the uses that branch added (a use of a moved name through the old package, which no longer
// declares it), and gives a use of an old name -export renamed the new one. What it cannot rewrite it prints as "needs a hand edit" and leaves: an unexported name used across the split
// that -export does not rename, and a test file's helper used by a test on the other side.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// move is one step of a split: the declarations that leave From for To, both directories relative to the module's root.
type move struct {
	From, To string
	// Files are glob patterns (path.Match) of base names in From; every file that matches moves whole.
	Files []string
	// Decls are top-level names declared in the files that stay; each moves out of its file, a type with its methods.
	Decls []string
	// Keep are top-level names declared in a file that moves which stay, each with the file of From it is appended to.
	Keep map[string]string
	// Export renames declarations of From that the other half uses and that are unexported, or that move and whose name
	// would stutter in To: "name" (a top-level name) or "Type.member" (a field or a method) to the new name, at the
	// declaration, its doc comment's first word, every use and the qualified mentions in comments and Markdown.
	Export map[string]string
	// Wrap wraps the value of a field in every composite literal of a type in a call of a function of To, once.
	Wrap []wrap
	// Alias is the local name a file gives To where the package's own name is taken there (internal/api/v1 has a function
	// caller); empty means the names of To's parent and To joined.
	Alias string
}

// wrap names a field of a type ("internal/httpserver.Chain", "Authenticate") whose values are wrapped in a call of the
// to-package's function Func.
type wrap struct{ Type, Field, Func string }

// w99Split is the package split of W99-S (docs/projektplan/plans/w99-plan.md, section 2.1 item 3), in the order it is applied:
// what the Bastion's binary needs of the three platform packages leaves the half only the main installation uses. What it
// leaves to a hand edit is the commit after its output: the Valkey's typed Pub/Sub, stage 6 of the chain and its context
// keys, the copies of a few test helpers, the package comments and the guard.
func w99Split() []move {
	return []move{
		// The Valkey client, its degradation and the limiters (R-ARCH-031, R-BAS-034) leave the change log, the leases, the
		// locks and the replica registry, which are PostgreSQL's.
		{From: "internal/cluster", To: "internal/cluster/kv", Files: []string{"valkey*.go", "limiter*.go"}},
		// The caller of a request (the principal, its credential and the context that carries it) and the source of an audit
		// event leave the listeners, the chain and the problem rendering. Stage 6 of the chain becomes caller.Stage, which
		// every chain that authenticates is given.
		{
			From: "internal/httpserver", To: "internal/httpserver/caller",
			Files: []string{"principal.go", "audit.go", "content_session_test.go"},
			Decls: []string{
				"PrincipalFrom", "WithPrincipal", "WithPrincipalNote", "SessionAuthenticated", "ContentWriterFor",
				"WithBastion", "BastionFrom",
			},
			Wrap:  []wrap{{Type: "internal/httpserver.Chain", Field: "Authenticate", Func: "Stage"}},
			Alias: "httpcaller",
		},
		// The object-store port (its errors, metadata and listing types) leaves the main installation's blob store; its
		// interface and its object's description are object.Store and object.Info there.
		{
			From: "internal/blob", To: "internal/blob/object", Files: []string{"objects.go"},
			Export: map[string]string{ //nolint:gosec // G101: names of declarations, no credential
				"credentialCode": "CredentialCode",
				"ObjectStore":    "Store", "ObjectInfo": "Info",
			},
		},
		// The backup target and the restore's blob sink leave the S3 client the Bastion's cache uses; what both halves use of
		// the client (its API, bucket, configuration, the idle watch of a transfer, the error mapping) is exported.
		{
			From: "internal/blob/s3", To: "internal/blob/s3/s3target", Files: []string{"target*.go", "blobsink*.go"},
			Keep: map[string]string{"copySource": "copy.go"},
			Export: map[string]string{
				"Client.api": "API", "Client.bucket": "Bucket", "Client.cfg": "Config", "Client.idle": "IdleTimeout",
				"Client.long": "LongAPI", "Client.sse": "SSE", "Client.watch": "Watch",
				"sseFields": "SSE", "sseFields.mode": "Mode", "sseFields.key": "Key", "sseFields.bucket": "Bucket",
				"idle": "Idle", "newIdle": "NewIdle", "idle.touch": "Touch", "idle.stalled": "Stalled",
				"seeker": "Seeker", "seeker.rs": "RS", "seeker.w": "W",
				"body": "Body", "body.w": "W", "body.cancel": "Cancel", "body.op": "Op", "body.key": "Key",
				"mapError": "MapError", "sizeOf": "SizeOf", "lowerKeys": "LowerKeys", "copySource": "CopySource",
			},
		},
	}
}

func main() {
	var (
		all   = flag.Bool("all", false, "apply the whole W99-S split (w99Split), in its order")
		paths = flag.Bool("paths", false, "rewrite the mentions of the moved files' paths in the Markdown pages instead of moving code")
		from  = flag.String("from", "", "the from-package's directory, relative to the module's root")
		to    = flag.String("to", "", "the to-package's directory, relative to the module's root")
		files = flag.String("files", "", "comma-separated glob patterns of base names in -from that move whole")
		decls = flag.String("decls", "", "comma-separated top-level names that move out of the files that stay")
		keep  = flag.String("keep", "", "comma-separated name=file: a declaration of a moved file that stays, appended to that file of -from")
		exp   = flag.String("export", "", "comma-separated name=New or Type.member=New: an unexported declaration of -from renamed")
		wraps = flag.String("wrap", "", "comma-separated dir.Type.Field=Func: the field's values wrapped in a call of -to's Func")
		alias = flag.String("alias", "", "the local name of -to where its own name is taken")
	)
	flag.Parse()
	var moves []move
	switch {
	case *all && (*from != "" || *to != ""):
		fail(errors.New("-all takes no -from or -to"))
	case *all:
		moves = w99Split()
	case *from == "" || *to == "":
		fail(errors.New("give -from and -to, or -all"))
	default:
		m := move{
			From: filepath.ToSlash(*from), To: filepath.ToSlash(*to), Files: list(*files), Decls: list(*decls),
			Keep: pairs(*keep), Export: pairs(*exp), Alias: *alias,
		}
		for field, fn := range pairs(*wraps) {
			i := strings.LastIndex(field, ".")
			if i < 0 {
				fail(fmt.Errorf("-wrap %s: want dir.Type.Field=Func", field))
			}
			m.Wrap = append(m.Wrap, wrap{Type: field[:i], Field: field[i+1:], Func: fn})
		}
		moves = []move{m}
	}
	wd, err := os.Getwd()
	if err != nil {
		fail(err)
	}
	root, modPath, err := findModule(wd)
	if err != nil {
		fail(err)
	}
	for _, m := range moves {
		if *paths {
			err = rewritePaths(root, modPath, m, os.Stdout)
		} else {
			err = run(root, modPath, m, os.Stdout)
		}
		if err != nil {
			fail(fmt.Errorf("%s -> %s: %w", m.From, m.To, err))
		}
	}
}

// pairs parses a comma-separated list of key=value.
func pairs(s string) map[string]string {
	out := map[string]string{}
	for _, kv := range list(s) {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			fail(fmt.Errorf("%s: want key=value", kv))
		}
		out[k] = v
	}
	return out
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "w99-movedecl:", err)
	os.Exit(1)
}

func list(s string) []string {
	var out []string
	for _, f := range strings.Split(s, ",") {
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}

// findModule returns the directory of the go.mod at or above dir and the module's path.
func findModule(dir string) (root, modPath string, err error) {
	for d := dir; ; d = filepath.Dir(d) {
		data, err := os.ReadFile(filepath.Join(d, "go.mod")) //nolint:gosec // the go.mod above the working directory
		if err == nil {
			p := modulePath(data)
			if p == "" {
				return "", "", fmt.Errorf("%s/go.mod names no module", d)
			}
			return d, p, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", "", err
		}
		if filepath.Dir(d) == d {
			return "", "", errors.New("no go.mod at or above the working directory")
		}
	}
}

// modulePath returns the path of the module line of a go.mod, "" when it has none.
func modulePath(gomod []byte) string {
	for _, line := range strings.Split(string(gomod), "\n") {
		if f := strings.Fields(line); len(f) == 2 && f[0] == "module" {
			return strings.Trim(f[1], `"`)
		}
	}
	return ""
}

// logf prints a line of the tool's report.
func logf(w io.Writer, format string, args ...any) {
	fmt.Fprintf(w, format+"\n", args...)
}
