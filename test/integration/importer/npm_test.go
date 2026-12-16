//go:build integration

package importer

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	imp "github.com/guided-traffic/quader/internal/importer"
	"github.com/guided-traffic/quader/test/npmstub"
)

// npmRow is npm's row of the runner cases: three versions of a package, the last a pre-release under the dist-tag beta.
func (e *env) npmRow() importRow {
	return importRow{
		format: "npm",
		opts: func(token string, names ...string) imp.Options {
			return e.options("npm", e.npmURL, npmTarget(rNPM), token, names...)
		},
		name: func(what string) string { return "imp-" + what },
		seed: func(t *testing.T, name string) int {
			t.Helper()
			seedNPM(t, e.npm, name)
			return 3
		},
		seedOne: func(t *testing.T, name, version string) {
			t.Helper()
			if err := e.npm.Publish(name, version, nil); err != nil {
				t.Fatal(err)
			}
		},
		wrongDigest: func(t *testing.T, name string) {
			t.Helper()
			if err := e.npm.SetMode(npmstub.Mode{BadIntegrity: []string{name}}); err != nil {
				t.Fatal(err)
			}
		},
		other: func(t *testing.T, name string) imp.Options {
			t.Helper()
			other, err := npmstub.New(npmstub.Config{})
			if err != nil {
				t.Fatal(err)
			}
			if err := other.Publish(name, "1.0.0", map[string]string{"left-pad": "^1.0.0"}); err != nil {
				t.Fatal(err)
			}
			return e.options("npm", e.serveNPM(other), npmTarget(rNPM), e.writer, name)
		},
		stored: func(name string) int64 { return e.versions(rNPM, name) },
		// The dist-tags of the source (R-IMP-005).
		imported: func(t *testing.T, _ *imp.Report, name string) {
			t.Helper()
			tags, _ := e.document(rNPM, name, e.writer)["dist-tags"].(map[string]any)
			if tags["latest"] != "1.1.0" || tags["beta"] != "2.0.0-beta.1" {
				t.Errorf("dist-tags %v, want latest 1.1.0 and beta 2.0.0-beta.1", tags)
			}
		},
		own: e.npmCases,
	}
}

// seedNPM puts three versions of each package into a stub, the last under the dist-tag beta.
func seedNPM(t *testing.T, s *npmstub.Server, names ...string) {
	t.Helper()
	for _, name := range names {
		for _, v := range []struct {
			version string
			tags    []string
		}{{"1.0.0", nil}, {"1.1.0", nil}, {"2.0.0-beta.1", []string{"beta"}}} {
			if err := s.Publish(name, v.version, nil, v.tags...); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// document reads the package document a repository serves.
func (e *env) document(repo, name, token string) map[string]any {
	e.t.Helper()
	a := e.st.Do(e.rep, "GET", "/api/npm/it/"+repo+"/"+strings.ReplaceAll(name, "/", "%2f"), token, nil)
	if a.Status != 200 {
		e.t.Fatalf("GET %s: %d %s", name, a.Status, a.Body)
	}
	var doc map[string]any
	if err := json.Unmarshal(a.Body, &doc); err != nil {
		e.t.Fatal(err)
	}
	return doc
}

// npmCases are the cases of the importer that npm alone shows: a token the target does not know, the state file of a run that was cut
// short, and a source without a search endpoint.
func (e *env) npmCases(t *testing.T) {
	t.Run("R-IMP-006 a token the target does not know stops the run before a package is read", func(t *testing.T) {
		e := e.at(t)
		_, err := e.run("npm", e.npmURL, npmTarget(rNPM), "qdr_pat_doesnotexist", "imp-full")
		if err == nil || !strings.Contains(err.Error(), "not usable") {
			t.Errorf("unknown token: %v, want the target is not usable", err)
		}
	})
	t.Run("R-IMP-007 a run that was cut short resumes from its state file without duplicates or gaps", func(t *testing.T) {
		e := e.at(t)
		names := []string{"@imp/resume", "imp-resume-a", "imp-resume-b"}
		seedNPM(t, e.npm, names...)
		state := filepath.Join(t.TempDir(), "state.jsonl")
		open := func() *imp.Journal {
			j, err := imp.OpenJournal(state, "npm", e.npmURL, npmTarget(rNPM))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = j.Close() })
			return j
		}
		before := e.published()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		o := e.options("npm", e.npmURL, npmTarget(rNPM), e.writer, names...)
		o.Concurrency, o.Journal = 1, open()
		// The first package's three versions and the second's first are published before the cut.
		cutAfter(o.Target, 4, cancel)
		rep, err := imp.Run(ctx, o)
		if err == nil {
			t.Fatal("the run was cut short and returned no error")
		}
		if got := e.published() - before; got != 4 {
			t.Fatalf("after the cut: %d versions published, want 4", got)
		}
		if rep.OK() {
			t.Fatal("a cut run reports no problem")
		}
		o2 := e.options("npm", e.npmURL, npmTarget(rNPM), e.writer, names...)
		o2.Concurrency, o2.Journal = 1, open()
		rep, err = imp.Run(context.Background(), o2)
		if err != nil || !rep.OK() {
			t.Fatalf("the resumed run: %v %+v", err, rep.Packages)
		}
		if !pkgOf(t, rep, "@imp/resume").Resumed {
			t.Error("the package that was complete before the cut was read again")
		}
		if got := pkgOf(t, rep, "imp-resume-a"); got.Count(imp.OutcomeSkipped) != 1 || got.Count(imp.OutcomeImported) != 2 {
			t.Errorf("imp-resume-a after the resume: %+v", got.Versions)
		}
		if got := e.published() - before; got != 9 {
			t.Errorf("%d versions published in all, want 9: none twice, none missing", got)
		}
		for _, name := range names {
			if got := e.versions(rNPM, name); got != 3 {
				t.Errorf("%s: %d versions, want 3", name, got)
			}
		}
	})
	t.Run("R-IMP-003 the registry's search adds the names it finds to the given ones", func(t *testing.T) {
		e := e.at(t)
		seedNPM(t, e.npm, "imp-search-a", "imp-search-b")
		o := e.options("npm", e.npmURL, npmTarget(rNPM), e.writer, "imp-search-a")
		q := "imp-search"
		o.Search = &q
		rep, err := imp.Run(context.Background(), o)
		if err != nil || !rep.OK() {
			t.Fatalf("%v %+v", err, rep)
		}
		if len(rep.Packages) != 2 || e.versions(rNPM, "imp-search-a") != 3 || e.versions(rNPM, "imp-search-b") != 3 {
			t.Errorf("packages %+v, want imp-search-a and imp-search-b once each with their versions", rep.Packages)
		}
	})
}
