//go:build integration

package importer

import (
	"context"
	"strings"
	"testing"

	imp "github.com/guided-traffic/quader/internal/importer"
	"github.com/guided-traffic/quader/test/nugetstub"
)

// nugetRow is NuGet's row of the runner cases: three versions of a package, the second unlisted in the source.
func (e *env) nugetRow() importRow {
	return importRow{
		format: "nuget",
		opts: func(token string, names ...string) imp.Options {
			return e.options("nuget", e.nugetURL, nugetTarget(rNuGet), token, names...)
		},
		name: func(what string) string { return "Imp." + strings.ToUpper(what[:1]) + what[1:] },
		seed: func(t *testing.T, name string) int {
			t.Helper()
			seedNuGet(t, e.nuget, name)
			return 3
		},
		seedOne: func(t *testing.T, name, version string) {
			t.Helper()
			if err := e.nuget.Publish(name, version, nil); err != nil {
				t.Fatal(err)
			}
		},
		wrongDigest: func(t *testing.T, name string) {
			t.Helper()
			if err := e.nuget.SetMode(nugetstub.Mode{BadDigest: []string{name}}); err != nil {
				t.Fatal(err)
			}
		},
		other: func(t *testing.T, name string) imp.Options {
			t.Helper()
			other, err := nugetstub.New(nugetstub.Config{})
			if err != nil {
				t.Fatal(err)
			}
			if err := other.Publish(name, "1.0.0", map[string]string{"Imp.Dep": "1.0.0"}); err != nil {
				t.Fatal(err)
			}
			return e.options("nuget", e.serveNuGet(other), nugetTarget(rNuGet), e.writer, name)
		},
		stored:   func(name string) int64 { return e.versions(rNuGet, name) },
		imported: e.nugetListing,
		own: func(t *testing.T) {
			t.Run("R-IMP-005 an unlisted state is never replayed where a delete would remove the version", func(t *testing.T) {
				e := e.at(t)
				const hard = "Imp.Hard"
				seedNuGet(t, e.nuget, hard)
				rep, err := e.run("nuget", e.nugetURL, nugetTarget(rNuGetHard), e.admin, hard)
				if err != nil || !rep.OK() {
					t.Fatalf("run: %v %+v", err, rep.Packages)
				}
				if got := e.versions(rNuGetHard, hard); got != 3 {
					t.Errorf("%d versions stored, want 3: the unlisted one must not have been deleted", got)
				}
				if !e.held(rNuGetHard, e.admin, hard)["1.1.0"].Listed {
					t.Error("the version was unlisted in a repository whose delete removes it")
				}
			})
		},
	}
}

// seedNuGet puts three versions of each package into a stub and unlists the second.
func seedNuGet(t *testing.T, s *nugetstub.Server, ids ...string) {
	t.Helper()
	for _, id := range ids {
		for _, v := range []string{"1.0.0", "1.1.0", "2.0.0-beta.1"} {
			if err := s.Publish(id, v, nil); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.SetListed(id, "1.1.0", false); err != nil {
			t.Fatal(err)
		}
	}
}

// held reads what the target's registration says of a package.
func (e *env) held(repo, token, name string) map[string]imp.Held {
	e.t.Helper()
	f, _, dst := e.build("nuget", e.nugetURL, nugetTarget(repo), token)
	h, _, err := f.Held(context.Background(), dst, name)
	if err != nil {
		e.t.Fatal(err)
	}
	return h
}

// nugetListing is what NuGet's import carries beside the versions (R-IMP-005): a token that cannot read the configuration cannot know
// that a delete only unlists, so the unlisted state is not kept and the report says so; the same import with a token that reads it
// unlists the version, skips every version and writes no publish event.
func (e *env) nugetListing(t *testing.T, rep *imp.Report, name string) {
	t.Helper()
	if !e.held(rNuGet, e.writer, name)["1.1.0"].Listed {
		t.Error("the unlisted version was unlisted by a token that could not read the repository's deleteMode")
	}
	if notes := strings.Join(pkgOf(t, rep, name).Notes, "|"); !strings.Contains(notes, "1.1.0") {
		t.Errorf("notes %q do not name the unlisted version that was not kept", notes)
	}
	before := e.published()
	rep, err := e.run("nuget", e.nugetURL, nugetTarget(rNuGet), e.admin, name)
	if err != nil || !rep.OK() {
		t.Fatalf("the run with a token that reads the configuration: %v %+v", err, rep.Packages)
	}
	if got := pkgOf(t, rep, name).Count(imp.OutcomeSkipped); got != 3 {
		t.Errorf("%d skipped, want 3", got)
	}
	held := e.held(rNuGet, e.admin, name)
	if held["1.1.0"].Listed || !held["1.0.0"].Listed {
		t.Errorf("listing after the run with a token that reads the configuration: 1.1.0 listed %v, 1.0.0 listed %v", held["1.1.0"].Listed, held["1.0.0"].Listed)
	}
	if got := e.published() - before; got != 0 {
		t.Errorf("it wrote %d publish events", got)
	}
}
