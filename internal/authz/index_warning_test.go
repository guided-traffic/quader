package authz

import (
	"slices"
	"strconv"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_AUTHZ_045_APackagePatternThatHidesAWholeIndexIsWarned: a policy that narrows the read of a repository by package, where the
// format's clients need a signed index of the whole repository (catalog.Facts.WholeIndex, the APT-like fixture), is saved with the
// warning package_patterns_hide_index (Q-AUTHZ-457, Q-AUTHZ-458): an include, an exclude alone, a preset that reads, a class selector
// that covers the repository among others. No warning where the index stays readable (no package pattern), where the policy reads
// nothing (deploy alone), where the format needs no whole index (npm, a document per package) and where only a virtual repository of
// the format is covered, whose members decide. Unit, a fixture of four repositories, milliseconds.
func TestR_AUTHZ_045_APackagePatternThatHidesAWholeIndexIsWarned(t *testing.T) {
	repos := fakeRepos{}
	for i, r := range []repository.Repository{
		{Name: qr("apt-internal"), Class: repository.Local, Format: "apt"},
		{Name: qr("apt-all"), Class: repository.Virtual, Format: "apt"},
		{Name: qr("npm-internal"), Class: repository.Local, Format: "npm"},
		{Name: qr("files-internal"), Class: repository.Local, Format: "generic"},
	} {
		r.ID = strconv.Itoa(i + 1)
		repos.list = append(repos.list, r)
	}
	people := fakePrincipals{"user/alice": principal.Principal{ID: "id-alice", Kind: principal.KindUser, Name: "alice"}}
	s := NewService(ServiceOptions{Principals: people, Repositories: repos, Formats: testRegistry(), Projects: fakeProjects{}})
	policy := func(selectors, include, exclude []string, actions ...string) PolicyInput {
		return PolicyInput{
			Name:      "p",
			Resources: Resources{Repositories: selectors, Packages: PatternLists{Include: include, Exclude: exclude}},
			Entries:   []Entry{{Principal: "user:alice", Actions: actions}},
		}
	}
	apt := []string{inst("apt-internal")}
	for _, tc := range []struct {
		name string
		in   PolicyInput
		want bool
	}{
		{"an include that reads", policy(apt, []string{"acme-*"}, nil, "read"), true},
		{"an exclude alone, which refuses the index as well", policy(apt, nil, []string{"secret-*"}, "read"), true},
		{"a preset that holds read", policy(apt, []string{"acme-*"}, nil, "write"), true},
		{"a class selector that covers the repository among others", policy([]string{"@any-local"}, []string{"acme-*"}, nil, "read"), true},
		{"no package pattern: the index is readable", policy(apt, nil, nil, "read"), false},
		{"deploy alone: the policy reads nothing", policy(apt, []string{"acme-*"}, nil, "deploy"), false},
		{"a format whose clients need no whole index", policy([]string{inst("npm-internal")}, []string{"acme-*"}, nil, "read"), false},
		{"a virtual repository of the format beside another format", policy([]string{inst("apt-all"), inst("npm-internal")}, []string{"acme-*"}, nil, "read"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := s.Validate(t.Context(), tc.in)
			if err != nil || len(r.Errors) > 0 {
				t.Fatal(err, r.Errors)
			}
			if got := slices.Contains(r.Warnings, WarnPackagePatternsHideIndex); got != tc.want {
				t.Fatalf("warnings %v, want package_patterns_hide_index %v", r.Warnings, tc.want)
			}
		})
	}
}

// TestR_AUTHZ_045_ATokenScopeAndACIInlineGrantThatHideAWholeIndexAreWarned: the decision point answers the rule of the policy's
// warning for a grant named by selector text, a token scope's element and a CI mapping's inline grant (Q-AUTHZ-459), over the
// repositories of its index: an include, an exclude alone, a preset that holds read, a format selector and a bare key in its project's
// context hide the index. No package pattern, deploy alone, a format without a whole index, a virtual repository of the format, a
// template, which covers nothing before the exchange, and a bare key in the instance context do not. Unit, a fixture of three
// repositories, milliseconds.
func TestR_AUTHZ_045_ATokenScopeAndACIInlineGrantThatHideAWholeIndexAreWarned(t *testing.T) {
	e := newTestEngine(t, newFixture().repo("apt-local", "local", "apt", "").repo("npm-local", "local", "npm", "").
		repo("apt-all", "virtual", "apt", `{"virtual":{"members":["apt-local"]}}`).
		policy(policyDef{name: "alice-all", selectors: []string{"@any"}, entries: map[string][]string{idAlice: {"read"}}}), nil)
	// An owner who reads every repository: what the owner may read is TestR_AUTHZ_045_ATokenScopeIsWarnedOnlyOfARepositoryItsOwnerMayRead.
	alice := userSub(idAlice, "alice")
	apt := []string{inst("apt-local")}
	acme := PatternLists{Include: []string{"acme-*"}}
	for _, tc := range []struct {
		name      string
		in        qname.Context
		selectors []string
		packages  PatternLists
		actions   []string
		want      bool
	}{
		{"an include that reads", instanceContext, apt, acme, []string{"read"}, true},
		{"an exclude alone", instanceContext, apt, PatternLists{Exclude: []string{"secret-*"}}, []string{"read", "deploy"}, true},
		{"a preset that holds read", instanceContext, apt, acme, []string{"write"}, true},
		{"a selector by format", instanceContext, []string{"@any-local:apt"}, acme, []string{"read"}, true},
		{"a bare key in its project", projectContext("it"), []string{"apt-local"}, acme, []string{"read"}, true},
		{"no package pattern", instanceContext, apt, PatternLists{}, []string{"read"}, false},
		{"deploy alone", instanceContext, apt, acme, []string{"deploy"}, false},
		{"a format without a whole index", instanceContext, []string{inst("npm-local")}, acme, []string{"read"}, false},
		{"a virtual repository of the format", instanceContext, []string{inst("apt-all")}, acme, []string{"read"}, false},
		{"a repositories template", instanceContext, []string{"it/{{ ref }}-local"}, acme, []string{"read"}, false},
		{"a bare key in the instance context", instanceContext, []string{"apt-local"}, acme, []string{"read"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := e.HidesIndexFor(t.Context(), alice, tc.in, tc.selectors, tc.packages, tc.actions); got != tc.want {
				t.Fatalf("HidesIndexFor = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestR_AUTHZ_045_ATokenScopeIsWarnedOnlyOfARepositoryItsOwnerMayRead: a token scope's warning counts only the repositories its
// owner may read (Q-AUTHZ-461), so the answer never tells a caller that a Debian repository it may not read exists. The owner who
// reads apt-local is warned; one who reads only npm-local, and one who reads nothing, are answered as a selector that matches
// nothing, also through a pattern that covers both repositories; the scope of the credential the owner presents narrows what it
// reads. Unit, a fixture of two repositories and two policies, milliseconds.
func TestR_AUTHZ_045_ATokenScopeIsWarnedOnlyOfARepositoryItsOwnerMayRead(t *testing.T) {
	e := newTestEngine(t, newFixture().repo("apt-local", "local", "apt", "").repo("npm-local", "local", "npm", "").
		policy(policyDef{name: "alice-apt", selectors: []string{"apt-local"}, entries: map[string][]string{idAlice: {"read"}}}).
		policy(policyDef{name: "bob-npm", selectors: []string{"npm-local"}, entries: map[string][]string{idBob: {"read"}}}), nil)
	alice, bob, carol := userSub(idAlice, "alice"), userSub(idBob, "bob"), userSub(idCarol, "carol")
	narrowedAlice := alice
	narrowedAlice.Scope = &scope.Scope{Repositories: []scope.Grant{{Repositories: []string{inst("npm-local")}, Actions: []string{"read"}}}}
	acme := PatternLists{Include: []string{"acme-*"}}
	for _, tc := range []struct {
		name      string
		owner     Subject
		selectors []string
		want      bool
	}{
		{"an owner who reads the repository", alice, []string{inst("apt-local")}, true},
		{"an owner who reads the repository, through a pattern", alice, []string{"it/*-local"}, true},
		{"an owner who reads another repository", bob, []string{inst("apt-local")}, false},
		{"an owner who reads another repository, through a pattern", bob, []string{"it/*-local"}, false},
		{"an owner who reads nothing", carol, []string{inst("apt-local")}, false},
		{"an owner whose credential's scope leaves the repository out", narrowedAlice, []string{inst("apt-local")}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := e.HidesIndexFor(t.Context(), tc.owner, instanceContext, tc.selectors, acme, []string{"read"}); got != tc.want {
				t.Fatalf("HidesIndexFor = %v, want %v", got, tc.want)
			}
		})
	}
	if e.HidesIndexFor(t.Context(), alice, instanceContext, []string{inst("apt-local")}, PatternLists{}, []string{"read"}) {
		t.Fatal("a grant without a package pattern is warned")
	}
}
