package authz

import (
	"slices"
	"strconv"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/principal"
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
