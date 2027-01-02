package authz

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_AUTHZ_005_APathPatternThatRestrictsIsRefusedWhereThePackagesHaveNoPath: a format whose packages have no document
// (catalog.Facts.NoPackageDocument) takes no path pattern that restricts (Q-AUTHZ-343). A policy refuses every exclude pattern and
// every include pattern of a list without "**" at the pattern, with 422 validation_failed, the reason pattern, a sentence that names the repository, the
// format's reason and what narrows instead, and the repository on the problem; an exposure rule does the same for its repository;
// a token scope and a CI inline grant are in TestR_AUTHZ_005_AGrantsPathPatternsAreRefusedOverWhatItsWriterMayRead. No pattern, an include of "**", and every
// pattern on a format whose packages have a path are taken as before.
func TestR_AUTHZ_005_APathPatternThatRestrictsIsRefusedWhereThePackagesHaveNoPath(t *testing.T) {
	repos := fakeRepos{}
	for i, r := range []repository.Repository{
		{Name: qr("apt-internal"), Class: repository.Local, Format: "apt"},
		{Name: qr("npm-internal"), Class: repository.Local, Format: "npm"},
	} {
		r.ID = strconv.Itoa(i + 1)
		repos.list = append(repos.list, r)
	}
	s := NewService(ServiceOptions{Principals: fakePrincipals{}, Repositories: repos, Formats: testRegistry(), Projects: fakeProjects{}})
	policy := func(selectors []string, include, exclude []string) PolicyInput {
		return PolicyInput{Name: "p", Resources: Resources{Repositories: selectors, Paths: PatternLists{Include: include, Exclude: exclude}}}
	}
	t.Run("R-AUTHZ-021 a policy refuses every pattern that restricts, at the pattern", func(t *testing.T) {
		r, err := s.Validate(t.Context(), policy([]string{inst("apt-internal")}, []string{"pool/main/**"}, []string{"pool/main/s/secret/**"}))
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Errors) != 2 || r.Errors[0].Pointer != "/resources/paths/include/0" || r.Errors[1].Pointer != "/resources/paths/exclude/0" {
			t.Fatalf("errors %+v", r.Errors)
		}
		for _, p := range r.Errors {
			if p.Rule() != errs.ReasonPattern.String() || p.Repository != "it/apt-internal" {
				t.Fatalf("problem %+v", p)
			}
			for _, want := range []string{"it/apt-internal", "an APT archive has no document per package", "package names"} {
				if !strings.Contains(p.Detail, want) {
					t.Errorf("the sentence %q does not say %q", p.Detail, want)
				}
			}
		}
	})
	t.Run("R-AUTHZ-021 a selector that covers the repository among others is refused too", func(t *testing.T) {
		r, err := s.Validate(t.Context(), policy([]string{"@any"}, nil, []string{"secret/**"}))
		if err != nil || len(r.Errors) != 1 || r.Errors[0].Repository != "it/apt-internal" {
			t.Fatalf("%v %+v", err, r.Errors)
		}
	})
	for _, tc := range []struct {
		name             string
		selectors        []string
		include, exclude []string
	}{
		{"no path pattern", []string{inst("apt-internal")}, nil, nil},
		{"an include of everything", []string{inst("apt-internal")}, []string{"**", "pool/**"}, nil},
		{"a pattern on a format whose packages have a path", []string{inst("npm-internal")}, []string{"@acme/**"}, []string{"secret"}},
	} {
		t.Run("R-AUTHZ-021 a policy takes "+tc.name, func(t *testing.T) {
			if r, err := s.Validate(t.Context(), policy(tc.selectors, tc.include, tc.exclude)); err != nil || len(r.Errors) != 0 {
				t.Fatalf("%v %+v", err, r.Errors)
			}
		})
	}

	t.Run("R-EP-012 an exposure rule refuses a path pattern that restricts on its repository, once per pattern", func(t *testing.T) {
		es := NewExposureService(ExposureServiceOptions{Ceiling: NewExposureCeiling(map[string]string{"customers": ExposureModeRules}, testRegistry())})
		ps := es.validateForFormat(ExposureRuleInput{Name: "r", Repository: "sys/defs", Paths: PatternLists{Exclude: []string{"daily/2/**"}}}, "defs", "")
		if len(ps) != 1 || ps[0].Pointer != "/paths/exclude/0" || ps[0].Rule() != errs.ReasonPattern.String() || ps[0].Repository != "sys/defs" {
			t.Fatalf("%+v", ps)
		}
		if !strings.Contains(ps[0].Detail, "exposes it whole") {
			t.Fatalf("the sentence of a rule that narrows no package promises package names: %s", ps[0].Detail)
		}
		if ps := es.validateForFormat(ExposureRuleInput{Name: "r", Repository: "sys/defs", Paths: PatternLists{Include: []string{"**"}}}, "defs", ""); len(ps) != 0 {
			t.Fatalf("an include of everything is refused: %+v", ps)
		}
	})
	t.Run("R-EP-012 a refused package pattern names no path as the way where the packages have none", func(t *testing.T) {
		es := NewExposureService(ExposureServiceOptions{Ceiling: NewExposureCeiling(map[string]string{"customers": ExposureModeRules}, testRegistry())})
		for format, want := range map[string]string{"defs": "exposes it whole, so leave the packages empty", "generic": "narrow them with paths"} {
			ps := es.validateForFormat(ExposureRuleInput{Name: "r", Repository: "sys/" + format, Packages: PatternLists{Include: []string{"daily"}}}, format, "")
			if len(ps) != 1 || ps[0].Pointer != "/packages" || !strings.Contains(ps[0].Detail, want) {
				t.Errorf("%s: %+v does not say %q", format, ps, want)
			}
		}
	})
}

// TestR_AUTHZ_005_AnIncludeOfEveryPathAdmitsAPackageWithoutAPath: "**" admits every path, so a path set whose include holds it
// admits a coordinate without a path as an empty include does (Q-AUTHZ-343), while any other pattern keeps failing closed for it
// (Q-AUTHZ-250). A grant stored with such a pattern before the save refused it, or a selector that comes to cover a repository of a
// format whose packages have no path, therefore hides that repository's packages and decides its files on their paths, as before.
func TestR_AUTHZ_005_AnIncludeOfEveryPathAdmitsAPackageWithoutAPath(t *testing.T) {
	f := newFixture().repo("apt-local", "local", "apt", "")
	f.policy(policyDef{name: "everything", selectors: []string{"apt-local"}, pathInc: []string{"**"}, entries: map[string][]string{idAlice: {"read"}}})
	f.policy(policyDef{name: "pool", selectors: []string{"apt-local"}, pathInc: []string{"pool/**"}, entries: map[string][]string{idBob: {"read"}}})
	e := newTestEngine(t, f, nil)
	read := func(pkg, path string) Coordinate {
		return Coordinate{Repository: qr("apt-local"), Package: pkg, Path: path, Kind: KindArtifact, Actions: []Action{Read}}
	}
	for _, tc := range []struct {
		name string
		sub  Subject
		c    Coordinate
		want bool
	}{
		{"an include of everything admits a package without a path", userSub(idAlice, "alice"), read("hello", ""), true},
		{"an include of everything admits a file", userSub(idAlice, "alice"), read("hello", "pool/main/h/hello/hello_1.0_amd64.deb"), true},
		{"another include refuses a package without a path", userSub(idBob, "bob"), read("hello", ""), false},
		{"another include decides a file on its path", userSub(idBob, "bob"), read("hello", "pool/main/h/hello/hello_1.0_amd64.deb"), true},
	} {
		t.Run("R-AUTHZ-005 "+tc.name, func(t *testing.T) {
			if d := e.Decide(context.Background(), tc.sub, tc.c); (d.Outcome == Allow) != tc.want {
				t.Fatalf("Decide(%+v) = %+v, want allowed %v", tc.c, d, tc.want)
			}
		})
	}
}
