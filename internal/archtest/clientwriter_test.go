package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// R-STOR-015: a format gives RemoteFetcher.Artifact the client's response alone, so that what is recorded as a download was sent to the
// caller. The fixture is one file of a few lines; the current tree reads the formats' sources: 0.1 s.
func TestR_STOR_015_AFormatFetchesIntoTheClientsResponseAlone(t *testing.T) {
	const src = `package fix
func direct(rq *R, w http.ResponseWriter) error { return rq.Host.Remote().Artifact(ctx, rq, p, d, w) }
func wrapped(rq *R, w http.ResponseWriter) error { return rq.Host.Remote().Artifact(ctx, rq, p, d, immutable{w}) }
func named(rq *R, w http.ResponseWriter) error {
	out := &media{ResponseWriter: w, w: "text/plain"}
	return rq.Host.Remote().Artifact(ctx, rq, p, d, out)
}
func closure(rq *R) H { return func(w http.ResponseWriter) error { return rq.Host.Remote().Artifact(ctx, rq, p, d, w) } }
func resolved(rq *R) error { var c capture; return rq.Host.Resolver().Artifact(ctx, rq, p, i, &c) }
func local(rq *R, w http.ResponseWriter) error { var c capture; return rq.Host.Remote().Artifact(ctx, rq, p, d, &c) }
func literal(rq *R, w http.ResponseWriter) error { return h.Remote().Artifact(ctx, rq, p, d, media{w: 1}) }
func handed(rq *R, c *capture) error { return h.Remote().Artifact(ctx, rq, p, d, c) }
func through(rq *R) error { var c capture; return direct(rq, &c) }
func held(rq *R) error { r := rq.Host.Remote(); var c capture; return r.Artifact(ctx, rq, p, d, &c) }
func heldForTheClient(rq *R, w http.ResponseWriter) error { r := rq.Host.Remote(); return r.Artifact(ctx, rq, p, d, w) }
func upstream(u Upstream) error { _, _, err := u.Artifact(ctx, path, 0); return err }
`
	vs, err := CheckClientWriters(map[string][]byte{"fix.go": []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, v := range vs {
		if v.Rule != clientWriterRule {
			t.Errorf("violation %s", v)
		}
		got = append(got, v.From)
	}
	if want := "fix.go:10 fix.go:11 fix.go:12 fix.go:13 fix.go:14"; strings.Join(got, " ") != want {
		t.Errorf("found %v, want %s: the five writers that are not the client's", got, want)
	}

	t.Run("the current tree", func(t *testing.T) {
		calls := 0
		for _, files := range formatSources(t) {
			fetches := false
			for _, src := range files {
				fetches = fetches || strings.Contains(string(src), "Remote().Artifact(")
			}
			if fetches {
				calls++
			}
			vs, err := CheckClientWriters(files)
			if err != nil {
				t.Fatal(err)
			}
			wantClean(t, vs)
		}
		if calls < 20 {
			t.Errorf("%d packages call Remote().Artifact: the check reads another tree", calls)
		}
	})

	// The other direction has no rule a source can be held to: FetchOwn hands out bytes, and only a reader sees that they are not the answer
	// itself. So each caller is named here, and a further one is read before it is added.
	t.Run("the callers of FetchOwn", func(t *testing.T) {
		var got []string
		for dir, files := range formatSources(t) {
			for name, src := range files {
				f, err := parser.ParseFile(token.NewFileSet(), name, src, parser.SkipObjectResolution)
				if err != nil {
					t.Fatal(err)
				}
				for _, d := range f.Decls {
					ast.Inspect(d, func(n ast.Node) bool {
						if call, ok := n.(*ast.CallExpr); ok && calledName(call) == "FetchOwn" {
							by := "a declaration"
							if fd, ok := d.(*ast.FuncDecl); ok {
								by = fd.Name.Name
							}
							got = append(got, filepath.Base(dir)+"."+by)
						}
						return true
					})
				}
			}
		}
		slices.Sort(got)
		if want := "conan.fetchManifest conan.fetchPassed conda.shardBytes oci.fetchLayer oci.heldDigest vsx.fetchVSIX"; strings.Join(got, " ") != want {
			t.Errorf("FetchOwn is called by %v, want %s: a new caller must not write the fetched file into the client's response", got, want)
		}
	})
}

// formatSources are the source files of the formats, by their package's folder and their name, tests and the kit's fakes aside.
func formatSources(t *testing.T) map[string]map[string][]byte {
	t.Helper()
	pkgs := map[string]map[string][]byte{}
	for _, pattern := range []string{"../formats/*/*.go", "../formats/*/*/*.go"} {
		files, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") || strings.Contains(file, "/formattest/") { // the kit's fakes stand for the host
				continue
			}
			src, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			dir := filepath.Dir(file)
			if pkgs[dir] == nil {
				pkgs[dir] = map[string][]byte{}
			}
			pkgs[dir][file] = src
		}
	}
	return pkgs
}
