package authz

import (
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_AUTHZ_005_APathPatternInsideAPackageIsRefusedAtTheSave: path patterns name packages and folders, never a version or a
// file of one (Q-AUTHZ-255). A policy refuses such a pattern at the pattern with 422 invalid_pattern and a sentence that names the
// package's path, an exposure rule does the same for its repository, and the decision point answers the question for a token scope
// and a CI inline grant; a pattern that names a package, and every pattern on a format without packages, is taken.
func TestR_AUTHZ_005_APathPatternInsideAPackageIsRefusedAtTheSave(t *testing.T) {
	repos := fakeRepos{}
	for i, r := range []repository.Repository{
		{Name: qr("npm-internal"), Class: repository.Local, Format: "npm"},
		{Name: qr("files-internal"), Class: repository.Local, Format: "generic"},
	} {
		r.ID = strconv.Itoa(i + 1)
		repos.list = append(repos.list, r)
	}
	s := NewService(ServiceOptions{Principals: fakePrincipals{}, Repositories: repos, Formats: testRegistry(), Projects: fakeProjects{}})
	policy := func(repo string, include, exclude []string) PolicyInput {
		return PolicyInput{Name: "p", Resources: Resources{Repositories: []string{inst(repo)}, Paths: PatternLists{Include: include, Exclude: exclude}}}
	}
	t.Run("R-AUTHZ-021 a policy refuses a pattern inside a package at the pattern", func(t *testing.T) {
		r, err := s.Validate(t.Context(), policy("npm-internal", []string{"@acme/**"}, []string{"secret", "hidden/-/hidden-2.0.0.tgz"}))
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Errors) != 1 || r.Errors[0].Rule() != errs.ReasonPattern.String() || r.Errors[0].Pointer != "/resources/paths/exclude/1" {
			t.Fatalf("errors %+v", r.Errors)
		}
		if d := r.Errors[0].Detail; !strings.Contains(d, `the package "hidden"`) || !strings.Contains(d, `its path "hidden"`) {
			t.Fatalf("the sentence names neither the package nor its path: %s", d)
		}
	})
	t.Run("R-AUTHZ-021 a format without packages takes every pattern", func(t *testing.T) {
		if r, err := s.Validate(t.Context(), policy("files-internal", nil, []string{"releases/-/old.zip"})); err != nil || len(r.Errors) != 0 {
			t.Fatalf("%v %+v", err, r.Errors)
		}
	})

	t.Run("R-EP-012 an exposure rule refuses a pattern inside a package of its repository", func(t *testing.T) {
		es := NewExposureService(ExposureServiceOptions{Ceiling: NewExposureCeiling(map[string]string{"customers": ExposureModeRules}, testRegistry())})
		ps := es.validateForFormat(ExposureRuleInput{Name: "r", Repository: "web/npm-internal", Paths: PatternLists{Include: []string{"tool"}, Exclude: []string{"tool/-/tool-2.0.0.tgz"}}}, "npm", "")
		if len(ps) != 1 || ps[0].Pointer != "/paths/exclude/0" || ps[0].Rule() != errs.ReasonPattern.String() || !strings.Contains(ps[0].Detail, "web/npm-internal") {
			t.Fatalf("%+v", ps)
		}
	})

	e := newTestEngine(t, newFixture().repo("npm-local", "local", "npm", "").repo("files", "local", "generic", ""), nil)
	for _, tc := range []struct {
		name      string
		selectors []string
		patterns  []string
		want      bool
	}{
		{"a tarball on the npm repository", []string{inst("npm-local")}, []string{"open/**", "hidden/-/hidden-2.0.0.tgz"}, true},
		{"a selector by format covers the npm repository", []string{"@any-local:npm"}, []string{"hidden/-/**"}, true},
		{"packages on the npm repository", []string{inst("npm-local")}, []string{"hidden", "@acme/**"}, false},
		{"the same pattern on a format without packages", []string{inst("files")}, []string{"hidden/-/hidden-2.0.0.tgz"}, false},
	} {
		t.Run("R-AUTHZ-005 the decision point: "+tc.name, func(t *testing.T) {
			if _, _, detail, got := e.InPackagePath(instanceContext, tc.selectors, tc.patterns); got != tc.want || got == (detail == "") {
				t.Fatalf("InPackagePath = %v %q, want %v", got, detail, tc.want)
			}
		})
	}
}
